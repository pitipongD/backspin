package httpapi

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
)

// Slice 32: a player lists their in-app notifications and marks them read. Both routes run in the customer database
// role, which sees and updates only the caller's own rows (migration 0024); there is no tenant or staff path. The
// payload holds identifiers, times and amounts; the client renders the text from kind and payload.

const maxNotificationList = 50

const notificationColumns = `id::text, kind, booking_id::text, payload, created_at, read_at`

func scanNotification(row pgx.Row) (fiber.Map, error) {
	var id, kind, booking string
	var payload []byte
	var created time.Time
	var read *time.Time
	if err := row.Scan(&id, &kind, &booking, &payload, &created, &read); err != nil {
		return nil, err
	}
	var readAt any
	if read != nil {
		readAt = read.UTC().Format(time.RFC3339)
	}
	return fiber.Map{"id": id, "kind": kind, "booking_id": booking, "payload": json.RawMessage(payload),
		"created_at": created.UTC().Format(time.RFC3339), "read_at": readAt}, nil
}

func registerNotificationRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool) {
	routes["GET /api/v1/me/notifications"] = true
	app.Get("/api/v1/me/notifications", Authenticator(a), func(c fiber.Ctx) error {
		unread := c.Query("unread") == "true"
		items := []fiber.Map{}
		err := WithCustomerTx(c, a, func(tx pgx.Tx) error {
			rows, err := tx.Query(c.Context(), `SELECT `+notificationColumns+` FROM notifications
WHERE ($1::boolean = false OR read_at IS NULL) ORDER BY created_at DESC, id LIMIT $2`, unread, maxNotificationList)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				n, err := scanNotification(rows)
				if err != nil {
					return err
				}
				items = append(items, n)
			}
			return rows.Err()
		})
		if err != nil {
			return err
		}
		return c.JSON(fiber.Map{"items": items})
	})

	routes["POST /api/v1/me/notifications/:id/read"] = true
	app.Add([]string{http.MethodPost}, "/api/v1/me/notifications/:id/read", Authenticator(a), func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		if !database.IsUUID(c.Params("id")) {
			return writeError(c, fiber.StatusNotFound)
		}
		var out fiber.Map
		err := WithCustomerTx(c, a, func(tx pgx.Tx) error {
			n, err := scanNotification(tx.QueryRow(c.Context(), `UPDATE notifications SET read_at = COALESCE(read_at, $2) WHERE id = $1 RETURNING `+notificationColumns, c.Params("id"), a.now()))
			if err == pgx.ErrNoRows {
				return nil
			}
			out = n
			return err
		})
		if err != nil {
			return err
		}
		if out == nil {
			return writeError(c, fiber.StatusNotFound)
		}
		return c.JSON(out)
	})
}
