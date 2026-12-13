package availability

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/court"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/pricing"
	"backspin/backend/internal/testfixture"
)

var errRollback = errors.New("rollback after the probe")

func policy() court.VenuePolicy {
	return court.VenuePolicy{SlotMinutes: 60, BookingHorizonDays: 10, HoldTTLSeconds: 900, BufferMinutes: 15}
}

func dateOf(offset int) string { return testfixture.Day(offset, 0).Format("2006-01-02") }

// fakeNow is today 12:30 in the venue, so results never depend on the wall clock.
func fakeNow() time.Time { return testfixture.Day(0, 12).Add(30 * time.Minute) }

func tenant(env *testdb.Env, org string, fn func(tx pgx.Tx) error) error {
	return env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{org}}, fn)
}

func day(t *testing.T, env *testdb.Env, org, courtID, date string, now time.Time) (Grid, error) {
	t.Helper()
	var g Grid
	err := tenant(env, org, func(tx pgx.Tx) (err error) { g, err = Day(context.Background(), tx, courtID, date, now); return })
	return g, err
}

// tryBook books the slot with the real booking service and rolls everything back; nil means it could be booked.
func tryBook(env *testdb.Env, courtID string, start, end, now time.Time, key string) error {
	err := tenant(env, testdb.OrgA, func(tx pgx.Tx) error {
		if _, err := booking.Create(context.Background(), tx, booking.CreateInput{UserID: testfixture.ID(900), CourtID: courtID,
			IdempotencyKey: key, Start: start, End: end, Now: now}); err != nil {
			return err
		}
		return errRollback
	})
	if errors.Is(err, errRollback) {
		return nil
	}
	return err
}

func setHours(t *testing.T, env *testdb.Env, courtID string, ws []court.Window, from time.Time) {
	t.Helper()
	if err := tenant(env, testdb.OrgA, func(tx pgx.Tx) error {
		return court.ReplaceOperatingHours(context.Background(), tx, courtID, testdb.OrgA, ws, from)
	}); err != nil {
		t.Fatal(err)
	}
}

func allWeek(open, close string) []court.Window {
	var ws []court.Window
	for d := 0; d <= 6; d++ {
		ws = append(ws, court.Window{Weekday: d, Open: open, Close: close})
	}
	return ws
}

// checkAgainstBooking books every slot of the grid and requires the answer and the reason to match.
func checkAgainstBooking(t *testing.T, env *testdb.Env, courtID string, g Grid, now time.Time) {
	t.Helper()
	if len(g.Slots) == 0 {
		t.Fatalf("grid for %s has no slots", g.Date)
	}
	for i, s := range g.Slots {
		err := tryBook(env, courtID, s.Start, s.End, now, fmt.Sprintf("probe-%s-%d", g.Date, i))
		var pe *occupancy.PolicyError
		var got string
		switch {
		case err == nil:
			got = ""
		case errors.As(err, &pe) && pe.Reason == "past":
			got = ReasonPast
		case errors.As(err, &pe) && pe.Reason == "horizon":
			got = ReasonBeyondHorizon
		case errors.Is(err, pricing.ErrNoRule):
			got = ReasonNoPrice
		case errors.Is(err, occupancy.ErrSlotUnavailable):
			got = ReasonOccupied
		default:
			t.Fatalf("%s %s: booking failed for another reason: %v", g.Date, s.Start.In(testfixture.BKK).Format("15:04"), err)
		}
		if got != s.Reason || s.Available != (err == nil) {
			t.Fatalf("%s %s: grid says available=%v reason=%q, booking says error=%v (%q)", g.Date, s.Start.In(testfixture.BKK).Format("15:04"), s.Available, s.Reason, err, got)
		}
	}
}

func reason(t *testing.T, g Grid, hour int) Slot {
	t.Helper()
	for _, s := range g.Slots {
		if s.Start.In(testfixture.BKK).Hour() == hour {
			return s
		}
	}
	t.Fatalf("no slot at %02d:00", hour)
	return Slot{}
}

