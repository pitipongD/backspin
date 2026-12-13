package occupancy

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/court"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/pricing"
)

// fixture creates a published venue with an active court open every day 06:00-22:00 for org.
type fixture struct {
	venue court.Venue
	court court.Court
}

func newFixture(t *testing.T, env *testdb.Env, org string, pol court.VenuePolicy) fixture {
	t.Helper()
	ctx := context.Background()
	var f fixture
	err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{org}}, func(tx pgx.Tx) error {
		var err error
		if f.venue, err = court.CreateVenue(ctx, tx, court.NewVenue{OrganizationID: org, Name: "Troops-like", Timezone: "Asia/Bangkok", Status: "published"}); err != nil {
			return err
		}
		pol.VenueID, pol.OrganizationID = f.venue.ID, org
		if err = court.SetVenuePolicy(ctx, tx, pol); err != nil {
			return err
		}
		if f.court, err = court.CreateCourt(ctx, tx, court.NewCourt{VenueID: f.venue.ID, OrganizationID: org, Name: "Court 1", Surface: "hard", Capacity: 4}); err != nil {
			return err
		}
		var ws []court.Window
		for d := 0; d <= 6; d++ {
			ws = append(ws, court.Window{Weekday: d, Open: "06:00", Close: "22:00"})
		}
		if err = court.ReplaceOperatingHours(ctx, tx, f.court.ID, org, ws, time.Now().AddDate(0, 0, -1)); err != nil {
			return err
		}
		if _, err = pricing.Publish(ctx, tx, pricing.Rule{VenueID: f.venue.ID, OrganizationID: org, WeekdayMask: 127, FromMinute: 360, ToMinute: 1320, AmountMinor: 30000, Currency: "THB", PerMinutes: 60}); err != nil {
			return err
		}
		return court.SetCourtStatus(ctx, tx, f.court.ID, court.StatusActive, time.Now())
	})
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	return f
}

func defaultPolicy() court.VenuePolicy {
	return court.VenuePolicy{SlotMinutes: 60, BookingHorizonDays: 10, HoldTTLSeconds: 900, BufferMinutes: 0}
}

func uid(n int) string { return fmt.Sprintf("c0000000-0000-4000-8000-%012d", n) }

// future returns a venue-local instant tomorrow at hour h (always inside the 10 day horizon).
func future(h int) time.Time {
	n := time.Now().In(bkk).AddDate(0, 0, 1)
	return time.Date(n.Year(), n.Month(), n.Day(), h, 0, 0, 0, bkk)
}

func hold(ctx context.Context, env *testdb.Env, org string, in HoldInput) (Hold, error) {
	var h Hold
	err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{org}}, func(tx pgx.Tx) error {
		var err error
		h, err = CreateHold(ctx, tx, in)
		return err
	})
	return h, err
}

// @T1-AC-015
func TestHold_T1_AC_015_ParallelOverlapExactlyOneWins(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	const n = 50
	var wg sync.WaitGroup
	results := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(i + 1), Start: future(10), End: future(12), Now: time.Now()})
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	wins, lost := 0, 0
	for err := range results {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, ErrSlotUnavailable):
			lost++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if wins != 1 || lost != n-1 {
		t.Fatalf("exactly one hold may win: wins=%d lost=%d", wins, lost)
	}
}

// @T1-AC-015
func TestHold_T1_AC_015_ParallelDifferentIntervalsAllWin(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ { // 06:00-07:00, 07:00-08:00, ... adjacent, none overlapping
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(100 + i), Start: future(6 + i), End: future(7 + i), Now: time.Now()})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("adjacent non-overlapping hold failed: %v", err)
		}
	}
}

// @T1-AC-018
func TestHold_T1_AC_018_BufferBlocksAdjacency(t *testing.T) {
	env := testdb.Setup(t)
	pol := defaultPolicy()
	pol.BufferMinutes = 15
	f := newFixture(t, env, testdb.OrgA, pol)
	ctx := context.Background()
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(201), Start: future(10), End: future(11), Now: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(202), Start: future(11), End: future(12), Now: time.Now()}); !errors.Is(err, ErrSlotUnavailable) {
		t.Fatalf("with a 15 minute buffer the adjacent hour is blocked, got %v", err)
	}
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(203), Start: future(12), End: future(13), Now: time.Now()}); err != nil {
		t.Fatalf("an hour with a free gap is allowed: %v", err)
	}
}

