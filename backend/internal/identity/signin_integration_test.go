package identity

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"backspin/backend/internal/platform/database"
)

const userPassword = "correct horse battery"

func (h *harness) signIn(identifier, password, source string, at time.Time) (Credentials, error) {
	return SignIn(context.Background(), h.env.App, h.cfg, at, identifier, password, source, "test-device")
}

// @T1-AC-078
func TestSignIn_UnknownWrongAndUnverifiedAreTheSameError(t *testing.T) {
	h := newHarness(t)
	h.register(t, "known@example.com", userPassword)
	// a challenge that was never completed: the identifier is not an account yet
	if err := StartRegistration(context.Background(), h.env.App, h.sink, h.cfg, t0, "pending@example.com", userPassword); err != nil {
		t.Fatal(err)
	}
	_, e1 := h.signIn("nobody@example.com", userPassword, "s1", t0)
	_, e2 := h.signIn("known@example.com", "wrong password here", "s1", t0)
	_, e3 := h.signIn("pending@example.com", userPassword, "s1", t0)
	_, e4 := h.signIn("not an identifier", userPassword, "s1", t0)
	for i, err := range []error{e1, e2, e3, e4} {
		if !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("case %d: want ErrInvalidCredentials, got %v", i, err)
		}
	}
	if e1.Error() != e2.Error() || e2.Error() != e3.Error() || e3.Error() != e4.Error() {
		t.Fatal("the error text must be identical in every case")
	}
}

