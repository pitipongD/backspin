package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"backspin/backend/internal/player"
	"backspin/backend/internal/testfixture"
)

// Slice 20: player write routes (booking-holds, payment-intents, slip).

type writerWorld struct {
	*playerWorld
	newTok string // a player with nothing yet
	newID  string
}

func newWriterWorld(t *testing.T) *writerWorld {
	t.Helper()
	w := &writerWorld{playerWorld: newPlayerWorld(t)}
	w.h.opts.Player = &player.Service{Pool: w.h.env.App, MaxActiveHolds: 3, Now: w.h.opts.Now}
	w.h.rebuild()
	w.newID = w.h.user(t, "newplayer@example.com")
	w.newTok = w.h.signIn(t, "newplayer@example.com").Access
	return w
}

func slotBody(court string, startH int) map[string]any {
	return map[string]any{"court_id": court, "starts_at": testfixture.Tomorrow(startH).Format(time.RFC3339), "ends_at": testfixture.Tomorrow(startH + 1).Format(time.RFC3339)}
}

func (w *staffWorld) postP(t *testing.T, path string, body any, tok, key string) (int, []byte) {
	t.Helper()
	resp, b := postKey(t, w, path, body, tok, key)
	return resp.StatusCode, b
}

type heldBooking struct {
	Booking struct {
		ID            string `json:"id"`
		Status        string `json:"status"`
		HoldExpiresAt string `json:"hold_expires_at"`
	} `json:"booking"`
}

func (w *writerWorld) hold(t *testing.T, tok, key string, startH int) heldBooking {
	t.Helper()
	code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, startH), tok, key)
	var out heldBooking
	if err := json.Unmarshal(body, &out); code != http.StatusCreated || err != nil || out.Booking.ID == "" {
		t.Fatalf("hold: %d %s %v", code, body, err)
	}
	return out
}

func TestPlayerWrite_RoutesNeedASignedInUser(t *testing.T) {
	w := newWriterWorld(t)
	for _, p := range []string{"/api/v1/booking-holds", "/api/v1/payment-intents", "/api/v1/payment-intents/" + w.pA1 + "/slip"} {
		resp, _ := post(t, w.h.app, p, map[string]string{}, map[string]string{"Idempotency-Key": "key-00000001"})
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s without a token: %d", p, resp.StatusCode)
		}
	}
}

func TestPlayerWrite_HoldPayAndSubmitASlip(t *testing.T) {
	w := newWriterWorld(t)
	h := w.hold(t, w.newTok, "hold-key-0001", 8)
	if h.Booking.Status != "held" || h.Booking.HoldExpiresAt == "" {
		t.Fatalf("%+v", h)
	}
	code, body := w.postP(t, "/api/v1/payment-intents", map[string]string{"booking_id": h.Booking.ID}, w.newTok, "intent-key-0001")
	var in struct {
		ID, BookingID, Status string
		Amount                struct {
			AmountMinor int64  `json:"amount_minor"`
			Currency    string `json:"currency"`
		}
	}
	if err := json.Unmarshal(body, &in); code != http.StatusCreated || err != nil || in.Status != "created" || in.Amount.Currency != "THB" || in.Amount.AmountMinor <= 0 {
		t.Fatalf("intent: %d %s %v", code, body, err)
	}
	sha := strings.Repeat("ab", 32)
	code, body = w.postP(t, "/api/v1/payment-intents/"+in.ID+"/slip", map[string]string{"slip_reference": "ref-1", "slip_sha256": sha}, w.newTok, "slip-key-00001")
	if err := json.Unmarshal(body, &in); code != http.StatusOK || err != nil || in.Status != "pending" {
		t.Fatalf("slip: %d %s %v", code, body, err)
	}
	// the player sees it, with the hold expiry, and nothing about anyone else
	code, body = w.get(t, "/api/v1/me/bookings", w.newTok)
	var list []struct {
		ID, Status    string
		HoldExpiresAt string `json:"hold_expires_at"`
	}
	if err := json.Unmarshal(body, &list); code != http.StatusOK || err != nil || len(list) != 1 || list[0].Status != "awaiting_payment" || list[0].HoldExpiresAt == "" {
		t.Fatalf("my bookings: %d %s %v", code, body, err)
	}
	code, body = w.get(t, "/api/v1/bookings/"+h.Booking.ID, w.newTok)
	var one struct {
		Booking struct {
			Status        string `json:"status"`
			HoldExpiresAt string `json:"hold_expires_at"`
		}
	}
	if err := json.Unmarshal(body, &one); code != http.StatusOK || err != nil || one.Booking.HoldExpiresAt == "" {
		t.Fatalf("one booking: %d %s %v", code, body, err)
	}
	for _, f := range []string{w.newID, w.customer, "organization_id", "user_id", sha} {
		if strings.Contains(strings.ToLower(string(body)), strings.ToLower(f)) {
			t.Errorf("the booking view contains %q", f)
		}
	}
}

