package httpapi

import (
	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/membership"
)

// registerMyOrganizationRoutes adds the read-only list of the caller's organizations (slice 45): names and the
// roles they hold, from the same membership rule that authorizes requests. Nothing about other people.
func registerMyOrganizationRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	const path = "/api/v1/me/organizations"
	routes["GET "+path] = true
	app.Get(path, Authenticator(a), func(c fiber.Ctx) error {
		p, _ := PrincipalOf(c)
		tc, _ := TenantOf(c)
		var list []membership.MyOrganization
		err := a.Pool.WithTenantTx(c.Context(), tc, func(tx pgx.Tx) (err error) {
			list, err = membership.MyOrganizations(c.Context(), tx, p.UserID, a.now())
			return
		})
		if err != nil {
			return err
		}
		out := make([]fiber.Map, 0, len(list))
		for _, o := range list {
			out = append(out, fiber.Map{"id": o.ID, "legal_name": o.LegalName, "display_name": o.DisplayName, "roles": o.Roles})
		}
		return c.JSON(fiber.Map{"organizations": out})
	})
}
