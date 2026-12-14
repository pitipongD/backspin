package player

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

var (
	u1 = testfixture.ID(910)
	u2 = testfixture.ID(911)
	u3 = testfixture.ID(912)
)

type world struct {
	env *testdb.Env
	f   testfixture.Fixture
	svc *Service
}

func newWorld(t *testing.T, max int) *world {
	t.Helper()
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	return &world{env: env, f: f, svc: &Service{Pool: env.App, MaxActiveHolds: max, Now: time.Now}}
}

func (w *world) hold(user, key string, startH int) (booking.Booking, error) {
	return w.svc.Hold(context.Background(), user, key, w.f.Court.ID, testfixture.Tomorrow(startH), testfixture.Tomorrow(startH+1))
}

func (w *world) n(t *testing.T, query string, args ...any) (n int) {
	t.Helper()
	if err := w.env.Owner.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestHold_HoldsForTheCallerAndReturnsTheExpiry(t *testing.T) {
	w := newWorld(t, 3)
	b, err := w.hold(u1, "key-hold-0001", 17)
	if err != nil {
		t.Fatal(err)
	}
	if b.Status != booking.Held || b.UserID != u1 || b.HoldExpiresAt.Before(time.Now()) {
		t.Fatalf("%+v", b)
	}
	if n := w.n(t, "SELECT count(*) FROM bookings WHERE id = $1 AND user_id = $2 AND hold_expires_at IS NOT NULL", b.ID, u1); n != 1 {
		t.Fatalf("booking rows for the caller: %d", n)
	}
}

func TestHold_RetryWithTheSameKeyReturnsTheSameBookingEvenAtTheCap(t *testing.T) {
	w := newWorld(t, 1)
	first, err := w.hold(u1, "key-retry-0001", 17)
	if err != nil {
		t.Fatal(err)
	}
	again, err := w.hold(u1, "key-retry-0001", 17)
	if err != nil || again.ID != first.ID {
		t.Fatalf("retry at the cap: %v %+v", err, again)
	}
	if _, err := w.hold(u1, "key-other-0001", 19); !errors.Is(err, ErrTooManyHolds) {
		t.Fatalf("a second distinct hold at cap 1: %v", err)
	}
}

func TestHold_TheFourthHoldIsRefusedAndNothingIsLeftBehind(t *testing.T) {
	w := newWorld(t, 3)
	for i, h := range []int{8, 10, 12} {
		if _, err := w.hold(u1, "key-cap-000"+string(rune('1'+i)), h); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.hold(u1, "key-cap-0004", 14); !errors.Is(err, ErrTooManyHolds) {
		t.Fatalf("got %v", err)
	}
	if n := w.n(t, "SELECT count(*) FROM bookings WHERE user_id = $1", u1); n != 3 {
		t.Fatalf("%d bookings", n)
	}
	if n := w.n(t, "SELECT count(*) FROM court_occupancy WHERE court_id = $1", w.f.Court.ID); n != 3 {
		t.Fatalf("%d occupancy rows, the refused hold left one", n)
	}
	if _, err := w.hold(u2, "key-cap-0005", 14); err != nil { // the cap is per player
		t.Fatalf("another player: %v", err)
	}
}

// Review focus 1: the boundary under parallel requests.
func TestHold_ParallelHoldsCannotBeatTheCap(t *testing.T) {
	w := newWorld(t, 2)
	var ok, refused int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := w.hold(u1, "key-par-000"+string(rune('a'+i)), 7+i)
			switch {
			case err == nil:
				atomic.AddInt32(&ok, 1)
			case errors.Is(err, ErrTooManyHolds):
				atomic.AddInt32(&refused, 1)
			default:
				t.Errorf("request %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	if ok != 2 || refused != 6 {
		t.Fatalf("%d succeeded and %d refused, want 2 and 6", ok, refused)
	}
	if n := w.n(t, "SELECT count(*) FROM bookings WHERE user_id = $1", u1); n != 2 {
		t.Fatalf("%d bookings", n)
	}
}

func TestHold_TheCapCountsEveryVenueOfThePlayer(t *testing.T) {
	w := newWorld(t, 3)
	fB := testfixture.New(t, w.env, testdb.OrgB, testfixture.DefaultPolicy())
	ctx := context.Background()
	for i, h := range []int{8, 10} {
		if _, err := w.svc.Hold(ctx, u1, "key-venue-000"+string(rune('1'+i)), w.f.Court.ID, testfixture.Tomorrow(h), testfixture.Tomorrow(h+1)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.svc.Hold(ctx, u1, "key-venue-0003", fB.Court.ID, testfixture.Tomorrow(8), testfixture.Tomorrow(9)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.hold(u1, "key-venue-0004", 14); !errors.Is(err, ErrTooManyHolds) {
		t.Fatalf("a fourth hold across two venues: %v", err)
	}
}

func TestHold_ExpiredHoldsDoNotCount(t *testing.T) {
	w := newWorld(t, 1)
	now := time.Now()
	w.svc.Now = func() time.Time { return now }
	if _, err := w.hold(u1, "key-exp-0001", 8); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Hour) // the policy hold is 15 minutes
	if _, err := w.hold(u1, "key-exp-0002", 10); err != nil {
		t.Fatalf("after the first hold expired: %v", err)
	}
}

func TestHold_UnknownAndUnpublishedCourtsAreNotFoundAndWriteNothing(t *testing.T) {
	w := newWorld(t, 3)
	ctx := context.Background()
	if _, err := w.svc.Hold(ctx, u1, "key-nf-00001", "00000000-0000-4000-8000-000000000009", testfixture.Tomorrow(8), testfixture.Tomorrow(9)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown court: %v", err)
	}
	if _, err := w.svc.Hold(ctx, u1, "key-nf-00002", "not-a-uuid", testfixture.Tomorrow(8), testfixture.Tomorrow(9)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("malformed court: %v", err)
	}
	if _, err := w.env.Owner.Exec(ctx, `UPDATE venues SET status = 'draft' WHERE id = $1`, w.f.Venue.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.hold(u1, "key-nf-00003", 8); !errors.Is(err, ErrNotFound) {
		t.Fatalf("court of an unpublished venue: %v", err)
	}
	if n := w.n(t, "SELECT count(*) FROM bookings") + w.n(t, "SELECT count(*) FROM idempotency_keys") + w.n(t, "SELECT count(*) FROM court_occupancy"); n != 0 {
		t.Fatalf("%d rows written", n)
	}
}

func TestHold_ASlotHeldByAnotherPlayerIsUnavailable(t *testing.T) {
	w := newWorld(t, 3)
	if _, err := w.hold(u1, "key-slot-0001", 17); err != nil {
		t.Fatal(err)
	}
	if _, err := w.hold(u2, "key-slot-0002", 17); !errors.Is(err, occupancy.ErrSlotUnavailable) {
		t.Fatalf("got %v", err)
	}
}

func TestHold_AnExpiredHoldOfAnotherPlayerIsClearedBeforeTheHold(t *testing.T) {
	w := newWorld(t, 3)
	now := time.Now()
	w.svc.Now = func() time.Time { return now }
	old, err := w.hold(u2, "key-clear-0001", 17)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	b, err := w.hold(u1, "key-clear-0002", 17)
	if err != nil {
		t.Fatalf("the expired hold was in the way: %v", err)
	}
	var st string
	if err := w.env.Owner.QueryRow(context.Background(), `SELECT status FROM bookings WHERE id = $1`, old.ID).Scan(&st); err != nil || st != "expired" || b.ID == old.ID {
		t.Fatalf("old booking %q err %v", st, err)
	}
}

// Review focus 4: a hold that expires between the clearing step and the hold. The customer-mode transaction cannot
// clear another player's rows, so it ends in a conflict and leaves nothing behind.
func TestHold_ARaceWithAnExpiringHoldIsAConflictWithNothingLeftBehind(t *testing.T) {
	w := newWorld(t, 3)
	base := time.Now()
	w.svc.Now = func() time.Time { return base }
	if _, err := w.hold(u2, "key-race-0001", 17); err != nil {
		t.Fatal(err)
	}
	calls := 0
	w.svc.Now = func() time.Time { // first reading: the hold is alive; later readings: it has expired
		calls++
		if calls == 1 {
			return base
		}
		return base.Add(time.Hour)
	}
	_, err := w.hold(u1, "key-race-0002", 17)
	if !errors.Is(err, occupancy.ErrSlotUnavailable) {
		t.Fatalf("got %v", err)
	}
	for _, q := range []string{"SELECT count(*) FROM bookings WHERE user_id = '" + u1 + "'", "SELECT count(*) FROM idempotency_keys WHERE actor_id = '" + u1 + "'",
		"SELECT count(*) FROM booking_events e JOIN bookings b ON b.id = e.booking_id WHERE b.user_id = '" + u1 + "'"} {
		if n := w.n(t, q); n != 0 {
			t.Fatalf("%s: %d", q, n)
		}
	}
	if n := w.n(t, "SELECT count(*) FROM court_occupancy"); n != 1 {
		t.Fatalf("%d occupancy rows, want the other player's one", n)
	}
}

// Review focus 2.
func TestIntentAndSlip_OnlyForTheOwnBooking(t *testing.T) {
	w := newWorld(t, 3)
	ctx := context.Background()
	b, err := w.hold(u1, "key-own-00001", 17)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.CreateIntent(ctx, u2, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another player's booking: %v", err)
	}
	for _, id := range []string{"00000000-0000-4000-8000-000000000009", "not-a-uuid"} {
		if _, err := w.svc.CreateIntent(ctx, u1, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s: %v", id, err)
		}
	}
	if n := w.n(t, "SELECT count(*) FROM payment_intents"); n != 0 {
		t.Fatalf("%d intents written by refused calls", n)
	}
	in, err := w.svc.CreateIntent(ctx, u1, b.ID)
	if err != nil || in.Status != "created" {
		t.Fatalf("%v %+v", err, in)
	}
	sha := strings.Repeat("ab", 32)
	if _, err := w.svc.SubmitSlip(ctx, u2, in.ID, "slip-ref", sha); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another player's intent: %v", err)
	}
	if _, err := w.svc.SubmitSlip(ctx, u1, "not-a-uuid", "slip-ref", sha); !errors.Is(err, ErrNotFound) {
		t.Fatalf("malformed intent id: %v", err)
	}
	if st := w.n(t, "SELECT count(*) FROM payment_intents WHERE status = 'created'"); st != 1 {
		t.Fatal("a refused slip changed the intent")
	}
	got, err := w.svc.SubmitSlip(ctx, u1, in.ID, "slip-ref", sha)
	if err != nil || got.Status != "pending" {
		t.Fatalf("%v %+v", err, got)
	}
	var st string
	if err := w.env.Owner.QueryRow(ctx, `SELECT status FROM bookings WHERE id = $1`, b.ID).Scan(&st); err != nil || st != "awaiting_payment" {
		t.Fatalf("booking status %q %v", st, err)
	}
	if n := w.n(t, "SELECT count(*) FROM bookings WHERE id = $1 AND hold_expires_at IS NOT NULL", b.ID); n != 1 {
		t.Fatal("an awaiting-payment booking lost its hold expiry")
	}
}

func TestSubmitSlip_RejectsOversizedReferences(t *testing.T) {
	w := newWorld(t, 3)
	ctx := context.Background()
	b, _ := w.hold(u1, "key-ref-00001", 17)
	in, err := w.svc.CreateIntent(ctx, u1, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.SubmitSlip(ctx, u1, in.ID, strings.Repeat("x", 201), strings.Repeat("ab", 32)); !errors.Is(err, payment.ErrInvalidInput) {
		t.Fatalf("got %v", err)
	}
}

// Review focus 3: the duplicate check must still see other players' slips although writes are confined.
func TestSubmitSlip_TheSameSlipFromAnotherPlayerIsRefused(t *testing.T) {
	w := newWorld(t, 3)
	ctx := context.Background()
	sha := strings.Repeat("cd", 32)
	b1, _ := w.hold(u1, "key-dup-00001", 8)
	b2, _ := w.hold(u2, "key-dup-00002", 10)
	i1, err := w.svc.CreateIntent(ctx, u1, b1.ID)
	if err != nil {
		t.Fatal(err)
	}
	i2, err := w.svc.CreateIntent(ctx, u2, b2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.SubmitSlip(ctx, u1, i1.ID, "slip-1", sha); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.SubmitSlip(ctx, u2, i2.ID, "slip-2", sha); !errors.Is(err, payment.ErrDuplicateSlip) {
		t.Fatalf("got %v", err)
	}
}

func TestService_CallsFromAnInvalidUserFail(t *testing.T) {
	w := newWorld(t, 3)
	if _, err := w.hold("not-a-uuid", "key-user-0001", 8); err == nil {
		t.Fatal("an invalid user id was accepted")
	}
	if _, err := w.hold("", "key-user-0002", 8); err == nil {
		t.Fatal("an empty user id was accepted")
	}
	_ = u3
}
