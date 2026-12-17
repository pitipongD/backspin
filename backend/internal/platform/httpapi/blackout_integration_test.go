package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// Slice 29: venue staff close a court, list the closures and lift one (function blackouts.manage).

type blackoutWorld struct {
	*writerWorld
	closeTok, courtsTok, mgr2Tok, orgBTok string
}

func newBlackoutWorld(t *testing.T) *blackoutWorld {
	t.Helper()
	w := &blackoutWorld{writerWorld: newWriterWorld(t)}
	h := w.h
	h.member(t, h.user(t, "blackouts@example.com"), testdb.OrgA, "staff", w.vA1, []string{"blackouts.manage"})
	h.member(t, h.user(t, "courtsonly@example.com"), testdb.OrgA, "staff", w.vA1, []string{"courts.manage"})
	h.member(t, h.user(t, "mgr2@example.com"), testdb.OrgA, "manager", w.vA2, nil)
	h.member(t, h.user(t, "ownerb3@example.com"), testdb.OrgB, "owner", "", nil)
	w.closeTok = h.signIn(t, "blackouts@example.com").Access
	w.courtsTok = h.signIn(t, "courtsonly@example.com").Access
	w.mgr2Tok = h.signIn(t, "mgr2@example.com").Access
	w.orgBTok = h.signIn(t, "ownerb3@example.com").Access
	return w
}

