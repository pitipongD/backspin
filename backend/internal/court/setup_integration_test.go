package court

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/audit"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/pricing"
)

func publishFlatPrice(ctx context.Context, tx pgx.Tx, venueID string) error {
	_, err := pricing.Publish(ctx, tx, pricing.Rule{VenueID: venueID, OrganizationID: testdb.OrgA, WeekdayMask: 127, FromMinute: 360, ToMinute: 1320, AmountMinor: 30000, Currency: "THB", PerMinutes: 60})
	return err
}

const setupActor = "c0000000-0000-4000-8000-000000000960"

// setupNow is 17:00 on 14 December 2026 in Bangkok (10:00 UTC), so the venue-local tomorrow is 15 December.
var setupNow = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

func setupTx(t *testing.T, env *testdb.Env, fn func(ctx context.Context, tx pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	return env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error { return fn(ctx, tx) })
}

func mustSetupTx(t *testing.T, env *testdb.Env, fn func(ctx context.Context, tx pgx.Tx) error) {
	t.Helper()
	if err := setupTx(t, env, fn); err != nil {
		t.Fatal(err)
	}
}

func auditN(t *testing.T, env *testdb.Env, action string) int {
	t.Helper()
	var n int
	if err := env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE action = $1`, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func openWindows() []Window {
	var ws []Window
	for d := 0; d <= 6; d++ {
		ws = append(ws, Window{Weekday: d, Open: "06:00", Close: "22:00"})
	}
	return ws
}

func day(y int, m time.Month, d int) *time.Time {
	v := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return &v
}

func windowRows(t *testing.T, env *testdb.Env, courtID string) int {
	t.Helper()
	var n int
	if err := env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM court_operating_hours WHERE court_id = $1`, courtID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// newCourt makes a published venue (Bangkok) with a draft court that has surface and capacity but no hours.
func newCourt(t *testing.T, env *testdb.Env) Court {
	t.Helper()
	var c Court
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		v := mustVenue(t, ctx, tx, testdb.OrgA, "published")
		var err error
		c, err = CreateCourt(ctx, tx, NewCourt{VenueID: v.ID, OrganizationID: testdb.OrgA, Name: "Court 1", Surface: "hard", Capacity: 4})
		return err
	})
	return c
}

// The prediction behind the hours rules: the existing function cannot be called twice for one date.
func TestReplaceOperatingHours_TheSameDateTwiceFails(t *testing.T) {
	env := testdb.Setup(t)
	c := newCourt(t, env)
	from := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		return ReplaceOperatingHours(ctx, tx, c.ID, testdb.OrgA, openWindows(), from)
	})
	err := setupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		return ReplaceOperatingHours(ctx, tx, c.ID, testdb.OrgA, openWindows(), from)
	})
	if err == nil {
		t.Fatal("the second replace for the same date succeeded; the prediction was wrong")
	}
	t.Logf("second replace for one date fails with: %v", err)
}

func TestChangeHours_TheSameDateTwiceIsAConflictNotAnError(t *testing.T) {
	env := testdb.Setup(t)
	c := newCourt(t, env)
	d := day(2026, 12, 20)
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		_, err := ChangeHours(ctx, tx, setupActor, c.ID, openWindows(), d, setupNow)
		return err
	})
	before := windowRows(t, env, c.ID)
	err := setupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		_, err := ChangeHours(ctx, tx, setupActor, c.ID, openWindows(), d, setupNow)
		return err
	})
	if !errors.Is(err, ErrHoursConflict) {
		t.Fatalf("second change for the same date: %v, want ErrHoursConflict", err)
	}
	if after := windowRows(t, env, c.ID); after != before {
		t.Errorf("a refused change altered the windows: %d rows before, %d after", before, after)
	}
}

func TestCreate_StartsInDraftAndWritesOneEvent(t *testing.T) {
	env := testdb.Setup(t)
	var v Venue
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		v = mustVenue(t, ctx, tx, testdb.OrgA, "published")
		return nil
	})
	var c Court
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		c, err = Create(ctx, tx, setupActor, NewCourt{VenueID: v.ID, OrganizationID: testdb.OrgA, Name: "Court 9", Surface: "clay", Capacity: 2})
		return err
	})
	if c.Status != StatusDraft || c.ID == "" {
		t.Fatalf("created court = %+v, want a draft with an id", c)
	}
	if n := auditN(t, env, audit.CourtCreate); n != 1 {
		t.Fatalf("%d court.create events, want 1", n)
	}
	var actor, reason, target string
	if err := env.Owner.QueryRow(context.Background(), `SELECT actor_id::text, reason, target_id::text FROM audit_events WHERE action = $1`, audit.CourtCreate).Scan(&actor, &reason, &target); err != nil {
		t.Fatal(err)
	}
	if actor != setupActor || reason != "court created" || target != c.ID {
		t.Errorf("event actor=%s reason=%q target=%s", actor, reason, target)
	}
}

