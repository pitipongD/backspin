package occupancy

import (
	"context"
	"errors"
	"testing"
	"time"

	"backspin/backend/internal/platform/testdb"
)

// Slice 42: a blackout whose whole span is already blocked by other blackouts adds no closed time and is refused.

type blackoutCounts struct{ rows, occupancy, audit int }

func countsFor(t *testing.T, env *testdb.Env, courtID string) (c blackoutCounts) {
	t.Helper()
	ctx := context.Background()
	q := func(sql string, dst *int) {
		if err := env.Owner.QueryRow(ctx, sql, courtID).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	q(`SELECT count(*) FROM court_blackouts WHERE court_id = $1`, &c.rows)
	q(`SELECT count(*) FROM court_occupancy WHERE court_id = $1 AND source_type = 'blackout'`, &c.occupancy)
	q(`SELECT count(*) FROM audit_events WHERE action = 'court.blackout' AND detail->>'court_id' = $1::text`, &c.audit)
	return
}

func closeCourt(t *testing.T, env *testdb.Env, courtID string, from, to int) (BlackoutResult, error) {
	t.Helper()
	return blackout(context.Background(), env, testdb.OrgA, BlackoutInput{CourtID: courtID, ActorID: uid(970), Start: future(from), End: future(to), Reason: "rain", Now: time.Now()})
}

func TestApplyBlackout_SameSpanAgainIsRefusedAndWritesNothing(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	if _, err := closeCourt(t, env, f.court.ID, 9, 11); err != nil {
		t.Fatal(err)
	}
	before := countsFor(t, env, f.court.ID)
	if _, err := closeCourt(t, env, f.court.ID, 9, 11); !errors.Is(err, ErrBlackoutNoNewTime) {
		t.Fatalf("second blackout: %v", err)
	}
	if after := countsFor(t, env, f.court.ID); after != before {
		t.Fatalf("a refusal wrote rows: %+v -> %+v", before, after)
	}
}

func TestApplyBlackout_SpanInsideAnExistingBlackoutIsRefused(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	if _, err := closeCourt(t, env, f.court.ID, 9, 12); err != nil {
		t.Fatal(err)
	}
	if _, err := closeCourt(t, env, f.court.ID, 10, 11); !errors.Is(err, ErrBlackoutNoNewTime) {
		t.Fatalf("inside: %v", err)
	}
}

func TestApplyBlackout_LongerSpanOverAnExistingOneStillSucceedsAndOwnsOnlyTheExtra(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	if _, err := closeCourt(t, env, f.court.ID, 9, 11); err != nil {
		t.Fatal(err)
	}
	res, err := closeCourt(t, env, f.court.ID, 9, 13)
	if err != nil || res.InsertedRanges != 1 {
		t.Fatalf("extension: %+v %v", res, err)
	}
	var lo, hi time.Time
	if err := env.Owner.QueryRow(context.Background(), `SELECT lower(during), upper(during) FROM court_occupancy WHERE source_id = $1`, res.BlackoutID).Scan(&lo, &hi); err != nil {
		t.Fatal(err)
	}
	if !lo.Equal(future(11)) || !hi.Equal(future(13)) {
		t.Fatalf("the extension owns %s to %s", lo, hi)
	}
}

func TestApplyBlackout_AdjacentSpanStillSucceeds(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	if _, err := closeCourt(t, env, f.court.ID, 9, 11); err != nil {
		t.Fatal(err)
	}
	if res, err := closeCourt(t, env, f.court.ID, 11, 13); err != nil || res.InsertedRanges != 1 {
		t.Fatalf("adjacent: %+v %v", res, err)
	}
}

func TestApplyBlackout_SpanOverAHoldOnlyStillSucceedsAndReportsTheConflict(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	in := HoldInput{CourtID: f.court.ID, SourceID: uid(1201), Start: future(9), End: future(11), Now: time.Now()}
	if _, err := hold(context.Background(), env, testdb.OrgA, in); err != nil {
		t.Fatal(err)
	}
	res, err := closeCourt(t, env, f.court.ID, 9, 11)
	if err != nil || len(res.ConflictSourceIDs) != 1 || res.InsertedRanges != 0 {
		t.Fatalf("over a hold: %+v %v", res, err)
	}
}

func TestApplyBlackout_AgainAfterTheFirstWasLiftedSucceeds(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	first, err := closeCourt(t, env, f.court.ID, 9, 11)
	if err != nil {
		t.Fatal(err)
	}
	if err := lift(env, uid(970), first.BlackoutID, "wrong day", time.Now()); err != nil {
		t.Fatal(err)
	}
	if res, err := closeCourt(t, env, f.court.ID, 9, 11); err != nil || res.InsertedRanges != 1 {
		t.Fatalf("after a lift: %+v %v", res, err)
	}
}
