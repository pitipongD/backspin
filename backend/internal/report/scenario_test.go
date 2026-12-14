package report

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/cancellation"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/refund"
	"backspin/backend/internal/testfixture"
)

var (
	user1     = testfixture.ID(900)
	verifier  = testfixture.ID(950)
	staff1    = testfixture.ID(960) // requests
	staff2    = testfixture.ID(961) // decides
	slipCount int
)

const reportDate = "2026-12-24" // the day every scenario posting is moved to (10:00 and 12:00 Bangkok time)

func mustTenant(t *testing.T, env *testdb.Env, org string, fn func(tx pgx.Tx) error) {
	t.Helper()
	if err := tenant(env, org, fn); err != nil {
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

// publishTiers publishes the standard cancellation policy (100% from 24 h before, 20% after) for a venue.
func publishTiers(t *testing.T, env *testdb.Env, org, venue string) {
	t.Helper()
	mustTenant(t, env, org, func(tx pgx.Tx) error {
		_, err := cancellation.Publish(context.Background(), tx, cancellation.Policy{VenueID: venue, OrganizationID: org,
			EffectiveFrom: time.Now().Add(-time.Hour), VenueCancelRefundPercent: 100,
			CustomerTiers: []cancellation.Tier{{MinHoursBefore: 24, RefundPercent: 100}, {MinHoursBefore: 0, RefundPercent: 20}}})
		return err
	})
}

// paidBooking creates a booking tomorrow from startH to endH (300.00 THB an hour), submits a slip and has staff
// verify it: the booking ends up confirmed and one receipt is ledgered.
func paidBooking(t *testing.T, env *testdb.Env, org string, f testfixture.Fixture, key string, startH, endH int) (booking.Booking, payment.Intent) {
	t.Helper()
	ctx, now := context.Background(), time.Now()
	var b booking.Booking
	var in payment.Intent
	mustTenant(t, env, org, func(tx pgx.Tx) (err error) {
		b, err = booking.Create(ctx, tx, booking.CreateInput{UserID: user1, CourtID: f.Court.ID, IdempotencyKey: key,
			Start: testfixture.Tomorrow(startH), End: testfixture.Tomorrow(endH), Now: now})
		if err != nil {
			return err
		}
		if in, err = payment.CreateIntent(ctx, tx, b.ID, now); err != nil {
			return err
		}
		slipCount++
		if _, err = payment.SubmitSlip(ctx, tx, payment.SlipInput{BookingID: b.ID, SlipRef: "slip", SlipSHA256: fmt.Sprintf("%064x", slipCount), Now: now}); err != nil {
			return err
		}
		r, err := payment.VerifySlip(ctx, tx, payment.VerifyInput{PaymentID: in.ID, VerifierID: verifier, ReceivedMinor: in.AmountMinor, Now: now})
		if err != nil {
			return err
		}
		if r.Outcome != "confirmed" {
			return fmt.Errorf("outcome %s", r.Outcome)
		}
		return nil
	})
	return b, in
}

// refundedBooking cancels a confirmed booking two hours before its start (20% back), approves and completes the
// refund, and returns the refund amount.
func refundedBooking(t *testing.T, env *testdb.Env, org string, b booking.Booking) int64 {
	t.Helper()
	ctx := context.Background()
	var res payment.CancelResult
	mustTenant(t, env, org, func(tx pgx.Tx) (err error) {
		res, err = payment.CancelBooking(ctx, tx, payment.CancelInput{BookingID: b.ID, ActorID: staff1, Reason: "customer asked",
			Initiator: refund.Customer, Now: b.Start.Add(-2 * time.Hour)})
		return
	})
	if res.RefundID == "" || res.Refund == nil {
		t.Fatalf("no refund requested: %+v", res)
	}
	mustTenant(t, env, org, func(tx pgx.Tx) error { return payment.ApproveRefund(ctx, tx, res.RefundID, staff2, time.Now()) })
	mustTenant(t, env, org, func(tx pgx.Tx) error {
		return payment.CompleteRefund(ctx, tx, res.RefundID, staff2, "TX-1", time.Now())
	})
	return res.Refund.AmountMinor
}

// moveLedger sets the posting instants so scenarios do not depend on the wall clock: receipts at 10:00 and refunds
// at 12:00 Bangkok time on reportDate.
func moveLedger(t *testing.T, env *testdb.Env) {
	t.Helper()
	ctx := context.Background()
	if _, err := env.Owner.Exec(ctx, `UPDATE ledger_transactions SET posted_at = timestamptz '2026-12-24 03:00+00' WHERE kind = 'receipt'`); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Owner.Exec(ctx, `UPDATE ledger_transactions SET posted_at = timestamptz '2026-12-24 05:00+00' WHERE kind = 'refund'`); err != nil {
		t.Fatal(err)
	}
}

// parkedBooking creates a booking with a pending slip and verifies it so that it leaves an open exception:
// kind "late_payment" verifies after the start (the booking cannot be re-claimed), "amount_mismatch" verifies
// with one satang too little. The intent amount is 300.00 an hour.
func parkedBooking(t *testing.T, env *testdb.Env, org string, f testfixture.Fixture, key string, startH, endH int, kind string) payment.Intent {
	t.Helper()
	ctx, now := context.Background(), time.Now()
	var in payment.Intent
	mustTenant(t, env, org, func(tx pgx.Tx) error {
		b, err := booking.Create(ctx, tx, booking.CreateInput{UserID: user1, CourtID: f.Court.ID, IdempotencyKey: key,
			Start: testfixture.Tomorrow(startH), End: testfixture.Tomorrow(endH), Now: now})
		if err != nil {
			return err
		}
		if in, err = payment.CreateIntent(ctx, tx, b.ID, now); err != nil {
			return err
		}
		slipCount++
		if _, err = payment.SubmitSlip(ctx, tx, payment.SlipInput{BookingID: b.ID, SlipRef: "slip", SlipSHA256: fmt.Sprintf("%064x", slipCount), Now: now}); err != nil {
			return err
		}
		vin := payment.VerifyInput{PaymentID: in.ID, VerifierID: verifier, ReceivedMinor: in.AmountMinor, Now: now}
		want := "late_receipt"
		if kind == "amount_mismatch" {
			vin.ReceivedMinor, want = in.AmountMinor-1, "amount_mismatch"
		} else {
			vin.Now = b.Start.Add(time.Minute)
		}
		r, err := payment.VerifySlip(ctx, tx, vin)
		if err != nil {
			return err
		}
		if r.Outcome != want {
			return fmt.Errorf("outcome %s, want %s", r.Outcome, want)
		}
		return nil
	})
	return in
}

// setStatus moves a booking along a legal transition (the guard trigger still checks it) with the owner connection.
func setStatus(t *testing.T, env *testdb.Env, id, to string) {
	t.Helper()
	if _, err := env.Owner.Exec(context.Background(), `UPDATE bookings SET status = $2 WHERE id = $1`, id, to); err != nil {
		t.Fatal(err)
	}
}
