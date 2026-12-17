package occupancy

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/audit"
)

// Errors returned by ApplyBlackout.
var (
	ErrCourtNotFound    = errors.New("occupancy: court not found")
	ErrReasonRequired   = errors.New("occupancy: a blackout needs a reason")
	ErrInvalidInterval  = errors.New("occupancy: interval must have start before end")
	ErrBlackoutNotFound = errors.New("occupancy: blackout not found")
	ErrBlackoutLifted   = errors.New("occupancy: blackout is already lifted")
	ErrBlackoutEnded    = errors.New("occupancy: blackout has already ended")
	// ErrBlackoutNoNewTime: every part of the span is already blocked by other blackouts; nothing is written.
	ErrBlackoutNoNewTime = errors.New("occupancy: the court is already closed for all of this time")
)

// BlackoutInput closes a court for maintenance over [Start, End).
type BlackoutInput struct {
	CourtID, Reason string
	// ActorID is the user who closes the court, for the audit event. Empty records a system event.
	ActorID         string
	Start, End, Now time.Time
	// CancelRequested records in the audit event that the caller will cancel the bookings inside the interval.
	CancelRequested bool
}

// BlackoutResult says what a blackout did. Existing bookings and tournament blocks are reported, never modified
// (T1-AC-010: resolution of conflicts waits for REQ-003 OD-1).
type BlackoutResult struct {
	BlackoutID        string
	InsertedRanges    int
	ConflictSourceIDs []string
	ExpiredSourceIDs  []string // expired holds released to make room; the caller marks them expired
}

// FreeRanges returns the parts of [start, end) not covered by any of the (possibly unsorted, overlapping) covered
// ranges, in order.
func FreeRanges(start, end time.Time, covered [][2]time.Time) [][2]time.Time {
	cs := append([][2]time.Time(nil), covered...)
	sort.Slice(cs, func(i, j int) bool { return cs[i][0].Before(cs[j][0]) })
	var free [][2]time.Time
	cur := start
	for _, c := range cs {
		if !c[1].After(cur) {
			continue
		}
		if !c[0].Before(end) {
			break
		}
		if c[0].After(cur) {
			free = append(free, [2]time.Time{cur, c[0]})
		}
		cur = c[1]
	}
	if cur.Before(end) {
		free = append(free, [2]time.Time{cur, end})
	}
	return free
}

