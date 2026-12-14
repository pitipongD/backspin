// Package court holds venue and court inventory rules (BR-002, T1-REQ-003): the court status machine, weekly
// operating hours and the checks that make a court bookable. Every function takes a transaction that already
// carries the tenant context (database.WithTenantTx), so row-level security applies (ADR-013). Identifiers are
// UUID strings.
package court

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// CourtStatus is the court lifecycle status (BR-002).
type CourtStatus string

// Court statuses.
const (
	StatusDraft       CourtStatus = "draft"
	StatusActive      CourtStatus = "active"
	StatusMaintenance CourtStatus = "maintenance"
	StatusSuspended   CourtStatus = "suspended"
	StatusArchived    CourtStatus = "archived"
)

// Errors returned by this package.
var (
	ErrInvalidTransition = errors.New("court: status transition not allowed")
	ErrInvalidWindows    = errors.New("court: invalid operating hours")
	ErrNotFound          = errors.New("court: not found")
	ErrArchived          = errors.New("court: archived")
	ErrHoursConflict     = errors.New("court: operating hours change conflicts with an existing change")
	ErrNotActivatable    = errors.New("court: cannot activate")
)

// ActivationError lists what a court still lacks before it can become active (T1-AC-009). Values are
// "surface", "capacity", "operating_hours", "price_rules" and "venue_published".
type ActivationError struct{ Missing []string }

// Unwrap makes errors.Is(err, ErrNotActivatable) true for an activation that lacks something.
func (e *ActivationError) Unwrap() error { return ErrNotActivatable }

func (e *ActivationError) Error() string {
	return fmt.Sprintf("court: cannot activate, missing %v", e.Missing)
}

// CanTransition reports whether from -> to is allowed. Proposed transitions (REQ-003 section 5): draft to active;
// active to and from maintenance; active to suspended and back; any non-archived status to archived; archived is
// terminal. The "no future active bookings" rule for archiving is added with the booking tables (item 8).
func CanTransition(from, to CourtStatus) bool {
	switch from {
	case StatusDraft:
		return to == StatusActive || to == StatusArchived
	case StatusActive:
		return to == StatusMaintenance || to == StatusSuspended || to == StatusArchived
	case StatusMaintenance:
		return to == StatusActive || to == StatusArchived
	case StatusSuspended:
		return to == StatusActive || to == StatusArchived
	}
	return false
}

// Window is one weekly operating window in venue-local time. Weekday 0 is Sunday. Open and Close are "15:04";
// the interval is half-open and must not cross midnight (overnight windows wait for REQ-003 OD-3).
type Window struct {
	Weekday int
	Open    string
	Close   string
}

// ValidateWindows checks that a set of windows is non-empty, well formed and non-overlapping per weekday.
// Adjacent windows (one closes when the next opens) are allowed.
func ValidateWindows(ws []Window) error {
	if len(ws) == 0 {
		return fmt.Errorf("%w: no windows", ErrInvalidWindows)
	}
	type span struct{ open, close time.Time }
	byDay := map[int][]span{}
	for _, w := range ws {
		if w.Weekday < 0 || w.Weekday > 6 {
			return fmt.Errorf("%w: weekday %d", ErrInvalidWindows, w.Weekday)
		}
		o, err1 := time.Parse("15:04", w.Open)
		c, err2 := time.Parse("15:04", w.Close)
		if err1 != nil || err2 != nil {
			return fmt.Errorf("%w: time format", ErrInvalidWindows)
		}
		if !o.Before(c) {
			return fmt.Errorf("%w: open must be before close (overnight windows are not supported yet)", ErrInvalidWindows)
		}
		byDay[w.Weekday] = append(byDay[w.Weekday], span{o, c})
	}
	for day, spans := range byDay {
		sort.Slice(spans, func(i, j int) bool { return spans[i].open.Before(spans[j].open) })
		for i := 1; i < len(spans); i++ {
			if spans[i].open.Before(spans[i-1].close) {
				return fmt.Errorf("%w: overlapping windows on weekday %d", ErrInvalidWindows, day)
			}
		}
	}
	return nil
}

// NewVenue is the input to CreateVenue. Status is one of the DR-12 venue statuses; the review flow that moves it
// is not part of slice 1, so callers (and the dev seed) set it directly.
type NewVenue struct {
	OrganizationID string
	Name           string
	Timezone       string
	Status         string
}

// Venue is a stored venue.
type Venue struct {
	ID, OrganizationID, Name, Timezone, Status string
}

// CreateVenue inserts a venue; an empty Status means draft.
func CreateVenue(ctx context.Context, tx pgx.Tx, in NewVenue) (Venue, error) {
	if _, err := time.LoadLocation(in.Timezone); err != nil {
		return Venue{}, fmt.Errorf("court: unknown timezone %q", in.Timezone)
	}
	if in.Status == "" {
		in.Status = "draft"
	}
	v := Venue{OrganizationID: in.OrganizationID, Name: in.Name, Timezone: in.Timezone, Status: in.Status}
	err := tx.QueryRow(ctx,
		`INSERT INTO venues (organization_id, name, timezone, status) VALUES ($1, $2, $3, $4) RETURNING id`,
		in.OrganizationID, in.Name, in.Timezone, in.Status).Scan(&v.ID)
	return v, err
}

