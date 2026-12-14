// Package pricing resolves court prices from versioned rules (T1-REQ-006, BR-005, DR-28). Resolve and
// ValidatePublish are pure; Publish and LoadPublished read and write price_rules inside a tenant transaction.
//
// All amounts are integer minor units. Percent discounts, promotions, member benefits, taxes and fees are not part
// of slice 1: this package prices court time only and a quote is not persisted here (item 8).
package pricing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/audit"
)

// Errors returned by this package.
var (
	ErrNoRule           = errors.New("pricing: no price rule covers the interval")
	ErrInvalidInterval  = errors.New("pricing: interval must be a whole number of minutes with start before end")
	ErrCurrencyMismatch = errors.New("pricing: rules of one quote use different currencies")
	ErrInvalidRule      = errors.New("pricing: invalid price rule")
	ErrOverlap          = errors.New("pricing: overlaps a published rule of the same specificity")
)

// Rule prices PerMinutes of court time between FromMinute (inclusive) and ToMinute (exclusive, local minutes of
// the day) on the weekdays in WeekdayMask (bit 0 = Sunday). A rule with CourtID applies to that court only; a rule
// with both DateFrom and DateTo applies only on those venue-local dates (inclusive).
type Rule struct {
	ID, VenueID, CourtID, OrganizationID string
	Version                              int
	WeekdayMask                          int
	FromMinute, ToMinute                 int
	DateFrom, DateTo                     *time.Time
	AmountMinor                          int64
	Currency                             string
	PerMinutes                           int
	// PublishedBy is who publishes the rule, for the audit event; empty records a system event (identity not built).
	PublishedBy string
}

// Line is one priced segment of a quote: consecutive minutes won by the same rule.
type Line struct {
	RuleID      string
	From, To    time.Time
	Minutes     int
	AmountMinor int64
	Currency    string
}

// specificity ranks rules for DR-28. Ruling for the case DR-28 leaves open: a court rule always beats a venue rule,
// and only then does an explicit date range beat a weekly pattern, so a court weekly rule beats a venue holiday rule.
func (r Rule) specificity() int {
	s := 0
	if r.CourtID != "" {
		s += 2
	}
	if r.DateFrom != nil && r.DateTo != nil {
		s++
	}
	return s
}

func (r Rule) matches(court string, localDate time.Time, weekday, minute int) bool {
	if r.CourtID != "" && r.CourtID != court {
		return false
	}
	if r.WeekdayMask&(1<<weekday) == 0 || minute < r.FromMinute || minute >= r.ToMinute {
		return false
	}
	if r.DateFrom != nil && r.DateTo != nil && (localDate.Before(*r.DateFrom) || localDate.After(*r.DateTo)) {
		return false
	}
	return true
}

// Resolve prices [start, end) on a court. Every minute is priced by the most specific matching rule (DR-28); the
// interval is split where the winning rule changes (for example at an 18:00 band boundary) and one line is
// returned per segment. A minute no rule covers is an error, never a free minute. Each line is rounded half up to
// a whole minor unit; the rounding mode is a provisional choice until finance decides DR-07.
func Resolve(rules []Rule, court string, start, end time.Time, tz *time.Location) ([]Line, int64, error) {
	if !start.Before(end) || start.Second() != 0 || start.Nanosecond() != 0 || end.Second() != 0 || end.Nanosecond() != 0 {
		return nil, 0, ErrInvalidInterval
	}
	var lines []Line
	var cur *Rule
	var segStart time.Time
	flush := func(until time.Time) error {
		if cur == nil {
			return nil
		}
		minutes := int(until.Sub(segStart) / time.Minute)
		amount := roundHalfUp(cur.AmountMinor*int64(minutes), int64(cur.PerMinutes))
		lines = append(lines, Line{RuleID: cur.ID, From: segStart, To: until, Minutes: minutes, AmountMinor: amount, Currency: cur.Currency})
		return nil
	}
	for t := start; t.Before(end); t = t.Add(time.Minute) {
		local := t.In(tz)
		date := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
		weekday, minute := int(local.Weekday()), local.Hour()*60+local.Minute()
		var winner *Rule
		for i := range rules {
			r := &rules[i]
			if !r.matches(court, date, weekday, minute) {
				continue
			}
			switch {
			case winner == nil || r.specificity() > winner.specificity():
				winner = r
			case r.specificity() == winner.specificity() && r.ID != winner.ID:
				return nil, 0, fmt.Errorf("%w: rules %s and %s", ErrOverlap, winner.ID, r.ID)
			}
		}
		if winner == nil {
			return nil, 0, ErrNoRule
		}
		if cur == nil || winner.ID != cur.ID {
			if err := flush(t); err != nil {
				return nil, 0, err
			}
			cur, segStart = winner, t
		}
	}
	_ = flush(end)
	var total int64
	for _, l := range lines {
		if l.Currency != lines[0].Currency {
			return nil, 0, ErrCurrencyMismatch
		}
		total += l.AmountMinor
	}
	return lines, total, nil
}

func roundHalfUp(num, den int64) int64 { return (2*num + den) / (2 * den) }

