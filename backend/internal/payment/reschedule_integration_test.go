package payment

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/cancellation"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/pricing"
	"backspin/backend/internal/refund"
	"backspin/backend/internal/testfixture"
)

func intp(n int) *int { return &n }

// publishReschedulePolicy publishes a cancellation policy that allows `limit` reschedules with `notice` hours' notice.
func publishReschedulePolicy(t *testing.T, env *testdb.Env, venue string, limit, notice int) cancellation.Policy {
	t.Helper()
	var p cancellation.Policy
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		p, err = cancellation.Publish(context.Background(), tx, cancellation.Policy{VenueID: venue, OrganizationID: testdb.OrgA,
			EffectiveFrom: time.Now().Add(-time.Hour), CustomerTiers: standardTiers, VenueCancelRefundPercent: 100,
			RescheduleLimit: intp(limit), RescheduleNoticeHours: intp(notice)})
		return
	})
	return p
}

// confirmedAt returns a confirmed booking of court c from day offset `day` startH-endH, paid with the given slip hash.
func confirmedAt(t *testing.T, env *testdb.Env, f testfixture.Fixture, courtID, key string, day, startH, endH int, slip string) booking.Booking {
	t.Helper()
	now := time.Now()
	var b booking.Booking
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		b, err = booking.Create(context.Background(), tx, booking.CreateInput{UserID: user1, CourtID: courtID, IdempotencyKey: key,
			Start: testfixture.Day(day, startH), End: testfixture.Day(day, endH), Now: now})
		return
	})
	in := newIntent(t, env, b.ID, now)
	if _, err := submit(t, env, b.ID, slip, now); err != nil {
		t.Fatal(err)
	}
	if r, err := verify(env, t, testdb.OrgA, in.ID, in.AmountMinor, now); err != nil || r.Outcome != "confirmed" {
		t.Fatalf("verify: %+v %v", r, err)
	}
	return b
}

func reschedule(t *testing.T, env *testdb.Env, in booking.RescheduleInput) (booking.RescheduleResult, error) {
	t.Helper()
	var r booking.RescheduleResult
	err := run(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) { r, err = booking.Reschedule(context.Background(), tx, in); return })
	return r, err
}

// move builds a request to move b to day offset `day` startH-endH on courtID, decided 48 hours before b starts.
func move(b booking.Booking, courtID string, day, startH, endH int) booking.RescheduleInput {
	return booking.RescheduleInput{BookingID: b.ID, ActorID: customer, Reason: "plans changed", NewCourtID: courtID,
		NewStart: testfixture.Day(day, startH), NewEnd: testfixture.Day(day, endH), Now: b.Start.Add(-48 * time.Hour)}
}

func slot(t *testing.T, env *testdb.Env, id string) (courtID string, start, end time.Time, n int) {
	t.Helper()
	if err := env.Owner.QueryRow(context.Background(), `SELECT court_id::text, starts_at, ends_at, reschedule_count FROM bookings WHERE id = $1`, id).Scan(&courtID, &start, &end, &n); err != nil {
		t.Fatal(err)
	}
	return
}

func occupied(t *testing.T, env *testdb.Env, id string) (n int, permanent bool) {
	t.Helper()
	if err := env.Owner.QueryRow(context.Background(), `SELECT count(*), COALESCE(bool_and(hold_expires_at IS NULL), false) FROM court_occupancy WHERE source_type = 'booking' AND source_id = $1`, id).Scan(&n, &permanent); err != nil {
		t.Fatal(err)
	}
	return
}

