// Package httpapi builds the Fiber application: middleware, the error envelope and the health endpoints.
// Handlers stay thin; domain services live in their own packages and never import this package.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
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
	Metrics   *Metrics // optional; New creates one
	// RemoteAddrOf returns the caller's peer address for the internal-only check on /metrics. The default is the
	// connection's address; proxy headers are never trusted. Tests replace it.
	RemoteAddrOf func(fiber.Ctx) string
	// Auth enables the Bearer authenticator and the /v1 routes; nil leaves them out.
	Auth *AuthOptions
}

const readinessTimeout = 2 * time.Second

// New returns a configured Fiber app. It does not listen; cmd/api does.
func New(opts Options) *fiber.App {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	app := fiber.New(fiber.Config{
		AppName:      "backspin-api",
		ErrorHandler: newErrorHandler(logger),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
		BodyLimit:    1 << 20,
	})
	metrics := opts.Metrics
	if metrics == nil {
		metrics = NewMetrics()
	}
	remote := opts.RemoteAddrOf
	if remote == nil {
		remote = func(c fiber.Ctx) string { return c.RequestCtx().RemoteIP().String() }
	}
	// Route patterns that may appear as metric labels; anything else is "unmatched".
	routes := map[string]bool{"GET /healthz": true, "GET /readyz": true, "GET /metrics": true}
	app.Use(correlationMiddleware)
	app.Use(observabilityMiddleware(logger, metrics, routes))
	app.Use(recoverMiddleware(logger, metrics))

	app.Get("/healthz", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})
	app.Get("/readyz", readyHandler(logger, opts.Readiness))
	app.Get("/metrics", internalOnly(remote), func(c fiber.Ctx) error {
		c.Set(fiber.HeaderContentType, "text/plain; version=0.0.4; charset=utf-8")
		var b strings.Builder
		metrics.write(&b)
		return c.SendString(b.String())
	})
	if opts.Auth != nil {
		routes["GET /api/v1/me"] = true
		app.Get("/api/v1/me", Authenticator(opts.Auth), meHandler)
		registerAuthRoutes(app, opts.Auth, routes)
		registerStaffRoutes(app, opts.Auth, routes)
		registerPlayerRoutes(app, opts.Auth, routes)
		registerNotificationRoutes(app, opts.Auth, routes)
		registerOrganizationRoutes(app, opts.Auth, routes)
		registerMyOrganizationRoutes(app, opts.Auth, routes)
		registerMemberRoutes(app, opts.Auth, routes)
		registerInvitationRoutes(app, opts.Auth, routes)
		registerInviteeRoutes(app, opts.Auth, routes)
		if opts.Auth.Player != nil {
			registerPlayerWriteRoutes(app, opts.Auth, routes)
		}
	}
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
