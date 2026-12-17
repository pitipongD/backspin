package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// Slice 44: a signed-in user creates an organization and becomes its first and only owner.

const organizationsPath = "/api/v1/organizations"

type orgOut struct {
	ID          string `json:"id"`
	LegalName   string `json:"legal_name"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

// createOrg posts a creation and, when it made one, schedules its removal after the test.
func createOrg(t *testing.T, h *authHarness, tok, key string, body any) (keyed, orgOut) {
	t.Helper()
	k := sendKeyed(t, h, organizationsPath, body, tok, key)
	var out orgOut
	if k.Code == http.StatusCreated {
		if err := json.Unmarshal(k.Body, &out); err != nil || out.ID == "" {
			t.Fatalf("%s %v", k.Body, err)
		}
		h.env.ForgetOrganization(t, out.ID)
	}
	return k, out
}

func orgBody(legal, display string) map[string]string {
	return map[string]string{"legal_name": legal, "display_name": display}
}

func TestOrganizationRoutes_CreateMakesTheCallerTheOwnerAndTheNextRequestSeesIt(t *testing.T) {
	h := newAuthHarness(t)
	uid := h.user(t, "founder@example.com")
	tok := h.signIn(t, "founder@example.com").Access
	k, out := createOrg(t, h, tok, "org-key-0001", orgBody("  Troops Co ", " Troops "))
	if k.Code != http.StatusCreated || out.Role != "owner" || out.LegalName != "Troops Co" || out.DisplayName != "Troops" {
		t.Fatalf("%+v", k)
	}
	var n int
	if err := h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM memberships WHERE organization_id = $1 AND user_id = $2 AND role = 'owner' AND status = 'active'`, out.ID, uid).Scan(&n); err != nil || n != 1 {
		t.Fatalf("owner memberships: %d %v", n, err)
	}
	if err := h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM memberships WHERE organization_id = $1`, out.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d memberships, want 1", n)
	}
	resp, body := do(t, h.app, http.MethodGet, "/api/v1/me", bearer(tok))
	var me struct {
		Organizations []string `json:"organizations"`
	}
	if err := json.Unmarshal(body, &me); resp.StatusCode != http.StatusOK || err != nil || len(me.Organizations) != 1 || me.Organizations[0] != out.ID {
		t.Fatalf("the next request does not see the organization: %d %s", resp.StatusCode, body)
	}
}

func TestOrganizationRoutes_RetryWithTheSameKeyReplaysTheFirstAnswer(t *testing.T) {
	h := newAuthHarness(t)
	h.user(t, "founder@example.com")
	tok := h.signIn(t, "founder@example.com").Access
	first, out := createOrg(t, h, tok, "org-key-0002", orgBody("Co", "Co"))
	second := sendKeyed(t, h, organizationsPath, orgBody("Co", "Co"), tok, "org-key-0002")
	if first.Code != http.StatusCreated || second.Code != http.StatusCreated || second.Replay != "true" || string(first.Body) != string(second.Body) {
		t.Fatalf("first %+v second %+v", first, second)
	}
	var n int
	if err := h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM memberships WHERE user_id = (SELECT user_id FROM memberships WHERE organization_id = $1)`, out.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d memberships after a retry, want 1", n)
	}
}

func TestOrganizationRoutes_ABodyNamingAnotherUserOrOrganizationIsRefused(t *testing.T) {
	h := newAuthHarness(t)
	other := h.user(t, "other@example.com")
	h.user(t, "founder@example.com")
	tok := h.signIn(t, "founder@example.com").Access
	var before int
	_ = h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM organizations`).Scan(&before)
	for name, body := range map[string]any{
		"user id":         map[string]string{"legal_name": "Co", "display_name": "Co", "user_id": other},
		"organization id": map[string]string{"legal_name": "Co", "display_name": "Co", "organization_id": "11111111-1111-1111-1111-111111111111"},
		"role":            map[string]string{"legal_name": "Co", "display_name": "Co", "role": "owner"},
		"not an object":   `["x"]`,
	} {
		if k := sendKeyed(t, h, organizationsPath, body, tok, "org-key-"+strings.ReplaceAll(name, " ", "-")); k.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, k.Code, k.Body)
		}
	}
	var after int
	_ = h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM organizations`).Scan(&after)
	if after != before {
		t.Fatalf("organizations %d -> %d", before, after)
	}
}

