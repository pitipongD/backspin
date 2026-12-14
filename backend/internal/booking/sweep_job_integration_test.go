package booking

import (
	"context"
	"testing"
	"time"

	"backspin/backend/internal/platform/jobs"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// @T1-AC-016
func TestSweepJob_RunsThroughTheRunner(t *testing.T) {
	env := testdb.Setup(t)
	worker := testdb.OpenWorker(t)
	ctx := context.Background()
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	// The seeded job is real state: make it due now and put it back afterwards.
	if _, err := env.Owner.Exec(ctx, "UPDATE scheduled_jobs SET next_run_at = now(), locked_until = NULL WHERE name = $1", SweepJobName); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.Owner.Exec(ctx, "UPDATE scheduled_jobs SET next_run_at = now(), locked_until = NULL, last_error_class = NULL WHERE name = $1", SweepJobName)
	})
	// A hold that is already past its expiry in real time (the job sweeps with the current time).
	b, _ := create(t, env, testdb.OrgA, input(f, "job", 17, 18, time.Now().Add(-48*time.Hour)))

	reg := jobs.NewRegistry()
	if err := reg.Register(SweepJobName, SweepJob(worker, quiet)); err != nil {
		t.Fatal(err)
	}
	r, err := jobs.NewRunner(worker, reg, jobs.DefaultConfig(), quiet)
	if err != nil {
		t.Fatal(err)
	}
	ran, err := r.RunOnce(ctx)
	if err != nil || !ran {
		t.Fatalf("ran=%v err=%v", ran, err)
	}
	if s := status(t, env, b.ID); s != Expired {
		t.Fatalf("booking is %s after the job ran", s)
	}
	var next time.Time
	var class *string
	if err := env.Owner.QueryRow(ctx, "SELECT next_run_at, last_error_class FROM scheduled_jobs WHERE name = $1", SweepJobName).Scan(&next, &class); err != nil {
		t.Fatal(err)
	}
	if d := time.Until(next); d < 20*time.Second || d > 40*time.Second || class != nil {
		t.Fatalf("next run in %s, error class %v; want about 30 s and none", d, class)
	}
}
