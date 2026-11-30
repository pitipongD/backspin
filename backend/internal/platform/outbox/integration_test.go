package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"tennisone/backend/internal/platform/database"
)

// Integration tests run against the local container (scripts/db.sh up, migrate, roles). They need
// TEST_DATABASE_URL (API role), TEST_DATABASE_WORKER_URL (worker role) and TEST_DATABASE_OWNER_URL (owner, for
// inspection and cleanup) and refuse any host other than the local machine. Synthetic data only.

const (
	prefix   = "itest_"
	consumer = "itest_consumer"
)

type env struct {
	app, worker *database.Pool
	owner       *pgx.Conn
}

func requireLocal(t *testing.T, raw string) {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") {
		t.Fatalf("integration tests only run against a local database")
	}
}

func setup(t *testing.T) *env {
	t.Helper()
	appURL, workerURL, ownerURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_WORKER_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appURL == "" || workerURL == "" || ownerURL == "" {
		t.Skip("TEST_DATABASE_URL, TEST_DATABASE_WORKER_URL and TEST_DATABASE_OWNER_URL not set; skipping integration tests")
	}
	for _, u := range []string{appURL, workerURL, ownerURL} {
		requireLocal(t, u)
	}
	ctx := context.Background()
	e := &env{}
	var err error
	if e.app, err = database.Open(ctx, appURL, "outbox-test-app"); err != nil {
		t.Fatalf("open app: %v", err)
	}
	if e.worker, err = database.Open(ctx, workerURL, "outbox-test-worker"); err != nil {
		t.Fatalf("open worker: %v", err)
	}
	if e.owner, err = pgx.Connect(ctx, ownerURL); err != nil {
		t.Fatalf("connect owner")
	}
	clean := func() {
		// Owner is a superuser locally; only rows created by these tests (prefix itest_) are removed.
		if _, err := e.owner.Exec(ctx, "DELETE FROM inbox_events WHERE consumer LIKE $1", prefix+"%"); err != nil {
			t.Fatalf("cleanup inbox: %v", err)
		}
		if _, err := e.owner.Exec(ctx, "DELETE FROM outbox_events WHERE aggregate_type LIKE $1", prefix+"%"); err != nil {
			t.Fatalf("cleanup outbox: %v", err)
		}
	}
	clean()
	t.Cleanup(func() {
		clean()
		e.app.Close()
		e.worker.Close()
		_ = e.owner.Close(ctx)
	})
	return e
}

func aggID(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

func fastConfig() WorkerConfig {
	return WorkerConfig{
		PollInterval: 5 * time.Millisecond, BatchSize: 10, LockDuration: 30 * time.Second,
		MaxAttempts: 3, BackoffBase: time.Millisecond, BackoffMax: 2 * time.Millisecond,
	}
}

func (e *env) enqueue(t *testing.T, ev NewEvent) bool {
	t.Helper()
	var inserted bool
	err := e.app.WithTenantTx(context.Background(), database.TenantContext{}, func(tx pgx.Tx) error {
		var err error
		inserted, err = Enqueue(context.Background(), tx, ev)
		return err
	})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	return inserted
}

func (e *env) newWorker(t *testing.T, reg *Registry, cfg WorkerConfig) *Worker {
	t.Helper()
	w, err := NewWorker(e.worker, reg, cfg, nil)
	if err != nil {
		t.Fatalf("new worker: %v", err)
	}
	return w
}

type row struct {
	status, class string
	attempts      int
}

func (e *env) state(t *testing.T, aggType string) []row {
	t.Helper()
	rows, err := e.owner.Query(context.Background(),
		"SELECT status, COALESCE(last_error_class, ''), attempts FROM outbox_events WHERE aggregate_type = $1 ORDER BY seq", aggType)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.status, &r.class, &r.attempts); err != nil {
			t.Fatalf("scan: %v", err)
		}
		out = append(out, r)
	}
	return out
}

func (e *env) inboxCount(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.owner.QueryRow(context.Background(), "SELECT count(*) FROM inbox_events WHERE consumer = $1", consumer).Scan(&n); err != nil {
		t.Fatalf("inbox count: %v", err)
	}
	return n
}

func okHandler(count *int, mu *sync.Mutex) Handler {
	return func(context.Context, pgx.Tx, Event) error {
		mu.Lock()
		defer mu.Unlock()
		*count++
		return nil
	}
}

