package database

import (
	"context"
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Unit tests (no database).

func TestTenantContextSettings(t *testing.T) {
	const a = "11111111-1111-1111-1111-111111111111"
	const b = "22222222-2222-2222-2222-222222222222"
	_, orgs, err := TenantContext{OrgIDs: []string{a, b}}.settings()
	if err != nil || orgs != "{"+a+","+b+"}" {
		t.Fatalf("unexpected result %q, %v", orgs, err)
	}
	_, orgs, err = TenantContext{}.settings()
	if err != nil || orgs != "{}" {
		t.Fatalf("empty context should be {} without error, got %q, %v", orgs, err)
	}
}

func TestTenantContextRejectsNonUUID(t *testing.T) {
	bad := []TenantContext{
		{UserID: "not-a-uuid"},
		{OrgIDs: []string{"11111111-1111-1111-1111-111111111111", "x}'; drop table organizations; --"}},
		{OrgIDs: []string{"{11111111-1111-1111-1111-111111111111}"}},
	}
	for _, tc := range bad {
		if _, _, err := tc.settings(); !errors.Is(err, ErrInvalidTenantContext) {
			t.Fatalf("expected ErrInvalidTenantContext for %+v, got %v", tc, err)
		}
	}
}

func TestOpenHidesTheURLInErrors(t *testing.T) {
	_, err := Open(context.Background(), "postgres://user:topsecret@host:notaport/db", "test")
	if err == nil {
		t.Fatal("expected an error for an invalid URL")
	}
	if msg := err.Error(); containsAny(msg, "topsecret", "user") {
		t.Fatalf("error leaks the connection URL: %q", msg)
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
	}
	return false
}

// Integration tests against the local container (scripts/db.sh up, migrate, roles).
// They run only when TEST_DATABASE_URL (runtime role) and TEST_DATABASE_OWNER_URL (owner, for seeding) are set,
// and refuse any host other than the local machine. Synthetic data only.

const (
	orgA = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	orgB = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
)

func requireLocal(t *testing.T, raw string) {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") {
		t.Fatalf("integration tests only run against a local database")
	}
}

func integrationPools(t *testing.T) (app *Pool, owner *Pool) {
	t.Helper()
	appURL, ownerURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appURL == "" || ownerURL == "" {
		t.Skip("TEST_DATABASE_URL and TEST_DATABASE_OWNER_URL not set; skipping database integration tests")
	}
	requireLocal(t, appURL)
	requireLocal(t, ownerURL)
	ctx := context.Background()
	var err error
	if app, err = Open(ctx, appURL, "tennisone-test"); err != nil {
		t.Fatalf("open app pool: %v", err)
	}
	if owner, err = Open(ctx, ownerURL, "tennisone-test-owner"); err != nil {
		t.Fatalf("open owner pool: %v", err)
	}
	t.Cleanup(func() { app.Close(); owner.Close() })

	cleanup := func() {
		// Owner is a superuser locally, so it bypasses RLS; only the two synthetic test rows are touched.
		if _, err := owner.pool.Exec(ctx, "DELETE FROM organizations WHERE id IN ($1, $2)", orgA, orgB); err != nil {
			t.Fatalf("cleanup: %v", err)
		}
	}
	cleanup()
	if _, err := owner.pool.Exec(ctx,
		"INSERT INTO organizations (id, legal_name, display_name) VALUES ($1, 'Club A Co', 'Club A'), ($2, 'Club B Co', 'Club B')",
		orgA, orgB); err != nil {
		t.Fatalf("seed: %v", err)
	}
	t.Cleanup(cleanup)
	return app, owner
}

func countOrgs(ctx context.Context, tx pgx.Tx) (n int, err error) {
	err = tx.QueryRow(ctx, "SELECT count(*) FROM organizations WHERE id IN ($1, $2)", orgA, orgB).Scan(&n)
	return n, err
}