func TestOrganizationRoutes_BlankOrLongNamesAre422(t *testing.T) {
	h := newAuthHarness(t)
	h.user(t, "founder@example.com")
	tok := h.signIn(t, "founder@example.com").Access
	for name, tc := range map[string]struct {
		body  map[string]string
		field string
	}{
		"blank legal":   {orgBody("   ", "Co"), "legal_name"},
		"blank display": {orgBody("Co", ""), "display_name"},
		"long legal":    {orgBody(strings.Repeat("x", 201), "Co"), "legal_name"},
		"missing":       {map[string]string{}, "legal_name"},
	} {
		k := sendKeyed(t, h, organizationsPath, tc.body, tok, "org-key-"+strings.ReplaceAll(name, " ", "-"))
		wantError(t, name, k.Code, k.Body, http.StatusUnprocessableEntity, "VALIDATION_FAILED", tc.field)
	}
}

func TestOrganizationRoutes_TheLimitIs409(t *testing.T) {
	h := newAuthHarness(t)
	h.opts.MaxOwnedOrganizations = 2
	h.rebuild()
	h.user(t, "founder@example.com")
	tok := h.signIn(t, "founder@example.com").Access
	for i, key := range []string{"org-key-limit-1", "org-key-limit-2"} {
		if k, _ := createOrg(t, h, tok, key, orgBody("Co", "Co")); k.Code != http.StatusCreated {
			t.Fatalf("create %d: %+v", i, k)
		}
	}
	k := sendKeyed(t, h, organizationsPath, orgBody("Co", "Co"), tok, "org-key-limit-3")
	wantError(t, "over the limit", k.Code, k.Body, http.StatusConflict, "ORGANIZATION_LIMIT_REACHED", "")
}

func TestOrganizationRoutes_TwoSimultaneousCreationsAtTheLimitMakeOneMore(t *testing.T) {
	h := newAuthHarness(t)
	h.opts.MaxOwnedOrganizations = 2
	h.rebuild()
	uid := h.user(t, "founder@example.com")
	tok := h.signIn(t, "founder@example.com").Access
	if k, _ := createOrg(t, h, tok, "org-key-race-0", orgBody("Co", "Co")); k.Code != http.StatusCreated {
		t.Fatalf("first: %+v", k)
	}
	var wg sync.WaitGroup
	results := make(chan keyed, 2)
	for _, key := range []string{"org-key-race-1", "org-key-race-2"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			results <- sendKeyed(t, h, organizationsPath, orgBody("Co", "Co"), tok, key)
		}(key)
	}
	wg.Wait()
	close(results)
	created, refused := 0, 0
	for k := range results {
		switch k.Code {
		case http.StatusCreated:
			created++
			var out orgOut
			if err := json.Unmarshal(k.Body, &out); err == nil {
				h.env.ForgetOrganization(t, out.ID)
			}
		case http.StatusConflict:
			refused++
		default:
			t.Errorf("status %d %s", k.Code, k.Body)
		}
	}
	var owned int
	_ = h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM memberships WHERE user_id = $1 AND role = 'owner' AND status = 'active'`, uid).Scan(&owned)
	if created != 1 || refused != 1 || owned != 2 {
		t.Fatalf("created %d, refused %d, owned %d; want 1, 1, 2", created, refused, owned)
	}
}

func TestOrganizationRoutes_NeedsATokenAndAKey(t *testing.T) {
	h := newAuthHarness(t)
	h.user(t, "founder@example.com")
	tok := h.signIn(t, "founder@example.com").Access
	if resp, _ := post(t, h.app, organizationsPath, orgBody("Co", "Co"), map[string]string{"Idempotency-Key": "org-key-nobearer"}); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no token: %d", resp.StatusCode)
	}
	if resp, _ := post(t, h.app, organizationsPath, orgBody("Co", "Co"), bearer(tok)); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("no key: %d", resp.StatusCode)
	}
}
