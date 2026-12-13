package booking

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/cancellation"
	"backspin/backend/internal/court"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/pricing"
	"backspin/backend/internal/testfixture"
)

var (
	user1 = testfixture.ID(900)
	user2 = testfixture.ID(901)
)

func tx(t *testing.T, env *testdb.Env, org string, fn func(tx pgx.Tx) error) error {
	t.Helper()
	return env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{org}}, fn)
}

func create(t *testing.T, env *testdb.Env, org string, in CreateInput) (Booking, error) {
	t.Helper()
	var b Booking
	err := tx(t, env, org, func(tx pgx.Tx) error {
		var err error
		b, err = Create(context.Background(), tx, in)
		return err
	})
	return b, err
}

func input(f testfixture.Fixture, key string, startH, endH int, now time.Time) CreateInput {
	return CreateInput{UserID: user1, CourtID: f.Court.ID, IdempotencyKey: key, Start: testfixture.Tomorrow(startH), End: testfixture.Tomorrow(endH), Now: now}
}

func count(t *testing.T, env *testdb.Env, query string, args ...any) int {
	t.Helper()
	var n int
	if err := env.Owner.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func status(t *testing.T, env *testdb.Env, id string) Status {
	t.Helper()
	var s string
	if err := env.Owner.QueryRow(context.Background(), "SELECT status FROM bookings WHERE id = $1", id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return Status(s)
}

func TestBooking_CreateHoldsAndWritesEvent(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, err := create(t, env, testdb.OrgA, input(f, "k1", 17, 19, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if b.Status != Held || b.TotalMinor != 60000 || b.Currency != "THB" || b.HoldExpiresAt.IsZero() {
		t.Fatalf("unexpected booking: %+v", b)
	}
	if n := count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1 AND hold_expires_at IS NOT NULL", b.ID); n != 1 {
		t.Fatalf("occupancy rows: %d", n)
	}
	if n := count(t, env, "SELECT count(*) FROM booking_events WHERE booking_id = $1 AND from_status = 'draft' AND to_status = 'held'", b.ID); n != 1 {
		t.Fatalf("draft->held events: %d", n)
	}
	var snap string
	if err := env.Owner.QueryRow(context.Background(), "SELECT policy_snapshot::text FROM bookings WHERE id = $1", b.ID).Scan(&snap); err != nil || snap == "{}" {
		t.Fatalf("policy snapshot empty: %q %v", snap, err)
	}
}

// @T1-AC-021
func TestBooking_T1_AC_021_ServerTotalFromPriceRules(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	// A court rule for the evening band (17:00-22:00) at 400.00 beats the venue's flat 300.00 (DR-28).
	err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := pricing.Publish(context.Background(), tx, pricing.Rule{VenueID: f.Venue.ID, CourtID: f.Court.ID, OrganizationID: testdb.OrgA,
			WeekdayMask: 127, FromMinute: 1020, ToMinute: 1320, AmountMinor: 40000, Currency: "THB", PerMinutes: 60})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := create(t, env, testdb.OrgA, input(f, "k-price", 16, 18, time.Now())) // 16:00-17:00 day, 17:00-18:00 evening
	if err != nil {
		t.Fatal(err)
	}
	if b.TotalMinor != 30000+40000 {
		t.Fatalf("total %d, want 70000 from the two bands", b.TotalMinor)
	}
}

// @T1-AC-093
func TestBooking_T1_AC_093_SameKeyDifferentPayloadRejected(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	first, err := create(t, env, testdb.OrgA, input(f, "same", 17, 18, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = create(t, env, testdb.OrgA, input(f, "same", 17, 19, time.Now())); !errors.Is(err, ErrIdempotencyMismatch) {
		t.Fatalf("want ErrIdempotencyMismatch, got %v", err)
	}
	again, err := create(t, env, testdb.OrgA, input(f, "same", 17, 18, time.Now()))
	if err != nil || again.ID != first.ID {
		t.Fatalf("a repeated request must return the first booking: %v %+v", err, again)
	}
	if n := count(t, env, "SELECT count(*) FROM bookings"); n != 1 {
		t.Fatalf("bookings: %d", n)
	}
}

// @T1-AC-244
func TestBooking_T1_AC_244_ParallelSameKeyCreatesOne(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	var wg sync.WaitGroup
	ids := make(chan string, 20)
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, err := create(t, env, testdb.OrgA, input(f, "parallel", 17, 18, time.Now()))
			if err != nil {
				errs <- err
				return
			}
			ids <- b.ID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Errorf("unexpected error: %v", err)
	}
	seen := map[string]bool{}
	for id := range ids {
		seen[id] = true
	}
	if len(seen) != 1 {
		t.Fatalf("distinct booking ids: %d", len(seen))
	}
	if n := count(t, env, "SELECT count(*) FROM bookings"); n != 1 {
		t.Fatalf("bookings: %d", n)
	}
	if n := count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_type = 'booking'"); n != 1 {
		t.Fatalf("occupancy rows: %d", n)
	}
}

func TestBooking_OverlapRefusedAndNothingLeaks(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	if _, err := create(t, env, testdb.OrgA, input(f, "a", 17, 19, time.Now())); err != nil {
		t.Fatal(err)
	}
	in := input(f, "b", 18, 20, time.Now())
	in.UserID = user2
	if _, err := create(t, env, testdb.OrgA, in); !errors.Is(err, occupancy.ErrSlotUnavailable) {
		t.Fatalf("want ErrSlotUnavailable, got %v", err)
	}
	if n := count(t, env, "SELECT count(*) FROM bookings"); n != 1 {
		t.Fatalf("a refused request left a booking: %d", n)
	}
	if n := count(t, env, "SELECT count(*) FROM idempotency_keys"); n != 1 {
		t.Fatalf("a refused request left an idempotency key: %d", n)
	}
}

// @T1-AC-243
func TestBooking_T1_AC_243_EveryTransitionWritesEventAndSQLAgreesWithGo(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, err := create(t, env, testdb.OrgA, input(f, "ev", 17, 18, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	actor := testfixture.ID(950)
	if err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		return Transition(context.Background(), tx, b.ID, AwaitingPayment, &actor, "payment intent created")
	}); err != nil {
		t.Fatal(err)
	}
	if err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		return Transition(context.Background(), tx, b.ID, Cancelled, &actor, "customer cancelled")
	}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, env, "SELECT count(*) FROM booking_events WHERE booking_id = $1 AND actor_id IS NOT NULL AND reason <> ''", b.ID); n != 2 {
		t.Fatalf("events with actor and reason: %d", n)
	}
	for _, from := range allStatuses {
		for _, to := range allStatuses {
			var sql bool
			if err := env.Owner.QueryRow(context.Background(), "SELECT booking_transition_allowed($1, $2)", string(from), string(to)).Scan(&sql); err != nil {
				t.Fatal(err)
			}
			if sql != CanTransition(from, to) {
				t.Errorf("SQL and Go disagree on %s -> %s", from, to)
			}
		}
	}
}

func TestBooking_InvalidTransitionLeavesStateUnchanged(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, _ := create(t, env, testdb.OrgA, input(f, "inv", 17, 18, time.Now()))
	err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error { return Transition(context.Background(), tx, b.ID, Completed, nil, "x") })
	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("want ErrInvalidTransition, got %v", err)
	}
	if status(t, env, b.ID) != Held || count(t, env, "SELECT count(*) FROM booking_events WHERE booking_id = $1", b.ID) != 1 {
		t.Fatal("state or events changed by a refused transition")
	}
}

