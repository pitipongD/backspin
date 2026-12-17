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

	"backspin/backend/internal/membership"
	"backspin/backend/internal/platform/testdb"
)

// Slice 30: the organization owner creates a venue; the owner or that venue's manager lists, reads, edits, submits,
// publishes and unpublishes it. Approval is not built: tests move a venue to `approved` with the owner connection.

type venueWorld struct {
	*writerWorld
	ownerB, mgrA2, allFns, revoked string // tokens
	revokedMembership              string
}

func newVenueWorld(t *testing.T) *venueWorld {
	t.Helper()
	w := &venueWorld{writerWorld: newWriterWorld(t)}
	h := w.h
	h.member(t, h.user(t, "ownerb-venue@example.com"), testdb.OrgB, "owner", "", nil)
	h.member(t, h.user(t, "mgra2-venue@example.com"), testdb.OrgA, "manager", w.vA2, nil)
	h.member(t, h.user(t, "allfns-venue@example.com"), testdb.OrgA, "staff", w.vA1, membership.Functions())
	h.member(t, h.user(t, "revoked-venue@example.com"), testdb.OrgA, "manager", w.vA1, nil)
	w.ownerB = h.signIn(t, "ownerb-venue@example.com").Access
	w.mgrA2 = h.signIn(t, "mgra2-venue@example.com").Access
	w.allFns = h.signIn(t, "allfns-venue@example.com").Access
	w.revoked = h.signIn(t, "revoked-venue@example.com").Access
	return w
}

func (w *venueWorld) send(t *testing.T, method, path string, body any, tok, key string) (int, []byte) {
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
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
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

type venueOut struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
	Status   string `json:"status"`
	Version  int    `json:"version"`
	Policy   struct {
		SlotMinutes        int `json:"slot_minutes"`
		BookingHorizonDays int `json:"booking_horizon_days"`
		HoldTTLSeconds     int `json:"hold_ttl_seconds"`
		BufferMinutes      int `json:"buffer_minutes"`
	} `json:"policy"`
}

func venueCreatePath(org string) string { return "/api/v1/organizations/" + org + "/venues" }

func venueCreateBody(name string) map[string]any {
	return map[string]any{"name": name, "timezone": "Asia/Bangkok",
		"policy": map[string]any{"slot_minutes": 60, "booking_horizon_days": 14, "hold_ttl_seconds": 900, "buffer_minutes": 0}}
}

func venueDecode(t *testing.T, code int, body []byte, want int) venueOut {
	t.Helper()
	var v venueOut
	if err := json.Unmarshal(body, &v); code != want || err != nil || v.ID == "" {
		t.Fatalf("status %d (want %d): %s %v", code, want, body, err)
	}
	return v
}

func (w *venueWorld) create(t *testing.T, key, name string) venueOut {
	t.Helper()
	code, body := w.send(t, http.MethodPost, venueCreatePath(testdb.OrgA), venueCreateBody(name), w.owner, key)
	return venueDecode(t, code, body, http.StatusCreated)
}

func (w *venueWorld) get(t *testing.T, id, tok string) venueOut {
	t.Helper()
	code, body := w.send(t, http.MethodGet, "/api/v1/staff/venues/"+id, nil, tok, "")
	return venueDecode(t, code, body, http.StatusOK)
}

func (w *venueWorld) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	if _, err := w.h.env.Owner.Exec(context.Background(), q, args...); err != nil {
		t.Fatal(err)
	}
}

func (w *venueWorld) addCourt(t *testing.T, venue, status string) {
	t.Helper()
	w.exec(t, `INSERT INTO courts (venue_id, organization_id, name, status) VALUES ($1, $2, 'C', $3)`, venue, testdb.OrgA, status)
}

