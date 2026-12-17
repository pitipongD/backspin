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
	"backspin/backend/internal/cancellation"
	"backspin/backend/internal/ledger"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/refund"
	"backspin/backend/internal/testfixture"
)

var (
	staff1   = testfixture.ID(960) // requests
	staff2   = testfixture.ID(961) // decides
	customer = user1
)

func publishPolicy(t *testing.T, env *testdb.Env, venue string, venuePercent int, tiers ...cancellation.Tier) cancellation.Policy {
	t.Helper()
	var p cancellation.Policy
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		p, err = cancellation.Publish(context.Background(), tx, cancellation.Policy{VenueID: venue, OrganizationID: testdb.OrgA,
			EffectiveFrom: time.Now().Add(-time.Hour), CustomerTiers: tiers, VenueCancelRefundPercent: venuePercent})
		return
	})
	return p
}

var standardTiers = []cancellation.Tier{{MinHoursBefore: 24, RefundPercent: 100}, {MinHoursBefore: 0, RefundPercent: 20}}

// confirmed returns a confirmed 17:00-19:00 booking (600.00 THB) and its payment.
func confirmed(t *testing.T, env *testdb.Env, f testfixture.Fixture, key string) (booking.Booking, Intent) {
	t.Helper()
	b, in := ready(t, env, f, key, time.Now())
	if r, err := verify(env, t, testdb.OrgA, in.ID, in.AmountMinor, time.Now()); err != nil || r.Outcome != "confirmed" {
		t.Fatalf("verify: %+v %v", r, err)
	}
	return b, in
}

func cancel(t *testing.T, env *testdb.Env, in CancelInput) (CancelResult, error) {
	t.Helper()
	var r CancelResult
	err := run(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) { r, err = CancelBooking(context.Background(), tx, in); return })
	return r, err
}

func cancelIn(b booking.Booking, init refund.Initiator, before time.Duration) CancelInput {
	return CancelInput{BookingID: b.ID, ActorID: customer, Reason: "cannot play", Initiator: init, Now: b.Start.Add(-before)}
}

func refundRow(t *testing.T, env *testdb.Env, id string) (status string, amount int64, percent int, version *int, explanation string) {
	t.Helper()
	if err := env.Owner.QueryRow(context.Background(), `SELECT status, amount_minor, percent, policy_version, explanation FROM refunds WHERE id = $1`, id).
		Scan(&status, &amount, &percent, &version, &explanation); err != nil {
		t.Fatal(err)
	}
	return
}

func approve(t *testing.T, env *testdb.Env, id, by string) error {
	t.Helper()
	return run(t, env, testdb.OrgA, func(tx pgx.Tx) error { return ApproveRefund(context.Background(), tx, id, by, time.Now()) })
}

func complete(t *testing.T, env *testdb.Env, id, by, ref string) error {
	t.Helper()
	return run(t, env, testdb.OrgA, func(tx pgx.Tx) error { return CompleteRefund(context.Background(), tx, id, by, ref, time.Now()) })
}

func TestCancel_BeforePaymentReleasesSlotAndCancelsIntent(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b := newBooking(t, env, f, "k", user1, 17, 18, time.Now())
	in := newIntent(t, env, b.ID, time.Now())
	r, err := cancel(t, env, cancelIn(b, refund.Customer, 48*time.Hour))
	if err != nil || r.BookingStatus != booking.Cancelled || r.RefundID != "" {
		t.Fatalf("cancel: %+v %v", r, err)
	}
	if count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 0 {
		t.Fatal("occupancy not released")
	}
	var st string
	_ = env.Owner.QueryRow(context.Background(), "SELECT status FROM payment_intents WHERE id = $1", in.ID).Scan(&st)
	if st != "cancelled" || count(t, env, "SELECT count(*) FROM refunds") != 0 {
		t.Fatalf("intent %s, refunds %d", st, count(t, env, "SELECT count(*) FROM refunds"))
	}
	other := newBooking(t, env, f, "k2", user2, 17, 18, time.Now())
	if other.Status != booking.Held {
		t.Fatalf("the freed slot could not be booked: %+v", other)
	}
}

