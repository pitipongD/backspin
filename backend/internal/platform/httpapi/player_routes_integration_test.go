package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// Slice 19: player read routes (design 2026-12-25-phase1-slice19-player-access-design.md). Players use the customer
// database role: public venue data and their own booking rows.

type playerWorld struct {
	*staffWorld
	customerTok string // the customer who holds one booking in every venue
	otherID     string
	otherTok    string // a player with one booking of their own at vA1 (09:00-11:00)
	otherBook   string
	repID       string
	repTok      string // staff of vA1 with reports.view only (no bookings.view)
	emptyTok    string // a signed-in user with no memberships and no bookings
}

func newPlayerWorld(t *testing.T) *playerWorld {
	t.Helper()
	w := &playerWorld{staffWorld: newStaffWorld(t)}
	w.customerTok = w.h.signIn(t, "customer@example.com").Access
	w.otherID = w.h.user(t, "other@example.com")
	w.otherTok = w.h.signIn(t, "other@example.com").Access
	ctx, now := context.Background(), w.h.opts.Now()
	err := w.h.env.App.WithTenantTx(ctx, w.h.tenant(testdb.OrgA), func(tx pgx.Tx) error {
		b, err := booking.Create(ctx, tx, booking.CreateInput{UserID: w.otherID, CourtID: w.cA1, IdempotencyKey: "k-other-xxxx",
			Start: testfixture.Tomorrow(9), End: testfixture.Tomorrow(11), Now: now})
		w.otherBook = b.ID
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	w.repID = w.h.user(t, "rep@example.com")
	w.h.member(t, w.repID, testdb.OrgA, "staff", w.vA1, []string{"reports.view"})
	w.repTok = w.h.signIn(t, "rep@example.com").Access
	w.h.user(t, "empty@example.com")
	w.emptyTok = w.h.signIn(t, "empty@example.com").Access
	return w
}

func (w *playerWorld) get(t *testing.T, path, tok string) (int, []byte) {
	t.Helper()
	resp, body := do(t, w.h.app, http.MethodGet, path, bearer(tok))
	return resp.StatusCode, body
}

func (w *playerWorld) draft(t *testing.T, venue string) {
	t.Helper()
	if _, err := w.h.env.Owner.Exec(context.Background(), `UPDATE venues SET status = 'draft' WHERE id = $1`, venue); err != nil {
		t.Fatal(err)
	}
}

func ids(t *testing.T, body []byte, key string) []string {
	t.Helper()
	var list []map[string]any
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	out := []string{}
	for _, m := range list {
		out = append(out, m[key].(string))
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestPlayer_RoutesNeedASignedInUser(t *testing.T) {
	w := newPlayerWorld(t)
	for _, p := range []string{"/api/v1/venues", "/api/v1/venues/" + w.vA1, "/api/v1/venues/" + w.vA1 + "/courts", "/api/v1/me/bookings", "/api/v1/bookings/" + w.bA1} {
		resp, _ := do(t, w.h.app, http.MethodGet, p, nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s without a token: %d", p, resp.StatusCode)
		}
	}
}

func TestPlayer_VenueListShowsPublishedVenuesOnly(t *testing.T) {
	w := newPlayerWorld(t)
	w.draft(t, w.vA2)
	code, body := w.get(t, "/api/v1/venues", w.emptyTok)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	got := ids(t, body, "id")
	if !contains(got, w.vA1) || !contains(got, w.vB) || contains(got, w.vA2) {
		t.Fatalf("venues %v (vA1 %s, vB %s, draft vA2 %s)", got, w.vA1, w.vB, w.vA2)
	}
}

func TestPlayer_VenueDetailAndCourts(t *testing.T) {
	w := newPlayerWorld(t)
	w.draft(t, w.vA2)
	code, body := w.get(t, "/api/v1/venues/"+w.vA1, w.emptyTok)
	var v struct {
		ID, Name, Timezone string
		Policy             struct {
			SlotMinutes        int `json:"slot_minutes"`
			BookingHorizonDays int `json:"booking_horizon_days"`
			HoldTTLSeconds     int `json:"hold_ttl_seconds"`
		}
	}
	if err := json.Unmarshal(body, &v); code != http.StatusOK || err != nil || strings.ToLower(v.ID) != w.vA1 || v.Policy.SlotMinutes != 60 || v.Policy.BookingHorizonDays != 10 || v.Policy.HoldTTLSeconds != 900 {
		t.Fatalf("%d %s %v", code, body, err)
	}
	code, body = w.get(t, "/api/v1/venues/"+w.vA1+"/courts", w.emptyTok)
	if got := ids(t, body, "id"); code != http.StatusOK || len(got) != 1 || got[0] != w.cA1 {
		t.Fatalf("courts %d %s", code, body)
	}
	var first string
	for name, p := range map[string]string{"draft venue": "/api/v1/venues/" + w.vA2, "draft venue courts": "/api/v1/venues/" + w.vA2 + "/courts",
		"unknown": "/api/v1/venues/00000000-0000-4000-8000-000000000001", "malformed": "/api/v1/venues/not-a-uuid", "malformed courts": "/api/v1/venues/x/courts"} {
		code, body := w.get(t, p, w.emptyTok)
		if code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", name, code, body)
		}
		if s := stable(t, body); first == "" {
			first = s
		} else if s != first {
			t.Fatalf("%s: the 404 body differs", name)
		}
	}
}

func TestPlayer_MyBookingsAreOnlyMine(t *testing.T) {
	w := newPlayerWorld(t)
	code, body := w.get(t, "/api/v1/me/bookings", w.customerTok)
	got := ids(t, body, "id")
	if code != http.StatusOK || len(got) != 3 || !contains(got, w.bA1) || !contains(got, w.bA2) || !contains(got, w.bB) || contains(got, w.otherBook) {
		t.Fatalf("customer: %d %s", code, body)
	}
	code, body = w.get(t, "/api/v1/me/bookings", w.otherTok)
	if got := ids(t, body, "id"); code != http.StatusOK || len(got) != 1 || got[0] != w.otherBook {
		t.Fatalf("other player: %d %s", code, body)
	}
	code, body = w.get(t, "/api/v1/me/bookings", w.emptyTok)
	if code != http.StatusOK || strings.TrimSpace(string(body)) != "[]" {
		t.Fatalf("no bookings: %d %s", code, body)
	}
	// the owner of the organization has every booking of the venue in their tenant view, but "mine" is still only theirs
	code, body = w.get(t, "/api/v1/me/bookings", w.owner)
	if code != http.StatusOK || strings.TrimSpace(string(body)) != "[]" {
		t.Fatalf("owner's own bookings: %d %s", code, body)
	}
}

func TestPlayer_BookingById(t *testing.T) {
	w := newPlayerWorld(t)
	code, body := w.get(t, "/api/v1/bookings/"+w.bA1, w.customerTok)
	var res struct {
		Booking struct {
			ID, Status string
			Total      struct {
				AmountMinor int64  `json:"amount_minor"`
				Currency    string `json:"currency"`
			}
		}
	}
	b := &res.Booking
	if err := json.Unmarshal(body, &res); code != http.StatusOK || err != nil || b.ID != w.bA1 || b.Status != "awaiting_payment" || b.Total.Currency != "THB" || b.Total.AmountMinor <= 0 {
		t.Fatalf("own booking: %d %s %v", code, body, err)
	}
	before := w.denials(t)
	var first string
	for name, p := range map[string]string{"someone else's": w.bA1, "unknown": "00000000-0000-4000-8000-000000000001", "malformed": "not-a-uuid"} {
		code, body := w.get(t, "/api/v1/bookings/"+p, w.otherTok)
		if code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", name, code, body)
		}
		if s := stable(t, body); first == "" {
			first = s
		} else if s != first {
			t.Fatalf("%s: the 404 body differs from the others", name)
		}
	}
	if w.denials(t) != before {
		t.Fatal("a player probing for bookings must not write denial events")
	}
	// staff with bookings.view sees any booking of the venue; staff of venue 1 does not see venue 2's through a grant
	if code, body := w.get(t, "/api/v1/bookings/"+w.bA1, w.deskStaff); code != http.StatusOK {
		t.Fatalf("desk staff: %d %s", code, body)
	}
}

func TestPlayer_StaffWithoutTheFunctionStillGetsRefusedOnSomeoneElsesBooking(t *testing.T) {
	w := newPlayerWorld(t)
	before := w.denials(t)
	code, _ := w.get(t, "/api/v1/bookings/"+w.otherBook, w.repTok) // visible to organization A, not theirs, no bookings.view
	if code != http.StatusForbidden {
		t.Fatalf("got %d", code)
	}
	if w.denials(t) != before+1 {
		t.Fatal("the refusal must be recorded")
	}
}

func TestPlayer_StaffMemberStillSeesTheirOwnBookingAtTheirOrganization(t *testing.T) {
	w := newPlayerWorld(t)
	// the customer is also given reports.view only at vA1: bookings.view is missing but the booking is their own
	w.h.member(t, w.customer, testdb.OrgA, "staff", w.vA1, []string{"reports.view"})
	before := w.denials(t)
	for _, id := range []string{w.bA1, w.bA2} {
		if code, body := w.get(t, "/api/v1/bookings/"+id, w.customerTok); code != http.StatusOK {
			t.Fatalf("own booking %s: %d %s", id, code, body)
		}
	}
	if w.denials(t) != before {
		t.Fatal("reading one's own booking wrote a denial event")
	}
}

func TestPlayer_AvailabilityOfAPublishedCourtIsPublicToSignedInUsers(t *testing.T) {
	w := newPlayerWorld(t)
	w.draft(t, w.vA2)
	before := w.denials(t)
	date := "?date=" + tomorrowDate()
	for name, c := range map[string]struct{ tok, court string }{
		"no organization":                  {w.emptyTok, w.cA1},
		"staff of another venue":           {w.mgr1, w.cB},
		"staff without bookings.view":      {w.repTok, w.cA1},
		"customer":                         {w.customerTok, w.cA1},
		"manager of the same org, venue 2": {w.mgr1, w.cA2}, // draft now: not public, but the manager is staff of org A
	} {
		code, body := w.get(t, "/api/v1/courts/"+c.court+"/availability"+date, c.tok)
		if name == "manager of the same org, venue 2" {
			if code != http.StatusForbidden { // visible to the organization, no bookings.view at venue 2, not public
				t.Fatalf("%s: %d %s", name, code, body)
			}
			continue
		}
		var g struct {
			Slots []struct{ Available bool } `json:"slots"`
		}
		if err := json.Unmarshal(body, &g); code != http.StatusOK || err != nil || len(g.Slots) == 0 {
			t.Fatalf("%s: %d %s %v", name, code, body, err)
		}
		for _, id := range []string{w.bA1, w.bB, w.customer, w.otherBook, testdb.OrgA, testdb.OrgB} {
			if strings.Contains(strings.ToLower(string(body)), strings.ToLower(id)) {
				t.Fatalf("%s: the player view contains %s", name, id)
			}
		}
	}
	if w.denials(t) != before+1 { // only the manager's refusal
		t.Fatalf("denial events: %d, want %d", w.denials(t), before+1)
	}
	// a draft venue's court is invisible to a player: 404, no event
	n := w.denials(t)
	if code, body := w.get(t, "/api/v1/courts/"+w.cA2+"/availability"+date, w.emptyTok); code != http.StatusNotFound {
		t.Fatalf("draft court: %d %s", code, body)
	}
	if w.denials(t) != n {
		t.Fatal("a player asking for an unpublished court wrote a denial event")
	}
}

func TestPlayer_ResponsesNameNoOneElse(t *testing.T) {
	w := newPlayerWorld(t)
	forbidden := []string{w.customer, w.otherID, testdb.OrgA, testdb.OrgB, "user_id", "organization_id", "slip", "sha256", "verified_by"}
	for _, p := range []string{"/api/v1/venues", "/api/v1/venues/" + w.vA1, "/api/v1/venues/" + w.vA1 + "/courts", "/api/v1/me/bookings", "/api/v1/bookings/" + w.otherBook} {
		code, body := w.get(t, p, w.otherTok)
		if code != http.StatusOK {
			t.Fatalf("%s: %d %s", p, code, body)
		}
		lower := strings.ToLower(string(body))
		for _, f := range forbidden {
			if f == w.otherID && p == "/api/v1/bookings/"+w.otherBook {
				continue
			}
			if strings.Contains(lower, strings.ToLower(f)) {
				t.Errorf("%s contains %q", p, f)
			}
		}
	}
}
