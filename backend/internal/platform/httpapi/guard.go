package httpapi

import (
	"encoding/json"
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/membership"
	"backspin/backend/internal/platform/database"
)

// Scope names the organization and venue a guarded request is about, taken from the request path or from a lookup
// the caller trusts. An empty venue asks for an organization-wide function.
type Scope func(c fiber.Ctx) (organizationID, venueID string)

// RequireFunction refuses the request with 403 unless the caller may use the venue function in the scope. It must
// run after Authenticator. Whatever the reason (no membership, other venue, other organization, expired, malformed
// scope) the response is the same, and one authz.denied security event is written in its own transaction so it
// commits although the request ends in an error.
func RequireFunction(a *AuthOptions, function string, scope Scope) fiber.Handler {
	return func(c fiber.Ctx) error {
		p, ok := PrincipalOf(c)
		if !ok {
			return writeError(c, fiber.StatusUnauthorized)
		}
		org, venue := scope(c)
		allowed := false
		if database.IsUUID(org) && (venue == "" || database.IsUUID(venue)) {
			err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
				allowed, err = membership.Can(c.Context(), tx, p.UserID, org, venue, function, a.now())
				return
			})
			if err != nil {
				return err
			}
		}
		if allowed {
			return c.Next()
		}
		if err := recordDenial(c, a, p.UserID, p.SessionID, org, venue, function); err != nil {
			return err
		}
		return writeError(c, fiber.StatusForbidden)
	}
}

func recordDenial(c fiber.Ctx, a *AuthOptions, userID, sessionID, org, venue, function string) error {
	// A malformed scope value is stored as empty: it is caller input and may be anything.
	if !database.IsUUID(org) {
		org = ""
	}
	if !database.IsUUID(venue) {
		venue = ""
	}
	detail, err := json.Marshal(map[string]string{
		"organization_id": org, "venue_id": venue, "function": function,
		"route": c.Route().Path, "correlation_id": CorrelationID(c),
	})
	if err != nil {
		return err
	}
	tx, err := a.Pool.Begin(c.Context())
	if err != nil {
		return err
	}
	if _, err := tx.Exec(c.Context(),
		`INSERT INTO security_events (kind, user_id, session_id, detail, occurred_at) VALUES ('authz.denied', $1, $2, $3, $4)`,
		userID, sessionID, detail, a.now()); err != nil {
		_ = tx.Rollback(c.Context())
		return errors.New("httpapi: could not record a denial")
	}
	return tx.Commit(c.Context())
}
