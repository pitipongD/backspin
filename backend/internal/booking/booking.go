package booking

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/cancellation"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/pricing"
)

// Errors returned by this package.
var (
	ErrInvalidTransition   = errors.New("booking: status transition not allowed")
	ErrConfirmNeedsPayment = errors.New("booking: confirmation requires a verified payment")
	ErrIdempotencyMismatch = errors.New("booking: idempotency key reused with a different request")
	ErrInvalidInput        = errors.New("booking: invalid input")
	ErrNotFound            = errors.New("booking: not found")
	// Soft refusals of Reclaim: the caller keeps the late receipt and the refund path (DR-09, DR-55 part B).
	ErrReclaimTooLate    = errors.New("booking: the booking has started, a late payment cannot re-claim it")
	ErrReclaimNotAllowed = errors.New("booking: this status does not allow a late-payment re-claim")
)

const idempotencyScope = "booking.create"
const idempotencyTTL = 24 * time.Hour

// CreateInput is a request to book a court interval. Now is passed in so callers and tests control time. There is
// deliberately no price field: the total is always calculated on the server (BR-005, T1-AC-021).
type CreateInput struct {
	UserID, CourtID, IdempotencyKey string
	Start, End, Now                 time.Time
}

// Booking is the part of a booking row that callers need.
type Booking struct {
	ID, OrganizationID, VenueID, CourtID, UserID string
	Status                                       Status
	Start, End, HoldExpiresAt                    time.Time
	TotalMinor                                   int64
	Currency                                     string
}

