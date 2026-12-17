package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"backspin/backend/internal/platform/testdb"
)

// Slice 28: venue staff publish, list and retire price rules (function pricing.manage).

type priceWorld struct {
	*writerWorld
	priceTok, courtsTok, mgr2Tok, orgBTok string
}

func newPriceWorld(t *testing.T) *priceWorld {
	t.Helper()
	w := &priceWorld{writerWorld: newWriterWorld(t)}
	h := w.h
	h.member(t, h.user(t, "pricing@example.com"), testdb.OrgA, "staff", w.vA1, []string{"pricing.manage"})
	h.member(t, h.user(t, "courtsonly@example.com"), testdb.OrgA, "staff", w.vA1, []string{"courts.manage"})
	h.member(t, h.user(t, "mgr2@example.com"), testdb.OrgA, "manager", w.vA2, nil)
	h.member(t, h.user(t, "ownerb3@example.com"), testdb.OrgB, "owner", "", nil)
	w.priceTok = h.signIn(t, "pricing@example.com").Access
	w.courtsTok = h.signIn(t, "courtsonly@example.com").Access
	w.mgr2Tok = h.signIn(t, "mgr2@example.com").Access
	w.orgBTok = h.signIn(t, "ownerb3@example.com").Access
	return w
}

func (w *priceWorld) sendPrice(t *testing.T, method, path string, body any, tok, key string) (int, []byte) {
	t.Helper()
	var rdr io.Reader
	switch v := body.(type) {
	case nil:
	case string:
		rdr = strings.NewReader(v)
	default:
		raw, _ := json.Marshal(v)
		rdr = strings.NewReader(string(raw))
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	resp, err := w.h.app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

// ruleBody is a venue-wide rule for the hours before 06:00, where the fixture's rule does not reach.
func ruleBody(over map[string]any) map[string]any {
	b := map[string]any{"weekdays": []int{0, 1, 2, 3, 4, 5, 6}, "from": "00:00", "to": "06:00", "price": map[string]any{"amount_minor": 20000, "currency": "THB"}, "per_minutes": 60}
	for k, v := range over {
		b[k] = v
	}
	return b
}

type ruleOut struct {
	ID      string  `json:"id"`
	Version int     `json:"version"`
	Status  string  `json:"status"`
	CourtID *string `json:"court_id"`
	Price   struct {
		AmountMinor int64  `json:"amount_minor"`
		Currency    string `json:"currency"`
	} `json:"price"`
}

func (w *priceWorld) publishRule(t *testing.T, venue, key string, over map[string]any) ruleOut {
	t.Helper()
	code, body := w.sendPrice(t, http.MethodPost, "/api/v1/venues/"+venue+"/price-rules", ruleBody(over), w.priceTok, key)
	var r ruleOut
	if err := json.Unmarshal(body, &r); code != http.StatusCreated || err != nil || r.ID == "" {
		t.Fatalf("publish: %d %s %v", code, body, err)
	}
	return r
}

func (w *priceWorld) priceRows(t *testing.T, venue string) (n int) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM price_rules WHERE venue_id = $1`, venue).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func (w *priceWorld) fixtureRule(t *testing.T, venue string) (id string) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT id::text FROM price_rules WHERE venue_id = $1 AND status = 'published' ORDER BY version LIMIT 1`, venue).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return
}

func (w *priceWorld) bookingPrice(t *testing.T, id string) (n int64) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT price_total_minor FROM bookings WHERE id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func rulesPath(venue string) string { return "/api/v1/venues/" + venue + "/price-rules" }
func retirePath(id string) string   { return "/api/v1/price-rules/" + id + "/retire" }