// @T1-AC-001
func TestSignIn_CreatesSessionAndAuthenticates(t *testing.T) {
	h := newHarness(t)
	uid := h.register(t, "known@example.com", userPassword)
	creds, err := h.signIn("Known@Example.com", userPassword, "s1", t0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Authenticate(context.Background(), h.env.App, t0.Add(time.Minute), creds.Access)
	if err != nil || p.UserID != uid || p.SessionID != creds.SessionID {
		t.Fatalf("authenticate: %+v %v", p, err)
	}
	if !creds.AccessExpiresAt.Equal(t0.Add(h.cfg.AccessTTL)) || !creds.RefreshExpiresAt.Equal(t0.Add(h.cfg.RefreshTTL)) {
		t.Fatalf("lifetimes must follow the configuration: %+v", creds)
	}
	if n := h.count(t, `SELECT count(*) FROM sessions WHERE access_hash = $1`, HashToken(creds.Access)); n != 1 {
		t.Fatal("the access credential must be stored hashed")
	}
	phone := h.register(t, "0812345678", userPassword)
	if c2, err := h.signIn("+66 81 234 5678", userPassword, "s1", t0); err != nil {
		t.Fatal(err)
	} else if p2, _ := Authenticate(context.Background(), h.env.App, t0, c2.Access); p2.UserID != phone {
		t.Fatal("phone sign-in must reach the phone identity")
	}
}

// @T1-AC-075
func TestSignIn_ThrottlesPerIdentifierAndPerSource(t *testing.T) {
	h := newHarness(t)
	h.register(t, "known@example.com", userPassword)
	for i := 0; i < h.cfg.FailuresPerIdentifier; i++ {
		if _, err := h.signIn("known@example.com", "wrong password here", "s1", t0); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	for i := 0; i < 3; i++ {
		if _, err := h.signIn("known@example.com", userPassword, "other-source", t0.Add(time.Minute)); !errors.Is(err, ErrThrottled) {
			t.Fatalf("the right password after the limit must be throttled, got %v", err)
		}
	}
	if n := h.count(t, `SELECT count(*) FROM security_events WHERE kind = 'throttled'`); n != 1 {
		t.Fatalf("one throttle event per window expected, got %d", n)
	}
	// the window passes
	if _, err := h.signIn("known@example.com", userPassword, "other-source", t0.Add(h.cfg.FailureWindow+time.Minute)); err != nil {
		t.Fatalf("after the window sign-in must work: %v", err)
	}
	// per source: many different identifiers from one source
	for i := 0; i < h.cfg.FailuresPerSource; i++ {
		_, _ = h.signIn("ghost"+string(rune('a'+i))+"@example.com", "wrong password here", "noisy", t0)
	}
	if _, err := h.signIn("known@example.com", userPassword, "noisy", t0); !errors.Is(err, ErrThrottled) {
		t.Fatalf("the noisy source must be throttled, got %v", err)
	}
	if _, err := h.signIn("known@example.com", userPassword, "quiet", t0); err != nil {
		t.Fatalf("another source must be unaffected: %v", err)
	}
}

// @T1-AC-075
func TestThrottle_SurvivesRestart(t *testing.T) {
	h := newHarness(t)
	h.register(t, "known@example.com", userPassword)
	for i := 0; i < h.cfg.FailuresPerIdentifier; i++ {
		_, _ = h.signIn("known@example.com", "wrong password here", "s1", t0)
	}
	fresh, err := database.Open(context.Background(), os.Getenv("TEST_DATABASE_URL"), "backspin-test-restart")
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if _, err := SignIn(context.Background(), fresh, h.cfg, t0, "known@example.com", userPassword, "s2", "d"); !errors.Is(err, ErrThrottled) {
		t.Fatalf("a new process must see the same counters, got %v", err)
	}
}

// @T1-AC-001
func TestSignIn_RehashesLowIterationHash(t *testing.T) {
	h := newHarness(t)
	old, _ := HashPassword(userPassword, 500)
	if _, err := h.env.Owner.Exec(context.Background(), `INSERT INTO users (email_normalized, email_verified_at, password_hash) VALUES ('old@example.com', now(), $1)`, old); err != nil {
		t.Fatal(err)
	}
	if _, err := h.signIn("old@example.com", userPassword, "s1", t0); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := h.env.Owner.QueryRow(context.Background(), `SELECT password_hash FROM users WHERE email_normalized = 'old@example.com'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if ok, it := VerifyPassword(userPassword, stored); !ok || it != h.cfg.PBKDF2Iterations || stored == old {
		t.Fatalf("hash must be upgraded and still verify: ok=%v it=%d", ok, it)
	}
}

// @T1-AC-078
func TestSignIn_DisabledUserIsRefused(t *testing.T) {
	h := newHarness(t)
	h.register(t, "known@example.com", userPassword)
	if _, err := h.env.Owner.Exec(context.Background(), `UPDATE users SET status = 'disabled'`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.signIn("known@example.com", userPassword, "s1", t0); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("want ErrInvalidCredentials, got %v", err)
	}
}

// @T1-AC-001
func TestNoSecretsInErrorsEventsOrLogs(t *testing.T) {
	h := newHarness(t)
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(prev)
	ctx := context.Background()
	pw := strings.Join([]string{"Zebra", "Quartz", "9981", "plain"}, "-")
	var seen []string
	note := func(err error) {
		if err != nil {
			seen = append(seen, err.Error())
		}
	}
	note(StartRegistration(ctx, h.env.App, h.sink, h.cfg, t0, "n@example.com", pw))
	code := h.sink.LastCode("n@example.com")
	_, err := CompleteRegistration(ctx, h.env.App, h.cfg, t0, "n@example.com", "999999")
	note(err)
	_, err = CompleteRegistration(ctx, h.env.App, h.cfg, t0, "n@example.com", code)
	note(err)
	_, err = h.signIn("n@example.com", "wrong password here", "s1", t0)
	note(err)
	c1, err := h.signIn("n@example.com", pw, "s1", t0)
	note(err)
	c2, err := Refresh(ctx, h.env.App, h.cfg, t0, c1.Refresh)
	note(err)
	_, err = Refresh(ctx, h.env.App, h.cfg, t0, c1.Refresh) // reuse: raises a security event
	note(err)
	for i := 0; i < h.cfg.FailuresPerIdentifier; i++ {
		_, _ = h.signIn("n@example.com", "wrong password here", "s9", t0)
	}
	_, err = h.signIn("n@example.com", pw, "s9", t0) // throttled
	note(err)
	secrets := []string{pw, code, c1.Access, c1.Refresh, c2.Access, c2.Refresh, "wrong password here"}
	var events strings.Builder
	rows, err := h.env.Owner.Query(ctx, `SELECT row_to_json(e)::text FROM security_events e`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		events.WriteString(s)
	}
	rows.Close()
	if events.Len() == 0 {
		t.Fatal("this run should have produced security events")
	}
	haystack := strings.Join(seen, "\n") + events.String() + logs.String()
	for _, s := range secrets {
		if strings.Contains(haystack, s) {
			t.Fatalf("a secret appears in an error, event or log: %q", s)
		}
	}
	if strings.Contains(haystack, "n@example.com") {
		t.Fatal("a raw identifier appears in an error, event or log")
	}
}