// Create holds the court interval and records a booking in `held`, in the caller's transaction. A repeated request
// with the same key and payload returns the first booking; the same key with another payload is rejected.
func Create(ctx context.Context, tx pgx.Tx, in CreateInput) (Booking, error) {
	if strings.TrimSpace(in.IdempotencyKey) == "" || in.UserID == "" || in.CourtID == "" || !in.Start.Before(in.End) {
		return Booking{}, ErrInvalidInput
	}
	var org, venue, tzName string
	var slot, buffer, ttl, horizon int
	err := tx.QueryRow(ctx, `
SELECT c.organization_id::text, c.venue_id::text, v.timezone, p.slot_minutes, p.buffer_minutes, p.hold_ttl_seconds, p.booking_horizon_days
FROM courts c JOIN venues v ON v.id = c.venue_id AND v.organization_id = c.organization_id
JOIN venue_policies p ON p.venue_id = v.id
WHERE c.id = $1`, in.CourtID).Scan(&org, &venue, &tzName, &slot, &buffer, &ttl, &horizon)
	if errors.Is(err, pgx.ErrNoRows) {
		return Booking{}, occupancy.ErrCourtNotBookable
	}
	if err != nil {
		return Booking{}, err
	}

	var bookingID string
	if err := tx.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&bookingID); err != nil {
		return Booking{}, err
	}
	keyHash, reqHash := hash(in.IdempotencyKey), hash(fmt.Sprintf("%s|%s|%d|%d", in.CourtID, in.UserID, in.Start.UTC().UnixNano(), in.End.UTC().UnixNano()))
	var inserted string
	err = tx.QueryRow(ctx, `
INSERT INTO idempotency_keys (organization_id, scope, actor_id, key_hash, request_hash, response_ref, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (scope, actor_id, key_hash) DO NOTHING RETURNING id::text`,
		org, idempotencyScope, in.UserID, keyHash, reqHash, bookingID, in.Now.Add(idempotencyTTL)).Scan(&inserted)
	if errors.Is(err, pgx.ErrNoRows) {
		var storedHash, ref string
		if err := tx.QueryRow(ctx, `SELECT request_hash, response_ref FROM idempotency_keys WHERE scope = $1 AND actor_id = $2 AND key_hash = $3`,
			idempotencyScope, in.UserID, keyHash).Scan(&storedHash, &ref); err != nil {
			return Booking{}, err
		}
		if storedHash != reqHash {
			return Booking{}, ErrIdempotencyMismatch
		}
		return load(ctx, tx, ref, false)
	}
	if err != nil {
		return Booking{}, err
	}

	tz, err := time.LoadLocation(tzName)
	if err != nil {
		return Booking{}, err
	}
	quote, total, currency, err := priceQuote(ctx, tx, venue, in.CourtID, in.Start, in.End, tz)
	if err != nil {
		return Booking{}, err
	}
	cancel := cancellation.NotDefined // no published policy: refunds after payment are refused until a person decides
	if cp, err := cancellation.LoadPublished(ctx, tx, venue, in.Now); err != nil {
		return Booking{}, err
	} else if cp != nil {
		cancel = cp.Snapshot()
	}
	policy, _ := json.Marshal(policySnapshot{SlotMinutes: slot, BufferMinutes: buffer, HoldTTLSeconds: ttl, BookingHorizonDays: horizon, Cancellation: cancel})

	// The booking row comes first: it is the owner's proof for the occupancy row (the actor-mode policies of
	// migration 0021 admit an occupancy write only for a booking of the caller) and matches the lock order of
	// ADR-014 (booking, then occupancy). The hold expiry copy is filled in once the hold exists.
	if _, err := tx.Exec(ctx, `
INSERT INTO bookings (id, user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'held', $9, $10, $11, $12)`,
		bookingID, in.UserID, org, venue, in.CourtID, in.Start.UTC(), in.End.UTC(), tzName, quote, policy, total, currency); err != nil {
		return Booking{}, err
	}
	h, err := occupancy.CreateHold(ctx, tx, occupancy.HoldInput{CourtID: in.CourtID, SourceID: bookingID, Start: in.Start, End: in.End, Now: in.Now})
	if err != nil {
		return Booking{}, err
	}
	if err := markExpired(ctx, tx, h.ExpiredSourceIDs, in.Now); err != nil {
		return Booking{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE bookings SET hold_expires_at = $2 WHERE id = $1`, bookingID, h.ExpiresAt); err != nil {
		return Booking{}, err
	}
	if err := event(ctx, tx, bookingID, org, Draft, Held, nil, "hold created", in.Now); err != nil {
		return Booking{}, err
	}
	return Booking{ID: bookingID, OrganizationID: org, VenueID: venue, CourtID: in.CourtID, UserID: in.UserID, Status: Held,
		Start: in.Start, End: in.End, HoldExpiresAt: h.ExpiresAt, TotalMinor: total, Currency: currency}, nil
}

// Transition moves a booking along the transition table, writes the event and releases the court when the target
// no longer blocks. Confirmation is refused here: only a verified payment confirms (BR-006); see ConfirmPaid.
func Transition(ctx context.Context, tx pgx.Tx, bookingID string, to Status, actor *string, reason string) error {
	return transition(ctx, tx, bookingID, to, actor, reason, time.Now())
}

// TransitionAt is Transition with the event time supplied by the caller.
func TransitionAt(ctx context.Context, tx pgx.Tx, bookingID string, to Status, actor *string, reason string, at time.Time) error {
	return transition(ctx, tx, bookingID, to, actor, reason, at)
}

// LockForUpdate loads the booking and holds its row lock until the transaction ends. Callers that touch a
// booking and its payment take the booking lock first, so lock order is always booking, then payment.
func LockForUpdate(ctx context.Context, tx pgx.Tx, id string) (Booking, error) {
	return load(ctx, tx, id, true)
}

func transition(ctx context.Context, tx pgx.Tx, bookingID string, to Status, actor *string, reason string, now time.Time) error {
	b, err := load(ctx, tx, bookingID, true)
	if err != nil {
		return err
	}
	if !CanTransition(b.Status, to) {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, b.Status, to)
	}
	if to == Confirmed {
		return ErrConfirmNeedsPayment
	}
	return apply(ctx, tx, b, to, actor, reason, now)
}

// ConfirmPaid is the only way to reach `confirmed`. It requires a succeeded payment intent for the booking in the
// database, so a caller cannot confirm on its own say-so. The payment package calls it inside the verification
// transaction after posting the ledger entry.
func ConfirmPaid(ctx context.Context, tx pgx.Tx, bookingID string, verifier *string, now time.Time) error {
	b, err := load(ctx, tx, bookingID, true)
	if err != nil {
		return err
	}
	if !CanTransition(b.Status, Confirmed) {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, b.Status, Confirmed)
	}
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payment_intents WHERE booking_id = $1 AND status = 'succeeded')`, bookingID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrConfirmNeedsPayment
	}
	return apply(ctx, tx, b, Confirmed, verifier, "slip payment verified", now)
}

func apply(ctx context.Context, tx pgx.Tx, b Booking, to Status, actor *string, reason string, now time.Time) error {
	// The hold expiry copy lives only while the booking is held or awaiting payment.
	if _, err := tx.Exec(ctx, `UPDATE bookings SET status = $2,
  hold_expires_at = CASE WHEN $2 IN ('held', 'awaiting_payment') THEN hold_expires_at END WHERE id = $1`, b.ID, string(to)); err != nil {
		return err
	}
	if err := event(ctx, tx, b.ID, b.OrganizationID, b.Status, to, actor, reason, now); err != nil {
		return err
	}
	if IsBlocking(b.Status) && !IsBlocking(to) {
		return occupancy.Release(ctx, tx, b.ID)
	}
	return nil
}

