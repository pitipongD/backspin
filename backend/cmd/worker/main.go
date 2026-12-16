// Command worker runs the BACKSPIN background worker: outbox polling (no event handlers registered yet) and the
// scheduled jobs of scheduled_jobs (the hold expiry sweep).
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/notification"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/jobs"
	"backspin/backend/internal/platform/outbox"
	"backspin/backend/internal/platform/replay"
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

	// Outbox handlers are added here as features need them. The player notifications (slice 32) handle
	// booking.confirmed, booking.rescheduled and booking.cancelled; any other event type has no handler yet, so it is
	// retried and then marked dead with the class "no_handler".
	registry := outbox.NewRegistry()
	if err := notification.Register(registry); err != nil {
		return err
	}
	worker, err := outbox.NewWorker(db, registry, outbox.DefaultWorkerConfig(), logger)
	if err != nil {
		return err
	}
	// Scheduled jobs: the expiry sweep frees holds that ran out (ADR-014 item 8, T1-AC-016).
	jobRegistry := jobs.NewRegistry()
	if err := jobRegistry.Register(booking.SweepJobName, booking.SweepJob(db, logger)); err != nil {
		return err
	}
	// Slice 38: stored replay answers older than the window are deleted (hourly).
	if err := jobRegistry.Register(replay.ExpireJobName, replay.ExpireJob(db, logger)); err != nil {
		return err
	}
	runner, err := jobs.NewRunner(db, jobRegistry, jobs.DefaultConfig(), logger)
	if err != nil {
		return err
	}
	logger.Info("worker starting")
	// Both loops stop on the shared context; if one ends with an error the other is stopped and the error returned.
	gctx, cancel := context.WithCancel(ctx)
	defer cancel()
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, run := range []func(context.Context) error{worker.Run, runner.Run} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := run(gctx); err != nil {
				errs <- err
				cancel()
			}
		}()
	}
	wg.Wait()
	close(errs)
	return <-errs
}
