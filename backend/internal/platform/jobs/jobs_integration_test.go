package jobs

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"backspin/backend/internal/platform/testdb"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

type fixture struct {
	env  *testdb.Env
	name string
	log  *syncBuffer
}

// newFixture inserts one job row of its own (never the seeded production job) and removes it afterwards.
func newFixture(t *testing.T, dueIn time.Duration, intervalSeconds int) *fixture {
	t.Helper()
	env := testdb.Setup(t)
	name := "test.job." + strings.ReplaceAll(strings.ToLower(t.Name()), "/", ".")
	ctx := context.Background()
	if _, err := env.Owner.Exec(ctx, "DELETE FROM scheduled_jobs WHERE name = $1", name); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Owner.Exec(ctx,
		"INSERT INTO scheduled_jobs (name, interval_seconds, next_run_at) VALUES ($1, $2, now() + $3 * interval '1 second')",
		name, intervalSeconds, dueIn.Seconds()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = env.Owner.Exec(ctx, "DELETE FROM scheduled_jobs WHERE name = $1", name) })
	return &fixture{env: env, name: name, log: &syncBuffer{}}
}

func (f *fixture) runner(t *testing.T, j Job) *Runner {
	t.Helper()
	reg := NewRegistry()
	if err := reg.Register(f.name, j); err != nil {
		t.Fatal(err)
	}
	r, err := NewRunner(testdb.OpenWorker(t), reg, Config{PollInterval: 10 * time.Millisecond, Lease: time.Minute},
		slog.New(slog.NewJSONHandler(f.log, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

type row struct {
	nextRun, lockedUntil, finished *time.Time
	token                          int64
	errClass                       *string
}

func (f *fixture) row(t *testing.T) (r row) {
	t.Helper()
	err := f.env.Owner.QueryRow(context.Background(),
		"SELECT next_run_at, locked_until, last_finished_at, lock_token, last_error_class FROM scheduled_jobs WHERE name = $1", f.name).
		Scan(&r.nextRun, &r.lockedUntil, &r.finished, &r.token, &r.errClass)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRunOnce_RunsDueJobAndReschedules(t *testing.T) {
	f := newFixture(t, -time.Second, 3600)
	var calls int32
	ran, err := f.runner(t, func(context.Context) error { atomic.AddInt32(&calls, 1); return nil }).RunOnce(context.Background())
	if err != nil || !ran || calls != 1 {
		t.Fatalf("ran=%v err=%v calls=%d", ran, err, calls)
	}
	r := f.row(t)
	if r.lockedUntil != nil || r.errClass != nil || r.token != 1 || r.finished == nil {
		t.Fatalf("row after run: %+v", r)
	}
	if d := time.Until(*r.nextRun); d < 59*time.Minute || d > 61*time.Minute {
		t.Fatalf("next run in %s, want about an hour", d)
	}
}

func TestRunOnce_NothingDueReturnsFalse(t *testing.T) {
	f := newFixture(t, time.Hour, 3600)
	var calls int32
	ran, err := f.runner(t, func(context.Context) error { atomic.AddInt32(&calls, 1); return nil }).RunOnce(context.Background())
	if err != nil || ran || calls != 0 {
		t.Fatalf("ran=%v err=%v calls=%d", ran, err, calls)
	}
}

func TestRunOnce_IgnoresUnregisteredJob(t *testing.T) {
	f := newFixture(t, -time.Second, 3600)
	reg := NewRegistry()
	if err := reg.Register("test.job.some-other-name", func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	r, err := NewRunner(testdb.OpenWorker(t), reg, DefaultConfig(), slog.New(slog.NewJSONHandler(f.log, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if ran, err := r.RunOnce(context.Background()); err != nil || ran {
		t.Fatalf("ran=%v err=%v", ran, err)
	}
	if tok := f.row(t).token; tok != 0 {
		t.Fatalf("an unregistered job was claimed, token %d", tok)
	}
}

func TestRunOnce_OnlyOneRunnerRunsADueJob(t *testing.T) {
	f := newFixture(t, -time.Second, 3600)
	var calls, ranCount int32
	job := func(context.Context) error {
		atomic.AddInt32(&calls, 1)
		time.Sleep(200 * time.Millisecond)
		return nil
	}
	runners := make([]*Runner, 8)
	for i := range runners {
		runners[i] = f.runner(t, job)
	}
	var wg sync.WaitGroup
	for _, r := range runners {
		wg.Add(1)
		go func(r *Runner) {
			defer wg.Done()
			if ran, err := r.RunOnce(context.Background()); err != nil {
				t.Error(err)
			} else if ran {
				atomic.AddInt32(&ranCount, 1)
			}
		}(r)
	}
	wg.Wait()
	if calls != 1 || ranCount != 1 {
		t.Fatalf("job ran %d times, %d runners reported running it; want 1 and 1", calls, ranCount)
	}
}

func TestRunOnce_LockedJobIsSkippedUntilLeaseExpires(t *testing.T) {
	f := newFixture(t, -time.Second, 3600)
	ctx := context.Background()
	r := f.runner(t, func(context.Context) error { return nil })
	if _, err := f.env.Owner.Exec(ctx, "UPDATE scheduled_jobs SET locked_until = now() + interval '1 minute' WHERE name = $1", f.name); err != nil {
		t.Fatal(err)
	}
	if ran, err := r.RunOnce(ctx); err != nil || ran {
		t.Fatalf("locked job ran: ran=%v err=%v", ran, err)
	}
	if _, err := f.env.Owner.Exec(ctx, "UPDATE scheduled_jobs SET locked_until = now() - interval '1 second' WHERE name = $1", f.name); err != nil {
		t.Fatal(err)
	}
	if ran, err := r.RunOnce(ctx); err != nil || !ran {
		t.Fatalf("job with an expired lease did not run: ran=%v err=%v", ran, err)
	}
}

func TestRunOnce_StaleRunnerCannotOverwriteSchedule(t *testing.T) {
	f := newFixture(t, -time.Second, 3600)
	ctx := context.Background()
	second := f.runner(t, func(context.Context) error { return nil })
	var secondRow row
	first := f.runner(t, func(context.Context) error {
		// While the first run is still going its lease expires and another runner takes over and finishes.
		if _, err := f.env.Owner.Exec(ctx, "UPDATE scheduled_jobs SET locked_until = now() - interval '1 second' WHERE name = $1", f.name); err != nil {
			return err
		}
		if ran, err := second.RunOnce(ctx); err != nil || !ran {
			return errors.New("second runner did not run")
		}
		secondRow = f.row(t)
		time.Sleep(50 * time.Millisecond) // the stale finish would land later than the second one
		return nil
	})
	if ran, err := first.RunOnce(ctx); err != nil || !ran {
		t.Fatalf("first: ran=%v err=%v", ran, err)
	}
	after := f.row(t)
	if secondRow.token != 2 || !after.nextRun.Equal(*secondRow.nextRun) || !after.finished.Equal(*secondRow.finished) || after.token != 2 {
		t.Fatalf("stale finish overwrote the schedule: second %+v, after %+v", secondRow, after)
	}
	if !strings.Contains(f.log.String(), "lease lost") {
		t.Fatalf("lost lease not logged: %s", f.log.String())
	}
}

func TestRunOnce_JobErrorStoresClassOnly(t *testing.T) {
	f := newFixture(t, -time.Second, 3600)
	ran, err := f.runner(t, func(context.Context) error { return errors.New("secret detail 12345") }).RunOnce(context.Background())
	if err != nil || !ran {
		t.Fatalf("ran=%v err=%v", ran, err)
	}
	r := f.row(t)
	if r.errClass == nil || *r.errClass != "error" {
		t.Fatalf("error class %v", r.errClass)
	}
	if d := time.Until(*r.nextRun); d < 59*time.Minute {
		t.Fatalf("failed job not rescheduled at the normal interval: %s", d)
	}
	if strings.Contains(f.log.String(), "secret") || strings.Contains(f.log.String(), "12345") {
		t.Fatalf("error text leaked into the log: %s", f.log.String())
	}
}

func TestRunOnce_PanicIsContained(t *testing.T) {
	f := newFixture(t, -time.Second, 3600)
	ran, err := f.runner(t, func(context.Context) error { panic("secret panic text") }).RunOnce(context.Background())
	if err != nil || !ran {
		t.Fatalf("ran=%v err=%v", ran, err)
	}
	r := f.row(t)
	if r.errClass == nil || *r.errClass != "panic" || r.lockedUntil != nil {
		t.Fatalf("row after panic: %+v", r)
	}
	if strings.Contains(f.log.String(), "secret") {
		t.Fatalf("panic text leaked into the log: %s", f.log.String())
	}
}

func TestRun_StopsOnContextCancel(t *testing.T) {
	f := newFixture(t, time.Hour, 3600)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	r := f.runner(t, func(context.Context) error { return nil })
	go func() { done <- r.Run(ctx) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop after cancel")
	}
}

func TestNewRunner_RejectsInvalidConfig(t *testing.T) {
	for _, c := range []Config{{}, {PollInterval: time.Second}, {Lease: time.Second}, {PollInterval: -1, Lease: time.Second}} {
		if _, err := NewRunner(nil, NewRegistry(), c, slog.Default()); err == nil {
			t.Fatalf("config %+v accepted", c)
		}
	}
	if _, err := NewRunner(nil, NewRegistry(), DefaultConfig(), slog.Default()); err != nil {
		t.Fatalf("default config rejected: %v", err)
	}
}

func TestRegistry_RejectsDuplicateAndEmptyName(t *testing.T) {
	reg := NewRegistry()
	j := func(context.Context) error { return nil }
	if err := reg.Register("", j); err == nil {
		t.Fatal("empty name accepted")
	}
	if err := reg.Register("a", j); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register("a", j); err == nil {
		t.Fatal("duplicate name accepted")
	}
}
