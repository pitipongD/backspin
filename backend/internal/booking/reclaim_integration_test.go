package booking

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// lateBooking creates a booking at now, moves it to awaiting_payment and records a succeeded intent (the state
// payment.VerifySlip leaves before it asks for a re-claim). withException adds the open late_payment exception
// that the database guard requires for an expired booking.
func lateBooking(t *testing.T, env *testdb.Env, f testfixture.Fixture, key string, now time.Time, withException bool) Booking {
	t.Helper()
	b, err := create(t, env, testdb.OrgA, input(f, key, 17, 19, now))
	if err != nil {
		t.Fatal(err)
	}
	if err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		return TransitionAt(context.Background(), tx, b.ID, AwaitingPayment, nil, "slip submitted", now)
	}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	var pid string
	if err := env.Owner.QueryRow(ctx, `INSERT INTO payment_intents (organization_id, booking_id, method, amount_minor, currency, status)
VALUES ($1, $2, 'bank_transfer_slip', $3, 'THB', 'succeeded') RETURNING id::text`, testdb.OrgA, b.ID, b.TotalMinor).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if withException {
		if _, err := env.Owner.Exec(ctx, `INSERT INTO payment_exceptions (organization_id, payment_id, kind, status) VALUES ($1, $2, 'late_payment', 'open')`, testdb.OrgA, pid); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

func sweep(t *testing.T, env *testdb.Env, now time.Time) {
	t.Helper()
	if err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error { _, err := ExpireDue(context.Background(), tx, now); return err }); err != nil {
		t.Fatal(err)
	}
}

func reclaim(t *testing.T, env *testdb.Env, id string, now time.Time) error {
	t.Helper()
	verifier := testfixture.ID(902)
	return tx(t, env, testdb.OrgA, func(tx pgx.Tx) error { return Reclaim(context.Background(), tx, id, &verifier, now) })
}

// @T1-AC-092
func TestReclaim_ExpiredBookingWithFreeSlotIsConfirmed(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b := lateBooking(t, env, f, "r1", t0, true)
	late := t0.Add(20 * time.Minute)
	sweep(t, env, late)
	if status(t, env, b.ID) != Expired || count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 0 {
		t.Fatal("setup: booking should be expired with no occupancy")
	}
	if err := reclaim(t, env, b.ID, late); err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	if status(t, env, b.ID) != Confirmed {
		t.Fatalf("status = %s", status(t, env, b.ID))
	}
	if count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1 AND hold_expires_at IS NULL", b.ID) != 1 ||
		count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 1 {
		t.Fatal("expected one permanent occupancy row")
	}
	if count(t, env, "SELECT count(*) FROM booking_events WHERE booking_id = $1 AND from_status = 'expired' AND to_status = 'confirmed' AND actor_id = $2 AND reason LIKE '%after the hold expired%'", b.ID, testfixture.ID(902)) != 1 {
		t.Fatal("expected one expired->confirmed event with the verifier as actor")
	}
	if count(t, env, "SELECT version FROM bookings WHERE id = $1", b.ID) < 2 {
		t.Fatal("version not bumped")
	}
}

// @T1-AC-092
func TestReclaim_AwaitingBookingWithExpiredRowIsConfirmedWithoutNewRow(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b := lateBooking(t, env, f, "r2", t0, false) // no sweep: the hold row still exists
	var rowID string
	if err := env.Owner.QueryRow(context.Background(), "SELECT id::text FROM court_occupancy WHERE source_id = $1", b.ID).Scan(&rowID); err != nil {
		t.Fatal(err)
	}
	if err := reclaim(t, env, b.ID, t0.Add(20*time.Minute)); err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	if status(t, env, b.ID) != Confirmed || count(t, env, "SELECT count(*) FROM court_occupancy WHERE id = $1 AND hold_expires_at IS NULL", rowID) != 1 ||
		count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 1 {
		t.Fatal("the existing row should be made permanent, not duplicated")
	}
}

// @T1-AC-092
func TestReclaim_StartedOrWrongStatusIsRefusedAndChangesNothing(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b := lateBooking(t, env, f, "r3", t0, true)
	sweep(t, env, t0.Add(20*time.Minute))
	if err := reclaim(t, env, b.ID, b.Start); !errors.Is(err, ErrReclaimTooLate) { // now == start
		t.Fatalf("at the start: %v", err)
	}
	if status(t, env, b.ID) != Expired || count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 0 {
		t.Fatal("a refused re-claim changed something")
	}
	if err := reclaim(t, env, b.ID, b.Start.Add(-time.Second)); err != nil { // one second before the start is allowed
		t.Fatalf("one second before the start: %v", err)
	}

	held, err := create(t, env, testdb.OrgA, input(f, "r4", 10, 11, t0))
	if err != nil {
		t.Fatal(err)
	}
	if err := reclaim(t, env, held.ID, t0); !errors.Is(err, ErrReclaimNotAllowed) {
		t.Fatalf("held: %v", err)
	}
	cancelled, err := create(t, env, testdb.OrgA, input(f, "r5", 12, 13, t0))
	if err != nil {
		t.Fatal(err)
	}
	if err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		return TransitionAt(context.Background(), tx, cancelled.ID, Cancelled, nil, "customer", t0)
	}); err != nil {
		t.Fatal(err)
	}
	if err := reclaim(t, env, cancelled.ID, t0); !errors.Is(err, ErrReclaimNotAllowed) {
		t.Fatalf("cancelled: %v", err)
	}
	if status(t, env, cancelled.ID) != Cancelled {
		t.Fatal("a cancelled booking was revived")
	}
}

// @T1-AC-092
func TestReclaim_SlotTakenKeepsTheTransactionUsable(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	a := lateBooking(t, env, f, "r6", t0, true)
	late := t0.Add(20 * time.Minute)
	if _, err := create(t, env, testdb.OrgA, CreateInput{UserID: user2, CourtID: f.Court.ID, IdempotencyKey: "r6b", Start: a.Start, End: a.End, Now: late}); err != nil {
		t.Fatal(err) // takes over the expired hold
	}
	err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		if err := Reclaim(context.Background(), tx, a.ID, nil, late); !errors.Is(err, occupancy.ErrSlotUnavailable) {
			t.Errorf("slot taken: %v", err)
		}
		_, qerr := tx.Exec(context.Background(), "SELECT 1") // fails with "transaction aborted" without the savepoint
		return qerr
	})
	if err != nil {
		t.Fatalf("the surrounding transaction was poisoned: %v", err)
	}
	if status(t, env, a.ID) != Expired {
		t.Fatalf("status = %s", status(t, env, a.ID))
	}
}

// @T1-AC-092
func TestReclaim_WithoutTheLateExceptionTheDatabaseRefuses(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b := lateBooking(t, env, f, "r7", t0, false)
	late := t0.Add(20 * time.Minute)
	sweep(t, env, late)
	err := reclaim(t, env, b.ID, late)
	if err == nil {
		t.Fatal("re-claim without the exception succeeded")
	}
	for _, soft := range []error{ErrReclaimNotAllowed, ErrReclaimTooLate, occupancy.ErrSlotUnavailable, occupancy.ErrCourtNotBookable, occupancy.ErrSourceConflict} {
		if errors.Is(err, soft) {
			t.Fatalf("a guard failure must not look like a soft refusal: %v", err)
		}
	}
	if status(t, env, b.ID) != Expired || count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 0 {
		t.Fatal("a guarded failure left an occupancy row or a status change")
	}
}
