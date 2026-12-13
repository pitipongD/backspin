// Package occupancy creates and releases court holds on top of the court_occupancy exclusion constraint
// (ADR-014, T1-REQ-005). The database constraint, not application code or a cache, decides who wins a race for a
// slot. Every function takes a transaction that already carries the tenant context (database.WithTenantTx).
//
// Slice 1 has no booking table (item 8), so a hold is identified by a caller-supplied SourceID that item 8 will
// turn into a booking ID. The caller marks the bookings of ExpiredSourceIDs and ExpireDue results as expired.
package occupancy

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Errors returned by this package.
var (
	ErrSlotUnavailable  = errors.New("occupancy: slot unavailable") // BOOKING_SLOT_UNAVAILABLE at the API
	ErrCourtNotBookable = errors.New("occupancy: court is not bookable")
	ErrSourceConflict   = errors.New("occupancy: source already holds a different interval")
)

// Policy is the venue's booking configuration (DR-25), read from venue_policies.
type Policy struct {
	SlotMinutes, BookingHorizonDays, BufferMinutes int
	HoldTTL                                        time.Duration
}

// PolicyError reports a request that breaks a venue rule (T1-AC-094). Reason is one of: interval, past,
// slot_alignment, duration, crosses_midnight, horizon, outside_hours.
type PolicyError struct{ Reason string }

func (e *PolicyError) Error() string { return "occupancy: request violates venue policy: " + e.Reason }

// ValidateRequest checks a requested interval against the venue policy in venue-local time. It never trusts the
// client: callers run it server-side for every hold.
func ValidateRequest(p Policy, tz *time.Location, start, end, now time.Time) error {
	fail := func(r string) error { return &PolicyError{Reason: r} }
	if !start.Before(end) {
		return fail("interval")
	}
	if start.Before(now) {
		return fail("past")
	}
	ls, le := start.In(tz), end.In(tz)
	if (ls.Hour()*60+ls.Minute())%p.SlotMinutes != 0 || ls.Second() != 0 {
		return fail("slot_alignment")
	}
	if minutes := int(end.Sub(start) / time.Minute); minutes%p.SlotMinutes != 0 || end.Sub(start)%time.Minute != 0 {
		return fail("duration")
	}
	if y1, m1, d1 := ls.Date(); true {
		y2, m2, d2 := le.Add(-time.Nanosecond).Date()
		if y1 != y2 || m1 != m2 || d1 != d2 {
			return fail("crosses_midnight")
		}
	}
	if start.After(now.AddDate(0, 0, p.BookingHorizonDays)) {
		return fail("horizon")
	}
	return nil
}

// PaddedRange returns the range stored in court_occupancy: the interval plus the trailing turnover buffer
// (ADR-014 item 2). The booking keeps its real start and end.
func PaddedRange(p Policy, start, end time.Time) (time.Time, time.Time) {
	return start, end.Add(time.Duration(p.BufferMinutes) * time.Minute)
}

// HoldInput is a request to hold a court interval. Now is passed in so callers and tests control time.
type HoldInput struct {
	CourtID, SourceID string
	Start, End, Now   time.Time
}

// Hold is a created (or, for a retried request, the existing) hold.
type Hold struct {
	ID, CourtID, SourceID string
	Start, End, ExpiresAt time.Time
	// ExpiredSourceIDs are sources whose expired holds were removed to make room (ADR-014 item 4); the caller
	// marks their bookings expired in the same transaction.
	ExpiredSourceIDs []string
}

// lockBookableCourt locks the court row FOR SHARE and returns the venue policy and time zone. A court that is
// missing, hidden by RLS, not active, or in a venue that is not published (or has no policy) is not bookable.
func lockBookableCourt(ctx context.Context, tx pgx.Tx, courtID string) (Policy, *time.Location, error) {
	var status, venueStatus, tzName string
	var pol Policy
	var ttlSeconds int
	err := tx.QueryRow(ctx, `
SELECT c.status, v.status, v.timezone, p.slot_minutes, p.booking_horizon_days, p.buffer_minutes, p.hold_ttl_seconds
FROM courts c
JOIN venues v ON v.id = c.venue_id AND v.organization_id = c.organization_id
JOIN venue_policies p ON p.venue_id = v.id
WHERE c.id = $1 FOR SHARE OF c`, courtID).
		Scan(&status, &venueStatus, &tzName, &pol.SlotMinutes, &pol.BookingHorizonDays, &pol.BufferMinutes, &ttlSeconds)
	if errors.Is(err, pgx.ErrNoRows) {
		return Policy{}, nil, ErrCourtNotBookable // missing, hidden by RLS, or the venue has no policy
	}
	if err != nil {
		return Policy{}, nil, err
	}
	pol.HoldTTL = time.Duration(ttlSeconds) * time.Second
	if status != "active" || venueStatus != "published" {
		return Policy{}, nil, ErrCourtNotBookable
	}
	tz, err := time.LoadLocation(tzName)
	if err != nil {
		return Policy{}, nil, err
	}
	return pol, tz, nil
}

