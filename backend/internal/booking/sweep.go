package booking

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
)

// SweepJobName is the name of the scheduled job (a seeded row of scheduled_jobs, migration 0016).
const SweepJobName = "booking.expire_due"

// SweepPool is what Sweep needs from the worker's database pool; *database.Pool satisfies it.
type SweepPool interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	WithTenantTx(ctx context.Context, tc database.TenantContext, fn func(tx pgx.Tx) error) error
}

// SweepResult counts what one sweep did.
type SweepResult struct{ Organizations, Expired, Failed int }

// Sweep expires due holds in every organization that has one (ADR-014 item 8, T1-AC-016). It learns the
// organizations from app.orgs_with_due_holds, the worker's only cross-tenant read, then runs ExpireDue once per
// organization in that organization's own tenant transaction. A failing organization is counted and does not stop
// the others; the returned error then carries counts only, never an organization ID or an error text.
func Sweep(ctx context.Context, db SweepPool, now time.Time, logger *slog.Logger) (SweepResult, error) {
	orgs, err := dueOrganizations(ctx, db, now)
	if err != nil {
		return SweepResult{}, fmt.Errorf("sweep: list organizations: %w", err)
	}
	res := SweepResult{Organizations: len(orgs)}
	for _, org := range orgs {
		var n int
		err := db.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{org}}, func(tx pgx.Tx) (err error) {
			n, err = ExpireDue(ctx, tx, now)
			return err
		})
		if err != nil {
			res.Failed++
			continue
		}
		res.Expired += n
	}
	if res.Organizations > 0 || res.Failed > 0 {
		logger.Info("expiry sweep", slog.Int("organizations", res.Organizations), slog.Int("expired", res.Expired), slog.Int("failed", res.Failed))
	}
	if res.Failed > 0 {
		return res, fmt.Errorf("sweep: %d organization(s) failed", res.Failed)
	}
	return res, nil
}

// SweepJob returns the job body for the scheduler: it sweeps with the current time.
func SweepJob(db SweepPool, logger *slog.Logger) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		_, err := Sweep(ctx, db, time.Now(), logger)
		return err
	}
}

func dueOrganizations(ctx context.Context, db SweepPool, now time.Time) ([]string, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, "SELECT f::text FROM app.orgs_with_due_holds($1) f", now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var orgs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		orgs = append(orgs, id)
	}
	return orgs, rows.Err()
}
