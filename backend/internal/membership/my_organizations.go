package membership

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
)

// MyOrganizationsLimit caps the answer (provisional, slice 45).
const MyOrganizationsLimit = 100

// MyOrganization is one organization the user belongs to and the distinct roles they hold there.
type MyOrganization struct {
	ID, LegalName, DisplayName string
	Roles                      []string
}

// MyOrganizations lists the organizations where the user holds an active, unexpired membership (the rule of
// ActiveOrganizations), with their names and roles, ordered by display name then id. A disabled user or an invalid
// id gets an empty, non-nil list. tx must carry the user's tenant context so row-level security shows the names.
func MyOrganizations(ctx context.Context, tx pgx.Tx, userID string, now time.Time) ([]MyOrganization, error) {
	out := []MyOrganization{}
	if !database.IsUUID(userID) {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
SELECT o.id::text, o.legal_name, o.display_name, array_agg(DISTINCT m.role ORDER BY m.role)
FROM memberships m
JOIN users u ON u.id = m.user_id
JOIN organizations o ON o.id = m.organization_id
WHERE m.user_id = $1 AND m.status = 'active' AND (m.expires_at IS NULL OR m.expires_at > $2) AND u.status = 'active'
GROUP BY o.id, o.legal_name, o.display_name
ORDER BY o.display_name, o.id
LIMIT $3`, userID, now, MyOrganizationsLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var o MyOrganization
		if err := rows.Scan(&o.ID, &o.LegalName, &o.DisplayName, &o.Roles); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