func TestPlayerWrite_IdempotencyKeyAndRetry(t *testing.T) {
	w := newWriterWorld(t)
	for _, key := range []string{"", "short", strings.Repeat("k", 129)} {
		code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, 8), w.newTok, key)
		if code != http.StatusBadRequest || len(decodeError(t, body).FieldErrors) != 1 || decodeError(t, body).FieldErrors[0].Field != "Idempotency-Key" {
			t.Fatalf("key %q: %d %s", key, code, body)
		}
	}
	a := w.hold(t, w.newTok, "retry-key-0001", 8)
	b := w.hold(t, w.newTok, "retry-key-0001", 8)
	if a.Booking.ID != b.Booking.ID {
		t.Fatal("a retried hold created another booking")
	}
}

func TestPlayerWrite_BodyIsStrictAndValidated(t *testing.T) {
	w := newWriterWorld(t)
	good := slotBody(w.cA1, 8)
	withExtra := slotBody(w.cA1, 8)
	withExtra["user_id"] = w.customer
	for name, c := range map[string]struct {
		body any
		want int
	}{
		"unknown field (a user id)": {withExtra, http.StatusBadRequest},
		"trailing data":             {`{"court_id":"` + w.cA1 + `"} {}`, http.StatusBadRequest},
		"end before start":          {map[string]any{"court_id": w.cA1, "starts_at": good["ends_at"], "ends_at": good["starts_at"]}, http.StatusUnprocessableEntity},
		"missing court":             {map[string]any{"starts_at": good["starts_at"], "ends_at": good["ends_at"]}, http.StatusUnprocessableEntity},
		"time without offset":       {map[string]any{"court_id": w.cA1, "starts_at": "2026-12-31T10:00:00", "ends_at": "2026-12-31T11:00:00"}, http.StatusUnprocessableEntity},
		"beyond the horizon":        {map[string]any{"court_id": w.cA1, "starts_at": testfixture.Day(60, 8).Format(time.RFC3339), "ends_at": testfixture.Day(60, 9).Format(time.RFC3339)}, http.StatusUnprocessableEntity},
	} {
		if code, body := w.postP(t, "/api/v1/booking-holds", c.body, w.newTok, "strict-key-0001"); code != c.want {
			t.Errorf("%s: %d %s, want %d", name, code, body, c.want)
		}
	}
}

func TestPlayerWrite_TheFourthHoldAndATakenSlipAre409(t *testing.T) {
	w := newWriterWorld(t)
	for i, h := range []int{6, 12, 14} {
		w.hold(t, w.newTok, "cap-key-000"+string(rune('1'+i)), h)
	}
	if code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, 15), w.newTok, "cap-key-0004"); code != http.StatusConflict {
		t.Fatalf("fourth hold: %d %s", code, body)
	}
	if code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, 17), w.otherTok, "taken-key-001"); code != http.StatusConflict { // 17-18 is the customer's
		t.Fatalf("taken slot: %d %s", code, body)
	}
}

func TestPlayerWrite_UnknownAndNonPublicCourtsAre422WithOneBody(t *testing.T) {
	w := newWriterWorld(t)
	w.draft(t, w.vA2)
	var first string
	for name, court := range map[string]string{"unknown": "00000000-0000-4000-8000-000000000009", "draft venue": w.cA2} {
		code, body := w.postP(t, "/api/v1/booking-holds", slotBody(court, 8), w.newTok, "nf-key-00001")
		if code != http.StatusUnprocessableEntity || decodeError(t, body).Code != "COURT_NOT_BOOKABLE" {
			t.Fatalf("%s: %d %s", name, code, body)
		}
		if s := stable(t, body); first == "" {
			first = s
		} else if s != first {
			t.Fatalf("%s: the body differs", name)
		}
	}
	if code, body := w.postP(t, "/api/v1/booking-holds", slotBody("x", 8), w.newTok, "nf-key-00002"); code != http.StatusUnprocessableEntity {
		t.Fatalf("malformed: %d %s", code, body)
	}
}

