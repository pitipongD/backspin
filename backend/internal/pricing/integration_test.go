package pricing

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/court"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
)

func venueIn(t *testing.T, env *testdb.Env, org string) court.Venue {
	t.Helper()
	var v court.Venue
	err := env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{org}}, func(tx pgx.Tx) error {
		var err error
		v, err = court.CreateVenue(context.Background(), tx, court.NewVenue{OrganizationID: org, Name: "V", Timezone: "Asia/Bangkok", Status: "published"})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPricing_PublishLoadResolveAndOverlap(t *testing.T) {
	env := testdb.Setup(t)
	ctx := context.Background()
	v := venueIn(t, env, testdb.OrgA)
	tc := database.TenantContext{OrgIDs: []string{testdb.OrgA}}
	err := env.App.WithTenantTx(ctx, tc, func(tx pgx.Tx) error {
		for _, r := range dayNight() {
			r.ID, r.VenueID, r.OrganizationID = "", v.ID, testdb.OrgA
			if _, err := Publish(ctx, tx, r); err != nil {
				return err
			}
		}
		rules, err := LoadPublished(ctx, tx, v.ID)
		if err != nil || len(rules) != 2 {
			t.Fatalf("load: %d rules, %v", len(rules), err)
		}
		_, total, err := Resolve(rules, "any-court", at(17, 0), at(19, 0), bkk)
		if err != nil || total != 70000 {
			t.Errorf("day/night interval from stored rules: %d %v", total, err)
		}
		_, err = Publish(ctx, tx, Rule{VenueID: v.ID, OrganizationID: testdb.OrgA, WeekdayMask: all, FromMinute: 17 * 60, ToMinute: 19 * 60, AmountMinor: 1, Currency: "THB", PerMinutes: 60})
		if !errors.Is(err, ErrOverlap) {
			t.Errorf("overlapping publish must be rejected, got %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPricing_ConcurrentOverlappingPublishExactlyOneWins(t *testing.T) {
	env := testdb.Setup(t)
	ctx := context.Background()
	v := venueIn(t, env, testdb.OrgA)
	tc := database.TenantContext{OrgIDs: []string{testdb.OrgA}}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- env.App.WithTenantTx(ctx, tc, func(tx pgx.Tx) error {
				_, err := Publish(ctx, tx, Rule{VenueID: v.ID, OrganizationID: testdb.OrgA, WeekdayMask: all, FromMinute: 360, ToMinute: 1080, AmountMinor: 30000, Currency: "THB", PerMinutes: 60})
				return err
			})
		}()
	}
	wg.Wait()
	close(results)
	ok := 0
	for err := range results {
		if err == nil {
			ok++
		} else if !errors.Is(err, ErrOverlap) {
			t.Errorf("unexpected error: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("exactly one publish may win, got %d", ok)
	}
}

func TestPricing_CrossTenantRulesInvisible(t *testing.T) {
	env := testdb.Setup(t)
	ctx := context.Background()
	vB := venueIn(t, env, testdb.OrgB)
	err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgB}}, func(tx pgx.Tx) error {
		_, err := Publish(ctx, tx, Rule{VenueID: vB.ID, OrganizationID: testdb.OrgB, WeekdayMask: all, FromMinute: 360, ToMinute: 1080, AmountMinor: 1, Currency: "THB", PerMinutes: 60})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		rules, err := LoadPublished(ctx, tx, vB.ID)
		if err != nil || len(rules) != 0 {
			t.Errorf("org A saw org B rules: %d %v", len(rules), err)
		}
		return nil
	})
}
