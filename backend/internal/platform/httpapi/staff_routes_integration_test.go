package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"backspin/backend/internal/testfixture"
)

func tomorrowDate() string { return testfixture.Tomorrow(12).In(testfixture.BKK).Format("2006-01-02") }

func TestAvailability_OwnerManagerAndGrantedStaffSeeTheGrid(t *testing.T) {
	w := newStaffWorld(t)
	for name, tok := range map[string]string{"owner": w.owner, "manager": w.mgr1, "fin staff": w.finStaff, "desk staff": w.deskStaff} {
		resp, body := do(t, w.h.app, http.MethodGet, "/api/v1/courts/"+w.cA1+"/availability?date="+tomorrowDate(), bearer(tok))
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", name, resp.StatusCode, body)
		}
		var g struct {
			CourtID string `json:"court_id"`
			VenueID string `json:"venue_id"`
			Slots   []struct {
				Available bool   `json:"available"`
				Reason    string `json:"reason"`
			} `json:"slots"`
		}
		if err := json.Unmarshal(body, &g); err != nil || g.CourtID != w.cA1 || g.VenueID != w.vA1 || len(g.Slots) == 0 {
			t.Fatalf("%s: %s %v", name, body, err)
		}
		occupied := 0
		for _, s := range g.Slots {
			if !s.Available && s.Reason == "occupied" {
				occupied++
			}
		}
		if occupied != 2 { // the 17:00-19:00 booking
			t.Fatalf("%s: %d occupied slots, want 2", name, occupied)
		}
	}
}

// Slice 19: availability is public data for a published court, so staff without bookings.view get the player view
// (no booking identity) and no refusal; the refusal remains for a court that is not public (see the player tests).
func TestAvailability_StaffWithoutBookingsViewGetsThePlayerView(t *testing.T) {
	w := newStaffWorld(t)
	before := w.denials(t)
	resp, body := do(t, w.h.app, http.MethodGet, "/api/v1/courts/"+w.cA2+"/availability?date="+tomorrowDate(), bearer(w.mgr1))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	if w.denials(t) != before {
		t.Fatal("public data must not write a refusal")
	}
}

func TestReport_NeedsReportsView(t *testing.T) {
	w := newStaffWorld(t)
	path := "/api/v1/venues/" + w.vA1 + "/reports/daily?date=" + tomorrowDate()
	for name, tok := range map[string]string{"owner": w.owner, "manager": w.mgr1, "fin staff": w.finStaff} {
		resp, body := do(t, w.h.app, http.MethodGet, path, bearer(tok))
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", name, resp.StatusCode, body)
		}
		var r struct {
			VenueID  string `json:"venue_id"`
			Bookings struct {
				ByStatus map[string]int `json:"by_status"`
			} `json:"bookings"`
		}
		if err := json.Unmarshal(body, &r); err != nil || r.VenueID != w.vA1 || r.Bookings.ByStatus["awaiting_payment"] != 1 {
			t.Fatalf("%s: %s %v", name, body, err)
		}
	}
	if resp, _ := do(t, w.h.app, http.MethodGet, path, bearer(w.deskStaff)); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("desk staff without reports.view got %d", resp.StatusCode)
	}
}

func TestReport_OtherOrganizationsVenueIs404(t *testing.T) {
	w := newStaffWorld(t)
	resp, body := do(t, w.h.app, http.MethodGet, "/api/v1/venues/"+w.vB+"/reports/daily?date="+tomorrowDate(), bearer(w.owner))
	_, unknown := do(t, w.h.app, http.MethodGet, "/api/v1/venues/00000000-0000-4000-8000-000000000009/reports/daily?date="+tomorrowDate(), bearer(w.owner))
	if resp.StatusCode != http.StatusNotFound || stable(t, body) != stable(t, unknown) {
		t.Fatalf("%d %s | %s", resp.StatusCode, body, unknown)
	}
}

// Review focus 4.
func TestReads_BadDateIs422(t *testing.T) {
	w := newStaffWorld(t)
	for _, path := range []string{"/api/v1/courts/" + w.cA1 + "/availability", "/api/v1/venues/" + w.vA1 + "/reports/daily"} {
		for _, d := range []string{"", "2026-13-01", "2026-02-30", "tomorrow", "2026-1-5", url.QueryEscape("2026-12-31 ")} {
			q := path
			if d != "" {
				q += "?date=" + d
			}
			resp, body := do(t, w.h.app, http.MethodGet, q, bearer(w.owner))
			if resp.StatusCode != http.StatusUnprocessableEntity {
				t.Fatalf("%s date=%q: got %d %s", path, d, resp.StatusCode, body)
			}
			if e := decodeError(t, body); len(e.FieldErrors) != 1 || e.FieldErrors[0].Field != "date" {
				t.Fatalf("%s date=%q: %s", path, d, body)
			}
		}
	}
}

