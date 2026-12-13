package payment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// @T1-AC-016
// A customer books the slot of a lapsed hold while staff verify that hold's slip. Both orders of arrival must end
// without a deadlock error and with exactly one live occupancy row on the court.
func TestPayment_CreateRacingLateVerifyNeverDeadlocks(t *testing.T) {
	env := testdb.Setup(t)
	for round := 0; round < 25; round++ {
		f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
		t0 := time.Now()
		a := newBooking(t, env, f, fmt.Sprintf("ra-%d", round), user1, 17, 19, t0)
		in := newIntent(t, env, a.ID, t0)
		if _, err := submit(t, env, a.ID, slipN(round), t0); err != nil {
			t.Fatal(err)
		}
		late := t0.Add(20 * time.Minute)
		var wg sync.WaitGroup
		var verr, cerr error
		wg.Add(2)
		go func() { defer wg.Done(); _, verr = verify(env, t, testdb.OrgA, in.ID, 60000, late) }()
		go func() {
			defer wg.Done()
			cerr = run(t, env, testdb.OrgA, func(tx pgx.Tx) error {
				_, err := booking.Create(context.Background(), tx, booking.CreateInput{UserID: user2, CourtID: f.Court.ID,
					IdempotencyKey: fmt.Sprintf("rb-%d", round), Start: a.Start, End: a.End, Now: late})
				return err
			})
		}()
		wg.Wait()
		for _, err := range []error{verr, cerr} {
			if err != nil && (strings.Contains(err.Error(), "deadlock") || !errors.Is(err, occupancy.ErrSlotUnavailable)) {
				t.Fatalf("round %d: verify=%v create=%v", round, verr, cerr)
			}
		}
		if verr != nil {
			t.Fatalf("round %d: verification failed: %v", round, verr)
		}
		if n := count(t, env, "SELECT count(*) FROM court_occupancy WHERE court_id = $1", f.Court.ID); n != 1 {
			t.Fatalf("round %d: %d occupancy rows on the court", round, n)
		}
	}
}

// @T1-AC-016
// A late verification that re-claims a slot takes the court row exclusively, so it queues behind a booking creation
// that is already inside the court (which holds the row FOR SHARE) instead of racing it for the occupancy row. The
// outside transaction below stands for that creation; the verification must wait for it and then finish.
func TestPayment_ReclaimWaitsForAnInFlightCreateOnTheCourt(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	a := newBooking(t, env, f, "wait-a", user1, 17, 19, t0)
	in := newIntent(t, env, a.ID, t0)
	if _, err := submit(t, env, a.ID, slipN(1), t0); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	gate, err := env.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback(ctx)
	if _, err := gate.Exec(ctx, `SELECT 1 FROM courts WHERE id = $1 FOR SHARE`, f.Court.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := verify(env, t, testdb.OrgA, in.ID, 60000, t0.Add(20*time.Minute))
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the re-claim did not wait for the court row (finished with %v)", err)
	case <-time.After(500 * time.Millisecond):
	}
	if err := gate.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("verification failed after the court was released: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the re-claim never finished")
	}
}
