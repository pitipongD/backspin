package occupancy

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Errors returned by ApplyBlackout.
var (
	ErrCourtNotFound   = errors.New("occupancy: court not found")
	ErrReasonRequired  = errors.New("occupancy: a blackout needs a reason")
	ErrInvalidInterval = errors.New("occupancy: interval must have start before end")
)

// BlackoutInput closes a court for maintenance over [Start, End).
type BlackoutInput struct {
	CourtID, Reason string
	Start, End, Now time.Time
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

	expired, err := tx.Query(ctx, `
DELETE FROM court_occupancy WHERE court_id = $1 AND hold_expires_at IS NOT NULL AND hold_expires_at < $2
  AND during && tstzrange($3, $4, '[)') RETURNING source_id::text`, in.CourtID, in.Now, in.Start, in.End)
	if err != nil {
		return res, err
	}
	for expired.Next() {
		var s string
		if err := expired.Scan(&s); err != nil {
			expired.Close()
			return res, err
		}
		res.ExpiredSourceIDs = append(res.ExpiredSourceIDs, s)
	}
	expired.Close()
	if err := expired.Err(); err != nil {
		return res, err
	}

	rows, err := tx.Query(ctx, `
SELECT lower(during), upper(during), source_type, source_id::text FROM court_occupancy
WHERE court_id = $1 AND during && tstzrange($2, $3, '[)')`, in.CourtID, in.Start, in.End)
	if err != nil {
		return res, err
	}
	var covered [][2]time.Time
	seen := map[string]bool{}
	for rows.Next() {
		var lo, hi time.Time
		var typ, src string
		if err := rows.Scan(&lo, &hi, &typ, &src); err != nil {
			rows.Close()
			return res, err
		}
		covered = append(covered, [2]time.Time{lo, hi})
		if typ != "blackout" && !seen[src] {
			seen[src] = true
			res.ConflictSourceIDs = append(res.ConflictSourceIDs, src)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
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
	return res, nil
}