func TestReschedule_MovesOnceKeepingPaymentAndLedger(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "r1", 3, 17, 19, slipA)
	before := count(t, env, "SELECT count(*) FROM ledger_transactions")
	r, err := reschedule(t, env, move(b, f.Court.ID, 4, 17, 19))
	if err != nil || !r.Changed || r.RescheduleNo != 1 || r.Booking.Status != booking.Confirmed {
		t.Fatalf("reschedule: %+v %v", r, err)
	}
	c, s, e, n := slot(t, env, b.ID)
	if c != f.Court.ID || !s.Equal(testfixture.Day(4, 17)) || !e.Equal(testfixture.Day(4, 19)) || n != 1 {
		t.Fatalf("booking row not moved: %s %v %v %d", c, s, e, n)
	}
	if occ, perm := occupied(t, env, b.ID); occ != 1 || !perm {
		t.Fatalf("occupancy: rows=%d permanent=%v", occ, perm)
	}
	if got := count(t, env, "SELECT count(*) FROM ledger_transactions"); got != before {
		t.Fatalf("ledger changed by a reschedule: %d -> %d", before, got)
	}
	if count(t, env, "SELECT count(*) FROM payment_intents WHERE booking_id = $1 AND status = 'succeeded'", b.ID) != 1 {
		t.Fatal("payment changed")
	}
	if count(t, env, "SELECT count(*) FROM booking_reschedules WHERE booking_id = $1 AND reschedule_no = 1 AND actor_id = $2 AND reason = 'plans changed'", b.ID, customer) != 1 {
		t.Fatal("history row missing")
	}
	if count(t, env, "SELECT count(*) FROM booking_events WHERE booking_id = $1 AND reason LIKE 'rescheduled%'", b.ID) != 1 {
		t.Fatal("booking event missing")
	}
	if count(t, env, "SELECT count(*) FROM outbox_events WHERE event_type = 'booking.rescheduled' AND aggregate_id = $1", b.ID) != 1 {
		t.Fatal("outbox event missing")
	}
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		o, err := occupancy.FindOrphans(context.Background(), tx)
		if err != nil || len(o.OccupancyWithoutBooking)+len(o.BlockingBookingWithoutOccupancy) != 0 {
			t.Errorf("orphans: %+v %v", o, err)
		}
		return nil
	})
	// The old slot is free again.
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		nb, err := booking.Create(context.Background(), tx, booking.CreateInput{UserID: user2, CourtID: f.Court.ID, IdempotencyKey: "r1-other",
			Start: testfixture.Day(3, 17), End: testfixture.Day(3, 19), Now: time.Now()})
		if err != nil || nb.Status != booking.Held {
			t.Errorf("the old slot could not be booked again: %+v %v", nb, err)
		}
		return nil
	})
}

func TestReschedule_OtherCourtSameVenue(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	c2 := testfixture.AddCourt(t, env, f, "Court 2")
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "r2", 3, 17, 19, slipA)
	if _, err := reschedule(t, env, move(b, c2.ID, 3, 17, 19)); err != nil {
		t.Fatal(err)
	}
	if c, _, _, _ := slot(t, env, b.ID); c != c2.ID {
		t.Fatalf("court not changed: %s", c)
	}
}

func TestReschedule_TJ_AC_11_TargetTakenLeavesOriginalUnchanged(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "r3", 3, 17, 19, slipA)
	other := confirmedAt(t, env, f, f.Court.ID, "r3b", 4, 17, 19, slipB)
	var err error
	// One transaction: the failed move must leave the caller's transaction usable and everything unchanged.
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err = booking.Reschedule(context.Background(), tx, move(b, f.Court.ID, 4, 18, 20))
		var n int
		if qerr := tx.QueryRow(context.Background(), `SELECT count(*) FROM court_occupancy WHERE source_id = $1`, b.ID).Scan(&n); qerr != nil || n != 1 {
			t.Errorf("caller transaction unusable or old occupancy lost: n=%d err=%v", n, qerr)
		}
		return nil
	})
	if !errors.Is(err, occupancy.ErrSlotUnavailable) {
		t.Fatalf("want ErrSlotUnavailable, got %v", err)
	}
	c, s, _, n := slot(t, env, b.ID)
	if c != f.Court.ID || !s.Equal(testfixture.Day(3, 17)) || n != 0 {
		t.Fatalf("booking changed: %v %v %d", c, s, n)
	}
	if occ, perm := occupied(t, env, b.ID); occ != 1 || !perm {
		t.Fatalf("old occupancy not intact: %d %v", occ, perm)
	}
	if count(t, env, "SELECT count(*) FROM booking_reschedules WHERE booking_id = $1", b.ID) != 0 || bookingStatus(t, env, other.ID) != booking.Confirmed {
		t.Fatal("history written or neighbour disturbed")
	}
}

func TestReschedule_TJ_AC_9_SecondRescheduleRefused(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "r4", 3, 17, 19, slipA)
	if _, err := reschedule(t, env, move(b, f.Court.ID, 4, 17, 19)); err != nil {
		t.Fatal(err)
	}
	in := move(b, f.Court.ID, 5, 17, 19)
	if _, err := reschedule(t, env, in); !errors.Is(err, booking.ErrRescheduleLimit) {
		t.Fatalf("want ErrRescheduleLimit, got %v", err)
	}
	if _, _, _, n := slot(t, env, b.ID); n != 1 {
		t.Fatalf("count %d", n)
	}
}

