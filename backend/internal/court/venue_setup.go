package court

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/audit"
)

// Venue lifecycle behind the venue routes (slice 30, T1-REQ-002). Every function takes a tenant transaction, locks the
// venue row, checks one rule set, writes, raises version by one and records one audit event in the same transaction.
// Approval, rejection and suspension (a platform reviewer, REQ-022) are not offered here, but the transition table
// below is complete so that slice can reuse it.

var (
	ErrVenueNotFound        = errors.New("court: venue not found")
	ErrVenueTransition      = errors.New("court: venue status change not allowed")
	ErrVenueVersionConflict = errors.New("court: venue version conflict")
	ErrVenueNotReady        = errors.New("court: venue not ready")
	ErrVenueInvalid         = errors.New("court: invalid venue input")
)

const maxVenueName = 120

// VenueView is a venue with its policy values.
type VenueView struct {
	ID, OrganizationID, Name, Timezone, Status string
	Version                                    int
	Policy                                     VenuePolicy
}

// NewVenueDraft is the input to CreateVenueDraft.
type NewVenueDraft struct {
	OrganizationID, Name, Timezone string
	Policy                         VenuePolicy
}

// VenueEdit lists the fields an edit may change; nil leaves a field alone.
type VenueEdit struct {
	Name, Timezone                                                 *string
	SlotMinutes, BookingHorizonDays, HoldTTLSeconds, BufferMinutes *int
}

// VenueNotReadyError says what a venue still lacks for a submit ("courts") or a publish ("active_court").
type VenueNotReadyError struct{ Missing []string }

func (e *VenueNotReadyError) Error() string {
	return fmt.Sprintf("court: venue not ready, missing %v", e.Missing)
}
func (e *VenueNotReadyError) Is(target error) bool { return target == ErrVenueNotReady }

var venueTransitions = map[string][]string{
	"draft":          {"pending_review"},
	"pending_review": {"approved", "rejected"},
	"rejected":       {"draft"},
	"approved":       {"published", "suspended", "pending_review"},
	"published":      {"unpublished", "suspended", "pending_review"},
	"unpublished":    {"published", "suspended", "pending_review"},
	"suspended":      {"unpublished"},
}

// VenueCanTransition reports whether from -> to is in the T1-REQ-002 section 5 table; every other pair is invalid.
func VenueCanTransition(from, to string) bool {
	for _, t := range venueTransitions[from] {
		if t == to {
			return true
		}
	}
	return false
}

// ValidateTimezone accepts only IANA names the runtime can load (T1-AC-082); empty, Local and path tricks are refused.
func ValidateTimezone(name string) error {
	if name == "" || len(name) > 64 || name == "Local" || strings.ContainsAny(name, " \t\\") || strings.Contains(name, "..") {
		return fmt.Errorf("%w: timezone", ErrVenueInvalid)
	}
	if _, err := time.LoadLocation(name); err != nil {
		return fmt.Errorf("%w: timezone", ErrVenueInvalid)
	}
	return nil
}

// ValidateVenuePolicy checks the bounds of the four policy values and names the first field out of bounds.
func ValidateVenuePolicy(p VenuePolicy) (string, error) {
	switch {
	case p.SlotMinutes < 15 || p.SlotMinutes > 240:
		return "slot_minutes", fmt.Errorf("%w: slot_minutes", ErrVenueInvalid)
	case p.BookingHorizonDays < 1 || p.BookingHorizonDays > 365:
		return "booking_horizon_days", fmt.Errorf("%w: booking_horizon_days", ErrVenueInvalid)
	case p.HoldTTLSeconds < 60 || p.HoldTTLSeconds > 3600:
		return "hold_ttl_seconds", fmt.Errorf("%w: hold_ttl_seconds", ErrVenueInvalid)
	case p.BufferMinutes < 0 || p.BufferMinutes > 120:
		return "buffer_minutes", fmt.Errorf("%w: buffer_minutes", ErrVenueInvalid)
	}
	return "", nil
}

func validVenueName(name string) bool {
	return strings.TrimSpace(name) != "" && utf8.RuneCountInString(strings.TrimSpace(name)) <= maxVenueName
}

