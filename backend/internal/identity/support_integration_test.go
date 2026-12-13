package identity

import (
	"context"
	"testing"
	"time"

	"backspin/backend/internal/platform/testdb"
)

var t0 = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

type harness struct {
	env  *testdb.Env
	cfg  Config
	sink *LocalSink
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	env := testdb.Setup(t)
	cfg := DefaultConfig()
	cfg.PBKDF2Iterations = 1000 // tests do not need the production cost
	sink, err := NewLocalSink("test")
	if err != nil {
		t.Fatal(err)
	}
	return &harness{env: env, cfg: cfg, sink: sink}
}

// register runs a full registration and returns the user ID.
func (h *harness) register(t *testing.T, identifier, password string) string {
	t.Helper()
	ctx := context.Background()
	if err := StartRegistration(ctx, h.env.App, h.sink, h.cfg, t0, identifier, password); err != nil {
		t.Fatalf("start: %v", err)
	}
	_, norm, _ := NormalizeIdentifier(identifier)
	id, err := CompleteRegistration(ctx, h.env.App, h.cfg, t0.Add(time.Minute), identifier, h.sink.LastCode(norm))
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	return id
}

func (h *harness) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := h.env.Owner.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
