package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/platform/database"
)

// Idempotent replay (slice 33). A keyed write that answered 2xx is stored under the caller and the key. A retry with
// the same request gets the stored status and body back, byte for byte, with Idempotent-Replay: true, and the handler
// does not run. The same key with another method, path or body is 422 IDEMPOTENCY_KEY_REUSED. Failures are not
// stored, so a corrected retry runs.
//
// The wrapper sits after authentication and the function guard, so a retry by someone who has lost the permission is
// refused as it would be on the first call. It keeps a per-key advisory lock in its own short transaction while the
// handler runs in its own transactions, so two requests with the same key at the same moment run one after the other.
// Known window: the handler commits before the answer is stored, so a crash between the two leaves an effect with no
// stored answer, and a retry would repeat it. The pool therefore needs a spare connection for each keyed request.

func hashHex(parts ...[]byte) string {
	h := sha256.New()
	for i, p := range parts {
		if i > 0 {
			h.Write([]byte{0})
		}
		h.Write(p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// wrapped records which write routes were wrapped ("POST /path/:id"); a test compares it with the served routes.
var wrapped = struct {
	sync.Mutex
	m map[string]bool
}{m: map[string]bool{}}

func isWrapped(method, path string) bool {
	wrapped.Lock()
	defer wrapped.Unlock()
	return wrapped.m[method+" "+path]
}

// idempotent wraps h and records the route as covered.
func idempotent(a *AuthOptions, method, path string, h fiber.Handler) fiber.Handler {
	wrapped.Lock()
	wrapped.m[method+" "+path] = true
	wrapped.Unlock()
	return func(c fiber.Ctx) error {
		if !idempotencyKey(c) {
			return nil
		}
		p, ok := PrincipalOf(c)
		if !ok {
			return writeError(c, fiber.StatusUnauthorized)
		}
		keyHash := hashHex([]byte(c.Get("Idempotency-Key")))
		requestHash := hashHex([]byte(c.Method()), []byte(c.Path()), c.Body())
		return a.Pool.WithTenantTx(c.Context(), database.TenantContext{UserID: p.UserID}, func(tx pgx.Tx) error {
			if _, err := tx.Exec(c.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, p.UserID+":"+keyHash); err != nil {
				return err
			}
			var storedHash string
			var status int
			var body []byte
			err := tx.QueryRow(c.Context(), `SELECT request_hash, status, body FROM idempotent_responses WHERE actor_id = $1 AND key_hash = $2`,
				p.UserID, keyHash).Scan(&storedHash, &status, &body)
			switch {
			case err == nil && storedHash != requestHash:
				return serviceFailure(c, booking.ErrIdempotencyMismatch)
			case err == nil:
				c.Status(status)
				c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
				c.Set("Idempotent-Replay", "true")
				return c.Send(body)
			case !errors.Is(err, pgx.ErrNoRows):
				return err
			}
			if err := h(c); err != nil {
				return err
			}
			if st := c.Response().StatusCode(); st >= 200 && st < 300 {
				_, err := tx.Exec(c.Context(), `
INSERT INTO idempotent_responses (actor_id, key_hash, scope, request_hash, status, body) VALUES ($1, $2, $3, $4, $5, $6)`,
					p.UserID, keyHash, c.Route().Path, requestHash, st, c.Response().Body())
				return err
			}
			return nil
		})
	}
}
