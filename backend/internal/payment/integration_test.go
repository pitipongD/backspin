package payment

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/ledger"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

var (
	user1    = testfixture.ID(900)
	user2    = testfixture.ID(901)
	verifier = testfixture.ID(950)
	slipA    = strings.Repeat("a", 64)
	slipB    = strings.Repeat("b", 64)
)

func run(t *testing.T, env *testdb.Env, org string, fn func(tx pgx.Tx) error) error {
	t.Helper()
	return env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{org}}, fn)
}

func mustRun(t *testing.T, env *testdb.Env, org string, fn func(tx pgx.Tx) error) {
	t.Helper()
	if err := run(t, env, org, fn); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, env *testdb.Env, q string, args ...any) int {
	t.Helper()
	var n int
	if err := env.Owner.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func newBooking(t *testing.T, env *testdb.Env, f testfixture.Fixture, key string, user string, startH, endH int, now time.Time) booking.Booking {
	t.Helper()
	var b booking.Booking
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		b, err = booking.Create(context.Background(), tx, booking.CreateInput{UserID: user, CourtID: f.Court.ID, IdempotencyKey: key,
			Start: testfixture.Tomorrow(startH), End: testfixture.Tomorrow(endH), Now: now})
		return
	})
	return b
}

func newIntent(t *testing.T, env *testdb.Env, bookingID string, now time.Time) Intent {
	t.Helper()
	var in Intent
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) { in, err = CreateIntent(context.Background(), tx, bookingID, now); return })
	return in
}

func submit(t *testing.T, env *testdb.Env, bookingID, sha string, now time.Time) (Intent, error) {
	t.Helper()
	var in Intent
	err := run(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		in, err = SubmitSlip(context.Background(), tx, SlipInput{BookingID: bookingID, SlipRef: "slip-" + sha[:4], SlipSHA256: sha, Now: now})
		return
	})
	return in, err
}

func verify(env *testdb.Env, t *testing.T, org, paymentID string, received int64, now time.Time) (Result, error) {
	var r Result
	err := run(t, env, org, func(tx pgx.Tx) (err error) {
		r, err = VerifySlip(context.Background(), tx, VerifyInput{PaymentID: paymentID, VerifierID: verifier, ReceivedMinor: received, Now: now})
		return
	})
	return r, err
}

