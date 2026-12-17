package httpapi

import (
	"net/http"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/membership"
)

// defaultMaxOwnedOrganizations is how many organizations one user may own when AuthOptions does not say (a
// provisional number, slice 44; the owner's to change).
const defaultMaxOwnedOrganizations = 5

// registerOrganizationRoutes adds the one route that creates an organization (slice 44, T1-REQ-002): any signed-in
// user may create one and becomes its first and only owner. The creator is always the authenticated user; the body
// carries two names and nothing else, so no body field can name another user or organization (T1-AC-066).
func registerOrganizationRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	const path = "/api/v1/organizations"
	routes["POST "+path] = true
	app.Post(path, Authenticator(a), idempotent(a, http.MethodPost, path, func(c fiber.Ctx) error {
		var in struct {
			LegalName   *string `json:"legal_name"`
			DisplayName *string `json:"display_name"`
		}
		if !decodeBody(c, &in) {
			return nil
		}
		if in.LegalName == nil || !validOrganizationName(*in.LegalName) {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "legal_name", "invalid")
		}
		if in.DisplayName == nil || !validOrganizationName(*in.DisplayName) {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "display_name", "invalid")
		}
		p, _ := PrincipalOf(c)
		max := a.MaxOwnedOrganizations
		if max < 1 {
			max = defaultMaxOwnedOrganizations
		}
		tc, _ := TenantOf(c)
		var created membership.Created
		err := a.Pool.WithTenantTx(c.Context(), tc, func(tx pgx.Tx) (err error) {
			created, err = membership.CreateOrganization(c.Context(), tx, p.UserID, *in.LegalName, *in.DisplayName, max, a.now())
			return
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{
			"id": created.OrganizationID, "legal_name": trimmed(*in.LegalName), "display_name": trimmed(*in.DisplayName), "role": membership.RoleOwner,
		})
	}))
}

func trimmed(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t' || s[0] == '\n' || s[0] == '\r') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t' || s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

func validOrganizationName(s string) bool {
	t := trimmed(s)
	return t != "" && utf8.RuneCountInString(t) <= membership.MaxNameLength
}