// ValidatePublish checks a candidate rule before it is published against the venue's published rules: a
// well-formed rule, non-negative amount (T1-AC-098), and no overlap with a rule of equal specificity (DR-28).
func ValidatePublish(existing []Rule, c Rule) error {
	switch {
	case c.AmountMinor < 0:
		return fmt.Errorf("%w: negative amount", ErrInvalidRule)
	case c.WeekdayMask < 1 || c.WeekdayMask > 127:
		return fmt.Errorf("%w: weekday mask", ErrInvalidRule)
	case c.FromMinute < 0 || c.ToMinute > 1440 || c.FromMinute >= c.ToMinute:
		return fmt.Errorf("%w: time window", ErrInvalidRule)
	case c.PerMinutes <= 0 || len(c.Currency) != 3:
		return fmt.Errorf("%w: unit or currency", ErrInvalidRule)
	case (c.DateFrom == nil) != (c.DateTo == nil) || (c.DateFrom != nil && c.DateTo.Before(*c.DateFrom)):
		return fmt.Errorf("%w: date range", ErrInvalidRule)
	}
	for _, e := range existing {
		if e.ID == c.ID || e.specificity() != c.specificity() || e.CourtID != c.CourtID {
			continue
		}
		if e.WeekdayMask&c.WeekdayMask == 0 || e.FromMinute >= c.ToMinute || c.FromMinute >= e.ToMinute {
			continue
		}
		if c.DateFrom != nil && (e.DateTo.Before(*c.DateFrom) || c.DateTo.Before(*e.DateFrom)) {
			continue
		}
		return fmt.Errorf("%w: %s", ErrOverlap, e.ID)
	}
	return nil
}

// LoadPublished returns the venue's published rules.
func LoadPublished(ctx context.Context, tx pgx.Tx, venueID string) ([]Rule, error) {
	rows, err := tx.Query(ctx, `
SELECT id, venue_id, COALESCE(court_id::text, ''), organization_id, version, weekday_mask, from_minute, to_minute,
       date_from, date_to, amount_minor, currency, per_minutes
FROM price_rules WHERE venue_id = $1 AND status = 'published' ORDER BY created_at, id`, venueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Rule
	for rows.Next() {
		var r Rule
		if err := rows.Scan(&r.ID, &r.VenueID, &r.CourtID, &r.OrganizationID, &r.Version, &r.WeekdayMask, &r.FromMinute,
			&r.ToMinute, &r.DateFrom, &r.DateTo, &r.AmountMinor, &r.Currency, &r.PerMinutes); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Publish validates a rule against the venue's published rules and stores it as published, with the next version
// number for its venue and court scope. Concurrent publishes in one venue serialise on the venue row.
func Publish(ctx context.Context, tx pgx.Tx, r Rule) (Rule, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM venues WHERE id = $1 FOR UPDATE`, r.VenueID); err != nil {
		return Rule{}, err
	}
	existing, err := LoadPublished(ctx, tx, r.VenueID)
	if err != nil {
		return Rule{}, err
	}
	if err := ValidatePublish(existing, r); err != nil {
		return Rule{}, err
	}
	var court *string
	if r.CourtID != "" {
		court = &r.CourtID
	}
	err = tx.QueryRow(ctx, `
INSERT INTO price_rules (venue_id, court_id, organization_id, version, status, weekday_mask, from_minute, to_minute,
                         date_from, date_to, amount_minor, currency, per_minutes)
VALUES ($1, $2, $3,
        (SELECT COALESCE(max(version), 0) + 1 FROM price_rules WHERE venue_id = $1 AND court_id IS NOT DISTINCT FROM $2),
        'published', $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id, version`,
		r.VenueID, court, r.OrganizationID, r.WeekdayMask, r.FromMinute, r.ToMinute, r.DateFrom, r.DateTo,
		r.AmountMinor, r.Currency, r.PerMinutes).Scan(&r.ID, &r.Version)
	if err != nil {
		return Rule{}, err
	}
	ev := audit.Event{OrganizationID: r.OrganizationID, Action: audit.PriceRulePub, TargetType: "price_rule", TargetID: r.ID, Reason: "price rule version published",
		Detail: map[string]any{"venue_id": r.VenueID, "version": r.Version, "amount_minor": r.AmountMinor, "per_minutes": r.PerMinutes, "court_scoped": r.CourtID != ""}}
	if r.PublishedBy != "" {
		ev.ActorID = r.PublishedBy
	} else {
		ev.System, ev.Reason = true, "price rule version published (no actor known: identity is not built)"
	}
	return r, audit.Record(ctx, tx, ev)
}

// Errors of Retire.
var (
	ErrRuleNotFound = errors.New("pricing: price rule not found")
	ErrRuleRetired  = errors.New("pricing: price rule is not published")
)

// Retire takes a published rule out of use: the one change the database allows to a published rule. Bookings keep
// the price they were made at; only new quotes stop using the rule. Concurrent retires and publishes in one venue
// serialise on the venue row (the lock order Publish uses). The audit event carries the actor and the reason.
func Retire(ctx context.Context, tx pgx.Tx, actorID, ruleID, reason string) (Rule, error) {
	var r Rule
	err := tx.QueryRow(ctx, `SELECT venue_id::text, organization_id::text FROM price_rules WHERE id = $1`, ruleID).Scan(&r.VenueID, &r.OrganizationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Rule{}, ErrRuleNotFound
	}
	if err != nil {
		return Rule{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM venues WHERE id = $1 FOR UPDATE`, r.VenueID); err != nil {
		return Rule{}, err
	}
	err = tx.QueryRow(ctx, `UPDATE price_rules SET status = 'retired' WHERE id = $1 AND status = 'published' RETURNING id::text, version`, ruleID).Scan(&r.ID, &r.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return Rule{}, ErrRuleRetired
	}
	if err != nil {
		return Rule{}, err
	}
	return r, audit.Record(ctx, tx, audit.Event{OrganizationID: r.OrganizationID, ActorID: actorID, Action: audit.PriceRuleRetire,
		TargetType: "price_rule", TargetID: r.ID, Reason: "price rule retired: " + reason,
		Detail: map[string]any{"venue_id": r.VenueID, "version": r.Version}})
}
