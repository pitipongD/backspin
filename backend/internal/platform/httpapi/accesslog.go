package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/gofiber/fiber/v3"
)

const unmatchedRoute = "unmatched"

// observabilityMiddleware logs one line per request and records metrics. It sits outside the recovery middleware, so
// a panicking handler is still logged and counted. Only the matched route pattern, method, status, duration and the
// correlation ID are recorded: never the path, query, headers or body. Telemetry failures are counted and never
// change the response (T1-AC-286).
func observabilityMiddleware(logger *slog.Logger, m *Metrics, routes map[string]bool) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		if err != nil {
			// Run the error handler here so the status is final before it is logged.
			if hErr := c.App().ErrorHandler(c, err); hErr != nil {
				_ = c.SendStatus(fiber.StatusInternalServerError)
			}
		}
		route := unmatchedRoute
		if r := c.Route(); r != nil && routes[r.Method+" "+r.Path] {
			route = r.Path
		}
		status, elapsed := c.Response().StatusCode(), time.Since(start)
		m.observe(c.Method(), route, status, elapsed.Seconds())
		safeLog(logger, m, slog.LevelInfo, "request",
			slog.String("correlation_id", CorrelationID(c)),
			slog.String("method", c.Method()),
			slog.String("route", route),
			slog.Int("status", status),
			slog.Int64("duration_ms", elapsed.Milliseconds()))
		return nil
	}
}

// safeLog writes through the logger's handler so a failing writer is counted as dropped instead of ignored, and a
// panicking handler cannot take the request down.
func safeLog(logger *slog.Logger, m *Metrics, level slog.Level, msg string, attrs ...slog.Attr) {
	defer func() {
		if recover() != nil {
			m.dropped.Add(1)
		}
	}()
	h := logger.Handler()
	ctx := context.Background()
	if !h.Enabled(ctx, level) {
		return
	}
	rec := slog.NewRecord(time.Now(), level, msg, 0)
	rec.AddAttrs(attrs...)
	if err := h.Handle(ctx, rec); err != nil {
		m.dropped.Add(1)
	}
}

// recoverMiddleware turns a panic into a 500 through the error handler and counts it. The panic value can hold
// anything (a secret, personal data), so only its type is logged, never its text.
func recoverMiddleware(logger *slog.Logger, m *Metrics) fiber.Handler {
	return func(c fiber.Ctx) (err error) {
		defer func() {
			if r := recover(); r != nil {
				m.panics.Add(1)
				safeLog(logger, m, slog.LevelError, "handler panicked",
					slog.String("correlation_id", CorrelationID(c)), slog.String("panic_type", fmt.Sprintf("%T", r)))
				err = fiber.ErrInternalServerError
			}
		}()
		return c.Next()
	}
}

// internalOnly reports whether the caller's peer address is loopback or private. Forwarded headers are not read.
func internalOnly(remote func(fiber.Ctx) string) fiber.Handler {
	return func(c fiber.Ctx) error {
		ip := net.ParseIP(remote(c))
		if ip == nil || !(ip.IsLoopback() || ip.IsPrivate()) {
			return writeError(c, fiber.StatusNotFound)
		}
		return c.Next()
	}
}