// Review focus 2 over HTTP: someone else's booking and intent, and the staff owner of the organization.
func TestPlayerWrite_OnlyTheOwnBookingAndIntentCanBeUsed(t *testing.T) {
	w := newWriterWorld(t)
	before := w.denials(t)
	var first string
	check := func(label string, code int, body []byte) {
		t.Helper()
		if code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", label, code, body)
		}
		if s := stable(t, body); first == "" {
			first = s
		} else if s != first {
			t.Fatalf("%s: the 404 body differs", label)
		}
	}
	sha := strings.Repeat("cd", 32)
	for label, tok := range map[string]string{"other player": w.otherTok, "owner of the organization": w.owner, "staff with every function": w.mgr1} {
		code, body := w.postP(t, "/api/v1/payment-intents", map[string]string{"booking_id": w.bA1}, tok, "own-key-00001")
		check(label+" intent", code, body)
		code, body = w.postP(t, "/api/v1/payment-intents/"+w.pA1+"/slip", map[string]string{"slip_reference": "r", "slip_sha256": sha}, tok, "own-key-00002")
		check(label+" slip", code, body)
	}
	code, body := w.postP(t, "/api/v1/payment-intents", map[string]string{"booking_id": "00000000-0000-4000-8000-000000000009"}, w.otherTok, "own-key-00003")
	check("unknown booking", code, body)
	if w.denials(t) != before {
		t.Fatal("players probing for bookings must not write denial events")
	}
	if got := w.bookingStatus(t, w.bA1); got != "awaiting_payment" {
		t.Fatalf("the customer's booking is %s", got)
	}
}

func TestPlayerWrite_TheSameSlipFromAnotherPlayerIs409(t *testing.T) {
	w := newWriterWorld(t)
	sha := strings.Repeat("ef", 32)
	submit := func(tok string, startH int, key string) int {
		h := w.hold(t, tok, key+"-h", startH)
		code, body := w.postP(t, "/api/v1/payment-intents", map[string]string{"booking_id": h.Booking.ID}, tok, key+"-i")
		var in struct{ ID string }
		if err := json.Unmarshal(body, &in); code != http.StatusCreated || err != nil {
			t.Fatalf("intent: %d %s", code, body)
		}
		code, _ = w.postP(t, "/api/v1/payment-intents/"+in.ID+"/slip", map[string]string{"slip_reference": "r", "slip_sha256": sha}, tok, key+"-s")
		return code
	}
	if code := submit(w.newTok, 8, "dup-key-0001"); code != http.StatusOK {
		t.Fatalf("first slip: %d", code)
	}
	if code := submit(w.otherTok, 12, "dup-key-0002"); code != http.StatusConflict {
		t.Fatalf("the same slip from another player: %d", code)
	}
}

func TestPlayerWrite_SlipBodyIsValidated(t *testing.T) {
	w := newWriterWorld(t)
	h := w.hold(t, w.newTok, "sv-key-00001", 8)
	_, body := w.postP(t, "/api/v1/payment-intents", map[string]string{"booking_id": h.Booking.ID}, w.newTok, "sv-key-00002")
	var in struct{ ID string }
	if err := json.Unmarshal(body, &in); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/payment-intents/" + in.ID + "/slip"
	for name, c := range map[string]struct {
		body any
		want int
	}{
		"short hash":   {map[string]string{"slip_reference": "r", "slip_sha256": "abc"}, http.StatusUnprocessableEntity},
		"upper hash":   {map[string]string{"slip_reference": "r", "slip_sha256": strings.Repeat("AB", 32)}, http.StatusUnprocessableEntity},
		"no reference": {map[string]string{"slip_sha256": strings.Repeat("ab", 32)}, http.StatusUnprocessableEntity},
		"long ref":     {map[string]string{"slip_reference": strings.Repeat("x", 201), "slip_sha256": strings.Repeat("ab", 32)}, http.StatusUnprocessableEntity},
		"extra field":  {map[string]string{"slip_reference": "r", "slip_sha256": strings.Repeat("ab", 32), "status": "succeeded"}, http.StatusBadRequest},
	} {
		if code, b := w.postP(t, path, c.body, w.newTok, "sv-key-00003"); code != c.want {
			t.Errorf("%s: %d %s, want %d", name, code, b, c.want)
		}
	}
}

func TestPlayerWrite_EveryWriteRouteNeedsAnIdempotencyKey(t *testing.T) {
	w := newWriterWorld(t)
	h := w.hold(t, w.newTok, "need-key-0001", 8)
	_, body := w.postP(t, "/api/v1/payment-intents", map[string]string{"booking_id": h.Booking.ID}, w.newTok, "need-key-0002")
	var in struct{ ID string }
	if err := json.Unmarshal(body, &in); err != nil || in.ID == "" {
		t.Fatalf("%s %v", body, err)
	}
	for path, b := range map[string]any{
		"/api/v1/booking-holds":                      slotBody(w.cA1, 12),
		"/api/v1/payment-intents":                    map[string]string{"booking_id": h.Booking.ID},
		"/api/v1/payment-intents/" + in.ID + "/slip": map[string]string{"slip_reference": "r", "slip_sha256": strings.Repeat("ab", 32)},
	} {
		if code, body := w.postP(t, path, b, w.newTok, ""); code != http.StatusBadRequest {
			t.Errorf("%s without a key: %d %s", path, code, body)
		}
	}
	if got := w.bookingStatus(t, h.Booking.ID); got != "awaiting_payment" {
		t.Fatalf("a refused request changed the booking: %s", got)
	}
}