func TestPriceRules_StaffWithTheFunctionPublishListAndRetire(t *testing.T) {
	w := newPriceWorld(t)
	r := w.publishRule(t, w.vA1, "price-key-0001", nil)
	if r.Version != 2 || r.Status != "published" || r.Price.AmountMinor != 20000 || r.Price.Currency != "THB" || r.CourtID != nil {
		t.Fatalf("rule: %+v", r)
	}
	actor := w.userID(t, "pricing@example.com")
	var typ, who string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT actor_type, COALESCE(actor_id::text, '') FROM audit_events WHERE action = 'price_rule.publish' AND target_id = $1`, r.ID).Scan(&typ, &who); err != nil || typ != "user" || who != actor {
		t.Fatalf("publish audit: %s %s %v", typ, who, err)
	}
	code, body := w.sendPrice(t, http.MethodGet, rulesPath(w.vA1), nil, w.priceTok, "")
	var list struct {
		Items []ruleOut `json:"items"`
	}
	if err := json.Unmarshal(body, &list); code != http.StatusOK || err != nil || len(list.Items) != 2 {
		t.Fatalf("list: %d %s %v", code, body, err)
	}
	code, body = w.sendPrice(t, http.MethodPost, retirePath(r.ID), map[string]string{"reason": "wrong amount"}, w.priceTok, "price-key-0002")
	var got ruleOut
	if err := json.Unmarshal(body, &got); code != http.StatusOK || err != nil || got.ID != r.ID || got.Status != "retired" {
		t.Fatalf("retire: %d %s %v", code, body, err)
	}
	var reason string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT reason FROM audit_events WHERE action = 'price_rule.retire' AND target_id = $1 AND actor_id = $2`, r.ID, actor).Scan(&reason); err != nil || reason != "price rule retired: wrong amount" {
		t.Fatalf("retire audit: %q %v", reason, err)
	}
	_, body = w.sendPrice(t, http.MethodGet, rulesPath(w.vA1), nil, w.priceTok, "")
	_ = json.Unmarshal(body, &list)
	if len(list.Items) != 1 {
		t.Fatalf("list after retire: %s", body)
	}
}

func TestPriceRules_FunctionsAreSeparateAndOtherOrganizationIs404(t *testing.T) {
	w := newPriceWorld(t)
	rule := w.fixtureRule(t, w.vA1)
	before := w.denials(t)
	refused := 0
	for name, tok := range map[string]string{"desk (bookings.view)": w.deskStaff, "courts.manage only": w.courtsTok, "manager of another venue": w.mgr2Tok} {
		for _, rq := range []struct{ m, p string }{{http.MethodPost, rulesPath(w.vA1)}, {http.MethodGet, rulesPath(w.vA1)}, {http.MethodPost, retirePath(rule)}} {
			code, body := w.sendPrice(t, rq.m, rq.p, ruleBody(nil), tok, "price-key-0003")
			if code != http.StatusForbidden {
				t.Errorf("%s %s %s: %d %s", name, rq.m, rq.p, code, body)
			}
			refused++
		}
	}
	if d := w.denials(t) - before; d != refused {
		t.Errorf("denials %d, want %d", d, refused)
	}
	var ref string
	unknown := "c0000000-0000-4000-8000-0000000009aa"
	for _, p := range []string{rulesPath(w.vB), rulesPath(unknown), retirePath(w.fixtureRule(t, w.vB)), retirePath(unknown)} {
		m := http.MethodGet
		if strings.HasSuffix(p, "/retire") {
			m = http.MethodPost
		}
		code, body := w.sendPrice(t, m, p, map[string]string{"reason": "x"}, w.priceTok, "price-key-0005")
		if code != http.StatusNotFound {
			t.Fatalf("%s %s: %d %s", m, p, code, body)
		}
		if ref == "" {
			ref = stable(t, body)
		} else if stable(t, body) != ref {
			t.Errorf("404 bodies differ: %s vs %s", ref, stable(t, body))
		}
	}
}