func (w *blackoutWorld) sendBlackout(t *testing.T, method, path string, body any, tok, key string) (int, []byte) {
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

func blackoutsPath(court string) string { return "/api/v1/courts/" + court + "/blackouts" }
func liftPath(id string) string         { return "/api/v1/blackouts/" + id + "/lift" }

func spanBody(start, end time.Time, reason string) map[string]any {
	return map[string]any{"starts_at": start.Format(time.RFC3339), "ends_at": end.Format(time.RFC3339), "reason": reason}
}

type blackoutOut struct {
	ID                 string   `json:"id"`
	CourtID            string   `json:"court_id"`
	StartsAt           string   `json:"starts_at"`
	EndsAt             string   `json:"ends_at"`
	Reason             string   `json:"reason"`
	LiftedAt           *string  `json:"lifted_at"`
	Conflicts          []string `json:"conflicts"`
	ConflictsTruncated bool     `json:"conflicts_truncated"`
}

func (w *blackoutWorld) closeCourt(t *testing.T, court, key string, start, end time.Time, reason string) blackoutOut {
	t.Helper()
	code, body := w.sendBlackout(t, http.MethodPost, blackoutsPath(court), spanBody(start, end, reason), w.closeTok, key)
	var b blackoutOut
	if err := json.Unmarshal(body, &b); code != http.StatusCreated || err != nil || b.ID == "" {
		t.Fatalf("close: %d %s %v", code, body, err)
	}
	return b
}

func (w *blackoutWorld) blackoutRows(t *testing.T, court string) (n int) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM court_blackouts WHERE court_id = $1`, court).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func (w *blackoutWorld) listBlackouts(t *testing.T, court, tok string) []blackoutOut {
	t.Helper()
	code, body := w.sendBlackout(t, http.MethodGet, blackoutsPath(court), nil, tok, "")
	var out struct {
		Items []blackoutOut `json:"items"`
	}
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil {
		t.Fatalf("list: %d %s %v", code, body, err)
	}
	return out.Items
}

func TestBlackouts_StaffWithTheFunctionCreateListAndLift(t *testing.T) {
	w := newBlackoutWorld(t)
	start, end := testfixture.Tomorrow(13), testfixture.Tomorrow(15)
	b := w.closeCourt(t, w.cA1, "black-key-0001", start, end, "resurfacing")
	if b.CourtID != w.cA1 || b.Reason != "resurfacing" || b.LiftedAt != nil || len(b.Conflicts) != 0 {
		t.Fatalf("blackout: %+v", b)
	}
	actor := w.userID(t, "blackouts@example.com")
	var who string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT actor_id::text FROM audit_events WHERE action = 'court.blackout' AND target_id = $1`, b.ID).Scan(&who); err != nil || who != actor {
		t.Fatalf("create audit: %s %v", who, err)
	}
	if items := w.listBlackouts(t, w.cA1, w.closeTok); len(items) != 1 || items[0].ID != b.ID {
		t.Fatalf("list: %+v", items)
	}
	code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, 14), w.newTok, "black-hold-0001")
	wantError(t, "hold during the blackout", code, body, http.StatusConflict, "BOOKING_SLOT_UNAVAILABLE", "")
	code, body = w.sendBlackout(t, http.MethodPost, liftPath(b.ID), map[string]string{"reason": "wrong day"}, w.closeTok, "black-key-0002")
	var got blackoutOut
	if err := json.Unmarshal(body, &got); code != http.StatusOK || err != nil || got.LiftedAt == nil || got.ID != b.ID {
		t.Fatalf("lift: %d %s %v", code, body, err)
	}
	var reason string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT reason FROM audit_events WHERE action = 'court.blackout_lift' AND target_id = $1 AND actor_id = $2`, b.ID, actor).Scan(&reason); err != nil || reason != "court blackout lifted: wrong day" {
		t.Fatalf("lift audit: %q %v", reason, err)
	}
	if code, body = w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, 14), w.newTok, "black-hold-0002"); code != http.StatusCreated {
		t.Fatalf("the lifted interval must be bookable: %d %s", code, body)
	}
}

func TestBlackouts_FunctionsAreSeparateAndOtherOrganizationIs404(t *testing.T) {
	w := newBlackoutWorld(t)
	b := w.closeCourt(t, w.cA1, "black-key-0003", testfixture.Tomorrow(10), testfixture.Tomorrow(11), "x")
	rows := w.blackoutRows(t, w.cA1)
	before := w.denials(t)
	n := 0
	for _, tok := range []string{w.deskStaff, w.courtsTok, w.mgr2Tok} {
		for _, rq := range []struct{ m, p string }{{http.MethodPost, blackoutsPath(w.cA1)}, {http.MethodGet, blackoutsPath(w.cA1)}, {http.MethodPost, liftPath(b.ID)}} {
			if code, body := w.sendBlackout(t, rq.m, rq.p, spanBody(testfixture.Tomorrow(13), testfixture.Tomorrow(14), "x"), tok, "black-key-0004"); code != http.StatusForbidden {
				t.Errorf("%s %s: %d %s", rq.m, rq.p, code, body)
			}
			n++
		}
	}
	if d := w.denials(t) - before; d != n {
		t.Errorf("denials %d, want %d", d, n)
	}
	unknown := "c0000000-0000-4000-8000-0000000009dd"
	ref := ""
	for _, rq := range []struct{ m, p string }{
		{http.MethodGet, blackoutsPath(w.cB)}, {http.MethodGet, blackoutsPath(unknown)}, {http.MethodPost, blackoutsPath(w.cB)}, {http.MethodPost, liftPath(b.ID)}, {http.MethodPost, liftPath(unknown)},
	} {
		tok := w.closeTok
		if rq.p == liftPath(b.ID) {
			tok = w.orgBTok // another organization's owner holds every function but cannot see this blackout
		}
		code, body := w.sendBlackout(t, rq.m, rq.p, map[string]string{"reason": "x"}, tok, "black-key-0005")
		if code != http.StatusNotFound {
			t.Fatalf("%s %s: %d %s", rq.m, rq.p, code, body)
		}
		if ref == "" {
			ref = stable(t, body)
		} else if stable(t, body) != ref {
			t.Errorf("404 bodies differ")
		}
	}
	if w.blackoutRows(t, w.cA1) != rows {
		t.Fatal("a refused request wrote a blackout")
	}
}

func TestBlackouts_IntervalGuards(t *testing.T) {
	w := newBlackoutWorld(t)
	now := time.Now().UTC()
	rows := w.blackoutRows(t, w.cA1)
	h := func(n int) time.Duration { return time.Duration(n) * time.Hour }
	cases := map[string]struct {
		body  map[string]any
		field string
	}{
		"start two minutes ago": {spanBody(now.Add(-2*time.Minute), now.Add(h(2)), "x"), "starts_at"},
		"end equals start":      {spanBody(now.Add(h(2)), now.Add(h(2)), "x"), "ends_at"},
		"end before start":      {spanBody(now.Add(h(2)), now.Add(h(1)), "x"), "ends_at"},
		"91 days long":          {spanBody(now.Add(h(1)), now.Add(h(1)+91*24*h(1)), "x"), "ends_at"},
		"start 366 days ahead":  {spanBody(now.Add(366*24*h(1)), now.Add(366*24*h(1)+h(1)), "x"), "starts_at"},
		"year typo":             {map[string]any{"starts_at": "2062-01-10T09:00:00+07:00", "ends_at": "2062-01-10T10:00:00+07:00", "reason": "x"}, "starts_at"},
		"starts_at not a date":  {map[string]any{"starts_at": "tomorrow", "ends_at": now.Add(h(2)).Format(time.RFC3339), "reason": "x"}, "starts_at"},
		"ends_at missing":       {map[string]any{"starts_at": now.Add(h(1)).Format(time.RFC3339), "reason": "x"}, "ends_at"},
		"reason missing":        {map[string]any{"starts_at": now.Add(h(1)).Format(time.RFC3339), "ends_at": now.Add(h(2)).Format(time.RFC3339)}, "reason"},
		"reason blank":          {spanBody(now.Add(h(1)), now.Add(h(2)), "   "), "reason"},
		"reason 201 characters": {spanBody(now.Add(h(1)), now.Add(h(2)), strings.Repeat("x", 201)), "reason"},
	}
	for name, c := range cases {
		code, body := w.sendBlackout(t, http.MethodPost, blackoutsPath(w.cA1), c.body, w.closeTok, "black-key-0006")
		wantError(t, name, code, body, http.StatusUnprocessableEntity, "VALIDATION_FAILED", c.field)
	}
	if after := w.blackoutRows(t, w.cA1); after != rows {
		t.Fatalf("rows %d -> %d", rows, after)
	}
	for name, body := range map[string]map[string]any{
		"exactly 90 days":      spanBody(now.Add(h(1)), now.Add(h(1)+90*24*h(1)), "x"),
		"start inside grace":   spanBody(now.Add(-30*time.Second), now.Add(h(1)), "x"),
		"start 365 days ahead": spanBody(now.Add(364*24*h(1)), now.Add(364*24*h(1)+h(1)), "x"),
	} {
		// One key per request: since slice 33 the same key with another body is refused.
		if code, out := w.sendBlackout(t, http.MethodPost, blackoutsPath(w.cA1), body, w.closeTok, "black-key-0007-"+strings.ReplaceAll(name, " ", "-")); code != http.StatusCreated {
			t.Errorf("%s: %d %s", name, code, out)
		}
	}
}

func TestBlackouts_ABookingInsideIsReportedAndNeverChanged(t *testing.T) {
	w := newBlackoutWorld(t)
	held := w.hold(t, w.newTok, "black-hold-0003", 13)
	status := func() (s string, n int) {
		if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT status FROM bookings WHERE id = $1`, held.Booking.ID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM court_occupancy WHERE source_id = $1`, held.Booking.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return
	}
	s0, n0 := status()
	b := w.closeCourt(t, w.cA1, "black-key-0008", testfixture.Tomorrow(12), testfixture.Tomorrow(15), "storm")
	if len(b.Conflicts) != 1 || b.Conflicts[0] != held.Booking.ID || b.ConflictsTruncated {
		t.Fatalf("conflicts: %+v", b)
	}
	if s1, n1 := status(); s1 != s0 || n1 != n0 {
		t.Errorf("the booking changed: %s/%d -> %s/%d", s0, n0, s1, n1)
	}
	// another blackout over the same hours is not a conflict
	if b2 := w.closeCourt(t, w.cA1, "black-key-0009", testfixture.Tomorrow(12), testfixture.Tomorrow(15), "also"); len(b2.Conflicts) != 1 || b2.Conflicts[0] != held.Booking.ID {
		t.Errorf("a blackout was listed as a conflict: %+v", b2.Conflicts)
	}
}

func TestBlackouts_LiftErrors(t *testing.T) {
	w := newBlackoutWorld(t)
	b := w.closeCourt(t, w.cA1, "black-key-0010", testfixture.Tomorrow(9), testfixture.Tomorrow(10), "x")
	for name, reason := range map[string]any{"missing": nil, "blank": "  ", "201 characters": strings.Repeat("x", 201)} {
		body := map[string]any{}
		if reason != nil {
			body["reason"] = reason
		}
		code, out := w.sendBlackout(t, http.MethodPost, liftPath(b.ID), body, w.closeTok, "black-key-0011")
		wantError(t, name, code, out, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "reason")
	}
	if code, _ := w.sendBlackout(t, http.MethodPost, liftPath(b.ID), map[string]any{"reason": "ok", "extra": 1}, w.closeTok, "black-key-0012"); code != http.StatusBadRequest {
		t.Errorf("unknown field: %d", code)
	}
	if code, body := w.sendBlackout(t, http.MethodPost, liftPath(b.ID), map[string]string{"reason": "ok"}, w.closeTok, "black-key-0013"); code != http.StatusOK {
		t.Fatalf("lift: %d %s", code, body)
	}
	code, body := w.sendBlackout(t, http.MethodPost, liftPath(b.ID), map[string]string{"reason": "again"}, w.closeTok, "black-key-0014")
	wantError(t, "lift twice", code, body, http.StatusConflict, "BLACKOUT_STATE_CONFLICT", "")
	// a blackout that has ended cannot be lifted
	ended := w.closeCourt(t, w.cA1, "black-key-0015", testfixture.Tomorrow(14), testfixture.Tomorrow(15), "x")
	tok := w.at(t, testfixture.Tomorrow(16), "blackouts@example.com")
	code, body = w.sendBlackout(t, http.MethodPost, liftPath(ended.ID), map[string]string{"reason": "late"}, tok, "black-key-0016")
	wantError(t, "lift after the end", code, body, http.StatusConflict, "BLACKOUT_STATE_CONFLICT", "")
}

func TestBlackouts_ListHidesEndedOnesAndShowsLiftedOnesWithTheirDate(t *testing.T) {
	w := newBlackoutWorld(t)
	early := w.closeCourt(t, w.cA1, "black-key-0017", testfixture.Tomorrow(9), testfixture.Tomorrow(10), "early")
	late := w.closeCourt(t, w.cA1, "black-key-0018", testfixture.Tomorrow(14), testfixture.Tomorrow(15), "late")
	if items := w.listBlackouts(t, w.cA1, w.closeTok); len(items) != 2 || items[0].ID != late.ID {
		t.Fatalf("newest first expected: %+v", items)
	}
	tok := w.at(t, testfixture.Tomorrow(11), "blackouts@example.com")
	items := w.listBlackouts(t, w.cA1, tok)
	if len(items) != 1 || items[0].ID != late.ID {
		t.Fatalf("the ended blackout %s must be hidden: %+v", early.ID, items)
	}
	if code, body := w.sendBlackout(t, http.MethodPost, liftPath(late.ID), map[string]string{"reason": "off"}, tok, "black-key-0019"); code != http.StatusOK {
		t.Fatalf("lift: %d %s", code, body)
	}
	if items = w.listBlackouts(t, w.cA1, tok); len(items) != 1 || items[0].LiftedAt == nil {
		t.Fatalf("a lifted blackout shows its date: %+v", items)
	}
}

func TestBlackouts_EveryWriteNeedsAnIdempotencyKeyAndStrictJSON(t *testing.T) {
	w := newBlackoutWorld(t)
	b := w.closeCourt(t, w.cA1, "black-key-0020", testfixture.Tomorrow(9), testfixture.Tomorrow(10), "x")
	rows := w.blackoutRows(t, w.cA1)
	for _, key := range []string{"", "short"} {
		if code, _ := w.sendBlackout(t, http.MethodPost, blackoutsPath(w.cA1), spanBody(testfixture.Tomorrow(12), testfixture.Tomorrow(13), "x"), w.closeTok, key); code != http.StatusBadRequest {
			t.Errorf("create key %q: %d", key, code)
		}
		if code, _ := w.sendBlackout(t, http.MethodPost, liftPath(b.ID), map[string]string{"reason": "x"}, w.closeTok, key); code != http.StatusBadRequest {
			t.Errorf("lift key %q: %d", key, code)
		}
	}
	for name, body := range map[string]any{"unknown field": map[string]any{"starts_at": testfixture.Tomorrow(12).Format(time.RFC3339), "ends_at": testfixture.Tomorrow(13).Format(time.RFC3339), "reason": "x", "extra": 1}, "not json": "{nope", "two objects": `{} {}`, "empty": ""} {
		if code, _ := w.sendBlackout(t, http.MethodPost, blackoutsPath(w.cA1), body, w.closeTok, "black-key-0021"); code != http.StatusBadRequest {
			t.Errorf("%s: %d", name, code)
		}
	}
	if w.blackoutRows(t, w.cA1) != rows {
		t.Fatal("a refused request wrote a blackout")
	}
}

func TestBlackouts_TwoCreatesOverOneSlotNeverOverlapInOccupancy(t *testing.T) {
	w := newBlackoutWorld(t)
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			code, _ := w.sendBlackout(t, http.MethodPost, blackoutsPath(w.cA1), spanBody(testfixture.Tomorrow(12), testfixture.Tomorrow(14), "race"), w.closeTok, "black-key-002"+string(rune('2'+i)))
			codes <- code
		}(i)
	}
	wg.Wait()
	close(codes)
	// Slice 42: the second of two identical creates adds no closed time and is refused (it used to answer 201 with a
	// closure that owned no occupancy); either way the occupancy rows never overlap.
	created, refused := 0, 0
	for c := range codes {
		switch c {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			refused++
		default:
			t.Errorf("a create answered %d", c)
		}
	}
	if created != 1 || refused != 1 {
		t.Errorf("%d created, %d refused; want 1 and 1", created, refused)
	}
	var n int
	if err := w.h.env.Owner.QueryRow(context.Background(), `
