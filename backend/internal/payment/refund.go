package payment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/audit"
	"backspin/backend/internal/booking"
	"backspin/backend/internal/cancellation"
	"backspin/backend/internal/ledger"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/outbox"
	"backspin/backend/internal/refund"
)

// Errors of the cancellation and refund path.
var (
	ErrNoCancellationPolicy = errors.New("payment: the booking has no cancellation policy snapshot; a person must decide the refund")
	ErrSelfApproval         = errors.New("payment: a refund must be decided by someone other than its requester")
	ErrRefundState          = errors.New("payment: refund is not in a state that allows this")
	ErrOverRefund           = errors.New("payment: refunds would exceed the amount received")
)

// CancelInput cancels a booking. Now is the cancellation time used for the refund calculation.
type CancelInput struct {
	BookingID, ActorID, Reason string
	Initiator                  refund.Initiator
	Now                        time.Time
}

// CancelResult says what happened. RefundID is empty when no refund is owed. Refund is set whenever a refund was
// calculated, including a zero amount.
type CancelResult struct {
	BookingStatus booking.Status
	RefundID      string
	Refund        *refund.Result
}

// CancelBooking cancels a booking and, if it was paid, requests the refund its policy snapshot prescribes.
//   - held or awaiting_payment: the slot is released and an intent that has no slip yet is cancelled. An intent with
//     a pending slip stays pending so staff can still decide it; if they verify it the receipt is ledgered as a late
//     payment and the booking stays cancelled (T1-AC-245).
//   - confirmed: needs a policy snapshot (else ErrNoCancellationPolicy); the slot is released and a `requested`
//     refund is created for staff to approve. A zero refund creates no row.
//   - already cancelled: returns the first result again, so retries and concurrent requests create one refund.
func CancelBooking(ctx context.Context, tx pgx.Tx, in CancelInput) (CancelResult, error) {
	if !database.IsUUID(in.ActorID) || strings.TrimSpace(in.Reason) == "" || (in.Initiator != refund.Customer && in.Initiator != refund.Venue) {
		return CancelResult{}, ErrInvalidInput
	}
	b, err := booking.LockForUpdate(ctx, tx, in.BookingID)
	if err != nil {
		return CancelResult{}, err
	}
	actor := in.ActorID
	switch b.Status {
	case booking.Cancelled:
		id, err := liveRefundID(ctx, tx, b.ID, "cancellation")
		return CancelResult{BookingStatus: booking.Cancelled, RefundID: id}, err
	case booking.Held, booking.AwaitingPayment:
		if err := booking.TransitionAt(ctx, tx, b.ID, booking.Cancelled, &actor, in.Reason, in.Now); err != nil {
			return CancelResult{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE payment_intents SET status = 'cancelled' WHERE booking_id = $1 AND status = 'created'`, b.ID); err != nil {
			return CancelResult{}, err
		}
		if err := auditCancel(ctx, tx, b, in, map[string]any{"previous_status": string(b.Status)}); err != nil {
			return CancelResult{}, err
		}
		if err := enqueueCancelled(ctx, tx, b, in, "", 0); err != nil {
			return CancelResult{}, err
		}
		return CancelResult{BookingStatus: booking.Cancelled}, nil
	case booking.Confirmed:
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT policy_snapshot->'cancellation' FROM bookings WHERE id = $1`, b.ID).Scan(&raw); err != nil {
			return CancelResult{}, err
		}
		policy, err := cancellation.ParseSnapshot(raw)
		if err != nil {
			return CancelResult{}, err
		}
		if policy == nil {
			return CancelResult{}, ErrNoCancellationPolicy
		}
		var payID string
		var paid int64
		if err := tx.QueryRow(ctx, `SELECT id::text, amount_minor FROM payment_intents WHERE booking_id = $1 AND status = 'succeeded'`, b.ID).Scan(&payID, &paid); err != nil {
			return CancelResult{}, fmt.Errorf("payment: confirmed booking without a succeeded payment: %w", err)
		}
		calc, err := refund.Calculate(policy, in.Initiator, b.Start, in.Now, paid)
		if err != nil {
			return CancelResult{}, err
		}
		if err := booking.TransitionAt(ctx, tx, b.ID, booking.Cancelled, &actor, in.Reason, in.Now); err != nil {
			return CancelResult{}, err
		}
		res := CancelResult{BookingStatus: booking.Cancelled, Refund: &calc}
		if calc.AmountMinor > 0 {
			version := policy.Version
			res.RefundID, err = insertRefund(ctx, tx, newRefund{OrgID: b.OrganizationID, PaymentID: payID, BookingID: b.ID, Kind: "cancellation",
				Initiator: string(in.Initiator), Amount: calc.AmountMinor, Percent: calc.Percent, Explanation: calc.Explanation, PolicyVersion: &version,
				Reason: in.Reason, RequestedBy: in.ActorID, Now: in.Now, PaidMinor: paid})
			if err != nil {
				return CancelResult{}, err
			}
		}
		detail := map[string]any{"previous_status": string(booking.Confirmed), "paid_minor": paid, "refund_amount_minor": calc.AmountMinor, "refund_percent": calc.Percent, "policy_version": policy.Version}
		if res.RefundID != "" {
			detail["refund_id"] = res.RefundID
		}
		if err := auditCancel(ctx, tx, b, in, detail); err != nil {
			return CancelResult{}, err
		}
		if err := enqueueCancelled(ctx, tx, b, in, res.RefundID, calc.AmountMinor); err != nil {
			return CancelResult{}, err
		}
		return res, nil
	default:
		return CancelResult{}, fmt.Errorf("%w: %s -> %s", booking.ErrInvalidTransition, b.Status, booking.Cancelled)
	}
}

// enqueueCancelled queues booking.cancelled in the cancel's transaction (slice 32). The booking row is locked by the
// caller, so the events of one booking stay in order. The payload holds identifiers, times and the refund only.
func enqueueCancelled(ctx context.Context, tx pgx.Tx, b booking.Booking, in CancelInput, refundID string, refundMinor int64) error {
	payload, err := json.Marshal(map[string]any{"booking_id": b.ID, "user_id": b.UserID, "court_id": b.CourtID, "starts_at": b.Start.UTC(), "ends_at": b.End.UTC(),
		"initiator": string(in.Initiator), "refund_id": refundID, "refund_amount_minor": refundMinor})
	if err != nil {
		return err
	}
	_, err = outbox.Enqueue(ctx, tx, outbox.NewEvent{AggregateType: "booking", AggregateID: b.ID, EventType: "booking.cancelled",
		Payload: payload, DedupeKey: "booking.cancelled:" + b.ID})
	return err
}

func auditCancel(ctx context.Context, tx pgx.Tx, b booking.Booking, in CancelInput, detail map[string]any) error {
	detail["initiator"] = string(in.Initiator)
	return audit.Record(ctx, tx, audit.Event{OrganizationID: b.OrganizationID, ActorID: in.ActorID, Action: audit.BookingCancel, TargetType: "booking",
		TargetID: b.ID, Reason: in.Reason, At: in.Now, Detail: detail})
}

// RefundForException requests a full refund of a receipt that could not confirm its booking (late_payment
// exceptions only, T1-AC-137). It is idempotent: the live refund of the payment is returned again.
func RefundForException(ctx context.Context, tx pgx.Tx, exceptionID, requesterID, reason string, now time.Time) (string, error) {
	if !database.IsUUID(requesterID) || strings.TrimSpace(reason) == "" {
		return "", ErrInvalidInput
	}
	if !database.IsUUID(exceptionID) {
		return "", ErrNotFound
	}
	var bookingID string
	if err := tx.QueryRow(ctx, `SELECT p.booking_id::text FROM payment_exceptions e JOIN payment_intents p ON p.id = e.payment_id AND p.organization_id = e.organization_id WHERE e.id = $1`,
		exceptionID).Scan(&bookingID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	b, err := booking.LockForUpdate(ctx, tx, bookingID)
	if err != nil {
		return "", err
	}
	var payID, kind, status string
	var paid int64
	if err := tx.QueryRow(ctx, `SELECT p.id::text, p.amount_minor, e.kind, e.status FROM payment_exceptions e JOIN payment_intents p ON p.id = e.payment_id AND p.organization_id = e.organization_id
WHERE e.id = $1 FOR UPDATE OF e`, exceptionID).Scan(&payID, &paid, &kind, &status); err != nil {
		return "", err
	}
	if kind != "late_payment" {
		return "", fmt.Errorf("%w: only late_payment exceptions are refunded here", ErrRefundState)
	}
	if existing, err := liveRefundID(ctx, tx, bookingID, "late_payment"); err != nil || existing != "" {
		return existing, err
	}
	if status != "open" {
		return "", fmt.Errorf("%w: exception is %s", ErrRefundState, status)
	}
	return insertRefund(ctx, tx, newRefund{OrgID: b.OrganizationID, PaymentID: payID, BookingID: bookingID, Kind: "late_payment", Initiator: "system",
		Amount: paid, Percent: 100, Explanation: "A receipt arrived after the booking could no longer be confirmed (late payment); the full amount is refunded.",
		Reason: reason, RequestedBy: requesterID, Now: now, PaidMinor: paid})
}

// ApproveRefund records the second person's approval. The requester cannot approve (T1-AC-134).
func ApproveRefund(ctx context.Context, tx pgx.Tx, refundID, approverID string, now time.Time) error {
	return decide(ctx, tx, refundID, approverID, "", now, true)
}

// RejectRefund records the second person's rejection with a reason. A rejected refund frees the payment for a new request.
func RejectRefund(ctx context.Context, tx pgx.Tx, refundID, approverID, reason string, now time.Time) error {
	if strings.TrimSpace(reason) == "" {
		return ErrInvalidInput
	}
	return decide(ctx, tx, refundID, approverID, reason, now, false)
}

// CompleteRefund records that staff transferred the money back (transferRef is the bank reference), posts the
// compensating ledger transaction and completes the refund; for a late-payment refund it also resolves the exception.
// A repeat on a completed refund changes nothing.
func CompleteRefund(ctx context.Context, tx pgx.Tx, refundID, staffID, transferRef string, now time.Time) error {
	if !database.IsUUID(staffID) || strings.TrimSpace(transferRef) == "" {
		return ErrInvalidInput
	}
	r, err := lockRefund(ctx, tx, refundID)
	if err != nil {
		return err
	}
	switch r.status {
	case "completed":
		return nil
	case "approved":
	default:
		return fmt.Errorf("%w: %s", ErrRefundState, r.status)
	}
	if _, _, err := ledger.Post(ctx, tx, ledger.Posting{
		OrganizationID: r.orgID, Kind: "refund", ReferenceType: "refund", ReferenceID: r.id, Description: "refund transferred to the customer", Currency: "THB",
		Lines: []ledger.Line{
			{AccountType: "booking_funds_held", Debit: true, AmountMinor: r.amount},
			{AccountType: "bank_received", Debit: false, AmountMinor: r.amount},
		},
	}); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE refunds SET status = 'completed', transfer_ref = $2, completed_by = $3, completed_at = $4 WHERE id = $1`, r.id, transferRef, staffID, now); err != nil {
		return err
	}
	if r.kind == "late_payment" {
		if _, err := tx.Exec(ctx, `UPDATE payment_exceptions SET status = 'resolved', resolved_at = $3, resolution = $4
WHERE payment_id = $1 AND organization_id = $2 AND kind = 'late_payment' AND status = 'open'`, r.paymentID, r.orgID, now, "refunded by refund "+r.id); err != nil {
			return err
		}
	}
	// The bank transfer reference stays in the refund row; it is deliberately not copied into the audit event.
	return audit.Record(ctx, tx, audit.Event{OrganizationID: r.orgID, ActorID: staffID, Action: audit.RefundComplete, TargetType: "refund", TargetID: r.id,
		Reason: "refund transferred to the customer", At: now, Detail: map[string]any{"booking_id": r.bookingID, "amount_minor": r.amount, "kind": r.kind}})
}

type refundRecord struct {
	id, orgID, paymentID, bookingID, kind, status, requestedBy string
	amount                                                     int64
}

// lockRefund takes the booking lock first, then the refund row, matching the lock order of the rest of the package.
func lockRefund(ctx context.Context, tx pgx.Tx, refundID string) (refundRecord, error) {
	if !database.IsUUID(refundID) {
		return refundRecord{}, ErrNotFound
	}
	var bookingID string
	if err := tx.QueryRow(ctx, `SELECT booking_id::text FROM refunds WHERE id = $1`, refundID).Scan(&bookingID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return refundRecord{}, ErrNotFound
		}
		return refundRecord{}, err
	}
	if _, err := booking.LockForUpdate(ctx, tx, bookingID); err != nil {
		return refundRecord{}, err
	}
	var r refundRecord
	err := tx.QueryRow(ctx, `SELECT id::text, organization_id::text, payment_id::text, booking_id::text, kind, status, requested_by::text, amount_minor FROM refunds WHERE id = $1 FOR UPDATE`,
		refundID).Scan(&r.id, &r.orgID, &r.paymentID, &r.bookingID, &r.kind, &r.status, &r.requestedBy, &r.amount)
	return r, err
}

func decide(ctx context.Context, tx pgx.Tx, refundID, deciderID, rejection string, now time.Time, approve bool) error {
	if !database.IsUUID(deciderID) {
		return ErrInvalidInput
	}
	r, err := lockRefund(ctx, tx, refundID)
	if err != nil {
		return err
	}
	if r.status != "requested" {
		return fmt.Errorf("%w: %s", ErrRefundState, r.status)
	}
	if deciderID == r.requestedBy {
		return ErrSelfApproval
	}
	action, reason := audit.RefundApprove, "refund approved by a second person"
	if approve {
		_, err = tx.Exec(ctx, `UPDATE refunds SET status = 'approved', decided_by = $2, decided_at = $3 WHERE id = $1`, r.id, deciderID, now)
	} else {
		_, err = tx.Exec(ctx, `UPDATE refunds SET status = 'rejected', decided_by = $2, decided_at = $3, rejection_reason = $4 WHERE id = $1`, r.id, deciderID, now, rejection)
		action, reason = audit.RefundReject, rejection
	}
	if err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Event{OrganizationID: r.orgID, ActorID: deciderID, Action: action, TargetType: "refund", TargetID: r.id, Reason: reason, At: now,
		Detail: map[string]any{"booking_id": r.bookingID, "amount_minor": r.amount, "kind": r.kind, "requested_by": r.requestedBy}})
}

type newRefund struct {
	OrgID, PaymentID, BookingID, Kind, Initiator, Explanation, Reason, RequestedBy string
	Amount, PaidMinor                                                              int64
	Percent                                                                        int
	PolicyVersion                                                                  *int
	Now                                                                            time.Time
}

// insertRefund checks the total against the amount received before the database does, so callers get ErrOverRefund.
func insertRefund(ctx context.Context, tx pgx.Tx, n newRefund) (string, error) {
	var other int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(amount_minor), 0)::bigint FROM refunds WHERE payment_id = $1 AND status <> 'rejected'`, n.PaymentID).Scan(&other); err != nil {
		return "", err
	}
	if other+n.Amount > n.PaidMinor {
		return "", ErrOverRefund
	}
	var id string
	err := tx.QueryRow(ctx, `
INSERT INTO refunds (organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, policy_version, reason, requested_by, requested_at)
VALUES ($1, $2, $3, $4, $5, 'requested', $6, 'THB', $7, $8, $9, $10, $11, $12) RETURNING id::text`,
		n.OrgID, n.PaymentID, n.BookingID, n.Kind, n.Initiator, n.Amount, n.Percent, n.Explanation, n.PolicyVersion, n.Reason, n.RequestedBy, n.Now).Scan(&id)
	if err != nil {
		return "", err
	}
	return id, audit.Record(ctx, tx, audit.Event{OrganizationID: n.OrgID, ActorID: n.RequestedBy, Action: audit.RefundRequest, TargetType: "refund", TargetID: id,
		Reason: n.Reason, At: n.Now, Detail: map[string]any{"booking_id": n.BookingID, "kind": n.Kind, "initiator": n.Initiator, "amount_minor": n.Amount, "percent": n.Percent}})
}

// liveRefundID returns the booking's refund of this kind that has not been rejected, or "".
func liveRefundID(ctx context.Context, tx pgx.Tx, bookingID, kind string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM refunds WHERE booking_id = $1 AND kind = $2 AND status <> 'rejected'`, bookingID, kind).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}