func bookingStatus(t *testing.T, env *testdb.Env, id string) booking.Status {
	t.Helper()
	var s string
	if err := env.Owner.QueryRow(context.Background(), "SELECT status FROM bookings WHERE id = $1", id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return booking.Status(s)
}

// ready returns a held 17:00-19:00 booking (60000 satang... 600.00 THB) with an intent and a pending slip.
func ready(t *testing.T, env *testdb.Env, f testfixture.Fixture, key string, t0 time.Time) (booking.Booking, Intent) {
	t.Helper()
	b := newBooking(t, env, f, key, user1, 17, 19, t0)
	in := newIntent(t, env, b.ID, t0)
	if _, err := submit(t, env, b.ID, slipA, t0); err != nil {
		t.Fatal(err)
	}
	return b, in
}

// @T1-AC-259
func TestPayment_T1_AC_259_AmountFromQuoteNotClient(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b := newBooking(t, env, f, "k", user1, 17, 19, t0)
	var before time.Time
	if err := env.Owner.QueryRow(context.Background(), "SELECT hold_expires_at FROM court_occupancy WHERE source_id = $1", b.ID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	in := newIntent(t, env, b.ID, t0)
	if in.AmountMinor != b.TotalMinor || in.AmountMinor != 60000 || in.Currency != "THB" || in.Status != "created" {
		t.Fatalf("intent %+v does not match the quote total %d", in, b.TotalMinor)
	}
	if got := bookingStatus(t, env, b.ID); got != booking.AwaitingPayment {
		t.Fatalf("booking status %s", got)
	}
	var after time.Time
	if err := env.Owner.QueryRow(context.Background(), "SELECT hold_expires_at FROM court_occupancy WHERE source_id = $1", b.ID).Scan(&after); err != nil || !after.Equal(before) {
		t.Fatalf("creating an intent changed the hold expiry: %v %v %v", before, after, err)
	}
}

// @T1-AC-261
func TestPayment_T1_AC_261_OneActiveIntentPerBooking(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b := newBooking(t, env, f, "k", user1, 17, 18, t0)
	first := newIntent(t, env, b.ID, t0)
	second := newIntent(t, env, b.ID, t0)
	if first.ID != second.ID || count(t, env, "SELECT count(*) FROM payment_intents WHERE booking_id = $1", b.ID) != 1 {
		t.Fatalf("a second active intent was created: %s %s", first.ID, second.ID)
	}
}

func TestPayment_UnverifiedSlipDoesNotConfirm(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, in := ready(t, env, f, "k", time.Now())
	if bookingStatus(t, env, b.ID) != booking.AwaitingPayment {
		t.Fatal("an uploaded slip changed the booking status")
	}
	if count(t, env, "SELECT count(*) FROM ledger_transactions") != 0 || count(t, env, "SELECT count(*) FROM outbox_events WHERE aggregate_id = $1", b.ID) != 0 {
		t.Fatal("a ledger entry or event exists before verification")
	}
	var st string
	_ = env.Owner.QueryRow(context.Background(), "SELECT status FROM payment_intents WHERE id = $1", in.ID).Scan(&st)
	if st != "pending" {
		t.Fatalf("intent status %s", st)
	}
}

func TestPayment_DuplicateSlipRejected(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	ready(t, env, f, "k1", t0)
	b2 := newBooking(t, env, f, "k2", user2, 19, 20, t0)
	newIntent(t, env, b2.ID, t0)
	if _, err := submit(t, env, b2.ID, slipA, t0); !errors.Is(err, ErrDuplicateSlip) {
		t.Fatalf("want ErrDuplicateSlip, got %v", err)
	}
	if _, err := submit(t, env, b2.ID, "not-a-hash", t0); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput for a malformed hash, got %v", err)
	}
	if _, err := submit(t, env, b2.ID, slipB, t0); err != nil {
		t.Fatalf("a different slip must be accepted: %v", err)
	}
}

// @T1-AC-017
func TestPayment_T1_AC_017_VerifyTwiceOneConfirmation(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, in := ready(t, env, f, "k", t0)
	r, err := verify(env, t, testdb.OrgA, in.ID, 60000, t0)
	if err != nil || r.Outcome != "confirmed" || r.BookingStatus != booking.Confirmed {
		t.Fatalf("first verification: %+v %v", r, err)
	}
	r, err = verify(env, t, testdb.OrgA, in.ID, 60000, t0)
	if err != nil || r.Outcome != "already_verified" {
		t.Fatalf("second verification: %+v %v", r, err)
	}
	assertSingleConfirmation(t, env, b.ID, 60000)
}

func assertSingleConfirmation(t *testing.T, env *testdb.Env, bookingID string, amount int64) {
	t.Helper()
	if n := count(t, env, "SELECT count(*) FROM ledger_transactions"); n != 1 {
		t.Fatalf("ledger transactions: %d", n)
	}
	if n := count(t, env, "SELECT count(*) FROM outbox_events WHERE aggregate_id = $1 AND event_type = 'booking.confirmed'", bookingID); n != 1 {
		t.Fatalf("booking.confirmed events: %d", n)
	}
	if n := count(t, env, "SELECT count(*) FROM booking_events WHERE booking_id = $1 AND to_status = 'confirmed'", bookingID); n != 1 {
		t.Fatalf("confirmation events: %d", n)
	}
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		bank, err := ledger.Balance(context.Background(), tx, testdb.OrgA, "bank_received", "THB")
		if err != nil || bank != amount {
			t.Errorf("bank_received balance %d, want %d (%v)", bank, amount, err)
		}
		held, _ := ledger.Balance(context.Background(), tx, testdb.OrgA, "booking_funds_held", "THB")
		if held != -amount {
			t.Errorf("booking_funds_held balance %d, want %d", held, -amount)
		}
		return nil
	})
}

// @T1-AC-262
func TestPayment_T1_AC_262_ParallelVerifyOneConfirmation(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, in := ready(t, env, f, "k", t0)
	var wg sync.WaitGroup
	outcomes := make(chan string, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := verify(env, t, testdb.OrgA, in.ID, 60000, t0)
			if err != nil {
				t.Errorf("verify: %v", err)
				return
			}
			outcomes <- r.Outcome
		}()
	}
	wg.Wait()
	close(outcomes)
	confirmed := 0
	for o := range outcomes {
		if o == "confirmed" {
			confirmed++
		} else if o != "already_verified" {
			t.Errorf("unexpected outcome %s", o)
		}
	}
	if confirmed != 1 {
		t.Fatalf("confirmed outcomes: %d", confirmed)
	}
	assertSingleConfirmation(t, env, b.ID, 60000)
}

