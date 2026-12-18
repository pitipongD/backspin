package membership

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/audit"
	"backspin/backend/internal/identity"
	"backspin/backend/internal/platform/database"
)

// Provisional numbers of slice 56, the owner's to change (listed in the change record).
const (
	// MaxPendingInvitations is how many unexpired pending invitations one organization may have.
	MaxPendingInvitations = 50
	// InvitationsListLimit caps the invitation list.
	InvitationsListLimit = 200
	// InvitationLifetime is how long an invitation stays open (T1-REQ-002 says "configured period").
	InvitationLifetime = 14 * 24 * time.Hour
)

// ErrTooManyInvitations: the organization already has the allowed number of unexpired pending invitations.
var ErrTooManyInvitations = errors.New("membership: too many pending invitations")

// Invitation is one invitation as the answers show it.
type Invitation struct {
	ID, Email, Role, VenueID, Status string
	Functions                        []string
	CreatedAt, ExpiresAt             time.Time
}

// InvitationInput is what a caller may choose: nothing about the inviter, the organization (it is in the path), the
// status or the expiry.
type InvitationInput struct {
	Email, Role, VenueID string
	Functions            []string
}

// CreateInvitation records that the organization asked a person, by verified email, to take a role (slice 56,
// T1-REQ-002). It grants nothing. Who may invite is the same authority as granting a membership (T1-AC-004): an
// owner any role, a manager staff on their own venues. An actor with no active membership in the organization is
// ErrNotFound (the same answer as an organization that does not exist). The email is never looked up against users,
// so the answer cannot reveal whether it has an account (T-03), and it is not copied into the audit event. An
// unexpired pending invitation equal in email, role, venue and functions is returned as it is, without a new row or
// event; otherwise the organization's cap is checked and a row is made. Both are decided under a lock per
// organization, so two simultaneous calls cannot both pass. tx must be a tenant transaction that includes the
// organization.
func CreateInvitation(ctx context.Context, tx pgx.Tx, actorID, organizationID string, in InvitationInput, now time.Time) (Invitation, error) {
	if !database.IsUUID(actorID) || !database.IsUUID(organizationID) {
		return Invitation{}, ErrNotFound
	}
	sc, err := readScope(ctx, tx, actorID, organizationID, now)
	if err != nil {
		return Invitation{}, err
	}
	if !sc.found {
		return Invitation{}, ErrNotFound
	}
	email, fns, err := validInvitation(in)
	if err != nil {
		return Invitation{}, err
	}
	if !sc.mayInvite(in.Role, in.VenueID, fns) {
		return Invitation{}, ErrForbidden
	}
	var venue any
	if in.VenueID != "" {
		venue = in.VenueID
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('invite:' || $1::text, 0))`, organizationID); err != nil {
		return Invitation{}, err
	}
	inv, err := scanInvitation(tx.QueryRow(ctx, `
SELECT id::text, email_normalized, role, COALESCE(venue_id::text, ''), functions, status, created_at, expires_at
FROM invitations
WHERE organization_id = $1 AND status = 'pending' AND expires_at > $2 AND email_normalized = $3 AND role = $4
  AND venue_id IS NOT DISTINCT FROM $5::uuid AND functions = $6::text[]
ORDER BY created_at, id LIMIT 1`, organizationID, now, email, in.Role, venue, fns))
	if err == nil {
		return inv, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Invitation{}, err
	}
	var pending int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM invitations WHERE organization_id = $1 AND status = 'pending' AND expires_at > $2`,
		organizationID, now).Scan(&pending); err != nil {
		return Invitation{}, err
	}
	if pending >= MaxPendingInvitations {
		return Invitation{}, ErrTooManyInvitations
	}
	expires := now.Add(InvitationLifetime)
	inv, err = scanInvitation(tx.QueryRow(ctx, `
INSERT INTO invitations (organization_id, email_normalized, role, venue_id, functions, invited_by, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id::text, email_normalized, role, COALESCE(venue_id::text, ''), functions, status, created_at, expires_at`,
		organizationID, email, in.Role, venue, fns, actorID, now, expires))
	if err != nil {
		return Invitation{}, dbErr(err)
	}
	if err := audit.Record(ctx, tx, audit.Event{OrganizationID: organizationID, ActorID: actorID, Action: audit.InvitationCreate,
		TargetType: "invitation", TargetID: inv.ID, Reason: "invitation created", At: now,
		Detail: map[string]any{"role": inv.Role, "venue_id": inv.VenueID, "functions": inv.Functions,
			"expires_at": inv.ExpiresAt.UTC().Format(time.RFC3339)}}); err != nil {
		return Invitation{}, err
	}
	return inv, nil
}