func TestPriceRules_FieldValidation(t *testing.T) {
	w := newPriceWorld(t)
	rows := w.priceRows(t, w.vA1)
	price := func(a int, c string) map[string]any { return map[string]any{"amount_minor": a, "currency": c} }
	for name, c := range map[string]struct {
		over  map[string]any
		field string
	}{
		"empty weekdays":      {map[string]any{"weekdays": []int{}}, "weekdays"},
		"weekday 7":           {map[string]any{"weekdays": []int{7}}, "weekdays"},
		"repeated weekday":    {map[string]any{"weekdays": []int{1, 1}}, "weekdays"},
		"from not before to":  {map[string]any{"from": "06:00", "to": "06:00"}, "to"},
		"from 24:00":          {map[string]any{"from": "24:00", "to": "24:00"}, "from"},
		"to 24:01":            {map[string]any{"to": "24:01"}, "to"},
		"bad time text":       {map[string]any{"from": "6am"}, "from"},
		"negative amount":     {map[string]any{"price": price(-1, "THB")}, "price.amount_minor"},
		"amount above limit":  {map[string]any{"price": price(100000001, "THB")}, "price.amount_minor"},
		"currency USD":        {map[string]any{"price": price(1, "USD")}, "price.currency"},
		"per_minutes 0":       {map[string]any{"per_minutes": 0}, "per_minutes"},
		"per_minutes 1441":    {map[string]any{"per_minutes": 1441}, "per_minutes"},
		"only date_from":      {map[string]any{"date_from": "2027-01-01"}, "date_to"},
		"date_to before from": {map[string]any{"date_from": "2027-01-02", "date_to": "2027-01-01"}, "date_to"},
		"bad date text":       {map[string]any{"date_from": "tomorrow", "date_to": "2027-01-01"}, "date_from"},
	} {
		code, body := w.sendPrice(t, http.MethodPost, rulesPath(w.vA1), ruleBody(c.over), w.priceTok, "price-key-0006")
		wantError(t, name, code, body, http.StatusUnprocessableEntity, "VALIDATION_FAILED", c.field)
	}
	if after := w.priceRows(t, w.vA1); after != rows {
		t.Fatalf("rows %d -> %d", rows, after)
	}
	// the edges that are allowed
	w.publishRule(t, w.vA1, "price-key-0007", map[string]any{"to": "06:00", "price": price(0, "THB")})
	if code, body := w.sendPrice(t, http.MethodPost, rulesPath(w.vA1), ruleBody(map[string]any{"from": "06:00", "to": "24:00", "court_id": w.cA1}), w.priceTok, "price-key-0008"); code != http.StatusCreated {
		t.Fatalf("to 24:00 on a court: %d %s", code, body)
	}
}

func TestPriceRules_CourtScopeMustBelongToTheVenue(t *testing.T) {
	w := newPriceWorld(t)
	rows := w.priceRows(t, w.vA1) + w.priceRows(t, w.vA2) + w.priceRows(t, w.vB)
	for name, court := range map[string]string{"court of another venue": w.cA2, "court of another organization": w.cB, "unknown court": "c0000000-0000-4000-8000-0000000009bb", "not a uuid": "nope", "empty id": ""} {
		code, body := w.sendPrice(t, http.MethodPost, rulesPath(w.vA1), ruleBody(map[string]any{"court_id": court}), w.priceTok, "price-key-0009")
		wantError(t, name, code, body, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "court_id")
	}
	if after := w.priceRows(t, w.vA1) + w.priceRows(t, w.vA2) + w.priceRows(t, w.vB); after != rows {
		t.Fatalf("rows %d -> %d", rows, after)
	}
	r := w.publishRule(t, w.vA1, "price-key-0010", map[string]any{"court_id": w.cA1})
	if r.CourtID == nil || *r.CourtID != w.cA1 {
		t.Fatalf("court scope lost: %+v", r)
	}
}

func TestPriceRules_OverlapIs409AndRetireFreesTheSlot(t *testing.T) {
	w := newPriceWorld(t)
	first := w.fixtureRule(t, w.vA1)
	var amount int64
	_ = w.h.env.Owner.QueryRow(context.Background(), `SELECT amount_minor FROM price_rules WHERE id = $1`, first).Scan(&amount)
	rows := w.priceRows(t, w.vA1)
	over := map[string]any{"from": "07:00", "to": "09:00", "price": map[string]any{"amount_minor": 41234, "currency": "THB"}}
	code, body := w.sendPrice(t, http.MethodPost, rulesPath(w.vA1), ruleBody(over), w.priceTok, "price-key-0011")
	wantError(t, "overlap", code, body, http.StatusConflict, "PRICE_RULE_OVERLAP", "")
	if strings.Contains(string(body), first) || strings.Contains(string(body), "30000") {
		t.Errorf("the body names the other rule: %s", body)
	}
	if after := w.priceRows(t, w.vA1); after != rows {
		t.Fatalf("rows %d -> %d", rows, after)
	}
	if code, body = w.sendPrice(t, http.MethodPost, retirePath(first), map[string]string{"reason": "replace"}, w.priceTok, "price-key-0012"); code != http.StatusOK {
		t.Fatalf("retire: %d %s", code, body)
	}
	if r := w.publishRule(t, w.vA1, "price-key-0013", over); r.Version < 2 {
		t.Fatalf("version %d", r.Version)
	}
}

