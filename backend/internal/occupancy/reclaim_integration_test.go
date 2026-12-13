package occupancy

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/court"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
)

func reclaim(ctx context.Context, env *testdb.Env, in ReclaimInput) error {
	return env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		return Reclaim(ctx, tx, in)
	})
}

func rows(t *testing.T, env *testdb.Env, source string) int {
	t.Helper()
	var n int
	if err := env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM court_occupancy WHERE source_id = $1`, source).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// @T1-AC-092
func TestReclaim_FreeSlotInsertsPermanentPaddedRow(t *testing.T) {
	env := testdb.Setup(t)
	pol := defaultPolicy()
	pol.BufferMinutes = 15
	f := newFixture(t, env, testdb.OrgA, pol)
	ctx := context.Background()
	if err := reclaim(ctx, env, ReclaimInput{CourtID: f.court.ID, SourceID: uid(1), Start: future(10), End: future(11)}); err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	var lo, hi time.Time
	var exp *time.Time
	if err := env.Owner.QueryRow(ctx, `SELECT lower(during), upper(during), hold_expires_at FROM court_occupancy WHERE source_id = $1`, uid(1)).Scan(&lo, &hi, &exp); err != nil {
		t.Fatal(err)
	}
	if !lo.Equal(future(10)) || !hi.Equal(future(11).Add(15*time.Minute)) || exp != nil {
		t.Fatalf("row = [%v, %v) expires %v", lo, hi, exp)
	}
}

// @T1-AC-092
func TestReclaim_RefusedWhenTheSlotIsNotFree(t *testing.T) {
	env := testdb.Setup(t)
	pol := defaultPolicy()
	pol.BufferMinutes = 15
	f := newFixture(t, env, testdb.OrgA, pol)
	ctx := context.Background()
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(2), Start: future(9), End: future(10), Now: time.Now()}); err != nil {
		t.Fatal(err)
	}
	// 10:00 is inside the 09:00 booking's turnover buffer (09:00-10:15).
	if err := reclaim(ctx, env, ReclaimInput{CourtID: f.court.ID, SourceID: uid(3), Start: future(10), End: future(11)}); !errors.Is(err, ErrSlotUnavailable) {
		t.Fatalf("buffer overlap: %v", err)
	}
	// A blackout over 13:00-15:00.
	if err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		_, err := ApplyBlackout(ctx, tx, BlackoutInput{CourtID: f.court.ID, Start: future(13), End: future(15), Reason: "resurfacing", Now: time.Now()})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := reclaim(ctx, env, ReclaimInput{CourtID: f.court.ID, SourceID: uid(4), Start: future(14), End: future(15)}); !errors.Is(err, ErrSlotUnavailable) {
		t.Fatalf("blackout: %v", err)
	}
	if rows(t, env, uid(3)) != 0 || rows(t, env, uid(4)) != 0 {
		t.Fatal("a refused re-claim left a row")
	}
}

// @T1-AC-092
func TestReclaim_RefusedWhenCourtVenueOrHoursNoLongerAllow(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()

	if err := reclaim(ctx, env, ReclaimInput{CourtID: uid(900), SourceID: uid(5), Start: future(10), End: future(11)}); !errors.Is(err, ErrCourtNotBookable) {
		t.Fatalf("unknown court: %v", err)
	}
	// Hours replaced so they no longer cover 10:00-11:00.
	if err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		var ws []court.Window
		for d := 0; d <= 6; d++ {
			ws = append(ws, court.Window{Weekday: d, Open: "14:00", Close: "22:00"})
		}
		return court.ReplaceOperatingHours(ctx, tx, f.court.ID, testdb.OrgA, ws, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	var pe *PolicyError
	if err := reclaim(ctx, env, ReclaimInput{CourtID: f.court.ID, SourceID: uid(6), Start: future(10), End: future(11)}); !errors.As(err, &pe) || pe.Reason != "outside_hours" {
		t.Fatalf("hours: %v", err)
	}
	// Suspended court.
	if err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		return court.SetCourtStatus(ctx, tx, f.court.ID, court.StatusSuspended, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	if err := reclaim(ctx, env, ReclaimInput{CourtID: f.court.ID, SourceID: uid(7), Start: future(15), End: future(16)}); !errors.Is(err, ErrCourtNotBookable) {
		t.Fatalf("suspended court: %v", err)
	}
	// Unpublished venue (owner connection bypasses RLS).
	if _, err := env.Owner.Exec(ctx, `UPDATE courts SET status = 'active' WHERE id = $1`, f.court.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Owner.Exec(ctx, `UPDATE venues SET status = 'draft' WHERE id = $1`, f.venue.ID); err != nil {
		t.Fatal(err)
	}
	if err := reclaim(ctx, env, ReclaimInput{CourtID: f.court.ID, SourceID: uid(8), Start: future(15), End: future(16)}); !errors.Is(err, ErrCourtNotBookable) {
		t.Fatalf("unpublished venue: %v", err)
	}
}

// @T1-AC-092
func TestReclaim_SecondRowForTheSameSourceIsRefusedAndPastStartIsNotThisFunctionsConcern(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	if err := reclaim(ctx, env, ReclaimInput{CourtID: f.court.ID, SourceID: uid(9), Start: future(10), End: future(11)}); err != nil {
		t.Fatal(err)
	}
	if err := reclaim(ctx, env, ReclaimInput{CourtID: f.court.ID, SourceID: uid(9), Start: future(12), End: future(13)}); !errors.Is(err, ErrSourceConflict) {
		t.Fatalf("same source twice: %v", err)
	}
	past := future(15).AddDate(0, 0, -1) // yesterday, inside the operating hours the fixture opened from yesterday
	if err := reclaim(ctx, env, ReclaimInput{CourtID: f.court.ID, SourceID: uid(10), Start: past, End: past.Add(time.Hour)}); err != nil {
		t.Fatalf("the cut-off belongs to the caller, got %v", err)
	}
}
