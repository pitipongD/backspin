package httpapi

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/court"
	"backspin/backend/internal/membership"
)

// Slice 30: venue setup routes. An organization owner creates a venue; the owner or that venue's manager lists,
// reads, edits, submits, publishes and unpublishes it (AUTHORIZATION_MATRIX rows for venues). Approval, rejection and
// suspension belong to a platform reviewer and are not offered. The player reads of published venues keep
// GET /venues and GET /venues/{id}, so the staff reads live under /staff.

const maxVenueList = 100

type venuePolicyIn struct {
	SlotMinutes        *int `json:"slot_minutes"`
	BookingHorizonDays *int `json:"booking_horizon_days"`
	HoldTTLSeconds     *int `json:"hold_ttl_seconds"`
	BufferMinutes      *int `json:"buffer_minutes"`
}

func venueJSON(v court.VenueView) fiber.Map {
	return fiber.Map{"id": v.ID, "name": v.Name, "timezone": v.Timezone, "status": v.Status, "version": v.Version,
		"policy": fiber.Map{"slot_minutes": v.Policy.SlotMinutes, "booking_horizon_days": v.Policy.BookingHorizonDays,
			"hold_ttl_seconds": v.Policy.HoldTTLSeconds, "buffer_minutes": v.Policy.BufferMinutes}}
}

func venueNameOK(s string) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(strings.TrimSpace(s)) <= 120
}

// venuePolicyField validates the policy values that are present; absent ones are filled with valid stand-ins so only
// the given values can fail. It returns the offending field, or "" when all are fine.
func venuePolicyField(in venuePolicyIn) string {
	p := court.VenuePolicy{SlotMinutes: 60, BookingHorizonDays: 14, HoldTTLSeconds: 900}
	if in.SlotMinutes != nil {
		p.SlotMinutes = *in.SlotMinutes
	}
	if in.BookingHorizonDays != nil {
		p.BookingHorizonDays = *in.BookingHorizonDays
	}
	if in.HoldTTLSeconds != nil {
		p.HoldTTLSeconds = *in.HoldTTLSeconds
	}
	if in.BufferMinutes != nil {
		p.BufferMinutes = *in.BufferMinutes
	}
	field, _ := court.ValidateVenuePolicy(p)
	return field
}

func registerVenueRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	add := func(method, path string, guard fiber.Handler, h fiber.Handler) {
		routes[method+" "+path] = true
		if method == http.MethodPost || method == http.MethodPatch || method == http.MethodPut {
			h = idempotent(a, method, path, h)
		}
		if guard == nil {
			app.Add([]string{method}, path, Authenticator(a), h)
			return
		}
		app.Add([]string{method}, path, Authenticator(a), guard, h)
	}
	role := RequireVenueRole(a, "id", VenueResolver())

	add(http.MethodPost, "/api/v1/organizations/:id/venues", nil, func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in struct {
			Name     *string        `json:"name"`
			Timezone *string        `json:"timezone"`
			Policy   *venuePolicyIn `json:"policy"`
		}
		if !decodeBody(c, &in) {
			return nil
		}
		p, ok := PrincipalOf(c)
		if !ok {
			return writeError(c, fiber.StatusUnauthorized)
		}
		// Only an owner of the organization in the path creates a venue there. The organization is never taken from the
		// body (T1-AC-066); an unknown organization, somebody else's and a non-owner all answer the same 403.
		org := c.Params("id")
		owner := false
		if err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
			owner, err = membership.IsOwner(c.Context(), tx, p.UserID, org, a.now())
			return
		}); err != nil {
			return err
		}
		if !owner {
			if err := recordDenial(c, a, p.UserID, p.SessionID, org, "", venueManageLabel); err != nil {
				return err
			}
			return writeError(c, fiber.StatusForbidden)
		}
		switch {
		case in.Name == nil || !venueNameOK(*in.Name):
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "name", "invalid")
		case in.Timezone == nil || court.ValidateTimezone(*in.Timezone) != nil:
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "timezone", "invalid")
		case in.Policy == nil:
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "policy", "invalid")
		case in.Policy.SlotMinutes == nil:
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "slot_minutes", "invalid")
		case in.Policy.BookingHorizonDays == nil:
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "booking_horizon_days", "invalid")
		case in.Policy.HoldTTLSeconds == nil:
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "hold_ttl_seconds", "invalid")
		case in.Policy.BufferMinutes == nil:
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "buffer_minutes", "invalid")
		}
		if f := venuePolicyField(*in.Policy); f != "" {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, f, "invalid")
		}
		var out court.VenueView
		err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
			out, err = court.CreateVenueDraft(c.Context(), tx, p.UserID, court.NewVenueDraft{OrganizationID: org, Name: *in.Name, Timezone: *in.Timezone,
				Policy: court.VenuePolicy{SlotMinutes: *in.Policy.SlotMinutes, BookingHorizonDays: *in.Policy.BookingHorizonDays,
					HoldTTLSeconds: *in.Policy.HoldTTLSeconds, BufferMinutes: *in.Policy.BufferMinutes}})
			return
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.Status(fiber.StatusCreated).JSON(venueJSON(out))
	})

	add(http.MethodGet, "/api/v1/staff/venues", nil, func(c fiber.Ctx) error {
		p, ok := PrincipalOf(c)
		if !ok {
			return writeError(c, fiber.StatusUnauthorized)
		}
		items := []fiber.Map{}
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			rows, err := tx.Query(c.Context(), `
SELECT v.name, v.id::text FROM venues v
JOIN memberships m ON m.organization_id = v.organization_id JOIN users u ON u.id = m.user_id
WHERE m.user_id = $1 AND m.status = 'active' AND (m.expires_at IS NULL OR m.expires_at > $2) AND u.status = 'active'
  AND (m.role = $3 OR (m.role = $4 AND m.venue_id = v.id))
GROUP BY v.name, v.id ORDER BY v.name, v.id LIMIT $5`, p.UserID, a.now().Truncate(time.Microsecond), membership.RoleOwner, membership.RoleManager, maxVenueList)
			if err != nil {
				return err
			}
			var ids []string
			for rows.Next() {
				var name, id string
				if err := rows.Scan(&name, &id); err != nil {
					rows.Close()
					return err
				}
				ids = append(ids, id)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
			for _, id := range ids {
				v, err := court.LoadVenue(c.Context(), tx, id)
				if err != nil {
					return err
				}
				items = append(items, venueJSON(v))
			}
			return nil
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(fiber.Map{"items": items})
	})

	add(http.MethodGet, "/api/v1/staff/venues/:id", role, func(c fiber.Ctx) error {
		var out court.VenueView
		err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
			out, err = court.LoadVenue(c.Context(), tx, c.Params("id"))
			return
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(venueJSON(out))
	})

	add(http.MethodPatch, "/api/v1/venues/:id", role, func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		var in struct {
			Version  *int    `json:"version"`
			Name     *string `json:"name"`
			Timezone *string `json:"timezone"`
			venuePolicyIn
		}
		if !decodeBody(c, &in) {
			return nil
		}
		switch {
		case in.Version == nil || *in.Version < 1:
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "version", "invalid")
		case in.Name == nil && in.Timezone == nil && in.SlotMinutes == nil && in.BookingHorizonDays == nil && in.HoldTTLSeconds == nil && in.BufferMinutes == nil:
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "request", "empty")
		case in.Name != nil && !venueNameOK(*in.Name):
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "name", "invalid")
		case in.Timezone != nil && court.ValidateTimezone(*in.Timezone) != nil:
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "timezone", "invalid")
		}
		if f := venuePolicyField(in.venuePolicyIn); f != "" {
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, f, "invalid")
		}
		p, _ := PrincipalOf(c)
		var out court.VenueView
		err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
			out, err = court.EditVenue(c.Context(), tx, p.UserID, c.Params("id"), *in.Version, court.VenueEdit{Name: in.Name, Timezone: in.Timezone,
				SlotMinutes: in.SlotMinutes, BookingHorizonDays: in.BookingHorizonDays, HoldTTLSeconds: in.HoldTTLSeconds, BufferMinutes: in.BufferMinutes})
			return
		})
		if err != nil {
			return serviceFailure(c, err)
		}
		return c.JSON(venueJSON(out))
	})

	move := func(suffix string, fn func(c fiber.Ctx, tx pgx.Tx, actor, id string) (court.VenueView, error)) {
		add(http.MethodPost, "/api/v1/venues/:id/"+suffix, role, func(c fiber.Ctx) error {
			if !idempotencyKey(c) {
				return nil
			}
			var none struct{}
			if !decodeOptional(c, &none) {
				return nil
			}
			p, _ := PrincipalOf(c)
			var out court.VenueView
			err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
				out, err = fn(c, tx, p.UserID, c.Params("id"))
				return
			})
			if err != nil {
				return serviceFailure(c, err)
			}
			return c.JSON(venueJSON(out))
		})
	}
	move("submit", func(c fiber.Ctx, tx pgx.Tx, actor, id string) (court.VenueView, error) {
		return court.SubmitVenue(c.Context(), tx, actor, id)
	})
	move("publish", func(c fiber.Ctx, tx pgx.Tx, actor, id string) (court.VenueView, error) {
		return court.PublishVenue(c.Context(), tx, actor, id)
	})
	move("unpublish", func(c fiber.Ctx, tx pgx.Tx, actor, id string) (court.VenueView, error) {
		return court.UnpublishVenue(c.Context(), tx, actor, id)
	})
}
