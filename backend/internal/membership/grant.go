package membership

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"backspin/backend/internal/audit"
	"backspin/backend/internal/platform/database"
)

// Grant is a request to give a user a role. Owners have no venue; managers and staff have one; only staff carry
// functions.
type Grant struct {
	UserID, OrganizationID, Role, VenueID string
	Functions                             []string
	ExpiresAt                             *time.Time
}

// authority is what the actor holds in one organization right now.
type authority struct {
	owner         bool
	managerVenues map[string]bool
}

func loadAuthority(ctx context.Context, tx pgx.Tx, actorID, orgID string, now time.Time) (authority, error) {
	a := authority{managerVenues: map[string]bool{}}
	rows, err := tx.Query(ctx, `
SELECT role, COALESCE(venue_id::text, '') FROM memberships
WHERE user_id = $1 AND organization_id = $2 AND status = 'active' AND (expires_at IS NULL OR expires_at > $3)`, actorID, orgID, now)
	if err != nil {
		return a, err
	}
	defer rows.Close()
	for rows.Next() {
		var role, venue string
		if err := rows.Scan(&role, &venue); err != nil {
			return a, err
		}
		switch role {
		case RoleOwner:
			a.owner = true
		case RoleManager:
			a.managerVenues[venue] = true
		}
	}
	return a, rows.Err()
}

func validGrant(g Grant) error {
	if !database.IsUUID(g.UserID) || !database.IsUUID(g.OrganizationID) {
		return ErrInvalid
	}
	switch g.Role {
	case RoleOwner:
		if g.VenueID != "" || len(g.Functions) != 0 {
			return ErrInvalid
		}
	case RoleManager:
		if !database.IsUUID(g.VenueID) || len(g.Functions) != 0 {
			return ErrInvalid
		}
	case RoleStaff:
		if !database.IsUUID(g.VenueID) {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	for _, f := range g.Functions {
		if !knownFunction(f) {
			return ErrInvalid
		}
	}
	return nil
}

// mayManage reports whether the actor may grant or revoke this role on this venue.
func (a authority) mayManage(role, venueID string) bool {
	if a.owner {
		return true
	}
	return role == RoleStaff && a.managerVenues[venueID]
}

func dbErr(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23503", "23505", "23514": // foreign key, unique, check: the request, not the system, is wrong
			return ErrInvalid
		}
	}
	return err
}

// GrantMembership gives a user a role in an organization (T1-AC-004). tx is a tenant transaction whose context
// includes the organization. An owner may grant any role; a manager may grant staff on their own venues only;
// nobody grants to themselves. The audit event is written in the same transaction, so a grant without its event
// cannot exist.
func GrantMembership(ctx context.Context, tx pgx.Tx, actorID string, g Grant, reason string, now time.Time) (string, error) {
	if !database.IsUUID(actorID) || strings.TrimSpace(reason) == "" {
		return "", ErrInvalid
	}
	if err := validGrant(g); err != nil {
		return "", err
	}
	if g.UserID == actorID {
		return "", ErrForbidden
	}
	a, err := loadAuthority(ctx, tx, actorID, g.OrganizationID, now)
	if err != nil {
		return "", err
	}
	if !a.mayManage(g.Role, g.VenueID) {
		return "", ErrForbidden
	}
	fns := g.Functions
	if fns == nil {
		fns = []string{}
	}
	var venue any
	if g.VenueID != "" {
		venue = g.VenueID
	}
	var id string
	if err := tx.QueryRow(ctx, `
INSERT INTO memberships (user_id, organization_id, role, venue_id, functions, granted_by, granted_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id::text`,
		g.UserID, g.OrganizationID, g.Role, venue, fns, actorID, now, g.ExpiresAt).Scan(&id); err != nil {
		return "", dbErr(err)
	}
	detail := map[string]any{"user_id": g.UserID, "role": g.Role, "venue_id": g.VenueID, "functions": fns}
	if g.ExpiresAt != nil {
		detail["expires_at"] = g.ExpiresAt.UTC().Format(time.RFC3339)
	}
	if err := audit.Record(ctx, tx, audit.Event{OrganizationID: g.OrganizationID, ActorID: actorID, Action: audit.MembershipGrant,
		TargetType: "membership", TargetID: id, Reason: reason, At: now, Detail: detail}); err != nil {
		return "", err
	}
	return id, nil
}

// RevokeMembership ends a membership (T1-AC-004, 077): it stops authorizing on the next call. The same authority
// rules as granting apply, and the last active owner of an organization cannot be revoked. A membership the
// caller's tenant context cannot see is ErrNotFound.
func RevokeMembership(ctx context.Context, tx pgx.Tx, actorID, membershipID, reason string, now time.Time) error {
	if !database.IsUUID(actorID) || !database.IsUUID(membershipID) || strings.TrimSpace(reason) == "" {
		return ErrInvalid
	}
	var org, user, role, venue, status string
	err := tx.QueryRow(ctx, `SELECT organization_id::text, user_id::text, role, COALESCE(venue_id::text, ''), status FROM memberships WHERE id = $1`,
		membershipID).Scan(&org, &user, &role, &venue, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	a, err := loadAuthority(ctx, tx, actorID, org, now)
	if err != nil {
		return err
	}
	if !a.mayManage(role, venue) {
		return ErrForbidden
	}
	if role == RoleOwner {
		// Lock every active owner row in a fixed order before counting, so two owners revoking each other at the
		// same moment cannot both pass the check.
		rows, err := tx.Query(ctx, `
SELECT id::text FROM memberships WHERE organization_id = $1 AND role = 'owner' AND status = 'active'
  AND (expires_at IS NULL OR expires_at > $2) ORDER BY id FOR UPDATE`, org, now)
		if err != nil {
			return err
		}
		active, targetActive := 0, false
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			active++
			targetActive = targetActive || id == membershipID
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if targetActive && active <= 1 {
			return ErrLastOwner
		}
	} else if _, err := tx.Exec(ctx, `SELECT 1 FROM memberships WHERE id = $1 FOR UPDATE`, membershipID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE memberships SET status = 'revoked', revoked_by = $2, revoked_at = $3, version = version + 1
WHERE id = $1 AND status = 'active'`, membershipID, actorID, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return audit.Record(ctx, tx, audit.Event{OrganizationID: org, ActorID: actorID, Action: audit.MembershipRevoke,
		TargetType: "membership", TargetID: membershipID, Reason: reason, At: now,
		Detail: map[string]any{"user_id": user, "role": role, "venue_id": venue}})
}
