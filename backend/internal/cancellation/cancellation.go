// Package cancellation holds versioned venue cancellation policies (BR-007, T1-REQ-006). A published version is
// immutable; a change is a new version selected by its effective date (T1-AC-254). Bookings copy the version in force
// into their policy snapshot (T1-AC-100), and refunds are calculated from that snapshot only.
package cancellation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/audit"
)

// ErrInvalidPolicy is returned for a policy that fails Validate.
var ErrInvalidPolicy = errors.New("cancellation: invalid policy")

// NotDefined is the snapshot stored on a booking made while its venue had no published policy.
var NotDefined = json.RawMessage(`"not_defined"`)

// Tier says: when at least MinHoursBefore whole hours remain before the start, RefundPercent of the amount paid is
// refunded to the customer.
type Tier struct {
	MinHoursBefore int `json:"min_hours_before"`
	RefundPercent  int `json:"refund_percent"`
}

// Policy is one version of a venue's cancellation policy. CustomerTiers are ordered by MinHoursBefore, highest first.
type Policy struct {
	ID, VenueID, OrganizationID string
	Version                     int
	EffectiveFrom               time.Time
	CustomerTiers               []Tier
	VenueCancelRefundPercent    int
	// RescheduleLimit and RescheduleNoticeHours are both set or both nil (nil: the venue offers no reschedule).
	RescheduleLimit, RescheduleNoticeHours *int
	// CheckInOpensMinutes is how many minutes before the start check-in opens; CheckInClosesMinutes how many minutes
	// after the start it closes. Both set or both nil (nil: no configured window).
	CheckInOpensMinutes, CheckInClosesMinutes *int
	// PublishedBy is who publishes the version, for the audit event. Empty means no actor is known (identity is not
	// built, DR-04): the event is then recorded as a system event whose reason says so.
	PublishedBy string
}

// HasCheckInWindow reports whether the policy defines a check-in window.
func (p Policy) HasCheckInWindow() bool {
	return p.CheckInOpensMinutes != nil && p.CheckInClosesMinutes != nil
}

// CanReschedule reports whether a booking under this policy may be rescheduled at all.
func (p Policy) CanReschedule() bool {
	return p.RescheduleLimit != nil && p.RescheduleNoticeHours != nil && *p.RescheduleLimit > 0
}

// Validate checks tier order and ranges.
func Validate(p Policy) error {
	if len(p.CustomerTiers) == 0 {
		return fmt.Errorf("%w: at least one tier", ErrInvalidPolicy)
	}
	for i, t := range p.CustomerTiers {
		if t.MinHoursBefore < 0 || t.RefundPercent < 0 || t.RefundPercent > 100 {
			return fmt.Errorf("%w: tier %d out of range", ErrInvalidPolicy, i)
		}
		if i > 0 && t.MinHoursBefore >= p.CustomerTiers[i-1].MinHoursBefore {
			return fmt.Errorf("%w: tiers must be strictly descending by hours", ErrInvalidPolicy)
		}
	}
	if p.VenueCancelRefundPercent < 0 || p.VenueCancelRefundPercent > 100 {
		return fmt.Errorf("%w: venue percent out of range", ErrInvalidPolicy)
	}
	if (p.RescheduleLimit == nil) != (p.RescheduleNoticeHours == nil) {
		return fmt.Errorf("%w: reschedule limit and notice are set together", ErrInvalidPolicy)
	}
	if p.RescheduleLimit != nil && (*p.RescheduleLimit < 0 || *p.RescheduleNoticeHours < 0) {
		return fmt.Errorf("%w: reschedule values must not be negative", ErrInvalidPolicy)
	}
	if (p.CheckInOpensMinutes == nil) != (p.CheckInClosesMinutes == nil) {
		return fmt.Errorf("%w: check-in window opens and closes are set together", ErrInvalidPolicy)
	}
	if p.CheckInOpensMinutes != nil && (*p.CheckInOpensMinutes < 0 || *p.CheckInClosesMinutes < 0) {
		return fmt.Errorf("%w: check-in window values must not be negative", ErrInvalidPolicy)
	}
	return nil
}

type snapshot struct {
	ID                       string `json:"policy_id"`
	Version                  int    `json:"version"`
	CustomerTiers            []Tier `json:"customer_tiers"`
	VenueCancelRefundPercent int    `json:"venue_cancel_refund_percent"`
	RescheduleLimit          *int   `json:"reschedule_limit,omitempty"`
	RescheduleNoticeHours    *int   `json:"reschedule_notice_hours,omitempty"`
	CheckInOpensMinutes      *int   `json:"check_in_opens_minutes_before,omitempty"`
	CheckInClosesMinutes     *int   `json:"check_in_closes_minutes_after,omitempty"`
}

// Snapshot is the JSON stored in bookings.policy_snapshot.cancellation.
func (p Policy) Snapshot() json.RawMessage {
	b, _ := json.Marshal(snapshot{ID: p.ID, Version: p.Version, CustomerTiers: p.CustomerTiers, VenueCancelRefundPercent: p.VenueCancelRefundPercent,
		RescheduleLimit: p.RescheduleLimit, RescheduleNoticeHours: p.RescheduleNoticeHours,
		CheckInOpensMinutes: p.CheckInOpensMinutes, CheckInClosesMinutes: p.CheckInClosesMinutes})
	return b
}