func TestEnqueueAndProcessOnce(t *testing.T) {
	e := setup(t)
	typ := prefix + "basic"
	e.enqueue(t, NewEvent{AggregateType: typ, AggregateID: aggID(1), EventType: "itest.created", CorrelationID: "corr-1"})

	var n int
	var mu sync.Mutex
	reg := NewRegistry()
	_ = reg.Register("itest.created", consumer, okHandler(&n, &mu))
	w := e.newWorker(t, reg, fastConfig())

	if got, err := w.RunOnce(context.Background()); err != nil || got != 1 {
		t.Fatalf("RunOnce = %d, %v", got, err)
	}
	if got, _ := w.RunOnce(context.Background()); got != 0 {
		t.Fatalf("nothing should be left to claim, got %d", got)
	}
	st := e.state(t, typ)
	if n != 1 || len(st) != 1 || st[0].status != "processed" || st[0].attempts != 1 || e.inboxCount(t) != 1 {
		t.Fatalf("unexpected result: handled=%d state=%+v inbox=%d", n, st, e.inboxCount(t))
	}
}

func TestRedeliveryDoesNotRepeatTheEffect(t *testing.T) {
	e := setup(t)
	typ := prefix + "redeliver"
	e.enqueue(t, NewEvent{AggregateType: typ, AggregateID: aggID(2), EventType: "itest.created"})
	var n int
	var mu sync.Mutex
	reg := NewRegistry()
	_ = reg.Register("itest.created", consumer, okHandler(&n, &mu))
	w := e.newWorker(t, reg, fastConfig())
	if _, err := w.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Simulate at-least-once redelivery: the event becomes pending again after it was applied.
	if _, err := e.owner.Exec(context.Background(),
		"UPDATE outbox_events SET status = 'pending', processed_at = NULL WHERE aggregate_type = $1", typ); err != nil {
		t.Fatal(err)
	}
	if _, err := w.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := e.state(t, typ); n != 1 || st[0].status != "processed" || e.inboxCount(t) != 1 {
		t.Fatalf("effect repeated or event stuck: handled=%d state=%+v", n, st)
	}
}

func TestDedupeKeyIgnoresSecondEvent(t *testing.T) {
	e := setup(t)
	typ := prefix + "dedupe"
	first := e.enqueue(t, NewEvent{AggregateType: typ, AggregateID: aggID(3), EventType: "x", DedupeKey: prefix + "key-1"})
	second := e.enqueue(t, NewEvent{AggregateType: typ, AggregateID: aggID(3), EventType: "x", DedupeKey: prefix + "key-1"})
	if !first || second || len(e.state(t, typ)) != 1 {
		t.Fatalf("dedupe failed: first=%v second=%v rows=%d", first, second, len(e.state(t, typ)))
	}
	if _, err := e.owner.Exec(context.Background(), "DELETE FROM outbox_events WHERE dedupe_key = $1", prefix+"key-1"); err != nil {
		t.Fatal(err)
	}
}

