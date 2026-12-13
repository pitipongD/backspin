package court

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/pricing"
)

func mustVenue(t *testing.T, ctx context.Context, tx pgx.Tx, org, status string) Venue {
	t.Helper()
	v, err := CreateVenue(ctx, tx, NewVenue{OrganizationID: org, Name: "Same Name", Timezone: "Asia/Bangkok", Status: status})
	if err != nil {
		t.Fatalf("create venue: %v", err)
	}
	return v
}

// @T1-AC-009
func TestCourt_T1_AC_009_ActivationRequiresCompleteInventory(t *testing.T) {
	env := testdb.Setup(t)
	ctx := context.Background()
	tc := database.TenantContext{OrgIDs: []string{testdb.OrgA}}
	err := env.App.WithTenantTx(ctx, tc, func(tx pgx.Tx) error {
		pub := mustVenue(t, ctx, tx, testdb.OrgA, "published")
		draftVenue := mustVenue(t, ctx, tx, testdb.OrgA, "draft")

		// no hours yet
		c, err := CreateCourt(ctx, tx, NewCourt{VenueID: pub.ID, OrganizationID: testdb.OrgA, Name: "Court 1", Surface: "hard", Capacity: 4})
		if err != nil {
			return err
		}
		var ae *ActivationError
		if err := SetCourtStatus(ctx, tx, c.ID, StatusActive, time.Now()); !errors.As(err, &ae) || !contains(ae.Missing, "operating_hours") {
			t.Errorf("activation without hours must name operating_hours, got %v", err)
		}
		// missing attributes
		bare, _ := CreateCourt(ctx, tx, NewCourt{VenueID: pub.ID, OrganizationID: testdb.OrgA, Name: "Bare"})
		if err := ReplaceOperatingHours(ctx, tx, bare.ID, testdb.OrgA, []Window{{Weekday: 1, Open: "06:00", Close: "22:00"}}, time.Now()); err != nil {
			return err
		}
		if err := SetCourtStatus(ctx, tx, bare.ID, StatusActive, time.Now()); !errors.As(err, &ae) || !contains(ae.Missing, "surface") || !contains(ae.Missing, "capacity") {
			t.Errorf("activation without attributes must name surface and capacity, got %v", err)
		}
		// venue not published
		d, _ := CreateCourt(ctx, tx, NewCourt{VenueID: draftVenue.ID, OrganizationID: testdb.OrgA, Name: "D", Surface: "hard", Capacity: 4})
		_ = ReplaceOperatingHours(ctx, tx, d.ID, testdb.OrgA, []Window{{Weekday: 1, Open: "06:00", Close: "22:00"}}, time.Now())
		if err := SetCourtStatus(ctx, tx, d.ID, StatusActive, time.Now()); !errors.As(err, &ae) || !contains(ae.Missing, "venue_published") {
			t.Errorf("activation in an unpublished venue must name venue_published, got %v", err)
		}
		// complete
		if err := ReplaceOperatingHours(ctx, tx, c.ID, testdb.OrgA, []Window{{Weekday: 1, Open: "06:00", Close: "22:00"}}, time.Now()); err != nil {
			return err
		}
		if err := SetCourtStatus(ctx, tx, c.ID, StatusActive, time.Now()); !errors.As(err, &ae) || !contains(ae.Missing, "price_rules") || len(ae.Missing) != 1 {
			t.Errorf("activation without a published price rule must name only price_rules, got %v", err)
		}
		if _, err := pricing.Publish(ctx, tx, pricing.Rule{VenueID: pub.ID, OrganizationID: testdb.OrgA, WeekdayMask: 127, FromMinute: 360, ToMinute: 1320, AmountMinor: 30000, Currency: "THB", PerMinutes: 60}); err != nil {
			return err
		}
		if err := SetCourtStatus(ctx, tx, c.ID, StatusActive, time.Now()); err != nil {
			t.Errorf("complete court must activate: %v", err)
		}
		if err := SetCourtStatus(ctx, tx, c.ID, StatusDraft, time.Now()); !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("active -> draft must be refused, got %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCourt_ReplaceOperatingHoursClosesOldWindows(t *testing.T) {
	env := testdb.Setup(t)
	ctx := context.Background()
	tc := database.TenantContext{OrgIDs: []string{testdb.OrgA}}
	err := env.App.WithTenantTx(ctx, tc, func(tx pgx.Tx) error {
		v := mustVenue(t, ctx, tx, testdb.OrgA, "published")
		c, _ := CreateCourt(ctx, tx, NewCourt{VenueID: v.ID, OrganizationID: testdb.OrgA, Name: "C"})
		day1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		day2 := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
		if err := ReplaceOperatingHours(ctx, tx, c.ID, testdb.OrgA, []Window{{Weekday: 1, Open: "06:00", Close: "22:00"}}, day1); err != nil {
			return err
		}
		if err := ReplaceOperatingHours(ctx, tx, c.ID, testdb.OrgA, []Window{{Weekday: 1, Open: "08:00", Close: "20:00"}}, day2); err != nil {
			return err
		}
		var n, closed int
		if err := tx.QueryRow(ctx, "SELECT count(*), count(effective_to) FROM court_operating_hours WHERE court_id = $1", c.ID).Scan(&n, &closed); err != nil {
			return err
		}
		if n != 2 || closed != 1 {
			t.Errorf("history must be kept with the old window closed: rows=%d closed=%d", n, closed)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCourt_CrossTenantFailsClosed(t *testing.T) {
	env := testdb.Setup(t)
	ctx := context.Background()
	var vB Venue
	if err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgB}}, func(tx pgx.Tx) error {
		vB = mustVenue(t, ctx, tx, testdb.OrgB, "published")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Org A forges Org B's venue ID, claiming its own organization: the composite foreign key refuses it.
	err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		_, err := CreateCourt(ctx, tx, NewCourt{VenueID: vB.ID, OrganizationID: testdb.OrgA, Name: "Forged"})
		return err
	})
	if err == nil {
		t.Fatal("court under another organization's venue was created")
	}
	// Claiming Org B's organization without grant is refused by row-level security.
	err = env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		_, err := CreateCourt(ctx, tx, NewCourt{VenueID: vB.ID, OrganizationID: testdb.OrgB, Name: "Forged"})
		return err
	})
	if err == nil {
		t.Fatal("court for another organization was created")
	}
	// Org A cannot read Org B's venue.
	_ = env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM venues WHERE id = $1", vB.ID).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("cross-tenant venue visible")
		}
		return nil
	})
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
