package player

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
	"backspin/backend/internal/payment"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
)

var staffVerifier = "c0000000-0000-4000-8000-000000000913"

// at returns the service with its clock fixed, so a test chooses how long before the start a player cancels.
func (w *world) at(now time.Time) *Service {
	s := *w.svc
	s.Now = func() time.Time { return now }
	return &s
}

func (w *world) publish(t *testing.T, tiers ...cancellation.Tier) {
	t.Helper()
	err := w.env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		_, err := cancellation.Publish(context.Background(), tx, cancellation.Policy{VenueID: w.f.Venue.ID, OrganizationID: testdb.OrgA,
			EffectiveFrom: time.Now().Add(-time.Hour), CustomerTiers: tiers, VenueCancelRefundPercent: 100})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

var standardTiers = []cancellation.Tier{{MinHoursBefore: 24, RefundPercent: 100}, {MinHoursBefore: 0, RefundPercent: 20}}

// confirmed makes a confirmed booking of the user and returns it with its payment.
func (w *world) confirmed(t *testing.T, user, key string, startH int) (booking.Booking, payment.Intent) {
	t.Helper()
	ctx := context.Background()
	b, err := w.hold(user, key, startH)
	if err != nil {
		t.Fatal(err)
	}
	in, err := w.svc.CreateIntent(ctx, user, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.svc.SubmitSlip(ctx, user, in.ID, "slip-"+key, strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	err = w.env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		r, err := payment.VerifySlip(ctx, tx, payment.VerifyInput{PaymentID: in.ID, VerifierID: staffVerifier, ReceivedMinor: in.AmountMinor, Now: time.Now()})
		if err == nil && r.Outcome != "confirmed" {
			err = errors.New("not confirmed: " + r.Outcome)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return b, in
}

func (w *world) status(t *testing.T, id string) string {
	t.Helper()
	var s string
	if err := w.env.Owner.QueryRow(context.Background(), `SELECT status FROM bookings WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCancel_HeldBookingIsReleasedAndOwesNoRefund(t *testing.T) {
	w := newWorld(t, 3)
	w.publish(t, standardTiers...)
	b, err := w.hold(u1, "key-cancel-0001", 17)
	if err != nil {
		t.Fatal(err)
	}
	r, err := w.svc.Cancel(context.Background(), u1, b.ID, "changed my mind")
	if err != nil || r.BookingStatus != booking.Cancelled || r.RefundID != "" {
		t.Fatalf("%+v %v", r, err)
	}
	if got := w.status(t, b.ID); got != "cancelled" {
		t.Fatalf("booking is %s", got)
	}
	if _, err := w.hold(u2, "key-cancel-0002", 17); err != nil {
		t.Fatalf("the released slot cannot be held by another player: %v", err)
	}
}

func TestCancel_ConfirmedBookingGetsARequestedCustomerRefundOfThePolicyAmount(t *testing.T) {
	for name, tc := range map[string]struct {
		before  time.Duration
		percent int64
	}{"48 hours before": {48 * time.Hour, 100}, "one hour before": {time.Hour, 20}} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, 3)
			w.publish(t, standardTiers...)
			b, in := w.confirmed(t, u1, "key-conf-0001", 17)
			r, err := w.at(b.Start.Add(-tc.before)).Cancel(context.Background(), u1, b.ID, "cannot play")
			if err != nil || r.RefundID == "" || r.Refund == nil || r.Refund.Percent != int(tc.percent) {
				t.Fatalf("%+v %v", r, err)
			}
			var status, initiator, requester string
			var amount int64
			if err := w.env.Owner.QueryRow(context.Background(), `SELECT status, initiator, requested_by::text, amount_minor FROM refunds WHERE id = $1`, r.RefundID).
				Scan(&status, &initiator, &requester, &amount); err != nil {
				t.Fatal(err)
			}
			if status != "requested" || initiator != "customer" || requester != u1 || amount != in.AmountMinor*tc.percent/100 || r.Refund.AmountMinor != amount {
				t.Fatalf("refund row: %s %s %s %d (calculated %+v)", status, initiator, requester, amount, r.Refund)
			}
			if got := w.status(t, b.ID); got != "cancelled" {
				t.Fatalf("booking is %s", got)
			}
		})
	}
}

func TestCancel_ZeroRefundCreatesNoRow(t *testing.T) {
	w := newWorld(t, 3)
	w.publish(t, cancellation.Tier{MinHoursBefore: 24, RefundPercent: 100}, cancellation.Tier{MinHoursBefore: 0, RefundPercent: 0})
	b, _ := w.confirmed(t, u1, "key-zero-0001", 17)
	r, err := w.at(b.Start.Add(-time.Hour)).Cancel(context.Background(), u1, b.ID, "cannot play")
	if err != nil || r.RefundID != "" || r.Refund == nil || r.Refund.AmountMinor != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if n := w.n(t, `SELECT count(*) FROM refunds WHERE booking_id = $1`, b.ID); n != 0 {
		t.Fatalf("%d refund rows", n)
	}
}

func TestCancel_RepeatReturnsTheFirstResultAndOneRefund(t *testing.T) {
	w := newWorld(t, 3)
	w.publish(t, standardTiers...)
	b, _ := w.confirmed(t, u1, "key-rep-0001", 17)
	s := w.at(b.Start.Add(-48 * time.Hour))
	first, err := s.Cancel(context.Background(), u1, b.ID, "cannot play")
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.Cancel(context.Background(), u1, b.ID, "cannot play")
	if err != nil || again.RefundID != first.RefundID || again.BookingStatus != booking.Cancelled {
		t.Fatalf("%+v %v (first %+v)", again, err, first)
	}
	if n := w.n(t, `SELECT count(*) FROM refunds WHERE booking_id = $1`, b.ID); n != 1 {
		t.Fatalf("%d refund rows", n)
	}
}

func TestCancel_ParallelCancelsMakeOneRefund(t *testing.T) {
	w := newWorld(t, 3)
	w.publish(t, standardTiers...)
	b, _ := w.confirmed(t, u1, "key-par-0001", 17)
	s := w.at(b.Start.Add(-48 * time.Hour))
	var wg sync.WaitGroup
	errs := make([]error, 8)
	ids := make([]string, 8)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := s.Cancel(context.Background(), u1, b.ID, "cannot play")
			errs[i], ids[i] = err, r.RefundID
		}()
	}
	wg.Wait()
	for i := range errs {
		if errs[i] != nil || ids[i] == "" || ids[i] != ids[0] {
			t.Fatalf("call %d: %v %q (first %q)", i, errs[i], ids[i], ids[0])
		}
	}
	if n := w.n(t, `SELECT count(*) FROM refunds WHERE booking_id = $1`, b.ID); n != 1 {
		t.Fatalf("%d refund rows", n)
	}
}

func TestCancel_AnotherPlayersOrUnknownBookingIsNotFoundAndWritesNothing(t *testing.T) {
	w := newWorld(t, 3)
	w.publish(t, standardTiers...)
	b, _ := w.confirmed(t, u1, "key-nf-0001", 17)
	audits := w.n(t, `SELECT count(*) FROM audit_events`)
	s := w.at(b.Start.Add(-48 * time.Hour))
	for name, c := range map[string]struct{ user, id string }{
		"another player": {u2, b.ID}, "unknown": {u1, "c0000000-0000-4000-8000-000000000999"}, "malformed": {u1, "not-a-uuid"}, "invalid user": {"x", b.ID},
	} {
		if _, err := s.Cancel(context.Background(), c.user, c.id, "cannot play"); err == nil || (!errors.Is(err, ErrNotFound) && !errors.Is(err, database.ErrInvalidTenantContext)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := w.status(t, b.ID); got != "confirmed" {
		t.Fatalf("the booking is %s", got)
	}
	if n := w.n(t, `SELECT count(*) FROM refunds`); n != 0 {
		t.Fatalf("%d refund rows", n)
	}
	if n := w.n(t, `SELECT count(*) FROM audit_events`); n != audits {
		t.Fatalf("audit events %d -> %d", audits, n)
	}
}

func TestCancel_AfterTheStartIsNotCancellableAndWritesNothing(t *testing.T) {
	w := newWorld(t, 3)
	w.publish(t, standardTiers...)
	b, _ := w.confirmed(t, u1, "key-late-0001", 17)
	_, err := w.at(b.Start.Add(time.Minute)).Cancel(context.Background(), u1, b.ID, "too late")
	if !errors.Is(err, ErrNotCancellable) {
		t.Fatalf("%v", err)
	}
	if got := w.status(t, b.ID); got != "confirmed" || w.n(t, `SELECT count(*) FROM refunds`) != 0 {
		t.Fatalf("the booking is %s", got)
	}
}

func TestCancel_RepeatAfterTheStartReturnsTheFirstResult(t *testing.T) {
	w := newWorld(t, 3)
	w.publish(t, standardTiers...)
	b, _ := w.confirmed(t, u1, "key-lrep-0001", 17)
	first, err := w.at(b.Start.Add(-48*time.Hour)).Cancel(context.Background(), u1, b.ID, "cannot play")
	if err != nil {
		t.Fatal(err)
	}
	again, err := w.at(b.Start.Add(time.Hour)).Cancel(context.Background(), u1, b.ID, "cannot play")
	if err != nil || again.RefundID != first.RefundID || again.BookingStatus != booking.Cancelled {
		t.Fatalf("%+v %v", again, err)
	}
}

func TestCancel_ReasonIsRequiredAndCapped(t *testing.T) {
	w := newWorld(t, 3)
	w.publish(t, standardTiers...)
	b, _ := w.confirmed(t, u1, "key-reason-0001", 17)
	s := w.at(b.Start.Add(-48 * time.Hour))
	for name, reason := range map[string]string{"empty": "", "blank": "  \t ", "501 characters": strings.Repeat("ก", 501)} {
		if _, err := s.Cancel(context.Background(), u1, b.ID, reason); !errors.Is(err, payment.ErrInvalidInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := w.status(t, b.ID); got != "confirmed" {
		t.Fatalf("an invalid reason changed the booking to %s", got)
	}
	if _, err := s.Cancel(context.Background(), u1, b.ID, strings.Repeat("ก", 500)); err != nil {
		t.Fatalf("500 characters: %v", err)
	}
}

func TestCancel_WritesTheCancelAndRefundAuditEventsForTheCaller(t *testing.T) {
	w := newWorld(t, 3)
	w.publish(t, standardTiers...)
	b, _ := w.confirmed(t, u1, "key-aud-0001", 17)
	r, err := w.at(b.Start.Add(-48*time.Hour)).Cancel(context.Background(), u1, b.ID, "cannot play")
	if err != nil {
		t.Fatal(err)
	}
	if n := w.n(t, `SELECT count(*) FROM audit_events WHERE action = 'booking.cancel' AND actor_id = $1 AND target_id = $2`, u1, b.ID); n != 1 {
		t.Fatalf("booking.cancel events: %d", n)
	}
	if n := w.n(t, `SELECT count(*) FROM audit_events WHERE action = 'refund.request' AND actor_id = $1 AND target_id = $2`, u1, r.RefundID); n != 1 {
		t.Fatalf("refund.request events: %d", n)
	}
}