// ApplyBlackout implements ADR-014 item 6. It locks the court row FOR UPDATE, which waits for in-flight holds and
// makes new ones wait, so a blackout and a hold on the same interval have exactly one outcome: either the hold was
// committed first and the blackout reports it as a conflict, or the blackout owns the slot and the hold is refused
// by the exclusion constraint (T1-AC-087). Blackout occupancy rows cover only the free sub-ranges.
func ApplyBlackout(ctx context.Context, tx pgx.Tx, in BlackoutInput) (BlackoutResult, error) {
	var res BlackoutResult
	if strings.TrimSpace(in.Reason) == "" {
		return res, ErrReasonRequired
	}
	if !in.Start.Before(in.End) {
		return res, ErrInvalidInterval
	}
	var org string
	err := tx.QueryRow(ctx, `SELECT organization_id::text FROM courts WHERE id = $1 FOR UPDATE`, in.CourtID).Scan(&org)
	if errors.Is(err, pgx.ErrNoRows) {
		return res, ErrCourtNotFound
	}
	if err != nil {
		return res, err
	}

	if res.ExpiredSourceIDs, err = clearExpiredHolds(ctx, tx, in.CourtID, in.Now, in.Start, in.End, ""); err != nil {
		return res, err
	}

	rows, err := tx.Query(ctx, `
SELECT lower(during), upper(during), source_type, source_id::text FROM court_occupancy
WHERE court_id = $1 AND during && tstzrange($2, $3, '[)')`, in.CourtID, in.Start, in.End)
	if err != nil {
		return res, err
	}
	var covered, blackoutCovered [][2]time.Time
	seen := map[string]bool{}
	for rows.Next() {
		var lo, hi time.Time
		var typ, src string
		if err := rows.Scan(&lo, &hi, &typ, &src); err != nil {
			rows.Close()
			return res, err
		}
		covered = append(covered, [2]time.Time{lo, hi})
		if typ == "blackout" {
			blackoutCovered = append(blackoutCovered, [2]time.Time{lo, hi})
		}
		if typ != "blackout" && !seen[src] {
			seen[src] = true
			res.ConflictSourceIDs = append(res.ConflictSourceIDs, src)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}

	// Slice 42: a span that other blackouts already block entirely adds no closed time. Refuse it before any write
	// (the court row lock is held, so two identical requests cannot both pass); bookings and holds never count here.
	if len(FreeRanges(in.Start, in.End, blackoutCovered)) == 0 {
		return res, ErrBlackoutNoNewTime
	}
	if err := tx.QueryRow(ctx, `
INSERT INTO court_blackouts (court_id, organization_id, during, reason)
VALUES ($1, $2, tstzrange($3, $4, '[)'), $5) RETURNING id::text`,
		in.CourtID, org, in.Start, in.End, strings.TrimSpace(in.Reason)).Scan(&res.BlackoutID); err != nil {
		return res, err
	}
	for _, r := range FreeRanges(in.Start, in.End, covered) {
		if _, err := tx.Exec(ctx, `
INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
VALUES ($1, $2, 'blackout', $3, tstzrange($4, $5, '[)'))`, in.CourtID, org, res.BlackoutID, r[0], r[1]); err != nil {
			return res, err
		}
		res.InsertedRanges++
	}
	ev := audit.Event{OrganizationID: org, ActorID: in.ActorID, Action: audit.CourtBlackout, TargetType: "court_blackout", TargetID: res.BlackoutID,
		Reason: "court blackout created: " + strings.TrimSpace(in.Reason),
		Detail: map[string]any{"court_id": in.CourtID, "starts_at": in.Start.UTC(), "ends_at": in.End.UTC(), "conflicts": len(res.ConflictSourceIDs), "cancel_requested": in.CancelRequested}}
	if in.ActorID == "" {
		ev.System, ev.Reason = true, ev.Reason+" (no actor known)"
	}
	return res, audit.Record(ctx, tx, ev)
}

// LiftBlackout reopens the court: it records who lifted the blackout and why, and deletes the occupancy rows the
// blackout owns that end after now (rows that ended are kept as history; rows of bookings and other sources are never
// touched). The court row lock is the one ApplyBlackout and holds take, so a lift and a hold on the freed interval
// have one outcome. A blackout that is already lifted or has ended cannot be lifted.
func LiftBlackout(ctx context.Context, tx pgx.Tx, actorID, blackoutID, reason string, now time.Time) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ErrReasonRequired
	}
	var courtID, org string
	err := tx.QueryRow(ctx, `SELECT court_id::text, organization_id::text FROM court_blackouts WHERE id = $1`, blackoutID).Scan(&courtID, &org)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrBlackoutNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM courts WHERE id = $1 FOR UPDATE`, courtID); err != nil {
		return err
	}
	var lifted bool
	var end time.Time
	if err := tx.QueryRow(ctx, `SELECT lifted_at IS NOT NULL, upper(during) FROM court_blackouts WHERE id = $1`, blackoutID).Scan(&lifted, &end); err != nil {
		return err
	}
	switch {
	case lifted:
		return ErrBlackoutLifted
	case !end.After(now):
		return ErrBlackoutEnded
	}
	if _, err := tx.Exec(ctx, `UPDATE court_blackouts SET lifted_at = $2, lifted_by = $3, lift_reason = $4 WHERE id = $1`, blackoutID, now, actorID, reason); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM court_occupancy WHERE source_type = 'blackout' AND source_id = $1 AND upper(during) > $2`, blackoutID, now); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Event{OrganizationID: org, ActorID: actorID, Action: audit.CourtBlackoutLift, TargetType: "court_blackout", TargetID: blackoutID,
		Reason: "court blackout lifted: " + reason, Detail: map[string]any{"court_id": courtID}})
}

// CoverBlackout blocks every part of the blackout's interval that nothing else occupies: after the bookings inside a
// closure are cancelled their time is free, and without this a hold could take it during the closure. It takes the
// court row lock like ApplyBlackout, so holds wait. Rows of other sources are never touched. A lifted blackout, or
// one that has ended, is refused. It returns the number of rows inserted.
func CoverBlackout(ctx context.Context, tx pgx.Tx, blackoutID string, now time.Time) (int, error) {
	var courtID, org string
	err := tx.QueryRow(ctx, `SELECT court_id::text, organization_id::text FROM court_blackouts WHERE id = $1`, blackoutID).Scan(&courtID, &org)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrBlackoutNotFound
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM courts WHERE id = $1 FOR UPDATE`, courtID); err != nil {
		return 0, err
	}
	var lifted bool
	var lo, hi time.Time
	if err := tx.QueryRow(ctx, `SELECT lifted_at IS NOT NULL, lower(during), upper(during) FROM court_blackouts WHERE id = $1`, blackoutID).Scan(&lifted, &lo, &hi); err != nil {
		return 0, err
	}
	switch {
	case lifted:
		return 0, ErrBlackoutLifted
	case !hi.After(now):
		return 0, ErrBlackoutEnded
	}
	rows, err := tx.Query(ctx, `SELECT lower(during), upper(during) FROM court_occupancy WHERE court_id = $1 AND during && tstzrange($2, $3, '[)')`, courtID, lo, hi)
	if err != nil {
		return 0, err
	}
	var covered [][2]time.Time
	for rows.Next() {
		var a, b time.Time
		if err := rows.Scan(&a, &b); err != nil {
			rows.Close()
			return 0, err
		}
		covered = append(covered, [2]time.Time{a, b})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, r := range FreeRanges(lo, hi, covered) {
		if _, err := tx.Exec(ctx, `
INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
VALUES ($1, $2, 'blackout', $3, tstzrange($4, $5, '[)'))`, courtID, org, blackoutID, r[0], r[1]); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