// mayInvite: an owner may invite anyone; a manager only staff on their own venues (any known function); staff
// holding staff.manage on a venue only staff there, with functions they hold themselves there and never staff.manage
// (a ruling of slice 56: nobody hands on the right to invite).
func (sc scope) mayInvite(role, venueID string, fns []string) bool {
	if sc.owner {
		return true
	}
	if role != RoleStaff {
		return false
	}
	if sc.managerVenues[venueID] {
		return true
	}
	held, ok := sc.staffFns[venueID]
	if !ok {
		return false
	}
	for _, f := range fns {
		if f == "staff.manage" || !held[f] {
			return false
		}
	}
	return true
}

// validInvitation checks the input and returns the normalized email and the functions, de-duplicated and sorted
// (so two spellings of one invitation compare equal). Only an email is accepted: T1-REQ-002 says a verified
// identifier, and this slice stores email only.
func validInvitation(in InvitationInput) (email string, fns []string, err error) {
	kind, email, nerr := identity.NormalizeIdentifier(in.Email)
	if nerr != nil || kind != identity.KindEmail {
		return "", nil, ErrInvalid
	}
	switch in.Role {
	case RoleOwner:
		if in.VenueID != "" || len(in.Functions) != 0 {
			return "", nil, ErrInvalid
		}
	case RoleManager:
		if !database.IsUUID(in.VenueID) || len(in.Functions) != 0 {
			return "", nil, ErrInvalid
		}
	case RoleStaff:
		if !database.IsUUID(in.VenueID) {
			return "", nil, ErrInvalid
		}
	default:
		return "", nil, ErrInvalid
	}
	seen := map[string]bool{}
	fns = []string{}
	for _, f := range in.Functions {
		if !knownFunction(f) {
			return "", nil, ErrInvalid
		}
		if !seen[f] {
			seen[f] = true
			fns = append(fns, f)
		}
	}
	sort.Strings(fns)
	return email, fns, nil
}

func scanInvitation(row pgx.Row) (Invitation, error) {
	var i Invitation
	err := row.Scan(&i.ID, &i.Email, &i.Role, &i.VenueID, &i.Functions, &i.Status, &i.CreatedAt, &i.ExpiresAt)
	return i, err
}

// ListInvitations lists the unexpired pending invitations the actor may see, newest first: an owner sees all of
// them; a manager, and staff holding staff.manage, only those on the venues where they hold that right (the scope
// of ListMembers, slice 46). No active membership is ErrNotFound; a member with no right to see them is
// ErrForbidden. The email is shown because the people who may see the list may also have typed it. tx must be a
// tenant transaction that includes the organization.
func ListInvitations(ctx context.Context, tx pgx.Tx, actorID, organizationID string, now time.Time) ([]Invitation, error) {
	if !database.IsUUID(actorID) || !database.IsUUID(organizationID) {
		return nil, ErrNotFound
	}
	sc, err := readScope(ctx, tx, actorID, organizationID, now)
	if err != nil {
		return nil, err
	}
	switch {
	case !sc.found:
		return nil, ErrNotFound
	case !sc.owner && len(sc.viewVenues) == 0:
		return nil, ErrForbidden
	}
	rows, err := tx.Query(ctx, `
SELECT id::text, email_normalized, role, COALESCE(venue_id::text, ''), functions, status, created_at, expires_at
FROM invitations
WHERE organization_id = $1 AND status = 'pending' AND expires_at > $2 AND ($3 OR venue_id = ANY($4::uuid[]))
ORDER BY created_at DESC, id LIMIT $5`, organizationID, now, sc.owner, sc.viewVenues, InvitationsListLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Invitation{}
	for rows.Next() {
		i, err := scanInvitation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}
