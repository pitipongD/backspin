package notification

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/cancellation"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/outbox"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/refund"
	"backspin/backend/internal/testfixture"
)

// Slice 32: outbox events become in-app notifications. The producers run for real (bookings, payments, cancels); the
// worker runs against the worker database role.

type world struct {
	env      *testdb.Env
	f        testfixture.Fixture
	p1, p2   string // players (real user rows)
	verifier string
	worker   *outbox.Worker
	n        int
}

func newWorld(t *testing.T) *world {
	t.Helper()
	env := testdb.Setup(t)
	w := &world{env: env, verifier: testfixture.ID(961)}
	w.f = testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	for i, dst := range []*string{&w.p1, &w.p2} {
		email := []string{"p1@example.com", "p2@example.com"}[i]
		if err := env.Owner.QueryRow(context.Background(),
			`INSERT INTO users (email_normalized, email_verified_at, password_hash) VALUES ($1, now(), 'pbkdf2-sha256$1$a$b') RETURNING id::text`, email).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	one, notice := 1, 24
	w.tx(t, func(tx pgx.Tx) error {
		_, err := cancellation.Publish(context.Background(), tx, cancellation.Policy{VenueID: w.f.Venue.ID, OrganizationID: testdb.OrgA,
			EffectiveFrom: time.Now().Add(-time.Hour), VenueCancelRefundPercent: 100, RescheduleLimit: &one, RescheduleNoticeHours: &notice,
			CustomerTiers: []cancellation.Tier{{MinHoursBefore: 24, RefundPercent: 100}, {MinHoursBefore: 0, RefundPercent: 20}}})
		return err
	})
	// Events these tests enqueue for aggregates that are not bookings of the fixture would outlive the test.
	t.Cleanup(func() {
		_, _ = env.Owner.Exec(context.Background(), `DELETE FROM outbox_events WHERE aggregate_id::text LIKE 'c0000000-0000-4000-8000-0000000000%'`)
		_, _ = env.Owner.Exec(context.Background(), `DELETE FROM inbox_events WHERE consumer = 'notifications'`)
	})
	reg := outbox.NewRegistry()
	if err := Register(reg); err != nil {
		t.Fatalf("register: %v", err)
	}
	var err error
	if w.worker, err = outbox.NewWorker(testdb.OpenWorker(t), reg, outbox.DefaultWorkerConfig(), nil); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *world) tx(t *testing.T, fn func(tx pgx.Tx) error) {
	t.Helper()
	if err := w.env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{testdb.OrgA}}, fn); err != nil {
		t.Fatal(err)
	}
}

// confirmed returns a confirmed booking of `user` on day 3, startH to endH.
func (w *world) confirmed(t *testing.T, user string, startH, endH int) booking.Booking {
	t.Helper()
	w.n++
	now := time.Now()
	var b booking.Booking
	var in payment.Intent
	w.tx(t, func(tx pgx.Tx) (err error) {
		if b, err = booking.Create(context.Background(), tx, booking.CreateInput{UserID: user, CourtID: w.f.Court.ID, IdempotencyKey: "key-" + strings.Repeat("k", w.n),
			Start: testfixture.Day(3, startH), End: testfixture.Day(3, endH), Now: now}); err != nil {
			return
		}
		if in, err = payment.CreateIntent(context.Background(), tx, b.ID, now); err != nil {
			return
		}
		_, err = payment.SubmitSlip(context.Background(), tx, payment.SlipInput{BookingID: b.ID, SlipRef: "slip", SlipSHA256: strings.Repeat(string(rune('a'+w.n)), 64), Now: now})
		return
	})
	w.tx(t, func(tx pgx.Tx) error {
		r, err := payment.VerifySlip(context.Background(), tx, payment.VerifyInput{PaymentID: in.ID, VerifierID: w.verifier, ReceivedMinor: in.AmountMinor, Now: now})
		if err == nil && r.Outcome != "confirmed" {
			t.Fatalf("verify: %+v", r)
		}
		return err
	})
	return b
}