// CreateVenueDraft inserts a draft venue and its policy in the caller's transaction and records venue.create.
func CreateVenueDraft(ctx context.Context, tx pgx.Tx, actorID string, in NewVenueDraft) (VenueView, error) {
	if !validVenueName(in.Name) {
		return VenueView{}, fmt.Errorf("%w: name", ErrVenueInvalid)
	}
	if err := ValidateTimezone(in.Timezone); err != nil {
		return VenueView{}, err
	}
	if _, err := ValidateVenuePolicy(in.Policy); err != nil {
		return VenueView{}, err
	}
	v, err := CreateVenue(ctx, tx, NewVenue{OrganizationID: in.OrganizationID, Name: strings.TrimSpace(in.Name), Timezone: in.Timezone})
	if err != nil {
		return VenueView{}, err
	}
	pol := in.Policy
	pol.VenueID, pol.OrganizationID = v.ID, in.OrganizationID
	if err := SetVenuePolicy(ctx, tx, pol); err != nil {
		return VenueView{}, err
	}
	out := VenueView{ID: v.ID, OrganizationID: v.OrganizationID, Name: v.Name, Timezone: v.Timezone, Status: v.Status, Version: 1, Policy: pol}
	return out, audit.Record(ctx, tx, audit.Event{OrganizationID: out.OrganizationID, ActorID: actorID, Action: audit.VenueCreate, TargetType: "venue", TargetID: out.ID,
		Reason: "venue created as draft", Detail: map[string]any{"status": "draft"}})
}

const venueSelect = `
SELECT v.id::text, v.organization_id::text, v.name, v.timezone, v.status, v.version,
       COALESCE(p.slot_minutes, 0), COALESCE(p.booking_horizon_days, 0), COALESCE(p.hold_ttl_seconds, 0), COALESCE(p.buffer_minutes, 0)
FROM venues v LEFT JOIN venue_policies p ON p.venue_id = v.id WHERE v.id = $1`

func scanVenue(row pgx.Row) (VenueView, error) {
	var v VenueView
	err := row.Scan(&v.ID, &v.OrganizationID, &v.Name, &v.Timezone, &v.Status, &v.Version,
		&v.Policy.SlotMinutes, &v.Policy.BookingHorizonDays, &v.Policy.HoldTTLSeconds, &v.Policy.BufferMinutes)
	v.Policy.VenueID, v.Policy.OrganizationID = v.ID, v.OrganizationID
	return v, err
}

// LoadVenue reads a venue and its policy; an unknown or invisible id is ErrVenueNotFound.
func LoadVenue(ctx context.Context, tx pgx.Tx, venueID string) (VenueView, error) {
	v, err := scanVenue(tx.QueryRow(ctx, venueSelect, venueID))
	if errors.Is(err, pgx.ErrNoRows) {
		return VenueView{}, ErrVenueNotFound
	}
	return v, err
}

// lockVenue is LoadVenue with the row lock every write starts from.
func lockVenue(ctx context.Context, tx pgx.Tx, venueID string) (VenueView, error) {
	v, err := scanVenue(tx.QueryRow(ctx, venueSelect+` FOR UPDATE OF v`, venueID))
	if errors.Is(err, pgx.ErrNoRows) {
		return VenueView{}, ErrVenueNotFound
	}
	return v, err
}

