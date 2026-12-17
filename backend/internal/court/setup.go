package court

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/audit"
)

// This file is what the staff routes call (slice 27). Each function takes the acting user, runs the existing court
// rules and writes one audit event in the same transaction, so a failed audit write fails the change. The
// functions in court.go stay as they are: the seed and the tests call them without an actor.

// CourtEdit holds the fields of a court that may change after creation. A nil field is left as it is.
type CourtEdit struct {
	Name, Surface *string
	Capacity      *int
}

// CourtView is a stored court as the routes show it.
type CourtView struct {
	ID, VenueID, OrganizationID, Name string
	Surface                           *string
	Capacity                          *int
	Status                            CourtStatus
}

type courtRow struct {
	CourtView
	timezone string
}

func loadRow(ctx context.Context, tx pgx.Tx, courtID string, lock bool) (courtRow, error) {
	q := `SELECT c.id::text, c.venue_id::text, c.organization_id::text, c.name, c.surface, c.capacity, c.status, v.timezone
FROM courts c JOIN venues v ON v.id = c.venue_id AND v.organization_id = c.organization_id WHERE c.id = $1`
	if lock {
		q += ` FOR UPDATE OF c`
	}
	var r courtRow
	err := tx.QueryRow(ctx, q, courtID).Scan(&r.ID, &r.VenueID, &r.OrganizationID, &r.Name, &r.Surface, &r.Capacity, &r.Status, &r.timezone)
	if errors.Is(err, pgx.ErrNoRows) {
		return courtRow{}, ErrNotFound
	}
	return r, err
}

// Load returns a court, or ErrNotFound when the tenant cannot see it.
func Load(ctx context.Context, tx pgx.Tx, courtID string) (CourtView, error) {
	r, err := loadRow(ctx, tx, courtID, false)
	return r.CourtView, err
}

// Create inserts a draft court and records court.create.
func Create(ctx context.Context, tx pgx.Tx, actorID string, in NewCourt) (Court, error) {
	c, err := CreateCourt(ctx, tx, in)
	if err != nil {
		return Court{}, err
	}
	return c, audit.Record(ctx, tx, audit.Event{OrganizationID: c.OrganizationID, ActorID: actorID, Action: audit.CourtCreate,
		TargetType: "court", TargetID: c.ID, Reason: "court created", Detail: map[string]any{"venue_id": c.VenueID, "name": c.Name}})
}

// Edit changes the given fields of a court that is not archived and records court.update with the old and new value
// of every field that changed. Nothing to change writes nothing.
func Edit(ctx context.Context, tx pgx.Tx, actorID, courtID string, e CourtEdit) (CourtView, error) {
	r, err := loadRow(ctx, tx, courtID, true)
	if err != nil {
		return CourtView{}, err
	}
	if r.Status == StatusArchived {
		return CourtView{}, ErrArchived
	}
	detail := map[string]any{}
	next := r.CourtView
	if e.Name != nil && *e.Name != r.Name {
		detail["name"] = map[string]any{"old": r.Name, "new": *e.Name}
		next.Name = *e.Name
	}
	if e.Surface != nil && (r.Surface == nil || *r.Surface != *e.Surface) {
		detail["surface"] = map[string]any{"old": r.Surface, "new": *e.Surface}
		next.Surface = e.Surface
	}
	if e.Capacity != nil && (r.Capacity == nil || *r.Capacity != *e.Capacity) {
		detail["capacity"] = map[string]any{"old": r.Capacity, "new": *e.Capacity}
		next.Capacity = e.Capacity
	}
	if len(detail) == 0 {
		return r.CourtView, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE courts SET name = $2, surface = $3, capacity = $4, version = version + 1, updated_at = now() WHERE id = $1`,
		courtID, next.Name, next.Surface, next.Capacity); err != nil {
		return CourtView{}, err
	}
	return next, audit.Record(ctx, tx, audit.Event{OrganizationID: r.OrganizationID, ActorID: actorID, Action: audit.CourtUpdate,
		TargetType: "court", TargetID: courtID, Reason: "court updated", Detail: detail})
}

// ChangeStatus moves a court to active, maintenance or suspended and records court.status. Archiving is refused here
// (ErrInvalidTransition): the authorization matrix leaves it to owners and managers, and nothing in this path can tell
// them from staff who hold only a function. Bookings are not touched; only new holds are refused on a court that is
// not active (the maintenance conflict rule is DR-17).
func ChangeStatus(ctx context.Context, tx pgx.Tx, actorID, courtID string, to CourtStatus, now time.Time) error {
	if to == StatusArchived {
		return fmt.Errorf("%w: archiving is not available here", ErrInvalidTransition)
	}
	r, err := loadRow(ctx, tx, courtID, true)
	if err != nil {
		return err
	}
	if err := SetCourtStatus(ctx, tx, courtID, to, now); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Event{OrganizationID: r.OrganizationID, ActorID: actorID, Action: audit.CourtStatus,
		TargetType: "court", TargetID: courtID, Reason: "court status changed", Detail: map[string]any{"from": string(r.Status), "to": string(to)}})
}

// ChangeHours replaces the court's weekly windows from a date and records court.hours_replace; it returns the date
// used. The change never rewrites the past: with windows already on record the date must be later than the
// venue-local day of now (nil means the next day); a court with no windows yet may start today (nil means today),
// so that a new court can be activated at once. Only the date part of from is used. A date on or before an existing
// window's start is ErrHoursConflict, which also covers the same change sent twice.
func ChangeHours(ctx context.Context, tx pgx.Tx, actorID, courtID string, ws []Window, from *time.Time, now time.Time) (time.Time, error) {
	if err := ValidateWindows(ws); err != nil {
		return time.Time{}, err
	}
	r, err := loadRow(ctx, tx, courtID, true)
	if err != nil {
		return time.Time{}, err
	}
	if r.Status == StatusArchived {
		return time.Time{}, ErrArchived
	}
	loc, err := time.LoadLocation(r.timezone)
	if err != nil {
		return time.Time{}, err
	}
	local := now.In(loc)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	var hasWindows bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM court_operating_hours WHERE court_id = $1)`, courtID).Scan(&hasWindows); err != nil {
		return time.Time{}, err
	}
	var date time.Time
	switch {
	case from == nil && hasWindows:
		date = today.AddDate(0, 0, 1)
	case from == nil:
		date = today
	default:
		date = time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	}
	if hasWindows && !date.After(today) || !hasWindows && date.Before(today) {
		return time.Time{}, fmt.Errorf("%w: a change starts after today (%s) in the venue's time zone", ErrInvalidWindows, today.Format("2006-01-02"))
	}
	var conflict bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM court_operating_hours WHERE court_id = $1 AND effective_from >= $2)`, courtID, date).Scan(&conflict); err != nil {
		return time.Time{}, err
	}
	if conflict {
		return time.Time{}, ErrHoursConflict
	}
	if err := ReplaceOperatingHours(ctx, tx, courtID, r.OrganizationID, ws, date); err != nil {
		return time.Time{}, err
	}
	return date, audit.Record(ctx, tx, audit.Event{OrganizationID: r.OrganizationID, ActorID: actorID, Action: audit.HoursReplace,
		TargetType: "court", TargetID: courtID, Reason: "operating hours replaced",
		Detail: map[string]any{"effective_from": date.Format("2006-01-02"), "windows": len(ws)}})
}