func (w *venueWorld) venueCount(t *testing.T) (n int) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM venues`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func (w *venueWorld) audit(t *testing.T, action, target string) (n int) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE action = $1 AND target_id = $2`, action, target).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func TestVenues_OwnerCreatesDraftWithPolicy(t *testing.T) {
	w := newVenueWorld(t)
	v := w.create(t, "venue-key-0001", "  Troops Annex ")
	if v.Status != "draft" || v.Version != 1 || v.Name != "Troops Annex" || v.Timezone != "Asia/Bangkok" ||
		v.Policy.SlotMinutes != 60 || v.Policy.BookingHorizonDays != 14 || v.Policy.HoldTTLSeconds != 900 || v.Policy.BufferMinutes != 0 {
		t.Fatalf("venue: %+v", v)
	}
	var who string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT actor_id::text FROM audit_events WHERE action = 'venue.create' AND target_id = $1`, v.ID).Scan(&who); err != nil || who != w.userID(t, "owner@example.com") {
		t.Fatalf("audit actor: %s %v", who, err)
	}
	if got := w.get(t, v.ID, w.owner); got.ID != v.ID || got.Policy.SlotMinutes != 60 {
		t.Fatalf("get: %+v", got)
	}
}

func TestVenues_CreateNamingAnotherOrganizationIsDenied(t *testing.T) {
	w := newVenueWorld(t)
	rows, before := w.venueCount(t), w.denials(t)
	n := 0
	for name, c := range map[string]struct {
		tok  string
		path string
	}{
		"owner names another organization": {w.owner, venueCreatePath(testdb.OrgB)},
		"owner names an unknown one":       {w.owner, venueCreatePath("c0000000-0000-4000-8000-0000000009ef")},
		"malformed organization id":        {w.owner, venueCreatePath("not-a-uuid")},
		"manager is not an owner":          {w.mgr1, venueCreatePath(testdb.OrgA)},
		"staff holding every function":     {w.allFns, venueCreatePath(testdb.OrgA)},
		"owner of the other organization":  {w.ownerB, venueCreatePath(testdb.OrgA)},
	} {
		code, body := w.send(t, http.MethodPost, c.path, venueCreateBody("X"), c.tok, "venue-key-0002")
		if code != http.StatusForbidden {
			t.Errorf("%s: %d %s", name, code, body)
		}
		n++
	}
	// a body that names an organization is refused as an unknown field, never used
	if code, _ := w.send(t, http.MethodPost, venueCreatePath(testdb.OrgA), map[string]any{"organization_id": testdb.OrgB, "name": "X", "timezone": "Asia/Bangkok", "policy": venueCreateBody("")["policy"]}, w.owner, "venue-key-0002"); code != http.StatusBadRequest {
		t.Errorf("organization_id in the body: %d", code)
	}
	if d := w.denials(t) - before; d != n {
		t.Errorf("denial events %d, want %d", d, n)
	}
	if w.venueCount(t) != rows {
		t.Fatal("a denied create wrote a venue")
	}
	if code, _ := w.send(t, http.MethodPost, venueCreatePath(testdb.OrgA), venueCreateBody("X"), "", "venue-key-0003"); code != http.StatusUnauthorized {
		t.Errorf("unauthenticated: %d", code)
	}
}

func TestVenues_RolesMatrix(t *testing.T) {
	w := newVenueWorld(t)
	id := w.vA1
	w.exec(t, `UPDATE memberships SET status = 'revoked', revoked_at = now(), revoked_by = user_id WHERE user_id = $1`, w.userID(t, "revoked-venue@example.com"))
	type rq struct {
		method, path string
		body         any
	}
	reqs := []rq{
		{http.MethodGet, "/api/v1/staff/venues/" + id, nil},
		{http.MethodPatch, "/api/v1/venues/" + id, map[string]any{"version": 1, "name": "Nope"}},
		{http.MethodPost, "/api/v1/venues/" + id + "/submit", map[string]any{}},
		{http.MethodPost, "/api/v1/venues/" + id + "/publish", map[string]any{}},
		{http.MethodPost, "/api/v1/venues/" + id + "/unpublish", map[string]any{}},
	}
	before := w.denials(t)
	n := 0
	// holders of a membership in the organization who lack the role are refused with 403
	for name, tok := range map[string]string{"manager of the other venue": w.mgrA2, "staff holding every function": w.allFns, "desk staff": w.deskStaff} {
		for _, r := range reqs {
			if code, body := w.send(t, r.method, r.path, r.body, tok, "venue-key-0004"); code != http.StatusForbidden {
				t.Errorf("%s %s %s: %d %s", name, r.method, r.path, code, body)
			}
			n++
		}
	}
	// a revoked manager and a user with no grant have no tenant at all: the venue is invisible to them (404, as on
	// every other staff route) and the attempt is still recorded
	for name, tok := range map[string]string{"revoked manager": w.revoked, "no grant": w.noGrant} {
		for _, r := range reqs {
			if code, body := w.send(t, r.method, r.path, r.body, tok, "venue-key-0004"); code != http.StatusNotFound {
				t.Errorf("%s %s %s: %d %s", name, r.method, r.path, code, body)
			}
			n++
		}
	}
	if d := w.denials(t) - before; d != n {
		t.Errorf("denial events %d, want %d", d, n)
	}
	for _, r := range reqs {
		if code, _ := w.send(t, r.method, r.path, r.body, "", "venue-key-0005"); code != http.StatusUnauthorized {
			t.Errorf("unauthenticated %s %s: %d", r.method, r.path, code)
		}
	}
	for name, tok := range map[string]string{"owner": w.owner, "manager of the venue": w.mgr1} {
		if code, body := w.send(t, http.MethodGet, "/api/v1/staff/venues/"+id, nil, tok, ""); code != http.StatusOK {
			t.Errorf("%s may read: %d %s", name, code, body)
		}
	}
	if got := w.get(t, id, w.owner); got.Name == "Nope" {
		t.Fatal("a denied edit changed the venue")
	}
}

func TestVenues_ForeignAndUnknownAre404(t *testing.T) {
	w := newVenueWorld(t)
	unknown := "c0000000-0000-4000-8000-0000000009ee"
	var ref string
	for _, id := range []string{w.vB, unknown, "not-a-uuid"} {
		for _, r := range []struct {
			method, suffix string
			body           any
		}{{http.MethodGet, "", nil}, {http.MethodPatch, "", map[string]any{"version": 1, "name": "x"}}, {http.MethodPost, "/submit", map[string]any{}}, {http.MethodPost, "/publish", map[string]any{}}, {http.MethodPost, "/unpublish", map[string]any{}}} {
			base := "/api/v1/venues/"
			if r.method == http.MethodGet {
				base = "/api/v1/staff/venues/"
			}
			code, body := w.send(t, r.method, base+id+r.suffix, r.body, w.owner, "venue-key-0006")
			if code != http.StatusNotFound {
				t.Fatalf("%s %s %s: %d %s", r.method, id, r.suffix, code, body)
			}
			if ref == "" {
				ref = stable(t, body)
			} else if stable(t, body) != ref {
				t.Errorf("404 bodies differ for %s %s", r.method, id)
			}
		}
	}
	if got := w.get(t, w.vA1, w.owner); got.Version != 1 {
		t.Fatalf("version %d: a refused request wrote", got.Version)
	}
}

func TestVenues_ListAndGet(t *testing.T) {
	w := newVenueWorld(t)
	extra := w.create(t, "venue-key-0007", "Aaa First")
	list := func(tok string) []venueOut {
		code, body := w.send(t, http.MethodGet, "/api/v1/staff/venues", nil, tok, "")
		var out struct {
			Items []venueOut `json:"items"`
		}
		if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil {
			t.Fatalf("list: %d %s %v", code, body, err)
		}
		return out.Items
	}
	items := list(w.owner)
	ids := map[string]bool{}
	for _, v := range items {
		ids[v.ID] = true
	}
	if len(items) != 3 || !ids[w.vA1] || !ids[w.vA2] || !ids[extra.ID] || items[0].ID != extra.ID || ids[w.vB] {
		t.Fatalf("owner list: %+v", items)
	}
	if items := list(w.mgr1); len(items) != 1 || items[0].ID != w.vA1 {
		t.Fatalf("manager list: %+v", items)
	}
	if items := list(w.ownerB); len(items) != 1 || items[0].ID != w.vB {
		t.Fatalf("other organization list: %+v", items)
	}
	if items := list(w.allFns); len(items) != 0 {
		t.Fatalf("staff list must be empty: %+v", items)
	}
	if items := list(w.revoked); len(items) != 1 {
		// the revoked token still belongs to an active manager here (revocation happens in another test)
		t.Fatalf("manager list: %+v", items)
	}
}

func TestVenues_ValidationBounds(t *testing.T) {
	w := newVenueWorld(t)
	rows := w.venueCount(t)
	pol := func(k string, v any) map[string]any {
		p := map[string]any{"slot_minutes": 60, "booking_horizon_days": 14, "hold_ttl_seconds": 900, "buffer_minutes": 0}
		p[k] = v
		return p
	}
	post := func(mut func(m map[string]any)) map[string]any {
		m := venueCreateBody("Valid")
		mut(m)
		return m
	}
	for name, c := range map[string]struct {
		body  map[string]any
		field string
	}{
		"name missing":     {post(func(m map[string]any) { delete(m, "name") }), "name"},
		"name blank":       {post(func(m map[string]any) { m["name"] = "   " }), "name"},
		"name 121":         {post(func(m map[string]any) { m["name"] = strings.Repeat("x", 121) }), "name"},
		"timezone missing": {post(func(m map[string]any) { delete(m, "timezone") }), "timezone"},
		"timezone Local":   {post(func(m map[string]any) { m["timezone"] = "Local" }), "timezone"},
		"policy missing":   {post(func(m map[string]any) { delete(m, "policy") }), "policy"},
		"slot 14":          {post(func(m map[string]any) { m["policy"] = pol("slot_minutes", 14) }), "slot_minutes"},
		"horizon 366":      {post(func(m map[string]any) { m["policy"] = pol("booking_horizon_days", 366) }), "booking_horizon_days"},
		"ttl 59":           {post(func(m map[string]any) { m["policy"] = pol("hold_ttl_seconds", 59) }), "hold_ttl_seconds"},
		"buffer 121":       {post(func(m map[string]any) { m["policy"] = pol("buffer_minutes", 121) }), "buffer_minutes"},
		"buffer missing":   {post(func(m map[string]any) { p := pol("x", 1); delete(p, "buffer_minutes"); delete(p, "x"); m["policy"] = p }), "buffer_minutes"},
	} {
		code, body := w.send(t, http.MethodPost, venueCreatePath(testdb.OrgA), c.body, w.owner, "venue-key-0008")
		wantError(t, name, code, body, http.StatusUnprocessableEntity, "VALIDATION_FAILED", c.field)
	}
	if code, _ := w.send(t, http.MethodPost, venueCreatePath(testdb.OrgA), post(func(m map[string]any) { m["extra"] = 1 }), w.owner, "venue-key-0009"); code != http.StatusBadRequest {
		t.Errorf("unknown field: %d", code)
	}
	if w.venueCount(t) != rows {
		t.Fatal("a refused create wrote a venue")
	}
	v := w.create(t, "venue-key-0010", "Patch Me")
	patch := func(m map[string]any) (int, []byte) {
		return w.send(t, http.MethodPatch, "/api/v1/venues/"+v.ID, m, w.owner, "venue-key-0011")
	}
	for name, c := range map[string]struct {
		body  map[string]any
		field string
	}{
		"version missing":   {map[string]any{"name": "x"}, "version"},
		"version zero":      {map[string]any{"version": 0, "name": "x"}, "version"},
		"nothing to change": {map[string]any{"version": 1}, "request"},
		"name blank":        {map[string]any{"version": 1, "name": " "}, "name"},
		"slot 241":          {map[string]any{"version": 1, "slot_minutes": 241}, "slot_minutes"},
		"horizon 0":         {map[string]any{"version": 1, "booking_horizon_days": 0}, "booking_horizon_days"},
		"ttl 3601":          {map[string]any{"version": 1, "hold_ttl_seconds": 3601}, "hold_ttl_seconds"},
		"buffer -1":         {map[string]any{"version": 1, "buffer_minutes": -1}, "buffer_minutes"},
	} {
		code, body := patch(c.body)
		wantError(t, name, code, body, http.StatusUnprocessableEntity, "VALIDATION_FAILED", c.field)
	}
	if code, _ := patch(map[string]any{"version": 1, "name": "x", "status": "published"}); code != http.StatusBadRequest {
		t.Errorf("a client may not send status: %d", code)
	}
	if got := w.get(t, v.ID, w.owner); got.Version != 1 || got.Name != "Patch Me" {
		t.Fatalf("refused edits changed the venue: %+v", got)
	}
	code, body := patch(map[string]any{"version": 1, "name": "Patched", "slot_minutes": 30})
	if got := venueDecode(t, code, body, http.StatusOK); got.Version != 2 || got.Name != "Patched" || got.Policy.SlotMinutes != 30 || got.Policy.HoldTTLSeconds != 900 {
		t.Fatalf("patched: %+v", got)
	}
}

func TestVenues_TimezoneRules(t *testing.T) {
	w := newVenueWorld(t)
	v := w.create(t, "venue-key-0012", "Zone Venue")
	version := 1
	for _, bad := range []string{"", "Local", "../x", "Asia/Bangkok ", strings.Repeat("a", 500), "asia/bangkok_nowhere"} {
		code, body := w.send(t, http.MethodPatch, "/api/v1/venues/"+v.ID, map[string]any{"version": version, "timezone": bad}, w.owner, "venue-key-0013")
		wantError(t, "timezone "+bad[:min(len(bad), 12)], code, body, http.StatusUnprocessableEntity, "VALIDATION_FAILED", "timezone")
	}
	code, body := w.send(t, http.MethodPatch, "/api/v1/venues/"+v.ID, map[string]any{"version": version, "timezone": "Asia/Tokyo"}, w.owner, "venue-key-0014")
	if got := venueDecode(t, code, body, http.StatusOK); got.Timezone != "Asia/Tokyo" {
		t.Fatalf("draft timezone edit: %+v", got)
	}
	version++
	w.exec(t, `UPDATE venues SET status = 'approved' WHERE id = $1`, v.ID)
	code, body = w.send(t, http.MethodPatch, "/api/v1/venues/"+v.ID, map[string]any{"version": version, "timezone": "Asia/Bangkok"}, w.owner, "venue-key-0015")
	wantError(t, "timezone after approval", code, body, http.StatusConflict, "VENUE_STATE_CONFLICT", "")
	code, body = w.send(t, http.MethodPatch, "/api/v1/venues/"+v.ID, map[string]any{"version": version, "name": "Renamed while approved"}, w.owner, "venue-key-0016")
	if got := venueDecode(t, code, body, http.StatusOK); got.Status != "approved" || got.Name != "Renamed while approved" {
		t.Fatalf("name edit while approved: %+v", got)
	}
}

func TestVenues_ParallelEditsOneWins(t *testing.T) {
	w := newVenueWorld(t)
	v := w.create(t, "venue-key-0017", "Race Venue")
	var wg sync.WaitGroup
	codes := make(chan int, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			code, _ := w.send(t, http.MethodPatch, "/api/v1/venues/"+v.ID, map[string]any{"version": 1, "name": "Race " + string(rune('A'+i))}, w.owner, freshKey("venue-race"))
			codes <- code
		}(i)
	}
	wg.Wait()
	close(codes)
	ok, conflict := 0, 0
	for c := range codes {
		switch c {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		default:
			t.Errorf("unexpected status %d", c)
		}
	}
	if ok != 1 || conflict != 5 {
		t.Fatalf("winners %d, conflicts %d", ok, conflict)
	}
	if got := w.get(t, v.ID, w.owner); got.Version != 2 {
		t.Fatalf("version %d", got.Version)
	}
	if n := w.audit(t, "venue.edit", v.ID); n != 1 {
		t.Fatalf("%d edit events", n)
	}
	code, body := w.send(t, http.MethodPatch, "/api/v1/venues/"+v.ID, map[string]any{"version": 1, "name": "Late"}, w.owner, "venue-key-0019")
	wantError(t, "stale version", code, body, http.StatusConflict, "VERSION_CONFLICT", "")
}

func TestVenues_ReadinessGates(t *testing.T) {
	w := newVenueWorld(t)
	v := w.create(t, "venue-key-0020", "Ready Venue")
	post := func(suffix string) (int, []byte) {
		return w.send(t, http.MethodPost, "/api/v1/venues/"+v.ID+suffix, map[string]any{}, w.owner, freshKey("venue-step"))
	}
	unchanged := func(status string) {
		t.Helper()
		if got := w.get(t, v.ID, w.owner); got.Status != status || got.Version != 1 && status == "draft" {
			t.Fatalf("a refused request changed the venue: %+v", got)
		}
	}
	code, body := post("/submit")
	wantError(t, "submit without courts", code, body, http.StatusUnprocessableEntity, "VENUE_NOT_READY", "courts")
	w.addCourt(t, v.ID, "archived")
	code, body = post("/submit")
	wantError(t, "submit with only an archived court", code, body, http.StatusUnprocessableEntity, "VENUE_NOT_READY", "courts")
	unchanged("draft")
	w.addCourt(t, v.ID, "draft")
	code, body = post("/submit")
	if got := venueDecode(t, code, body, http.StatusOK); got.Status != "pending_review" || got.Version != 2 {
		t.Fatalf("submit: %+v", got)
	}
	w.exec(t, `UPDATE venues SET status = 'approved' WHERE id = $1`, v.ID)
	code, body = post("/publish")
	wantError(t, "publish with no active court", code, body, http.StatusUnprocessableEntity, "VENUE_NOT_READY", "active_court")
	w.addCourt(t, v.ID, "maintenance")
	code, body = post("/publish")
	wantError(t, "publish with only a maintenance court", code, body, http.StatusUnprocessableEntity, "VENUE_NOT_READY", "active_court")
	if got := w.get(t, v.ID, w.owner); got.Status != "approved" || got.Version != 2 {
		t.Fatalf("a refused publish changed the venue: %+v", got)
	}
	w.addCourt(t, v.ID, "active")
	code, body = post("/publish")
	if got := venueDecode(t, code, body, http.StatusOK); got.Status != "published" || got.Version != 3 {
		t.Fatalf("publish: %+v", got)
	}
}

func TestVenues_SubmitPublishUnpublishLifecycle(t *testing.T) {
	w := newVenueWorld(t)
	v := w.create(t, "venue-key-0022", "Lifecycle Venue")
	w.addCourt(t, v.ID, "active")
	step := func(suffix, tok string, want int) venueOut {
		t.Helper()
		code, body := w.send(t, http.MethodPost, "/api/v1/venues/"+v.ID+suffix, map[string]any{}, tok, freshKey("venue-step"))
		if want != http.StatusOK {
			wantError(t, suffix, code, body, want, "VENUE_STATE_CONFLICT", "")
			return venueOut{}
		}
		return venueDecode(t, code, body, want)
	}
	step("/publish", w.owner, http.StatusConflict)   // a draft is not publishable
	step("/unpublish", w.owner, http.StatusConflict) // nor unpublishable
	if got := step("/submit", w.owner, http.StatusOK); got.Status != "pending_review" || got.Version != 2 {
		t.Fatalf("submit: %+v", got)
	}
	step("/submit", w.owner, http.StatusConflict)
	step("/publish", w.owner, http.StatusConflict) // approval is a platform step: not reachable here
	w.exec(t, `UPDATE venues SET status = 'approved' WHERE id = $1`, v.ID)
	if got := step("/publish", w.owner, http.StatusOK); got.Status != "published" || got.Version != 3 {
		t.Fatalf("publish: %+v", got)
	}
	if got := step("/unpublish", w.owner, http.StatusOK); got.Status != "unpublished" || got.Version != 4 {
		t.Fatalf("unpublish: %+v", got)
	}
	if got := step("/publish", w.owner, http.StatusOK); got.Status != "published" || got.Version != 5 {
		t.Fatalf("republish: %+v", got)
	}
	for action, want := range map[string]int{"venue.create": 1, "venue.submit": 1, "venue.publish": 2, "venue.unpublish": 1} {
		if n := w.audit(t, action, v.ID); n != want {
			t.Errorf("%s: %d events, want %d", action, n, want)
		}
	}
	// the manager of a venue runs the same actions on it
	if got := w.mgrStep(t, w.vA1, "/unpublish"); got.Status != "unpublished" {
		t.Fatalf("manager unpublish: %+v", got)
	}
	if got := w.mgrStep(t, w.vA1, "/publish"); got.Status != "published" {
		t.Fatalf("manager publish: %+v", got)
	}
}

func (w *venueWorld) mgrStep(t *testing.T, venue, suffix string) venueOut {
	t.Helper()
	code, body := w.send(t, http.MethodPost, "/api/v1/venues/"+venue+suffix, map[string]any{}, w.mgr1, freshKey("venue-step"))
	return venueDecode(t, code, body, http.StatusOK)
}

func TestVenues_PublishAndUnpublishDecideBookability(t *testing.T) {
	w := newVenueWorld(t)
	if code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, 13), w.newTok, "venue-hold-0001"); code != http.StatusCreated {
		t.Fatalf("setup: a published venue takes holds: %d %s", code, body)
	}
	if got := w.mgrStep(t, w.vA1, "/unpublish"); got.Status != "unpublished" {
		t.Fatalf("unpublish: %+v", got)
	}
	code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, 15), w.newTok, "venue-hold-0002")
	wantError(t, "hold on an unpublished venue", code, body, http.StatusUnprocessableEntity, "COURT_NOT_BOOKABLE", "")
	if got := w.mgrStep(t, w.vA1, "/publish"); got.Status != "published" {
		t.Fatalf("publish: %+v", got)
	}
	if code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, 15), w.newTok, "venue-hold-0003"); code != http.StatusCreated {
		t.Fatalf("a republished venue takes holds again: %d %s", code, body)
	}
}

func TestVenues_EveryWriteNeedsAnIdempotencyKey(t *testing.T) {
	w := newVenueWorld(t)
	v := w.create(t, "venue-key-0026", "Key Venue")
	rows := w.venueCount(t)
	for _, key := range []string{"", "short"} {
		for _, r := range []struct {
			method, path string
			body         any
		}{
			{http.MethodPost, venueCreatePath(testdb.OrgA), venueCreateBody("No Key")},
			{http.MethodPatch, "/api/v1/venues/" + v.ID, map[string]any{"version": 1, "name": "No Key"}},
			{http.MethodPost, "/api/v1/venues/" + v.ID + "/submit", map[string]any{}},
			{http.MethodPost, "/api/v1/venues/" + v.ID + "/publish", map[string]any{}},
			{http.MethodPost, "/api/v1/venues/" + v.ID + "/unpublish", map[string]any{}},
		} {
			if code, _ := w.send(t, r.method, r.path, r.body, w.owner, key); code != http.StatusBadRequest {
				t.Errorf("%s %s key %q: %d", r.method, r.path, key, code)
			}
		}
	}
	if w.venueCount(t) != rows {
		t.Fatal("a refused request wrote a venue")
	}
	if got := w.get(t, v.ID, w.owner); got.Version != 1 || got.Status != "draft" || got.Name != "Key Venue" {
		t.Fatalf("a refused request changed the venue: %+v", got)
	}
}