// ---- write routes ----

func postKey(t *testing.T, w *staffWorld, path string, body any, tok, key string) (*http.Response, []byte) {
	t.Helper()
	hdr := bearer(tok)
	if key != "" {
		hdr["Idempotency-Key"] = key
	}
	return post(t, w.h.app, path, body, hdr)
}

const k1, k2, k3 = "key-00000001", "key-00000002", "key-00000003"

func (w *staffWorld) paymentAmount(t *testing.T, id string) (int64, string) {
	t.Helper()
	var a int64
	var c string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT amount_minor, currency FROM payment_intents WHERE id = $1`, id).Scan(&a, &c); err != nil {
		t.Fatal(err)
	}
	return a, c
}

func (w *staffWorld) auditCount(t *testing.T, action, target string) int {
	t.Helper()
	var n int
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE action = $1 AND target_id = $2`, action, target).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (w *staffWorld) userID(t *testing.T, email string) string {
	t.Helper()
	var id string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT id::text FROM users WHERE email_normalized = $1`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func recv(amount int64, cur string) map[string]any {
	return map[string]any{"received": map[string]any{"amount_minor": amount, "currency": cur}}
}

func TestVerify_ConfirmsABookingAndAuditsTheUser(t *testing.T) {
	w := newStaffWorld(t)
	amt, cur := w.paymentAmount(t, w.pA1)
	resp, body := postKey(t, w, "/api/v1/payments/"+w.pA1+"/verify", recv(amt, cur), w.finStaff, k1)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	var out struct {
		Outcome       string `json:"outcome"`
		BookingStatus string `json:"booking_status"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Outcome != "confirmed" || out.BookingStatus != "confirmed" {
		t.Fatalf("%s %v", body, err)
	}
	if got := w.bookingStatus(t, w.bA1); got != "confirmed" {
		t.Fatalf("booking is %s", got)
	}
	var actor, corr string
	if err := w.h.env.Owner.QueryRow(context.Background(),
		`SELECT actor_id::text, correlation_id FROM audit_events WHERE action = 'slip.verify' AND target_id = $1`, w.pA1).Scan(&actor, &corr); err != nil {
		t.Fatal(err)
	}
	if actor != w.userID(t, "fin@example.com") || corr == "" || corr != resp.Header.Get(CorrelationHeader) {
		t.Fatalf("audit actor %q correlation %q (header %q)", actor, corr, resp.Header.Get(CorrelationHeader))
	}
}

// Review focus 5.
func TestVerify_WrongCurrencyOrAmountShapeIsRejected(t *testing.T) {
	w := newStaffWorld(t)
	amt, cur := w.paymentAmount(t, w.pA1)
	path := "/api/v1/payments/" + w.pA1 + "/verify"
	for name, tc := range map[string]struct {
		body any
		want int
	}{
		"other currency": {recv(amt, "USD"), http.StatusUnprocessableEntity},
		"zero":           {recv(0, cur), http.StatusUnprocessableEntity},
		"negative":       {recv(-amt, cur), http.StatusUnprocessableEntity},
		"string amount":  {`{"received":{"amount_minor":"` + "60000" + `","currency":"THB"}}`, http.StatusBadRequest},
		"no received":    {`{}`, http.StatusUnprocessableEntity},
		"extra field":    {`{"received":{"amount_minor":1,"currency":"THB"},"verifier":"x"}`, http.StatusBadRequest},
	} {
		resp, body := postKey(t, w, path, tc.body, w.finStaff, k1)
		if resp.StatusCode != tc.want {
			t.Fatalf("%s: got %d %s", name, resp.StatusCode, body)
		}
		if got := w.bookingStatus(t, w.bA1); got != "awaiting_payment" {
			t.Fatalf("%s: booking changed to %s", name, got)
		}
	}
}

// Review focus 2.
func TestVerifyRejectAndNoShowNeedBookingsManage(t *testing.T) {
	w := newStaffWorld(t)
	amt, cur := w.paymentAmount(t, w.pA1)
	before := w.denials(t)
	for name, c := range map[string]struct {
		path string
		body any
	}{
		"verify":  {"/api/v1/payments/" + w.pA1 + "/verify", recv(amt, cur)},
		"reject":  {"/api/v1/payments/" + w.pA1 + "/reject", map[string]string{"reason": "blurry slip"}},
		"no-show": {"/api/v1/bookings/" + w.bA1 + "/no-show", map[string]string{"reason": "did not come"}},
	} {
		if resp, body := postKey(t, w, c.path, c.body, w.deskStaff, k1); resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s: got %d %s", name, resp.StatusCode, body)
		}
	}
	if got := w.denials(t); got != before+3 {
		t.Fatalf("%d denial events, want %d", got, before+3)
	}
	if got := w.bookingStatus(t, w.bA1); got != "awaiting_payment" {
		t.Fatalf("booking changed to %s", got)
	}
}