// ParseSnapshot reads a stored snapshot. The NotDefined marker gives a nil policy and no error.
func ParseSnapshot(raw json.RawMessage) (*Policy, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if s == "not_defined" {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: unknown snapshot marker %q", ErrInvalidPolicy, s)
	}
	var sn snapshot
	if err := json.Unmarshal(raw, &sn); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPolicy, err)
	}
	p := Policy{ID: sn.ID, Version: sn.Version, CustomerTiers: sn.CustomerTiers, VenueCancelRefundPercent: sn.VenueCancelRefundPercent,
		RescheduleLimit: sn.RescheduleLimit, RescheduleNoticeHours: sn.RescheduleNoticeHours,
		CheckInOpensMinutes: sn.CheckInOpensMinutes, CheckInClosesMinutes: sn.CheckInClosesMinutes}
	if p.Version <= 0 {
		return nil, fmt.Errorf("%w: snapshot has no version", ErrInvalidPolicy)
	}
	if err := Validate(p); err != nil {
		return nil, err
	}
	return &p, nil
}

// Publish stores p as the next version of its venue's policy. Concurrent publishes serialise on the venue row. A zero
// EffectiveFrom means now.
func Publish(ctx context.Context, tx pgx.Tx, p Policy) (Policy, error) {
	if err := Validate(p); err != nil {
		return Policy{}, err
	}
	if p.EffectiveFrom.IsZero() {
		p.EffectiveFrom = time.Now()
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM venues WHERE id = $1 FOR UPDATE`, p.VenueID); err != nil {
		return Policy{}, err
	}
	tiers, _ := json.Marshal(p.CustomerTiers)
	err := tx.QueryRow(ctx, `
INSERT INTO cancellation_policies (organization_id, venue_id, version, status, effective_from, customer_tiers, venue_cancel_refund_percent, reschedule_limit, reschedule_min_notice_hours, check_in_opens_minutes_before, check_in_closes_minutes_after)
VALUES ($1, $2, (SELECT COALESCE(max(version), 0) + 1 FROM cancellation_policies WHERE venue_id = $2), 'published', $3, $4, $5, $6, $7, $8, $9)
RETURNING id::text, version`, p.OrganizationID, p.VenueID, p.EffectiveFrom, tiers, p.VenueCancelRefundPercent, p.RescheduleLimit, p.RescheduleNoticeHours, p.CheckInOpensMinutes, p.CheckInClosesMinutes).Scan(&p.ID, &p.Version)
	if err != nil {
		return Policy{}, err
	}
	ev := audit.Event{OrganizationID: p.OrganizationID, Action: audit.PolicyPublish, TargetType: "cancellation_policy", TargetID: p.ID,
		Reason: "cancellation policy version published", Detail: map[string]any{"venue_id": p.VenueID, "version": p.Version, "effective_from": p.EffectiveFrom.UTC()}}
	if p.PublishedBy != "" {
		ev.ActorID = p.PublishedBy
	} else {
		ev.System, ev.Reason = true, "cancellation policy version published (no actor known: identity is not built)"
	}
	return p, audit.Record(ctx, tx, ev)
}

// LoadPublished returns the latest version whose effective date is not after at, or nil when there is none.
func LoadPublished(ctx context.Context, tx pgx.Tx, venueID string, at time.Time) (*Policy, error) {
	return loadOne(ctx, tx, `effective_from <= $2`, `version DESC`, venueID, at)
}

// LoadScheduled returns the earliest published version whose effective date is later than after, or nil when none is.
func LoadScheduled(ctx context.Context, tx pgx.Tx, venueID string, after time.Time) (*Policy, error) {
	return loadOne(ctx, tx, `effective_from > $2`, `version ASC`, venueID, after)
}

func loadOne(ctx context.Context, tx pgx.Tx, cond, order, venueID string, at time.Time) (*Policy, error) {
	var p Policy
	var tiers []byte
	err := tx.QueryRow(ctx, `
SELECT id::text, venue_id::text, organization_id::text, version, effective_from, customer_tiers, venue_cancel_refund_percent, reschedule_limit, reschedule_min_notice_hours,
  check_in_opens_minutes_before, check_in_closes_minutes_after
FROM cancellation_policies
WHERE venue_id = $1 AND status = 'published' AND `+cond+`
ORDER BY `+order+` LIMIT 1`, venueID, at).Scan(&p.ID, &p.VenueID, &p.OrganizationID, &p.Version, &p.EffectiveFrom, &tiers, &p.VenueCancelRefundPercent, &p.RescheduleLimit, &p.RescheduleNoticeHours,
		&p.CheckInOpensMinutes, &p.CheckInClosesMinutes)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(tiers, &p.CustomerTiers); err != nil {
		return nil, err
	}
	return &p, nil
}
