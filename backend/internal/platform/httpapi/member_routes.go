package httpapi

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/membership"
	"backspin/backend/internal/platform/database"
)

// registerMemberRoutes adds the read-only member list of an organization (slice 46). What the caller sees is
// decided by membership.ListMembers: owners see everyone, managers and staff.manage staff only their venues. A
// caller who is not in the organization gets the same 404 as for an organization that does not exist.
func registerMemberRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	routes["GET /api/v1/organizations/:organization_id/members"] = true
	app.Get("/api/v1/organizations/:organization_id/members", Authenticator(a), func(c fiber.Ctx) error {
		org := c.Params("organization_id")
		if !database.IsUUID(org) {
			return writeError(c, fiber.StatusNotFound)
		}
		p, _ := PrincipalOf(c)
		var list []membership.Member
		err := a.Pool.WithTenantTx(c.Context(), database.TenantContext{UserID: p.UserID, OrgIDs: []string{org}}, func(tx pgx.Tx) (err error) {
			list, err = membership.ListMembers(c.Context(), tx, p.UserID, org, a.now())
			return
		})
		switch {
		case errors.Is(err, membership.ErrNotFound):
			return writeError(c, fiber.StatusNotFound)
		case errors.Is(err, membership.ErrForbidden):
			return writeError(c, fiber.StatusForbidden)
		case err != nil:
			return err
		}
		out := make([]fiber.Map, 0, len(list))
		for _, m := range list {
			var expires any
			if m.ExpiresAt != nil {
				expires = m.ExpiresAt.UTC().Format(time.RFC3339)
			}
			fns := m.Functions
			if fns == nil {
				fns = []string{}
			}
			out = append(out, fiber.Map{"id": m.ID, "user_id": m.UserID, "email": m.Email, "role": m.Role, "venue_id": m.VenueID,
				"functions": fns, "granted_at": m.GrantedAt.UTC().Format(time.RFC3339), "expires_at": expires})
		}
		return c.JSON(fiber.Map{"members": out})
	})
}