func TestBooking_TransitionRefusesConfirmed(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, _ := create(t, env, testdb.OrgA, input(f, "conf", 17, 18, time.Now()))
	if err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		return Transition(context.Background(), tx, b.ID, AwaitingPayment, nil, "intent")
	}); err != nil {
		t.Fatal(err)
	}
	err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		return Transition(context.Background(), tx, b.ID, Confirmed, nil, "manual say-so")
	})
	if !errors.Is(err, ErrConfirmNeedsPayment) {
		t.Fatalf("want ErrConfirmNeedsPayment, got %v", err)
	}
	if status(t, env, b.ID) != AwaitingPayment {
		t.Fatal("booking was confirmed without payment")
	}
}

func TestBooking_CancelBeforePaymentReleasesSlot(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, _ := create(t, env, testdb.OrgA, input(f, "can", 17, 18, time.Now()))
	if err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		return Transition(context.Background(), tx, b.ID, Cancelled, nil, "changed mind")
	}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID); n != 0 {
		t.Fatalf("occupancy not released: %d", n)
	}
	in := input(f, "other", 17, 18, time.Now())
	in.UserID = user2
	if _, err := create(t, env, testdb.OrgA, in); err != nil {
		t.Fatalf("the freed slot could not be booked: %v", err)
	}
}