func (w *world) cancel(t *testing.T, b booking.Booking, by refund.Initiator) {
	t.Helper()
	w.tx(t, func(tx pgx.Tx) error {
		_, err := payment.CancelBooking(context.Background(), tx, payment.CancelInput{BookingID: b.ID, ActorID: w.verifier, Reason: "test", Initiator: by, Now: time.Now()})
		return err
	})
}

// drain runs the worker until it finds nothing to claim.
func (w *world) drain(t *testing.T) {
	t.Helper()
	for i := 0; i < 20; i++ {
		n, err := w.worker.RunOnce(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			return
		}
	}
	t.Fatal("the worker kept finding events")
}

type row struct {
	User, Kind, Booking string
	Payload             map[string]any
}

func (w *world) rows(t *testing.T) []row {
	t.Helper()
	rs, err := w.env.Owner.Query(context.Background(), `SELECT user_id::text, kind, booking_id::text, payload::text FROM notifications ORDER BY created_at, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var out []row
	for rs.Next() {
		var r row
		var raw string
		if err := rs.Scan(&r.User, &r.Kind, &r.Booking, &raw); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(raw), &r.Payload); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func kinds(rs []row) map[string]int {
	m := map[string]int{}
	for _, r := range rs {
		m[r.Kind]++
	}
	return m
}

func TestNotify_ConfirmedRescheduledAndVenueCancelEachMakeOneRow(t *testing.T) {
	w := newWorld(t)
	b := w.confirmed(t, w.p1, 17, 19)
	w.tx(t, func(tx pgx.Tx) error {
		_, err := booking.Reschedule(context.Background(), tx, booking.RescheduleInput{BookingID: b.ID, ActorID: w.p1, Reason: "plans changed", NewCourtID: w.f.Court.ID,
			NewStart: testfixture.Day(4, 17), NewEnd: testfixture.Day(4, 19), Now: b.Start.Add(-48 * time.Hour)})
		return err
	})
	w.cancel(t, b, refund.Venue)
	w.drain(t)
	rs := w.rows(t)
	if k := kinds(rs); len(rs) != 3 || k[KindConfirmed] != 1 || k[KindRescheduled] != 1 || k[KindCancelledByVenue] != 1 {
		t.Fatalf("rows: %+v", rs)
	}
	for _, r := range rs {
		if r.User != w.p1 || r.Booking != b.ID {
			t.Fatalf("row for the wrong user or booking: %+v", r)
		}
		if r.Kind == KindCancelledByVenue && (r.Payload["refund_id"] == "" || r.Payload["refund_amount_minor"] == float64(0)) {
			t.Errorf("a venue cancel of a paid booking should carry the refund: %v", r.Payload)
		}
	}
}

func TestNotify_PlayersOwnCancelMakesNone(t *testing.T) {
	w := newWorld(t)
	b := w.confirmed(t, w.p1, 17, 19)
	w.cancel(t, b, refund.Customer)
	w.drain(t)
	if k := kinds(w.rows(t)); k[KindConfirmed] != 1 || len(k) != 1 {
		t.Fatalf("kinds: %v", k)
	}
}

func TestNotify_RedeliveryMakesOneRow(t *testing.T) {
	w := newWorld(t)
	w.confirmed(t, w.p1, 17, 19)
	w.drain(t)
	// Deliver every event again: forget that the consumer applied it and make the events pending.
	if _, err := w.env.Owner.Exec(context.Background(), `DELETE FROM inbox_events; UPDATE outbox_events SET status = 'pending', available_at = now(), locked_until = NULL`); err != nil {
		t.Fatal(err)
	}
	w.drain(t)
	if n := len(w.rows(t)); n != 1 {
		t.Fatalf("%d rows after a redelivery", n)
	}
	var open int
	if err := w.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM outbox_events WHERE status <> 'processed'`).Scan(&open); err != nil || open != 0 {
		t.Fatalf("%d events are not processed after the redelivery: %v", open, err)
	}
}

