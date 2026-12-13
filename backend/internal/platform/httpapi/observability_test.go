package httpapi

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"backspin/backend/internal/platform/correlation"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func jsonLogger(w io.Writer) *slog.Logger { return slog.New(slog.NewJSONHandler(w, nil)) }

func addr(a string) func(fiber.Ctx) string { return func(fiber.Ctx) string { return a } }

func newObsApp(t *testing.T, logs io.Writer, remote string) (*fiber.App, *Metrics) {
	t.Helper()
	m := NewMetrics()
	app := New(Options{Logger: jsonLogger(logs), Metrics: m, RemoteAddrOf: addr(remote)})
	app.Get("/boom", func(fiber.Ctx) error { panic("secret-in-panic CANARY-P") })
	app.Get("/ctx", func(c fiber.Ctx) error { return c.SendString(correlation.From(Context(c))) })
	return app, m
}

func metricsText(t *testing.T, app *fiber.App) string {
	t.Helper()
	resp, body := do(t, app, http.MethodGet, "/metrics", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metrics status %d", resp.StatusCode)
	}
	return string(body)
}

// @T1-AC-066
// @T1-AC-115
func TestAccessLog_FieldsAndNoSecrets(t *testing.T) {
	var logs bytes.Buffer
	app, _ := newObsApp(t, &logs, "127.0.0.1")
	req := httptest.NewRequest(http.MethodPost, "/healthz?token=CANARY-Q", strings.NewReader(`{"card":"CANARY-B"}`))
	req.Header.Set("Authorization", "Bearer CANARY-A")
	req.Header.Set("Cookie", "s=CANARY-C")
	req.Header.Set("Content-Type", "application/json")
	if _, err := app.Test(req); err != nil {
		t.Fatal(err)
	}
	do(t, app, http.MethodGet, "/boom?x=CANARY-Q2", map[string]string{"Authorization": "Bearer CANARY-A2"})
	out := logs.String()
	for _, c := range []string{"CANARY-Q", "CANARY-B", "CANARY-A", "CANARY-C", "CANARY-P", "secret-in-panic", "?token", "Bearer"} {
		if strings.Contains(out, c) {
			t.Errorf("log contains %q:\n%s", c, out)
		}
	}
	for _, f := range []string{`"route":`, `"status":`, `"duration_ms":`, `"correlation_id":`, `"method":`} {
		if !strings.Contains(out, f) {
			t.Errorf("log lacks %s:\n%s", f, out)
		}
	}
}

// @T1-AC-291
func TestAccessLog_InvalidCorrelationIDReplacedAndNotLogged(t *testing.T) {
	var logs bytes.Buffer
	app, _ := newObsApp(t, &logs, "127.0.0.1")
	bad := "bad id\n{\"injected\":true}" + strings.Repeat("x", 100)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set(CorrelationHeader, "bad id with spaces")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	got := resp.Header.Get(CorrelationHeader)
	if got == "bad id with spaces" || !validCorrelationID(got) {
		t.Fatalf("invalid id kept or malformed replacement: %q", got)
	}
	do(t, app, http.MethodGet, "/healthz", map[string]string{CorrelationHeader: strings.Repeat("x", 100)})
	_ = bad
	if strings.Contains(logs.String(), "bad id") || strings.Contains(logs.String(), strings.Repeat("x", 65)) || strings.Contains(logs.String(), "injected") {
		t.Fatalf("received invalid id was logged:\n%s", logs.String())
	}
}

func TestCorrelationReachesTheRequestContext(t *testing.T) {
	var logs bytes.Buffer
	app, _ := newObsApp(t, &logs, "127.0.0.1")
	_, body := do(t, app, http.MethodGet, "/ctx", map[string]string{CorrelationHeader: "req-ctx-1"})
	if string(body) != "req-ctx-1" || !strings.Contains(logs.String(), `"correlation_id":"req-ctx-1"`) {
		t.Fatalf("context id %q, log %s", body, logs.String())
	}
}

func TestMetrics_RouteLabelIsPatternNotPath(t *testing.T) {
	app, _ := newObsApp(t, io.Discard, "127.0.0.1")
	do(t, app, http.MethodGet, "/healthz?user=someone", nil)
	out := metricsText(t, app)
	if !strings.Contains(out, `backspin_http_requests_total{method="GET",route="/healthz",class="2xx"} 1`) {
		t.Fatalf("missing healthz series:\n%s", out)
	}
	if strings.Contains(out, "someone") || strings.Contains(out, "?") {
		t.Fatalf("query leaked into metrics:\n%s", out)
	}
}

