// Package database wraps the PostgreSQL connection pool (pgx v5, ADR-015 proposal approved by the owner).
//
// Tenant isolation: every query on tenant data must run inside WithTenantTx so that PostgreSQL row-level
// security sees the actor's context (ADR-013). The context is set per transaction with set_config(..., true),
// the parameterised equivalent of SET LOCAL, so it never outlives the transaction and is safe with pooling.
package database

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool is the application's database handle.
type Pool struct {
	pool *pgxpool.Pool
}

// Open builds a pool from a connection URL. pgxpool connects lazily, so a database that is down at start-up
// shows up through readiness rather than preventing the process from starting. The URL is a secret: it is never
// logged and never included in returned errors.
func Open(ctx context.Context, databaseURL, applicationName string) (*Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		// The parse error can echo parts of the URL; return a fixed message instead.
		return nil, errors.New("database: invalid DATABASE_URL")
	}
	if applicationName != "" {
		cfg.ConnConfig.RuntimeParams["application_name"] = applicationName
	}
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("database: could not create the connection pool")
	}
	return &Pool{pool: p}, nil
}

// Begin starts a transaction without tenant context. It is for infrastructure that is not tenant data, such as the
// outbox worker (ADR-007). Domain code must use WithTenantTx so row-level security applies (ADR-013).
func (p *Pool) Begin(ctx context.Context) (pgx.Tx, error) { return p.pool.Begin(ctx) }

// IsUUID reports whether s is a UUID in the canonical 8-4-4-4-12 form.
func IsUUID(s string) bool { return uuidPattern.MatchString(s) }

// Close releases all connections.
func (p *Pool) Close() { p.pool.Close() }

// Ping checks that the database answers; it is the readiness probe.
func (p *Pool) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

// TenantContext is the authenticated actor's scope, derived server-side from verified grants (ADR-013),
// never from a request body or header.
type TenantContext struct {
	UserID string   // empty when the work is not on behalf of a user
	OrgIDs []string // organizations the actor holds active grants in; empty means no tenant access
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ErrInvalidTenantContext is returned when an identifier is not a UUID; nothing is sent to the database.
var ErrInvalidTenantContext = errors.New("database: invalid tenant context")

func (tc TenantContext) settings() (userID, orgIDs string, err error) {
	if tc.UserID != "" && !uuidPattern.MatchString(tc.UserID) {
		return "", "", ErrInvalidTenantContext
	}
	for _, id := range tc.OrgIDs {
		if !uuidPattern.MatchString(id) {
			return "", "", ErrInvalidTenantContext
		}
	}
	return tc.UserID, "{" + strings.Join(tc.OrgIDs, ",") + "}", nil
}

// WithTenantTx runs fn in a transaction whose RLS context is tc. It commits if fn returns nil and rolls back
// otherwise. fn must not retain the transaction after it returns.
func (p *Pool) WithTenantTx(ctx context.Context, tc TenantContext, fn func(tx pgx.Tx) error) error {
	return p.withTenantTx(ctx, tc, "", fn)
}

// ActorCustomer is the only actor mode: the transaction runs on behalf of a player, and the restrictive policies of
// migration 0021 confine what the app role may write (slice 20). It guards against bugs in the calling code.
const ActorCustomer = "customer"

// WithActorTx is WithTenantTx with app.actor set for the transaction only. It requires a valid user and at least
// one organization, and accepts only ActorCustomer.
func (p *Pool) WithActorTx(ctx context.Context, tc TenantContext, actor string, fn func(tx pgx.Tx) error) error {
	if actor != ActorCustomer || tc.UserID == "" || len(tc.OrgIDs) == 0 {
		return ErrInvalidTenantContext
	}
	return p.withTenantTx(ctx, tc, actor, fn)
}

func (p *Pool) withTenantTx(ctx context.Context, tc TenantContext, actor string, fn func(tx pgx.Tx) error) (err error) {
	userID, orgIDs, err := tc.settings()
	if err != nil {
		return err
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("database: begin: %w", err)
	}
	defer func() {
		if err != nil {
			// Rollback error is secondary to the original error; a closed transaction is expected after commit.
			_ = tx.Rollback(ctx)
		}
	}()
	if _, err = tx.Exec(ctx,
		"SELECT set_config('app.user_id', $1, true), set_config('app.org_ids', $2, true), set_config('app.actor', $3, true)",
		userID, orgIDs, actor); err != nil {
		return fmt.Errorf("database: set tenant context: %w", err)
	}
	if err = fn(tx); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("database: commit: %w", err)
	}
	return nil
}

// WithCustomerTx runs fn in a transaction as the customer role for one user (ADR-013, slice 19). The role is switched
// with SET LOCAL ROLE, so it ends with the transaction and never reaches the next user of the pooled connection. The
// customer role can read public venue data and the user's own booking rows and can write nothing; there is no
// organization context. It guards against handler mistakes, not against SQL injection in the API process.
func (p *Pool) WithCustomerTx(ctx context.Context, userID string, fn func(tx pgx.Tx) error) (err error) {
	if !uuidPattern.MatchString(userID) {
		return ErrInvalidTenantContext
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("database: begin: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()
	if _, err = tx.Exec(ctx, "SET LOCAL ROLE backspin_customer"); err != nil {
		return fmt.Errorf("database: switch to the customer role: %w", err)
	}
	if _, err = tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true), set_config('app.org_ids', '{}', true)", userID); err != nil {
		return fmt.Errorf("database: set customer context: %w", err)
	}
	if err = fn(tx); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("database: commit: %w", err)
	}
	return nil
}