func TestEdit_ChangesOnlyGivenFieldsAndRecordsOldAndNew(t *testing.T) {
	env := testdb.Setup(t)
	c := newCourt(t, env)
	name := "Centre Court"
	var view CourtView
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		view, err = Edit(ctx, tx, setupActor, c.ID, CourtEdit{Name: &name})
		return err
	})
	if view.Name != "Centre Court" || view.Surface == nil || *view.Surface != "hard" || view.Capacity == nil || *view.Capacity != 4 {
		t.Fatalf("after editing only the name: %+v", view)
	}
	if n := auditN(t, env, audit.CourtUpdate); n != 1 {
		t.Fatalf("%d court.update events, want 1", n)
	}
	var oldName, newName string
	if err := env.Owner.QueryRow(context.Background(), `SELECT detail->'name'->>'old', detail->'name'->>'new' FROM audit_events WHERE action = $1`, audit.CourtUpdate).Scan(&oldName, &newName); err != nil {
		t.Fatal(err)
	}
	if oldName != "Court 1" || newName != "Centre Court" {
		t.Errorf("detail old=%q new=%q", oldName, newName)
	}
}

func TestEdit_ArchivedAndUnknownCourtsAreRefused(t *testing.T) {
	env := testdb.Setup(t)
	c := newCourt(t, env)
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		return SetCourtStatus(ctx, tx, c.ID, StatusArchived, setupNow)
	})
	name := "x"
	err := setupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		_, err := Edit(ctx, tx, setupActor, c.ID, CourtEdit{Name: &name})
		return err
	})
	if !errors.Is(err, ErrArchived) {
		t.Errorf("editing an archived court: %v, want ErrArchived", err)
	}
	err = setupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		_, err := Edit(ctx, tx, setupActor, "c0000000-0000-4000-8000-0000000009ff", CourtEdit{Name: &name})
		return err
	})
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("editing an unknown court: %v, want ErrNotFound", err)
	}
	if n := auditN(t, env, audit.CourtUpdate); n != 0 {
		t.Errorf("%d court.update events for refused edits, want 0", n)
	}
}

func TestChangeStatus_ArchivedIsRefusedAndEveryAllowedMoveIsAudited(t *testing.T) {
	env := testdb.Setup(t)
	c := newCourt(t, env)
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		_, err := ChangeHours(ctx, tx, setupActor, c.ID, openWindows(), day(2026, 12, 14), setupNow)
		return err
	})
	moves := []CourtStatus{StatusActive, StatusMaintenance, StatusActive, StatusSuspended, StatusActive}
	// the venue has no price rule yet, so the first activation needs one; publish it through the existing service path
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		return publishFlatPrice(ctx, tx, c.VenueID)
	})
	for _, to := range moves {
		to := to
		mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
			return ChangeStatus(ctx, tx, setupActor, c.ID, to, setupNow)
		})
	}
	if n := auditN(t, env, audit.CourtStatus); n != len(moves) {
		t.Errorf("%d court.status events for %d moves", n, len(moves))
	}
	err := setupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		return ChangeStatus(ctx, tx, setupActor, c.ID, StatusArchived, setupNow)
	})
	if !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("archiving through ChangeStatus: %v, want ErrInvalidTransition", err)
	}
	if n := auditN(t, env, audit.CourtStatus); n != len(moves) {
		t.Errorf("the refused archive wrote an event: %d", n)
	}
}

func TestChangeStatus_ActivationNamesWhatIsMissing(t *testing.T) {
	env := testdb.Setup(t)
	var c Court
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		v := mustVenue(t, ctx, tx, testdb.OrgA, "published")
		var err error
		c, err = CreateCourt(ctx, tx, NewCourt{VenueID: v.ID, OrganizationID: testdb.OrgA, Name: "Bare"})
		return err
	})
	err := setupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		return ChangeStatus(ctx, tx, setupActor, c.ID, StatusActive, setupNow)
	})
	var ae *ActivationError
	if !errors.As(err, &ae) || !errors.Is(err, ErrNotActivatable) {
		t.Fatalf("activating a bare court: %v, want an ActivationError that is ErrNotActivatable", err)
	}
	for _, want := range []string{"surface", "capacity", "operating_hours"} {
		if !contains(ae.Missing, want) {
			t.Errorf("missing %v lacks %q", ae.Missing, want)
		}
	}
	if n := auditN(t, env, audit.CourtStatus); n != 0 {
		t.Errorf("a refused activation wrote %d events", n)
	}
}