SELECT count(*) FROM court_occupancy a JOIN court_occupancy b ON a.court_id = b.court_id AND a.id < b.id AND a.during && b.during WHERE a.court_id = $1`, w.cA1).Scan(&n); err != nil || n != 0 {
		t.Fatalf("overlapping occupancy rows: %d %v", n, err)
	}
}

// Slice 42: a blackout whose whole span other blackouts already block adds no closed time and is refused.

type blackoutRowCounts struct{ rows, occupancy, audit int }

func (w *blackoutWorld) rowCounts(t *testing.T, court string) (c blackoutRowCounts) {
	t.Helper()
	ctx := context.Background()
	for sql, dst := range map[string]*int{
		`SELECT count(*) FROM court_blackouts WHERE court_id = $1`:                                       &c.rows,
		`SELECT count(*) FROM court_occupancy WHERE court_id = $1 AND source_type = 'blackout'`:          &c.occupancy,
		`SELECT count(*) FROM audit_events WHERE action = 'court.blackout' AND detail->>'court_id' = $1`: &c.audit,
	} {
		if err := w.h.env.Owner.QueryRow(ctx, sql, court).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func TestBlackoutRoutes_SameSpanWithANewKeyIs409AlreadyClosedAndWritesNothing(t *testing.T) {
	w := newBlackoutWorld(t)
	span := spanBody(testfixture.Day(5, 8), testfixture.Day(5, 10), "rain")
	if code, body := w.sendBlackout(t, http.MethodPost, blackoutsPath(w.cA1), span, w.closeTok, "black-key-s42a"); code != http.StatusCreated {
		t.Fatalf("first: %d %s", code, body)
	}
	before := w.rowCounts(t, w.cA1)
	code, body := w.sendBlackout(t, http.MethodPost, blackoutsPath(w.cA1), span, w.closeTok, "black-key-s42b")
	wantError(t, "the same span again", code, body, http.StatusConflict, "BLACKOUT_ALREADY_CLOSED", "")
	if after := w.rowCounts(t, w.cA1); after != before {
		t.Fatalf("a refusal wrote rows: %+v -> %+v", before, after)
	}
}

func TestBlackoutRoutes_TwoSimultaneousIdenticalRequestsMakeOneBlackout(t *testing.T) {
	w := newBlackoutWorld(t)
	span := spanBody(testfixture.Day(5, 8), testfixture.Day(5, 10), "rain")
	codes := make(chan int, 2)
	for _, key := range []string{"black-key-race-one", "black-key-race-two"} {
		go func(key string) {
			code, _ := w.sendBlackout(t, http.MethodPost, blackoutsPath(w.cA1), span, w.closeTok, key)
			codes <- code
		}(key)
	}
	a, b := <-codes, <-codes
	if !(a == http.StatusCreated && b == http.StatusConflict) && !(a == http.StatusConflict && b == http.StatusCreated) {
		t.Fatalf("statuses %d %d, want one 201 and one 409", a, b)
	}
	if n := w.blackoutRows(t, w.cA1); n != 1 {
		t.Fatalf("%d blackouts, want 1", n)
	}
}
