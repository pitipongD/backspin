package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

const guardedPath = "/api/v1/test/orgs/:org/venues/:venue/bookings"

func guardedURL(org, venue string) string {
	return "/api/v1/test/orgs/" + org + "/venues/" + venue + "/bookings"
}

func (h *authHarness) guarded(function string) {
	h.app.Get(guardedPath, Authenticator(h.opts), RequireFunction(h.opts, function, func(c fiber.Ctx) (string, string) {
		return c.Params("org"), c.Params("venue")
	}), func(c fiber.Ctx) error { return c.SendString("ok") })
}

func (h *authHarness) denials(t *testing.T) int {
	t.Helper()
	var n int
	if err := h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM security_events WHERE kind = 'authz.denied'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

type guardWorld struct {
	h                     *authHarness
	v1, v2, vB            string
	owner, mgr, staff, no string // access tokens
}

func newGuardWorld(t *testing.T) *guardWorld {
	t.Helper()
	h := newAuthHarness(t)
	h.guarded("bookings.view")
	f1 := testfixture.New(t, h.env, testdb.OrgA, testfixture.DefaultPolicy())
	f2 := testfixture.New(t, h.env, testdb.OrgA, testfixture.DefaultPolicy())
	fB := testfixture.New(t, h.env, testdb.OrgB, testfixture.DefaultPolicy())
	w := &guardWorld{h: h, v1: f1.Venue.ID, v2: f2.Venue.ID, vB: fB.Venue.ID}
	h.member(t, h.user(t, "owner@example.com"), testdb.OrgA, "owner", "", nil)
	h.member(t, h.user(t, "mgr@example.com"), testdb.OrgA, "manager", w.v1, nil)
	h.member(t, h.user(t, "staff@example.com"), testdb.OrgA, "staff", w.v1, []string{"bookings.view"})
	h.user(t, "none@example.com")
	w.owner, w.mgr = h.signIn(t, "owner@example.com").Access, h.signIn(t, "mgr@example.com").Access
	w.staff, w.no = h.signIn(t, "staff@example.com").Access, h.signIn(t, "none@example.com").Access
	return w
}

// @T1-AC-002
func TestGuard_AllowsAnOwnerManagerAndGrantedStaff(t *testing.T) {
	w := newGuardWorld(t)
	for name, tok := range map[string]string{"owner": w.owner, "manager": w.mgr, "staff": w.staff} {
		if resp, body := do(t, w.h.app, http.MethodGet, guardedURL(testdb.OrgA, w.v1), bearer(tok)); resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", name, resp.StatusCode, body)
		}
	}
	if n := w.h.denials(t); n != 0 {
		t.Fatalf("allowed requests wrote %d denial events", n)
	}
}

// @T1-AC-003
func TestGuard_RefusesAndRecordsEachDenial(t *testing.T) {
	w := newGuardWorld(t)
	past := time.Now().Add(-time.Hour)
	if _, err := w.h.env.Owner.Exec(context.Background(),
		`UPDATE memberships SET expires_at = $1 WHERE user_id = (SELECT id FROM users WHERE email_normalized = 'staff@example.com')`, past); err != nil {
		t.Fatal(err)
	}
	cases := []struct{ name, tok, org, venue string }{
		{"no membership", w.no, testdb.OrgA, w.v1},
		{"manager, other venue", w.mgr, testdb.OrgA, w.v2},
		{"expired staff", w.staff, testdb.OrgA, w.v1},
		{"owner of A, venue of B", w.owner, testdb.OrgA, w.vB},
		{"owner of A, path names B", w.owner, testdb.OrgB, w.vB},
		{"malformed organization", w.owner, "not-a-uuid", w.v1},
		{"malformed venue", w.owner, testdb.OrgA, "not-a-uuid"},
	}
	var first string
	for i, c := range cases {
		resp, body := do(t, w.h.app, http.MethodGet, guardedURL(c.org, c.venue), bearer(c.tok))
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s: got %d %s", c.name, resp.StatusCode, body)
		}
		if got := stable(t, body); first == "" {
			first = got
		} else if got != first {
			t.Fatalf("%s: the 403 body differs", c.name)
		}
		if n := w.h.denials(t); n != i+1 {
			t.Fatalf("%s: %d denial events, want %d", c.name, n, i+1)
		}
	}
}

