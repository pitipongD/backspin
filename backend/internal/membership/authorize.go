package membership

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
)

// Can reports whether the actor may use a venue function (T1-AC-002). An owner may use every function on every venue
// of the organization, and organization-wide (empty venue); a manager every function on their venue; staff only the
// functions granted on their venue. Revoked, expired, other-venue, other-organization and unknown-function cases are
// false, as is a disabled user. Nothing is cached, so revocation applies on the next call (T1-AC-077). tx must be a
// tenant transaction that includes the organization; without it nothing is visible and the answer is false.
func Can(ctx context.Context, tx pgx.Tx, actorID, organizationID, venueID, function string, now time.Time) (bool, error) {
	if !database.IsUUID(actorID) || !database.IsUUID(organizationID) || !knownFunction(function) {
		return false, nil
	}
	if venueID != "" {
		if !database.IsUUID(venueID) {
			return false, nil
		}
		var one int
		err := tx.QueryRow(ctx, `SELECT 1 FROM venues WHERE id = $1 AND organization_id = $2`, venueID, organizationID).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
	rows, err := tx.Query(ctx, `
SELECT m.role, COALESCE(m.venue_id::text, ''), m.functions
FROM memberships m JOIN users u ON u.id = m.user_id
WHERE m.user_id = $1 AND m.organization_id = $2 AND m.status = 'active'
  AND (m.expires_at IS NULL OR m.expires_at > $3) AND u.status = 'active'`, actorID, organizationID, now)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var role, venue string
		var fns []string
		if err := rows.Scan(&role, &venue, &fns); err != nil {
			return false, err
		}
		switch role {
		case RoleOwner:
			return true, nil
		case RoleManager:
			if venueID != "" && venue == venueID {
				return true, nil
			}
		case RoleStaff:
			if venueID != "" && venue == venueID {
				for _, f := range fns {
					if f == function {
						return true, nil
					}
				}
			}
		}
	}
	return false, rows.Err()
}

// ActiveOrganizations lists, sorted and without repeats, the organizations where the user holds an active,
// unexpired membership. A disabled user has none. tx may carry only the user (no organizations yet): the policy on
// memberships lets a user read their own rows for exactly this lookup.
func ActiveOrganizations(ctx context.Context, tx pgx.Tx, userID string, now time.Time) ([]string, error) {
	if !database.IsUUID(userID) {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
SELECT DISTINCT m.organization_id::text
FROM memberships m JOIN users u ON u.id = m.user_id
WHERE m.user_id = $1 AND m.status = 'active' AND (m.expires_at IS NULL OR m.expires_at > $2) AND u.status = 'active'
ORDER BY 1`, userID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// TenantContextFor turns an authenticated user into the context row-level security needs: the user and the
// organizations of their active memberships. The usual request path is identity.Authenticate, then this, then
// Pool.WithTenantTx.
func TenantContextFor(ctx context.Context, pool *database.Pool, userID string, now time.Time) (database.TenantContext, error) {
	tc := database.TenantContext{UserID: userID}
	err := pool.WithTenantTx(ctx, database.TenantContext{UserID: userID}, func(tx pgx.Tx) (err error) {
		tc.OrgIDs, err = ActiveOrganizations(ctx, tx, userID, now)
		return
	})
	return tc, err
}

// IsOwner reports whether the actor holds an active, unexpired owner membership of the organization (slice 30: creating
// a venue has no venue yet, so the matrix gives it to owners only). A disabled user is never an owner. Nothing is
// cached. tx must be a tenant transaction that includes the organization.
func IsOwner(ctx context.Context, tx pgx.Tx, actorID, organizationID string, now time.Time) (bool, error) {
	if !database.IsUUID(actorID) || !database.IsUUID(organizationID) {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM memberships m JOIN users u ON u.id = m.user_id
WHERE m.user_id = $1 AND m.organization_id = $2 AND m.role = $4 AND m.status = 'active'
  AND (m.expires_at IS NULL OR m.expires_at > $3) AND u.status = 'active')`, actorID, organizationID, now, RoleOwner).Scan(&ok)
	return ok, err
}

// CanManageVenue reports whether the actor is the owner of the venue's organization or an active manager of that
// venue (slice 30: edit, submit, publish and unpublish). Staff never, whatever functions they hold. A venue that is
// not in the organization, or a malformed id, is false.
func CanManageVenue(ctx context.Context, tx pgx.Tx, actorID, organizationID, venueID string, now time.Time) (bool, error) {
	if !database.IsUUID(actorID) || !database.IsUUID(organizationID) || !database.IsUUID(venueID) {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM memberships m JOIN users u ON u.id = m.user_id
  JOIN venues v ON v.id = $4 AND v.organization_id = m.organization_id
WHERE m.user_id = $1 AND m.organization_id = $2 AND m.status = 'active'
  AND (m.expires_at IS NULL OR m.expires_at > $3) AND u.status = 'active'
  AND (m.role = $5 OR (m.role = $6 AND m.venue_id = $4)))`, actorID, organizationID, now, venueID, RoleOwner, RoleManager).Scan(&ok)
	return ok, err
}
