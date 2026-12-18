package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/membership"
)

// registerInviteeRoutes adds the invitee's side of an invitation (slice 57, T1-REQ-002): the signed-in user's own
// pending invitations, and accepting one, which creates the membership it offers. The user is always the caller and
// the invitation must be addressed to their verified email; every refusal is the same 404, so the answers cannot be
// used to probe other people's invitations (T-03). Accepting takes no body: nothing the caller sends can change what
// is granted. The email is not logged.
func registerInviteeRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	const listPath = "/api/v1/me/invitations"
	const acceptPath = "/api/v1/me/invitations/:invitation_id/accept"
	routes["GET "+listPath] = true
	routes["POST "+acceptPath] = true
	app.Get(listPath, Authenticator(a), func(c fiber.Ctx) error {
		p, _ := PrincipalOf(c)
		tc, _ := TenantOf(c)
		var list []membership.MyInvitation
		err := a.Pool.WithTenantTx(c.Context(), tc, func(tx pgx.Tx) (err error) {
			list, err = membership.ListMyInvitations(c.Context(), tx, p.UserID, a.now())
			return
		})
		if err != nil {
			return err
		}
		out := make([]fiber.Map, 0, len(list))
		for _, i := range list {
			fns := i.Functions
			if fns == nil {
				fns = []string{}
			}
			out = append(out, fiber.Map{"id": i.ID, "organization": fiber.Map{"id": i.OrganizationID, "display_name": i.OrganizationName},
				"role": i.Role, "venue_id": i.VenueID, "functions": fns,
				"created_at": i.CreatedAt.UTC().Format(time.RFC3339), "expires_at": i.ExpiresAt.UTC().Format(time.RFC3339)})
		}
		return c.JSON(fiber.Map{"invitations": out})
	})
	app.Post(acceptPath, Authenticator(a), idempotent(a, http.MethodPost, acceptPath, func(c fiber.Ctx) error {
		if len(c.Body()) != 0 {
			return writeError(c, fiber.StatusBadRequest)
		}
		p, _ := PrincipalOf(c)
		tc, _ := TenantOf(c)
		var got membership.Accepted
		err := a.Pool.WithTenantTx(c.Context(), tc, func(tx pgx.Tx) (err error) {
			got, err = membership.AcceptInvitation(c.Context(), tx, p.UserID, c.Params("invitation_id"), a.now())
			return
		})
		switch {
		case errors.Is(err, membership.ErrNotFound):
			return writeError(c, fiber.StatusNotFound)
		case err != nil:
			return serviceFailure(c, err)
		}
		fns := got.Functions
		if fns == nil {
			fns = []string{}
		}
		return c.JSON(fiber.Map{"membership_id": got.MembershipID, "organization": fiber.Map{"id": got.OrganizationID},
			"role": got.Role, "venue_id": got.VenueID, "functions": fns})
	}))
}
