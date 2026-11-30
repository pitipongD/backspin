// Package httpapi builds the Fiber application: middleware, the error envelope and the health endpoints.
// Handlers stay thin; domain services live in their own packages and never import this package.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/recover"
)

// ReadinessCheck is one dependency probe, for example the database. Check must honour ctx.
type ReadinessCheck struct {
	Name  string
	Check func(ctx context.Context) error
}

// Options configures the application.
type Options struct {
	Logger    *slog.Logger
	Readiness []ReadinessCheck
}

const readinessTimeout = 2 * time.Second

// New returns a configured Fiber app. It does not listen; cmd/api does.
func New(opts Options) *fiber.App {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	app := fiber.New(fiber.Config{
		AppName:      "tennisone-api",
		ErrorHandler: newErrorHandler(logger),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
		BodyLimit:    1 << 20,
	})
	app.Use(correlationMiddleware)
	app.Use(recover.New())

	app.Get("/healthz", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})
	app.Get("/readyz", readyHandler(logger, opts.Readiness))
	return app
}

// readyHandler reports 200 only when every check passes. Failing check names go to the log, not to the client.
func readyHandler(logger *slog.Logger, checks []ReadinessCheck) fiber.Handler {
	return func(c fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.Context(), readinessTimeout)
		defer cancel()
		var failed []string
		for _, chk := range checks {
			if err := chk.Check(ctx); err != nil {
				failed = append(failed, chk.Name)
			}
		}
		if len(failed) > 0 {
			logger.Warn("not ready",
				slog.String("correlation_id", CorrelationID(c)),
				slog.Any("failed", failed))
			return writeError(c, http.StatusServiceUnavailable)
		}
		return c.JSON(fiber.Map{"status": "ready"})
	}
}