// Reclaim confirms a booking whose slip was verified after its hold ran out (DR-09, DR-55 part B option 1). The
// caller has already recorded the succeeded payment and, for an expired booking, the open late_payment exception
// that the database guard requires. It works only while now is before the booking's start. A booking still
// awaiting payment keeps its row (made permanent) or gets a fresh one; an expired booking gets a fresh row and
// the guarded expired -> confirmed update. Everything runs in a savepoint: any error leaves the surrounding
// transaction usable and unchanged. The caller treats ErrReclaimTooLate, ErrReclaimNotAllowed and the
// occupancy.ErrSlotUnavailable, ErrCourtNotBookable, ErrSourceConflict and *occupancy.PolicyError errors as "not
// re-claimable"; any other error is a failure.
func Reclaim(ctx context.Context, tx pgx.Tx, bookingID string, verifier *string, now time.Time) (err error) {
	b, err := load(ctx, tx, bookingID, true)
	if err != nil {
		return err
	}
	if b.Status != AwaitingPayment && b.Status != Expired {
		return ErrReclaimNotAllowed
	}
	if !now.Before(b.Start) {
		return ErrReclaimTooLate
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = sp.Rollback(ctx)
		}
	}()
	// Take the court row exclusively before touching its occupancy rows. A booking creation holds it FOR SHARE for its
	// whole transaction, so the two queue here instead of waiting on each other's uncommitted occupancy rows
	// (ADR-014 item 5). The booking is already locked, so the order is booking, court, occupancy.
	if _, err = sp.Exec(ctx, `SELECT 1 FROM courts WHERE id = $1 FOR UPDATE`, b.CourtID); err != nil {
		return err
	}
	const reason = "slip payment verified after the hold expired"
	needRow := true
	if b.Status == AwaitingPayment {
		tag, uerr := sp.Exec(ctx, `UPDATE court_occupancy SET hold_expires_at = NULL WHERE source_type = 'booking' AND source_id = $1`, b.ID)
		if uerr != nil {
			return uerr
		}
		needRow = tag.RowsAffected() == 0
	}
	if needRow {
		if err = occupancy.Reclaim(ctx, sp, occupancy.ReclaimInput{CourtID: b.CourtID, SourceID: b.ID, Start: b.Start, End: b.End}); err != nil {
			return err
		}
	}
	if b.Status == AwaitingPayment {
		err = ConfirmPaid(ctx, sp, b.ID, verifier, now)
	} else {
		err = apply(ctx, sp, b, Confirmed, verifier, reason, now)
	}
	if err != nil {
		return err
	}
	return sp.Commit(ctx)
}

