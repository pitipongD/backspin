package membership

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
)

var t0 = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

// fixed identities: the same user numbers are used across tests; testdb cleans users between tests only through
// the tenant tables, so the harness removes what it creates.
func uid(n int) string { return fmt.Sprintf("c3000000-0000-4000-8000-%012d", n) }
func vid(n int) string { return fmt.Sprintf("c4000000-0000-4000-8000-%012d", n) }

type harness struct{ env *testdb.Env }

func newHarness(t *testing.T) *harness {
	t.Helper()
	env := testdb.Setup(t)
	ctx := context.Background()
	h := &harness{env: env}
	for n := 1; n <= 8; n++ {
		if _, err := env.Owner.Exec(ctx, `INSERT INTO users (id, email_normalized, email_verified_at, password_hash)
VALUES ($1, $2, now(), 'pbkdf2-sha256$1$a$b') ON CONFLICT DO NOTHING`, uid(n), fmt.Sprintf("m%d@example.com", n)); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range []struct {
		id, org string
	}{{vid(1), testdb.OrgA}, {vid(2), testdb.OrgA}, {vid(3), testdb.OrgB}} {
		if _, err := env.Owner.Exec(ctx, `INSERT INTO venues (id, organization_id, name, timezone, status) VALUES ($1, $2, 'V', 'Asia/Bangkok', 'published') ON CONFLICT DO NOTHING`, v.id, v.org); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = env.Owner.Exec(ctx, `DELETE FROM invitations WHERE invited_by::text LIKE 'c3000000-%'`)
		_, _ = env.Owner.Exec(ctx, `DELETE FROM memberships WHERE user_id::text LIKE 'c3000000-%'`)
		_, _ = env.Owner.Exec(ctx, `DELETE FROM users WHERE id::text LIKE 'c3000000-%'`)
	})
	return h
}

// seed inserts a membership with the owner connection (the first owner has no runtime path).
func (h *harness) seed(t *testing.T, user, org, role, venue string, functions []string, expires *time.Time) string {
	t.Helper()
	var v any
	if venue != "" {
		v = venue
	}
	if functions == nil {
		functions = []string{}
	}
	var id string
	if err := h.env.Owner.QueryRow(context.Background(), `INSERT INTO memberships (user_id, organization_id, role, venue_id, functions, granted_by, granted_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $1, $6, $7) RETURNING id::text`, user, org, role, v, functions, t0.Add(-time.Hour), expires).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// run executes fn in a tenant transaction for the actor and organization, committing on nil.
func (h *harness) run(actor, org string, fn func(tx pgx.Tx) error) error {
	return h.env.App.WithTenantTx(context.Background(), database.TenantContext{UserID: actor, OrgIDs: []string{org}}, fn)
}

func (h *harness) grant(actor, org string, g Grant) (string, error) {
	var id string
	err := h.run(actor, org, func(tx pgx.Tx) (err error) {
		id, err = GrantMembership(context.Background(), tx, actor, g, "test reason", t0)
		return
	})
	return id, err
}

func (h *harness) revoke(actor, org, membershipID string) error {
	return h.run(actor, org, func(tx pgx.Tx) error {
		return RevokeMembership(context.Background(), tx, actor, membershipID, "test reason", t0)
	})
}

func (h *harness) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := h.env.Owner.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
