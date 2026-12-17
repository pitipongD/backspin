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

// Slice 46: the member list of an organization, scoped by what the caller may manage.

type membersOut struct {
	Members []struct {
		ID        string   `json:"id"`
		UserID    string   `json:"user_id"`
		Email     string   `json:"email"`
		Role      string   `json:"role"`
		VenueID   string   `json:"venue_id"`
		Functions []string `json:"functions"`
		GrantedAt string   `json:"granted_at"`
		ExpiresAt *string  `json:"expires_at"`
	} `json:"members"`
}

func membersPath(org string) string { return "/api/v1/organizations/" + org + "/members" }

// memberWorld: owner, manager of venue 1, staff of venue 1 (bookings.view), staff of venue 2, all in OrgA.
type memberWorld struct {
	h                              *authHarness
	venue1, venue2                 string
	owner, manager, staff1, staff2 string
	ownerTok, managerTok, staffTok string
}

func newMemberWorld(t *testing.T) *memberWorld {
	t.Helper()
	h := newAuthHarness(t)
	f := testfixture.New(t, h.env, testdb.OrgA, testfixture.DefaultPolicy())
	w := &memberWorld{h: h, venue1: f.Venue.ID, venue2: testfixture.ID(981)}
	if _, err := h.env.Owner.Exec(context.Background(), `INSERT INTO venues (id, organization_id, name, timezone, status) VALUES ($1, $2, 'V2', 'Asia/Bangkok', 'published')`, w.venue2, testdb.OrgA); err != nil {
		t.Fatal(err)
	}
	w.owner = h.user(t, "owner@example.com")
	w.manager = h.user(t, "manager@example.com")
	w.staff1 = h.user(t, "staff1@example.com")
	w.staff2 = h.user(t, "staff2@example.com")
	h.member(t, w.owner, testdb.OrgA, "owner", "", nil)
	h.member(t, w.manager, testdb.OrgA, "manager", w.venue1, nil)
	h.member(t, w.staff1, testdb.OrgA, "staff", w.venue1, []string{"bookings.view"})
	h.member(t, w.staff2, testdb.OrgA, "staff", w.venue2, []string{"bookings.view"})
	w.ownerTok = h.signIn(t, "owner@example.com").Access
	w.managerTok = h.signIn(t, "manager@example.com").Access
	w.staffTok = h.signIn(t, "staff1@example.com").Access
	return w
}

func (w *memberWorld) list(t *testing.T, tok, org string) (int, []byte, membersOut) {
	t.Helper()
	resp, body := do(t, w.h.app, http.MethodGet, membersPath(org), bearer(tok))
	var out membersOut
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatalf("%s %v", body, err)
		}
	}
	return resp.StatusCode, body, out
}

func TestMemberRoutes_OwnerListsMembersWithEmail(t *testing.T) {
	w := newMemberWorld(t)
	code, body, out := w.list(t, w.ownerTok, testdb.OrgA)
	if code != http.StatusOK || len(out.Members) != 4 || out.Members[0].Role != "owner" || out.Members[0].Email != "owner@example.com" || out.Members[0].VenueID != "" {
		t.Fatalf("%d %s", code, body)
	}
	if out.Members[0].GrantedAt == "" || out.Members[0].ExpiresAt != nil {
		t.Fatalf("%s", body)
	}
}

func TestMemberRoutes_ManagerSeesOwnVenueOnly(t *testing.T) {
	w := newMemberWorld(t)
	code, body, out := w.list(t, w.managerTok, testdb.OrgA)
	if code != http.StatusOK || len(out.Members) != 2 {
		t.Fatalf("%d %s", code, body)
	}
	for _, m := range out.Members {
		if m.VenueID != w.venue1 || m.Role == "owner" {
			t.Fatalf("outside scope: %s", body)
		}
	}
	if strings.Contains(string(body), "owner@example.com") || strings.Contains(string(body), "staff2@example.com") {
		t.Fatalf("%s", body)
	}
}

func TestMemberRoutes_StaffWithoutFunctionGets403(t *testing.T) {
	w := newMemberWorld(t)
	code, body, _ := w.list(t, w.staffTok, testdb.OrgA)
	wantError(t, "staff", code, body, http.StatusForbidden, "FORBIDDEN", "")
}

func TestMemberRoutes_NonMemberAndUnknownOrganizationAre404Identically(t *testing.T) {
	w := newMemberWorld(t)
	other := w.h.user(t, "stranger@example.com")
	w.h.member(t, other, testdb.OrgB, "owner", "", nil)
	tok := w.h.signIn(t, "stranger@example.com").Access
	c1, b1, _ := w.list(t, tok, testdb.OrgA)
	c2, b2, _ := w.list(t, tok, "99999999-9999-4999-8999-999999999999")
	if c1 != http.StatusNotFound || c2 != http.StatusNotFound || stable(t, b1) != stable(t, b2) {
		t.Fatalf("%d %s / %d %s", c1, b1, c2, b2)
	}
}

func TestMemberRoutes_BadIdIs404(t *testing.T) {
	w := newMemberWorld(t)
	if code, _, _ := w.list(t, w.ownerTok, "not-a-uuid"); code != http.StatusNotFound {
		t.Fatalf("%d", code)
	}
}

func TestMemberRoutes_NeedsAToken(t *testing.T) {
	w := newMemberWorld(t)
	resp, _ := do(t, w.h.app, http.MethodGet, membersPath(testdb.OrgA), nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("%d", resp.StatusCode)
	}
}

func TestMemberRoutes_NoEmailInTheLogs(t *testing.T) {
	w := newMemberWorld(t)
	w.list(t, w.ownerTok, testdb.OrgA)
	for _, e := range []string{"owner@example.com", "manager@example.com", "staff1@example.com", "staff2@example.com"} {
		if strings.Contains(w.h.logs.String(), e) {
			t.Fatalf("log contains %s", e)
		}
	}
}