// @T1-AC-019
// @T1-AC-100
func TestCancel_T1_AC_019_RefundMatchesSnapshotTier(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, _ := confirmed(t, env, f, "k1")
	b2 := newBooking(t, env, f, "k2", user2, 20, 22, time.Now())
	in2 := newIntent(t, env, b2.ID, time.Now())
	if _, err := submit(t, env, b2.ID, slipB, time.Now()); err != nil {
		t.Fatal(err)
	}
	if res, err := verify(env, t, testdb.OrgA, in2.ID, in2.AmountMinor, time.Now()); err != nil || res.Outcome != "confirmed" {
		t.Fatalf("verify: %+v %v", res, err)
	}
	publishPolicy(t, env, f.Venue.ID, 100, cancellation.Tier{MinHoursBefore: 0, RefundPercent: 0}) // version 2 must not matter

	r, err := cancel(t, env, cancelIn(b, refund.Customer, 30*time.Hour))
	if err != nil || r.BookingStatus != booking.Cancelled || r.RefundID == "" || r.Refund == nil {
		t.Fatalf("cancel: %+v %v", r, err)
	}
	st, amount, percent, version, expl := refundRow(t, env, r.RefundID)
	if st != "requested" || amount != 60000 || percent != 100 || version == nil || *version != 1 || !strings.Contains(expl, "version 1") {
		t.Fatalf("refund row: %s %d %d %v %q", st, amount, percent, version, expl)
	}
	if count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 0 {
		t.Fatal("occupancy not released")
	}

	// A second customer cancels inside 24 hours: 20 percent.
	r2, err := cancel(t, env, cancelIn(b2, refund.Customer, 2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if _, amount, percent, _, _ := refundRow(t, env, r2.RefundID); amount != 12000 || percent != 20 {
		t.Fatalf("second refund: %d %d", amount, percent)
	}
}

func TestCancel_ZeroRefundCreatesNoRefundRow(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, cancellation.Tier{MinHoursBefore: 24, RefundPercent: 100})
	b, _ := confirmed(t, env, f, "k")
	r, err := cancel(t, env, cancelIn(b, refund.Customer, time.Hour)) // no tier reaches one hour
	if err != nil || r.BookingStatus != booking.Cancelled || r.RefundID != "" || r.Refund == nil || r.Refund.AmountMinor != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if count(t, env, "SELECT count(*) FROM refunds") != 0 {
		t.Fatal("a zero refund created a row")
	}
}

func TestCancel_Confirmed_NoPolicyRefused(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, _ := confirmed(t, env, f, "k")
	if _, err := cancel(t, env, cancelIn(b, refund.Customer, 48*time.Hour)); !errors.Is(err, ErrNoCancellationPolicy) {
		t.Fatalf("want ErrNoCancellationPolicy, got %v", err)
	}
	if bookingStatus(t, env, b.ID) != booking.Confirmed || count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 1 {
		t.Fatal("a refused cancellation changed the booking")
	}
}

func TestCancel_InputsValidated(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b := newBooking(t, env, f, "k", user1, 17, 18, time.Now())
	in := cancelIn(b, refund.Customer, time.Hour)
	in.ActorID = "someone"
	if _, err := cancel(t, env, in); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("actor: %v", err)
	}
	in = cancelIn(b, refund.Customer, time.Hour)
	in.Reason = " "
	if _, err := cancel(t, env, in); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("reason: %v", err)
	}
	in = cancelIn(b, "alien", time.Hour)
	if _, err := cancel(t, env, in); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("initiator: %v", err)
	}
	if bookingStatus(t, env, b.ID) != booking.Held {
		t.Fatal("an invalid cancellation changed the booking")
	}
}

