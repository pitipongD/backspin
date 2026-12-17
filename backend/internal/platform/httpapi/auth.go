package httpapi

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/identity"
	"backspin/backend/internal/membership"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/player"
)

// AuthOptions switches on authentication and the /api/v1/auth routes. Channel may be nil: the register routes are then
// not registered (only a local or test process has a channel today).
type AuthOptions struct {
	Pool                  *database.Pool
	Identity              identity.Config
	Channel               identity.Channel
	Player                *player.Service  // nil: the player write routes are not registered
	MaxOwnedOrganizations int              // organizations one user may own; 0 means 5 (provisional, slice 44)
	Now                   func() time.Time // defaults to time.Now
}

func (a *AuthOptions) now() time.Time {
	if a.Now != nil {
		return a.Now().UTC()
	}
	return time.Now().UTC()
}

type principalKey struct{}
type tenantKey struct{}

// PrincipalOf returns the authenticated caller; ok is false on a route without the Authenticator.
func PrincipalOf(c fiber.Ctx) (identity.Principal, bool) {
	p, ok := c.Locals(principalKey{}).(identity.Principal)
	return p, ok
}

// TenantOf returns the tenant context derived from the caller's active memberships.
func TenantOf(c fiber.Ctx) (database.TenantContext, bool) {
	t, ok := c.Locals(tenantKey{}).(database.TenantContext)
	return t, ok
}

// WithTenantTx runs fn in a transaction scoped to the caller's tenant context.
func WithTenantTx(c fiber.Ctx, a *AuthOptions, fn func(tx pgx.Tx) error) error {
	tc, ok := TenantOf(c)
	if !ok {
		return errors.New("httpapi: no tenant context on this route")
	}
	return a.Pool.WithTenantTx(c.Context(), tc, fn)
}

const maxTokenLength = 512

// bearerToken accepts exactly one Authorization header of the form "Bearer <token>" (single space, token without
// spaces, at most maxTokenLength bytes).
func bearerToken(c fiber.Ctx) (string, bool) {
	vals := c.Request().Header.PeekAll(fiber.HeaderAuthorization)
	if len(vals) != 1 {
		return "", false
	}
	v := string(vals[0])
	tok, ok := strings.CutPrefix(v, "Bearer ")
	if !ok || tok == "" || len(tok) > maxTokenLength || strings.ContainsAny(tok, " \t") {
		return "", false
	}
	return tok, true
}

// Authenticator resolves the Bearer token against the database on every request, so a revoked session or a disabled
// user is refused at once. Every failure is the same 401; the body never says why.
func Authenticator(a *AuthOptions) fiber.Handler {
	return func(c fiber.Ctx) error {
		tok, ok := bearerToken(c)
		if !ok {
			return writeError(c, fiber.StatusUnauthorized)
		}
		now := a.now()
		p, err := identity.Authenticate(c.Context(), a.Pool, now, tok)
		if errors.Is(err, identity.ErrInvalidSession) {
			return writeError(c, fiber.StatusUnauthorized)
		}
		if err != nil {
			return err
		}
		tc, err := membership.TenantContextFor(c.Context(), a.Pool, p.UserID, now)
		if err != nil {
			return err
		}
		c.Locals(principalKey{}, p)
		c.Locals(tenantKey{}, tc)
		return c.Next()
	}
}

func meHandler(c fiber.Ctx) error {
	p, _ := PrincipalOf(c)
	tc, _ := TenantOf(c)
	orgs := tc.OrgIDs
	if orgs == nil {
		orgs = []string{}
	}
	return c.JSON(fiber.Map{"user_id": p.UserID, "organizations": orgs})
}
