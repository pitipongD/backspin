package database

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Slice 19: WithCustomerTx runs a transaction as backspin_customer for one user (ADR-013). Integration tests; synthetic data.

const (
	custVenue  = "c1000000-0000-4000-8000-000000000001"
	custCourt  = "c2000000-0000-4000-8000-000000000001"
	custBookA  = "c6000000-0000-4000-8000-00000000000a"
	custBookB  = "c6000000-0000-4000-8000-00000000000b"
	custUserA  = "d0000000-0000-4000-8000-00000000000a"
	custUserB  = "d0000000-0000-4000-8000-00000000000b"
	custNobody = "d0000000-0000-4000-8000-0000000000ff"
)

// customerWorld seeds one published venue and court in orgA with a booking for each of two users.
func customerWorld(t *testing.T) (app *Pool) {
	t.Helper()
	app, owner := integrationPools(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := owner.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	exec(`INSERT INTO venues (id, organization_id, name, timezone, status) VALUES ($1, $2, 'Customer test venue', 'Asia/Bangkok', 'published')`, custVenue, orgA)
	exec(`INSERT INTO courts (id, venue_id, organization_id, name, status) VALUES ($1, $2, $3, 'C1', 'active')`, custCourt, custVenue, orgA)
	for _, b := range [][2]string{{custBookA, custUserA}, {custBookB, custUserB}} {
		exec(`INSERT INTO bookings (id, user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency)
		      VALUES ($1, $2, $3, $4, $5, '2026-12-20 03:00+00', '2026-12-20 04:00+00', 'Asia/Bangkok', 'confirmed', '{}', '{}', 30000, 'THB')`,
			b[0], b[1], orgA, custVenue, custCourt)
	}
	t.Cleanup(func() {
		for _, sql := range []string{
			`DELETE FROM bookings WHERE id IN ('` + custBookA + `', '` + custBookB + `')`,
			`DELETE FROM courts WHERE id = '` + custCourt + `'`,
			`DELETE FROM venues WHERE id = '` + custVenue + `'`,
		} {
			if _, err := owner.pool.Exec(ctx, sql); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})
	return app
}

func TestWithCustomerTx_RunsAsTheCustomerRole(t *testing.T) {
	app := customerWorld(t)
	ctx := context.Background()
	var inside string
	if err := app.WithCustomerTx(ctx, custUserA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT current_user").Scan(&inside)
	}); err != nil {
		t.Fatal(err)
	}
	if inside != "backspin_customer" {
		t.Fatalf("inside the transaction the role is %q", inside)
	}
	var after string
	if err := app.pool.QueryRow(ctx, "SELECT current_user").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != "backspin_app" {
		t.Fatalf("after the transaction the role is %q", after)
	}
}

func TestWithCustomerTx_CannotWrite(t *testing.T) {
	app := customerWorld(t)
	ctx := context.Background()
	for name, sql := range map[string]string{
		"update bookings":   "UPDATE bookings SET status = 'cancelled' WHERE id = '" + custBookA + "'",
		"update venues":     "UPDATE venues SET name = 'x' WHERE id = '" + custVenue + "'",
		"delete occupancy":  "DELETE FROM court_occupancy",
		"insert occupancy":  "INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during) VALUES ('" + custCourt + "', '" + orgA + "', 'booking', gen_random_uuid(), tstzrange(now(), now() + interval '1 hour'))",
		"read the ledger":   "SELECT 1 FROM ledger_entries",
		"read memberships":  "SELECT 1 FROM memberships",
		"read occupancy id": "SELECT source_id FROM court_occupancy",
	} {
		err := app.WithCustomerTx(ctx, custUserA, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, sql)
			return err
		})
		if err == nil {
			t.Errorf("%s: the customer transaction was allowed", name)
		}
	}
}