func TestCancel_Twice_OneRefund(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, _ := confirmed(t, env, f, "k")
	first, err := cancel(t, env, cancelIn(b, refund.Customer, 30*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	ids := make(chan string, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := cancel(t, env, cancelIn(b, refund.Customer, 30*time.Hour))
			if err != nil {
				t.Errorf("repeat cancel: %v", err)
				return
			}
			ids <- r.RefundID
		}()
	}
	wg.Wait()
	close(ids)
	for id := range ids {
		if id != first.RefundID {
			t.Errorf("repeat returned refund %q, want %q", id, first.RefundID)
		}
	}
	if count(t, env, "SELECT count(*) FROM refunds WHERE booking_id = $1", b.ID) != 1 ||
		count(t, env, "SELECT count(*) FROM booking_events WHERE booking_id = $1 AND to_status = 'cancelled'", b.ID) != 1 {
		t.Fatal("expected one refund and one cancellation event")
	}
}

// @T1-AC-245
func TestCancel_T1_AC_245_PendingSlipThenVerifyNeverConfirms(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, in := ready(t, env, f, "k", time.Now()) // slip pending
	if _, err := cancel(t, env, cancelIn(b, refund.Customer, 48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	r, err := verify(env, t, testdb.OrgA, in.ID, in.AmountMinor, time.Now())
	if err != nil || r.Outcome != "late_receipt" || r.BookingStatus != booking.Cancelled {
		t.Fatalf("verify after cancel: %+v %v", r, err)
	}
	if bookingStatus(t, env, b.ID) != booking.Cancelled ||
		count(t, env, "SELECT count(*) FROM ledger_transactions") != 1 ||
		count(t, env, "SELECT count(*) FROM payment_exceptions WHERE payment_id = $1 AND kind = 'late_payment' AND status = 'open'", in.ID) != 1 ||
		count(t, env, "SELECT count(*) FROM outbox_events WHERE aggregate_id = $1 AND event_type <> 'booking.cancelled'", b.ID) != 0 {
		t.Fatal("expected a cancelled booking, one receipt, one open exception and no confirmation event")
	}
}

// @T1-AC-134
func TestRefund_T1_AC_134_SelfApprovalRefusedAndApprovalRequired(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, _ := confirmed(t, env, f, "k")
	in := cancelIn(b, refund.Customer, 30*time.Hour)
	in.ActorID = staff1
	r, err := cancel(t, env, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := approve(t, env, r.RefundID, staff1); !errors.Is(err, ErrSelfApproval) {
		t.Fatalf("want ErrSelfApproval, got %v", err)
	}
	if err := complete(t, env, r.RefundID, staff2, "TX1"); !errors.Is(err, ErrRefundState) {
		t.Fatalf("completing an unapproved refund: %v", err)
	}
	if count(t, env, "SELECT count(*) FROM ledger_transactions WHERE kind = 'refund'") != 0 {
		t.Fatal("an unapproved refund reached the ledger")
	}
	if err := approve(t, env, r.RefundID, "not-a-uuid"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("approver: %v", err)
	}
	if err := approve(t, env, r.RefundID, staff2); err != nil {
		t.Fatal(err)
	}
	if err := approve(t, env, r.RefundID, testfixture.ID(962)); !errors.Is(err, ErrRefundState) {
		t.Fatalf("a second approval: %v", err)
	}
}

// @T1-AC-260
func TestRefund_T1_AC_260_NeverExceedsReceived(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, in := confirmed(t, env, f, "k")
	r, err := cancel(t, env, cancelIn(b, refund.Venue, time.Hour)) // venue cancels: 100 percent
	if err != nil {
		t.Fatal(err)
	}
	if _, amount, _, _, _ := refundRow(t, env, r.RefundID); amount != in.AmountMinor {
		t.Fatalf("venue refund %d, paid %d", amount, in.AmountMinor)
	}
	// The database refuses any further refund even if the code did not.
	_, err = env.Owner.Exec(context.Background(), `INSERT INTO refunds (organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, reason, requested_by)
		VALUES ($1, $2, $3, 'late_payment', 'system', 'requested', 1, 'THB', 1, 'x', 'x', $4)`, testdb.OrgA, in.ID, b.ID, staff1)
	if err == nil {
		t.Fatal("a refund above the amount received was accepted")
	}
}

// @T1-AC-025
func TestRefund_T1_AC_025_CompleteLinksPaymentRefundLedger(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, in := confirmed(t, env, f, "k")
	r, err := cancel(t, env, cancelIn(b, refund.Venue, time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := approve(t, env, r.RefundID, staff2); err != nil {
		t.Fatal(err)
	}
	if err := complete(t, env, r.RefundID, staff2, "KBANK-123"); err != nil {
		t.Fatal(err)
	}
	var pay, bk, txRef string
	if err := env.Owner.QueryRow(context.Background(), `SELECT payment_id::text, booking_id::text FROM refunds WHERE id = $1`, r.RefundID).Scan(&pay, &bk); err != nil || pay != in.ID || bk != b.ID {
		t.Fatalf("refund is not linked to its payment and booking: %s %s %v", pay, bk, err)
	}
	if err := env.Owner.QueryRow(context.Background(), `SELECT reference_id::text FROM ledger_transactions WHERE kind = 'refund'`).Scan(&txRef); err != nil || txRef != r.RefundID {
		t.Fatalf("ledger transaction does not reference the refund: %s %v", txRef, err)
	}
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		bank, _ := ledger.Balance(context.Background(), tx, testdb.OrgA, "bank_received", "THB")
		held, _ := ledger.Balance(context.Background(), tx, testdb.OrgA, "booking_funds_held", "THB")
		if bank != 0 || held != 0 {
			t.Errorf("a full refund must bring both accounts to zero: bank=%d held=%d", bank, held)
		}
		return nil
	})
	if st, _, _, _, _ := refundRow(t, env, r.RefundID); st != "completed" {
		t.Fatalf("status %s", st)
	}
}

func TestRefund_CompleteTwiceOneLedgerTransaction(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, _ := confirmed(t, env, f, "k")
	r, _ := cancel(t, env, cancelIn(b, refund.Venue, time.Hour))
	if err := approve(t, env, r.RefundID, staff2); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := complete(t, env, r.RefundID, staff2, "TX"); err != nil {
				t.Errorf("complete: %v", err)
			}
		}()
	}
	wg.Wait()
	if count(t, env, "SELECT count(*) FROM ledger_transactions WHERE kind = 'refund'") != 1 {
		t.Fatal("more than one refund posting")
	}
}

// @T1-AC-137
// @T1-AC-264
func TestRefund_LatePaymentExceptionRefundResolvesException(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, in := ready(t, env, f, "k", t0)
	if r, err := verify(env, t, testdb.OrgA, in.ID, in.AmountMinor, b.Start.Add(time.Minute)); err != nil || r.Outcome != "late_receipt" {
		t.Fatalf("late verification: %+v %v", r, err)
	}
	var exID string
	if err := env.Owner.QueryRow(context.Background(), `SELECT id::text FROM payment_exceptions WHERE payment_id = $1 AND kind = 'late_payment'`, in.ID).Scan(&exID); err != nil {
		t.Fatal(err)
	}
	var refundID string
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		refundID, err = RefundForException(context.Background(), tx, exID, staff1, "slot was taken", time.Now())
		return
	})
	var again string
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		again, err = RefundForException(context.Background(), tx, exID, staff1, "slot was taken", time.Now())
		return
	})
	if again != refundID {
		t.Fatalf("a repeat created a second refund: %s %s", refundID, again)
	}
	if _, amount, percent, _, _ := refundRow(t, env, refundID); amount != in.AmountMinor || percent != 100 {
		t.Fatalf("late-payment refund %d %d%%", amount, percent)
	}
	if err := approve(t, env, refundID, staff2); err != nil {
		t.Fatal(err)
	}
	if err := complete(t, env, refundID, staff2, "TX9"); err != nil {
		t.Fatal(err)
	}
	var st string
	_ = env.Owner.QueryRow(context.Background(), `SELECT status FROM payment_exceptions WHERE id = $1`, exID).Scan(&st)
	if st != "resolved" {
		t.Fatalf("exception status %s", st)
	}
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		bank, _ := ledger.Balance(context.Background(), tx, testdb.OrgA, "bank_received", "THB")
		if bank != 0 {
			t.Errorf("bank_received balance %d after a full refund", bank)
		}
		return nil
	})
}

