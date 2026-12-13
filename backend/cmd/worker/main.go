// Command worker runs the BACKSPIN background worker (outbox polling). No event handlers are registered yet.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/outbox"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With(slog.String("service", "backspin-worker"))
	if err := run(logger); err != nil {
		logger.Error("worker stopped with an error", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	// The worker connects as its own database role (backspin_worker), never as the API role.
	url := strings.TrimSpace(os.Getenv("WORKER_DATABASE_URL"))
	if url == "" {
		return errMissingURL
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, url, "backspin-worker")
	if err != nil {
		return err
	}
	defer db.Close()

	// Handlers are added here as features need them (notifications, hold expiry, ...). None exist yet, so any
	// event that reaches the worker is retried and then marked dead with the class "no_handler".
	registry := outbox.NewRegistry()
	worker, err := outbox.NewWorker(db, registry, outbox.DefaultWorkerConfig(), logger)
	if err != nil {
		return err
	}
	logger.Info("worker starting")
	return worker.Run(ctx)
}
