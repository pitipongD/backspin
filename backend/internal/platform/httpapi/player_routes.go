package httpapi

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/availability"
	"backspin/backend/internal/booking"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/database"
)

// Player routes (slice 19). A player reads through the customer database role (WithCustomerTx): published venue data
// and their own booking rows. Nothing here writes.

// WithCustomerTx runs fn as the signed-in user in the customer role.
func WithCustomerTx(c fiber.Ctx, a *AuthOptions, fn func(tx pgx.Tx) error) error {
	p, ok := PrincipalOf(c)
	if !ok {
		return errors.New("httpapi: no principal on this route")
	}
	return a.Pool.WithCustomerTx(c.Context(), p.UserID, fn)
}

// playerBooking is the contract's Booking as a player sees it: no user or organization. The hold expiry is the
// display copy on the booking row (migration 0021); occupancy rows, whose source ids stay hidden, are not read.
type playerBooking struct {
	ID, CourtID, Status string
	Start, End          time.Time
	TotalMinor          int64
	Currency            string
	HoldExpiresAt       *time.Time
}

func (b playerBooking) json() fiber.Map {
	out := fiber.Map{
		"id": b.ID, "court_id": b.CourtID, "status": b.Status,
		"starts_at": b.Start.UTC().Format(time.RFC3339), "ends_at": b.End.UTC().Format(time.RFC3339),
		"total": fiber.Map{"amount_minor": b.TotalMinor, "currency": b.Currency},
	}
	if b.HoldExpiresAt != nil {
		out["hold_expires_at"] = b.HoldExpiresAt.UTC().Format(time.RFC3339)
	}
	return out
}

const playerBookingColumns = `id::text, court_id::text, status, starts_at, ends_at, price_total_minor, currency, hold_expires_at`

func scanPlayerBooking(row pgx.Row) (b playerBooking, err error) {
	err = row.Scan(&b.ID, &b.CourtID, &b.Status, &b.Start, &b.End, &b.TotalMinor, &b.Currency, &b.HoldExpiresAt)
	return
}

func registerPlayerRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	add := func(path string, handlers ...fiber.Handler) {
		routes["GET "+path] = true
		chain := []any{}
		for _, h := range append([]fiber.Handler{Authenticator(a)}, handlers...) {
			chain = append(chain, h)
		}
		app.Add([]string{"GET"}, path, chain[0], chain[1:]...)
	}

	registerPlayerPaymentRoutes(app, a, routes)

	add("/api/v1/venues", func(c fiber.Ctx) error {
		out := []fiber.Map{}
		err := WithCustomerTx(c, a, func(tx pgx.Tx) error {
			rows, err := tx.Query(c.Context(), `SELECT id::text, name, timezone FROM venues ORDER BY name, id LIMIT 100`)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id, name, tz string
				if err := rows.Scan(&id, &name, &tz); err != nil {
					return err
				}
				out = append(out, fiber.Map{"id": id, "name": name, "timezone": tz})
			}
			return rows.Err()
		})
		if err != nil {
			return err
		}
		return c.JSON(out)
	})

	add("/api/v1/venues/:id", func(c fiber.Ctx) error {
		if !database.IsUUID(c.Params("id")) {
			return writeError(c, fiber.StatusNotFound)
		}
		var out fiber.Map
		err := WithCustomerTx(c, a, func(tx pgx.Tx) error {
			var id, name, tz string
			var slot, horizon, ttl int
			err := tx.QueryRow(c.Context(), `
SELECT v.id::text, v.name, v.timezone, p.slot_minutes, p.booking_horizon_days, p.hold_ttl_seconds
FROM venues v JOIN venue_policies p ON p.venue_id = v.id WHERE v.id = $1`, c.Params("id")).Scan(&id, &name, &tz, &slot, &horizon, &ttl)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			out = fiber.Map{"id": id, "name": name, "timezone": tz,
				"policy": fiber.Map{"slot_minutes": slot, "booking_horizon_days": horizon, "hold_ttl_seconds": ttl}}
			return nil
		})
		if err != nil {
			return err
		}
		if out == nil {
			return writeError(c, fiber.StatusNotFound)
		}
		return c.JSON(out)
	})

	add("/api/v1/venues/:id/courts", func(c fiber.Ctx) error {
		if !database.IsUUID(c.Params("id")) {
			return writeError(c, fiber.StatusNotFound)
		}
		out := []fiber.Map{}
		found := false
		err := WithCustomerTx(c, a, func(tx pgx.Tx) error {
			if err := tx.QueryRow(c.Context(), `SELECT true FROM venues WHERE id = $1`, c.Params("id")).Scan(&found); errors.Is(err, pgx.ErrNoRows) {
				return nil
			} else if err != nil {
				return err
			}
			rows, err := tx.Query(c.Context(), `SELECT id::text, name, surface, indoor_outdoor, lighting FROM courts WHERE venue_id = $1 ORDER BY name, id`, c.Params("id"))
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id, name string
				var surface, place *string
				var lighting *bool
				if err := rows.Scan(&id, &name, &surface, &place, &lighting); err != nil {
					return err
				}
				out = append(out, fiber.Map{"id": id, "name": name, "surface": surface, "indoor_outdoor": place, "lighting": lighting})
			}
			return rows.Err()
		})
		if err != nil {
			return err
		}
		if !found {
			return writeError(c, fiber.StatusNotFound)
		}
		return c.JSON(out)
	})

	add("/api/v1/me/bookings", func(c fiber.Ctx) error {
		out := []fiber.Map{}
		err := WithCustomerTx(c, a, func(tx pgx.Tx) error {
			rows, err := tx.Query(c.Context(), `SELECT `+playerBookingColumns+` FROM bookings ORDER BY created_at DESC, id LIMIT 100`)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				b, err := scanPlayerBooking(rows)
				if err != nil {
					return err
				}
				out = append(out, b.json())
			}
			return rows.Err()
		})
		if err != nil {
			return err
		}
		return c.JSON(out)
	})

	add("/api/v1/bookings/:id", StaffOrPlayer(a, "bookings.view", "id", BookingResolver()), func(c fiber.Ctx) error {
		if audienceOf(c).staff {
			var b booking.Booking
			err := WithTenantTx(c, a, func(tx pgx.Tx) (err error) {
				b, err = booking.Load(c.Context(), tx, c.Params("id"))
				return
			})
			if errors.Is(err, booking.ErrNotFound) {
				return writeError(c, fiber.StatusNotFound)
			}
			if err != nil {
				return err
			}
			return c.JSON(fiber.Map{"booking": bookingJSON(b)})
		}
		if !database.IsUUID(c.Params("id")) {
			return writeError(c, fiber.StatusNotFound)
		}
		var b playerBooking
		var found bool
		err := WithCustomerTx(c, a, func(tx pgx.Tx) (err error) {
			b, err = scanPlayerBooking(tx.QueryRow(c.Context(), `SELECT `+playerBookingColumns+` FROM bookings WHERE id = $1`, c.Params("id")))
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			found = err == nil
			return err
		})
		if err != nil {
			return err
		}
		if !found {
			return notFoundOrDenied(c, a)
		}
		return c.JSON(fiber.Map{"booking": b.json()})
	})

	add("/api/v1/courts/:id/availability", StaffOrPlayer(a, "bookings.view", "id", CourtResolver()), func(c fiber.Ctx) error {
		var g availability.Grid
		run := func(tx pgx.Tx) (err error) {
			g, err = availability.Day(c.Context(), tx, c.Params("id"), c.Query("date"), a.now())
			return
		}
		var err error
		if audienceOf(c).staff {
			err = WithTenantTx(c, a, run)
		} else if !database.IsUUID(c.Params("id")) {
			return writeError(c, fiber.StatusNotFound)
		} else {
			err = WithCustomerTx(c, a, run)
		}
		switch {
		case errors.Is(err, availability.ErrInvalidDate):
			return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "date", "invalid")
		case errors.Is(err, occupancy.ErrCourtNotBookable):
			if audienceOf(c).staff {
				return writeError(c, fiber.StatusNotFound)
			}
			return notFoundOrDenied(c, a)
		case err != nil:
			return err
		}
		return c.JSON(g)
	})
}