func TestIntegrationRuntimeRoleAndPing(t *testing.T) {
	app, _ := integrationPools(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := app.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	var user string
	var super, bypass bool
	err := app.pool.QueryRow(ctx,
		"SELECT current_user, r.rolsuper, r.rolbypassrls FROM pg_roles r WHERE r.rolname = current_user").
		Scan(&user, &super, &bypass)
	if err != nil {
		t.Fatalf("role query: %v", err)
	}
	if user != "tennisone_app" || super || bypass {
		t.Fatalf("pool must use the non-owner runtime role, got %s super=%v bypassrls=%v", user, super, bypass)
	}
}

func TestIntegrationTenantIsolation(t *testing.T) {
	app, _ := integrationPools(t)
	ctx := context.Background()

	// No context: no rows.
	err := app.WithTenantTx(ctx, TenantContext{}, func(tx pgx.Tx) error {
		n, err := countOrgs(ctx, tx)
		if err == nil && n != 0 {
			t.Errorf("rows visible without tenant context: %d", n)
		}
		return err
	})
	if err != nil {
		t.Fatalf("empty context tx: %v", err)
	}

	// Org A only.
	err = app.WithTenantTx(ctx, TenantContext{OrgIDs: []string{orgA}}, func(tx pgx.Tx) error {
		var id string
		if err := tx.QueryRow(ctx, "SELECT id::text FROM organizations WHERE id IN ($1, $2)", orgA, orgB).Scan(&id); err != nil {
			return err
		}
		if id != orgA {
			t.Errorf("expected only org A, got %s", id)
		}
		n, err := countOrgs(ctx, tx)
		if err == nil && n != 1 {
			t.Errorf("expected exactly one visible organization, got %d", n)
		}
		return err
	})
	if err != nil {
		t.Fatalf("org A tx: %v", err)
	}

	// Both orgs.
	err = app.WithTenantTx(ctx, TenantContext{OrgIDs: []string{orgA, orgB}}, func(tx pgx.Tx) error {
		n, err := countOrgs(ctx, tx)
		if err == nil && n != 2 {
			t.Errorf("expected two visible organizations, got %d", n)
		}
		return err
	})
	if err != nil {
		t.Fatalf("both orgs tx: %v", err)
	}
}

func TestIntegrationContextDoesNotLeakAfterTransaction(t *testing.T) {
	app, _ := integrationPools(t)
	ctx := context.Background()
	if err := app.WithTenantTx(ctx, TenantContext{OrgIDs: []string{orgA}}, func(pgx.Tx) error { return nil }); err != nil {
		t.Fatalf("tx: %v", err)
	}
	// Same pool, any connection, no tenant context: nothing may be visible.
	var n int
	if err := app.pool.QueryRow(ctx, "SELECT count(*) FROM organizations WHERE id IN ($1, $2)", orgA, orgB).Scan(&n); err != nil {
		t.Fatalf("query: %v", err)
	}
	if n != 0 {
		t.Fatalf("tenant context leaked outside its transaction: %d rows visible", n)
	}
}

func TestIntegrationCrossTenantUpdateAffectsNothing(t *testing.T) {
	app, owner := integrationPools(t)
	ctx := context.Background()
	err := app.WithTenantTx(ctx, TenantContext{OrgIDs: []string{orgA}}, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE organizations SET display_name = 'hijacked' WHERE id = $1", orgB)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Errorf("cross-tenant update changed %d rows", tag.RowsAffected())
		}
		return nil
	})
	if err != nil {
		t.Fatalf("tx: %v", err)
	}
	var name string
	if err := owner.pool.QueryRow(ctx, "SELECT display_name FROM organizations WHERE id = $1", orgB).Scan(&name); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if name != "Club B" {
		t.Fatalf("org B was modified: %q", name)
	}
}

func TestIntegrationRollbackOnError(t *testing.T) {
	app, owner := integrationPools(t)
	ctx := context.Background()
	boom := errors.New("boom")
	err := app.WithTenantTx(ctx, TenantContext{OrgIDs: []string{orgA}}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE organizations SET display_name = 'changed' WHERE id = $1", orgA); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("expected the callback error, got %v", err)
	}
	var name string
	if err := owner.pool.QueryRow(ctx, "SELECT display_name FROM organizations WHERE id = $1", orgA).Scan(&name); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if name != "Club A" {
		t.Fatalf("update was not rolled back: %q", name)
	}
}

func TestIntegrationInvalidContextSendsNothing(t *testing.T) {
	app, _ := integrationPools(t)
	called := false
	err := app.WithTenantTx(context.Background(), TenantContext{OrgIDs: []string{"nope"}}, func(pgx.Tx) error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrInvalidTenantContext) || called {
		t.Fatalf("expected ErrInvalidTenantContext without running fn (err=%v, called=%v)", err, called)
	}
}
