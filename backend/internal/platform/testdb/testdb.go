// Package testdb gives integration tests a local database with two synthetic organizations. It is test support
// only: it refuses any host other than the local machine and skips when the test URLs are not set.
package testdb

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
)

// Synthetic organization IDs used by integration tests.
const (
	OrgA = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	OrgB = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
)

// tenantTables are cleaned in child-to-parent order for the two synthetic organizations. A table that does not
// exist yet (a later migration) is skipped.
var tenantTables = []string{
	"invitations", "memberships", "audit_events", "refunds", "payment_exceptions", "payment_intents", "ledger_entries", "ledger_transactions", "ledger_accounts",
	"booking_reschedules", "booking_events", "idempotency_keys", "bookings", "cancellation_policies",
	"court_blackouts", "court_occupancy", "price_rules", "court_operating_hours", "courts", "venue_policies", "venues",
}

// identityTables hold platform-scope identity data (no organization). Tests run one package at a time against one
// database, so every row is removed, children first. A table that does not exist yet is skipped.
var identityTables = []string{"notifications", "invitations", "memberships", "security_events", "auth_failures", "refresh_tokens", "sessions", "verification_challenges", "users"}

// Env is the test database: the runtime-role pool and an owner connection (superuser locally, so it bypasses RLS
// for seeding and inspection).
type Env struct {
	App   *database.Pool
	Owner *pgx.Conn
}

// Setup opens the pools, seeds OrgA and OrgB and registers cleanup. Call from the test goroutine.
func Setup(t *testing.T) *Env {
	t.Helper()
	appURL, ownerURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appURL == "" || ownerURL == "" {
		t.Skip("TEST_DATABASE_URL and TEST_DATABASE_OWNER_URL not set; skipping database integration tests")
	}
	requireLocal(t, appURL)
	requireLocal(t, ownerURL)
	ctx := context.Background()
	app, err := database.Open(ctx, appURL, "backspin-test")
	if err != nil {
		t.Fatalf("open app pool: %v", err)
	}
	owner, err := pgx.Connect(ctx, ownerURL)
	if err != nil {
		t.Fatalf("connect owner: %v", err)
	}
	e := &Env{App: app, Owner: owner}
	e.cleanup(t)
	if _, err := owner.Exec(ctx,
		"INSERT INTO organizations (id, legal_name, display_name) VALUES ($1, 'Club A Co', 'Club A'), ($2, 'Club B Co', 'Club B')",
		OrgA, OrgB); err != nil {
		t.Fatalf("seed organizations: %v", err)
	}
	t.Cleanup(func() {
		e.cleanup(t)
		app.Close()
		_ = owner.Close(ctx)
	})
	return e
}

// OpenWorker opens a pool that connects as the worker role (backspin_worker) and closes it when the test ends. It
// skips when TEST_DATABASE_WORKER_URL is not set. Tenant rows are visible through it only inside a tenant context.
func OpenWorker(t *testing.T) *database.Pool {
	t.Helper()
	workerURL := os.Getenv("TEST_DATABASE_WORKER_URL")
	if workerURL == "" {
		t.Skip("TEST_DATABASE_WORKER_URL not set; skipping worker integration tests")
	}
	requireLocal(t, workerURL)
	pool, err := database.Open(context.Background(), workerURL, "backspin-test-worker")
	if err != nil {
		t.Fatalf("open worker pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func (e *Env) cleanup(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	// outbox_events has no tenant column; remove the events that the test bookings queued so they do not leak into
	// the outbox tests, which expect to see only their own events.
	var hasBookings bool
	if err := e.Owner.QueryRow(ctx, "SELECT to_regclass('bookings') IS NOT NULL").Scan(&hasBookings); err != nil {
		t.Fatalf("cleanup lookup: %v", err)
	}
	if hasBookings {
		if _, err := e.Owner.Exec(ctx, "DELETE FROM outbox_events WHERE aggregate_type = 'booking' AND aggregate_id IN (SELECT id FROM bookings WHERE organization_id IN ($1, $2))", OrgA, OrgB); err != nil {
			t.Fatalf("cleanup outbox: %v", err)
		}
	}
	for _, table := range identityTables {
		var exists bool
		if err := e.Owner.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", table).Scan(&exists); err != nil {
			t.Fatalf("cleanup lookup: %v", err)
		}
		if exists {
			if _, err := e.Owner.Exec(ctx, "DELETE FROM "+table); err != nil {
				t.Fatalf("cleanup %s: %v", table, err)
			}
		}
	}
	for _, table := range tenantTables {
		var exists bool
		if err := e.Owner.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", table).Scan(&exists); err != nil {
			t.Fatalf("cleanup lookup: %v", err)
		}
		if !exists {
			continue
		}
		if table == "audit_events" {
			// Audit rows are append-only for every role through a trigger. The local superuser used by the tests may
			// switch triggers off for its own transaction; the application roles cannot.
			tx, err := e.Owner.Begin(ctx)
			if err != nil {
				t.Fatalf("cleanup %s: %v", table, err)
			}
			if _, err := tx.Exec(ctx, "SET LOCAL session_replication_role = replica"); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatalf("cleanup %s: %v", table, err)
			}
			if _, err := tx.Exec(ctx, "DELETE FROM audit_events WHERE organization_id IN ($1, $2)", OrgA, OrgB); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatalf("cleanup %s: %v", table, err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatalf("cleanup %s: %v", table, err)
			}
			continue
		}
		if _, err := e.Owner.Exec(ctx, "DELETE FROM "+table+" WHERE organization_id IN ($1, $2)", OrgA, OrgB); err != nil {
			t.Fatalf("cleanup %s: %v", table, err)
		}
	}
	if _, err := e.Owner.Exec(ctx, "DELETE FROM organizations WHERE id IN ($1, $2)", OrgA, OrgB); err != nil {
		t.Fatalf("cleanup organizations: %v", err)
	}
}

func requireLocal(t *testing.T, raw string) {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") {
		t.Fatalf("integration tests only run against a local database")
	}
}

// ForgetOrganization removes an organization that a test created through app.create_organization (Setup's cleanup
// only knows OrgA and OrgB), with its memberships and audit events, when the test ends. Audit rows are append-only
// for every role; the local superuser switches the trigger off for its own transaction, as Setup's cleanup does.
func (e *Env) ForgetOrganization(t *testing.T, id string) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		tx, err := e.Owner.Begin(ctx)
		if err != nil {
			t.Errorf("forget organization: %v", err)
			return
		}
		defer func() { _ = tx.Rollback(ctx) }()
		for _, q := range []string{
			"SET LOCAL session_replication_role = replica",
			"DELETE FROM audit_events WHERE organization_id = $1",
			"DELETE FROM memberships WHERE organization_id = $1",
			"DELETE FROM organizations WHERE id = $1",
		} {
			var err error
			if strings.HasPrefix(q, "SET") {
				_, err = tx.Exec(ctx, q)
			} else {
				_, err = tx.Exec(ctx, q, id)
			}
			if err != nil {
				t.Errorf("forget organization: %v", err)
				return
			}
		}
		if err := tx.Commit(ctx); err != nil {
			t.Errorf("forget organization: %v", err)
		}
	})
}
