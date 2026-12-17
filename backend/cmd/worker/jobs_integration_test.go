package main

import (
	"context"
	"io"
	"log/slog"
	"reflect"
	"testing"

	"backspin/backend/internal/platform/testdb"
)

// Slice 39: a job exists as a seeded scheduled_jobs row and as a registered body; the runner claims only registered
// names, so a row without a body (or a body without a row) would never run and nothing would say so.

func TestDiff_NamesWhatIsMissingOnEachSide(t *testing.T) {
	cases := []struct {
		name                         string
		seeded, registered           []string
		wantMissingBody, wantMissRow []string
	}{
		{"equal", []string{"a", "b"}, []string{"b", "a"}, nil, nil},
		{"seeded without a body", []string{"a", "b"}, []string{"a"}, []string{"b"}, nil},
		{"registered without a row", []string{"a"}, []string{"a", "c"}, nil, []string{"c"}},
		{"both kinds", []string{"a", "b"}, []string{"b", "c"}, []string{"a"}, []string{"c"}},
		{"both empty", nil, nil, nil, nil},
	}
	for _, c := range cases {
		body, row := diff(c.seeded, c.registered)
		if !reflect.DeepEqual(body, c.wantMissingBody) || !reflect.DeepEqual(row, c.wantMissRow) {
			t.Errorf("%s: missing body %v, missing row %v", c.name, body, row)
		}
	}
}

func TestWorkerRegistry_MatchesTheSeededJobs(t *testing.T) {
	env := testdb.Setup(t)
	worker := testdb.OpenWorker(t)
	rows, err := env.Owner.Query(context.Background(), `SELECT name FROM scheduled_jobs ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var seeded []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		seeded = append(seeded, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	reg, err := buildJobRegistry(worker, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	registered := reg.Names()
	if len(seeded) == 0 || len(registered) == 0 {
		t.Fatalf("seeded %v, registered %v: both must be non-empty", seeded, registered)
	}
	missingBody, missingRow := diff(seeded, registered)
	for _, n := range missingBody {
		t.Errorf("seeded job %q has no registered body: the runner would never claim it", n)
	}
	for _, n := range missingRow {
		t.Errorf("registered job %q has no seeded scheduled_jobs row: it would never run", n)
	}
}
