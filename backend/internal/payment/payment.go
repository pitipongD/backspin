// Package payment implements the manual bank-transfer slip path (TJ-R1, T1-REQ-007). A customer submits a slip
// reference; authorised venue staff verify it; verification posts one balanced ledger transaction and confirms the
// booking in the same database transaction. A slip alone is never payment (BR-006). A receipt that arrives after the
// hold ran out is re-validated (DR-09, DR-55 part B option 1): while the booking has not started and its slot is
// still free the booking is confirmed ("confirmed_late"); otherwise the receipt is ledgered once and parked as an
// open late_payment exception for the refund path ("late_receipt").
package payment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"backspin/backend/internal/audit"
	"backspin/backend/internal/booking"
	"backspin/backend/internal/ledger"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/outbox"
)

// Errors returned by this package.
var (
	ErrNotFound          = errors.New("payment: not found")
	ErrNotPending        = errors.New("payment: intent is not awaiting verification")
	ErrDuplicateSlip     = errors.New("payment: this slip was already submitted")
	ErrHoldExpired       = errors.New("payment: the booking hold has expired")
	ErrBookingNotPayable = errors.New("payment: booking cannot take a payment")
	ErrInvalidInput      = errors.New("payment: invalid input")
)

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Intent is a payment intent for a booking.
type Intent struct {
	ID, OrganizationID, BookingID string
	AmountMinor                   int64
	Currency, Status              string
}

// SlipInput is a customer's slip submission. SlipSHA256 is the lowercase hex SHA-256 of the slip file.
type SlipInput struct {
	BookingID, SlipRef, SlipSHA256 string
	Now                            time.Time
}

// VerifyInput is a staff verification. ReceivedMinor is the amount the staff member saw on the slip and the bank.
type VerifyInput struct {
	PaymentID, VerifierID string
	ReceivedMinor         int64
	Now                   time.Time
}

// Result of a verification. Outcome is "confirmed", "late_receipt", "already_verified" or "amount_mismatch".
type Result struct {
	Outcome       string
	BookingStatus booking.Status
}

const intentColumns = `id::text, organization_id::text, booking_id::text, amount_minor, currency, status`

func scanIntent(row pgx.Row) (Intent, error) {
	var in Intent
	err := row.Scan(&in.ID, &in.OrganizationID, &in.BookingID, &in.AmountMinor, &in.Currency, &in.Status)
	return in, err
}

func expired(b booking.Booking, now time.Time) bool { return now.After(b.HoldExpiresAt) }

// CreateIntent creates the booking's payment intent for the booking's quote total (T1-AC-259) and moves a held
// booking to awaiting_payment. It never extends the hold. A booking with an active intent gets that intent back
// (T1-AC-261).
func CreateIntent(ctx context.Context, tx pgx.Tx, bookingID string, now time.Time) (Intent, error) {
	b, err := booking.LockForUpdate(ctx, tx, bookingID)
	if err != nil {
		return Intent{}, err
	}
	if b.Status != booking.Held && b.Status != booking.AwaitingPayment {
		return Intent{}, ErrBookingNotPayable
	}
	if expired(b, now) {
		return Intent{}, ErrHoldExpired
	}
	if b.Currency != "THB" || b.TotalMinor <= 0 {
		return Intent{}, fmt.Errorf("%w: booking total %d %s", ErrBookingNotPayable, b.TotalMinor, b.Currency)
	}
	active, err := scanIntent(tx.QueryRow(ctx, `SELECT `+intentColumns+` FROM payment_intents WHERE booking_id = $1 AND status IN ('created', 'pending')`, bookingID))
	if err == nil {
		return active, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Intent{}, err
	}
	in, err := scanIntent(tx.QueryRow(ctx, `
INSERT INTO payment_intents (organization_id, booking_id, method, amount_minor, currency, status)
VALUES ($1, $2, 'bank_transfer_slip', $3, $4, 'created') RETURNING `+intentColumns, b.OrganizationID, bookingID, b.TotalMinor, b.Currency))
	if err != nil {
		return Intent{}, err
	}
	if b.Status == booking.Held {
		if err := booking.TransitionAt(ctx, tx, bookingID, booking.AwaitingPayment, nil, "payment intent created", now); err != nil {
			return Intent{}, err
		}
	}
	return in, nil
}

