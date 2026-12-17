package httpapi

import (
	"context"
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/membership"
	"backspin/backend/internal/platform/database"
)

// Resolver finds the organization and venue a resource belongs to. It runs inside the caller's tenant transaction,
// so row-level security hides other organizations' rows: for the caller they are simply not found, exactly like an
// id that does not exist.
type Resolver func(ctx context.Context, tx pgx.Tx, id string) (organizationID, venueID string, found bool, err error)

func resolverFor(query string) Resolver {
	return func(ctx context.Context, tx pgx.Tx, id string) (string, string, bool, error) {
		if !database.IsUUID(id) {
			return "", "", false, nil
		}
		var org, venue string
		err := tx.QueryRow(ctx, query, id).Scan(&org, &venue)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", false, nil
		}
		if err != nil {
			return "", "", false, err
		}
		return org, venue, true, nil
	}
}

// CourtResolver resolves a court id.
func CourtResolver() Resolver {
	return resolverFor(`SELECT organization_id::text, venue_id::text FROM courts WHERE id = $1`)
}

// VenueResolver resolves a venue id.
func VenueResolver() Resolver {
	return resolverFor(`SELECT organization_id::text, id::text FROM venues WHERE id = $1`)
}

// BlackoutResolver resolves a blackout id through its court.
func BlackoutResolver() Resolver {
	return resolverFor(`SELECT b.organization_id::text, c.venue_id::text FROM court_blackouts b
JOIN courts c ON c.id = b.court_id AND c.organization_id = b.organization_id WHERE b.id = $1`)
}

// PriceRuleResolver resolves a price rule id.
func PriceRuleResolver() Resolver {
	return resolverFor(`SELECT organization_id::text, venue_id::text FROM price_rules WHERE id = $1`)
}

// BookingResolver resolves a booking id.
func BookingResolver() Resolver {
	return resolverFor(`SELECT organization_id::text, venue_id::text FROM bookings WHERE id = $1`)
}

// RefundResolver resolves a refund id through its booking.
func RefundResolver() Resolver {
	return resolverFor(`SELECT r.organization_id::text, b.venue_id::text FROM refunds r
JOIN bookings b ON b.id = r.booking_id AND b.organization_id = r.organization_id WHERE r.id = $1`)
}

// PaymentResolver resolves a payment (payment intent) id through its booking.
func PaymentResolver() Resolver {
	return resolverFor(`SELECT p.organization_id::text, b.venue_id::text FROM payment_intents p
JOIN bookings b ON b.id = p.booking_id AND b.organization_id = p.organization_id WHERE p.id = $1`)
}

// RequireFunctionFor is RequireFunction for a route whose path names a resource instead of an organization and
// venue. A resource the caller cannot see is 404, the same as an unknown id; a visible one the caller may not use
// is 403. Either way one authz.denied event is written. It must run after Authenticator.
func RequireFunctionFor(a *AuthOptions, function, param string, r Resolver) fiber.Handler {
	return requireFor(a, function, param, r, func(ctx context.Context, tx pgx.Tx, userID, org, venue string) (bool, error) {
		return membership.Can(ctx, tx, userID, org, venue, function, a.now())
	})
}

// RequireVenueRole is RequireFunctionFor for the actions the matrix gives to owners and venue managers only (slice 30:
// edit, submit, publish and unpublish a venue). Venue staff never pass, whatever functions they hold. A denial is
// recorded with the function name "venue.manage".
func RequireVenueRole(a *AuthOptions, param string, r Resolver) fiber.Handler {
	return requireFor(a, venueManageLabel, param, r, func(ctx context.Context, tx pgx.Tx, userID, org, venue string) (bool, error) {
		return membership.CanManageVenue(ctx, tx, userID, org, venue, a.now())
	})
}

const venueManageLabel = "venue.manage"

func requireFor(a *AuthOptions, label, param string, r Resolver, check func(ctx context.Context, tx pgx.Tx, userID, org, venue string) (bool, error)) fiber.Handler {
	return func(c fiber.Ctx) error {
		p, ok := PrincipalOf(c)
		if !ok {
			return writeError(c, fiber.StatusUnauthorized)
		}
		var org, venue string
		var found, allowed bool
		err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
			org, venue, found, err = r(c.Context(), tx, c.Params(param))
			if err != nil || !found {
				return err
			}
			allowed, err = check(c.Context(), tx, p.UserID, org, venue)
			return
		})
		if err != nil {
			return err
		}
		if allowed {
			return c.Next()
		}
		if err := recordDenial(c, a, p.UserID, p.SessionID, org, venue, label); err != nil {
			return err
		}
		if !found {
			return writeError(c, fiber.StatusNotFound)
		}
		return writeError(c, fiber.StatusForbidden)
	}
}