func TestCheckInAndCompleteNeedCheckin(t *testing.T) {
	w := newStaffWorld(t)
	for _, p := range []string{"check-in", "complete"} {
		if resp, body := postKey(t, w, "/api/v1/bookings/"+w.bA1+"/"+p, map[string]string{}, w.finStaff, k1); resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s: got %d %s", p, resp.StatusCode, body)
		}
	}
}

func TestRejectSlip_FailsTheIntentAndKeepsTheBookingAwaiting(t *testing.T) {
	w := newStaffWorld(t)
	path := "/api/v1/payments/" + w.pA1 + "/reject"
	resp, body := postKey(t, w, path, map[string]string{"reason": "slip is for another day"}, w.finStaff, k1)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"status":"failed"`) {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	if got := w.bookingStatus(t, w.bA1); got != "awaiting_payment" {
		t.Fatalf("booking is %s", got)
	}
	if w.auditCount(t, "slip.reject", w.pA1) != 1 {
		t.Fatal("one slip.reject event expected")
	}
	if resp, _ := postKey(t, w, path, map[string]string{"reason": " "}, w.finStaff, k2); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("a blank reason got %d", resp.StatusCode)
	}
}

// Review focus 3.
func TestRepeatedVerifyAddsNothing(t *testing.T) {
	w := newStaffWorld(t)
	amt, cur := w.paymentAmount(t, w.pA1)
	path := "/api/v1/payments/" + w.pA1 + "/verify"
	postKey(t, w, path, recv(amt, cur), w.finStaff, k1)
	var entries1 int
	q := `SELECT count(*) FROM ledger_entries`
	_ = w.h.env.Owner.QueryRow(context.Background(), q).Scan(&entries1)
	resp, body := postKey(t, w, path, recv(amt, cur), w.finStaff, k2)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "already_verified") {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	var entries2 int
	_ = w.h.env.Owner.QueryRow(context.Background(), q).Scan(&entries2)
	if entries1 != entries2 || w.auditCount(t, "slip.verify", w.pA1) != 1 {
		t.Fatalf("ledger %d -> %d, verify events %d", entries1, entries2, w.auditCount(t, "slip.verify", w.pA1))
	}
}

func (w *staffWorld) at(t *testing.T, when time.Time, email string) string {
	t.Helper()
	w.h.setNow(when)
	return w.h.signIn(t, email).Access
}

func TestLifecycleRoutes_CheckInCompleteAndNoShow(t *testing.T) {
	w := newStaffWorld(t)
	desk := w.userID(t, "owner@example.com")
	w.confirm(t, w.pA1, desk)
	w.confirm(t, w.pA2, desk)
	var start, end time.Time
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT starts_at, ends_at FROM bookings WHERE id = $1`, w.bA1).Scan(&start, &end); err != nil {
		t.Fatal(err)
	}
	status := func(body []byte) (string, bool) {
		var o struct {
			Booking struct {
				Status string `json:"status"`
			} `json:"booking"`
			Changed bool `json:"changed"`
		}
		_ = json.Unmarshal(body, &o)
		return o.Booking.Status, o.Changed
	}
	// too early: 409, nothing changes
	tok := w.at(t, start.Add(-2*time.Hour), "desk@example.com")
	if resp, body := postKey(t, w, "/api/v1/bookings/"+w.bA1+"/check-in", map[string]string{}, tok, k1); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("early check-in: %d %s", resp.StatusCode, body)
	}
	// inside the window
	tok = w.at(t, start, "desk@example.com")
	// (Since slice 33 a key is one request: every request below that is not a retry has its own key.)
	resp, body := postKey(t, w, "/api/v1/bookings/"+w.bA1+"/check-in", map[string]string{}, tok, k1)
	if s, ch := status(body); resp.StatusCode != http.StatusOK || s != "checked_in" || !ch {
		t.Fatalf("check-in: %d %s", resp.StatusCode, body)
	}
	resp, body = postKey(t, w, "/api/v1/bookings/"+w.bA1+"/check-in", map[string]string{}, tok, k2)
	if s, ch := status(body); resp.StatusCode != http.StatusOK || s != "checked_in" || ch {
		t.Fatalf("repeated check-in: %d %s", resp.StatusCode, body)
	}
	if w.auditCount(t, "booking.check_in", w.bA1) != 1 {
		t.Fatal("a repeat must not write a second event")
	}
	// complete only after the interval ended
	if resp, _ := postKey(t, w, "/api/v1/bookings/"+w.bA1+"/complete", map[string]string{}, tok, "key-00000004"); resp.StatusCode != http.StatusConflict {
		t.Fatalf("complete before the end: %d", resp.StatusCode)
	}
	tok = w.at(t, end, "desk@example.com")
	resp, body = postKey(t, w, "/api/v1/bookings/"+w.bA1+"/complete", map[string]string{}, tok, "key-00000005")
	if s, _ := status(body); resp.StatusCode != http.StatusOK || s != "completed" {
		t.Fatalf("complete: %d %s", resp.StatusCode, body)
	}
	// no-show for the other booking: window still open is 409, after it closes 200
	// bA2 is on the other venue of the organization: only the owner may act on it
	tok = w.at(t, start.Add(windowCloses*time.Minute), "owner@example.com")
	if resp, _ := postKey(t, w, "/api/v1/bookings/"+w.bA2+"/no-show", map[string]string{"reason": "absent"}, tok, "key-00000006"); resp.StatusCode != http.StatusConflict {
		t.Fatalf("no-show while the window is open: %d", resp.StatusCode)
	}
	tok = w.at(t, start.Add(windowCloses*time.Minute+time.Minute), "owner@example.com")
	resp, body = postKey(t, w, "/api/v1/bookings/"+w.bA2+"/no-show", map[string]string{"reason": "absent"}, tok, "key-00000007")
	if s, _ := status(body); resp.StatusCode != http.StatusOK || s != "no_show" {
		t.Fatalf("no-show: %d %s", resp.StatusCode, body)
	}
	if resp, _ := postKey(t, w, "/api/v1/bookings/"+w.bA2+"/no-show", map[string]string{}, tok, k2); resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("no-show without a reason: %d", resp.StatusCode)
	}
}

