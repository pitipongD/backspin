package httpapi

import (
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/report"
)

// Slice 34: the desk's two lists. Both are read only, answer to the function that acts on what they list, and carry no
// user, organization, slip hash or verifier. Both are cut at a limit and say so (truncated).

// maxDayBookings is the most bookings the day list returns; a variable so a test can lower it.
var maxDayBookings = 200

// maxPaymentQueue is the most payments the queue returns; a variable so a test can lower it.
var maxPaymentQueue = 100

var bookingStatuses = map[string]bool{"draft": true, "held": true, "awaiting_payment": true, "confirmed": true, "checked_in": true,
	"completed": true, "expired": true, "cancelled": true, "rejected": true, "no_show": true, "disputed": true}

func registerStaffQueueRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	add := func(path string, guard fiber.Handler, h fiber.Handler) {
		routes["GET "+path] = true
		app.Get(path, Authenticator(a), guard, h)
	}

	// The venue's bookings whose start falls on one day of the venue's own calendar, earliest first.
	add("/api/v1/venues/:id/bookings", RequireFunctionFor(a, "bookings.view", "id", VenueResolver()), func(c fiber.Ctx) error {
		status := ""
		if _, given := c.Queries()["status"]; given {
			status = c.Query("status")
			if !bookingStatuses[status] {
				return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "status", "invalid")
			}
		}
		items := []fiber.Map{}
		truncated := false
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			var tzName string
			if err := tx.QueryRow(c.Context(), `SELECT timezone FROM venues WHERE id = $1`, c.Params("id")).Scan(&tzName); err != nil {
				return err
			}
			tz, err := time.LoadLocation(tzName)
			if err != nil {
				return err
			}
			from, to, err := report.DayWindow(tz, c.Query("date"))
			if err != nil {
				return err
			}
			rows, err := tx.Query(c.Context(), `
SELECT b.id::text, b.court_id::text, b.status, b.starts_at, b.ends_at, b.price_total_minor, b.currency, b.hold_expires_at,
       COALESCE((SELECT p.status FROM payment_intents p WHERE p.booking_id = b.id AND p.organization_id = b.organization_id
                 ORDER BY p.created_at DESC, p.id LIMIT 1), 'none')
FROM bookings b
WHERE b.venue_id = $1 AND b.starts_at >= $2 AND b.starts_at < $3 AND ($4 = '' OR b.status = $4)
ORDER BY b.starts_at, b.id LIMIT $5`, c.Params("id"), from, to, status, maxDayBookings+1)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id, court, st, currency, payment string
				var start, end time.Time
				var total int64
				var hold *time.Time
				if err := rows.Scan(&id, &court, &st, &start, &end, &total, &currency, &hold, &payment); err != nil {
					return err
				}
				if len(items) == maxDayBookings {
					truncated = true
					break
				}
				item := fiber.Map{"id": id, "court_id": court, "status": st, "starts_at": start.UTC().Format(time.RFC3339), "ends_at": end.UTC().Format(time.RFC3339),
					"total": fiber.Map{"amount_minor": total, "currency": currency}, "payment_status": payment}
				if hold != nil {
					item["hold_expires_at"] = hold.UTC().Format(time.RFC3339)
				}
				items = append(items, item)
			}
			return rows.Err()
		})
		if err != nil {
			if err == report.ErrInvalidDate {
				return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "date", "invalid")
			}
			return err
		}
		return c.JSON(fiber.Map{"items": items, "truncated": truncated})
	})

	// The venue's payment intents by status (default pending: a slip was submitted and nobody has decided). The
	// pending queue is first in, first out; the decided ones are newest first.
	add("/api/v1/venues/:id/payments", RequireFunctionFor(a, "bookings.manage", "id", VenueResolver()), func(c fiber.Ctx) error {
		status, order := "pending", "p.submitted_at, p.id"
		if _, given := c.Queries()["status"]; given {
			switch status = c.Query("status"); status {
			case "pending":
			case "succeeded", "failed":
				order = "p.submitted_at DESC NULLS LAST, p.id"
			default:
				return writeFieldErrorStatus(c, fiber.StatusUnprocessableEntity, "status", "invalid")
			}
		}
		items := []fiber.Map{}
		truncated := false
		err := WithTenantTx(c, a, func(tx pgx.Tx) error {
			rows, err := tx.Query(c.Context(), `
SELECT p.id::text, p.booking_id::text, p.amount_minor, p.currency, p.status, p.submitted_at, p.rejection_reason
FROM payment_intents p JOIN bookings b ON b.id = p.booking_id AND b.organization_id = p.organization_id
WHERE b.venue_id = $1 AND p.status = $2
ORDER BY `+order+` LIMIT $3`, c.Params("id"), status, maxPaymentQueue+1)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id, booking, currency, st string
				var amount int64
				var submitted *time.Time
				var rejection *string
				if err := rows.Scan(&id, &booking, &amount, &currency, &st, &submitted, &rejection); err != nil {
					return err
				}
				if len(items) == maxPaymentQueue {
					truncated = true
					break
				}
				item := fiber.Map{"payment_id": id, "booking_id": booking, "amount": fiber.Map{"amount_minor": amount, "currency": currency}, "status": st}
				if submitted != nil {
					item["submitted_at"] = submitted.UTC().Format(time.RFC3339)
				}
				if rejection != nil && st == "failed" {
					item["rejection_reason"] = *rejection
				}
				items = append(items, item)
			}
			return rows.Err()
		})
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"items": items, "truncated": truncated})
	})
}