func TestNotify_EventWithoutUserIdIsAcknowledgedWithNoRow(t *testing.T) {
	w := newWorld(t)
	var id string
	w.tx(t, func(tx pgx.Tx) (err error) {
		_, err = outbox.Enqueue(context.Background(), tx, outbox.NewEvent{AggregateType: "booking", AggregateID: "c0000000-0000-4000-8000-000000000077", EventType: "booking.confirmed",
			Payload: json.RawMessage(`{"booking_id":"c0000000-0000-4000-8000-000000000077"}`)})
		return
	})
	w.drain(t)
	if err := w.env.Owner.QueryRow(context.Background(), `SELECT status FROM outbox_events WHERE aggregate_id = 'c0000000-0000-4000-8000-000000000077'`).Scan(&id); err != nil || id != "processed" {
		t.Fatalf("status %q %v", id, err)
	}
	if n := len(w.rows(t)); n != 0 {
		t.Fatalf("%d rows for an event without a user", n)
	}
}

func TestNotify_PayloadHoldsNoPersonalDataAndNoUserId(t *testing.T) {
	w := newWorld(t)
	b := w.confirmed(t, w.p1, 17, 19)
	w.cancel(t, b, refund.Venue)
	w.drain(t)
	for _, r := range w.rows(t) {
		raw, _ := json.Marshal(r.Payload)
		for _, banned := range []string{"user_id", "organization_id", "email", "phone", "@", w.p1} {
			if strings.Contains(string(raw), banned) {
				t.Errorf("%s payload contains %q: %s", r.Kind, banned, raw)
			}
		}
	}
}

func TestNotify_ClosureCancellingTwoBookingsNotifiesBothPlayers(t *testing.T) {
	w := newWorld(t)
	w.confirmed(t, w.p1, 17, 18)
	w.confirmed(t, w.p2, 18, 19)
	w.drain(t)
	w.tx(t, func(tx pgx.Tx) error {
		_, err := payment.CloseCourtCancellingBookings(context.Background(), tx, occupancy.BlackoutInput{CourtID: w.f.Court.ID, ActorID: w.verifier, Reason: "rain",
			Start: testfixture.Day(3, 16), End: testfixture.Day(3, 20), Now: time.Now()})
		return err
	})
	w.drain(t)
	per := map[string]int{}
	for _, r := range w.rows(t) {
		if r.Kind == KindCancelledByVenue {
			per[r.User]++
		}
	}
	if per[w.p1] != 1 || per[w.p2] != 1 || len(per) != 2 {
		t.Fatalf("venue cancel notices per player: %v", per)
	}
}

func TestNotify_HandlerFailureLeavesTheEventToBeRetried(t *testing.T) {
	w := newWorld(t)
	// A user id that is not a user: the insert fails, so the event must not be marked processed.
	var seq int64
	w.tx(t, func(tx pgx.Tx) (err error) {
		_, err = outbox.Enqueue(context.Background(), tx, outbox.NewEvent{AggregateType: "booking", AggregateID: "c0000000-0000-4000-8000-000000000078", EventType: "booking.confirmed",
			Payload: json.RawMessage(`{"booking_id":"c0000000-0000-4000-8000-000000000078","user_id":"c0000000-0000-4000-8000-0000000000ff"}`)})
		return
	})
	w.drain(t)
	var status string
	if err := w.env.Owner.QueryRow(context.Background(), `SELECT status, seq FROM outbox_events WHERE aggregate_id = 'c0000000-0000-4000-8000-000000000078'`).Scan(&status, &seq); err != nil || status == "processed" {
		t.Fatalf("status %q %v", status, err)
	}
	if len(w.rows(t)) != 0 {
		t.Fatal("a failed handler left a row")
	}
}

// rejected submits a slip for a new booking of `user` and has staff reject it with a reason that must never be copied.
func (w *world) rejected(t *testing.T, user string, startH, endH int, reason string) (booking.Booking, payment.Intent) {
	t.Helper()
	w.n++
	now := time.Now()
	var b booking.Booking
	var in payment.Intent
	w.tx(t, func(tx pgx.Tx) (err error) {
		if b, err = booking.Create(context.Background(), tx, booking.CreateInput{UserID: user, CourtID: w.f.Court.ID, IdempotencyKey: "key-" + strings.Repeat("k", w.n),
			Start: testfixture.Day(3, startH), End: testfixture.Day(3, endH), Now: now}); err != nil {
			return
		}
		if in, err = payment.CreateIntent(context.Background(), tx, b.ID, now); err != nil {
			return
		}
		if _, err = payment.SubmitSlip(context.Background(), tx, payment.SlipInput{BookingID: b.ID, SlipRef: "slip", SlipSHA256: strings.Repeat(string(rune('a'+w.n)), 64), Now: now}); err != nil {
			return
		}
		return payment.RejectSlip(context.Background(), tx, in.ID, w.verifier, reason)
	})
	return b, in
}

