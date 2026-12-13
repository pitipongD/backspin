package cancellation

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

func inTx(t *testing.T, env *testdb.Env, org string, fn func(tx pgx.Tx) error) error {
	t.Helper()
	return env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{org}}, fn)
}

func publish(t *testing.T, env *testdb.Env, venue string, from time.Time, tiers ...Tier) Policy {
	t.Helper()
	var p Policy
	err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		p, err = Publish(context.Background(), tx, Policy{VenueID: venue, OrganizationID: testdb.OrgA, EffectiveFrom: from, CustomerTiers: tiers, VenueCancelRefundPercent: 100})
		return
	})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// @T1-AC-254
func TestPolicy_T1_AC_254_NewVersionOnChangeAndSelectedByEffectiveDate(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	now := time.Now()
	v1 := publish(t, env, f.Venue.ID, now.Add(-48*time.Hour), Tier{24, 100}, Tier{0, 0})
	v2 := publish(t, env, f.Venue.ID, now.Add(48*time.Hour), Tier{24, 50}, Tier{0, 0})
	if v1.Version != 1 || v2.Version != 2 {
		t.Fatalf("versions: %d %d", v1.Version, v2.Version)
	}
	get := func(at time.Time) *Policy {
		var p *Policy
		if err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) { p, err = LoadPublished(context.Background(), tx, f.Venue.ID, at); return }); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := get(now); p == nil || p.Version != 1 {
		t.Fatalf("now: %+v", p)
	}
	if p := get(now.Add(72 * time.Hour)); p == nil || p.Version != 2 {
		t.Fatalf("later: %+v", p)
	}
	if p := get(now.Add(-72 * time.Hour)); p != nil {
		t.Fatalf("before any policy: %+v", p)
	}
	// An edit of a published version is refused by the database.
	if _, err := env.Owner.Exec(context.Background(), `UPDATE cancellation_policies SET venue_cancel_refund_percent = 1 WHERE id = $1`, v1.ID); err == nil {
		t.Fatal("a published policy was edited")
	}
	// Invalid policies never reach the database.
	err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := Publish(context.Background(), tx, Policy{VenueID: f.Venue.ID, OrganizationID: testdb.OrgA, EffectiveFrom: now, CustomerTiers: []Tier{{0, 0}, {24, 100}}, VenueCancelRefundPercent: 100})
		return err
	})
	if !errors.Is(err, ErrInvalidPolicy) {
		t.Fatalf("want ErrInvalidPolicy, got %v", err)
	}
}

func TestPolicy_CrossTenantVenueRefused(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	err := inTx(t, env, testdb.OrgB, func(tx pgx.Tx) error {
		_, err := Publish(context.Background(), tx, Policy{VenueID: f.Venue.ID, OrganizationID: testdb.OrgB, EffectiveFrom: time.Now(), CustomerTiers: []Tier{{0, 0}}, VenueCancelRefundPercent: 100})
		return err
	})
	if err == nil {
		t.Fatal("org B published a policy for org A's venue")
	}
}

func TestPolicy_ReschedulePersistedAndLoaded(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	var p Policy
	err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		p, err = Publish(context.Background(), tx, Policy{VenueID: f.Venue.ID, OrganizationID: testdb.OrgA, EffectiveFrom: time.Now().Add(-time.Hour),
			CustomerTiers: []Tier{{0, 0}}, VenueCancelRefundPercent: 100, RescheduleLimit: ip(1), RescheduleNoticeHours: ip(24)})
		return
	})
	if err != nil {
		t.Fatal(err)
	}
	var got *Policy
	_ = inTx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		got, err = LoadPublished(context.Background(), tx, f.Venue.ID, time.Now())
		return
	})
	if got == nil || got.ID != p.ID || !got.CanReschedule() || *got.RescheduleNoticeHours != 24 {
		t.Fatalf("loaded policy lost the reschedule values: %+v", got)
	}
}

func TestPolicy_CheckInWindowPersistedAndLoaded(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	var p Policy
	err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		p, err = Publish(context.Background(), tx, Policy{VenueID: f.Venue.ID, OrganizationID: testdb.OrgA, EffectiveFrom: time.Now().Add(-time.Hour),
			CustomerTiers: []Tier{{0, 0}}, VenueCancelRefundPercent: 100, CheckInOpensMinutes: ip(30), CheckInClosesMinutes: ip(15)})
		return
	})
	if err != nil {
		t.Fatal(err)
	}
	var got *Policy
	_ = inTx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		got, err = LoadPublished(context.Background(), tx, f.Venue.ID, time.Now())
		return
	})
	if got == nil || got.ID != p.ID || !got.HasCheckInWindow() || *got.CheckInOpensMinutes != 30 || *got.CheckInClosesMinutes != 15 {
		t.Fatalf("loaded policy lost the window: %+v", got)
	}
}
