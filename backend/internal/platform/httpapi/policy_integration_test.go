package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// Slice 28: venue staff publish and read cancellation policies (function pricing.manage).

type policyWorld struct{ *priceWorld }

func newPolicyWorld(t *testing.T) *policyWorld { return &policyWorld{newPriceWorld(t)} }

func policiesPath(venue string) string { return "/api/v1/venues/" + venue + "/cancellation-policies" }

func policyBody(over map[string]any) map[string]any {
	b := map[string]any{
		"customer_tiers":              []map[string]int{{"min_hours_before": 24, "refund_percent": 80}, {"min_hours_before": 0, "refund_percent": 0}},
		"venue_cancel_refund_percent": 100,
	}
	for k, v := range over {
		b[k] = v
	}
	return b
}

type policyOut struct {
	ID            string `json:"id"`
	Version       int    `json:"version"`
	EffectiveFrom string `json:"effective_from"`
	Tiers         []struct {
		MinHoursBefore int `json:"min_hours_before"`
		RefundPercent  int `json:"refund_percent"`
	} `json:"customer_tiers"`
	VenuePercent int  `json:"venue_cancel_refund_percent"`
	Limit        *int `json:"reschedule_limit"`
	Notice       *int `json:"reschedule_notice_hours"`
	Opens        *int `json:"check_in_opens_minutes"`
	Closes       *int `json:"check_in_closes_minutes"`
}

type policyState struct {
	InForce   *policyOut `json:"in_force"`
	Scheduled *policyOut `json:"scheduled"`
}

func (w *policyWorld) publishPolicy(t *testing.T, venue, key string, over map[string]any) policyOut {
	t.Helper()
	code, body := w.sendPrice(t, http.MethodPost, policiesPath(venue), policyBody(over), w.priceTok, key)
	var p policyOut
	if err := json.Unmarshal(body, &p); code != http.StatusCreated || err != nil || p.ID == "" {
		t.Fatalf("publish policy: %d %s %v", code, body, err)
	}
	return p
}

func (w *policyWorld) state(t *testing.T, venue string) policyState {
	t.Helper()
	code, body := w.sendPrice(t, http.MethodGet, policiesPath(venue), nil, w.priceTok, "")
	var s policyState
	if err := json.Unmarshal(body, &s); code != http.StatusOK || err != nil {
		t.Fatalf("state: %d %s %v", code, body, err)
	}
	return s
}

func (w *policyWorld) policyRows(t *testing.T, venue string) (n int) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM cancellation_policies WHERE venue_id = $1`, venue).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func TestPolicies_StaffWithTheFunctionPublishAndRead(t *testing.T) {
	w := newPolicyWorld(t)
	first := w.state(t, w.vA1)
	if first.InForce == nil || first.Scheduled != nil {
		t.Fatalf("the fixture policy should be in force: %+v", first)
	}
	opens, closes := 30, 15
	p := w.publishPolicy(t, w.vA1, "policy-key-0001", map[string]any{"reschedule_limit": 1, "reschedule_notice_hours": 12, "check_in_opens_minutes": opens, "check_in_closes_minutes": closes})
	if p.Version != first.InForce.Version+1 || len(p.Tiers) != 2 || p.Tiers[0].RefundPercent != 80 || p.VenuePercent != 100 ||
		p.Limit == nil || *p.Limit != 1 || p.Notice == nil || *p.Notice != 12 || p.Opens == nil || *p.Opens != opens || p.Closes == nil || *p.Closes != closes {
		t.Fatalf("policy: %+v", p)
	}
	var typ, who string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT actor_type, COALESCE(actor_id::text, '') FROM audit_events WHERE action = 'policy.publish' AND target_id = $1`, p.ID).Scan(&typ, &who); err != nil || typ != "user" || who != w.userID(t, "pricing@example.com") {
		t.Fatalf("audit: %s %s %v", typ, who, err)
	}
	s := w.state(t, w.vA1)
	if s.InForce == nil || s.InForce.ID != p.ID || s.Scheduled != nil {
		t.Fatalf("state after publish: %+v", s)
	}
}

