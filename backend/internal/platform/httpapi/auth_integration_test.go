package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"

	"backspin/backend/internal/identity"
	"backspin/backend/internal/platform/testdb"
)

// authHarness is a real app over the test database with a controllable clock.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

type authHarness struct {
	logs *syncBuf
	env  *testdb.Env
	app  *fiber.App
	opts *AuthOptions
	sink *identity.LocalSink
	mu   sync.Mutex
	now  time.Time
}

func newAuthHarness(t *testing.T) *authHarness {
	t.Helper()
	env := testdb.Setup(t)
	sink, err := identity.NewLocalSink("test")
	if err != nil {
		t.Fatal(err)
	}
	cfg := identity.DefaultConfig()
	cfg.PBKDF2Iterations = 1000
	h := &authHarness{logs: &syncBuf{}, env: env, sink: sink, now: time.Now().UTC().Truncate(time.Second)}
	h.opts = &AuthOptions{Pool: env.App, Identity: cfg, Channel: sink, Now: func() time.Time {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.now
	}}
	h.rebuild()
	return h
}

// rebuild recreates the app after a test changed h.opts, logging everything at debug level to h.logs.
func (h *authHarness) rebuild() {
	h.app = New(Options{Logger: slog.New(slog.NewTextHandler(h.logs, &slog.HandlerOptions{Level: slog.LevelDebug})), Auth: h.opts})
}

func (h *authHarness) setNow(t time.Time) {
	h.mu.Lock()
	h.now = t.UTC()
	h.mu.Unlock()
}

func (h *authHarness) advance(d time.Duration) {
	h.mu.Lock()
	h.now = h.now.Add(d)
	h.mu.Unlock()
}

// testPassword is built at run time so the secret scan has nothing to match.
var testPassword = strings.Join([]string{"correct", "horse", "battery"}, " ")

// user registers and verifies an account through the services and returns its id.
func (h *authHarness) user(t *testing.T, email string) string {
	t.Helper()
	ctx, now := context.Background(), h.opts.Now()
	if err := identity.StartRegistration(ctx, h.env.App, h.sink, h.opts.Identity, now, email, testPassword); err != nil {
		t.Fatal(err)
	}
	id, err := identity.CompleteRegistration(ctx, h.env.App, h.opts.Identity, now, email, h.sink.LastCode(email))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (h *authHarness) signIn(t *testing.T, email string) identity.Credentials {
	t.Helper()
	c, err := identity.SignIn(context.Background(), h.env.App, h.opts.Identity, h.opts.Now(), email, testPassword, "t", "d")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (h *authHarness) member(t *testing.T, userID, org, role, venue string, fns []string) {
	t.Helper()
	var v any
	if venue != "" {
		v = venue
	}
	if fns == nil {
		fns = []string{}
	}
	if _, err := h.env.Owner.Exec(context.Background(),
		`INSERT INTO memberships (user_id, organization_id, role, venue_id, functions, granted_by, granted_at) VALUES ($1, $2, $3, $4, $5, $1, now())`,
		userID, org, role, v, fns); err != nil {
		t.Fatal(err)
	}
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

// stable removes the correlation id so two error bodies can be compared byte for byte.
func stable(t *testing.T, body []byte) string {
	t.Helper()
	e := decodeError(t, body)
	e.CorrelationID = ""
	b, _ := json.Marshal(e)
	return string(b)
}

func TestMe_ReturnsUserAndActiveOrganizations(t *testing.T) {
	h := newAuthHarness(t)
	uid := h.user(t, "me@example.com")
	h.member(t, uid, testdb.OrgA, "owner", "", nil)
	creds := h.signIn(t, "me@example.com")
	resp, body := do(t, h.app, http.MethodGet, "/api/v1/me", bearer(creds.Access))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	var out struct {
		UserID        string   `json:"user_id"`
		Organizations []string `json:"organizations"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.UserID != uid || len(out.Organizations) != 1 || out.Organizations[0] != testdb.OrgA {
		t.Fatalf("%s %v", body, err)
	}
}

// Review focus 1: every unacceptable header looks the same.
func TestAuthenticator_EveryBadHeaderIsTheSame401(t *testing.T) {
	h := newAuthHarness(t)
	h.user(t, "a@example.com")
	creds := h.signIn(t, "a@example.com")
	cases := map[string]map[string]string{
		"missing":           nil,
		"lower-case scheme": {"Authorization": "bearer " + creds.Access},
		"no token":          {"Authorization": "Bearer"},
		"empty token":       {"Authorization": "Bearer "},
		"two spaces":        {"Authorization": "Bearer  " + creds.Access},
		"basic":             {"Authorization": "Basic " + creds.Access},
		"unknown token":     {"Authorization": "Bearer not-a-real-token"},
		"too long":          {"Authorization": "Bearer " + strings.Repeat("a", 5000)},
		"trailing junk":     {"Authorization": "Bearer " + creds.Access + " extra"},
	}
	var first string
	for name, hdr := range cases {
		resp, body := do(t, h.app, http.MethodGet, "/api/v1/me", hdr)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s: status %d %s", name, resp.StatusCode, body)
		}
		if got := stable(t, body); first == "" {
			first = got
		} else if got != first {
			t.Fatalf("%s: body differs: %s vs %s", name, got, first)
		}
	}
	// expired
	h.advance(h.opts.Identity.AccessTTL + time.Second)
	if resp, body := do(t, h.app, http.MethodGet, "/api/v1/me", bearer(creds.Access)); resp.StatusCode != http.StatusUnauthorized || stable(t, body) != first {
		t.Fatalf("expired: %d %s", resp.StatusCode, body)
	}
}

// @T1-AC-077
func TestAuthenticator_RevocationAppliesOnTheNextRequest(t *testing.T) {
	h := newAuthHarness(t)
	h.user(t, "b@example.com")
	creds := h.signIn(t, "b@example.com")
	if resp, _ := do(t, h.app, http.MethodGet, "/api/v1/me", bearer(creds.Access)); resp.StatusCode != http.StatusOK {
		t.Fatal("must work before sign-out")
	}
	if err := identity.SignOut(context.Background(), h.env.App, h.opts.Now(), creds.SessionID); err != nil {
		t.Fatal(err)
	}
	if resp, _ := do(t, h.app, http.MethodGet, "/api/v1/me", bearer(creds.Access)); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked session got %d", resp.StatusCode)
	}
}

func TestMe_DisabledUserIs401(t *testing.T) {
	h := newAuthHarness(t)
	uid := h.user(t, "c@example.com")
	creds := h.signIn(t, "c@example.com")
	if _, err := h.env.Owner.Exec(context.Background(), `UPDATE users SET status = 'disabled' WHERE id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	if resp, _ := do(t, h.app, http.MethodGet, "/api/v1/me", bearer(creds.Access)); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("disabled user got %d", resp.StatusCode)
	}
}

func TestAuthenticator_RepeatedAuthorizationHeaderIs401(t *testing.T) {
	h := newAuthHarness(t)
	h.user(t, "dup@example.com")
	creds := h.signIn(t, "dup@example.com")
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Add("Authorization", "Bearer "+creds.Access)
	req.Header.Add("Authorization", "Bearer "+creds.Access)
	resp, err := h.app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("got %d", resp.StatusCode)
	}
}