func TestWithCustomerTx_SeesOnlyOwnBookings(t *testing.T) {
	app := customerWorld(t)
	ctx := context.Background()
	count := func(user, where string) (n int) {
		t.Helper()
		if err := app.WithCustomerTx(ctx, user, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT count(*) FROM bookings WHERE "+where).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	both := "id IN ('" + custBookA + "', '" + custBookB + "')"
	if n := count(custUserA, both); n != 1 {
		t.Errorf("user A sees %d of the two bookings", n)
	}
	if n := count(custUserA, "id = '"+custBookB+"'"); n != 0 {
		t.Errorf("user A sees user B's booking")
	}
	if n := count(custUserB, "id = '"+custBookB+"'"); n != 1 {
		t.Errorf("user B does not see their own booking")
	}
	if n := count(custNobody, both); n != 0 {
		t.Errorf("an unknown user sees %d bookings", n)
	}
}

func TestWithCustomerTx_SeesAPublishedVenueButNoOrganizationData(t *testing.T) {
	app := customerWorld(t)
	ctx := context.Background()
	var venues int
	if err := app.WithCustomerTx(ctx, custUserA, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT count(*) FROM venues WHERE id = $1", custVenue).Scan(&venues)
	}); err != nil {
		t.Fatal(err)
	}
	if venues != 1 {
		t.Fatalf("the published venue is not visible to a customer")
	}
	err := app.WithCustomerTx(ctx, custUserA, func(tx pgx.Tx) error {
		var n int
		return tx.QueryRow(ctx, "SELECT count(*) FROM organizations").Scan(&n)
	})
	if err == nil {
		t.Fatal("a customer transaction can read organizations")
	}
}

func TestWithCustomerTx_RejectsBadUserID(t *testing.T) {
	app := customerWorld(t)
	for _, id := range []string{"", "not-a-uuid", custUserA + "'; --", "x"} {
		called := false
		err := app.WithCustomerTx(context.Background(), id, func(tx pgx.Tx) error { called = true; return nil })
		if !errors.Is(err, ErrInvalidTenantContext) || called {
			t.Errorf("user id %q: err=%v called=%v", id, err, called)
		}
	}
}

func TestWithCustomerTx_RoleDoesNotLeakToTheNextTransaction(t *testing.T) {
	app := customerWorld(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for i := 0; i < 50; i++ {
		var got string
		if i%2 == 0 {
			if err := app.WithCustomerTx(ctx, custUserA, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, "SELECT current_user").Scan(&got)
			}); err != nil {
				t.Fatal(err)
			}
			if got != "backspin_customer" {
				t.Fatalf("round %d: customer transaction ran as %q", i, got)
			}
		} else {
			if err := app.WithTenantTx(ctx, TenantContext{OrgIDs: []string{orgA}}, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, "SELECT current_user").Scan(&got)
			}); err != nil {
				t.Fatal(err)
			}
			if got != "backspin_app" {
				t.Fatalf("round %d: tenant transaction ran as %q (role leaked)", i, got)
			}
		}
	}
}

func TestWithCustomerTx_RollsBackOnError(t *testing.T) {
	app := customerWorld(t)
	ctx := context.Background()
	boom := errors.New("boom")
	err := app.WithCustomerTx(ctx, custUserA, func(tx pgx.Tx) error { return boom })
	if !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
}

// Slice 20: WithActorTx is a tenant transaction with app.actor = 'customer' set for its length only.

func TestWithActorTx_SetsTheActorOnlyInsideTheTransaction(t *testing.T) {
	app := customerWorld(t)
	ctx := context.Background()
	tc := TenantContext{UserID: custUserA, OrgIDs: []string{orgA}}
	var inside, user string
	if err := app.WithActorTx(ctx, tc, "customer", func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT current_setting('app.actor', true), current_setting('app.user_id', true)").Scan(&inside, &user)
	}); err != nil {
		t.Fatal(err)
	}
	if inside != "customer" || user != custUserA {
		t.Fatalf("inside: actor %q user %q", inside, user)
	}
	for i := 0; i < 20; i++ { // pooled connections must not carry the actor to the next transaction
		var after string
		if err := app.WithTenantTx(ctx, tc, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, "SELECT COALESCE(current_setting('app.actor', true), '')").Scan(&after)
		}); err != nil {
			t.Fatal(err)
		}
		if after != "" {
			t.Fatalf("round %d: the actor %q leaked into a later transaction", i, after)
		}
	}
}

func TestWithActorTx_RejectsOtherActorsAndMissingUser(t *testing.T) {
	app := customerWorld(t)
	for name, c := range map[string]struct {
		actor string
		tc    TenantContext
	}{
		"staff":        {"staff", TenantContext{UserID: custUserA, OrgIDs: []string{orgA}}},
		"empty":        {"", TenantContext{UserID: custUserA, OrgIDs: []string{orgA}}},
		"injection":    {"customer'; --", TenantContext{UserID: custUserA, OrgIDs: []string{orgA}}},
		"no user":      {"customer", TenantContext{OrgIDs: []string{orgA}}},
		"bad user":     {"customer", TenantContext{UserID: "x", OrgIDs: []string{orgA}}},
		"bad org":      {"customer", TenantContext{UserID: custUserA, OrgIDs: []string{"x"}}},
		"no org given": {"customer", TenantContext{UserID: custUserA}},
	} {
		called := false
		err := app.WithActorTx(context.Background(), c.tc, c.actor, func(tx pgx.Tx) error { called = true; return nil })
		if err == nil || called {
			t.Errorf("%s: err=%v called=%v", name, err, called)
		}
	}
}

func TestWithActorTx_ConfinesWritesToTheCallersBookings(t *testing.T) {
	app := customerWorld(t)
	ctx := context.Background()
	tc := TenantContext{UserID: custUserA, OrgIDs: []string{orgA}}
	var own, other int64
	err := app.WithActorTx(ctx, tc, "customer", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "UPDATE bookings SET reschedule_count = reschedule_count WHERE id = $1", custBookA)
		if err != nil {
			return err
		}
		own = tag.RowsAffected()
		tag, err = tx.Exec(ctx, "UPDATE bookings SET reschedule_count = reschedule_count WHERE id = $1", custBookB)
		other = tag.RowsAffected()
		return err
	})
	if err != nil || own != 1 || other != 0 {
		t.Fatalf("own %d other %d err %v", own, other, err)
	}
}
