package outbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/correlation"
)

// TxBeginner is satisfied by *database.Pool.
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// WorkerConfig holds the tunables. The defaults are provisional starting points, not decided values:
// polling interval, batch size and maximum attempts are to be set from load tests (ADR-007 open points).
type WorkerConfig struct {
	PollInterval time.Duration // wait when no work is found
	BatchSize    int           // events claimed per poll
	LockDuration time.Duration // lease on a claimed event; after it an event is claimable again
	MaxAttempts  int           // attempts before an event becomes dead
	BackoffBase  time.Duration // first retry delay; doubles per attempt with jitter
	BackoffMax   time.Duration // cap on the retry delay
}

// DefaultWorkerConfig returns provisional values.
func DefaultWorkerConfig() WorkerConfig {
	return WorkerConfig{
		PollInterval: time.Second,
		BatchSize:    10,
		LockDuration: 30 * time.Second,
		MaxAttempts:  5,
		BackoffBase:  2 * time.Second,
		BackoffMax:   5 * time.Minute,
	}
}

func (c WorkerConfig) valid() error {
	if c.PollInterval <= 0 || c.BatchSize <= 0 || c.LockDuration <= 0 || c.MaxAttempts <= 0 ||
		c.BackoffBase <= 0 || c.BackoffMax < c.BackoffBase {
		return errors.New("outbox: invalid worker configuration")
	}
	return nil
}

// Worker claims and processes outbox events.
type Worker struct {
	db       TxBeginner
	registry *Registry
	cfg      WorkerConfig
	logger   *slog.Logger
}

// NewWorker validates the configuration and builds a worker.
func NewWorker(db TxBeginner, registry *Registry, cfg WorkerConfig, logger *slog.Logger) (*Worker, error) {
	if err := cfg.valid(); err != nil {
		return nil, err
	}
	if db == nil || registry == nil {
		return nil, errors.New("outbox: database and registry are required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{db: db, registry: registry, cfg: cfg, logger: logger}, nil
}

// Run polls until ctx is cancelled. A failure to reach the database is logged and retried after the poll
// interval; it never stops the loop.
func (w *Worker) Run(ctx context.Context) error {
	for {
		n, err := w.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			w.logger.Error("outbox poll failed", slog.String("error_class", errorClass(err)))
		}
		if ctx.Err() != nil {
			return nil
		}
		if n == 0 || err != nil {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(w.cfg.PollInterval):
			}
		}
	}
}

// RunOnce claims one batch and processes it in order. It returns the number of events processed or failed.
func (w *Worker) RunOnce(ctx context.Context) (int, error) {
	events, err := w.claim(ctx)
	if err != nil {
		return 0, err
	}
	for _, ev := range events {
		w.process(ctx, ev)
	}
	return len(events), nil
}

// claimSQL selects the oldest claimable events. An event is claimable when it is pending and due, or processing
// with an expired lease, and no earlier event of the same aggregate is still pending or processing. SKIP LOCKED
// lets concurrent workers claim disjoint rows. Incrementing attempts doubles as a fencing token.
const claimSQL = `
WITH candidates AS (
  SELECT e.seq
  FROM outbox_events e
  WHERE ((e.status = 'pending' AND e.available_at <= now())
      OR (e.status = 'processing' AND e.locked_until < now()))
    AND NOT EXISTS (
      SELECT 1 FROM outbox_events p
      WHERE p.aggregate_type = e.aggregate_type
        AND p.aggregate_id = e.aggregate_id
        AND p.seq < e.seq
        AND p.status IN ('pending', 'processing'))
  ORDER BY e.seq
  LIMIT $1
  FOR UPDATE OF e SKIP LOCKED)
UPDATE outbox_events o
SET status = 'processing',
    locked_until = now() + make_interval(secs => $2),
    attempts = o.attempts + 1
FROM candidates c
WHERE o.seq = c.seq
RETURNING o.seq, o.id::text, o.aggregate_type, o.aggregate_id::text, o.event_type, o.payload,
          COALESCE(o.correlation_id, ''), o.attempts`

func (w *Worker) claim(ctx context.Context) ([]Event, error) {
	tx, err := w.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("outbox: begin claim: %w", err)
	}
	rows, err := tx.Query(ctx, claimSQL, w.cfg.BatchSize, w.cfg.LockDuration.Seconds())
	if err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("outbox: claim: %w", err)
	}
	var events []Event
	for rows.Next() {
		var ev Event
		if err := rows.Scan(&ev.Seq, &ev.ID, &ev.AggregateType, &ev.AggregateID, &ev.EventType,
			&ev.Payload, &ev.CorrelationID, &ev.Attempts); err != nil {
			rows.Close()
			_ = tx.Rollback(ctx)
			return nil, fmt.Errorf("outbox: scan: %w", err)
		}
		events = append(events, ev)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("outbox: claim rows: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("outbox: commit claim: %w", err)
	}
	// UPDATE ... RETURNING does not preserve order; process strictly by sequence.
	sortBySeq(events)
	return events, nil
}

