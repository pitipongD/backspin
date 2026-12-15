package payment

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/refund"
	"backspin/backend/internal/testfixture"
)

// Slice 32: cancelling a booking queues an event for the notification consumer; confirm and reschedule events carry
// the player's user id.

type queued struct {
	Type    string
	Payload map[string]any
}

func eventsOf(t *testing.T, env *testdb.Env, bookingID string) []queued {
	t.Helper()
	rows, err := env.Owner.Query(context.Background(), `SELECT event_type, payload::text FROM outbox_events WHERE aggregate_id = $1 ORDER BY seq`, bookingID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []queued
	for rows.Next() {
		var q queued
		var raw string
		if err := rows.Scan(&q.Type, &raw); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(raw), &q.Payload); err != nil {
			t.Fatal(err)
		}
		out = append(out, q)
	}
	return out
}

func cancelledEvents(t *testing.T, env *testdb.Env, bookingID string) []queued {
	var out []queued
	for _, e := range eventsOf(t, env, bookingID) {
		if e.Type == "booking.cancelled" {
			out = append(out, e)
		}
	}
	return out
}

func TestCancelEvent_VenueCancelOfAConfirmedBookingQueuesOneEventWithTheRefund(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, in := confirmed(t, env, f, "k1")
	r, err := cancel(t, env, cancelIn(b, refund.Venue, time.Hour))
	if err != nil || r.RefundID == "" {
		t.Fatalf("%+v %v", r, err)
	}
	ev := cancelledEvents(t, env, b.ID)
	if len(ev) != 1 {
		t.Fatalf("%d cancel events", len(ev))
	}
	p := ev[0].Payload
	if p["booking_id"] != b.ID || p["user_id"] != user1 || p["court_id"] != f.Court.ID || p["initiator"] != "venue" || p["refund_id"] != r.RefundID ||
		p["refund_amount_minor"] != float64(in.AmountMinor) || p["starts_at"] == nil || p["ends_at"] == nil {
		t.Fatalf("payload: %v", p)
	}
}

func TestCancelEvent_CustomerAndHeldCancelsQueueTheirEventsWithTheInitiator(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	held := newBooking(t, env, f, "k1", user1, 17, 18, time.Now())
	if _, err := cancel(t, env, cancelIn(held, refund.Customer, 48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	ev := cancelledEvents(t, env, held.ID)
	if len(ev) != 1 || ev[0].Payload["initiator"] != "customer" || ev[0].Payload["refund_id"] != "" || ev[0].Payload["refund_amount_minor"] != float64(0) {
		t.Fatalf("held cancel: %+v", ev)
	}
	other := newBooking(t, env, f, "k2", user2, 19, 20, time.Now())
	if _, err := cancel(t, env, cancelIn(other, refund.Venue, 48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if ev = cancelledEvents(t, env, other.ID); len(ev) != 1 || ev[0].Payload["initiator"] != "venue" || ev[0].Payload["user_id"] != user2 {
		t.Fatalf("venue cancel of a held booking: %+v", ev)
	}
}

func TestCancelEvent_RepeatedCancelQueuesNoSecondEvent(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, _ := confirmed(t, env, f, "k1")
	for i := 0; i < 2; i++ {
		if _, err := cancel(t, env, cancelIn(b, refund.Venue, time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(cancelledEvents(t, env, b.ID)); n != 1 {
		t.Fatalf("%d cancel events after a repeat", n)
	}
}

func TestCancelEvent_AFailedCancelQueuesNothing(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, _ := confirmed(t, env, f, "k1") // no policy published: the cancel is refused
	if _, err := cancel(t, env, cancelIn(b, refund.Venue, time.Hour)); err == nil {
		t.Fatal("the cancel should have been refused")
	}
	if n := len(cancelledEvents(t, env, b.ID)); n != 0 {
		t.Fatalf("%d cancel events after a refused cancel", n)
	}
}

func TestEvents_ConfirmedAndRescheduledCarryTheUserId(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "k1", 3, 17, 19, slipA)
	if _, err := reschedule(t, env, move(b, f.Court.ID, 4, 17, 19)); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range eventsOf(t, env, b.ID) {
		if e.Type == "booking.confirmed" || e.Type == "booking.rescheduled" {
			seen[e.Type] = true
			if e.Payload["user_id"] != user1 {
				t.Errorf("%s payload lacks the user id: %v", e.Type, e.Payload)
			}
		}
	}
	if !seen["booking.confirmed"] || !seen["booking.rescheduled"] {
		t.Fatalf("events seen: %v", seen)
	}
	_ = booking.Confirmed
}