// @T1-AC-014
// @T1-AC-235
func TestDay_ConsistentWithBookingCreate(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, policy())
	ctx, now := context.Background(), fakeNow()
	setHours(t, env, f.Court.ID, allWeek("06:00", "23:00"), time.Now()) // 22:00-23:00 has no price rule
	h := func(hh int) time.Time { return testfixture.Day(0, hh) }

	// A confirmed-style booking 15:00-16:00, a live hold 17:00-18:00, an expired hold 19:00-20:00, a blackout 21:00-22:00.
	if err := tenant(env, testdb.OrgA, func(tx pgx.Tx) error {
		if _, err := booking.Create(ctx, tx, booking.CreateInput{UserID: testfixture.ID(901), CourtID: f.Court.ID, IdempotencyKey: "b1", Start: h(15), End: h(16), Now: now}); err != nil {
			return err
		}
		if _, err := occupancy.CreateHold(ctx, tx, occupancy.HoldInput{CourtID: f.Court.ID, SourceID: testfixture.ID(1), Start: h(17), End: h(18), Now: now}); err != nil {
			return err
		}
		_, err := occupancy.CreateHold(ctx, tx, occupancy.HoldInput{CourtID: f.Court.ID, SourceID: testfixture.ID(2), Start: h(19), End: h(20), Now: now.Add(-time.Hour)})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Owner.Exec(ctx, `INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
		VALUES ($1, $2, 'blackout', gen_random_uuid(), tstzrange($3, $4))`, f.Court.ID, testdb.OrgA, h(21), h(22)); err != nil {
		t.Fatal(err)
	}

	g, err := day(t, env, testdb.OrgA, f.Court.ID, dateOf(0), now)
	if err != nil {
		t.Fatal(err)
	}
	checkAgainstBooking(t, env, f.Court.ID, g, now)
	for hh, want := range map[int]string{8: ReasonPast, 14: ReasonOccupied, 15: ReasonOccupied, 19: "", 20: ReasonOccupied, 21: ReasonOccupied, 22: ReasonNoPrice} {
		if s := reason(t, g, hh); s.Reason != want {
			t.Fatalf("%02d:00 reason %q, want %q", hh, s.Reason, want)
		}
	}
	if s := reason(t, g, 19); !s.Available || s.AmountMinor == nil || *s.AmountMinor != 30000 {
		t.Fatalf("the expired hold's slot must be free and priced: %+v", s)
	}
	for _, off := range []int{10, 11} { // the horizon day and the day after it
		g, err := day(t, env, testdb.OrgA, f.Court.ID, dateOf(off), now)
		if err != nil {
			t.Fatal(err)
		}
		checkAgainstBooking(t, env, f.Court.ID, g, now)
	}
}

func TestDay_ProbesOutsideTheWindowsAreRefusedAndAbsent(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, policy())
	now := fakeNow()
	// booking.Create prices before it checks the hours, so give the court a rule for the whole day: the hours alone
	// must then refuse the probes.
	if err := tenant(env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := pricing.Publish(context.Background(), tx, pricing.Rule{VenueID: f.Venue.ID, CourtID: f.Court.ID, OrganizationID: testdb.OrgA,
			WeekdayMask: 127, FromMinute: 0, ToMinute: 1440, AmountMinor: 30000, Currency: "THB", PerMinutes: 60})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	g, err := day(t, env, testdb.OrgA, f.Court.ID, dateOf(1), now)
	if err != nil {
		t.Fatal(err)
	}
	for _, hh := range []int{5, 22, 23} {
		for _, s := range g.Slots {
			if s.Start.In(testfixture.BKK).Hour() == hh {
				t.Fatalf("slot at %02d:00 is outside the operating hours", hh)
			}
		}
		start := testfixture.Day(1, hh)
		var pe *occupancy.PolicyError
		if err := tryBook(env, f.Court.ID, start, start.Add(time.Hour), now, fmt.Sprintf("out-%d", hh)); !errors.As(err, &pe) || pe.Reason != "outside_hours" {
			t.Fatalf("%02d:00: booking error %v, want outside_hours", hh, err)
		}
	}
}

func TestDay_SplitHoursAndChangedHours(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, policy())
	now := fakeNow()
	split := append(allWeek("06:00", "12:00"), allWeek("14:00", "22:00")...)
	setHours(t, env, f.Court.ID, split, time.Now())
	g, err := day(t, env, testdb.OrgA, f.Court.ID, dateOf(1), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Slots) != 14 {
		t.Fatalf("split day has %d slots, want 14", len(g.Slots))
	}
	checkAgainstBooking(t, env, f.Court.ID, g, now)
	for _, hh := range []int{12, 13} {
		start := testfixture.Day(1, hh)
		if err := tryBook(env, f.Court.ID, start, start.Add(time.Hour), now, fmt.Sprintf("gap-%d", hh)); err == nil {
			t.Fatalf("%02d:00 in the gap was bookable", hh)
		}
	}
	// From D+2 the court is open 08:00-20:00; D+1 keeps the old windows.
	setHours(t, env, f.Court.ID, allWeek("08:00", "20:00"), testfixture.Day(2, 0))
	g1, _ := day(t, env, testdb.OrgA, f.Court.ID, dateOf(1), now)
	g2, err := day(t, env, testdb.OrgA, f.Court.ID, dateOf(2), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(g1.Slots) != 14 || len(g2.Slots) != 12 || g2.Slots[0].Start.In(testfixture.BKK).Hour() != 8 {
		t.Fatalf("D+1 %d slots, D+2 %d slots", len(g1.Slots), len(g2.Slots))
	}
	checkAgainstBooking(t, env, f.Court.ID, g2, now)
}

func TestDay_CrossTenantAndNotBookableFailClosed(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, policy())
	now := fakeNow()
	if _, err := day(t, env, testdb.OrgB, f.Court.ID, dateOf(1), now); !errors.Is(err, occupancy.ErrCourtNotBookable) {
		t.Fatalf("other organization: %v", err)
	}
	if _, err := day(t, env, testdb.OrgA, testfixture.ID(777), dateOf(1), now); !errors.Is(err, occupancy.ErrCourtNotBookable) {
		t.Fatalf("missing court: %v", err)
	}
	var draft court.Court
	if err := tenant(env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		draft, err = court.CreateCourt(context.Background(), tx, court.NewCourt{VenueID: f.Venue.ID, OrganizationID: testdb.OrgA, Name: "Draft", Surface: "hard", Capacity: 4})
		return
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := day(t, env, testdb.OrgA, draft.ID, dateOf(1), now); !errors.Is(err, occupancy.ErrCourtNotBookable) {
		t.Fatalf("draft court: %v", err)
	}
	if _, err := env.Owner.Exec(context.Background(), "UPDATE venues SET status = 'draft' WHERE id = $1", f.Venue.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := day(t, env, testdb.OrgA, f.Court.ID, dateOf(1), now); !errors.Is(err, occupancy.ErrCourtNotBookable) {
		t.Fatalf("unpublished venue: %v", err)
	}
}

func TestDay_InvalidDateTouchesNothing(t *testing.T) {
	// No database and no transaction: a bad date fails before anything is read.
	if _, err := Day(context.Background(), nil, "not-a-court", "2026-02-30", fakeNow()); !errors.Is(err, ErrInvalidDate) {
		t.Fatalf("got %v", err)
	}
}

// @T1-AC-097
func TestDay_CarriesTimezoneAndNoIdentifiers(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, policy())
	ctx, now := context.Background(), fakeNow()
	var b booking.Booking
	if err := tenant(env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		b, err = booking.Create(ctx, tx, booking.CreateInput{UserID: testfixture.ID(902), CourtID: f.Court.ID, IdempotencyKey: "leak", Start: testfixture.Day(1, 10), End: testfixture.Day(1, 11), Now: now})
		return
	}); err != nil {
		t.Fatal(err)
	}
	g, err := day(t, env, testdb.OrgA, f.Court.ID, dateOf(1), now)
	if err != nil {
		t.Fatal(err)
	}
	if g.Timezone != "Asia/Bangkok" || g.Date != dateOf(1) {
		t.Fatalf("header %+v", g)
	}
	raw, _ := json.Marshal(g)
	for _, id := range []string{b.ID, testfixture.ID(902), testdb.OrgA, f.Venue.OrganizationID} {
		if strings.Contains(string(raw), id) {
			t.Fatalf("grid contains identifier %s", id)
		}
	}
	if !strings.Contains(string(raw), f.Court.ID) { // only the court asked about is named
		t.Fatal("court id missing from the grid")
	}
}
