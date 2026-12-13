package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/gofiber/fiber/v3"

	"backspin/backend/internal/platform/correlation"
)

// CorrelationHeader carries the request correlation ID on requests and responses.
const CorrelationHeader = "X-Request-ID"

type correlationKey struct{}

// CorrelationID returns the correlation ID of the current request, or "" if none is set.
func CorrelationID(c fiber.Ctx) string {
	if v, ok := c.Locals(correlationKey{}).(string); ok {
		return v
	}
	return ""
}

// Context returns the request's context with the correlation ID in it, for passing to services, audit and the outbox.
func Context(c fiber.Ctx) context.Context { return c.Context() }

// correlationMiddleware keeps a caller-supplied ID only if it is a short, safe token; otherwise it makes a new one.
// The ID is returned on every response and used in logs and in the error envelope.
func correlationMiddleware(c fiber.Ctx) error {
	id := c.Get(CorrelationHeader)
	if !validCorrelationID(id) {
		id = newCorrelationID()
	}
	c.Locals(correlationKey{}, id)
	c.SetContext(correlation.With(c.Context(), id))
	c.Set(CorrelationHeader, id)
	return c.Next()
}

func validCorrelationID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// newCorrelationID returns a random version-4 UUID string.
func newCorrelationID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand does not fail on supported platforms; fall back to a fixed marker rather than panic.
		return "unavailable"
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}
