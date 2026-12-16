package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Slice 21: POST /api/v1/bookings/:id/cancel for the player who owns the booking.

type cancelBody struct {
	BookingStatus string `json:"booking_status"`
	RefundID      string `json:"refund_id"`
	Refund        *struct {
		Amount struct {
			AmountMinor int64  `json:"amount_minor"`
			Currency    string `json:"currency"`
		} `json:"amount"`
		Percent     int    `json:"percent"`
		Tier        string `json:"tier"`
		Explanation string `json:"explanation"`
	} `json:"refund"`
}

func (w *staffWorld) cancelPath(id string) string { return "/api/v1/bookings/" + id + "/cancel" }

func (w *staffWorld) startOf(t *testing.T, bookingID string) time.Time {
	t.Helper()
	var s time.Time
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT starts_at FROM bookings WHERE id = $1`, bookingID).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (w *writerWorld) refundRows(t *testing.T, bookingID string) (n int) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM refunds WHERE booking_id = $1`, bookingID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (w *staffWorld) cancel(t *testing.T, tok, id, key string, body any) (int, []byte) {
	t.Helper()
	return w.postP(t, w.cancelPath(id), body, tok, key)
}

var reasonBody = map[string]string{"reason": "cannot play"}

func TestPlayerCancel_NeedsASignedInUserAndAKey(t *testing.T) {
	w := newWriterWorld(t)
	resp, _ := post(t, w.h.app, w.cancelPath(w.bA1), reasonBody, map[string]string{"Idempotency-Key": "key-00000001"})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("without a token: %d", resp.StatusCode)
	}
	for _, key := range []string{"", "short", strings.Repeat("k", 129)} {
		if code, body := w.cancel(t, w.customerTok, w.bA1, key, reasonBody); code != http.StatusBadRequest {
			t.Errorf("key %q: %d %s", key, code, body)
		}
	}
	if got := w.bookingStatus(t, w.bA1); got != "awaiting_payment" {
		t.Fatalf("a refused request changed the booking: %s", got)
	}
}

func TestPlayerCancel_AHeldBookingIsReleased(t *testing.T) {
	w := newWriterWorld(t)
	h := w.hold(t, w.newTok, "cancel-hold-001", 6)
	code, body := w.cancel(t, w.newTok, h.Booking.ID, "cancel-key-0001", reasonBody)
	var out cancelBody
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil || out.BookingStatus != "cancelled" || out.RefundID != "" || out.Refund != nil {
		t.Fatalf("%d %s %v", code, body, err)
	}
	if got := w.bookingStatus(t, h.Booking.ID); got != "cancelled" {
		t.Fatalf("booking is %s", got)
	}
	for _, f := range []string{w.newID, "organization_id", "user_id"} {
		if strings.Contains(strings.ToLower(string(body)), strings.ToLower(f)) {
			t.Errorf("the answer contains %q", f)
		}
	}
	// the released slot can be held again
	w.hold(t, w.otherTok, "cancel-hold-002", 6)
}