func TestLifecycle_InvalidTransitionIs409(t *testing.T) {
	w := newStaffWorld(t)
	// still awaiting payment: cannot be checked in
	var start time.Time
	_ = w.h.env.Owner.QueryRow(context.Background(), `SELECT starts_at FROM bookings WHERE id = $1`, w.bA1).Scan(&start)
	tok := w.at(t, start, "desk@example.com")
	if resp, body := postKey(t, w, "/api/v1/bookings/"+w.bA1+"/check-in", map[string]string{}, tok, k1); resp.StatusCode != http.StatusConflict {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
}

func TestWrites_RequireAnIdempotencyKey(t *testing.T) {
	w := newStaffWorld(t)
	amt, cur := w.paymentAmount(t, w.pA1)
	for name, key := range map[string]string{"missing": "", "short": "1234567", "long": strings.Repeat("k", 129)} {
		resp, _ := postKey(t, w, "/api/v1/payments/"+w.pA1+"/verify", recv(amt, cur), w.finStaff, key)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s key: got %d", name, resp.StatusCode)
		}
	}
	if got := w.bookingStatus(t, w.bA1); got != "awaiting_payment" {
		t.Fatalf("booking changed to %s", got)
	}
	if resp, _ := postKey(t, w, "/api/v1/payments/"+w.pA1+"/verify", recv(amt, cur), w.finStaff, strings.Repeat("k", 128)); resp.StatusCode != http.StatusOK {
		t.Fatalf("a 128-character key must work: %d", resp.StatusCode)
	}
}

// Review focus 1 for the write routes.
func TestWrites_OtherOrganizationIs404(t *testing.T) {
	w := newStaffWorld(t)
	amt, cur := w.paymentAmount(t, w.pB)
	unknown := "00000000-0000-4000-8000-000000000009"
	for name, c := range map[string]struct {
		path, other string
		body        any
	}{
		"verify":   {"/api/v1/payments/%s/verify", w.pB, recv(amt, cur)},
		"reject":   {"/api/v1/payments/%s/reject", w.pB, map[string]string{"reason": "x y"}},
		"check-in": {"/api/v1/bookings/%s/check-in", w.bB, map[string]string{}},
		"complete": {"/api/v1/bookings/%s/complete", w.bB, map[string]string{}},
		"no-show":  {"/api/v1/bookings/%s/no-show", w.bB, map[string]string{"reason": "x y"}},
	} {
		r1, b1 := postKey(t, w, fmt.Sprintf(c.path, c.other), c.body, w.owner, k1)
		r2, b2 := postKey(t, w, fmt.Sprintf(c.path, unknown), c.body, w.owner, k1)
		if r1.StatusCode != http.StatusNotFound || r2.StatusCode != http.StatusNotFound || stable(t, b1) != stable(t, b2) {
			t.Fatalf("%s: %d %s | %d %s", name, r1.StatusCode, b1, r2.StatusCode, b2)
		}
	}
	if got := w.bookingStatus(t, w.bB); got != "awaiting_payment" {
		t.Fatalf("the other organization's booking changed to %s", got)
	}
}
