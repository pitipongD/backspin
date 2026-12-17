package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"backspin/backend/internal/platform/testdb"
)

// Slice 45: a signed-in person lists their organizations with names and roles.

type myOrgsOut struct {
	Organizations []struct {
		ID          string   `json:"id"`
		LegalName   string   `json:"legal_name"`
		DisplayName string   `json:"display_name"`
		Roles       []string `json:"roles"`
	} `json:"organizations"`
}

const myOrgsPath = "/api/v1/me/organizations"

func TestMyOrganizationsRoute_ListsWhatThePersonBelongsTo(t *testing.T) {
	h := newAuthHarness(t)
	uid := h.user(t, "member@example.com")
	h.member(t, uid, testdb.OrgA, "owner", "", nil)
	h.member(t, uid, testdb.OrgB, "owner", "", nil)
	tok := h.signIn(t, "member@example.com").Access
	resp, body := do(t, h.app, http.MethodGet, myOrgsPath, bearer(tok))
	var out myOrgsOut
	if err := json.Unmarshal(body, &out); resp.StatusCode != http.StatusOK || err != nil || len(out.Organizations) != 2 {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	a, b := out.Organizations[0], out.Organizations[1]
	if a.ID != testdb.OrgA || a.DisplayName != "Club A" || a.LegalName != "Club A Co" || strings.Join(a.Roles, ",") != "owner" || b.ID != testdb.OrgB {
		t.Fatalf("%s", body)
	}
}

func TestMyOrganizationsRoute_AfterCreatingAnOrganizationItIsListedAsOwner(t *testing.T) {
	h := newAuthHarness(t)
	h.user(t, "founder@example.com")
	tok := h.signIn(t, "founder@example.com").Access
	_, created := createOrg(t, h, tok, "my-orgs-key-1", orgBody("Troops Co", "Troops"))
	_, body := do(t, h.app, http.MethodGet, myOrgsPath, bearer(tok))
	var out myOrgsOut
	if err := json.Unmarshal(body, &out); err != nil || len(out.Organizations) != 1 || out.Organizations[0].ID != created.ID ||
		out.Organizations[0].DisplayName != "Troops" || strings.Join(out.Organizations[0].Roles, ",") != "owner" {
		t.Fatalf("%s %v", body, err)
	}
}

func TestMyOrganizationsRoute_EmptyIsAnEmptyArrayNotNull(t *testing.T) {
	h := newAuthHarness(t)
	h.user(t, "nobody@example.com")
	tok := h.signIn(t, "nobody@example.com").Access
	resp, body := do(t, h.app, http.MethodGet, myOrgsPath, bearer(tok))
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"organizations":[]`) {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
}

func TestMyOrganizationsRoute_NeedsAToken(t *testing.T) {
	h := newAuthHarness(t)
	if resp, _ := do(t, h.app, http.MethodGet, myOrgsPath, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("%d", resp.StatusCode)
	}
}

func TestMyOrganizationsRoute_OtherUsersOrganizationNeverAppears(t *testing.T) {
	h := newAuthHarness(t)
	other := h.user(t, "other@example.com")
	h.member(t, other, testdb.OrgB, "owner", "", nil)
	mine := h.user(t, "mine@example.com")
	h.member(t, mine, testdb.OrgA, "owner", "", nil)
	tok := h.signIn(t, "mine@example.com").Access
	_, body := do(t, h.app, http.MethodGet, myOrgsPath, bearer(tok))
	var out myOrgsOut
	if err := json.Unmarshal(body, &out); err != nil || len(out.Organizations) != 1 || out.Organizations[0].ID != testdb.OrgA || strings.Contains(string(body), testdb.OrgB) {
		t.Fatalf("%s %v", body, err)
	}
}