func TestChangeHours_StartsTomorrowAndNeverToday(t *testing.T) {
	env := testdb.Setup(t)
	c := newCourt(t, env)
	// the first windows of a court with no history may start today, so that it can be activated at once
	var first time.Time
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		first, err = ChangeHours(ctx, tx, setupActor, c.ID, openWindows(), nil, setupNow)
		return err
	})
	if got := first.Format("2006-01-02"); got != "2026-12-14" {
		t.Fatalf("the first windows of a court default to %s, want today 2026-12-14", got)
	}
	// once windows exist, a change never starts today or earlier
	for _, from := range []*time.Time{day(2026, 12, 14), day(2026, 12, 13)} {
		err := setupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
			_, err := ChangeHours(ctx, tx, setupActor, c.ID, openWindows(), from, setupNow)
			return err
		})
		if !errors.Is(err, ErrInvalidWindows) && !errors.Is(err, ErrHoursConflict) {
			t.Errorf("change from %s: %v, want a refusal", from.Format("2006-01-02"), err)
		}
	}
	var next time.Time
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		next, err = ChangeHours(ctx, tx, setupActor, c.ID, []Window{{Weekday: 1, Open: "08:00", Close: "20:00"}}, nil, setupNow)
		return err
	})
	if got := next.Format("2006-01-02"); got != "2026-12-15" {
		t.Errorf("default change date = %s, want tomorrow 2026-12-15", got)
	}
	var open string
	if err := env.Owner.QueryRow(context.Background(), `SELECT min(effective_from)::text FROM court_operating_hours WHERE court_id = $1 AND local_open = '08:00'`, c.ID).Scan(&open); err != nil || open != "2026-12-15" {
		t.Errorf("new windows effective_from = %q (%v), want 2026-12-15", open, err)
	}
}

func TestChangeHours_ABlockedByAFutureChange(t *testing.T) {
	env := testdb.Setup(t)
	c := newCourt(t, env)
	for _, d := range []*time.Time{day(2026, 12, 14), day(2026, 12, 19)} {
		d := d
		mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
			_, err := ChangeHours(ctx, tx, setupActor, c.ID, openWindows(), d, setupNow)
			return err
		})
	}
	err := setupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		_, err := ChangeHours(ctx, tx, setupActor, c.ID, openWindows(), day(2026, 12, 16), setupNow)
		return err
	})
	if !errors.Is(err, ErrHoursConflict) {
		t.Errorf("a change dated before a planned change: %v, want ErrHoursConflict", err)
	}
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		_, err := ChangeHours(ctx, tx, setupActor, c.ID, openWindows(), day(2026, 12, 20), setupNow)
		return err
	})
}

func TestChangeHours_VenueLocalDayAtTheUTCBoundary(t *testing.T) {
	env := testdb.Setup(t)
	c := newCourt(t, env)
	// seed windows so that the next change uses the "tomorrow" default
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		_, err := ChangeHours(ctx, tx, setupActor, c.ID, openWindows(), day(2026, 12, 14), setupNow)
		return err
	})
	late := time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC) // 06:30 on 15 December in Bangkok
	var got time.Time
	mustSetupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		got, err = ChangeHours(ctx, tx, setupActor, c.ID, openWindows(), nil, late)
		return err
	})
	if want := "2026-12-16"; got.Format("2006-01-02") != want {
		t.Errorf("default date at 23:30 UTC = %s, want the venue-local tomorrow %s", got.Format("2006-01-02"), want)
	}
}

func TestChangeHours_InvalidWindowsAreRefusedAndNothingChanges(t *testing.T) {
	env := testdb.Setup(t)
	c := newCourt(t, env)
	bad := [][]Window{
		nil,
		{{Weekday: 7, Open: "06:00", Close: "22:00"}},
		{{Weekday: 1, Open: "22:00", Close: "06:00"}},
		{{Weekday: 1, Open: "06:00", Close: "12:00"}, {Weekday: 1, Open: "11:00", Close: "13:00"}},
		{{Weekday: 1, Open: "6am", Close: "22:00"}},
	}
	for i, ws := range bad {
		err := setupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
			_, err := ChangeHours(ctx, tx, setupActor, c.ID, ws, day(2026, 12, 20), setupNow)
			return err
		})
		if !errors.Is(err, ErrInvalidWindows) {
			t.Errorf("case %d: %v, want ErrInvalidWindows", i, err)
		}
	}
	if n := windowRows(t, env, c.ID); n != 0 {
		t.Errorf("%d window rows after refused changes, want 0", n)
	}
	if n := auditN(t, env, audit.HoursReplace); n != 0 {
		t.Errorf("%d events for refused changes", n)
	}
}

func TestChangeHours_ParallelSameDateOneWins(t *testing.T) {
	env := testdb.Setup(t)
	c := newCourt(t, env)
	const callers = 8
	results := make([]error, callers)
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = setupTx(t, env, func(ctx context.Context, tx pgx.Tx) error {
				_, err := ChangeHours(ctx, tx, setupActor, c.ID, openWindows(), day(2026, 12, 20), setupNow)
				return err
			})
		}(i)
	}
	wg.Wait()
	wins, conflicts := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, ErrHoursConflict):
			conflicts++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if wins != 1 || conflicts != callers-1 {
		t.Errorf("%d wins and %d conflicts, want 1 and %d", wins, conflicts, callers-1)
	}
	if n := windowRows(t, env, c.ID); n != 7 {
		t.Errorf("%d window rows, want 7 (one set)", n)
	}
	if n := auditN(t, env, audit.HoursReplace); n != 1 {
		t.Errorf("%d events, want 1", n)
	}
}
