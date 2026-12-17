package replay

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"backspin/backend/internal/platform/jobs"
	"backspin/backend/internal/platform/testdb"
)

// Slice 38: stored replay answers older than the window are deleted by a scheduled worker job, in bounded batches.

const testUser = "d0000000-0000-4000-8000-00000000a038"

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// world creates a user with no answers; its rows go with the user (ON DELETE CASCADE).
func world(t *testing.T, env *testdb.Env) {
	t.Helper()
	ctx := context.Background()
	clean := func() { _, _ = env.Owner.Exec(ctx, `DELETE FROM users WHERE id = $1`, testUser) }
	clean()
	if _, err := env.Owner.Exec(ctx, `INSERT INTO users (id, email_normalized, email_verified_at, password_hash) VALUES ($1, 'replay-expiry@example.com', now(), 'pbkdf2-sha256$1$a$b')`, testUser); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(clean)
}

// put stores an answer that is `age` old and returns its key.
func put(t *testing.T, env *testdb.Env, key string, age time.Duration) {
	t.Helper()
	if _, err := env.Owner.Exec(context.Background(), `
INSERT INTO idempotent_responses (actor_id, key_hash, scope, request_hash, status, body, created_at)
VALUES ($1, $2, '/x', 'r', 201, '\x7b7d', now() - make_interval(secs => $3))`, testUser, key, age.Seconds()); err != nil {
		t.Fatal(err)
	}
}

func remaining(t *testing.T, env *testdb.Env) map[string]bool {
	t.Helper()
	rows, err := env.Owner.Query(context.Background(), `SELECT key_hash FROM idempotent_responses WHERE actor_id = $1`, testUser)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		out[k] = true
	}
	return out
}

func TestExpire_DeletesOnlyRowsOlderThanTheWindow(t *testing.T) {
	env := testdb.Setup(t)
	worker := testdb.OpenWorker(t)
	world(t, env)
	put(t, env, "old-25h", 25*time.Hour)
	put(t, env, "old-24h1m", 24*time.Hour+time.Minute)
	put(t, env, "new-23h59m", 23*time.Hour+59*time.Minute)
	put(t, env, "new-1m", time.Minute)
	n, err := Expire(context.Background(), worker, Window, Batch, MaxRounds)
	if err != nil || n < 2 {
		t.Fatalf("deleted %d, %v", n, err)
	}
	left := remaining(t, env)
	if left["old-25h"] || left["old-24h1m"] || !left["new-23h59m"] || !left["new-1m"] || len(left) != 2 {
		t.Errorf("left: %v", left)
	}
}

func TestExpire_BatchesAcrossRounds(t *testing.T) {
	env := testdb.Setup(t)
	worker := testdb.OpenWorker(t)
	world(t, env)
	ctx := context.Background()
	if _, err := env.Owner.Exec(ctx, `
INSERT INTO idempotent_responses (actor_id, key_hash, scope, request_hash, status, body, created_at)
SELECT $1, 'bulk-' || g, '/x', 'r', 201, '\x7b7d', now() - interval '48 hours' - make_interval(secs => g) FROM generate_series(1, 2500) g`, testUser); err != nil {
		t.Fatal(err)
	}
	n, err := Expire(ctx, worker, Window, 1000, 2)
	if err != nil || n != 2000 || len(remaining(t, env)) != 500 {
		t.Fatalf("capped run: %d, %v, left %d", n, err, len(remaining(t, env)))
	}
	n, err = Expire(ctx, worker, Window, 1000, 20)
	if err != nil || n != 500 || len(remaining(t, env)) != 0 {
		t.Fatalf("second run: %d, %v, left %d", n, err, len(remaining(t, env)))
	}
}

func TestExpire_NothingToDoSucceeds(t *testing.T) {
	env := testdb.Setup(t)
	worker := testdb.OpenWorker(t)
	world(t, env)
	put(t, env, "fresh", time.Minute)
	for i := 0; i < 2; i++ {
		if n, err := Expire(context.Background(), worker, Window, Batch, MaxRounds); err != nil || n != 0 {
			t.Fatalf("run %d: %d, %v", i, n, err)
		}
	}
	if !remaining(t, env)["fresh"] {
		t.Error("a fresh answer was deleted")
	}
}

func TestExpire_StopsOnACancelledContext(t *testing.T) {
	env := testdb.Setup(t)
	worker := testdb.OpenWorker(t)
	world(t, env)
	put(t, env, "old", 48*time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Expire(ctx, worker, Window, Batch, MaxRounds); err == nil {
		t.Error("a cancelled context did not fail the run")
	}
	if !remaining(t, env)["old"] {
		t.Error("a row was deleted after cancellation")
	}
}

func TestExpireJob_RunsThroughTheRunner(t *testing.T) {
	env := testdb.Setup(t)
	worker := testdb.OpenWorker(t)
	world(t, env)
	ctx := context.Background()
	if _, err := env.Owner.Exec(ctx, "UPDATE scheduled_jobs SET next_run_at = now(), locked_until = NULL WHERE name = $1", ExpireJobName); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.Owner.Exec(ctx, "UPDATE scheduled_jobs SET next_run_at = now(), locked_until = NULL, last_error_class = NULL WHERE name = $1", ExpireJobName)
	})
	put(t, env, "old", 48*time.Hour)
	put(t, env, "fresh", time.Minute)
	reg := jobs.NewRegistry()
	if err := reg.Register(ExpireJobName, ExpireJob(worker, quiet)); err != nil {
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
	left := remaining(t, env)
	if left["old"] || !left["fresh"] {
		t.Errorf("left: %v", left)
	}
}