// ExpireDue removes expired holds and marks their bookings expired (ADR-014 item 8). Correctness never depends on
// it: Create also expires bookings whose holds are in its way. Lock order is booking first, then occupancy, the
// same as a slip verification: the bookings that own expired holds are locked in id order with SKIP LOCKED, so a
// booking that a verification is working on is left for the next run instead of deadlocking with it (slice 11).
// Occupancy rows of other sources (tournament holds) are removed as before.
func ExpireDue(ctx context.Context, tx pgx.Tx, now time.Time) (int, error) {
	rows, err := tx.Query(ctx, `
SELECT b.id::text FROM bookings b
WHERE b.id IN (SELECT source_id FROM court_occupancy WHERE source_type = 'booking' AND hold_expires_at IS NOT NULL AND hold_expires_at < $1)
ORDER BY b.id FOR UPDATE OF b SKIP LOCKED`, now)
	if err != nil {
		return 0, err
	}
	var locked []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		locked = append(locked, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	del, err := tx.Query(ctx, `
DELETE FROM court_occupancy
WHERE hold_expires_at IS NOT NULL AND hold_expires_at < $1 AND (source_type <> 'booking' OR source_id::text = ANY($2::text[]))
RETURNING source_id::text`, now, locked)
	if err != nil {
		return 0, err
	}
	var ids []string
	for del.Next() {
		var id string
		if err := del.Scan(&id); err != nil {
			del.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	del.Close()
	if err := del.Err(); err != nil {
		return 0, err
	}
	return len(ids), markExpired(ctx, tx, ids, now)
}

func markExpired(ctx context.Context, tx pgx.Tx, sourceIDs []string, now time.Time) error {
	for _, id := range sourceIDs {
		b, err := load(ctx, tx, id, true)
		if errors.Is(err, ErrNotFound) {
			continue // an occupancy row from another source type, or a booking of another tenant
		}
		if err != nil {
			return err
		}
		if b.Status != Held && b.Status != AwaitingPayment {
			continue
		}
		if err := apply(ctx, tx, b, Expired, nil, "hold expired", now); err != nil {
			return err
		}
	}
	return nil
}

func load(ctx context.Context, tx pgx.Tx, id string, lock bool) (Booking, error) {
	q := `SELECT b.id::text, b.organization_id::text, b.venue_id::text, b.court_id::text, b.user_id::text, b.status, b.starts_at, b.ends_at,
  COALESCE(o.hold_expires_at, 'epoch'::timestamptz), b.price_total_minor, b.currency
FROM bookings b LEFT JOIN court_occupancy o ON o.source_type = 'booking' AND o.source_id = b.id
WHERE b.id = $1`
	if lock {
		q += ` FOR UPDATE OF b`
	}
	var b Booking
	var st string
	err := tx.QueryRow(ctx, q, id).Scan(&b.ID, &b.OrganizationID, &b.VenueID, &b.CourtID, &b.UserID, &st, &b.Start, &b.End, &b.HoldExpiresAt, &b.TotalMinor, &b.Currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return Booking{}, ErrNotFound
	}
	b.Status = Status(st)
	return b, err
}

// Load returns a booking visible in the tenant context.
func Load(ctx context.Context, tx pgx.Tx, id string) (Booking, error) {
	return load(ctx, tx, id, false)
}

func event(ctx context.Context, tx pgx.Tx, bookingID, org string, from, to Status, actor *string, reason string, at time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO booking_events (booking_id, organization_id, from_status, to_status, actor_id, reason, at) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		bookingID, org, string(from), string(to), actor, reason, at)
	return err
}

func hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

type quoteLine struct {
	RuleID      string    `json:"rule_id"`
	RuleVersion int       `json:"rule_version"`
	From        time.Time `json:"from"`
	To          time.Time `json:"to"`
	Minutes     int       `json:"minutes"`
	AmountMinor int64     `json:"amount_minor"`
}

type quoteSnapshot struct {
	Lines      []quoteLine `json:"lines"`
	TotalMinor int64       `json:"total_minor"`
	Currency   string      `json:"currency"`
}

type policySnapshot struct {
	SlotMinutes        int             `json:"slot_minutes"`
	BufferMinutes      int             `json:"buffer_minutes"`
	HoldTTLSeconds     int             `json:"hold_ttl_seconds"`
	BookingHorizonDays int             `json:"booking_horizon_days"`
	Cancellation       json.RawMessage `json:"cancellation"` // the cancellation policy version in force, or "not_defined"
}

func toQuoteLines(lines []pricing.Line, versions map[string]int) []quoteLine {
	out := make([]quoteLine, 0, len(lines))
	for _, l := range lines {
		out = append(out, quoteLine{RuleID: l.RuleID, RuleVersion: versions[l.RuleID], From: l.From.UTC(), To: l.To.UTC(), Minutes: l.Minutes, AmountMinor: l.AmountMinor})
	}
	return out
}

func singleCurrency(lines []pricing.Line) (string, error) {
	if len(lines) == 0 {
		return "", fmt.Errorf("%w: quote has no lines", ErrInvalidInput)
	}
	c := lines[0].Currency
	for _, l := range lines {
		if l.Currency != c {
			return "", fmt.Errorf("%w: mixed currencies in one quote", ErrInvalidInput)
		}
	}
	return c, nil
}

// priceQuote prices [start, end) on a court by the venue's published rules and returns the immutable quote snapshot,
// the total in minor units and the currency. Create stores the snapshot; Reschedule compares the total.
func priceQuote(ctx context.Context, tx pgx.Tx, venue, courtID string, start, end time.Time, tz *time.Location) (json.RawMessage, int64, string, error) {
	rules, err := pricing.LoadPublished(ctx, tx, venue)
	if err != nil {
		return nil, 0, "", err
	}
	lines, total, err := pricing.Resolve(rules, courtID, start, end, tz)
	if err != nil {
		return nil, 0, "", err
	}
	currency, err := singleCurrency(lines)
	if err != nil {
		return nil, 0, "", err
	}
	versions := map[string]int{}
	for _, r := range rules {
		versions[r.ID] = r.Version
	}
	quote, _ := json.Marshal(quoteSnapshot{Lines: toQuoteLines(lines, versions), TotalMinor: total, Currency: currency})
	return quote, total, currency, nil
}

// ErrNotCancellable: the booking has started, or is in a state that cannot be cancelled through the player and staff
// cancel route (check-in, completion and no-show cover a started booking).
var ErrNotCancellable = errors.New("booking: the booking can no longer be cancelled")

// CancellableAt reports whether a booking may be cancelled at now: an already cancelled booking always (a repeat
// returns the first result), held, awaiting payment and confirmed ones only before their start.
func CancellableAt(b Booking, now time.Time) error {
	switch b.Status {
	case Cancelled:
		return nil
	case Held, AwaitingPayment, Confirmed:
		if b.Start.After(now) {
			return nil
		}
	}
	return ErrNotCancellable
}