// @T1-AC-137
// @T1-AC-092
func TestPayment_T1_AC_137_LateSlipAfterStartNeverConfirms(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, in := ready(t, env, f, "k", t0)
	r, err := verify(env, t, testdb.OrgA, in.ID, 60000, b.Start.Add(time.Minute)) // the interval began; DR-09 cut-off
	if err != nil || r.Outcome != "late_receipt" || r.BookingStatus != booking.Expired {
		t.Fatalf("late verification: %+v %v", r, err)
	}
	if bookingStatus(t, env, b.ID) != booking.Expired || count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 0 {
		t.Fatal("the late receipt kept or revived the booking")
	}
	if count(t, env, "SELECT count(*) FROM ledger_transactions") != 1 ||
		count(t, env, "SELECT count(*) FROM payment_exceptions WHERE payment_id = $1 AND kind = 'late_payment' AND status = 'open'", in.ID) != 1 ||
		count(t, env, "SELECT count(*) FROM outbox_events WHERE aggregate_id = $1", b.ID) != 0 {
		t.Fatal("expected one ledger transaction, one open exception and no confirmation event")
	}
	if r, err = verify(env, t, testdb.OrgA, in.ID, 60000, t0.Add(30*time.Minute)); err != nil || r.Outcome != "already_verified" {
		t.Fatalf("repeat: %+v %v", r, err)
	}
	if count(t, env, "SELECT count(*) FROM ledger_transactions") != 1 {
		t.Fatal("a repeat posted twice")
	}
}

// @T1-AC-137
func TestPayment_T1_AC_137_LateSlipWhenSlotTakenByAnotherNeverOverlaps(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	a, in := ready(t, env, f, "ka", t0)
	later := t0.Add(20 * time.Minute)
	other := newBooking(t, env, f, "kb", user2, 17, 19, later) // takes over the expired hold
	r, err := verify(env, t, testdb.OrgA, in.ID, 60000, later.Add(time.Minute))
	if err != nil || r.Outcome != "late_receipt" {
		t.Fatalf("late verification: %+v %v", r, err)
	}
	if bookingStatus(t, env, a.ID) != booking.Expired || bookingStatus(t, env, other.ID) != booking.Held {
		t.Fatalf("a=%s other=%s", bookingStatus(t, env, a.ID), bookingStatus(t, env, other.ID))
	}
	if n := count(t, env, "SELECT count(*) FROM court_occupancy WHERE court_id = $1", f.Court.ID); n != 1 {
		t.Fatalf("occupancy rows on the court: %d", n)
	}
}

func TestPayment_AmountMismatchOpensExceptionAndChangesNothingElse(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, in := ready(t, env, f, "k", t0)
	r, err := verify(env, t, testdb.OrgA, in.ID, 59999, t0)
	if err != nil || r.Outcome != "amount_mismatch" {
		t.Fatalf("mismatch verification: %+v %v", r, err)
	}
	if bookingStatus(t, env, b.ID) != booking.AwaitingPayment || count(t, env, "SELECT count(*) FROM ledger_transactions") != 0 {
		t.Fatal("a mismatching amount changed the booking or the ledger")
	}
	if count(t, env, "SELECT count(*) FROM payment_exceptions WHERE payment_id = $1 AND kind = 'amount_mismatch' AND status = 'open'", in.ID) != 1 {
		t.Fatal("no open exception")
	}
	if _, err := verify(env, t, testdb.OrgA, in.ID, 59999, t0); err != nil || count(t, env, "SELECT count(*) FROM payment_exceptions WHERE payment_id = $1", in.ID) != 1 {
		t.Fatalf("a repeat opened a second exception: %v", err)
	}
	if r, err = verify(env, t, testdb.OrgA, in.ID, 60000, t0); err != nil || r.Outcome != "confirmed" {
		t.Fatalf("the exact amount must still confirm: %+v %v", r, err)
	}
}

