package httpapi

import (
	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/membership"
)

// audience says how a shared route serves the caller. A route that both staff and players use is answered from the
// tenant view when the caller holds the function for the resource, and otherwise from the customer view (public
// venue data and the caller's own booking rows).
type audience struct {
	staff    bool   // the caller holds the function for the resource: serve the tenant view
	visible  bool   // the resource is visible in the caller's tenant context (it belongs to one of their organizations)
	org      string // organization and venue of a visible resource, for the denial event
	venue    string
	function string
}

type audienceKey struct{}

// StaffOrPlayer is the guard of a shared route. It never refuses by itself: a refusal is decided by the handler, after
// the customer view has been tried, through notFoundOrDenied. It must run after Authenticator.
func StaffOrPlayer(a *AuthOptions, function, param string, r Resolver) fiber.Handler {
	return func(c fiber.Ctx) error {
		p, ok := PrincipalOf(c)
		if !ok {
			return writeError(c, fiber.StatusUnauthorized)
		}
		aud := audience{function: function}
		err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
			var found bool
			aud.org, aud.venue, found, err = r(c.Context(), tx, c.Params(param))
			if err != nil || !found {
				return err
			}
			aud.visible = true
			aud.staff, err = membership.Can(c.Context(), tx, p.UserID, aud.org, aud.venue, function, a.now())
			return
		})
		if err != nil {
			return err
		}
		c.Locals(audienceKey{}, aud)
		return c.Next()
	}
}

func audienceOf(c fiber.Ctx) audience {
	aud, _ := c.Locals(audienceKey{}).(audience)
	return aud
}

// notFoundOrDenied ends a player request whose customer view found nothing. A resource that belongs to one of the
// caller's organizations, where they lack the function and it is not theirs to see, is a refusal (403) with one
// authz.denied event, as on a staff route. Anything else is the plain 404, which a player browsing causes no event for.
func notFoundOrDenied(c fiber.Ctx, a *AuthOptions) error {
	aud := audienceOf(c)
	if aud.visible && !aud.staff {
		p, _ := PrincipalOf(c)
		if err := recordDenial(c, a, p.UserID, p.SessionID, aud.org, aud.venue, aud.function); err != nil {
			return err
		}
		return writeError(c, fiber.StatusForbidden)
	}
	return writeError(c, fiber.StatusNotFound)
}