// ReclaimInput is a request to re-insert the permanent occupancy of a booking whose hold lapsed (DR-55 part B).
type ReclaimInput struct {
	CourtID, SourceID string
	Start, End        time.Time
}

// Reclaim inserts a permanent (no expiry) occupancy row for [start, end + buffer) after re-validating the court,
// the venue and the operating hours. The exclusion constraint decides against every other hold, booking and
// blackout. The cut-off (the booking has not started) belongs to the caller. An exclusion violation aborts the
// surrounding transaction, so callers run Reclaim inside a savepoint.
func Reclaim(ctx context.Context, tx pgx.Tx, in ReclaimInput) error {
	pol, tz, err := lockBookableCourt(ctx, tx, in.CourtID)
	if err != nil {
		return err
	}
	if err := withinOperatingHours(ctx, tx, in.CourtID, tz, in.Start, in.End); err != nil {
		return err
	}
	lo, hi := PaddedRange(pol, in.Start, in.End)
	_, err = tx.Exec(ctx, `
INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during, hold_expires_at)
SELECT c.id, c.organization_id, 'booking', $2, tstzrange($3, $4, '[)'), NULL FROM courts c WHERE c.id = $1`, in.CourtID, in.SourceID, lo, hi)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23P01":
			return ErrSlotUnavailable
		case "23505":
			return ErrSourceConflict
		}
	}
	if err != nil {
		return fmt.Errorf("occupancy: reclaim: %w", err)
	}
	return nil
}