func TestEnqueueRollsBackWithTheTransaction(t *testing.T) {
	e := setup(t)
	typ := prefix + "rollback"
	boom := errors.New("domain failure")
	err := e.app.WithTenantTx(context.Background(), database.TenantContext{}, func(tx pgx.Tx) error {
		if _, err := Enqueue(context.Background(), tx, NewEvent{AggregateType: typ, AggregateID: aggID(4), EventType: "x"}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) || len(e.state(t, typ)) != 0 {
		t.Fatalf("event survived a rolled-back change: err=%v rows=%d", err, len(e.state(t, typ)))
	}
}

func TestEventsOfOneAggregateRunInOrderAcrossConcurrentWorkers(t *testing.T) {
	e := setup(t)
	typ := prefix + "order"
	const perAggregate = 8
	for i := 0; i < perAggregate; i++ {
		for agg := 10; agg <= 11; agg++ { // two aggregates interleaved
			e.enqueue(t, NewEvent{AggregateType: typ, AggregateID: aggID(agg), EventType: "itest.step",
				Payload: []byte(fmt.Sprintf(`{"i":%d}`, i))})
		}
	}
	var mu sync.Mutex
	seen := map[string][]int{}
	inflight := map[string]int{}
	violation := ""
	reg := NewRegistry()
	_ = reg.Register("itest.step", consumer, func(_ context.Context, _ pgx.Tx, ev Event) error {
		mu.Lock()
		inflight[ev.AggregateID]++
		if inflight[ev.AggregateID] > 1 {
			violation = "two events of one aggregate ran at the same time"
		}
		var p struct{ I int }
		if err := json.Unmarshal(ev.Payload, &p); err != nil {
			violation = "bad payload"
		}
		seen[ev.AggregateID] = append(seen[ev.AggregateID], p.I)
		mu.Unlock()
		time.Sleep(3 * time.Millisecond)
		mu.Lock()
		inflight[ev.AggregateID]--
		mu.Unlock()
		return nil
	})
	cfg := fastConfig()
	cfg.BatchSize = 4

	var wg sync.WaitGroup
	for i := 0; i < 3; i++ { // three concurrent workers
		wg.Add(1)
		w := e.newWorker(t, reg, cfg)
		go func() {
			defer wg.Done()
			deadline := time.Now().Add(20 * time.Second)
			for time.Now().Before(deadline) {
				done := true
				for _, r := range e.stateSafe(typ) {
					if r.status != "processed" {
						done = false
					}
				}
				if done {
					return
				}
				if _, err := w.RunOnce(context.Background()); err != nil {
					return
				}
				time.Sleep(2 * time.Millisecond)
			}
		}()
	}
	wg.Wait()

	if violation != "" {
		t.Fatal(violation)
	}
	for agg, got := range seen {
		if len(got) != perAggregate {
			t.Fatalf("aggregate %s: processed %d of %d events: %v", agg, len(got), perAggregate, got)
		}
		for i, v := range got {
			if v != i {
				t.Fatalf("aggregate %s processed out of order: %v", agg, got)
			}
		}
	}
	if len(seen) != 2 {
		t.Fatalf("expected both aggregates to run, saw %d", len(seen))
	}
}

// stateSafe reads state through a fresh connection so concurrent goroutines never share the owner connection.
func (e *env) stateSafe(aggType string) []row {
	conn, err := pgx.Connect(context.Background(), os.Getenv("TEST_DATABASE_OWNER_URL"))
	if err != nil {
		return nil
	}
	defer conn.Close(context.Background())
	rows, err := conn.Query(context.Background(),
		"SELECT status, COALESCE(last_error_class, ''), attempts FROM outbox_events WHERE aggregate_type = $1", aggType)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		var r row
		if rows.Scan(&r.status, &r.class, &r.attempts) == nil {
			out = append(out, r)
		}
	}
	return out
}

func TestFailureRetriesThenDeadWithoutStoringTheMessage(t *testing.T) {
	e := setup(t)
	typ := prefix + "fail"
	e.enqueue(t, NewEvent{AggregateType: typ, AggregateID: aggID(20), EventType: "itest.fail"})
	calls := 0
	reg := NewRegistry()
	_ = reg.Register("itest.fail", consumer, func(context.Context, pgx.Tx, Event) error {
		calls++
		return classed{msg: "customer phone 0812345678 secret-detail"}
	})
	w := e.newWorker(t, reg, fastConfig())
	for i := 0; i < 50 && (len(e.state(t, typ)) == 0 || e.state(t, typ)[0].status != "dead"); i++ {
		_, _ = w.RunOnce(context.Background())
		time.Sleep(5 * time.Millisecond)
	}
	st := e.state(t, typ)
	if calls != 3 || st[0].status != "dead" || st[0].attempts != 3 || st[0].class != "my_class" {
		t.Fatalf("unexpected: calls=%d state=%+v", calls, st)
	}
	if e.inboxCount(t) != 0 {
		t.Fatal("a failed handler must leave no inbox row")
	}
}

func TestFailedEventBlocksLaterEventsOfTheSameAggregate(t *testing.T) {
	e := setup(t)
	typ := prefix + "block"
	e.enqueue(t, NewEvent{AggregateType: typ, AggregateID: aggID(30), EventType: "itest.first"})
	e.enqueue(t, NewEvent{AggregateType: typ, AggregateID: aggID(30), EventType: "itest.second"})
	secondRan := false
	reg := NewRegistry()
	_ = reg.Register("itest.first", consumer, func(context.Context, pgx.Tx, Event) error { return errors.New("fail") })
	_ = reg.Register("itest.second", consumer+"_2", func(context.Context, pgx.Tx, Event) error { secondRan = true; return nil })
	cfg := fastConfig()
	cfg.BackoffBase, cfg.BackoffMax = time.Hour, time.Hour // the retry is not due during the test
	w := e.newWorker(t, reg, cfg)
	for i := 0; i < 3; i++ {
		_, _ = w.RunOnce(context.Background())
	}
	st := e.state(t, typ)
	if secondRan || st[0].status != "pending" || st[1].status != "pending" || st[1].attempts != 0 {
		t.Fatalf("later event must wait for the failed earlier one: secondRan=%v state=%+v", secondRan, st)
	}
}

func TestUnknownEventTypeBecomesDeadWithNoHandler(t *testing.T) {
	e := setup(t)
	typ := prefix + "nohandler"
	e.enqueue(t, NewEvent{AggregateType: typ, AggregateID: aggID(40), EventType: "itest.unknown"})
	w := e.newWorker(t, NewRegistry(), fastConfig())
	for i := 0; i < 50 && (len(e.state(t, typ)) == 0 || e.state(t, typ)[0].status != "dead"); i++ {
		_, _ = w.RunOnce(context.Background())
		time.Sleep(5 * time.Millisecond)
	}
	if st := e.state(t, typ); st[0].status != "dead" || st[0].class != "no_handler" {
		t.Fatalf("unexpected: %+v", st)
	}
}

func TestPanickingHandlerIsContained(t *testing.T) {
	e := setup(t)
	typ := prefix + "panic"
	e.enqueue(t, NewEvent{AggregateType: typ, AggregateID: aggID(50), EventType: "itest.panic"})
	reg := NewRegistry()
	_ = reg.Register("itest.panic", consumer, func(context.Context, pgx.Tx, Event) error { panic("boom") })
	w := e.newWorker(t, reg, fastConfig())
	if _, err := w.RunOnce(context.Background()); err != nil {
		t.Fatalf("a handler panic must not crash the worker: %v", err)
	}
	if st := e.state(t, typ); st[0].status != "pending" || st[0].class != "panic" || e.inboxCount(t) != 0 {
		t.Fatalf("unexpected: %+v inbox=%d", st, e.inboxCount(t))
	}
}

func TestExpiredLeaseIsReclaimed(t *testing.T) {
	e := setup(t)
	typ := prefix + "crash"
	e.enqueue(t, NewEvent{AggregateType: typ, AggregateID: aggID(60), EventType: "itest.created"})
	// A worker claimed the event and then crashed: processing with a lease that has expired.
	if _, err := e.owner.Exec(context.Background(),
		"UPDATE outbox_events SET status = 'processing', attempts = 1, locked_until = now() - interval '1 minute' WHERE aggregate_type = $1", typ); err != nil {
		t.Fatal(err)
	}
	var n int
	var mu sync.Mutex
	reg := NewRegistry()
	_ = reg.Register("itest.created", consumer, okHandler(&n, &mu))
	w := e.newWorker(t, reg, fastConfig())
	if _, err := w.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := e.state(t, typ); n != 1 || st[0].status != "processed" || st[0].attempts != 2 {
		t.Fatalf("unexpected: handled=%d state=%+v", n, st)
	}
}

func TestLiveLeaseIsNotStolen(t *testing.T) {
	e := setup(t)
	typ := prefix + "lease"
	e.enqueue(t, NewEvent{AggregateType: typ, AggregateID: aggID(70), EventType: "itest.created"})
	if _, err := e.owner.Exec(context.Background(),
		"UPDATE outbox_events SET status = 'processing', attempts = 1, locked_until = now() + interval '1 hour' WHERE aggregate_type = $1", typ); err != nil {
		t.Fatal(err)
	}
	var n int
	var mu sync.Mutex
	reg := NewRegistry()
	_ = reg.Register("itest.created", consumer, okHandler(&n, &mu))
	w := e.newWorker(t, reg, fastConfig())
	if got, _ := w.RunOnce(context.Background()); got != 0 || n != 0 {
		t.Fatalf("an event under a live lease was claimed (claimed=%d handled=%d)", got, n)
	}
}

func TestLostLeaseRollsBackTheAttempt(t *testing.T) {
	e := setup(t)
	typ := prefix + "fence"
	e.enqueue(t, NewEvent{AggregateType: typ, AggregateID: aggID(80), EventType: "itest.created"})
	reg := NewRegistry()
	_ = reg.Register("itest.created", consumer, func(ctx context.Context, tx pgx.Tx, ev Event) error {
		// Another worker re-claims the event while this handler is running.
		_, err := e.owner.Exec(ctx, "UPDATE outbox_events SET attempts = attempts + 1 WHERE seq = $1", ev.Seq)
		return err
	})
	w := e.newWorker(t, reg, fastConfig())
	if _, err := w.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := e.state(t, typ)
	if st[0].status != "processing" || st[0].attempts != 2 || e.inboxCount(t) != 0 {
		t.Fatalf("a stale attempt must not complete the event or leave an inbox row: %+v inbox=%d", st, e.inboxCount(t))
	}
}

func TestRunStopsWhenContextIsCancelled(t *testing.T) {
	e := setup(t)
	w := e.newWorker(t, NewRegistry(), fastConfig())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	time.Sleep(30 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not stop after cancellation")
	}
}
