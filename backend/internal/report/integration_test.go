package report

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

func tenant(env *testdb.Env, org string, fn func(tx pgx.Tx) error) error {
	return env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{org}}, fn)
}

func day(t *testing.T, env *testdb.Env, org, venueID, date string) (Report, error) {
	t.Helper()
	var r Report
	err := tenant(env, org, func(tx pgx.Tx) (err error) { r, err = Day(context.Background(), tx, venueID, date); return })
	return r, err
}

func TestDay_BadDateBeforeAnyQuery(t *testing.T) {
	if _, err := Day(context.Background(), nil, testfixture.ID(1), "nope"); !errors.Is(err, ErrInvalidDate) {
		t.Fatalf("want ErrInvalidDate, got %v", err)
	}
}

func TestDay_UnknownOrHiddenVenue(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgB, testfixture.DefaultPolicy())
	for name, id := range map[string]string{"unknown": testfixture.ID(777), "not a uuid": "x", "other organization": f.Venue.ID} {
		if _, err := day(t, env, testdb.OrgA, id, "2026-12-24"); !errors.Is(err, ErrVenueNotFound) {
			t.Errorf("%s: want ErrVenueNotFound, got %v", name, err)
		}
	}
}

func TestDay_EmptyVenueReturnsZerosAndFullStatusList(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	r, err := day(t, env, testdb.OrgA, f.Venue.ID, "2026-12-24")
	if err != nil {
		t.Fatal(err)
	}
	if r.Timezone != "Asia/Bangkok" || r.Date != "2026-12-24" || r.VenueID != f.Venue.ID {
		t.Fatalf("header: %+v", r)
	}
	if r.Money == nil || len(r.Money) != 0 || r.Open.Exceptions == nil || r.Open.Refunds == nil || r.Bookings.BookedValue == nil {
		t.Fatalf("empty collections must be non-nil and empty: %+v", r)
	}
	for _, s := range booking.Statuses() {
		if n, ok := r.Bookings.ByStatus[string(s)]; !ok || n != 0 {
			t.Errorf("status %s: %d, present=%v", s, n, ok)
		}
	}
}