// clearExpiredHolds removes the expired holds of a court that overlap [from, to) or belong to selfSource, and
// returns their source IDs for the caller to mark expired. The lock order is booking first, occupancy second, the
// same as a slip verification: the owning bookings are locked in id order with SKIP LOCKED and only the rows of the
// bookings that were locked, the rows of other source types and orphan rows with no booking behind them are deleted. A booking that someone else holds is
// left as it is, so its row still blocks the interval and the caller's insert is refused by the exclusion
// constraint instead of waiting or deadlocking. selfSource may be empty when there is none.
func clearExpiredHolds(ctx context.Context, tx pgx.Tx, courtID string, now, from, to time.Time, selfSource string) ([]string, error) {
	const nilUUID = "00000000-0000-0000-0000-000000000000"
	if selfSource == "" {
		selfSource = nilUUID
	}
	const match = `court_id = $1 AND hold_expires_at IS NOT NULL AND hold_expires_at < $2 AND (during && tstzrange($3, $4, '[)') OR source_id = $5)`
	lockRows, err := tx.Query(ctx, `
SELECT b.id::text FROM bookings b
WHERE b.id IN (SELECT source_id FROM court_occupancy WHERE source_type = 'booking' AND `+match+`)
ORDER BY b.id FOR UPDATE OF b SKIP LOCKED`, courtID, now, from, to, selfSource)
	if err != nil {
		return nil, err
	}
	locked := []string{}
	for lockRows.Next() {
		var id string
		if err := lockRows.Scan(&id); err != nil {
			lockRows.Close()
			return nil, err
		}
		locked = append(locked, id)
	}
	lockRows.Close()
	if err := lockRows.Err(); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
DELETE FROM court_occupancy
WHERE `+match+` AND (source_type <> 'booking' OR source_id::text = ANY($6::text[])
  OR NOT EXISTS (SELECT 1 FROM bookings b WHERE b.id = court_occupancy.source_id))
RETURNING source_id::text`, courtID, now, from, to, selfSource, locked)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var expired []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		expired = append(expired, s)
	}
	return expired, rows.Err()
}

// CreateHold implements ADR-014 item 4: lock the court row FOR SHARE, validate the request against the venue
// policy and operating hours, remove expired holds that overlap, and insert the occupancy row. A concurrent
// overlapping insert loses on the exclusion constraint and gets ErrSlotUnavailable. A repeated request for the
// same SourceID and interval returns the existing hold.
func CreateHold(ctx context.Context, tx pgx.Tx, in HoldInput) (Hold, error) {
	pol, tz, err := lockBookableCourt(ctx, tx, in.CourtID)
	if err != nil {
		return Hold{}, err
	}
	lo, hi := PaddedRange(pol, in.Start, in.End)

	// Idempotency: the same source and interval returns the live hold.
	var existing Hold
	var elo, ehi time.Time
	var expires *time.Time
	err = tx.QueryRow(ctx, `
SELECT id, court_id, lower(during), upper(during), hold_expires_at FROM court_occupancy
WHERE source_type = 'booking' AND source_id = $1`, in.SourceID).Scan(&existing.ID, &existing.CourtID, &elo, &ehi, &expires)
	switch {
	case err == nil && (expires == nil || !expires.Before(in.Now)):
		if existing.CourtID == in.CourtID && elo.Equal(lo) && ehi.Equal(hi) {
			existing.SourceID, existing.Start, existing.End = in.SourceID, in.Start, in.End
			if expires != nil {
				existing.ExpiresAt = *expires
			}
			return existing, nil
		}
		return Hold{}, ErrSourceConflict
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return Hold{}, err
	}

	if err := ValidateRequest(pol, tz, in.Start, in.End, in.Now); err != nil {
		return Hold{}, err
	}
	if err := withinOperatingHours(ctx, tx, in.CourtID, tz, in.Start, in.End); err != nil {
		return Hold{}, err
	}

	expired, err := clearExpiredHolds(ctx, tx, in.CourtID, in.Now, lo, hi, in.SourceID)
	if err != nil {
		return Hold{}, err
	}

	h := Hold{CourtID: in.CourtID, SourceID: in.SourceID, Start: in.Start, End: in.End, ExpiresAt: in.Now.Add(pol.HoldTTL), ExpiredSourceIDs: expired}
	err = tx.QueryRow(ctx, `
INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during, hold_expires_at)
SELECT c.id, c.organization_id, 'booking', $2, tstzrange($3, $4, '[)'), $5 FROM courts c WHERE c.id = $1
RETURNING id`, in.CourtID, in.SourceID, lo, hi, h.ExpiresAt).Scan(&h.ID)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23P01": // exclusion_violation: someone else holds an overlapping interval
			return Hold{}, ErrSlotUnavailable
		case "23505": // unique_violation: the same source was inserted concurrently
			return Hold{}, ErrSourceConflict
		}
	}
	if err != nil {
		return Hold{}, fmt.Errorf("occupancy: insert hold: %w", err)
	}
	return h, nil
}

// withinOperatingHours requires one operating window, in force on the venue-local date, to contain the interval.
func withinOperatingHours(ctx context.Context, tx pgx.Tx, courtID string, tz *time.Location, start, end time.Time) error {
	ls, le := start.In(tz), end.In(tz)
	date := time.Date(ls.Year(), ls.Month(), ls.Day(), 0, 0, 0, 0, time.UTC)
	fromMin := ls.Hour()*60 + ls.Minute()
	toMin := le.Hour()*60 + le.Minute()
	if toMin == 0 { // ends exactly at local midnight
		toMin = 1440
	}
	var ok bool
	err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM court_operating_hours
  WHERE court_id = $1 AND weekday = $2 AND effective_from <= $3 AND (effective_to IS NULL OR effective_to >= $3)
    AND (EXTRACT(HOUR FROM local_open) * 60 + EXTRACT(MINUTE FROM local_open)) <= $4
    AND (EXTRACT(HOUR FROM local_close) * 60 + EXTRACT(MINUTE FROM local_close)) >= $5)`,
		courtID, int(ls.Weekday()), date, fromMin, toMin).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return &PolicyError{Reason: "outside_hours"}
	}
	return nil
}

// Release removes the occupancy row of a booking source (cancel, reject, expire). It is idempotent.
func Release(ctx context.Context, tx pgx.Tx, sourceID string) error {
	_, err := tx.Exec(ctx, `DELETE FROM court_occupancy WHERE source_type = 'booking' AND source_id = $1`, sourceID)
	return err
}

// ExpireDue removes every expired hold visible in the tenant context and returns their source IDs. It is the
// background optimisation of ADR-014 item 8; correctness never depends on it (T1-AC-091).
func ExpireDue(ctx context.Context, tx pgx.Tx, now time.Time) ([]string, error) {
	rows, err := tx.Query(ctx, `
DELETE FROM court_occupancy WHERE hold_expires_at IS NOT NULL AND hold_expires_at < $1 RETURNING source_id::text`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
