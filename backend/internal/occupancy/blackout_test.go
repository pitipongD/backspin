package occupancy

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
)

func blackout(ctx context.Context, env *testdb.Env, org string, in BlackoutInput) (BlackoutResult, error) {
	var r BlackoutResult
	err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{org}}, func(tx pgx.Tx) error {
		var err error
		r, err = ApplyBlackout(ctx, tx, in)
		return err
	})
	return r, err
}

func TestFreeRanges(t *testing.T) {
	h := func(n int) time.Time { return time.Date(2026, 12, 20, n, 0, 0, 0, time.UTC) }
	type r = [2]time.Time
	got := FreeRanges(h(9), h(13), []r{{h(10), h(11)}, {h(10), h(10).Add(30 * time.Minute)}, {h(12), h(14)}})
	want := []r{{h(9), h(10)}, {h(11), h(12)}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("free ranges %v, want %v", got, want)
	}
	if got := FreeRanges(h(9), h(10), []r{{h(8), h(11)}}); len(got) != 0 {
		t.Fatalf("fully covered interval has no free range: %v", got)
	}
	if got := FreeRanges(h(9), h(10), nil); len(got) != 1 || got[0] != (r{h(9), h(10)}) {
		t.Fatalf("empty interval list: %v", got)
	}
}

// @T1-AC-010
func TestBlackout_T1_AC_010_OverlappingSourcesReportedNotModified(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(1001), Start: future(10), End: future(11), Now: time.Now()}); err != nil {
		t.Fatal(err)
	}
	res, err := blackout(ctx, env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, Start: future(9), End: future(12), Reason: "resurfacing", Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if res.InsertedRanges != 2 || len(res.ConflictSourceIDs) != 1 || res.ConflictSourceIDs[0] != uid(1001) {
		t.Fatalf("expected two free ranges and one reported conflict: %+v", res)
	}
	var n int
	if err := env.Owner.QueryRow(ctx, "SELECT count(*) FROM court_occupancy WHERE source_id = $1 AND hold_expires_at IS NOT NULL", uid(1001)).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the existing hold must be left untouched: %d %v", n, err)
	}
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(1002), Start: future(9), End: future(10), Now: time.Now()}); !errors.Is(err, ErrSlotUnavailable) {
		t.Fatalf("a blackout blocks new holds immediately: %v", err)
	}
}

func TestBlackout_RequiresReasonAndValidInterval(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	if _, err := blackout(ctx, env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, Start: future(9), End: future(10), Reason: "  ", Now: time.Now()}); !errors.Is(err, ErrReasonRequired) {
		t.Fatalf("a blank reason is refused: %v", err)
	}
	if _, err := blackout(ctx, env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, Start: future(10), End: future(9), Reason: "x", Now: time.Now()}); !errors.Is(err, ErrInvalidInterval) {
		t.Fatalf("an inverted interval is refused: %v", err)
	}
}

func TestBlackout_ExpiredHoldDoesNotCount(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	t0 := time.Now()
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(1101), Start: future(10), End: future(11), Now: t0}); err != nil {
		t.Fatal(err)
	}
	res, err := blackout(ctx, env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, Start: future(10), End: future(11), Reason: "maintenance", Now: t0.Add(20 * time.Minute)})
	if err != nil || res.InsertedRanges != 1 || len(res.ConflictSourceIDs) != 0 || len(res.ExpiredSourceIDs) != 1 {
		t.Fatalf("an expired hold is released and not a conflict: %+v %v", res, err)
	}
}

func TestBlackout_CrossTenantFailsClosed(t *testing.T) {
	env := testdb.Setup(t)
	fB := newFixture(t, env, testdb.OrgB, defaultPolicy())
	if _, err := blackout(context.Background(), env, testdb.OrgA, BlackoutInput{CourtID: fB.court.ID, Start: future(9), End: future(10), Reason: "x", Now: time.Now()}); !errors.Is(err, ErrCourtNotFound) {
		t.Fatalf("org A must not blackout org B's court: %v", err)
	}
}

// @T1-AC-087
func TestBlackout_T1_AC_087_RaceWithHoldNeverBothSilently(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	for i := 0; i < 20; i++ {
		start, end := future(6+i%16), future(7+i%16)
		start, end = start.AddDate(0, 0, i/16), end.AddDate(0, 0, i/16)
		src := uid(1200 + i)
		var wg sync.WaitGroup
		var holdErr, blackErr error
		var res BlackoutResult
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, holdErr = hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: src, Start: start, End: end, Now: time.Now()})
		}()
		go func() {
			defer wg.Done()
			res, blackErr = blackout(ctx, env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, Start: start, End: end, Reason: "race", Now: time.Now()})
		}()
		wg.Wait()
		if blackErr != nil {
			t.Fatalf("round %d: blackout failed: %v", i, blackErr)
		}
		switch {
		case holdErr == nil: // the hold won: the blackout must have reported it and inserted nothing over it
			if res.InsertedRanges != 0 || len(res.ConflictSourceIDs) != 1 || res.ConflictSourceIDs[0] != src {
				t.Fatalf("round %d: hold succeeded but blackout did not report it: %+v", i, res)
			}
		case errors.Is(holdErr, ErrSlotUnavailable): // the blackout won: it covers the whole interval
			if res.InsertedRanges != 1 || len(res.ConflictSourceIDs) != 0 {
				t.Fatalf("round %d: hold failed but the blackout does not own the slot: %+v", i, res)
			}
		default:
			t.Fatalf("round %d: unexpected hold error: %v", i, holdErr)
		}
	}
}
