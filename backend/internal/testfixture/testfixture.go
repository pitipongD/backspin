// Package testfixture builds the venue used by integration tests of the booking and payment packages. It is test
// support only (synthetic data, local database via testdb) and is never imported by production code.
package testfixture

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/court"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/pricing"
)

// Fixture is a published venue with one active court open 06:00-22:00 every day at a flat 300.00 THB per hour.
type Fixture struct {
	Venue court.Venue
	Court court.Court
}

// BKK is the venue time zone used by the fixture.
var BKK = mustLoc("Asia/Bangkok")

func mustLoc(n string) *time.Location {
	l, err := time.LoadLocation(n)
	if err != nil {
		panic(err)
	}
	return l
}

// DefaultPolicy is slot 60, horizon 10 days, hold 15 minutes, no buffer. Values are test values, not venue facts.
func DefaultPolicy() court.VenuePolicy {
	return court.VenuePolicy{SlotMinutes: 60, BookingHorizonDays: 10, HoldTTLSeconds: 900, BufferMinutes: 0}
}

// New creates the fixture for org.
func New(t *testing.T, env *testdb.Env, org string, pol court.VenuePolicy) Fixture {
	t.Helper()
	return build(t, env, org, pol, 1320)
}

// NewPartiallyPriced is New for a venue whose one price rule ends at 18:00 while the court stays open until 22:00:
// the hours from 18:00 are bookable by the venue's hours but have no price.
func NewPartiallyPriced(t *testing.T, env *testdb.Env, org string, pol court.VenuePolicy) Fixture {
	t.Helper()
	return build(t, env, org, pol, 1080)
}

func build(t *testing.T, env *testdb.Env, org string, pol court.VenuePolicy, priceToMinute int) Fixture {
	t.Helper()
	ctx := context.Background()
	var f Fixture
	err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{org}}, func(tx pgx.Tx) error {
		var err error
		if f.Venue, err = court.CreateVenue(ctx, tx, court.NewVenue{OrganizationID: org, Name: "Troops-like", Timezone: "Asia/Bangkok", Status: "published"}); err != nil {
			return err
		}
		pol.VenueID, pol.OrganizationID = f.Venue.ID, org
		if err = court.SetVenuePolicy(ctx, tx, pol); err != nil {
			return err
		}
		if f.Court, err = court.CreateCourt(ctx, tx, court.NewCourt{VenueID: f.Venue.ID, OrganizationID: org, Name: "Court 1", Surface: "hard", Capacity: 4}); err != nil {
			return err
		}
		var ws []court.Window
		for d := 0; d <= 6; d++ {
			ws = append(ws, court.Window{Weekday: d, Open: "06:00", Close: "22:00"})
		}
		if err = court.ReplaceOperatingHours(ctx, tx, f.Court.ID, org, ws, time.Now().AddDate(0, 0, -1)); err != nil {
			return err
		}
		if _, err = pricing.Publish(ctx, tx, pricing.Rule{VenueID: f.Venue.ID, OrganizationID: org, WeekdayMask: 127, FromMinute: 360, ToMinute: priceToMinute, AmountMinor: 30000, Currency: "THB", PerMinutes: 60}); err != nil {
			return err
		}
		return court.SetCourtStatus(ctx, tx, f.Court.ID, court.StatusActive, time.Now())
	})
	if err != nil {
		t.Fatalf("fixture: %v", err)
	}
	return f
}

// Tomorrow returns tomorrow at hour h in the venue time zone (inside the 10 day horizon).
func Tomorrow(h int) time.Time {
	n := time.Now().In(BKK).AddDate(0, 0, 1)
	return time.Date(n.Year(), n.Month(), n.Day(), h, 0, 0, 0, BKK)
}

// ID returns a deterministic synthetic UUID.
func ID(n int) string { return fmt.Sprintf("c0000000-0000-4000-8000-%012d", n) }

// AddCourt adds a second active court to the fixture's venue, open 06:00-22:00 every day. It uses the venue's
// existing flat price unless the caller publishes a court-specific rule.
func AddCourt(t *testing.T, env *testdb.Env, f Fixture, name string) court.Court {
	t.Helper()
	ctx := context.Background()
	var c court.Court
	err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{f.Venue.OrganizationID}}, func(tx pgx.Tx) error {
		var err error
		if c, err = court.CreateCourt(ctx, tx, court.NewCourt{VenueID: f.Venue.ID, OrganizationID: f.Venue.OrganizationID, Name: name, Surface: "hard", Capacity: 4}); err != nil {
			return err
		}
		var ws []court.Window
		for d := 0; d <= 6; d++ {
			ws = append(ws, court.Window{Weekday: d, Open: "06:00", Close: "22:00"})
		}
		if err = court.ReplaceOperatingHours(ctx, tx, c.ID, f.Venue.OrganizationID, ws, time.Now().AddDate(0, 0, -1)); err != nil {
			return err
		}
		return court.SetCourtStatus(ctx, tx, c.ID, court.StatusActive, time.Now())
	})
	if err != nil {
		t.Fatalf("add court: %v", err)
	}
	return c
}

// Day returns the day offset days from today at hour h in the venue time zone.
func Day(offset, h int) time.Time {
	n := time.Now().In(BKK).AddDate(0, 0, offset)
	return time.Date(n.Year(), n.Month(), n.Day(), h, 0, 0, 0, BKK)
}