func TestBooking_ExpiredHoldMarksOldBookingExpired(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	old, err := create(t, env, testdb.OrgA, input(f, "old", 17, 18, t0))
	if err != nil {
		t.Fatal(err)
	}
	in := input(f, "new", 17, 18, t0.Add(16*time.Minute)) // after the 15 minute hold
	in.UserID = user2
	nb, err := create(t, env, testdb.OrgA, in)
	if err != nil {
		t.Fatalf("an expired hold must not block: %v", err)
	}
	if status(t, env, old.ID) != Expired || status(t, env, nb.ID) != Held {
		t.Fatalf("old=%s new=%s", status(t, env, old.ID), status(t, env, nb.ID))
	}
	if n := count(t, env, "SELECT count(*) FROM booking_events WHERE booking_id = $1 AND to_status = 'expired'", old.ID); n != 1 {
		t.Fatalf("expired events: %d", n)
	}
}

func TestBooking_ExpireDueMarksBookingsExpired(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, _ := create(t, env, testdb.OrgA, input(f, "due", 17, 18, t0))
	var n int
	if err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) { n, err = ExpireDue(context.Background(), tx, t0.Add(time.Hour)); return }); err != nil {
		t.Fatal(err)
	}
	if n != 1 || status(t, env, b.ID) != Expired {
		t.Fatalf("expired %d, status %s", n, status(t, env, b.ID))
	}
	if c := count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID); c != 0 {
		t.Fatal("occupancy row remains")
	}
}

func TestBooking_CrossTenantCourtFailsClosed(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	_, err := create(t, env, testdb.OrgB, input(f, "x", 17, 18, time.Now()))
	if !errors.Is(err, occupancy.ErrCourtNotBookable) {
		t.Fatalf("want ErrCourtNotBookable, got %v", err)
	}
	if n := count(t, env, "SELECT count(*) FROM bookings") + count(t, env, "SELECT count(*) FROM idempotency_keys"); n != 0 {
		t.Fatalf("rows leaked: %d", n)
	}
}

func TestBooking_CourtMustBeBookable(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	if err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		return court.SetCourtStatus(context.Background(), tx, f.Court.ID, court.StatusMaintenance, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := create(t, env, testdb.OrgA, input(f, "m", 17, 18, time.Now())); !errors.Is(err, occupancy.ErrCourtNotBookable) {
		t.Fatalf("want ErrCourtNotBookable, got %v", err)
	}
}

func TestBooking_EmptyIdempotencyKeyRejected(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	if _, err := create(t, env, testdb.OrgA, input(f, "", 17, 18, time.Now())); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}

func snapshotOf(t *testing.T, env *testdb.Env, id string) json.RawMessage {
	t.Helper()
	var raw []byte
	if err := env.Owner.QueryRow(context.Background(), "SELECT policy_snapshot->'cancellation' FROM bookings WHERE id = $1", id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

func publishPolicy(t *testing.T, env *testdb.Env, venue string, from time.Time, tiers ...cancellation.Tier) cancellation.Policy {
	t.Helper()
	var p cancellation.Policy
	err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		p, err = cancellation.Publish(context.Background(), tx, cancellation.Policy{VenueID: venue, OrganizationID: testdb.OrgA, EffectiveFrom: from, CustomerTiers: tiers, VenueCancelRefundPercent: 100})
		return
	})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBooking_NoPolicySnapshotsNotDefined(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, err := create(t, env, testdb.OrgA, input(f, "np", 17, 18, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	p, err := cancellation.ParseSnapshot(snapshotOf(t, env, b.ID))
	if err != nil || p != nil {
		t.Fatalf("want not_defined, got %v %v", p, err)
	}
}

// @T1-AC-100
func TestPolicy_T1_AC_100_BookingSnapshotUnaffectedByLaterPolicy(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	now := time.Now()
	publishPolicy(t, env, f.Venue.ID, now.Add(-time.Hour), cancellation.Tier{MinHoursBefore: 24, RefundPercent: 100}, cancellation.Tier{MinHoursBefore: 0, RefundPercent: 0})
	b, err := create(t, env, testdb.OrgA, input(f, "v1", 17, 18, now))
	if err != nil {
		t.Fatal(err)
	}
	publishPolicy(t, env, f.Venue.ID, now.Add(-time.Minute), cancellation.Tier{MinHoursBefore: 0, RefundPercent: 10})
	p, err := cancellation.ParseSnapshot(snapshotOf(t, env, b.ID))
	if err != nil || p == nil || p.Version != 1 || len(p.CustomerTiers) != 2 {
		t.Fatalf("the booking's snapshot changed with the new version: %+v %v", p, err)
	}
	in := input(f, "v2", 19, 20, now)
	in.UserID = user2
	b2, err := create(t, env, testdb.OrgA, in)
	if err != nil {
		t.Fatal(err)
	}
	if p2, _ := cancellation.ParseSnapshot(snapshotOf(t, env, b2.ID)); p2 == nil || p2.Version != 2 {
		t.Fatalf("a new booking must snapshot version 2: %+v", p2)
	}
}