func TestPolicies_FunctionsAreSeparateAndOtherOrganizationIs404(t *testing.T) {
	w := newPolicyWorld(t)
	rows, rowsB := w.policyRows(t, w.vA1), w.policyRows(t, w.vB)
	before := w.denials(t)
	n := 0
	for _, tok := range []string{w.deskStaff, w.courtsTok, w.mgr2Tok} {
		for _, m := range []string{http.MethodPost, http.MethodGet} {
			if code, body := w.sendPrice(t, m, policiesPath(w.vA1), policyBody(nil), tok, "policy-key-0002"); code != http.StatusForbidden {
				t.Errorf("%s: %d %s", m, code, body)
			}
			n++
		}
	}
	if d := w.denials(t) - before; d != n {
		t.Errorf("denials %d, want %d", d, n)
	}
	ref := ""
	for _, v := range []string{w.vB, "c0000000-0000-4000-8000-0000000009cc"} {
		for _, m := range []string{http.MethodPost, http.MethodGet} {
			code, body := w.sendPrice(t, m, policiesPath(v), policyBody(nil), w.priceTok, "policy-key-0003")
			if code != http.StatusNotFound {
				t.Fatalf("%s %s: %d %s", m, v, code, body)
			}
			if ref == "" {
				ref = stable(t, body)
			} else if stable(t, body) != ref {
				t.Errorf("404 bodies differ")
			}
		}
	}
	if w.policyRows(t, w.vA1) != rows || w.policyRows(t, w.vB) != rowsB {
		t.Fatal("a refused request wrote a policy")
	}
}

func TestPolicies_FieldValidation(t *testing.T) {
	w := newPolicyWorld(t)
	rows := w.policyRows(t, w.vA1)
	tiers := func(n int) []map[string]int {
		out := []map[string]int{}
		for i := 0; i < n; i++ {
			out = append(out, map[string]int{"min_hours_before": 100 - i, "refund_percent": 50})
		}
		return out
	}
	tier := func(h, p int) []map[string]int { return []map[string]int{{"min_hours_before": h, "refund_percent": p}} }
	for name, c := range map[string]struct {
		over  map[string]any
		field string
	}{
		"no tiers":                {map[string]any{"customer_tiers": []map[string]int{}}, "customer_tiers"},
		"11 tiers":                {map[string]any{"customer_tiers": tiers(11)}, "customer_tiers"},
		"not descending":          {map[string]any{"customer_tiers": []map[string]int{{"min_hours_before": 0, "refund_percent": 0}, {"min_hours_before": 24, "refund_percent": 100}}}, "customer_tiers"},
		"percent 101":             {map[string]any{"customer_tiers": tier(24, 101)}, "customer_tiers"},
		"percent -1":              {map[string]any{"customer_tiers": tier(24, -1)}, "customer_tiers"},
		"hours 8761":              {map[string]any{"customer_tiers": tier(8761, 10)}, "customer_tiers"},
		"venue percent 101":       {map[string]any{"venue_cancel_refund_percent": 101}, "venue_cancel_refund_percent"},
		"venue percent -1":        {map[string]any{"venue_cancel_refund_percent": -1}, "venue_cancel_refund_percent"},
		"limit without notice":    {map[string]any{"reschedule_limit": 1}, "reschedule_notice_hours"},
		"notice without limit":    {map[string]any{"reschedule_notice_hours": 1}, "reschedule_limit"},
		"negative limit":          {map[string]any{"reschedule_limit": -1, "reschedule_notice_hours": 1}, "reschedule_limit"},
		"notice 8761":             {map[string]any{"reschedule_limit": 1, "reschedule_notice_hours": 8761}, "reschedule_notice_hours"},
		"opens without closes":    {map[string]any{"check_in_opens_minutes": 30}, "check_in_closes_minutes"},
		"closes without opens":    {map[string]any{"check_in_closes_minutes": 30}, "check_in_opens_minutes"},
		"negative opens":          {map[string]any{"check_in_opens_minutes": -1, "check_in_closes_minutes": 5}, "check_in_opens_minutes"},
		"closes 1441":             {map[string]any{"check_in_opens_minutes": 5, "check_in_closes_minutes": 1441}, "check_in_closes_minutes"},
		"effective_from not date": {map[string]any{"effective_from": "tomorrow"}, "effective_from"},
	} {
		code, body := w.sendPrice(t, http.MethodPost, policiesPath(w.vA1), policyBody(c.over), w.priceTok, "policy-key-0004")
		wantError(t, name, code, body, http.StatusUnprocessableEntity, "VALIDATION_FAILED", c.field)
	}
	if after := w.policyRows(t, w.vA1); after != rows {
		t.Fatalf("rows %d -> %d", rows, after)
	}
}

func TestPolicies_EffectiveFromInThePastIsRefused(t *testing.T) {
	w := newPolicyWorld(t)
	now := time.Now().UTC().Truncate(time.Second)
	tok := w.at(t, now, "pricing@example.com")
	rows := w.policyRows(t, w.vA1)
	for name, ts := range map[string]time.Time{"two minutes ago": now.Add(-2 * time.Minute), "yesterday": now.Add(-24 * time.Hour)} {
		code, body := w.sendPrice(t, http.MethodPost, policiesPath(w.vA1), policyBody(map[string]any{"effective_from": ts.Format(time.RFC3339)}), tok, "policy-key-0005")
		wantError(t, name, code, body, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "effective_from")
	}
	if w.policyRows(t, w.vA1) != rows {
		t.Fatal("a refused request wrote a policy")
	}
	code, body := w.sendPrice(t, http.MethodPost, policiesPath(w.vA1), policyBody(nil), tok, "policy-key-0006")
	var p policyOut
	if err := json.Unmarshal(body, &p); code != http.StatusCreated || err != nil {
		t.Fatalf("omitted: %d %s", code, body)
	}
	if got, err := time.Parse(time.RFC3339, p.EffectiveFrom); err != nil || !got.Equal(now) {
		t.Errorf("effective_from %q, want the clock %s", p.EffectiveFrom, now.Format(time.RFC3339))
	}
	if code, body = w.sendPrice(t, http.MethodPost, policiesPath(w.vA1), policyBody(map[string]any{"effective_from": now.Add(30 * time.Second).Format(time.RFC3339)}), tok, "policy-key-0007"); code != http.StatusCreated {
		t.Fatalf("within the grace: %d %s", code, body)
	}
}

