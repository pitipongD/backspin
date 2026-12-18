package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/identity"
	"backspin/backend/internal/membership"
	"backspin/backend/internal/platform/database"
)

// registerInvitationRoutes adds the sending side of invitations (slice 56, T1-REQ-002): record that an organization
// asked a person, by verified email, to take a role, and list what is pending. An invitation grants nothing; the
// invitee's side (seeing and accepting it) is a later slice. The inviter, the organization (from the path), the status
// and the expiry are never taken from the body. The answer to a create is the same whether or not the email has an
// account, and whether the invitation is new or an equal pending one: nothing here looks the email up (T-03). The
// email is not logged.
func registerInvitationRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	const path = "/api/v1/organizations/:organization_id/invitations"
	routes["POST "+path] = true
	routes["GET "+path] = true
	app.Post(path, Authenticator(a), idempotent(a, http.MethodPost, path, func(c fiber.Ctx) error {
		org := c.Params("organization_id")
		if !database.IsUUID(org) {
			return writeError(c, fiber.StatusNotFound)
		}
		var in struct {
			Email     *string  `json:"email"`
			Role      *string  `json:"role"`
			VenueID   *string  `json:"venue_id"`
			Functions []string `json:"functions"`
		}
		if !decodeBody(c, &in) {
			return nil
		}
		if in.Email == nil {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "email", "required")
		}
		if kind, _, err := identity.NormalizeIdentifier(*in.Email); err != nil || kind != identity.KindEmail {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "email", "invalid")
		}
		if in.Role == nil || (*in.Role != membership.RoleOwner && *in.Role != membership.RoleManager && *in.Role != membership.RoleStaff) {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "role", "invalid")
		}
		venue := ""
		if in.VenueID != nil {
			venue = *in.VenueID
		}
		if field := invitationShapeError(*in.Role, venue, in.Functions); field != "" {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, field, "invalid")
		}
		p, _ := PrincipalOf(c)
		var created membership.Invitation
		err := a.Pool.WithTenantTx(c.Context(), database.TenantContext{UserID: p.UserID, OrgIDs: []string{org}}, func(tx pgx.Tx) (err error) {
			created, err = membership.CreateInvitation(c.Context(), tx, p.UserID, org,
				membership.InvitationInput{Email: *in.Email, Role: *in.Role, VenueID: venue, Functions: in.Functions}, a.now())
			return
		})
		switch {
		case errors.Is(err, membership.ErrNotFound):
			return writeError(c, fiber.StatusNotFound)
		case errors.Is(err, membership.ErrForbidden):
			return writeError(c, fiber.StatusForbidden)
		case errors.Is(err, membership.ErrInvalid):
			// the shape was checked above; what is left is a venue that is not this organization's
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "venue_id", "invalid")
		case err != nil:
			return serviceFailure(c, err)
		}
		return c.Status(fiber.StatusCreated).JSON(invitationJSON(created))
	}))
	app.Get(path, Authenticator(a), func(c fiber.Ctx) error {
		org := c.Params("organization_id")
		if !database.IsUUID(org) {
			return writeError(c, fiber.StatusNotFound)
		}
		p, _ := PrincipalOf(c)
		var list []membership.Invitation
		err := a.Pool.WithTenantTx(c.Context(), database.TenantContext{UserID: p.UserID, OrgIDs: []string{org}}, func(tx pgx.Tx) (err error) {
			list, err = membership.ListInvitations(c.Context(), tx, p.UserID, org, a.now())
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
		for _, i := range list {
			out = append(out, invitationJSON(i))
		}
		return c.JSON(fiber.Map{"invitations": out})
	})
}

func invitationJSON(i membership.Invitation) fiber.Map {
	fns := i.Functions
	if fns == nil {
		fns = []string{}
	}
	return fiber.Map{"id": i.ID, "email": i.Email, "role": i.Role, "venue_id": i.VenueID, "functions": fns,
		"status": i.Status, "created_at": i.CreatedAt.UTC().Format(time.RFC3339), "expires_at": i.ExpiresAt.UTC().Format(time.RFC3339)}
}

// invitationShapeError names the field that breaks the role's shape (owner: no venue and no functions; manager: a
// venue and no functions; staff: a venue and known functions), or "" when the shape is fine.
func invitationShapeError(role, venue string, functions []string) string {
	switch role {
	case membership.RoleOwner:
		if venue != "" {
			return "venue_id"
		}
		if len(functions) != 0 {
			return "functions"
		}
	case membership.RoleManager:
		if !database.IsUUID(venue) {
			return "venue_id"
		}
		if len(functions) != 0 {
			return "functions"
		}
	case membership.RoleStaff:
		if !database.IsUUID(venue) {
			return "venue_id"
		}
	}
	known := map[string]bool{}
	for _, f := range membership.Functions() {
		known[f] = true
	}
	for _, f := range functions {
		if !known[f] {
			return "functions"
		}
	}
	return ""
}
