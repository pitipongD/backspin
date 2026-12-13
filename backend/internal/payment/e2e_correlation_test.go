package payment

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/audit"
	"backspin/backend/internal/platform/correlation"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/outbox"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// One correlation ID, set once as the API middleware will, appears on the audit event, the outbox row, the worker's
// handler context and the worker's log line for a slip verification that confirms a booking.
// @T1-AC-138
// @T1-AC-072
func TestE2E_T1_AC_138_OneCorrelationAcrossAuditOutboxWorker(t *testing.T) {
	workerURL := os.Getenv("TEST_DATABASE_WORKER_URL")
	if workerURL == "" {
		t.Skip("TEST_DATABASE_WORKER_URL not set")
	}
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, in := ready(t, env, f, "corr1", time.Now())

	ctx := correlation.With(context.Background(), "req-138")
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := VerifySlip(ctx, tx, VerifyInput{PaymentID: in.ID, VerifierID: verifier, ReceivedMinor: in.AmountMinor, Now: time.Now()})
		return err
	})

	if count(t, env, "SELECT count(*) FROM audit_events WHERE action = 'slip.verify' AND correlation_id = 'req-138'") != 1 {
		t.Fatal("audit event lacks the correlation id")
	}
	if count(t, env, "SELECT count(*) FROM outbox_events WHERE aggregate_id = $1 AND event_type = 'booking.confirmed' AND correlation_id = 'req-138'", b.ID) != 1 {
		t.Fatal("outbox row lacks the correlation id")
	}

	pool, err := database.Open(context.Background(), workerURL, "corr-test-worker")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var seen string
	reg := outbox.NewRegistry()
	if err := reg.Register("booking.confirmed", "corr-test", func(ctx context.Context, _ pgx.Tx, ev outbox.Event) error {
		if ev.AggregateID == b.ID {
			seen = correlation.From(ctx)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	w, err := outbox.NewWorker(pool, reg, outbox.DefaultWorkerConfig(), slog.New(slog.NewJSONHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.Owner.Exec(context.Background(), "DELETE FROM inbox_events WHERE consumer = 'corr-test'")
	})
	if seen != "req-138" {
		t.Fatalf("worker handler saw %q", seen)
	}
	if !strings.Contains(logs.String(), `"correlation_id":"req-138"`) {
		t.Fatalf("worker log lacks the correlation id: %s", logs.String())
	}
	_ = audit.SlipVerify
}