func TestReschedule_TJ_AC_10_NoticeBoundary(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "r5", 3, 17, 19, slipA)
	in := move(b, f.Court.ID, 4, 17, 19)
	in.Now = b.Start.Add(-24*time.Hour + time.Second)
	if _, err := reschedule(t, env, in); !errors.Is(err, booking.ErrRescheduleNotice) {
		t.Fatalf("one second inside the notice: want ErrRescheduleNotice, got %v", err)
	}
	in.Now = b.Start.Add(-24 * time.Hour)
	if _, err := reschedule(t, env, in); err != nil {
		t.Fatalf("exactly the notice must be allowed: %v", err)
	}
}

func TestReschedule_OverlappingOwnOldInterval(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "r6", 3, 17, 19, slipA)
	if _, err := reschedule(t, env, move(b, f.Court.ID, 3, 18, 20)); err != nil {
		t.Fatalf("a move that overlaps the booking's own old slot must not conflict with itself: %v", err)
	}
}

func TestReschedule_PriceDiffersRefused(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	c2 := testfixture.AddCourt(t, env, f, "Court 2")
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := pricing.Publish(context.Background(), tx, pricing.Rule{VenueID: f.Venue.ID, OrganizationID: testdb.OrgA, CourtID: c2.ID, WeekdayMask: 127,
			FromMinute: 360, ToMinute: 1320, AmountMinor: 50000, Currency: "THB", PerMinutes: 60})
		return err
	})
	b := confirmedAt(t, env, f, f.Court.ID, "r7", 3, 17, 19, slipA)
	if _, err := reschedule(t, env, move(b, c2.ID, 3, 17, 19)); !errors.Is(err, booking.ErrPriceDiffers) {
		t.Fatalf("want ErrPriceDiffers, got %v", err)
	}
	if c, _, _, n := slot(t, env, b.ID); c != f.Court.ID || n != 0 {
		t.Fatal("booking changed")
	}
	// A different duration is a different price as well.
	if _, err := reschedule(t, env, move(b, f.Court.ID, 4, 17, 20)); !errors.Is(err, booking.ErrPriceDiffers) {
		t.Fatalf("longer slot: want ErrPriceDiffers, got %v", err)
	}
}

func TestReschedule_WrongVenueRefused(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	g := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy()) // a second venue of the same organisation
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "r8", 3, 17, 19, slipA)
	if _, err := reschedule(t, env, move(b, g.Court.ID, 3, 17, 19)); !errors.Is(err, booking.ErrWrongVenue) {
		t.Fatalf("want ErrWrongVenue, got %v", err)
	}
}

func TestReschedule_NotAllowedWithoutPolicyValues(t *testing.T) {
	cases := map[string]func(t *testing.T, env *testdb.Env, venue string){
		"no policy":                        func(*testing.T, *testdb.Env, string) {},
		"policy without reschedule values": func(t *testing.T, env *testdb.Env, venue string) { publishPolicy(t, env, venue, 100, standardTiers...) },
		"limit zero":                       func(t *testing.T, env *testdb.Env, venue string) { publishReschedulePolicy(t, env, venue, 0, 24) },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			env := testdb.Setup(t)
			f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
			setup(t, env, f.Venue.ID)
			b := confirmedAt(t, env, f, f.Court.ID, "r9", 3, 17, 19, slipA)
			if _, err := reschedule(t, env, move(b, f.Court.ID, 4, 17, 19)); !errors.Is(err, booking.ErrRescheduleNotAllowed) {
				t.Fatalf("want ErrRescheduleNotAllowed, got %v", err)
			}
		})
	}
}

// @T1-AC-100 (a later policy never changes what an existing booking may do)
func TestReschedule_UsesSnapshotNotLivePolicy(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...) // v1: no reschedule
	b := confirmedAt(t, env, f, f.Court.ID, "r10", 3, 17, 19, slipA)
	publishReschedulePolicy(t, env, f.Venue.ID, 5, 1) // v2 allows it, but the booking holds v1
	if _, err := reschedule(t, env, move(b, f.Court.ID, 4, 17, 19)); !errors.Is(err, booking.ErrRescheduleNotAllowed) {
		t.Fatalf("want ErrRescheduleNotAllowed from the snapshot, got %v", err)
	}
}

