package membership

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/audit"
	"backspin/backend/internal/platform/database"
)

// MyInvitationsLimit caps the invitee's own list (provisional, slice 57).
const MyInvitationsLimit = 50

// MyInvitation is one pending invitation addressed to the caller's verified email. It carries the organization's
// display name and nothing about the inviter or about anyone else.
type MyInvitation struct {
	ID, OrganizationID, OrganizationName, Role, VenueID string
	Functions                                           []string
	CreatedAt, ExpiresAt                                time.Time
}

// Accepted is the membership an accepted invitation gave.
type Accepted struct {
	MembershipID, OrganizationID, Role, VenueID string
	Functions                                   []string
}

// verifiedEmailOf is the condition shared by both functions: the invitation is addressed to the verified email of the
// user. It repeats what the invitee policies of migration 0030 already enforce, because the caller may also be a
// member of other organizations whose invitations the first policy lets them see.
const verifiedEmailOf = `i.email_normalized = (SELECT u.email_normalized FROM users u WHERE u.id = $2 AND u.email_verified_at IS NOT NULL)`

// ListMyInvitations lists the unexpired pending invitations addressed to the user's verified email, newest first
// (slice 57). tx is a tenant transaction of that user; no organization is needed.
func ListMyInvitations(ctx context.Context, tx pgx.Tx, userID string, now time.Time) ([]MyInvitation, error) {
	if !database.IsUUID(userID) {
		return nil, ErrNotFound
	}
	rows, err := tx.Query(ctx, `
SELECT i.id::text, i.organization_id::text, o.display_name, i.role, COALESCE(i.venue_id::text, ''), i.functions, i.created_at, i.expires_at
FROM invitations i JOIN organizations o ON o.id = i.organization_id
WHERE i.status = 'pending' AND i.expires_at > $1 AND `+verifiedEmailOf+`
ORDER BY i.created_at DESC, i.id LIMIT $3`, now, userID, MyInvitationsLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MyInvitation{}
	for rows.Next() {
		var m MyInvitation
		if err := rows.Scan(&m.ID, &m.OrganizationID, &m.OrganizationName, &m.Role, &m.VenueID, &m.Functions, &m.CreatedAt, &m.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// AcceptInvitation turns an invitation addressed to the user's verified email into the membership it offers: the
// same role, venue and functions, no expiry, granted by the inviter (slice 57). Every refusal (no such invitation,
// not addressed to the user, expired, already accepted, unverified email) is ErrNotFound, so the answer cannot be
// used to probe invitations. The invitation row is locked first, so two simultaneous accepts make one membership.
// The organization of the membership is widened into this transaction's context from the row the database showed to
// this user, never from the request. If the user already holds that exact active membership (same role and venue),
// the invitation is still marked accepted and that membership is returned unchanged. tx is a tenant transaction of the
// user.
func AcceptInvitation(ctx context.Context, tx pgx.Tx, userID, invitationID string, now time.Time) (Accepted, error) {
	if !database.IsUUID(userID) || !database.IsUUID(invitationID) {
		return Accepted{}, ErrNotFound
	}
	var org, role, venue, inviter string
	var fns []string
	err := tx.QueryRow(ctx, `
SELECT i.organization_id::text, i.role, COALESCE(i.venue_id::text, ''), i.functions, i.invited_by::text
FROM invitations i
WHERE i.id = $1 AND i.status = 'pending' AND i.expires_at > $3 AND `+verifiedEmailOf+`
FOR UPDATE OF i`, invitationID, userID, now).Scan(&org, &role, &venue, &fns, &inviter)
	if errors.Is(err, pgx.ErrNoRows) {
		return Accepted{}, ErrNotFound
	}
	if err != nil {
		return Accepted{}, err
	}
	if err := widenToOrganization(ctx, tx, org); err != nil {
		return Accepted{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE invitations SET status = 'accepted' WHERE id = $1`, invitationID); err != nil {
		return Accepted{}, err
	}
	var v any
	if venue != "" {
		v = venue
	}
	var mid string
	err = tx.QueryRow(ctx, `
INSERT INTO memberships (user_id, organization_id, role, venue_id, functions, granted_by, granted_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (user_id, organization_id, role, COALESCE(venue_id, '00000000-0000-0000-0000-000000000000')) WHERE status = 'active' DO NOTHING
RETURNING id::text`, userID, org, role, v, fns, inviter, now).Scan(&mid)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
SELECT id::text FROM memberships
WHERE user_id = $1 AND organization_id = $2 AND role = $3 AND venue_id IS NOT DISTINCT FROM $4::uuid AND status = 'active'`,
			userID, org, role, v).Scan(&mid)
	}
	if err != nil {
		return Accepted{}, dbErr(err)
	}
	if err := audit.Record(ctx, tx, audit.Event{OrganizationID: org, ActorID: userID, Action: audit.InvitationAccept,
		TargetType: "invitation", TargetID: invitationID, Reason: "invitation accepted", At: now,
		Detail: map[string]any{"role": role, "venue_id": venue, "functions": fns, "membership_id": mid}}); err != nil {
		return Accepted{}, err
	}
	return Accepted{MembershipID: mid, OrganizationID: org, Role: role, VenueID: venue, Functions: fns}, nil
}