// @T1-AC-091
func TestHold_T1_AC_091_ExpiredHoldNonBlockingWithoutWorker(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	t0 := time.Now()
	first, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(301), Start: future(10), End: future(11), Now: t0})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(302), Start: future(10), End: future(11), Now: t0.Add(time.Minute)}); !errors.Is(err, ErrSlotUnavailable) {
		t.Fatalf("a live hold blocks: %v", err)
	}
	second, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(302), Start: future(10), End: future(11), Now: t0.Add(16 * time.Minute)})
	if err != nil {
		t.Fatalf("an expired hold must not block even though no worker ran: %v", err)
	}
	if len(second.ExpiredSourceIDs) != 1 || second.ExpiredSourceIDs[0] != first.SourceID {
		t.Fatalf("the caller must learn which source expired: %+v", second.ExpiredSourceIDs)
	}
}

// @T1-AC-016
func TestHold_T1_AC_016_ExpireDueFreesSlot(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	t0 := time.Now()
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(401), Start: future(10), End: future(11), Now: t0}); err != nil {
		t.Fatal(err)
	}
	var expired []string
	err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		var err error
		expired, err = ExpireDue(ctx, tx, t0.Add(time.Minute))
		return err
	})
	if err != nil || len(expired) != 0 {
		t.Fatalf("nothing is due yet: %v %v", expired, err)
	}
	err = env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		var err error
		expired, err = ExpireDue(ctx, tx, t0.Add(16*time.Minute))
		return err
	})
	if err != nil || len(expired) != 1 || expired[0] != uid(401) {
		t.Fatalf("the due hold must be released: %v %v", expired, err)
	}
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(402), Start: future(10), End: future(11), Now: t0.Add(17 * time.Minute)}); err != nil {
		t.Fatalf("the slot is free again: %v", err)
	}
}

// @T1-AC-244
func TestHold_IdempotentForSameSource(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	in := HoldInput{CourtID: f.court.ID, SourceID: uid(501), Start: future(10), End: future(11), Now: time.Now()}
	a, err := hold(ctx, env, testdb.OrgA, in)
	if err != nil {
		t.Fatal(err)
	}
	b, err := hold(ctx, env, testdb.OrgA, in)
	if err != nil || b.ID != a.ID {
		t.Fatalf("a retried hold returns the same row: %v %v", b.ID, err)
	}
	other := in
	other.Start, other.End = future(12), future(13)
	if _, err := hold(ctx, env, testdb.OrgA, other); !errors.Is(err, ErrSourceConflict) {
		t.Fatalf("same source with different interval must be rejected, got %v", err)
	}
}

func TestHold_ReleaseFreesSlot(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(601), Start: future(10), End: future(11), Now: time.Now()}); err != nil {
		t.Fatal(err)
	}
	err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		return Release(ctx, tx, uid(601))
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(602), Start: future(10), End: future(11), Now: time.Now()}); err != nil {
		t.Fatalf("released slot must be free: %v", err)
	}
}

// @T1-AC-094
func TestHold_T1_AC_094_RejectedByVenuePolicyAndHours(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	var pe *PolicyError
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(701), Start: future(10).Add(30 * time.Minute), End: future(11).Add(30 * time.Minute), Now: time.Now()}); !errors.As(err, &pe) || pe.Reason != "slot_alignment" {
		t.Errorf("off-increment start: %v", err)
	}
	far := future(10).AddDate(0, 0, 30)
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(702), Start: far, End: far.Add(time.Hour), Now: time.Now()}); !errors.As(err, &pe) || pe.Reason != "horizon" {
		t.Errorf("beyond horizon: %v", err)
	}
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(703), Start: future(23), End: future(23).Add(time.Hour), Now: time.Now()}); !errors.As(err, &pe) || pe.Reason != "outside_hours" {
		t.Errorf("after closing: %v", err)
	}
}

func TestHold_CourtMustBeActive(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	if err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		return court.SetCourtStatus(ctx, tx, f.court.ID, court.StatusMaintenance, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: f.court.ID, SourceID: uid(801), Start: future(10), End: future(11), Now: time.Now()}); !errors.Is(err, ErrCourtNotBookable) {
		t.Fatalf("a court in maintenance cannot be held: %v", err)
	}
}

func TestHold_CrossTenantForgedCourtIDFailsClosed(t *testing.T) {
	env := testdb.Setup(t)
	fB := newFixture(t, env, testdb.OrgB, defaultPolicy())
	ctx := context.Background()
	_, err := hold(ctx, env, testdb.OrgA, HoldInput{CourtID: fB.court.ID, SourceID: uid(901), Start: future(10), End: future(11), Now: time.Now()})
	if !errors.Is(err, ErrCourtNotBookable) {
		t.Fatalf("org A must not see or hold org B's court (RLS hides it): %v", err)
	}
	var n int
	if err := env.Owner.QueryRow(ctx, "SELECT count(*) FROM court_occupancy WHERE court_id = $1", fB.court.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("no occupancy may exist for org B's court: %d %v", n, err)
	}
}
