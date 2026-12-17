package httpapi

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
	"testing"
	"time"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// Slice 34: the desk's two lists, a venue's bookings for one local day and its payment queue (read only).

type queueBooking struct {
	ID            string `json:"id"`
	CourtID       string `json:"court_id"`
	Status        string `json:"status"`
	StartsAt      string `json:"starts_at"`
	EndsAt        string `json:"ends_at"`
	PaymentStatus string `json:"payment_status"`
	Total         struct {
		AmountMinor int64  `json:"amount_minor"`
		Currency    string `json:"currency"`
	} `json:"total"`
}

func dayOf(offset int) string {
	return testfixture.Day(offset, 12).In(testfixture.BKK).Format("2006-01-02")
}

func (w *staffWorld) dayList(t *testing.T, venue, query, tok string) (int, []queueBooking, bool, []byte) {
	t.Helper()
	resp, body := do(t, w.h.app, http.MethodGet, "/api/v1/venues/"+venue+"/bookings"+query, bearer(tok))
	var out struct {
		Items     []queueBooking `json:"items"`
		Truncated bool           `json:"truncated"`
	}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &out); err != nil || out.Items == nil {
			t.Fatalf("list: %s %v", body, err)
		}
	}
	return resp.StatusCode, out.Items, out.Truncated, body
}

func queueIDs(items []queueBooking) []string {
	out := make([]string, len(items))
	for i, b := range items {
		out[i] = b.ID
	}
	return out
}

// moveBooking rewrites a booking's interval as the owner (the application role may not), with the guard triggers off
// for the one statement.
func (w *staffWorld) moveBooking(t *testing.T, id string, start, end time.Time) {
	t.Helper()
	ctx := context.Background()
	if _, err := w.h.env.Owner.Exec(ctx, `ALTER TABLE bookings DISABLE TRIGGER USER;
UPDATE bookings SET starts_at = '`+start.UTC().Format(time.RFC3339)+`', ends_at = '`+end.UTC().Format(time.RFC3339)+`' WHERE id = '`+id+`';
ALTER TABLE bookings ENABLE TRIGGER USER`); err != nil {
		t.Fatal(err)
	}
}

func TestStaffQueue_BookingsOfTheDayEarliestFirstWithPaymentStatus(t *testing.T) {
	w := newStaffWorld(t)
	early, _ := w.bookWithSlip(t, testdb.OrgA, w.cA1, "k-early-xxxxx", "bbbb1111", 9)
	code, items, truncated, body := w.dayList(t, w.vA1, "?date="+tomorrowDate(), w.finStaff)
	if code != http.StatusOK || truncated || len(items) != 2 || items[0].ID != early || items[1].ID != w.bA1 {
		t.Fatalf("list: %d %s", code, body)
	}
	for _, b := range items {
		if b.CourtID != w.cA1 || b.Status != "awaiting_payment" || b.PaymentStatus != "pending" || b.Total.AmountMinor <= 0 || b.Total.Currency != "THB" || b.StartsAt == "" || b.EndsAt == "" {
			t.Errorf("item: %+v", b)
		}
	}
	// the other venue of the organization has its own list
	if _, other, _, _ := w.dayList(t, w.vA2, "?date="+tomorrowDate(), w.owner); len(other) != 1 || other[0].ID != w.bA2 {
		t.Errorf("venue 2: %+v", other)
	}
	// another day is empty
	if _, none, _, _ := w.dayList(t, w.vA1, "?date="+dayOf(4), w.finStaff); len(none) != 0 {
		t.Errorf("another day: %+v", none)
	}
}

func TestStaffQueue_BookingsDayBoundaryIsTheVenuesLocalDay(t *testing.T) {
	w := newStaffWorld(t)
	late := w.bA1
	next, _ := w.bookWithSlip(t, testdb.OrgA, w.cA1, "k-next-xxxxxx", "bbbb2222", 9)
	// 23:30 local on the first day (16:30 UTC) and 00:30 local on the next (17:30 UTC the same UTC date)
	w.moveBooking(t, late, testfixture.Day(1, 23).Add(30*time.Minute), testfixture.Day(1, 23).Add(60*time.Minute))
	w.moveBooking(t, next, testfixture.Day(2, 0).Add(30*time.Minute), testfixture.Day(2, 1))
	_, first, _, _ := w.dayList(t, w.vA1, "?date="+dayOf(1), w.finStaff)
	_, second, _, _ := w.dayList(t, w.vA1, "?date="+dayOf(2), w.finStaff)
	if len(first) != 1 || first[0].ID != late || len(second) != 1 || second[0].ID != next {
		t.Fatalf("day 1 %v, day 2 %v", queueIDs(first), queueIDs(second))
	}
}