func TestRefund_RejectedFreesPaymentAndMismatchNotRefundable(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, in := ready(t, env, f, "k", t0)
	// An amount mismatch exception is not refunded through this path.
	if _, err := verify(env, t, testdb.OrgA, in.ID, in.AmountMinor-1, t0); err != nil {
		t.Fatal(err)
	}
	var mismatchID string
	_ = env.Owner.QueryRow(context.Background(), `SELECT id::text FROM payment_exceptions WHERE payment_id = $1 AND kind = 'amount_mismatch'`, in.ID).Scan(&mismatchID)
	err := run(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := RefundForException(context.Background(), tx, mismatchID, staff1, "x", time.Now())
		return err
	})
	if !errors.Is(err, ErrRefundState) {
		t.Fatalf("mismatch exception: %v", err)
	}
	// Late receipt, refund, rejection, then a new request.
	if _, err := verify(env, t, testdb.OrgA, in.ID, in.AmountMinor, b.Start.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var exID string
	_ = env.Owner.QueryRow(context.Background(), `SELECT id::text FROM payment_exceptions WHERE payment_id = $1 AND kind = 'late_payment'`, in.ID).Scan(&exID)
	req := func() string {
		var id string
		mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
			id, err = RefundForException(context.Background(), tx, exID, staff1, "slot was taken", time.Now())
			return
		})
		return id
	}
	first := req()
	if err := run(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		return RejectRefund(context.Background(), tx, first, staff2, "", time.Now())
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("a rejection needs a reason: %v", err)
	}
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		return RejectRefund(context.Background(), tx, first, staff2, "customer asked to keep credit", time.Now())
	})
	if second := req(); second == first {
		t.Fatal("a rejected refund blocked a new request")
	}
}

func TestRefund_CrossTenantFailsClosed(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, _ := confirmed(t, env, f, "k")
	r, _ := cancel(t, env, cancelIn(b, refund.Venue, time.Hour))
	err := run(t, env, testdb.OrgB, func(tx pgx.Tx) error { return ApproveRefund(context.Background(), tx, r.RefundID, staff2, time.Now()) })
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("org B approving org A's refund: %v", err)
	}
	if err := run(t, env, testdb.OrgB, func(tx pgx.Tx) error {
		_, err := CancelBooking(context.Background(), tx, cancelIn(b, refund.Customer, time.Hour))
		return err
	}); !errors.Is(err, booking.ErrNotFound) {
		t.Fatalf("org B cancelling org A's booking: %v", err)
	}
}