func TestMetrics_UnknownPathsShareOneLabel(t *testing.T) {
	app, _ := newObsApp(t, io.Discard, "127.0.0.1")
	for _, p := range []string{"/anything-12345", "/anything-67890", "/a/b/c"} {
		if resp, _ := do(t, app, http.MethodGet, p, nil); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: %d", p, resp.StatusCode)
		}
	}
	out := metricsText(t, app)
	if !strings.Contains(out, `route="unmatched",class="4xx"} 3`) || strings.Contains(out, "anything") || strings.Contains(out, "/a/b/c") {
		t.Fatalf("unknown paths not folded into one label:\n%s", out)
	}
}

// @T1-AC-143
func TestMetrics_PanicCountedAndEnvelopeReturned(t *testing.T) {
	var logs bytes.Buffer
	app, _ := newObsApp(t, &logs, "127.0.0.1")
	resp, body := do(t, app, http.MethodGet, "/boom", map[string]string{CorrelationHeader: "req-panic"})
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status %d", resp.StatusCode)
	}
	e := decodeError(t, body)
	if e.Code != "INTERNAL_ERROR" || e.CorrelationID != "req-panic" || strings.Contains(string(body), "CANARY-P") || strings.Contains(string(body), "goroutine") {
		t.Fatalf("envelope: %+v %s", e, body)
	}
	out := metricsText(t, app)
	if !strings.Contains(out, "backspin_panics_total 1") || !strings.Contains(out, `class="5xx"`) {
		t.Fatalf("panic not counted:\n%s", out)
	}
}

// @T1-AC-289
func TestMetricsEndpoint_InternalOnly(t *testing.T) {
	for _, tc := range []struct {
		remote string
		want   int
	}{{"127.0.0.1", 200}, {"::1", 200}, {"10.1.2.3", 200}, {"192.168.0.9", 200}, {"203.0.113.5", 404}, {"2001:db8::1", 404}, {"", 404}} {
		app, _ := newObsApp(t, io.Discard, tc.remote)
		resp, body := do(t, app, http.MethodGet, "/metrics", map[string]string{"X-Forwarded-For": "127.0.0.1", "X-Real-IP": "127.0.0.1"})
		if resp.StatusCode != tc.want {
			t.Errorf("remote %q: status %d, want %d", tc.remote, resp.StatusCode, tc.want)
		}
		if tc.want == 404 && (decodeError(t, body).Code != "NOT_FOUND" || strings.Contains(string(body), "backspin_")) {
			t.Errorf("remote %q: refusal is not the standard envelope: %s", tc.remote, body)
		}
	}
}

// @T1-AC-286
func TestTelemetryFailureNeverChangesResponse(t *testing.T) {
	app, m := newObsApp(t, failingWriter{}, "127.0.0.1")
	resp, _ := do(t, app, http.MethodGet, "/healthz", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("a failing log writer changed the response: %d", resp.StatusCode)
	}
	if m.dropped.Load() == 0 {
		t.Fatal("the dropped log line was not counted")
	}
	resp, _ = do(t, app, http.MethodGet, "/boom", nil)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("panic path with a failing writer: %d", resp.StatusCode)
	}
}

// @T1-AC-142
// @T1-AC-292
func TestProbes_NoDependencyDetails(t *testing.T) {
	app := New(Options{Logger: quietLogger(), Readiness: []ReadinessCheck{{Name: "database-primary-secret-name", Check: func(context.Context) error { return errors.New("dial tcp 10.0.0.5:5432") }}}})
	r1, b1 := do(t, app, http.MethodGet, "/readyz", nil)
	r2, b2 := do(t, app, http.MethodGet, "/healthz", nil)
	if r1.StatusCode != http.StatusServiceUnavailable || r2.StatusCode != http.StatusOK {
		t.Fatalf("readyz %d healthz %d", r1.StatusCode, r2.StatusCode)
	}
	for _, b := range []string{string(b1), string(b2)} {
		for _, bad := range []string{"database", "5432", "10.0.0.5", "dial", "postgres", "version"} {
			if strings.Contains(b, bad) {
				t.Errorf("probe body leaks %q: %s", bad, b)
			}
		}
	}
}