func TestPayment_RejectSlipFreesIntent(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, in := ready(t, env, f, "k", t0)
	if err := run(t, env, testdb.OrgA, func(tx pgx.Tx) error { return RejectSlip(context.Background(), tx, in.ID, verifier, "") }); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("a rejection needs a reason: %v", err)
	}
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error { return RejectSlip(context.Background(), tx, in.ID, verifier, "slip is blurry") })
	if bookingStatus(t, env, b.ID) != booking.AwaitingPayment || count(t, env, "SELECT count(*) FROM ledger_transactions") != 0 {
		t.Fatal("a rejection changed the booking or the ledger")
	}
	again := newIntent(t, env, b.ID, t0)
	if again.ID == in.ID {
		t.Fatal("expected a new intent after a rejection")
	}
	if _, err := submit(t, env, b.ID, slipA, t0); err != nil {
		t.Fatalf("the rejected slip's hash must be reusable: %v", err)
	}
	if err := run(t, env, testdb.OrgA, func(tx pgx.Tx) error { return RejectSlip(context.Background(), tx, in.ID, verifier, "again") }); !errors.Is(err, ErrNotPending) {
		t.Fatalf("rejecting a failed intent: %v", err)
	}
}

// @T1-AC-258
func TestPayment_T1_AC_258_StatusTransitionsGuarded(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	_, in := ready(t, env, f, "k", t0)
	if _, err := verify(env, t, testdb.OrgA, in.ID, 60000, t0); err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{"pending", "created", "failed", "expired", "cancelled"} {
		if _, err := env.Owner.Exec(context.Background(), "UPDATE payment_intents SET status = $2 WHERE id = $1", in.ID, to); err == nil {
			t.Errorf("succeeded -> %s was accepted", to)
		}
	}
	// Verifying or rejecting an intent that was never given a slip is refused.
	b2 := newBooking(t, env, f, "k2", user2, 19, 20, t0)
	in2 := newIntent(t, env, b2.ID, t0)
	if _, err := verify(env, t, testdb.OrgA, in2.ID, 30000, t0); !errors.Is(err, ErrNotPending) {
		t.Fatalf("verify without a slip: %v", err)
	}
}

func TestPayment_ConfirmedBookingKeepsOccupancyWithoutExpiry(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, in := ready(t, env, f, "k", t0)
	if _, err := verify(env, t, testdb.OrgA, in.ID, 60000, t0); err != nil {
		t.Fatal(err)
	}
	if count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1 AND hold_expires_at IS NULL", b.ID) != 1 {
		t.Fatal("the confirmed booking's occupancy still expires")
	}
	var n int
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		n, err = booking.ExpireDue(context.Background(), tx, t0.Add(24*time.Hour))
		return
	})
	if n != 0 || bookingStatus(t, env, b.ID) != booking.Confirmed {
		t.Fatalf("expiry touched a confirmed booking: %d %s", n, bookingStatus(t, env, b.ID))
	}
}

func TestPayment_SlipAfterHoldExpiryRefused(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b := newBooking(t, env, f, "k", user1, 17, 18, t0)
	newIntent(t, env, b.ID, t0)
	if _, err := submit(t, env, b.ID, slipA, t0.Add(20*time.Minute)); !errors.Is(err, ErrHoldExpired) {
		t.Fatalf("want ErrHoldExpired, got %v", err)
	}
	var late Intent
	err := run(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		late, err = CreateIntent(context.Background(), tx, b.ID, t0.Add(20*time.Minute))
		return
	})
	if !errors.Is(err, ErrHoldExpired) {
		t.Fatalf("an intent after expiry: %+v %v", late, err)
	}
}

func TestPayment_CrossTenantAndUnknownFailClosed(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, in := ready(t, env, f, "k", t0)
	if _, err := verify(env, t, testdb.OrgB, in.ID, 60000, t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("org B verifying org A's payment: %v", err)
	}
	if _, err := verify(env, t, testdb.OrgA, testfixture.ID(777), 60000, t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown payment: %v", err)
	}
	err := run(t, env, testdb.OrgB, func(tx pgx.Tx) error { _, err := CreateIntent(context.Background(), tx, b.ID, t0); return err })
	if !errors.Is(err, booking.ErrNotFound) {
		t.Fatalf("org B creating an intent for org A's booking: %v", err)
	}
	if bookingStatus(t, env, b.ID) != booking.AwaitingPayment || count(t, env, "SELECT count(*) FROM ledger_transactions") != 0 {
		t.Fatal("cross-tenant attempts changed state")
	}
}

func TestPayment_VerifierMustBeUUID(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	_, in := ready(t, env, f, "k", time.Now())
	err := run(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := VerifySlip(context.Background(), tx, VerifyInput{PaymentID: in.ID, VerifierID: "someone", ReceivedMinor: 60000, Now: time.Now()})
		return err
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
}
