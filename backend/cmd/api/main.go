// Command api runs the BACKSPIN HTTP API.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v3"

	"backspin/backend/internal/identity"
	"backspin/backend/internal/platform/config"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/httpapi"
	"backspin/backend/internal/player"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With(slog.String("service", "backspin-api"))
	if err := run(logger); err != nil {
		logger.Error("api stopped with an error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var readiness []httpapi.ReadinessCheck
	var auth *httpapi.AuthOptions
	if cfg.DatabaseURL != "" {
		// The pool connects lazily: a database that is down shows up in /readyz instead of stopping start-up.
		db, err := database.Open(ctx, cfg.DatabaseURL, "backspin-api")
		if err != nil {
			return err
		}
		defer db.Close()
		readiness = append(readiness, httpapi.ReadinessCheck{Name: "database", Check: db.Ping})
		auth = &httpapi.AuthOptions{Pool: db, Identity: identity.DefaultConfig()}
		auth.Player = &player.Service{Pool: db, MaxActiveHolds: cfg.PlayerMaxActiveHolds, Now: time.Now}
		// Only a local or test process has a verification channel today; elsewhere sign-in works but the register
		// routes are not registered until a real channel exists.
		if sink, err := identity.NewLocalSink(cfg.AppEnv); err == nil {
			auth.Channel = sink
		} else {
			logger.Warn("no verification channel for this environment; register routes are disabled", slog.String("env", cfg.AppEnv))
		}
	}

	app := httpapi.New(httpapi.Options{Logger: logger, Readiness: readiness, Auth: auth})

	// Log only non-secret settings; never log the Config's database URL.
	logger.Info("api starting", slog.String("env", cfg.AppEnv), slog.String("addr", cfg.APIAddr),
		slog.Bool("database_configured", cfg.DatabaseURL != ""))
	return app.Listen(cfg.APIAddr, fiber.ListenConfig{
		GracefulContext:       ctx,
		DisableStartupMessage: true,
	})
}
