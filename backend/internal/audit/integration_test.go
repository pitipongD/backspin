package audit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
)

// The audit package cannot import testfixture (which imports pricing, which imports audit), so ids are literals.
var (
	actor  = "d0000000-0000-4000-8000-000000000970"
	target = "f0000000-0000-4000-8000-000000000971"
)

func inTx(t *testing.T, env *testdb.Env, org string, fn func(tx pgx.Tx) error) error {
	t.Helper()
	return env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{org}}, fn)
}

func event(org, action string) Event {
	return Event{OrganizationID: org, ActorID: actor, Action: action, TargetType: "refund", TargetID: target, Reason: "because",
		Detail: map[string]any{"amount_minor": 600}}
}

func TestRecordAndList_TenantScoped(t *testing.T) {
	env := testdb.Setup(t)
	ctx := WithCorrelation(context.Background(), "req-42")
	if err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error { return Record(ctx, tx, event(testdb.OrgA, "refund.approve")) }); err != nil {
		t.Fatal(err)
	}
	var got []Entry
	if err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		got, err = List(context.Background(), tx, testdb.OrgA, actor, Filter{TargetID: target}, time.Now())
		return
	}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Action != "refund.approve" || got[0].CorrelationID != "req-42" || got[0].ActorID != actor || got[0].Reason != "because" || got[0].Detail["amount_minor"] != float64(600) {
		t.Fatalf("entry: %+v", got)
	}
	// Another tenant sees nothing, and cannot ask for this tenant's organization either.
	var other []Entry
	if err := inTx(t, env, testdb.OrgB, func(tx pgx.Tx) (err error) {
		other, err = List(context.Background(), tx, testdb.OrgA, actor, Filter{}, time.Now())
		return
	}); err == nil && len(other) != 0 {
		t.Fatalf("tenant B read tenant A's audit events: %+v", other)
	}
}

func TestRecord_WithoutCorrelationStillHasOne(t *testing.T) {
	env := testdb.Setup(t)
	if err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error { return Record(context.Background(), tx, event(testdb.OrgA, "refund.approve")) }); err != nil {
		t.Fatal(err)
	}
	var c string
	if err := env.Owner.QueryRow(context.Background(), `SELECT correlation_id FROM audit_events WHERE target_id = $1`, target).Scan(&c); err != nil || len(c) < 8 {
		t.Fatalf("correlation id %q %v", c, err)
	}
}

func TestRecord_RejectsInvalidEventAndWritesNothing(t *testing.T) {
	env := testdb.Setup(t)
	bad := event(testdb.OrgA, "refund.approve")
	bad.Reason = " "
	err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error { return Record(context.Background(), tx, bad) })
	if !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("want ErrInvalidEvent, got %v", err)
	}
	var n int
	_ = env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_events`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d rows written", n)
	}
}

// @T1-AC-116
func TestList_IsItselfAudited(t *testing.T) {
	env := testdb.Setup(t)
	reader := "d0000000-0000-4000-8000-000000000972"
	call := func() []Entry {
		var got []Entry
		if err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
			got, err = List(context.Background(), tx, testdb.OrgA, reader, Filter{Action: "refund.approve", Limit: 10}, time.Now())
			return
		}); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error { return Record(context.Background(), tx, event(testdb.OrgA, "refund.approve")) }); err != nil {
		t.Fatal(err)
	}
	first := call()
	if len(first) != 1 {
		t.Fatalf("first read: %+v", first)
	}
	var n int
	_ = env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE action = 'audit.read' AND actor_id = $1 AND detail->>'action' = 'refund.approve'`, reader).Scan(&n)
	if n != 1 {
		t.Fatalf("expected exactly one audit.read event after one read, got %d", n)
	}
	// The read event is visible to the next read, which adds exactly one of its own.
	all := func() int {
		var got []Entry
		_ = inTx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
			got, err = List(context.Background(), tx, testdb.OrgA, reader, Filter{Action: "audit.read"}, time.Now())
			return
		})
		return len(got)
	}
	if got := all(); got != 1 {
		t.Fatalf("second read should see the first read event only, saw %d", got)
	}
	_ = env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE action = 'audit.read'`).Scan(&n)
	if n != 2 {
		t.Fatalf("two reads must leave two audit.read events, got %d", n)
	}
	if err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := List(context.Background(), tx, testdb.OrgA, "x", Filter{}, time.Now())
		return err
	}); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("a non-UUID reader must be refused: %v", err)
	}
}

func TestList_LimitBounds(t *testing.T) {
	env := testdb.Setup(t)
	for i := 0; i < 5; i++ {
		if err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error { return Record(context.Background(), tx, event(testdb.OrgA, "refund.approve")) }); err != nil {
			t.Fatal(err)
		}
	}
	var got []Entry
	_ = inTx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		got, err = List(context.Background(), tx, testdb.OrgA, actor, Filter{Action: "refund.approve", Limit: 3}, time.Now())
		return
	})
	if len(got) != 3 {
		t.Fatalf("limit not applied: %d", len(got))
	}
}
