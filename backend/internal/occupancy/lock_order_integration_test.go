package occupancy

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
)

// seedBookingHold inserts a booking row (a bare one: this package cannot import booking) and its occupancy row for
// [future(startH), future(endH)). expired decides whether the hold lapsed an hour ago or lives another hour.
func seedBookingHold(t *testing.T, env *testdb.Env, f fixture, id string, startH, endH int, expired bool) {
	t.Helper()
	ctx := context.Background()
	if _, err := env.Owner.Exec(ctx, `
INSERT INTO bookings (id, user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency)
VALUES ($1, $2, $3, $4, $5, $6, $7, 'Asia/Bangkok', 'awaiting_payment', '{}', '{}', 30000, 'THB')`,
		id, uid(900), testdb.OrgA, f.venue.ID, f.court.ID, future(startH), future(endH)); err != nil {
		t.Fatal(err)
	}
	exp := time.Now().Add(time.Hour)
	if expired {
		exp = time.Now().Add(-time.Hour)
	}
	if _, err := env.Owner.Exec(ctx, `
INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during, hold_expires_at)
VALUES ($1, $2, 'booking', $3, tstzrange($4, $5, '[)'), $6)`, f.court.ID, testdb.OrgA, id, future(startH), future(endH), exp); err != nil {
		t.Fatal(err)
	}
}

func rowCount(t *testing.T, env *testdb.Env, source string) int {
	t.Helper()
	var n int
	if err := env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM court_occupancy WHERE source_id = $1`, source).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// lockBooking holds the booking row lock in a tenant transaction (a slip verification in progress) until release.
func lockBooking(t *testing.T, env *testdb.Env, id string) (release func()) {
	t.Helper()
	locked, stop, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	var once sync.Once
	go func() {
		done <- env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
			var x int
			if err := tx.QueryRow(context.Background(), `SELECT 1 FROM bookings WHERE id = $1 FOR UPDATE`, id).Scan(&x); err != nil {
				return err
			}
			close(locked)
			<-stop
			return nil
		})
	}()
	select {
	case <-locked:
	case err := <-done:
		t.Fatalf("could not lock the booking: %v", err)
	}
	release = func() {
		once.Do(func() {
			close(stop)
			if err := <-done; err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(release) // a failing assertion must not leave the lock held
	return release
}

// @T1-AC-016
func TestCreateHold_SkipsABookingLockedElsewhere(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	old := uid(1)
	seedBookingHold(t, env, f, old, 10, 12, true)
	release := lockBooking(t, env, old)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	_, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(2), Start: future(10), End: future(12), Now: time.Now()})
	if !errors.Is(err, ErrSlotUnavailable) || time.Since(start) > 2*time.Second {
		t.Fatalf("want ErrSlotUnavailable at once, got %v after %v", err, time.Since(start))
	}
	if rowCount(t, env, old) != 1 {
		t.Fatal("the row of a locked booking was deleted")
	}
	release()
	h, err := hold(context.Background(), env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(2), Start: future(10), End: future(12), Now: time.Now()})
	if err != nil || len(h.ExpiredSourceIDs) != 1 || h.ExpiredSourceIDs[0] != old || rowCount(t, env, old) != 0 {
		t.Fatalf("after release: %+v %v", h, err)
	}
}

// @T1-AC-016
func TestApplyBlackout_SkipsABookingLockedElsewhere(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	old := uid(3)
	seedBookingHold(t, env, f, old, 10, 12, true)
	release := lockBooking(t, env, old)
	run := func(ctx context.Context) (BlackoutResult, error) {
		var res BlackoutResult
		err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) (err error) {
			res, err = ApplyBlackout(ctx, tx, BlackoutInput{CourtID: f.court.ID, Start: future(10), End: future(12), Reason: "resurfacing", Now: time.Now()})
			return
		})
		return res, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	res, err := run(ctx)
	if err != nil || time.Since(start) > 2*time.Second || len(res.ExpiredSourceIDs) != 0 || rowCount(t, env, old) != 1 {
		t.Fatalf("locked booking: %+v %v after %v (row %d)", res, err, time.Since(start), rowCount(t, env, old))
	}
	if len(res.ConflictSourceIDs) != 1 || res.ConflictSourceIDs[0] != old {
		t.Fatalf("the locked booking should be reported as a conflict: %+v", res)
	}
	release()
	if res, err = run(context.Background()); err != nil || len(res.ExpiredSourceIDs) != 1 || rowCount(t, env, old) != 0 {
		t.Fatalf("after release: %+v %v", res, err)
	}
}

// @T1-AC-016
func TestCreateHold_StillClearsUnlockedAndNonBookingExpiredHolds(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	unlocked := uid(4)
	seedBookingHold(t, env, f, unlocked, 10, 11, true)
	if _, err := env.Owner.Exec(context.Background(), `
INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during, hold_expires_at)
VALUES ($1, $2, 'tournament_block', $3, tstzrange($4, $5, '[)'), now() - interval '1 hour')`, f.court.ID, testdb.OrgA, uid(5), future(11), future(12)); err != nil {
		t.Fatal(err)
	}
	h, err := hold(context.Background(), env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(6), Start: future(10), End: future(12), Now: time.Now()})
	if err != nil || len(h.ExpiredSourceIDs) != 2 || rowCount(t, env, unlocked) != 0 || rowCount(t, env, uid(5)) != 0 {
		t.Fatalf("%+v %v", h, err)
	}
}

// @T1-AC-016
func TestCreateHold_NeverDeletesALiveHold(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	live := uid(7)
	seedBookingHold(t, env, f, live, 10, 12, false)
	if _, err := hold(context.Background(), env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(8), Start: future(10), End: future(12), Now: time.Now()}); !errors.Is(err, ErrSlotUnavailable) {
		t.Fatalf("want ErrSlotUnavailable, got %v", err)
	}
	if rowCount(t, env, live) != 1 {
		t.Fatal("a live hold was deleted")
	}
}