// SubmitSlip attaches a slip to the booking's active intent (created -> pending). Submitting is not payment.
func SubmitSlip(ctx context.Context, tx pgx.Tx, in SlipInput) (Intent, error) {
	if strings.TrimSpace(in.SlipRef) == "" || !sha256Pattern.MatchString(in.SlipSHA256) {
		return Intent{}, ErrInvalidInput
	}
	b, err := booking.LockForUpdate(ctx, tx, in.BookingID)
	if err != nil {
		return Intent{}, err
	}
	if b.Status != booking.AwaitingPayment {
		return Intent{}, ErrBookingNotPayable
	}
	if expired(b, in.Now) {
		return Intent{}, ErrHoldExpired
	}
	cur, err := scanIntent(tx.QueryRow(ctx, `SELECT `+intentColumns+` FROM payment_intents WHERE booking_id = $1 AND status IN ('created', 'pending') FOR UPDATE`, in.BookingID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Intent{}, ErrNotFound
	}
	if err != nil {
		return Intent{}, err
	}
	if cur.Status == "pending" {
		var same bool
		if err := tx.QueryRow(ctx, `SELECT slip_sha256 = $2 FROM payment_intents WHERE id = $1`, cur.ID, in.SlipSHA256).Scan(&same); err != nil {
			return Intent{}, err
		}
		if same {
			return cur, nil // a retried submission
		}
		return Intent{}, ErrNotPending
	}
	var dup bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payment_intents WHERE organization_id = $1 AND slip_sha256 = $2 AND status <> 'failed')`,
		b.OrganizationID, in.SlipSHA256).Scan(&dup); err != nil {
		return Intent{}, err
	}
	if dup {
		return Intent{}, ErrDuplicateSlip
	}
	if _, err := tx.Exec(ctx, `UPDATE payment_intents SET status = 'pending', slip_ref = $2, slip_sha256 = $3, submitted_at = $4 WHERE id = $1`,
		cur.ID, in.SlipRef, in.SlipSHA256, in.Now); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return Intent{}, ErrDuplicateSlip // lost a race with a concurrent submission; the caller's transaction is aborted
		}
		return Intent{}, err
	}
	cur.Status = "pending"
	return cur, nil
}

// VerifySlip is the staff decision that money arrived. See the package comment for the three outcomes. Locks are
// taken in the order booking, then payment intent, so concurrent verifications and booking writes serialise.
func VerifySlip(ctx context.Context, tx pgx.Tx, in VerifyInput) (Result, error) {
	if !database.IsUUID(in.VerifierID) {
		return Result{}, ErrInvalidInput
	}
	if !database.IsUUID(in.PaymentID) {
		return Result{}, ErrNotFound
	}
	var bookingID string
	if err := tx.QueryRow(ctx, `SELECT booking_id::text FROM payment_intents WHERE id = $1`, in.PaymentID).Scan(&bookingID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Result{}, ErrNotFound
		}
		return Result{}, err
	}
	b, err := booking.LockForUpdate(ctx, tx, bookingID)
	if err != nil {
		return Result{}, err
	}
	p, err := scanIntent(tx.QueryRow(ctx, `SELECT `+intentColumns+` FROM payment_intents WHERE id = $1 FOR UPDATE`, in.PaymentID))
	if err != nil {
		return Result{}, err
	}
	switch p.Status {
	case "succeeded":
		return Result{Outcome: "already_verified", BookingStatus: b.Status}, nil
	case "pending":
	default:
		return Result{}, ErrNotPending
	}
	if in.ReceivedMinor != p.AmountMinor {
		opened, err := openException(ctx, tx, p, "amount_mismatch")
		if err != nil {
			return Result{}, err
		}
		if opened { // a repeated mismatch changes nothing and is not a new action
			if err := auditVerify(ctx, tx, p, in.VerifierID, in.Now, "amount_mismatch", map[string]any{"expected_minor": p.AmountMinor, "received_minor": in.ReceivedMinor}); err != nil {
				return Result{}, err
			}
		}
		return Result{Outcome: "amount_mismatch", BookingStatus: b.Status}, nil
	}

	if _, err := tx.Exec(ctx, `UPDATE payment_intents SET status = 'succeeded', verified_by = $2, verified_at = $3 WHERE id = $1`, p.ID, in.VerifierID, in.Now); err != nil {
		return Result{}, err
	}
	if _, _, err := ledger.Post(ctx, tx, ledger.Posting{
		OrganizationID: p.OrganizationID, Kind: "receipt", ReferenceType: "payment_intent", ReferenceID: p.ID,
		Description: "bank transfer slip verified", Currency: p.Currency,
		Lines: []ledger.Line{
			{AccountType: "bank_received", Debit: true, AmountMinor: p.AmountMinor},
			{AccountType: "booking_funds_held", Debit: false, AmountMinor: p.AmountMinor},
		},
	}); err != nil {
		return Result{}, err
	}

	if b.Status != booking.AwaitingPayment || expired(b, in.Now) {
		// Too late for a plain confirmation (T1-AC-137). The receipt is ledgered; try the DR-09 re-claim first.
		if b.Status == booking.Expired {
			// The database guard allows expired -> confirmed only with this exception open.
			if _, err := openException(ctx, tx, p, "late_payment"); err != nil {
				return Result{}, err
			}
		}
		verifier := in.VerifierID
		rerr := booking.Reclaim(ctx, tx, b.ID, &verifier, in.Now)
		if rerr == nil {
			if _, err := tx.Exec(ctx, `UPDATE payment_exceptions SET status = 'resolved', resolved_at = $3, resolution = 'reclaimed'
WHERE payment_id = $1 AND organization_id = $2 AND kind = 'late_payment' AND status = 'open'`, p.ID, p.OrganizationID, in.Now); err != nil {
				return Result{}, err
			}
			if err := enqueueConfirmed(ctx, tx, b, p, true); err != nil {
				return Result{}, err
			}
			if err := auditVerify(ctx, tx, p, in.VerifierID, in.Now, "confirmed_late", map[string]any{"amount_minor": p.AmountMinor, "booking_id": b.ID}); err != nil {
				return Result{}, err
			}
			return Result{Outcome: "confirmed_late", BookingStatus: booking.Confirmed}, nil
		}
		if !notReclaimable(rerr) {
			return Result{}, rerr
		}
		if b.Status == booking.AwaitingPayment {
			if err := booking.TransitionAt(ctx, tx, b.ID, booking.Expired, nil, "hold expired before the slip was verified", in.Now); err != nil {
				return Result{}, err
			}
			b.Status = booking.Expired
		}
		if _, err := openException(ctx, tx, p, "late_payment"); err != nil {
			return Result{}, err
		}
		if err := auditVerify(ctx, tx, p, in.VerifierID, in.Now, "late_receipt", map[string]any{"amount_minor": p.AmountMinor, "booking_status": string(b.Status)}); err != nil {
			return Result{}, err
		}
		return Result{Outcome: "late_receipt", BookingStatus: b.Status}, nil
	}

	verifier := in.VerifierID
	if err := booking.ConfirmPaid(ctx, tx, b.ID, &verifier, in.Now); err != nil {
		return Result{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE court_occupancy SET hold_expires_at = NULL WHERE source_type = 'booking' AND source_id = $1`, b.ID); err != nil {
		return Result{}, err
	}
	if err := enqueueConfirmed(ctx, tx, b, p, false); err != nil {
		return Result{}, err
	}
	if err := auditVerify(ctx, tx, p, in.VerifierID, in.Now, "confirmed", map[string]any{"amount_minor": p.AmountMinor, "booking_id": b.ID}); err != nil {
		return Result{}, err
	}
	return Result{Outcome: "confirmed", BookingStatus: booking.Confirmed}, nil
}

