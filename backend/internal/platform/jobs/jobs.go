// Package jobs runs scheduled jobs from the scheduled_jobs table (ADR-007 item 6). A due job is claimed with
// FOR UPDATE SKIP LOCKED and a lease, so any number of worker instances can run without a leader and one job runs
// on one instance at a time. The claim bumps lock_token, and the finish only applies for the same token: a runner
// whose lease expired cannot overwrite the schedule written by the runner that took over. A job must be
// idempotent; a failed or panicked run is recorded as a class only and rescheduled at the normal interval.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// Job is the body of a scheduled job.
type Job func(ctx context.Context) error

// Registry maps job names to bodies. Only registered jobs are claimed.
type Registry struct{ byName map[string]Job }

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{byName: map[string]Job{}} }

// Register adds a job; the name must be non-empty and unused.
func (r *Registry) Register(name string, j Job) error {
	if name == "" || j == nil {
		return errors.New("jobs: a job needs a name and a body")
	}
	if _, dup := r.byName[name]; dup {
		return fmt.Errorf("jobs: job %q already registered", name)
	}
	r.byName[name] = j
	return nil
}

// Names returns the registered job names, sorted; the slice is a copy.
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.byName))
	for n := range r.byName {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Config holds the tunables. The defaults are provisional starting points, not decided values.
type Config struct {
	PollInterval time.Duration // wait when nothing is due
	Lease        time.Duration // how long a claimed job stays locked before another runner may take it
}

// DefaultConfig returns provisional values.
func DefaultConfig() Config { return Config{PollInterval: 5 * time.Second, Lease: time.Minute} }

// TxBeginner is satisfied by *database.Pool.
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Runner claims and runs due jobs.
type Runner struct {
	db     TxBeginner
	reg    *Registry
	cfg    Config
	logger *slog.Logger
}

// NewRunner validates the configuration and returns a runner.
func NewRunner(db TxBeginner, reg *Registry, cfg Config, logger *slog.Logger) (*Runner, error) {
	if cfg.PollInterval <= 0 || cfg.Lease <= 0 {
		return nil, errors.New("jobs: invalid runner configuration")
	}
	return &Runner{db: db, reg: reg, cfg: cfg, logger: logger}, nil
}

const claimSQL = `
UPDATE scheduled_jobs SET locked_until = now() + $2 * interval '1 second', lock_token = lock_token + 1, last_started_at = now()
WHERE name = (
  SELECT name FROM scheduled_jobs
  WHERE name = ANY ($1) AND next_run_at <= now() AND (locked_until IS NULL OR locked_until < now())
  ORDER BY next_run_at LIMIT 1
  FOR UPDATE SKIP LOCKED)
RETURNING name, lock_token, interval_seconds`

const finishSQL = `
UPDATE scheduled_jobs SET next_run_at = now() + $3 * interval '1 second', locked_until = NULL,
  last_finished_at = now(), last_error_class = $4
WHERE name = $1 AND lock_token = $2`

// Run loops RunOnce until the context ends; it returns nil on cancellation.
func (r *Runner) Run(ctx context.Context) error {
	for {
		ran, err := r.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			r.logger.Error("job poll failed", slog.String("error_class", "database"))
		}
		if ctx.Err() != nil {
			return nil
		}
		if !ran || err != nil {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(r.cfg.PollInterval):
			}
		}
	}
}

// RunOnce claims at most one due registered job, runs it and records the outcome. It reports whether a job ran.
// A job's own failure is not an error of RunOnce: it is recorded on the row.
func (r *Runner) RunOnce(ctx context.Context) (bool, error) {
	name, token, interval, found, err := r.claim(ctx)
	if err != nil || !found {
		return false, err
	}
	class := r.runJob(ctx, name)
	if class != "" {
		r.logger.Error("job failed", slog.String("job", name), slog.String("error_class", class))
	}
	// The claim is committed; finish in a context that survives a shutdown request so the lease is released.
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	applied, err := r.finish(fctx, name, token, interval, class)
	if err != nil {
		return true, err
	}
	if !applied {
		r.logger.Warn("job finish skipped: lease lost", slog.String("job", name))
	}
	return true, nil
}

func (r *Runner) claim(ctx context.Context) (name string, token int64, interval int, found bool, err error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return "", 0, 0, false, fmt.Errorf("jobs: begin claim: %w", err)
	}
	err = tx.QueryRow(ctx, claimSQL, r.reg.Names(), r.cfg.Lease.Seconds()).Scan(&name, &token, &interval)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = tx.Rollback(ctx)
		return "", 0, 0, false, nil
	}
	if err != nil {
		_ = tx.Rollback(ctx)
		return "", 0, 0, false, fmt.Errorf("jobs: claim: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", 0, 0, false, fmt.Errorf("jobs: commit claim: %w", err)
	}
	return name, token, interval, true, nil
}

func (r *Runner) finish(ctx context.Context, name string, token int64, interval int, class string) (bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("jobs: begin finish: %w", err)
	}
	var cls *string
	if class != "" {
		cls = &class
	}
	tag, err := tx.Exec(ctx, finishSQL, name, token, float64(interval), cls)
	if err != nil {
		_ = tx.Rollback(ctx)
		return false, fmt.Errorf("jobs: finish: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("jobs: commit finish: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// runJob runs the body, containing a panic, and returns "" on success or a class ("error" or "panic").
func (r *Runner) runJob(ctx context.Context, name string) (class string) {
	defer func() {
		if recover() != nil {
			class = "panic"
		}
	}()
	if err := r.reg.byName[name](ctx); err != nil {
		return "error"
	}
	return ""
}