func TestGuard_WrongFunctionIsDenied(t *testing.T) {
	w := newGuardWorld(t)
	w.h.app.Get("/api/v1/test/finance/:org/:venue", Authenticator(w.h.opts), RequireFunction(w.h.opts, "finance.view", func(c fiber.Ctx) (string, string) {
		return c.Params("org"), c.Params("venue")
	}), func(c fiber.Ctx) error { return c.SendString("ok") })
	if resp, _ := do(t, w.h.app, http.MethodGet, "/api/v1/test/finance/"+testdb.OrgA+"/"+w.v1, bearer(w.staff)); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("staff without finance.view got %d", resp.StatusCode)
	}
	if resp, _ := do(t, w.h.app, http.MethodGet, "/api/v1/test/finance/"+testdb.OrgA+"/"+w.v1, bearer(w.owner)); resp.StatusCode != http.StatusOK {
		t.Fatalf("owner got %d", resp.StatusCode)
	}
}

func TestGuard_DeniedEventHoldsNoSecrets(t *testing.T) {
	w := newGuardWorld(t)
	do(t, w.h.app, http.MethodGet, guardedURL(testdb.OrgA, w.v2), bearer(w.mgr))
	var detail []byte
	var kind, source string
	var uid, sid *string
	if err := w.h.env.Owner.QueryRow(context.Background(),
		`SELECT kind, user_id::text, session_id::text, source, detail FROM security_events WHERE kind = 'authz.denied'`).Scan(&kind, &uid, &sid, &source, &detail); err != nil {
		t.Fatal(err)
	}
	if uid == nil || sid == nil {
		t.Fatal("the event must name the user and the session")
	}
	var m map[string]string
	if err := json.Unmarshal(detail, &m); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"correlation_id", "function", "organization_id", "route", "venue_id"}
	if len(keys) != len(want) {
		t.Fatalf("detail keys %v", keys)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("detail keys %v", keys)
		}
	}
	if m["function"] != "bookings.view" || m["venue_id"] != w.v2 || m["organization_id"] != testdb.OrgA || m["route"] != guardedPath || m["correlation_id"] == "" {
		t.Fatalf("detail %v", m)
	}
	for _, v := range m {
		if v == w.mgr {
			t.Fatal("the token is in the event")
		}
	}
}

func TestGuard_UnauthenticatedWritesNoEvent(t *testing.T) {
	w := newGuardWorld(t)
	for _, hdr := range []map[string]string{nil, bearer("junk")} {
		if resp, _ := do(t, w.h.app, http.MethodGet, guardedURL(testdb.OrgA, w.v1), hdr); resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("got %d", resp.StatusCode)
		}
	}
	if n := w.h.denials(t); n != 0 {
		t.Fatalf("%d denial events for unauthenticated requests", n)
	}
}

// @T1-AC-077
func TestGuard_RevokedMembershipDeniesOnTheNextRequest(t *testing.T) {
	w := newGuardWorld(t)
	if resp, _ := do(t, w.h.app, http.MethodGet, guardedURL(testdb.OrgA, w.v1), bearer(w.mgr)); resp.StatusCode != http.StatusOK {
		t.Fatal("must be allowed before revocation")
	}
	if _, err := w.h.env.Owner.Exec(context.Background(),
		`UPDATE memberships SET status = 'revoked', revoked_at = now(), revoked_by = user_id WHERE role = 'manager'`); err != nil {
		t.Fatal(err)
	}
	if resp, _ := do(t, w.h.app, http.MethodGet, guardedURL(testdb.OrgA, w.v1), bearer(w.mgr)); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("revoked manager got %d", resp.StatusCode)
	}
	_ = pgx.ErrNoRows
}