// RejectSlip is the staff decision that a slip is not acceptable. The intent fails; the booking stays
// awaiting_payment until its hold ends, and a new intent and slip may follow.
func RejectSlip(ctx context.Context, tx pgx.Tx, paymentID, verifierID, reason string) error {
	if !database.IsUUID(verifierID) || strings.TrimSpace(reason) == "" {
		return ErrInvalidInput
	}
	if !database.IsUUID(paymentID) {
		return ErrNotFound
	}
	var bookingID string
	if err := tx.QueryRow(ctx, `SELECT booking_id::text FROM payment_intents WHERE id = $1`, paymentID).Scan(&bookingID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if _, err := booking.LockForUpdate(ctx, tx, bookingID); err != nil {
		return err
	}
	p, err := scanIntent(tx.QueryRow(ctx, `SELECT `+intentColumns+` FROM payment_intents WHERE id = $1 FOR UPDATE`, paymentID))
	if err != nil {
		return err
	}
	if p.Status != "pending" {
		return ErrNotPending
	}
	if _, err = tx.Exec(ctx, `UPDATE payment_intents SET status = 'failed', rejection_reason = $2, verified_by = $3, verified_at = now() WHERE id = $1`, paymentID, reason, verifierID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Event{OrganizationID: p.OrganizationID, ActorID: verifierID, Action: audit.SlipReject, TargetType: "payment_intent",
		TargetID: p.ID, Reason: reason, Detail: map[string]any{"booking_id": bookingID}}); err != nil {
		return err
	}
	b, err := booking.Load(ctx, tx, bookingID)
	if err != nil {
		return err
	}
	return enqueueRejected(ctx, tx, b, p)
}

// enqueueRejected writes the payment.rejected outbox event (slice 35) so the player is told. The staff's reason is
// deliberately not in it: it is free text and stays on the intent, where the player reads it on demand.
func enqueueRejected(ctx context.Context, tx pgx.Tx, b booking.Booking, p Intent) error {
	payload := map[string]any{"booking_id": b.ID, "user_id": b.UserID, "payment_id": p.ID, "amount_minor": p.AmountMinor, "currency": p.Currency,
		"hold_expires_at": b.HoldExpiresAt.UTC()}
	raw, _ := json.Marshal(payload)
	_, err := outbox.Enqueue(ctx, tx, outbox.NewEvent{AggregateType: "booking", AggregateID: b.ID, EventType: "payment.rejected",
		Payload: raw, DedupeKey: "payment.rejected:" + p.ID})
	return err
}

// auditVerify records the verification decision. The outcome and amounts are stored, never the slip.
func auditVerify(ctx context.Context, tx pgx.Tx, p Intent, verifierID string, at time.Time, outcome string, detail map[string]any) error {
	detail["outcome"] = outcome
	return audit.Record(ctx, tx, audit.Event{OrganizationID: p.OrganizationID, ActorID: verifierID, Action: audit.SlipVerify, TargetType: "payment_intent",
		TargetID: p.ID, Reason: "slip verification decided: " + outcome, At: at, Detail: detail})
}

// openException opens an exception and reports whether it is new (an existing one is left as it is).
func openException(ctx context.Context, tx pgx.Tx, p Intent, kind string) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO payment_exceptions (organization_id, payment_id, kind, status) VALUES ($1, $2, $3, 'open') ON CONFLICT DO NOTHING`, p.OrganizationID, p.ID, kind)
	return tag.RowsAffected() == 1, err
}

// enqueueConfirmed writes the booking.confirmed outbox event of a verified payment. late marks a confirmation after
// the hold ran out (DR-55 part B); the event name and dedupe key stay the same, so a consumer sees one catalogue entry.
func enqueueConfirmed(ctx context.Context, tx pgx.Tx, b booking.Booking, p Intent, late bool) error {
	payload := map[string]any{"booking_id": b.ID, "user_id": b.UserID, "payment_id": p.ID, "court_id": b.CourtID, "starts_at": b.Start.UTC(), "ends_at": b.End.UTC(),
		"amount_minor": p.AmountMinor, "currency": p.Currency}
	if late {
		payload["late"] = true
	}
	raw, _ := json.Marshal(payload)
	_, err := outbox.Enqueue(ctx, tx, outbox.NewEvent{AggregateType: "booking", AggregateID: b.ID, EventType: "booking.confirmed",
		Payload: raw, DedupeKey: "booking.confirmed:" + b.ID})
	return err
}

// notReclaimable reports whether a booking.Reclaim error means "keep the receipt and the refund path" rather than a
// failure of the verification itself.
func notReclaimable(err error) bool {
	var pe *occupancy.PolicyError
	return errors.Is(err, booking.ErrReclaimTooLate) || errors.Is(err, booking.ErrReclaimNotAllowed) ||
		errors.Is(err, occupancy.ErrSlotUnavailable) || errors.Is(err, occupancy.ErrCourtNotBookable) ||
		errors.Is(err, occupancy.ErrSourceConflict) || errors.As(err, &pe)
}
