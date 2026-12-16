package httpapi

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
)

// Slice 35: a player reads the payment intents of their own booking (why a slip was rejected, what is pending).
// The customer view decides who the booking belongs to; anyone else gets the plain 404. No slip reference, hash,
// verifier or user id is read or sent (T1-AC-066).

// maxBookingPayments is the most intents the list returns; a variable so a test can lower it.
var maxBookingPayments = 50

func registerPlayerPaymentRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	routes["GET /api/v1/bookings/:id/payments"] = true
	app.Get("/api/v1/bookings/:id/payments", Authenticator(a), func(c fiber.Ctx) error {
		if !database.IsUUID(c.Params("id")) {
			return writeError(c, fiber.StatusNotFound)
		}
		items := []fiber.Map{}
		found := true
		err := WithCustomerTx(c, a, func(tx pgx.Tx) error {
			var one int
			if err := tx.QueryRow(c.Context(), `SELECT 1 FROM bookings WHERE id = $1`, c.Params("id")).Scan(&one); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					found = false
					return nil
				}
				return err
			}
			rows, err := tx.Query(c.Context(), `
SELECT id::text, status, amount_minor, currency, submitted_at, rejection_reason
FROM payment_intents WHERE booking_id = $1 ORDER BY created_at DESC, id LIMIT $2`, c.Params("id"), maxBookingPayments)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id, status, currency string
				var amount int64
				var submitted *time.Time
				var reason *string
				if err := rows.Scan(&id, &status, &amount, &currency, &submitted, &reason); err != nil {
					return err
				}
				item := fiber.Map{"payment_id": id, "status": status, "amount": fiber.Map{"amount_minor": amount, "currency": currency}}
				if submitted != nil {
					item["submitted_at"] = submitted.UTC().Format(time.RFC3339)
				}
				if reason != nil && status == "failed" {
					item["rejection_reason"] = *reason
				}
				items = append(items, item)
			}
			return rows.Err()
		})
		if err != nil {
			return err
		}
		if !found {
			return writeError(c, fiber.StatusNotFound)
		}
		return c.JSON(fiber.Map{"items": items})
	})
}
