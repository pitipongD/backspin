package occupancy

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
)

// Slice 31: after the bookings inside a closure are cancelled, the freed time is blocked by the same blackout.

func cover(env *testdb.Env, id string, now time.Time) (n int, err error) {
	err = env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		var e error
		n, e = CoverBlackout(context.Background(), tx, id, now)
		return e
	})
	return
}

func blockedRows(t *testing.T, env *testdb.Env, blackoutID string) int {
	t.Helper()
	var n int
	if err := env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM court_occupancy WHERE source_type = 'blackout' AND source_id = $1`, blackoutID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCoverBlackout_BlocksTimeFreedAfterTheBlackout(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(1201), Start: future(10), End: future(11), Now: time.Now()}); err != nil {
		t.Fatal(err)
	}
	res, err := blackout(ctx, env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, ActorID: uid(970), Start: future(9), End: future(12), Reason: "rain", Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.ConflictSourceIDs) != 1 || res.InsertedRanges != 2 {
		t.Fatalf("setup: %+v", res)
	}
	// The hold is released (as a cancel does): the hour 10 to 11 is now a gap inside the closure.
	if _, err := env.Owner.Exec(ctx, `DELETE FROM court_occupancy WHERE source_id = $1`, uid(1201)); err != nil {
		t.Fatal(err)
	}
	n, err := cover(env, res.BlackoutID, time.Now())
	if err != nil || n != 1 {
		t.Fatalf("inserted %d: %v", n, err)
	}
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(1202), Start: future(10), End: future(11), Now: time.Now()}); !errors.Is(err, ErrSlotUnavailable) {
		t.Fatalf("a hold on the freed time during the closure must be refused: %v", err)
	}
	var gaps int
	if err := env.Owner.QueryRow(ctx, `
SELECT count(*) FROM (SELECT upper(during) AS e, lead(lower(during)) OVER (ORDER BY lower(during)) AS nxt FROM court_occupancy WHERE court_id = $1) x
WHERE nxt IS NOT NULL AND nxt > e`, f.court.ID).Scan(&gaps); err != nil || gaps != 0 {
		t.Fatalf("gaps %d: %v", gaps, err)
	}
}

func TestCoverBlackout_TouchesOnlyFreeTime(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(1203), Start: future(10), End: future(11), Now: time.Now()}); err != nil {
		t.Fatal(err)
	}
	res, err := blackout(ctx, env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, ActorID: uid(970), Start: future(9), End: future(12), Reason: "rain", Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	before := blockedRows(t, env, res.BlackoutID)
	n, err := cover(env, res.BlackoutID, time.Now())
	if err != nil || n != 0 || blockedRows(t, env, res.BlackoutID) != before {
		t.Fatalf("a cover with nothing free inserted %d (rows %d to %d): %v", n, before, blockedRows(t, env, res.BlackoutID), err)
	}
	if occupancyOf(t, env, uid(1203)) != 1 {
		t.Fatal("the booking's own row was touched")
	}
}

func TestCoverBlackout_LiftedOrUnknownBlackoutIsRefused(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	if _, err := cover(env, uid(1299), time.Now()); !errors.Is(err, ErrBlackoutNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	res, err := blackout(ctx, env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, ActorID: uid(970), Start: future(9), End: future(12), Reason: "rain", Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if err := lift(env, uid(970), res.BlackoutID, "mistake", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := cover(env, res.BlackoutID, time.Now()); !errors.Is(err, ErrBlackoutLifted) {
		t.Fatalf("lifted: %v", err)
	}
	if blockedRows(t, env, res.BlackoutID) != 0 {
		t.Fatal("a lifted blackout got rows")
	}
}

func TestApplyBlackout_AuditDetailRecordsCancelRequested(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	for i, want := range []bool{false, true} {
		res, err := blackout(context.Background(), env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, ActorID: uid(970), Start: future(9 + 3*i), End: future(11 + 3*i), Reason: "x", Now: time.Now(), CancelRequested: want})
		if err != nil {
			t.Fatal(err)
		}
		var detail string
		if err := env.Owner.QueryRow(context.Background(), `SELECT detail::text FROM audit_events WHERE action = 'court.blackout' AND target_id = $1`, res.BlackoutID).Scan(&detail); err != nil {
			t.Fatal(err)
		}
		wantText := `"cancel_requested": false`
		if want {
			wantText = `"cancel_requested": true`
		}
		if !strings.Contains(detail, wantText) {
			t.Errorf("detail %s lacks %s", detail, wantText)
		}
	}
}
