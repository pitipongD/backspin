package membership

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
)

// MembersLimit caps the answer (provisional, slice 46).
const MembersLimit = 200

// Member is one active membership as the member list shows it.
type Member struct {
	ID, UserID, Email, Role, VenueID string
	Functions                        []string
	GrantedAt                        time.Time
	ExpiresAt                        *time.Time
}

// ListMembers lists the active, unexpired memberships of an organization that the actor may see (slice 46). An
// owner sees all of them. A manager, and staff holding staff.manage, see only the memberships on the venues where
// they hold that right; organization-wide rows are the owners'. No active membership in the organization is
// ErrNotFound (the same answer as an organization that does not exist); a member with no right to see members is
// ErrForbidden. tx must be a tenant transaction that includes the organization.
func ListMembers(ctx context.Context, tx pgx.Tx, actorID, organizationID string, now time.Time) ([]Member, error) {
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
	list, err := tx.Query(ctx, `
SELECT m.id::text, m.user_id::text, u.email_normalized, m.role, COALESCE(m.venue_id::text, ''), m.functions, m.granted_at, m.expires_at
FROM memberships m JOIN users u ON u.id = m.user_id
WHERE m.organization_id = $1 AND m.status = 'active' AND (m.expires_at IS NULL OR m.expires_at > $2) AND u.status = 'active'
  AND ($3 OR m.venue_id = ANY($4::uuid[]))
ORDER BY CASE m.role WHEN 'owner' THEN 0 WHEN 'manager' THEN 1 ELSE 2 END, m.venue_id NULLS FIRST, u.email_normalized, m.id
LIMIT $5`, organizationID, now, sc.owner, sc.viewVenues, MembersLimit)
	if err != nil {
		return nil, err
	}
	defer list.Close()
	out := []Member{}
	for list.Next() {
		var m Member
		if err := list.Scan(&m.ID, &m.UserID, &m.Email, &m.Role, &m.VenueID, &m.Functions, &m.GrantedAt, &m.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, list.Err()
}

// scope is what the actor holds in one organization now (see readScope).
type scope struct {
	found, owner  bool
	managerVenues map[string]bool
	// staffFns: for each venue where the actor is staff holding staff.manage, the functions they hold there.
	staffFns   map[string]map[string]bool
	viewVenues []string
}

// readScope reads what the actor holds in the organization now: whether any active, unexpired membership of an
// active user exists (found), whether one is an owner, the venues where they are a manager, the venues where they
// are staff holding staff.manage (with the functions held there), and viewVenues, the union of the last two. Shared
// by ListMembers (slice 46) and the invitation functions (slice 56). tx must be a tenant transaction that includes
// the organization.
func readScope(ctx context.Context, tx pgx.Tx, actorID, organizationID string, now time.Time) (scope, error) {
	sc := scope{managerVenues: map[string]bool{}, staffFns: map[string]map[string]bool{}, viewVenues: []string{}}
	rows, err := tx.Query(ctx, `
SELECT m.role, COALESCE(m.venue_id::text, ''), m.functions
FROM memberships m JOIN users u ON u.id = m.user_id
WHERE m.user_id = $1 AND m.organization_id = $2 AND m.status = 'active'
  AND (m.expires_at IS NULL OR m.expires_at > $3) AND u.status = 'active'`, actorID, organizationID, now)
	if err != nil {
		return sc, err
	}
	defer rows.Close()
	for rows.Next() {
		var role, venue string
		var fns []string
		if err := rows.Scan(&role, &venue, &fns); err != nil {
			return sc, err
		}
		sc.found = true
		switch role {
		case RoleOwner:
			sc.owner = true
		case RoleManager:
			sc.managerVenues[venue] = true
			sc.viewVenues = append(sc.viewVenues, venue)
		case RoleStaff:
			for _, f := range fns {
				if f == "staff.manage" {
					if sc.staffFns[venue] == nil {
						sc.staffFns[venue] = map[string]bool{}
						sc.viewVenues = append(sc.viewVenues, venue)
					}
					for _, g := range fns {
						sc.staffFns[venue][g] = true
					}
					break
				}
			}
		}
	}
	return sc, rows.Err()
}
