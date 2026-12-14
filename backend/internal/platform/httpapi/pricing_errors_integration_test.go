package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// Slice 25: an interval that no price rule covers answers with the contract's pricing error, not a 500.

type pricedWorld struct {
	*rescheduleWorld
	cP1, cP2, vP string // two courts of a venue whose prices end at 18:00 while it is open until 22:00
}

func newPricedWorld(t *testing.T) *pricedWorld {
	t.Helper()
	rw := newRescheduleWorld(t)
	f := testfixture.NewPartiallyPriced(t, rw.h.env, testdb.OrgA, testfixture.DefaultPolicy())
	rw.publishReschedulePolicy(t, f.Venue.ID)
	c2 := testfixture.AddCourt(t, rw.h.env, f, "Court P2")
	return &pricedWorld{rw, f.Court.ID, c2.ID, f.Venue.ID}
}

func (w *pricedWorld) player(t *testing.T) string {
	t.Helper()
	w.h.user(t, "priced-player@example.com")
	return w.h.signIn(t, "priced-player@example.com").Access
}

// Review focus 1.
func TestPricingErrors_HoldOnAnUnpricedHourIs422(t *testing.T) {
	w := newPricedWorld(t)
	tok := w.player(t)
	if code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cP1, 10), tok, "price-hold-0001"); code != http.StatusCreated {
		t.Fatalf("a priced hour must be bookable: %d %s", code, body)
	}
	before := w.holdRows(t, w.cP1)
	code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cP1, 19), tok, "price-hold-0002")
	wantError(t, "hold on an unpriced hour", code, body, http.StatusUnprocessableEntity, "NO_PRICE_FOR_INTERVAL", "")
	if after := w.holdRows(t, w.cP1); after != before {
		t.Fatalf("hold rows %d -> %d", before, after)
	}
}

func (w *pricedWorld) holdRows(t *testing.T, courtID string) (n int) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM bookings WHERE court_id = $1`, courtID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func TestPricingErrors_RescheduleOntoAnUnpricedHourIs422AndChangesNothing(t *testing.T) {
	w := newPricedWorld(t)
	bid := w.confirmedAt(t, w.cP1, 14)
	before, hist := w.snap(t, bid), w.history(t, bid)
	var occBefore int
	_ = w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM court_occupancy WHERE source_id = $1`, bid).Scan(&occBefore)
	code, body := w.resched(t, w.owner, bid, "price-resch-0001", moveTo(w.cP2, 18, 20, "to the evening"))
	wantError(t, "reschedule onto an unpriced hour", code, body, http.StatusUnprocessableEntity, "NO_PRICE_FOR_INTERVAL", "")
	var occAfter int
	_ = w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM court_occupancy WHERE source_id = $1`, bid).Scan(&occAfter)
	if w.snap(t, bid) != before || w.history(t, bid) != hist || occAfter != occBefore {
		t.Fatal("a refused reschedule changed the booking, its history or its occupancy")
	}
	if code, body := w.resched(t, w.owner, bid, "price-resch-0002", moveTo(w.cP2, 8, 10, "a priced hour")); code != http.StatusOK {
		t.Fatalf("a priced hour must work: %d %s", code, body)
	}
}

// Review focus 3: the grid keeps saying why the hour cannot be booked.
func TestPricingErrors_TheGridStillShowsNoPrice(t *testing.T) {
	w := newPricedWorld(t)
	resp, body := do(t, w.h.app, http.MethodGet, "/api/v1/courts/"+w.cP1+"/availability?date="+tomorrowDate(), bearer(w.owner))
	var g struct {
		Slots []struct {
			Start     string `json:"start"`
			Available bool   `json:"available"`
			Reason    string `json:"reason"`
		} `json:"slots"`
	}
	if err := json.Unmarshal(body, &g); resp.StatusCode != http.StatusOK || err != nil {
		t.Fatalf("%d %s %v", resp.StatusCode, body, err)
	}
	var priced, unpriced int
	for _, s := range g.Slots {
		if strings.Contains(s.Start, "T19:00") {
			if s.Available || s.Reason != "no_price" {
				t.Errorf("19:00: %+v", s)
			}
			unpriced++
		}
		if strings.Contains(s.Start, "T10:00") && s.Available {
			priced++
		}
	}
	if priced != 1 || unpriced != 1 {
		t.Fatalf("priced %d, unpriced %d in %s", priced, unpriced, body)
	}
}

// Review focus 2: two rules of equal specificity over one hour are the venue's data fault, so the answer is a 500 with
// the generic body and nothing of the rules in it.
func TestPricingErrors_OverlapStaysA500WithAGenericBody(t *testing.T) {
	w := newPricedWorld(t)
	var ruleID string
	if err := w.h.env.Owner.QueryRow(context.Background(), `
INSERT INTO price_rules (venue_id, organization_id, version, status, weekday_mask, from_minute, to_minute, amount_minor, currency, per_minutes)
VALUES ($1, $2, 2, 'published', 127, 360, 1080, 31000, 'THB', 60) RETURNING id::text`, w.vP, testdb.OrgA).Scan(&ruleID); err != nil {
		t.Fatal(err)
	}
	code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cP1, 10), w.player(t), "price-over-0001")
	if code != http.StatusInternalServerError || decodeError(t, body).Code != "INTERNAL_ERROR" || strings.Contains(string(body), ruleID) || strings.Contains(strings.ToLower(string(body)), "overlap") {
		t.Fatalf("%d %s", code, body)
	}
}

// Slice 25: the two date checks are answered by their routes (422, field error `date`); the table rows and the
// contract say the same, so the routes cannot drift from them.
func TestDateChecks_AnswerWithTheTablesStatusAndCode(t *testing.T) {
	w := newStaffWorld(t)
	for _, c := range []struct{ name, path string }{
		{"availability.ErrInvalidDate", "/api/v1/courts/" + w.cA1 + "/availability?date=2026-13-01"},
		{"report.ErrInvalidDate", "/api/v1/venues/" + w.vA1 + "/reports/daily?date=2026-13-01"},
	} {
		var row *domainError
		for i := range domainErrors {
			if domainErrors[i].Name == c.name {
				row = &domainErrors[i]
			}
		}
		if row == nil {
			t.Fatalf("%s has no row in the table", c.name)
		}
		resp, body := do(t, w.h.app, http.MethodGet, c.path, bearer(w.owner))
		wantError(t, c.name, resp.StatusCode, body, row.Status, row.Code, "date")
	}
}