// VenuePolicy holds the configurable booking values of a venue (DR-25). They are data, never constants.
type VenuePolicy struct {
	VenueID, OrganizationID string
	SlotMinutes             int
	BookingHorizonDays      int
	HoldTTLSeconds          int
	BufferMinutes           int
}

// SetVenuePolicy inserts or replaces a venue's policy values.
func SetVenuePolicy(ctx context.Context, tx pgx.Tx, p VenuePolicy) error {
	_, err := tx.Exec(ctx, `
INSERT INTO venue_policies (venue_id, organization_id, slot_minutes, booking_horizon_days, hold_ttl_seconds, buffer_minutes)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (venue_id) DO UPDATE SET slot_minutes = EXCLUDED.slot_minutes,
  booking_horizon_days = EXCLUDED.booking_horizon_days, hold_ttl_seconds = EXCLUDED.hold_ttl_seconds,
  buffer_minutes = EXCLUDED.buffer_minutes, updated_at = now()`,
		p.VenueID, p.OrganizationID, p.SlotMinutes, p.BookingHorizonDays, p.HoldTTLSeconds, p.BufferMinutes)
	return err
}

// NewCourt is the input to CreateCourt. Surface and Capacity may be empty until activation.
type NewCourt struct {
	VenueID, OrganizationID, Name, Surface string
	Capacity                               int
}

// Court is a stored court.
type Court struct {
	ID, VenueID, OrganizationID, Name string
	Status                            CourtStatus
}

// CreateCourt inserts a court in draft status.
func CreateCourt(ctx context.Context, tx pgx.Tx, in NewCourt) (Court, error) {
	c := Court{VenueID: in.VenueID, OrganizationID: in.OrganizationID, Name: in.Name, Status: StatusDraft}
	var surface *string
	if in.Surface != "" {
		surface = &in.Surface
	}
	var capacity *int
	if in.Capacity > 0 {
		capacity = &in.Capacity
	}
	err := tx.QueryRow(ctx,
		`INSERT INTO courts (venue_id, organization_id, name, surface, capacity) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		in.VenueID, in.OrganizationID, in.Name, surface, capacity).Scan(&c.ID)
	return c, err
}

// ReplaceOperatingHours closes the court's open-ended windows the day before from and inserts the new windows
// effective from that date, so history stays readable (REQ-003 section 5).
func ReplaceOperatingHours(ctx context.Context, tx pgx.Tx, courtID, orgID string, ws []Window, from time.Time) error {
	if err := ValidateWindows(ws); err != nil {
		return err
	}
	day := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	if _, err := tx.Exec(ctx,
		`UPDATE court_operating_hours SET effective_to = $2::date - 1 WHERE court_id = $1 AND effective_to IS NULL`,
		courtID, day); err != nil {
		return fmt.Errorf("court: close previous hours: %w", err)
	}
	for _, w := range ws {
		if _, err := tx.Exec(ctx,
			`INSERT INTO court_operating_hours (court_id, organization_id, weekday, local_open, local_close, effective_from)
			 VALUES ($1, $2, $3, $4::time, $5::time, $6)`,
			courtID, orgID, w.Weekday, w.Open, w.Close, day); err != nil {
			return fmt.Errorf("court: insert hours: %w", err)
		}
	}
	return nil
}

// SetCourtStatus moves a court to a new status. Activation also requires the inventory to be complete
// (T1-AC-009): surface, capacity, a published venue and operating hours in force on the venue-local date of now.
func SetCourtStatus(ctx context.Context, tx pgx.Tx, courtID string, to CourtStatus, now time.Time) error {
	var from CourtStatus
	var surface *string
	var capacity *int
	var venueStatus, tz string
	err := tx.QueryRow(ctx, `
SELECT c.status, c.surface, c.capacity, v.status, v.timezone
FROM courts c JOIN venues v ON v.id = c.venue_id AND v.organization_id = c.organization_id
WHERE c.id = $1 FOR UPDATE OF c`, courtID).Scan(&from, &surface, &capacity, &venueStatus, &tz)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !CanTransition(from, to) {
		return fmt.Errorf("%w: %s to %s", ErrInvalidTransition, from, to)
	}
	if to == StatusActive {
		var missing []string
		if surface == nil || *surface == "" {
			missing = append(missing, "surface")
		}
		if capacity == nil {
			missing = append(missing, "capacity")
		}
		if venueStatus != "published" {
			missing = append(missing, "venue_published")
		}
		loc, lerr := time.LoadLocation(tz)
		if lerr != nil {
			return lerr
		}
		local := now.In(loc)
		today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
		var hasHours bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM court_operating_hours WHERE court_id = $1
			AND effective_from <= $2 AND (effective_to IS NULL OR effective_to >= $2))`, courtID, today).Scan(&hasHours); err != nil {
			return err
		}
		if !hasHours {
			missing = append(missing, "operating_hours")
		}
		var hasPrice bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM price_rules p JOIN courts c ON c.venue_id = p.venue_id
			WHERE c.id = $1 AND p.status = 'published' AND (p.court_id IS NULL OR p.court_id = c.id))`, courtID).Scan(&hasPrice); err != nil {
			return err
		}
		if !hasPrice {
			missing = append(missing, "price_rules")
		}
		if len(missing) > 0 {
			return &ActivationError{Missing: missing}
		}
	}
	_, err = tx.Exec(ctx, `UPDATE courts SET status = $2, version = version + 1, updated_at = now() WHERE id = $1`, courtID, string(to))
	return err
}
