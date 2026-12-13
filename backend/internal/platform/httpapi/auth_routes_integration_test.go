package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"backspin/backend/internal/platform/testdb"
)

func post(t *testing.T, app *fiber.App, path string, body any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var raw []byte
	switch v := body.(type) {
	case string:
		raw = []byte(v)
	default:
		raw, _ = json.Marshal(v)
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

type credsBody struct {
	Access  string `json:"access"`
	Refresh string `json:"refresh"`
}

func decodeCreds(t *testing.T, body []byte) credsBody {
	t.Helper()
	var c credsBody
	if err := json.Unmarshal(body, &c); err != nil || c.Access == "" || c.Refresh == "" {
		t.Fatalf("not credentials: %s %v", body, err)
	}
	return c
}

// @T1-AC-002
func TestRegisterThenVerifyThenSignInThenMe(t *testing.T) {
	h := newAuthHarness(t)
	if resp, body := post(t, h.app, "/api/v1/auth/register", map[string]string{"identifier": "new@example.com", "password": testPassword}, nil); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	code := h.sink.LastCode("new@example.com")
	if code == "" {
		t.Fatal("no code was sent")
	}
	resp, body := post(t, h.app, "/api/v1/auth/register/verify", map[string]string{"identifier": "new@example.com", "code": code}, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	resp, body = post(t, h.app, "/api/v1/auth/sign-in", map[string]string{"identifier": "new@example.com", "password": testPassword, "device": "test"}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	c := decodeCreds(t, body)
	if resp, body := do(t, h.app, http.MethodGet, "/api/v1/me", bearer(c.Access)); resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
}

// Review focus 4.
func TestRegister_ExistingIdentifierLooksTheSame(t *testing.T) {
	h := newAuthHarness(t)
	h.user(t, "taken@example.com")
	r1, b1 := post(t, h.app, "/api/v1/auth/register", map[string]string{"identifier": "taken@example.com", "password": testPassword}, nil)
	r2, b2 := post(t, h.app, "/api/v1/auth/register", map[string]string{"identifier": "fresh@example.com", "password": testPassword}, nil)
	if r1.StatusCode != r2.StatusCode || string(b1) != string(b2) {
		t.Fatalf("existing: %d %s; new: %d %s", r1.StatusCode, b1, r2.StatusCode, b2)
	}
}

func TestRegister_InvalidInputIs400WithFieldErrors(t *testing.T) {
	h := newAuthHarness(t)
	resp, body := post(t, h.app, "/api/v1/auth/register", map[string]string{"identifier": "not an identifier", "password": testPassword}, nil)
	e := decodeError(t, body)
	if resp.StatusCode != http.StatusBadRequest || len(e.FieldErrors) != 1 || e.FieldErrors[0].Field != "identifier" {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	resp, body = post(t, h.app, "/api/v1/auth/register", map[string]string{"identifier": "ok@example.com", "password": "short"}, nil)
	e = decodeError(t, body)
	if resp.StatusCode != http.StatusBadRequest || len(e.FieldErrors) != 1 || e.FieldErrors[0].Field != "password" {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
}

func TestVerify_WrongCodeIs400(t *testing.T) {
	h := newAuthHarness(t)
	post(t, h.app, "/api/v1/auth/register", map[string]string{"identifier": "v@example.com", "password": testPassword}, nil)
	resp, _ := post(t, h.app, "/api/v1/auth/register/verify", map[string]string{"identifier": "v@example.com", "code": "000000"}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("got %d", resp.StatusCode)
	}
}

// Review focus 3.
func TestSignIn_UnknownAndWrongPasswordAreIdentical(t *testing.T) {
	h := newAuthHarness(t)
	h.user(t, "real@example.com")
	r1, b1 := post(t, h.app, "/api/v1/auth/sign-in", map[string]string{"identifier": "real@example.com", "password": testPassword + "x"}, nil)
	r2, b2 := post(t, h.app, "/api/v1/auth/sign-in", map[string]string{"identifier": "nobody@example.com", "password": testPassword}, nil)
	r3, b3 := post(t, h.app, "/api/v1/auth/sign-in", map[string]string{"identifier": "not valid", "password": testPassword}, nil)
	if r1.StatusCode != http.StatusUnauthorized || r2.StatusCode != r1.StatusCode || r3.StatusCode != r1.StatusCode {
		t.Fatalf("%d %d %d", r1.StatusCode, r2.StatusCode, r3.StatusCode)
	}
	if stable(t, b1) != stable(t, b2) || stable(t, b1) != stable(t, b3) {
		t.Fatalf("bodies differ: %s | %s | %s", b1, b2, b3)
	}
}

// @T1-AC-075
func TestSignIn_ThrottledIs429AfterThreshold(t *testing.T) {
	h := newAuthHarness(t)
	h.opts.Identity.FailuresPerIdentifier = 2
	h.rebuild()
	h.user(t, "thr@example.com")
	for i := 0; i < 2; i++ {
		post(t, h.app, "/api/v1/auth/sign-in", map[string]string{"identifier": "thr@example.com", "password": "wrong-password-1"}, nil)
	}
	resp, _ := post(t, h.app, "/api/v1/auth/sign-in", map[string]string{"identifier": "thr@example.com", "password": testPassword}, nil)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("got %d", resp.StatusCode)
	}
}

func TestRefresh_RotatesAndReuseIs401(t *testing.T) {
	h := newAuthHarness(t)
	h.user(t, "r@example.com")
	_, body := post(t, h.app, "/api/v1/auth/sign-in", map[string]string{"identifier": "r@example.com", "password": testPassword}, nil)
	first := decodeCreds(t, body)
	resp, body := post(t, h.app, "/api/v1/auth/refresh", map[string]string{"refresh": first.Refresh}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	second := decodeCreds(t, body)
	if second.Refresh == first.Refresh || second.Access == first.Access {
		t.Fatal("refresh must rotate both credentials")
	}
	if resp, _ := post(t, h.app, "/api/v1/auth/refresh", map[string]string{"refresh": first.Refresh}, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("reuse got %d", resp.StatusCode)
	}
	if resp, _ := do(t, h.app, http.MethodGet, "/api/v1/me", bearer(second.Access)); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("reuse must revoke the family, got %d", resp.StatusCode)
	}
}

func TestSignOut_RevokesOnlyThatSession(t *testing.T) {
	h := newAuthHarness(t)
	h.user(t, "so@example.com")
	a := h.signIn(t, "so@example.com")
	b := h.signIn(t, "so@example.com")
	if resp, _ := post(t, h.app, "/api/v1/auth/sign-out", "", bearer(a.Access)); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("got %d", resp.StatusCode)
	}
	if resp, _ := do(t, h.app, http.MethodGet, "/api/v1/me", bearer(a.Access)); resp.StatusCode != http.StatusUnauthorized {
		t.Fatal("signed-out session still works")
	}
	if resp, _ := do(t, h.app, http.MethodGet, "/api/v1/me", bearer(b.Access)); resp.StatusCode != http.StatusOK {
		t.Fatal("the other session must survive")
	}
	if resp, _ := post(t, h.app, "/api/v1/auth/sign-out", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatal("sign-out needs a token")
	}
}

func TestAuthRoutes_BadJSONAndOversizedBodiesAre400(t *testing.T) {
	h := newAuthHarness(t)
	secret := "super-secret-marker-9137"
	for name, body := range map[string]string{
		"not json":      "{" + secret,
		"unknown field": `{"identifier":"a@example.com","password":"` + secret + `","extra":1}`,
		"trailing":      `{"identifier":"a@example.com","password":"x"} ` + secret,
		"too big":       `{"identifier":"` + strings.Repeat("a", 20000) + secret + `"}`,
		"array":         `[` + secret + `]`,
	} {
		resp, b := post(t, h.app, "/api/v1/auth/sign-in", body, nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: got %d", name, resp.StatusCode)
		}
		if strings.Contains(string(b), secret) {
			t.Fatalf("%s: the body was echoed", name)
		}
	}
	if strings.Contains(h.logs.String(), secret) {
		t.Fatal("a request body reached the log")
	}
}

func TestAuthRoutes_AbsentWithoutChannel(t *testing.T) {
	h := newAuthHarness(t)
	h.opts.Channel = nil
	h.rebuild()
	if resp, _ := post(t, h.app, "/api/v1/auth/register", map[string]string{"identifier": "x@example.com", "password": testPassword}, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("register without a channel got %d", resp.StatusCode)
	}
	if resp, _ := post(t, h.app, "/api/v1/auth/sign-in", map[string]string{"identifier": "x@example.com", "password": testPassword}, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sign-in must stay: %d", resp.StatusCode)
	}
}

func TestAuthRoutes_NothingSecretInTheLog(t *testing.T) {
	h := newAuthHarness(t)
	post(t, h.app, "/api/v1/auth/register", map[string]string{"identifier": "log@example.com", "password": testPassword}, nil)
	code := h.sink.LastCode("log@example.com")
	post(t, h.app, "/api/v1/auth/register/verify", map[string]string{"identifier": "log@example.com", "code": code}, nil)
	_, body := post(t, h.app, "/api/v1/auth/sign-in", map[string]string{"identifier": "log@example.com", "password": testPassword}, nil)
	c := decodeCreds(t, body)
	do(t, h.app, http.MethodGet, "/api/v1/me", bearer(c.Access))
	post(t, h.app, "/api/v1/auth/refresh", map[string]string{"refresh": c.Refresh}, nil)
	post(t, h.app, "/api/v1/auth/sign-in", map[string]string{"identifier": "log@example.com", "password": "wrong-password-1"}, nil)
	logs := h.logs.String()
	if !strings.Contains(logs, "/api/v1/auth/sign-in") {
		t.Fatal("the access log recorded nothing, so this test would prove nothing")
	}
	for name, secret := range map[string]string{"password": testPassword, "code": code, "access": c.Access, "refresh": c.Refresh, "wrong password": "wrong-password-1"} {
		if secret != "" && strings.Contains(logs, secret) {
			t.Fatalf("the %s reached the log", name)
		}
	}
	_ = testdb.OrgA
}