func TestPolicies_ScheduledPolicyAppliesOnlyFromItsDate(t *testing.T) {
	w := newPolicyWorld(t)
	now := time.Now().UTC().Truncate(time.Second)
	tok := w.at(t, now, "pricing@example.com")
	old := w.state(t, w.vA1).InForce
	future := now.Add(48 * time.Hour)
	code, body := w.sendPrice(t, http.MethodPost, policiesPath(w.vA1), policyBody(map[string]any{"effective_from": future.Format(time.RFC3339)}), tok, "policy-key-0008")
	var p policyOut
	if err := json.Unmarshal(body, &p); code != http.StatusCreated || err != nil {
		t.Fatalf("%d %s", code, body)
	}
	code, body = w.sendPrice(t, http.MethodGet, policiesPath(w.vA1), nil, tok, "")
	var s policyState
	_ = json.Unmarshal(body, &s)
	if code != http.StatusOK || s.InForce == nil || s.InForce.ID != old.ID || s.Scheduled == nil || s.Scheduled.ID != p.ID {
		t.Fatalf("before the date: %d %s", code, body)
	}
	tok = w.at(t, future.Add(time.Minute), "pricing@example.com")
	code, body = w.sendPrice(t, http.MethodGet, policiesPath(w.vA1), nil, tok, "")
	s = policyState{}
	_ = json.Unmarshal(body, &s)
	if code != http.StatusOK || s.InForce == nil || s.InForce.ID != p.ID || s.Scheduled != nil {
		t.Fatalf("after the date: %d %s", code, body)
	}
}

func TestPolicies_ABookingKeepsItsSnapshot(t *testing.T) {
	w := newPolicyWorld(t)
	h := w.hold(t, w.newTok, "policy-hold-0001", 13)
	snap := func() string {
		var s string
		if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT policy_snapshot::text FROM bookings WHERE id = $1`, h.Booking.ID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := snap()
	if !strings.Contains(before, "version") {
		t.Fatalf("snapshot without a version: %s", before)
	}
	w.publishPolicy(t, w.vA1, "policy-key-0009", map[string]any{"venue_cancel_refund_percent": 10})
	if after := snap(); after != before {
		t.Errorf("snapshot changed:\n%s\n%s", before, after)
	}
}

func TestPolicies_NoPolicyAnswersNullNotAnError(t *testing.T) {
	w := newPolicyWorld(t)
	f := testfixture.New(t, w.h.env, testdb.OrgA, testfixture.DefaultPolicy()) // a venue that never had a policy
	w.h.member(t, w.h.user(t, "pricing2@example.com"), testdb.OrgA, "staff", f.Venue.ID, []string{"pricing.manage"})
	tok := w.h.signIn(t, "pricing2@example.com").Access
	code, body := w.sendPrice(t, http.MethodGet, policiesPath(f.Venue.ID), nil, tok, "")
	if code != http.StatusOK || !strings.Contains(string(body), `"in_force":null`) || !strings.Contains(string(body), `"scheduled":null`) {
		t.Fatalf("%d %s", code, body)
	}
}

func TestPolicies_EveryWriteNeedsAnIdempotencyKeyAndStrictJSON(t *testing.T) {
	w := newPolicyWorld(t)
	rows := w.policyRows(t, w.vA1)
	for _, key := range []string{"", "short"} {
		if code, _ := w.sendPrice(t, http.MethodPost, policiesPath(w.vA1), policyBody(nil), w.priceTok, key); code != http.StatusBadRequest {
			t.Errorf("key %q: %d", key, code)
		}
	}
	for name, body := range map[string]any{"unknown field": policyBody(map[string]any{"extra": 1}), "not json": "{nope", "two objects": `{} {}`, "empty": ""} {
		if code, _ := w.sendPrice(t, http.MethodPost, policiesPath(w.vA1), body, w.priceTok, "policy-key-0010"); code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, code)
		}
	}
	if w.policyRows(t, w.vA1) != rows {
		t.Fatal("a refused request wrote a policy")
	}
}