func TestReschedule_NotConfirmedRefused(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	held := newBooking(t, env, f, "r11", user1, 17, 19, time.Now())
	in := move(held, f.Court.ID, 4, 17, 19)
	if _, err := reschedule(t, env, in); !errors.Is(err, booking.ErrRescheduleNotAllowed) {
		t.Fatalf("held: want ErrRescheduleNotAllowed, got %v", err)
	}
	b := confirmedAt(t, env, f, f.Court.ID, "r11b", 5, 17, 19, slipA)
	if err := run(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := CancelBooking(context.Background(), tx, cancelIn(b, refund.Customer, 48*time.Hour))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := reschedule(t, env, move(b, f.Court.ID, 6, 17, 19)); !errors.Is(err, booking.ErrRescheduleNotAllowed) {
		t.Fatalf("cancelled: want ErrRescheduleNotAllowed, got %v", err)
	}
}

func TestReschedule_RepeatIsNoOp(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "r12", 3, 17, 19, slipA)
	in := move(b, f.Court.ID, 4, 17, 19)
	if r, err := reschedule(t, env, in); err != nil || !r.Changed {
		t.Fatalf("first: %+v %v", r, err)
	}
	r, err := reschedule(t, env, in)
	if err != nil || r.Changed || r.RescheduleNo != 1 {
		t.Fatalf("repeat: %+v %v", r, err)
	}
	if count(t, env, "SELECT count(*) FROM booking_reschedules WHERE booking_id = $1", b.ID) != 1 {
		t.Fatal("repeat wrote history")
	}
}

func TestReschedule_ParallelSameRequestOneMove(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "r13", 3, 17, 19, slipA)
	in := move(b, f.Court.ID, 4, 17, 19)
	var wg sync.WaitGroup
	changed := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := reschedule(t, env, in)
			if err != nil {
				t.Errorf("reschedule: %v", err)
				return
			}
			changed <- r.Changed
		}()
	}
	wg.Wait()
	close(changed)
	n := 0
	for c := range changed {
		if c {
			n++
		}
	}
	if n != 1 || count(t, env, "SELECT count(*) FROM booking_reschedules WHERE booking_id = $1", b.ID) != 1 {
		t.Fatalf("moves=%d", n)
	}
}

func TestReschedule_ParallelDifferentTargetsOneWins(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "r14", 3, 17, 19, slipA)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, day := range []int{4, 5} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = reschedule(t, env, move(b, f.Court.ID, day, 17, 19))
		}()
	}
	wg.Wait()
	ok := 0
	for _, e := range errs {
		switch {
		case e == nil:
			ok++
		case !errors.Is(e, booking.ErrRescheduleLimit):
			t.Errorf("unexpected error %v", e)
		}
	}
	if ok != 1 {
		t.Fatalf("successes=%d errs=%v", ok, errs)
	}
	if _, _, _, n := slot(t, env, b.ID); n != 1 {
		t.Fatalf("count %d", n)
	}
}

func TestReschedule_CancelAfterUsesNewStartForRefund(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "r15", 3, 17, 19, slipA)
	if _, err := reschedule(t, env, move(b, f.Court.ID, 6, 17, 19)); err != nil {
		t.Fatal(err)
	}
	// 30 hours before the NEW start is inside the 24h tier (100%); it would be the same hours-before only for the new start.
	newStart := testfixture.Day(6, 17)
	var res CancelResult
	err := run(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		res, err = CancelBooking(context.Background(), tx, CancelInput{BookingID: b.ID, ActorID: customer, Reason: "x", Initiator: refund.Customer, Now: newStart.Add(-30 * time.Hour)})
		return
	})
	if err != nil || res.Refund == nil || res.Refund.Percent != 100 {
		t.Fatalf("cancel after reschedule: %+v %v", res, err)
	}
}

func TestReschedule_CrossTenantFailsClosed(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "r16", 3, 17, 19, slipA)
	err := run(t, env, testdb.OrgB, func(tx pgx.Tx) error {
		_, err := booking.Reschedule(context.Background(), tx, move(b, f.Court.ID, 4, 17, 19))
		return err
	})
	if !errors.Is(err, booking.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if _, _, _, n := slot(t, env, b.ID); n != 0 {
		t.Fatal("booking moved by another tenant")
	}
}

func TestReschedule_InputsValidated(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "r17", 3, 17, 19, slipA)
	good := move(b, f.Court.ID, 4, 17, 19)
	bad := map[string]func(in *booking.RescheduleInput){
		"blank reason":     func(in *booking.RescheduleInput) { in.Reason = "  " },
		"actor not uuid":   func(in *booking.RescheduleInput) { in.ActorID = "x" },
		"court not uuid":   func(in *booking.RescheduleInput) { in.NewCourtID = "x" },
		"inverted":         func(in *booking.RescheduleInput) { in.NewStart, in.NewEnd = in.NewEnd, in.NewStart },
		"booking not uuid": func(in *booking.RescheduleInput) { in.BookingID = "x" },
	}
	for name, mod := range bad {
		in := good
		mod(&in)
		if _, err := reschedule(t, env, in); !errors.Is(err, booking.ErrInvalidInput) {
			t.Errorf("%s: want ErrInvalidInput, got %v", name, err)
		}
	}
}