func sortBySeq(events []Event) {
	for i := 1; i < len(events); i++ {
		for j := i; j > 0 && events[j-1].Seq > events[j].Seq; j-- {
			events[j-1], events[j] = events[j], events[j-1]
		}
	}
}

// process applies one event. The handler, the inbox row and the "processed" mark share one transaction, so
// either all of them happen or none does. The mark is fenced by attempts: if the lease expired and another
// worker re-claimed the event, this transaction affects zero rows and is rolled back.
func (w *Worker) process(ctx context.Context, ev Event) {
	log := w.logger.With(
		slog.Int64("seq", ev.Seq), slog.String("event_id", ev.ID), slog.String("event_type", ev.EventType),
		slog.String("correlation_id", ev.CorrelationID), slog.Int("attempt", ev.Attempts))

	err := w.apply(ctx, ev)
	if err == nil {
		log.Info("outbox event processed")
		return
	}
	class := errorClass(err)
	if errors.Is(err, errLeaseLost) {
		// Another worker re-claimed the event after the lease expired; it owns the outcome now.
		log.Warn("outbox lease lost; this attempt was rolled back")
		return
	}
	log.Warn("outbox event failed", slog.String("error_class", class))
	if ferr := w.recordFailure(ctx, ev, class); ferr != nil {
		log.Error("could not record outbox failure; the lease will expire and the event will be retried",
			slog.String("error_class", errorClass(ferr)))
	}
}

var errLeaseLost = errors.New("outbox: lease lost")

func (w *Worker) apply(ctx context.Context, ev Event) (err error) {
	reg, ok := w.registry.lookup(ev.EventType)
	if !ok {
		return errNoHandler
	}
	tx, err := w.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("outbox: begin: %w", err)
	}
	defer func() {
		if r := recover(); r != nil {
			_ = tx.Rollback(ctx)
			err = errPanic
		} else if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	tag, err := tx.Exec(ctx,
		"INSERT INTO inbox_events (consumer, event_id) VALUES ($1, $2) ON CONFLICT DO NOTHING", reg.consumer, ev.ID)
	if err != nil {
		return fmt.Errorf("outbox: inbox: %w", err)
	}
	if tag.RowsAffected() == 1 { // not applied before: run the handler
		if err = reg.handler(correlation.With(ctx, ev.CorrelationID), tx, ev); err != nil {
			return err
		}
	}
	tag, err = tx.Exec(ctx, `
		UPDATE outbox_events
		SET status = 'processed', processed_at = now(), locked_until = NULL, last_error_class = NULL
		WHERE seq = $1 AND status = 'processing' AND attempts = $2`, ev.Seq, ev.Attempts)
	if err != nil {
		return fmt.Errorf("outbox: mark processed: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errLeaseLost
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("outbox: commit: %w", err)
	}
	return nil
}

// recordFailure schedules a retry with exponential backoff and jitter, or marks the event dead after
// MaxAttempts. Only an error class is stored, never the message, which could contain personal data.
func (w *Worker) recordFailure(ctx context.Context, ev Event, class string) error {
	delay := backoff(w.cfg, ev.Attempts)
	_, err := w.execFenced(ctx, `
		UPDATE outbox_events
		SET status = CASE WHEN attempts >= $3 THEN 'dead' ELSE 'pending' END,
		    available_at = now() + make_interval(secs => $4),
		    locked_until = NULL,
		    last_error_class = $5
		WHERE seq = $1 AND status = 'processing' AND attempts = $2`,
		ev.Seq, ev.Attempts, w.cfg.MaxAttempts, delay.Seconds(), class)
	return err
}

func (w *Worker) execFenced(ctx context.Context, sql string, args ...any) (int64, error) {
	tx, err := w.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, sql, args...)
	if err != nil {
		_ = tx.Rollback(ctx)
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// backoff returns base * 2^(attempt-1), capped at max, then reduced by up to half as jitter.
func backoff(c WorkerConfig, attempt int) time.Duration {
	d := c.BackoffBase
	for i := 1; i < attempt && d < c.BackoffMax; i++ {
		d *= 2
	}
	if d > c.BackoffMax {
		d = c.BackoffMax
	}
	return time.Duration(float64(d) * (0.5 + rand.Float64()/2)) // #nosec G404: jitter, not security
}

var (
	errNoHandler = errors.New("no handler registered")
	errPanic     = errors.New("handler panicked")
)

// ClassedError lets a handler name its failure class without exposing a message.
type ClassedError interface {
	error
	ErrorClass() string
}

// errorClass returns a short, non-sensitive label for an error.
func errorClass(err error) string {
	var ce ClassedError
	switch {
	case errors.As(err, &ce):
		return truncate(ce.ErrorClass())
	case errors.Is(err, errNoHandler):
		return "no_handler"
	case errors.Is(err, errPanic):
		return "panic"
	case errors.Is(err, errLeaseLost):
		return "lease_lost"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "context"
	default:
		return truncate(fmt.Sprintf("%T", err))
	}
}

func truncate(s string) string {
	if len(s) > 100 {
		return s[:100]
	}
	return s
}
