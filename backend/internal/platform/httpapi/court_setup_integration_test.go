package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/court"
	"backspin/backend/internal/platform/testdb"
)

// Slice 27: court setup routes (create, edit, status).

type setupWorld struct {
	*writerWorld
	courtsTok, hoursTok, mgr2Tok string
}

func newSetupWorld(t *testing.T) *setupWorld {
	t.Helper()
	w := &setupWorld{writerWorld: newWriterWorld(t)}
	w.h.member(t, w.h.user(t, "courts@example.com"), testdb.OrgA, "staff", w.vA1, []string{"courts.manage"})
	w.h.member(t, w.h.user(t, "hours@example.com"), testdb.OrgA, "staff", w.vA1, []string{"hours.manage"})
	w.h.member(t, w.h.user(t, "mgr2@example.com"), testdb.OrgA, "manager", w.vA2, nil)
	w.courtsTok = w.h.signIn(t, "courts@example.com").Access
	w.hoursTok = w.h.signIn(t, "hours@example.com").Access
	w.mgr2Tok = w.h.signIn(t, "mgr2@example.com").Access
	return w
}

// send is a request with any method and an optional body and key.
func (w *staffWorld) send(t *testing.T, method, path string, body any, tok, key string) (int, []byte) {
	t.Helper()
	var raw string
	switch v := body.(type) {
	case nil:
	case string:
		raw = v
	default:
		b, _ := json.Marshal(v)
		raw = string(b)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(raw))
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
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, out
}

type courtBody struct {
	ID       string  `json:"id"`
	VenueID  string  `json:"venue_id"`
	Name     string  `json:"name"`
	Surface  *string `json:"surface"`
	Capacity *int    `json:"capacity"`
	Status   string  `json:"status"`
}

func parseCourt(t *testing.T, body []byte) courtBody {
	t.Helper()
	var c courtBody
	if err := json.Unmarshal(body, &c); err != nil || c.ID == "" {
		t.Fatalf("not a court: %v: %s", err, body)
	}
	return c
}

func (w *setupWorld) createCourt(t *testing.T, tok, venue, key string, body any) courtBody {
	t.Helper()
	code, b := w.send(t, http.MethodPost, "/api/v1/venues/"+venue+"/courts", body, tok, key)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, b)
	}
	return parseCourt(t, b)
}

const unknownCourt = "00000000-0000-4000-8000-0000000009aa"

