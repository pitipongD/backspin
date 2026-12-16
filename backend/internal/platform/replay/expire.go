// Package replay holds the housekeeping of the idempotent replay cache (slices 33 and 38): the stored first answers
// of keyed writes are kept for a window and then deleted by a scheduled worker job.
package replay

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

// ExpireJobName is the name of the scheduled job (a seeded row of scheduled_jobs, migration 0027).
const ExpireJobName = "idempotency.expire"

// The window is provisional, an engineering rule for a cache, not a retention policy (DR-21 governs user data).
const (
	Window    = 24 * time.Hour
	Batch     = 1000
	MaxRounds = 20
)

// TxBeginner is satisfied by *database.Pool.
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Expire deletes stored answers older than window, at most batch rows per transaction and maxRounds transactions per
// call; the next call continues. Age is judged by the database clock. It returns how many rows it deleted.
func Expire(ctx context.Context, db TxBeginner, window time.Duration, batch, maxRounds int) (int, error) {
	if batch < 1 || maxRounds < 1 || window <= 0 {
		return 0, fmt.Errorf("replay: invalid expiry settings")
	}
	total := 0
	for round := 0; round < maxRounds; round++ {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, err := expireBatch(ctx, db, window, batch)
		total += n
		if err != nil {
			return total, err
		}
		if n < batch {
			break
		}
	}
	return total, nil
}

func expireBatch(ctx context.Context, db TxBeginner, window time.Duration, batch int) (int, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
DELETE FROM idempotent_responses WHERE id IN (
  SELECT id FROM idempotent_responses WHERE created_at < now() - make_interval(secs => $1) ORDER BY created_at LIMIT $2)`,
		window.Seconds(), batch)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// ExpireJob returns the job body for the scheduler.
func ExpireJob(db TxBeginner, logger *slog.Logger) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		n, err := Expire(ctx, db, Window, Batch, MaxRounds)
		if n > 0 {
			logger.Info("replay answers expired", slog.Int("deleted", n))
		}
		return err
	}
}