// EditVenue changes name, timezone and policy values of a venue at the given version. The timezone may change only in
// draft or rejected (a change on an approved or published venue would need re-review, which is not built); nothing
// may change once archived.
func EditVenue(ctx context.Context, tx pgx.Tx, actorID, venueID string, version int, e VenueEdit) (VenueView, error) {
	cur, err := lockVenue(ctx, tx, venueID)
	if err != nil {
		return VenueView{}, err
	}
	if e.Name == nil && e.Timezone == nil && e.SlotMinutes == nil && e.BookingHorizonDays == nil && e.HoldTTLSeconds == nil && e.BufferMinutes == nil {
		return VenueView{}, fmt.Errorf("%w: nothing to change", ErrVenueInvalid)
	}
	next, fields := cur, []string{}
	if e.Name != nil {
		if !validVenueName(*e.Name) {
			return VenueView{}, fmt.Errorf("%w: name", ErrVenueInvalid)
		}
		next.Name = strings.TrimSpace(*e.Name)
		fields = append(fields, "name")
	}
	if e.Timezone != nil {
		if err := ValidateTimezone(*e.Timezone); err != nil {
			return VenueView{}, err
		}
		next.Timezone = *e.Timezone
		fields = append(fields, "timezone")
	}
	for _, f := range []struct {
		in   *int
		to   *int
		name string
	}{{e.SlotMinutes, &next.Policy.SlotMinutes, "slot_minutes"}, {e.BookingHorizonDays, &next.Policy.BookingHorizonDays, "booking_horizon_days"},
		{e.HoldTTLSeconds, &next.Policy.HoldTTLSeconds, "hold_ttl_seconds"}, {e.BufferMinutes, &next.Policy.BufferMinutes, "buffer_minutes"}} {
		if f.in != nil {
			*f.to = *f.in
			fields = append(fields, f.name)
		}
	}
	policyEdit := e.SlotMinutes != nil || e.BookingHorizonDays != nil || e.HoldTTLSeconds != nil || e.BufferMinutes != nil
	if policyEdit {
		if _, err := ValidateVenuePolicy(next.Policy); err != nil {
			return VenueView{}, err
		}
	}
	if cur.Version != version {
		return VenueView{}, ErrVenueVersionConflict
	}
	if cur.Status == "archived" || (e.Timezone != nil && next.Timezone != cur.Timezone && cur.Status != "draft" && cur.Status != "rejected") {
		return VenueView{}, ErrVenueTransition
	}
	// The update itself checks the version, so two edits at one version have one winner even without the row lock.
	tag, err := tx.Exec(ctx, `UPDATE venues SET name = $2, timezone = $3, version = version + 1, updated_at = now() WHERE id = $1 AND version = $4`,
		venueID, next.Name, next.Timezone, version)
	if err != nil {
		return VenueView{}, err
	}
	if tag.RowsAffected() != 1 {
		return VenueView{}, ErrVenueVersionConflict
	}
	if policyEdit {
		if err := SetVenuePolicy(ctx, tx, next.Policy); err != nil {
			return VenueView{}, err
		}
	}
	next.Version = cur.Version + 1
	return next, audit.Record(ctx, tx, audit.Event{OrganizationID: cur.OrganizationID, ActorID: actorID, Action: audit.VenueEdit, TargetType: "venue", TargetID: venueID,
		Reason: "venue edited", Detail: map[string]any{"fields": fields}})
}

func moveVenue(ctx context.Context, tx pgx.Tx, actorID, venueID, to, action string, ready func(ctx context.Context, tx pgx.Tx) error) (VenueView, error) {
	cur, err := lockVenue(ctx, tx, venueID)
	if err != nil {
		return VenueView{}, err
	}
	if !VenueCanTransition(cur.Status, to) {
		return VenueView{}, ErrVenueTransition
	}
	if ready != nil {
		if err := ready(ctx, tx); err != nil {
			return VenueView{}, err
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE venues SET status = $2, version = version + 1, updated_at = now() WHERE id = $1 AND status = $3`, venueID, to, cur.Status)
	if err != nil {
		return VenueView{}, err
	}
	if tag.RowsAffected() != 1 {
		return VenueView{}, ErrVenueTransition
	}
	out := cur
	out.Status, out.Version = to, cur.Version+1
	return out, audit.Record(ctx, tx, audit.Event{OrganizationID: cur.OrganizationID, ActorID: actorID, Action: action, TargetType: "venue", TargetID: venueID,
		Reason: "venue " + cur.Status + " to " + to, Detail: map[string]any{"from": cur.Status, "to": to}})
}

func venueHasCourt(where, missing string, venueID string) func(ctx context.Context, tx pgx.Tx) error {
	return func(ctx context.Context, tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM courts WHERE venue_id = $1 AND `+where+`)`, venueID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return &VenueNotReadyError{Missing: []string{missing}}
		}
		return nil
	}
}

// SubmitVenue moves a draft to pending_review once it has at least one court that is not archived (T1-AC-006).
func SubmitVenue(ctx context.Context, tx pgx.Tx, actorID, venueID string) (VenueView, error) {
	return moveVenue(ctx, tx, actorID, venueID, "pending_review", audit.VenueSubmit, venueHasCourt("status <> 'archived'", "courts", venueID))
}

// PublishVenue moves an approved or unpublished venue to published once it has an active court (T1-AC-007).
func PublishVenue(ctx context.Context, tx pgx.Tx, actorID, venueID string) (VenueView, error) {
	return moveVenue(ctx, tx, actorID, venueID, "published", audit.VenuePublish, venueHasCourt("status = 'active'", "active_court", venueID))
}

// UnpublishVenue moves a published venue to unpublished; new holds on its courts are refused from then on (T1-AC-081).
func UnpublishVenue(ctx context.Context, tx pgx.Tx, actorID, venueID string) (VenueView, error) {
	return moveVenue(ctx, tx, actorID, venueID, "unpublished", audit.VenueUnpublish, nil)
}
