// Command api runs the TENNIS ONE HTTP API.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/gofiber/fiber/v3"

	"tennisone/backend/internal/platform/config"
	"tennisone/backend/internal/platform/database"
	"tennisone/backend/internal/platform/httpapi"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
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
	if cfg.DatabaseURL != "" {
		// The pool connects lazily: a database that is down shows up in /readyz instead of stopping start-up.
		db, err := database.Open(ctx, cfg.DatabaseURL, "tennisone-api")
		if err != nil {
			return err
		}
		defer db.Close()
		readiness = append(readiness, httpapi.ReadinessCheck{Name: "database", Check: db.Ping})
	}

	app := httpapi.New(httpapi.Options{Logger: logger, Readiness: readiness})

	// Log only non-secret settings; never log the Config's database URL.
	logger.Info("api starting", slog.String("env", cfg.AppEnv), slog.String("addr", cfg.APIAddr),
		slog.Bool("database_configured", cfg.DatabaseURL != ""))
	return app.Listen(cfg.APIAddr, fiber.ListenConfig{
		GracefulContext:       ctx,
		DisableStartupMessage: true,
	})
}
