package identity

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func (h *harness) session(t *testing.T) Credentials {
	t.Helper()
	h.register(t, "known@example.com", userPassword)
	c, err := h.signIn("known@example.com", userPassword, "s1", t0)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// @T1-AC-077
func TestAuthenticate_ExpiredRevokedAndUnknown(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	c := h.session(t)
	if _, err := Authenticate(ctx, h.env.App, t0.Add(h.cfg.AccessTTL).Add(time.Second), c.Access); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expired: %v", err)
	}
	if _, err := Authenticate(ctx, h.env.App, t0, "not-a-credential"); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := Authenticate(ctx, h.env.App, t0, ""); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("empty: %v", err)
	}
	if err := SignOut(ctx, h.env.App, t0, c.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := Authenticate(ctx, h.env.App, t0, c.Access); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("revoked: %v", err)
	}
	if _, err := Refresh(ctx, h.env.App, h.cfg, t0, c.Refresh); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("a signed-out session must not refresh: %v", err)
	}
}

// @T1-AC-005
func TestRefresh_RotatesAndOldCredentialIsRejected(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	c1 := h.session(t)
	c2, err := Refresh(ctx, h.env.App, h.cfg, t0.Add(time.Minute), c1.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	if c2.Access == c1.Access || c2.Refresh == c1.Refresh || c2.SessionID != c1.SessionID {
		t.Fatal("rotation must issue new credentials in the same session")
	}
	if _, err := Authenticate(ctx, h.env.App, t0.Add(time.Minute), c1.Access); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("the old access credential must stop working: %v", err)
	}
	if _, err := Authenticate(ctx, h.env.App, t0.Add(time.Minute), c2.Access); err != nil {
		t.Fatalf("the new access credential must work: %v", err)
	}
	if _, err := Refresh(ctx, h.env.App, h.cfg, t0, "unknown-credential"); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("unknown refresh: %v", err)
	}
	if _, err := Refresh(ctx, h.env.App, h.cfg, c2.RefreshExpiresAt.Add(time.Second), c2.Refresh); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("expired refresh: %v", err)
	}
}

// @T1-AC-005
func TestRefresh_ReuseRevokesTheFamily(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	c1 := h.session(t)
	c2, err := Refresh(ctx, h.env.App, h.cfg, t0.Add(time.Minute), c1.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Refresh(ctx, h.env.App, h.cfg, t0.Add(2*time.Minute), c1.Refresh); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("reuse must be rejected: %v", err)
	}
	if _, err := Authenticate(ctx, h.env.App, t0.Add(2*time.Minute), c2.Access); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("the newest access credential must die with the family: %v", err)
	}
	if _, err := Refresh(ctx, h.env.App, h.cfg, t0.Add(2*time.Minute), c2.Refresh); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("the newest refresh credential must die with the family: %v", err)
	}
	if n := h.count(t, `SELECT count(*) FROM security_events WHERE kind = 'refresh_reuse' AND session_id IS NOT NULL AND user_id IS NOT NULL`); n != 1 {
		t.Fatalf("one refresh_reuse event expected, got %d", n)
	}
}

// @T1-AC-005
func TestRefresh_ConcurrentUseOfOneCredential(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	c := h.session(t)
	// Hold the refresh row from outside so all 20 requests reach the lock together; then release them at once.
	gate, err := h.env.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gate.Exec(ctx, `SELECT 1 FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`, HashToken(c.Refresh)); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make([]error, 20)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, results[i] = Refresh(ctx, h.env.App, h.cfg, t0.Add(time.Minute), c.Refresh)
		}()
	}
	time.Sleep(500 * time.Millisecond)
	if err := gate.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	ok := 0
	for _, err := range results {
		if err == nil {
			ok++
		} else if !errors.Is(err, ErrInvalidSession) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("exactly one refresh may succeed, got %d", ok)
	}
	if n := h.count(t, `SELECT count(*) FROM sessions WHERE revoked_at IS NOT NULL`); n != 1 {
		t.Fatal("the family must be revoked once the credential was presented twice")
	}
}

// @T1-AC-079
func TestRevokeAllSessions(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	c1 := h.session(t)
	c2, err := h.signIn("known@example.com", userPassword, "s2", t0)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := Authenticate(ctx, h.env.App, t0, c1.Access)
	if err := RevokeAllSessions(ctx, h.env.App, t0, p.UserID); err != nil {
		t.Fatal(err)
	}
	for _, c := range []Credentials{c1, c2} {
		if _, err := Authenticate(ctx, h.env.App, t0, c.Access); !errors.Is(err, ErrInvalidSession) {
			t.Fatalf("every session must be revoked: %v", err)
		}
	}
	if n := h.count(t, `SELECT count(*) FROM security_events WHERE kind = 'sessions_revoked'`); n != 1 {
		t.Fatalf("one event expected, got %d", n)
	}
}
