package outbox

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/correlation"
	"backspin/backend/internal/platform/database"
)

func (e *env) enqueueCtx(t *testing.T, ctx context.Context, ev NewEvent) {
	t.Helper()
	if err := e.app.WithTenantTx(ctx, database.TenantContext{}, func(tx pgx.Tx) error {
		_, err := Enqueue(ctx, tx, ev)
		return err
	}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
}

func (e *env) storedCorrelation(t *testing.T, aggType string) (string, bool) {
	t.Helper()
	var id *string
	if err := e.owner.QueryRow(context.Background(), "SELECT correlation_id FROM outbox_events WHERE aggregate_type = $1", aggType).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if id == nil {
		return "", false
	}
	return *id, true
}

func TestEnqueue_UsesContextCorrelationWhenEventHasNone(t *testing.T) {
	e := setup(t)
	typ := prefix + "corr-ctx"
	e.enqueueCtx(t, correlation.With(context.Background(), "req-ctx"), NewEvent{AggregateType: typ, AggregateID: aggID(11), EventType: "itest.created"})
	if id, ok := e.storedCorrelation(t, typ); !ok || id != "req-ctx" {
		t.Fatalf("stored %q %v, want req-ctx", id, ok)
	}
}

func TestEnqueue_ExplicitCorrelationWins(t *testing.T) {
	e := setup(t)
	typ := prefix + "corr-explicit"
	e.enqueueCtx(t, correlation.With(context.Background(), "req-ctx"), NewEvent{AggregateType: typ, AggregateID: aggID(12), EventType: "itest.created", CorrelationID: "explicit"})
	if id, _ := e.storedCorrelation(t, typ); id != "explicit" {
		t.Fatalf("stored %q, want explicit", id)
	}
}

func TestEnqueue_NoCorrelationStaysNull(t *testing.T) {
	e := setup(t)
	typ := prefix + "corr-none"
	e.enqueueCtx(t, context.Background(), NewEvent{AggregateType: typ, AggregateID: aggID(13), EventType: "itest.created"})
	if _, ok := e.storedCorrelation(t, typ); ok {
		t.Fatal("no id anywhere must stay null")
	}
}

func TestEnqueue_TooLongContextIDIsDroppedNotRejected(t *testing.T) {
	e := setup(t)
	typ := prefix + "corr-long"
	e.enqueueCtx(t, correlation.With(context.Background(), strings.Repeat("x", 65)), NewEvent{AggregateType: typ, AggregateID: aggID(14), EventType: "itest.created"})
	if _, ok := e.storedCorrelation(t, typ); ok {
		t.Fatal("an over-long id must not be stored")
	}
}

// @T1-AC-072
func TestWorker_HandlerContextCarriesEventCorrelation(t *testing.T) {
	e := setup(t)
	typ := prefix + "corr-worker"
	e.enqueueCtx(t, correlation.With(context.Background(), "req-worker"), NewEvent{AggregateType: typ, AggregateID: aggID(15), EventType: "itest.created"})
	var seen string
	reg := NewRegistry()
	_ = reg.Register("itest.created", consumer, func(ctx context.Context, _ pgx.Tx, _ Event) error {
		seen = correlation.From(ctx)
		return nil
	})
	if n, err := e.newWorker(t, reg, fastConfig()).RunOnce(context.Background()); err != nil || n != 1 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
	if seen != "req-worker" {
		t.Fatalf("handler saw %q", seen)
	}
}