func TestCourtSetup_CreateAndEditAsTheFunctionHolder(t *testing.T) {
	w := newSetupWorld(t)
	c := w.createCourt(t, w.courtsTok, w.vA1, "cs-key-00001", map[string]any{"name": "Court 7", "surface": "clay", "capacity": 4})
	if c.Status != "draft" || c.Name != "Court 7" || c.VenueID != w.vA1 || c.Surface == nil || *c.Surface != "clay" || c.Capacity == nil || *c.Capacity != 4 {
		t.Fatalf("created court = %+v", c)
	}
	if w.auditCount(t, "court.create", c.ID) != 1 {
		t.Fatal("no court.create event")
	}
	var actor string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT actor_id::text FROM audit_events WHERE action = 'court.create' AND target_id = $1`, c.ID).Scan(&actor); err != nil || actor != w.userID(t, "courts@example.com") {
		t.Fatalf("the audit actor is %q (%v), want the signed-in user", actor, err)
	}
	code, body := w.send(t, http.MethodPatch, "/api/v1/courts/"+c.ID, map[string]any{"name": "Centre"}, w.courtsTok, "cs-key-00002")
	if code != http.StatusOK {
		t.Fatalf("patch: %d %s", code, body)
	}
	got := parseCourt(t, body)
	if got.Name != "Centre" || got.Surface == nil || *got.Surface != "clay" || got.Capacity == nil || *got.Capacity != 4 || got.Status != "draft" {
		t.Fatalf("after patching only the name: %+v", got)
	}
	if strings.Contains(string(body), "organization") {
		t.Fatalf("the body names an organization: %s", body)
	}
	if w.auditCount(t, "court.update", c.ID) != 1 {
		t.Fatal("no court.update event")
	}
	for name, tok := range map[string]string{"owner": w.owner, "manager": w.mgr1} {
		w.createCourt(t, tok, w.vA1, "cs-key-1"+name, map[string]any{"name": "By " + name})
	}
}

func TestCourtSetup_FunctionsAreSeparate(t *testing.T) {
	w := newSetupWorld(t)
	before := w.denials(t)
	refused := 0
	for name, tok := range map[string]string{"hours only": w.hoursTok, "desk": w.deskStaff, "manager of another venue": w.mgr2Tok} {
		for label, req := range map[string]struct{ method, path string }{
			"create": {http.MethodPost, "/api/v1/venues/" + w.vA1 + "/courts"},
			"patch":  {http.MethodPatch, "/api/v1/courts/" + w.cA1},
			"status": {http.MethodPost, "/api/v1/courts/" + w.cA1 + "/status"},
		} {
			code, body := w.send(t, req.method, req.path, map[string]any{"name": "X", "status": "maintenance"}, tok, "cs-key-sep-1")
			if code != http.StatusForbidden {
				t.Fatalf("%s %s: %d %s", name, label, code, body)
			}
			refused++
		}
	}
	if got := w.denials(t); got != before+refused {
		t.Fatalf("denial events %d -> %d, want +%d", before, got, refused)
	}
	if w.courtStatus(t, w.cA1) != "active" {
		t.Fatal("a refused request changed the court")
	}
}

func (w *staffWorld) courtStatus(t *testing.T, id string) string {
	t.Helper()
	var s string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT status FROM courts WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCourtSetup_OtherOrganizationAndUnknownIdsAnswerIdentically(t *testing.T) {
	w := newSetupWorld(t)
	reqs := func(venue, courtID string) map[string]func() (int, []byte) {
		return map[string]func() (int, []byte){
			"create": func() (int, []byte) {
				return w.send(t, http.MethodPost, "/api/v1/venues/"+venue+"/courts", map[string]any{"name": "Forged"}, w.owner, "cs-key-oo-1")
			},
			"patch": func() (int, []byte) {
				return w.send(t, http.MethodPatch, "/api/v1/courts/"+courtID, map[string]any{"name": "Forged"}, w.owner, "cs-key-oo-2")
			},
			"status": func() (int, []byte) {
				return w.send(t, http.MethodPost, "/api/v1/courts/"+courtID+"/status", map[string]any{"status": "maintenance"}, w.owner, "cs-key-oo-3")
			},
		}
	}
	other, unknown := reqs(w.vB, w.cB), reqs(unknownCourt, unknownCourt)
	for label := range other {
		c1, b1 := other[label]()
		c2, b2 := unknown[label]()
		if c1 != http.StatusNotFound || c2 != http.StatusNotFound {
			t.Fatalf("%s: other organization %d %s, unknown %d %s", label, c1, b1, c2, b2)
		}
		if stable(t, b1) != stable(t, b2) {
			t.Fatalf("%s: the 404 bodies differ", label)
		}
	}
	if w.courtStatus(t, w.cB) != "active" {
		t.Fatal("a forged request changed organization B's court")
	}
	var n int
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM courts WHERE name = 'Forged'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d forged courts (%v)", n, err)
	}
}

func TestCourtSetup_FieldValidation(t *testing.T) {
	w := newSetupWorld(t)
	long := func(n int) string { return strings.Repeat("a", n) }
	type tc struct {
		name, method, path string
		body               any
		status             int
		field              string
	}
	create, patch, status := "/api/v1/venues/"+w.vA1+"/courts", "/api/v1/courts/"+w.cA1, "/api/v1/courts/"+w.cA1+"/status"
	cases := []tc{
		{"blank name", http.MethodPost, create, map[string]any{"name": " "}, 422, "name"},
		{"missing name", http.MethodPost, create, map[string]any{"surface": "hard"}, 422, "name"},
		{"121 char name", http.MethodPost, create, map[string]any{"name": long(121)}, 422, "name"},
		{"capacity 0", http.MethodPost, create, map[string]any{"name": "x", "capacity": 0}, 422, "capacity"},
		{"capacity 101", http.MethodPost, create, map[string]any{"name": "x", "capacity": 101}, 422, "capacity"},
		{"61 char surface", http.MethodPost, create, map[string]any{"name": "x", "surface": long(61)}, 422, "surface"},
		{"unknown field", http.MethodPost, create, `{"name":"x","organization_id":"y"}`, 400, ""},
		{"not json", http.MethodPost, create, `nope`, 400, ""},
		{"patch nothing", http.MethodPatch, patch, map[string]any{}, 422, "request"},
		{"patch blank name", http.MethodPatch, patch, map[string]any{"name": ""}, 422, "name"},
		{"status archived", http.MethodPost, status, map[string]any{"status": "archived"}, 422, "status"},
		{"status draft", http.MethodPost, status, map[string]any{"status": "draft"}, 422, "status"},
		{"status bogus", http.MethodPost, status, map[string]any{"status": "bogus"}, 422, "status"},
		{"status missing", http.MethodPost, status, map[string]any{}, 422, "status"},
	}
	for i, c := range cases {
		code, body := w.send(t, c.method, c.path, c.body, w.owner, "cs-key-val-"+string(rune('a'+i)))
		if code != c.status {
			t.Errorf("%s: %d %s, want %d", c.name, code, body, c.status)
			continue
		}
		if c.field != "" {
			if fe := decodeError(t, body).FieldErrors; len(fe) == 0 || fe[0].Field != c.field {
				t.Errorf("%s: field errors %v, want %s", c.name, fe, c.field)
			}
		}
	}
	if w.courtStatus(t, w.cA1) != "active" {
		t.Fatal("a refused request changed the court")
	}
}

func (w *setupWorld) giveHours(t *testing.T, courtID string) {
	t.Helper()
	ctx := context.Background()
	err := w.h.env.App.WithTenantTx(ctx, w.h.tenant(testdb.OrgA), func(tx pgx.Tx) error {
		var ws []court.Window
		for d := 0; d <= 6; d++ {
			ws = append(ws, court.Window{Weekday: d, Open: "06:00", Close: "22:00"})
		}
		_, err := court.ChangeHours(ctx, tx, w.userID(t, "owner@example.com"), courtID, ws, nil, w.h.opts.Now())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (w *setupWorld) setStatus(t *testing.T, tok, courtID, to, key string) (int, []byte) {
	t.Helper()
	return w.send(t, http.MethodPost, "/api/v1/courts/"+courtID+"/status", map[string]any{"status": to}, tok, key)
}

func TestCourtSetup_StatusFollowsTheMachineAndNamesWhatIsMissing(t *testing.T) {
	w := newSetupWorld(t)
	bare := w.createCourt(t, w.courtsTok, w.vA1, "cs-key-st-01", map[string]any{"name": "Bare"})
	code, body := w.setStatus(t, w.courtsTok, bare.ID, "active", "cs-key-st-02")
	e := decodeError(t, body)
	if code != http.StatusUnprocessableEntity || e.Code != "COURT_NOT_ACTIVATABLE" {
		t.Fatalf("activating a bare court: %d %s", code, body)
	}
	missing := map[string]bool{}
	for _, f := range e.FieldErrors {
		missing[f.Field] = f.Code == "missing"
	}
	for _, want := range []string{"surface", "capacity", "operating_hours"} {
		if !missing[want] {
			t.Errorf("field errors %v lack %s", e.FieldErrors, want)
		}
	}
	if missing["venue_published"] || missing["price_rules"] {
		t.Errorf("the venue is published and priced, field errors %v", e.FieldErrors)
	}
	if w.courtStatus(t, bare.ID) != "draft" {
		t.Fatal("a refused activation changed the status")
	}
	if code, body := w.send(t, http.MethodPatch, "/api/v1/courts/"+bare.ID, map[string]any{"surface": "hard", "capacity": 4}, w.courtsTok, "cs-key-st-03"); code != http.StatusOK {
		t.Fatalf("patch: %d %s", code, body)
	}
	w.giveHours(t, bare.ID)
	for i, to := range []string{"active", "maintenance", "active", "suspended", "active"} {
		code, body := w.setStatus(t, w.courtsTok, bare.ID, to, "cs-key-st-1"+string(rune('0'+i)))
		if code != http.StatusOK || parseCourt(t, body).Status != to {
			t.Fatalf("move to %s: %d %s", to, code, body)
		}
	}
	if w.auditCount(t, "court.status", bare.ID) != 5 {
		t.Fatal("every move must write one court.status event")
	}
	fresh := w.createCourt(t, w.courtsTok, w.vA1, "cs-key-st-20", map[string]any{"name": "Fresh"})
	code, body = w.setStatus(t, w.courtsTok, fresh.ID, "maintenance", "cs-key-st-21")
	if code != http.StatusConflict || decodeError(t, body).Code != "COURT_STATE_CONFLICT" {
		t.Fatalf("draft to maintenance: %d %s", code, body)
	}
}

func TestCourtSetup_MaintenanceKeepsExistingBookings(t *testing.T) {
	w := newSetupWorld(t)
	if code, body := w.setStatus(t, w.owner, w.cA1, "maintenance", "cs-key-mt-01"); code != http.StatusOK {
		t.Fatalf("maintenance: %d %s", code, body)
	}
	if got := w.bookingStatus(t, w.bA1); got != "awaiting_payment" {
		t.Fatalf("the booking became %s", got)
	}
	code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, 8), w.newTok, "cs-hold-00001")
	if code != http.StatusUnprocessableEntity || decodeError(t, body).Code != "COURT_NOT_BOOKABLE" {
		t.Fatalf("a hold on a court in maintenance: %d %s", code, body)
	}
}

func TestCourtSetup_ArchivedCourtCannotBeEdited(t *testing.T) {
	w := newSetupWorld(t)
	err := w.h.env.App.WithTenantTx(context.Background(), w.h.tenant(testdb.OrgA), func(tx pgx.Tx) error {
		return court.SetCourtStatus(context.Background(), tx, w.cA2, court.StatusArchived, time.Now())
	})
	if err != nil {
		t.Fatal(err)
	}
	code, body := w.send(t, http.MethodPatch, "/api/v1/courts/"+w.cA2, map[string]any{"name": "Back"}, w.owner, "cs-key-ar-01")
	if code != http.StatusConflict || decodeError(t, body).Code != "COURT_ARCHIVED" {
		t.Fatalf("editing an archived court: %d %s", code, body)
	}
	code, body = w.setStatus(t, w.owner, w.cA2, "active", "cs-key-ar-02")
	if code != http.StatusConflict || decodeError(t, body).Code != "COURT_STATE_CONFLICT" {
		t.Fatalf("reviving an archived court: %d %s", code, body)
	}
}

// The HTTP layer checks that a key is present but does not store it (see the slice 22 handoff): a repeated create
// with the same key makes a second court. This test names the behavior so that a key store changes it on purpose.
func TestCourtSetup_RepeatedCreateWithTheSameKeyMakesASecondCourt(t *testing.T) {
	w := newSetupWorld(t)
	a := w.createCourt(t, w.owner, w.vA1, "cs-key-rp-01", map[string]any{"name": "Twice"})
	b := w.createCourt(t, w.owner, w.vA1, "cs-key-rp-01", map[string]any{"name": "Twice"})
	if a.ID == b.ID {
		t.Fatal("the same court came back: a key store exists now, so update this test and the handoff")
	}
}

func TestCourtSetup_EveryWriteNeedsAnIdempotencyKey(t *testing.T) {
	w := newSetupWorld(t)
	for label, req := range map[string]struct {
		method, path string
		body         any
	}{
		"create": {http.MethodPost, "/api/v1/venues/" + w.vA1 + "/courts", map[string]any{"name": "K"}},
		"patch":  {http.MethodPatch, "/api/v1/courts/" + w.cA1, map[string]any{"name": "K"}},
		"status": {http.MethodPost, "/api/v1/courts/" + w.cA1 + "/status", map[string]any{"status": "maintenance"}},
	} {
		for _, key := range []string{"", "short-7"} {
			if code, body := w.send(t, req.method, req.path, req.body, w.owner, key); code != http.StatusBadRequest {
				t.Errorf("%s with key %q: %d %s", label, key, code, body)
			}
		}
	}
	if w.courtStatus(t, w.cA1) != "active" {
		t.Fatal("a refused request changed the court")
	}
}
