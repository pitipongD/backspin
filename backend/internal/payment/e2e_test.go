package payment

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// The Troops flow end to end (TJ-R1): book 17:00-19:00, ask to pay, send the slip, staff verify, booking confirmed,
// ledger balanced at the quoted total, event queued, no orphans, and the slot is taken for everyone else.
func TestE2E_TroopsSlipBooking(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b := newBooking(t, env, f, "troops-1", user1, 17, 19, t0)
	in := newIntent(t, env, b.ID, t0)
	if _, err := submit(t, env, b.ID, slipA, t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	r, err := verify(env, t, testdb.OrgA, in.ID, in.AmountMinor, t0.Add(5*time.Minute))
	if err != nil || r.Outcome != "confirmed" {
		t.Fatalf("verification: %+v %v", r, err)
	}
	if bookingStatus(t, env, b.ID) != booking.Confirmed {
		t.Fatal("booking not confirmed")
	}
	assertSingleConfirmation(t, env, b.ID, 60000)
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		o, err := occupancy.FindOrphans(context.Background(), tx)
		if err != nil || len(o.OccupancyWithoutBooking)+len(o.BlockingBookingWithoutOccupancy) != 0 {
			t.Errorf("orphans after the flow: %+v %v", o, err)
		}
		return nil
	})
	err = run(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := booking.Create(context.Background(), tx, booking.CreateInput{UserID: user2, CourtID: f.Court.ID, IdempotencyKey: "troops-2",
			Start: testfixture.Tomorrow(18), End: testfixture.Tomorrow(19), Now: t0.Add(time.Hour)})
		return err
	})
	if !errors.Is(err, occupancy.ErrSlotUnavailable) {
		t.Fatalf("the confirmed slot must be unavailable, got %v", err)
	}
}