func TestPlayerCancel_AConfirmedBookingGetsTheRefundOfItsPolicy(t *testing.T) {
	w := newWriterWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	tok := w.at(t, w.startOf(t, w.bA1).Add(-48*time.Hour), "customer@example.com")
	amount, cur := w.paymentAmount(t, w.pA1)
	code, body := w.cancel(t, tok, w.bA1, "cancel-key-0002", reasonBody)
	var out cancelBody
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil || out.BookingStatus != "cancelled" || out.RefundID == "" || out.Refund == nil {
		t.Fatalf("%d %s %v", code, body, err)
	}
	if out.Refund.Percent != 100 || out.Refund.Amount.AmountMinor != amount || out.Refund.Amount.Currency != cur || out.Refund.Tier == "" || out.Refund.Explanation == "" {
		t.Fatalf("%+v", out.Refund)
	}
	var status, initiator, requester string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT status, initiator, requested_by::text FROM refunds WHERE id = $1`, out.RefundID).Scan(&status, &initiator, &requester); err != nil {
		t.Fatal(err)
	}
	if status != "requested" || initiator != "customer" || requester != w.customer {
		t.Fatalf("refund row: %s %s %s", status, initiator, requester)
	}
	for _, f := range []string{w.customer, "organization_id", "user_id", "requested_by"} {
		if strings.Contains(strings.ToLower(string(body)), strings.ToLower(f)) {
			t.Errorf("the answer contains %q", f)
		}
	}
}

func TestPlayerCancel_AZeroRefundHasNoRefundIdButShowsTheCalculation(t *testing.T) {
	w := newWriterWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	tok := w.at(t, w.startOf(t, w.bA1).Add(-time.Hour), "customer@example.com")
	code, body := w.cancel(t, tok, w.bA1, "cancel-key-0003", reasonBody)
	var out cancelBody
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil || out.RefundID != "" || out.Refund == nil || out.Refund.Amount.AmountMinor != 0 || out.Refund.Percent != 0 {
		t.Fatalf("%d %s %v", code, body, err)
	}
	if n := w.refundRows(t, w.bA1); n != 0 {
		t.Fatalf("%d refund rows", n)
	}
}

func TestPlayerCancel_BodyIsStrictAndValidated(t *testing.T) {
	w := newWriterWorld(t)
	for name, c := range map[string]struct {
		body any
		want int
	}{
		"amount":             {map[string]any{"reason": "x", "amount": 1}, http.StatusBadRequest},
		"initiator":          {map[string]any{"reason": "x", "initiator": "venue"}, http.StatusBadRequest},
		"user id":            {map[string]any{"reason": "x", "user_id": w.customer}, http.StatusBadRequest},
		"trailing data":      {`{"reason":"x"} {}`, http.StatusBadRequest},
		"no reason":          {map[string]any{}, http.StatusUnprocessableEntity},
		"blank reason":       {map[string]string{"reason": "   "}, http.StatusUnprocessableEntity},
		"too long":           {map[string]string{"reason": strings.Repeat("x", 501)}, http.StatusUnprocessableEntity},
		"reason is a number": {map[string]any{"reason": 5}, http.StatusBadRequest},
	} {
		if code, body := w.cancel(t, w.customerTok, w.bA1, "cancel-key-0004", c.body); code != c.want {
			t.Errorf("%s: %d %s, want %d", name, code, body, c.want)
		}
	}
	if got := w.bookingStatus(t, w.bA1); got != "awaiting_payment" {
		t.Fatalf("a refused request changed the booking: %s", got)
	}
}

// Review focus 1: somebody else's booking and an unknown one get the same 404 (venue staff with the function are served
// as the venue since slice 23, see staff_cancel_integration_test.go).
func TestPlayerCancel_OnlyTheOwnBookingCanBeCancelled(t *testing.T) {
	w := newWriterWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	before, audits := w.denials(t), w.auditCount(t, "booking.cancel", w.bA1)
	var first string
	for label, c := range map[string]struct{ tok, id string }{
		"other player":  {w.otherTok, w.bA1},
		"unknown":       {w.otherTok, "00000000-0000-4000-8000-000000000009"},
		"malformed":     {w.otherTok, "not-a-uuid"},
		"another venue": {w.otherTok, w.bB},
	} {
		code, body := w.cancel(t, c.tok, c.id, "own-key-00001", reasonBody)
		if code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", label, code, body)
		}
		if s := stable(t, body); first == "" {
			first = s
		} else if s != first {
			t.Fatalf("%s: the 404 body differs", label)
		}
	}
	if w.denials(t) != before || w.auditCount(t, "booking.cancel", w.bA1) != audits {
		t.Fatal("probing for bookings must not write audit or denial events")
	}
	if got := w.bookingStatus(t, w.bA1); got != "confirmed" || w.refundRows(t, w.bA1) != 0 {
		t.Fatalf("the customer's booking is %s", got)
	}
}

func TestPlayerCancel_AfterTheStartIs409ButARepeatKeepsItsAnswer(t *testing.T) {
	w := newWriterWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	w.confirm(t, w.pA2, w.userID(t, "owner@example.com"))
	// not yet cancelled and started: refused, nothing changes
	tok := w.at(t, w.startOf(t, w.bA2).Add(time.Minute), "customer@example.com")
	if code, body := w.cancel(t, tok, w.bA2, "late-key-00001", reasonBody); code != http.StatusConflict {
		t.Fatalf("after the start: %d %s", code, body)
	}
	if got := w.bookingStatus(t, w.bA2); got != "confirmed" || w.refundRows(t, w.bA2) != 0 {
		t.Fatalf("booking is %s", got)
	}
	// cancelled in time, repeated after the start: the first answer's ids, status 200
	tok = w.at(t, w.startOf(t, w.bA1).Add(-48*time.Hour), "customer@example.com")
	code, body := w.cancel(t, tok, w.bA1, "late-key-00002", reasonBody)
	var first, again cancelBody
	if err := json.Unmarshal(body, &first); code != http.StatusOK || err != nil || first.RefundID == "" {
		t.Fatalf("%d %s", code, body)
	}
	tok = w.at(t, w.startOf(t, w.bA1).Add(time.Hour), "customer@example.com")
	code, body = w.cancel(t, tok, w.bA1, "late-key-00002", reasonBody)
	// Since slice 33 the repeat of the same request is the first answer itself, refund breakdown included.
	if err := json.Unmarshal(body, &again); code != http.StatusOK || err != nil || again.RefundID != first.RefundID || again.BookingStatus != "cancelled" || again.Refund == nil {
		t.Fatalf("repeat: %d %s", code, body)
	}
	// Another request for the same booking (new key) after the start keeps the service's own answer: no breakdown.
	code, body = w.cancel(t, tok, w.bA1, "late-key-00003", reasonBody)
	var other cancelBody
	if err := json.Unmarshal(body, &other); code != http.StatusOK || err != nil || other.RefundID != first.RefundID || other.Refund != nil {
		t.Fatalf("new key: %d %s", code, body)
	}
	if n := w.refundRows(t, w.bA1); n != 1 {
		t.Fatalf("%d refund rows", n)
	}
}