func TestPriceRules_RetireErrors(t *testing.T) {
	w := newPriceWorld(t)
	r := w.publishRule(t, w.vA1, "price-key-0014", nil)
	for name, reason := range map[string]any{"missing": nil, "blank": "   ", "201 characters": strings.Repeat("x", 201)} {
		body := map[string]any{}
		if reason != nil {
			body["reason"] = reason
		}
		code, out := w.sendPrice(t, http.MethodPost, retirePath(r.ID), body, w.priceTok, "price-key-0015")
		wantError(t, name, code, out, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "reason")
	}
	if code, _ := w.sendPrice(t, http.MethodPost, retirePath(r.ID), map[string]any{"reason": "ok", "extra": 1}, w.priceTok, "price-key-0016"); code != http.StatusBadRequest {
		t.Errorf("unknown field: %d", code)
	}
	if code, body := w.sendPrice(t, http.MethodPost, retirePath(r.ID), map[string]string{"reason": "ok"}, w.priceTok, "price-key-0017"); code != http.StatusOK {
		t.Fatalf("retire: %d %s", code, body)
	}
	code, body := w.sendPrice(t, http.MethodPost, retirePath(r.ID), map[string]string{"reason": "again"}, w.priceTok, "price-key-0018")
	wantError(t, "retire twice", code, body, http.StatusConflict, "PRICE_RULE_STATE_CONFLICT", "")
}

func TestPriceRules_RetiringTheLastRuleIsNotRefusedAndABookingKeepsItsPrice(t *testing.T) {
	w := newPriceWorld(t)
	h := w.hold(t, w.newTok, "price-hold-0001", 13)
	paid := w.bookingPrice(t, h.Booking.ID)
	if paid <= 0 {
		t.Fatalf("booking price %d", paid)
	}
	rule := w.fixtureRule(t, w.vA1)
	if code, body := w.sendPrice(t, http.MethodPost, retirePath(rule), map[string]string{"reason": "withdrawn"}, w.priceTok, "price-key-0019"); code != http.StatusOK {
		t.Fatalf("retiring the last rule was refused: %d %s", code, body)
	}
	if now := w.bookingPrice(t, h.Booking.ID); now != paid {
		t.Errorf("booking price %d -> %d", paid, now)
	}
	code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, 15), w.newTok, "price-hold-0002")
	wantError(t, "hold after the last rule is retired", code, body, http.StatusUnprocessableEntity, "NO_PRICE_FOR_INTERVAL", "")
	resp, grid := do(t, w.h.app, http.MethodGet, "/api/v1/courts/"+w.cA1+"/availability?date="+tomorrowDate(), bearer(w.owner))
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(grid), "no_price") {
		t.Errorf("grid after retire: %d %s", resp.StatusCode, grid)
	}
}

func TestPriceRules_EveryWriteNeedsAnIdempotencyKeyAndStrictJSON(t *testing.T) {
	w := newPriceWorld(t)
	rule := w.fixtureRule(t, w.vA1)
	rows := w.priceRows(t, w.vA1)
	for _, key := range []string{"", "short"} {
		if code, _ := w.sendPrice(t, http.MethodPost, rulesPath(w.vA1), ruleBody(nil), w.priceTok, key); code != http.StatusBadRequest {
			t.Errorf("publish key %q: %d", key, code)
		}
		if code, _ := w.sendPrice(t, http.MethodPost, retirePath(rule), map[string]string{"reason": "x"}, w.priceTok, key); code != http.StatusBadRequest {
			t.Errorf("retire key %q: %d", key, code)
		}
	}
	for name, body := range map[string]any{"unknown field": ruleBody(map[string]any{"extra": 1}), "not json": "{nope", "two objects": `{} {}`, "empty": ""} {
		if code, _ := w.sendPrice(t, http.MethodPost, rulesPath(w.vA1), body, w.priceTok, "price-key-0020"); code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, code)
		}
	}
	if after := w.priceRows(t, w.vA1); after != rows {
		t.Fatalf("rows %d -> %d", rows, after)
	}
}