func TestStaffQueue_BookingsDateAndStatusAreValidated(t *testing.T) {
	w := newStaffWorld(t)
	for _, q := range []string{"", "?date=2026-13-01", "?date=tomorrow", "?date=2026-1-1"} {
		code, _, _, body := w.dayList(t, w.vA1, q, w.finStaff)
		wantError(t, "date "+q, code, body, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "date")
	}
	code, _, _, body := w.dayList(t, w.vA1, "?date="+tomorrowDate()+"&status=bogus", w.finStaff)
	wantError(t, "status", code, body, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "status")
	if _, items, _, _ := w.dayList(t, w.vA1, "?date="+tomorrowDate()+"&status=awaiting_payment", w.finStaff); len(items) != 1 {
		t.Errorf("awaiting_payment: %+v", items)
	}
	if _, items, _, _ := w.dayList(t, w.vA1, "?date="+tomorrowDate()+"&status=cancelled", w.finStaff); len(items) != 0 {
		t.Errorf("cancelled: %+v", items)
	}
}

func TestStaffQueue_BookingsGuards(t *testing.T) {
	w := newStaffWorld(t)
	q := "?date=" + tomorrowDate()
	for name, tok := range map[string]string{"owner": w.owner, "manager": w.mgr1, "fin": w.finStaff, "desk (bookings.view)": w.deskStaff} {
		if code, _, _, body := w.dayList(t, w.vA1, q, tok); code != http.StatusOK {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	before := w.denials(t)
	// someone with no membership cannot see the venue at all: the plain 404, with an event
	if code, _, _, body := w.dayList(t, w.vA1, q, w.noGrant); code != http.StatusNotFound {
		t.Errorf("no membership: %d %s", code, body)
	}
	if code, _, _, _ := w.dayList(t, w.vA2, q, w.mgr1); code != http.StatusForbidden {
		t.Errorf("a manager of the other venue: %d", code)
	}
	if w.denials(t)-before != 2 {
		t.Errorf("denial events %d, want 2", w.denials(t)-before)
	}
	// another organization's venue and an unknown id answer alike
	c1, _, _, b1 := w.dayList(t, w.vB, q, w.owner)
	c2, _, _, b2 := w.dayList(t, testfixture.ID(9999), q, w.owner)
	if c1 != http.StatusNotFound || c2 != http.StatusNotFound || stable(t, b1) != stable(t, b2) {
		t.Errorf("hidden venue: %d %s / unknown: %d %s", c1, b1, c2, b2)
	}
	if resp, _ := do(t, w.h.app, http.MethodGet, "/api/v1/venues/"+w.vA1+"/bookings"+q, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no token: %d", resp.StatusCode)
	}
}

func TestStaffQueue_BookingsHoldNoPersonalOrInternalFields(t *testing.T) {
	w := newStaffWorld(t)
	_, _, _, body := w.dayList(t, w.vA1, "?date="+tomorrowDate(), w.finStaff)
	for _, banned := range []string{"user_id", "organization_id", "email", "phone", "idempotency", w.customer} {
		if strings.Contains(strings.ToLower(string(body)), strings.ToLower(banned)) {
			t.Errorf("the list contains %q: %s", banned, body)
		}
	}
}

func TestStaffQueue_BookingsTruncationIsFlagged(t *testing.T) {
	w := newStaffWorld(t)
	w.bookWithSlip(t, testdb.OrgA, w.cA1, "k-trunc-xxxxx", "bbbb3333", 9)
	if _, items, truncated, _ := w.dayList(t, w.vA1, "?date="+tomorrowDate(), w.finStaff); len(items) != 2 || truncated {
		t.Fatalf("with the real limit: %d items, truncated %v", len(items), truncated)
	}
	old := maxDayBookings
	maxDayBookings = 1
	t.Cleanup(func() { maxDayBookings = old })
	if _, items, truncated, _ := w.dayList(t, w.vA1, "?date="+tomorrowDate(), w.finStaff); len(items) != 1 || !truncated {
		t.Fatalf("with a limit of 1: %d items, truncated %v", len(items), truncated)
	}
}

func TestStaffQueue_ABookingWithoutAnIntentShowsNone(t *testing.T) {
	w := newStaffWorld(t)
	var id string
	err := w.h.env.App.WithTenantTx(context.Background(), w.h.tenant(testdb.OrgA), func(tx pgx.Tx) error {
		b, err := booking.Create(context.Background(), tx, booking.CreateInput{UserID: w.customer, CourtID: w.cA1, IdempotencyKey: "k-none-xxxxxx",
			Start: testfixture.Tomorrow(12), End: testfixture.Tomorrow(13), Now: w.h.opts.Now()})
		id = b.ID
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	_, items, _, body := w.dayList(t, w.vA1, "?date="+tomorrowDate()+"&status=held", w.finStaff)
	if len(items) != 1 || items[0].ID != id || items[0].PaymentStatus != "none" {
		t.Fatalf("held booking: %s", body)
	}
}

type queuePayment struct {
	PaymentID string `json:"payment_id"`
	BookingID string `json:"booking_id"`
	Status    string `json:"status"`
	Submitted string `json:"submitted_at"`
	Rejection string `json:"rejection_reason"`
	Amount    struct {
		AmountMinor int64  `json:"amount_minor"`
		Currency    string `json:"currency"`
	} `json:"amount"`
}

func (w *staffWorld) paymentQueue(t *testing.T, venue, query, tok string) (int, []queuePayment, bool, []byte) {
	t.Helper()
	resp, body := do(t, w.h.app, http.MethodGet, "/api/v1/venues/"+venue+"/payments"+query, bearer(tok))
	var out struct {
		Items     []queuePayment `json:"items"`
		Truncated bool           `json:"truncated"`
	}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &out); err != nil || out.Items == nil {
			t.Fatalf("queue: %s %v", body, err)
		}
	}
	return resp.StatusCode, out.Items, out.Truncated, body
}

func queuePaymentIDs(items []queuePayment) []string {
	out := make([]string, len(items))
	for i, p := range items {
		out[i] = p.PaymentID
	}
	return out
}

// submittedAt sets the submission time of a payment as the owner (the intent's guard trigger is off for the statement).
func (w *staffWorld) submittedAt(t *testing.T, paymentID string, at time.Time) {
	t.Helper()
	if _, err := w.h.env.Owner.Exec(context.Background(), `ALTER TABLE payment_intents DISABLE TRIGGER USER;
UPDATE payment_intents SET submitted_at = '`+at.UTC().Format(time.RFC3339)+`' WHERE id = '`+paymentID+`';
ALTER TABLE payment_intents ENABLE TRIGGER USER`); err != nil {
		t.Fatal(err)
	}
}

func TestStaffQueue_PaymentsPendingQueueOldestFirst(t *testing.T) {
	w := newStaffWorld(t)
	_, p2 := w.bookWithSlip(t, testdb.OrgA, w.cA1, "k-q2-xxxxxxxx", "cccc1111", 9)
	_, p3 := w.bookWithSlip(t, testdb.OrgA, w.cA1, "k-q3-xxxxxxxx", "cccc2222", 13)
	now := w.h.opts.Now()
	w.submittedAt(t, p3, now.Add(-3*time.Hour))
	w.submittedAt(t, w.pA1, now.Add(-2*time.Hour))
	w.submittedAt(t, p2, now.Add(-1*time.Hour))
	// an intent that never got a slip is not in the queue
	err := w.h.env.App.WithTenantTx(context.Background(), w.h.tenant(testdb.OrgA), func(tx pgx.Tx) error {
		b, err := booking.Create(context.Background(), tx, booking.CreateInput{UserID: w.customer, CourtID: w.cA1, IdempotencyKey: "k-q4-xxxxxxxx",
			Start: testfixture.Tomorrow(16), End: testfixture.Tomorrow(17), Now: now})
		if err != nil {
			return err
		}
		_, err = payment.CreateIntent(context.Background(), tx, b.ID, now)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	code, items, truncated, body := w.paymentQueue(t, w.vA1, "", w.finStaff)
	got := queuePaymentIDs(items)
	if code != http.StatusOK || truncated || len(got) != 3 || got[0] != p3 || got[1] != w.pA1 || got[2] != p2 {
		t.Fatalf("queue: %d %s", code, body)
	}
	for _, p := range items {
		if p.Status != "pending" || p.Amount.AmountMinor <= 0 || p.Amount.Currency != "THB" || p.Submitted == "" || p.Rejection != "" {
			t.Errorf("item: %+v", p)
		}
	}
	if _, other, _, _ := w.paymentQueue(t, w.vA2, "", w.owner); len(other) != 1 || other[0].PaymentID != w.pA2 {
		t.Errorf("the other venue's queue: %+v", other)
	}
}

func TestStaffQueue_PaymentsDecidedOnesMoveToTheirOwnStatus(t *testing.T) {
	w := newStaffWorld(t)
	_, p2 := w.bookWithSlip(t, testdb.OrgA, w.cA1, "k-q5-xxxxxxxx", "cccc3333", 9)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	if resp, body := postKey(t, w, "/api/v1/payments/"+p2+"/reject", map[string]string{"reason": "blurry slip"}, w.finStaff, "q-reject-0001"); resp.StatusCode != http.StatusOK {
		t.Fatalf("reject: %d %s", resp.StatusCode, body)
	}
	if _, pending, _, _ := w.paymentQueue(t, w.vA1, "", w.finStaff); len(pending) != 0 {
		t.Errorf("decided intents still pending: %+v", pending)
	}
	if _, done, _, body := w.paymentQueue(t, w.vA1, "?status=succeeded", w.finStaff); len(done) != 1 || done[0].PaymentID != w.pA1 || done[0].Rejection != "" {
		t.Errorf("succeeded: %s", body)
	}
	if _, failed, _, body := w.paymentQueue(t, w.vA1, "?status=failed", w.finStaff); len(failed) != 1 || failed[0].PaymentID != p2 || failed[0].Rejection != "blurry slip" {
		t.Errorf("failed: %s", body)
	}
	code, _, _, body := w.paymentQueue(t, w.vA1, "?status=bogus", w.finStaff)
	wantError(t, "status", code, body, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "status")
}

func TestStaffQueue_PaymentsFieldsAndGuards(t *testing.T) {
	w := newStaffWorld(t)
	_, _, _, body := w.paymentQueue(t, w.vA1, "", w.finStaff)
	for _, banned := range []string{"slip_sha256", "slip_ref", "verified_by", "user_id", "organization_id", "email", "phone", strings.Repeat("aaaa1111", 8), w.customer} {
		if strings.Contains(strings.ToLower(string(body)), strings.ToLower(banned)) {
			t.Errorf("the queue contains %q: %s", banned, body)
		}
	}
	for name, tok := range map[string]string{"owner": w.owner, "manager": w.mgr1, "fin (bookings.manage)": w.finStaff} {
		if code, _, _, b := w.paymentQueue(t, w.vA1, "", tok); code != http.StatusOK {
			t.Errorf("%s: %d %s", name, code, b)
		}
	}
	before := w.denials(t)
	if code, _, _, b := w.paymentQueue(t, w.vA1, "", w.deskStaff); code != http.StatusForbidden {
		t.Errorf("desk (bookings.view only): %d %s", code, b)
	}
	if w.denials(t)-before != 1 {
		t.Errorf("denial events %d, want 1", w.denials(t)-before)
	}
	c1, _, _, b1 := w.paymentQueue(t, w.vB, "", w.owner)
	c2, _, _, b2 := w.paymentQueue(t, testfixture.ID(9999), "", w.owner)
	if c1 != http.StatusNotFound || c2 != http.StatusNotFound || stable(t, b1) != stable(t, b2) {
		t.Errorf("hidden venue: %d %s / unknown: %d %s", c1, b1, c2, b2)
	}
	if resp, _ := do(t, w.h.app, http.MethodGet, "/api/v1/venues/"+w.vA1+"/payments", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no token: %d", resp.StatusCode)
	}
}

func TestStaffQueue_PaymentsTruncationIsFlagged(t *testing.T) {
	w := newStaffWorld(t)
	w.bookWithSlip(t, testdb.OrgA, w.cA1, "k-q6-xxxxxxxx", "cccc4444", 9)
	if _, items, truncated, _ := w.paymentQueue(t, w.vA1, "", w.finStaff); len(items) != 2 || truncated {
		t.Fatalf("with the real limit: %d items, truncated %v", len(items), truncated)
	}
	old := maxPaymentQueue
	maxPaymentQueue = 1
	t.Cleanup(func() { maxPaymentQueue = old })
	if _, items, truncated, _ := w.paymentQueue(t, w.vA1, "", w.finStaff); len(items) != 1 || !truncated {
		t.Fatalf("with a limit of 1: %d items, truncated %v", len(items), truncated)
	}
}
