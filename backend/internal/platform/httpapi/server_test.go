package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func do(t *testing.T, app *fiber.App, method, path string, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading body: %v", err)
	}
	return resp, body
}

func decodeError(t *testing.T, body []byte) ErrorDetail {
	t.Helper()
	var e ErrorBody
	if err := json.Unmarshal(body, &e); err != nil {
		t.Fatalf("not an error envelope: %v: %s", err, body)
	}
	return e.Error
}

func TestHealthz(t *testing.T) {
	app := New(Options{Logger: quietLogger()})
	resp, body := do(t, app, http.MethodGet, "/healthz", nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"status":"ok"`) {
		t.Fatalf("unexpected response %d: %s", resp.StatusCode, body)
	}
}

func TestReadyzReadyWithoutChecks(t *testing.T) {
	app := New(Options{Logger: quietLogger()})
	resp, _ := do(t, app, http.MethodGet, "/readyz", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}

func TestReadyzFailingCheckHidesInternalError(t *testing.T) {
	secret := "password=hunter2 host=db.internal"
	app := New(Options{
		Logger: quietLogger(),
		Readiness: []ReadinessCheck{
			{Name: "ok", Check: func(context.Context) error { return nil }},
			{Name: "database", Check: func(context.Context) error { return errors.New(secret) }},
		},
	})
	resp, body := do(t, app, http.MethodGet, "/readyz", nil)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", resp.StatusCode)
	}
	if strings.Contains(string(body), "hunter2") || strings.Contains(string(body), "database") {
		t.Fatalf("response leaks internal detail: %s", body)
	}
	if got := decodeError(t, body); got.Code != "NOT_READY" || got.CorrelationID == "" {
		t.Fatalf("unexpected envelope: %+v", got)
	}
}

func TestUnknownRouteUsesErrorEnvelope(t *testing.T) {
	app := New(Options{Logger: quietLogger()})
	resp, body := do(t, app, http.MethodGet, "/nope", nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
	got := decodeError(t, body)
	if got.Code != "NOT_FOUND" || got.FieldErrors == nil || got.CorrelationID == "" {
		t.Fatalf("unexpected envelope: %+v", got)
	}
}

func TestPanicBecomesSafeInternalError(t *testing.T) {
	app := New(Options{Logger: quietLogger()})
	app.Get("/boom", func(fiber.Ctx) error { panic("secret internal detail") })
	resp, body := do(t, app, http.MethodGet, "/boom", nil)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", resp.StatusCode)
	}
	if strings.Contains(string(body), "secret internal detail") {
		t.Fatalf("response leaks panic text: %s", body)
	}
	if got := decodeError(t, body); got.Code != "INTERNAL_ERROR" {
		t.Fatalf("unexpected envelope: %+v", got)
	}
}

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestCorrelationIDGeneratedAndReturned(t *testing.T) {
	app := New(Options{Logger: quietLogger()})
	resp, _ := do(t, app, http.MethodGet, "/healthz", nil)
	if id := resp.Header.Get(CorrelationHeader); !uuidV4.MatchString(id) {
		t.Fatalf("expected a generated uuid v4, got %q", id)
	}
}

func TestCorrelationIDKeepsSafeCallerValue(t *testing.T) {
	app := New(Options{Logger: quietLogger()})
	resp, _ := do(t, app, http.MethodGet, "/healthz", map[string]string{CorrelationHeader: "client-123_abc"})
	if id := resp.Header.Get(CorrelationHeader); id != "client-123_abc" {
		t.Fatalf("expected caller id to be kept, got %q", id)
	}
}

func TestCorrelationIDReplacesUnsafeCallerValue(t *testing.T) {
	app := New(Options{Logger: quietLogger()})
	for _, bad := range []string{"bad value with spaces", "x<script>", strings.Repeat("a", 65)} {
		resp, _ := do(t, app, http.MethodGet, "/healthz", map[string]string{CorrelationHeader: bad})
		if id := resp.Header.Get(CorrelationHeader); id == bad || !uuidV4.MatchString(id) {
			t.Fatalf("unsafe id %q was not replaced (got %q)", bad, id)
		}
	}
}
