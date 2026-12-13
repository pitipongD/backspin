package booking

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// failFor makes the tenant transaction of one organization fail, to prove the sweep carries on with the others.
type failFor struct {
	*database.Pool
	org string
}

func (f failFor) WithTenantTx(ctx context.Context, tc database.TenantContext, fn func(tx pgx.Tx) error) error {
	if len(tc.OrgIDs) == 1 && tc.OrgIDs[0] == f.org {
		return errors.New("injected failure for " + f.org)
	}
	return f.Pool.WithTenantTx(ctx, tc, fn)
}

// @T1-AC-016
func TestSweep_ExpiresDueBookingsOfTwoOrganizations(t *testing.T) {
	env := testdb.Setup(t)
	worker := testdb.OpenWorker(t)
	fa := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	fb := testfixture.New(t, env, testdb.OrgB, testfixture.DefaultPolicy())
	t0 := time.Now()
	ba, _ := create(t, env, testdb.OrgA, input(fa, "a", 17, 18, t0))
	bb, _ := create(t, env, testdb.OrgB, input(fb, "b", 17, 18, t0))

	res, err := Sweep(context.Background(), worker, t0.Add(time.Hour), quiet)
	if err != nil {
		t.Fatal(err)
	}
	if res != (SweepResult{Organizations: 2, Expired: 2, Failed: 0}) {
		t.Fatalf("result %+v", res)
	}
	for _, id := range []string{ba.ID, bb.ID} {
		if s := status(t, env, id); s != Expired {
			t.Fatalf("booking %s is %s", id, s)
		}
		if n := count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", id); n != 0 {
			t.Fatalf("occupancy row remains for %s", id)
		}
		if n := count(t, env, "SELECT count(*) FROM booking_events WHERE booking_id = $1 AND to_status = 'expired' AND reason = 'hold expired' AND actor_id IS NULL", id); n != 1 {
			t.Fatalf("expiry events for %s: %d", id, n)
		}
	}
}

func TestSweep_FreesTheSlotWithoutAnyBooking(t *testing.T) {
	env := testdb.Setup(t)
	worker := testdb.OpenWorker(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	old, _ := create(t, env, testdb.OrgA, input(f, "old", 17, 18, t0))
	if _, err := Sweep(context.Background(), worker, t0.Add(time.Hour), quiet); err != nil {
		t.Fatal(err)
	}
	if s := status(t, env, old.ID); s != Expired {
		t.Fatalf("old booking is %s before anyone else booked", s)
	}
	b, err := create(t, env, testdb.OrgA, input(f, "new", 17, 18, t0.Add(2*time.Hour)))
	if err != nil {
		t.Fatalf("slot not free after the sweep: %v", err)
	}
	if n := count(t, env, "SELECT count(*) FROM court_occupancy WHERE court_id = $1", f.Court.ID); n != 1 || b.ID == old.ID {
		t.Fatalf("occupancy rows %d", n)
	}
}

func TestSweep_LeavesUndueAndOtherRowsAlone(t *testing.T) {
	env := testdb.Setup(t)
	worker := testdb.OpenWorker(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	live, _ := create(t, env, testdb.OrgA, input(f, "live", 17, 18, t0))
	noExpiry, _ := create(t, env, testdb.OrgA, input(f, "noexp", 19, 20, t0))
	if _, err := env.Owner.Exec(context.Background(), "UPDATE court_occupancy SET hold_expires_at = NULL WHERE source_id = $1", noExpiry.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Owner.Exec(context.Background(),
		`INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
		 VALUES ($1, $2, 'blackout', gen_random_uuid(), tstzrange($3, $4))`,
		f.Court.ID, testdb.OrgA, testfixture.Tomorrow(21), testfixture.Tomorrow(22)); err != nil {
		t.Fatal(err)
	}
	// Sweep before the live hold's expiry: nothing is due.
	res, err := Sweep(context.Background(), worker, t0.Add(time.Second), quiet)
	if err != nil || res != (SweepResult{}) {
		t.Fatalf("res %+v err %v", res, err)
	}
	for _, id := range []string{live.ID, noExpiry.ID} {
		if s := status(t, env, id); s != Held {
			t.Fatalf("booking %s changed to %s", id, s)
		}
	}
	// Even long after, a row without an expiry and a blackout stay.
	if _, err := Sweep(context.Background(), worker, t0.Add(48*time.Hour), quiet); err != nil {
		t.Fatal(err)
	}
	if s := status(t, env, noExpiry.ID); s != Held {
		t.Fatalf("a row without expiry was expired: %s", s)
	}
	if n := count(t, env, "SELECT count(*) FROM court_occupancy WHERE court_id = $1 AND source_type = 'blackout'", f.Court.ID); n != 1 {
		t.Fatalf("blackout rows: %d", n)
	}
	if s := status(t, env, live.ID); s != Expired {
		t.Fatalf("the due hold was not expired: %s", s)
	}
}

func TestSweep_OneOrganizationFailureDoesNotBlockOthers(t *testing.T) {
	env := testdb.Setup(t)
	worker := testdb.OpenWorker(t)
	fa := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	fb := testfixture.New(t, env, testdb.OrgB, testfixture.DefaultPolicy())
	t0 := time.Now()
	ba, _ := create(t, env, testdb.OrgA, input(fa, "a", 17, 18, t0))
	bb, _ := create(t, env, testdb.OrgB, input(fb, "b", 17, 18, t0))

	res, err := Sweep(context.Background(), failFor{Pool: worker, org: testdb.OrgA}, t0.Add(time.Hour), quiet)
	if err == nil || res.Failed != 1 || res.Expired != 1 || res.Organizations != 2 {
		t.Fatalf("res %+v err %v", res, err)
	}
	if strings.Contains(err.Error(), testdb.OrgA) || strings.Contains(err.Error(), "injected") {
		t.Fatalf("error text leaks detail: %v", err)
	}
	if status(t, env, ba.ID) != Held || status(t, env, bb.ID) != Expired {
		t.Fatalf("A is %s, B is %s", status(t, env, ba.ID), status(t, env, bb.ID))
	}
}

func TestSweep_IsIdempotentAndHarmlessWhenEmpty(t *testing.T) {
	env := testdb.Setup(t)
	worker := testdb.OpenWorker(t)
	if res, err := Sweep(context.Background(), worker, time.Now(), quiet); err != nil || res != (SweepResult{}) {
		t.Fatalf("empty: %+v %v", res, err)
	}
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	create(t, env, testdb.OrgA, input(f, "x", 17, 18, t0))
	if res, err := Sweep(context.Background(), worker, t0.Add(time.Hour), quiet); err != nil || res.Expired != 1 {
		t.Fatalf("first: %+v %v", res, err)
	}
	if res, err := Sweep(context.Background(), worker, t0.Add(time.Hour), quiet); err != nil || res != (SweepResult{}) {
		t.Fatalf("second: %+v %v", res, err)
	}
}

func TestSweep_WorkerSeesNoTenantRowsWithoutContext(t *testing.T) {
	env := testdb.Setup(t)
	worker := testdb.OpenWorker(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	create(t, env, testdb.OrgA, input(f, "x", 17, 18, time.Now()))
	tx, err := worker.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	var n int
	if err := tx.QueryRow(context.Background(), "SELECT count(*) FROM bookings").Scan(&n); err != nil || n != 0 {
		t.Fatalf("worker without context sees %d bookings (err %v)", n, err)
	}
}