func TestNotify_RejectedSlipMakesOneRowWithoutTheReason(t *testing.T) {
	w := newWorld(t)
	b, in := w.rejected(t, w.p1, 17, 19, "the name on the slip is Somchai")
	w.drain(t)
	rs := w.rows(t)
	if len(rs) != 1 || rs[0].Kind != KindSlipRejected || rs[0].User != w.p1 || rs[0].Booking != b.ID {
		t.Fatalf("rows: %+v", rs)
	}
	p := rs[0].Payload
	if len(p) != 5 || p["payment_id"] != in.ID || p["booking_id"] != b.ID || p["amount_minor"] != float64(in.AmountMinor) || p["currency"] != "THB" || p["hold_expires_at"] == nil {
		t.Errorf("payload: %v", p)
	}
	var text string
	if err := w.env.Owner.QueryRow(context.Background(), `SELECT payload::text FROM notifications`).Scan(&text); err != nil || strings.Contains(text, "Somchai") {
		t.Errorf("the staff's reason reached the notifications table: %s %v", text, err)
	}
}

func TestNotify_RejectedSlipRedeliveryMakesOneRow(t *testing.T) {
	w := newWorld(t)
	w.rejected(t, w.p1, 17, 19, "blurry")
	w.drain(t)
	if _, err := w.env.Owner.Exec(context.Background(), `DELETE FROM inbox_events; UPDATE outbox_events SET status = 'pending', available_at = now(), locked_until = NULL`); err != nil {
		t.Fatal(err)
	}
	w.drain(t)
	if n := len(w.rows(t)); n != 1 {
		t.Fatalf("%d rows after a redelivery", n)
	}
}

func TestNotify_ConfirmedAfterRejectedResubmissionMakesTwoRows(t *testing.T) {
	w := newWorld(t)
	b, _ := w.rejected(t, w.p1, 17, 19, "blurry")
	now := time.Now()
	w.tx(t, func(tx pgx.Tx) error {
		in, err := payment.CreateIntent(context.Background(), tx, b.ID, now)
		if err != nil {
			return err
		}
		if _, err = payment.SubmitSlip(context.Background(), tx, payment.SlipInput{BookingID: b.ID, SlipRef: "slip2", SlipSHA256: strings.Repeat("f", 64), Now: now}); err != nil {
			return err
		}
		r, err := payment.VerifySlip(context.Background(), tx, payment.VerifyInput{PaymentID: in.ID, VerifierID: w.verifier, ReceivedMinor: in.AmountMinor, Now: now})
		if err == nil && r.Outcome != "confirmed" {
			t.Fatalf("verify: %+v", r)
		}
		return err
	})
	w.drain(t)
	if k := kinds(w.rows(t)); k[KindSlipRejected] != 1 || k[KindConfirmed] != 1 || len(k) != 2 {
		t.Fatalf("kinds: %v", k)
	}
}

func TestNotify_RejectedEventWithExtraFieldsStoresOnlyTheAllowList(t *testing.T) {
	w := newWorld(t)
	raw, _ := json.Marshal(map[string]any{"booking_id": testfixture.ID(71), "user_id": w.p1, "payment_id": testfixture.ID(72), "amount_minor": 100, "currency": "THB",
		"hold_expires_at": "2030-01-01T00:00:00Z", "reason": "name Somchai", "slip_ref": "s3://x", "verified_by": w.verifier})
	w.tx(t, func(tx pgx.Tx) error {
		_, err := outbox.Enqueue(context.Background(), tx, outbox.NewEvent{AggregateType: "booking", AggregateID: testfixture.ID(71), EventType: "payment.rejected",
			Payload: raw, DedupeKey: "payment.rejected:extra"})
		return err
	})
	w.drain(t)
	rs := w.rows(t)
	if len(rs) != 1 || len(rs[0].Payload) != 5 {
		t.Fatalf("rows: %+v", rs)
	}
}
