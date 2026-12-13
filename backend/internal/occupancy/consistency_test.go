package occupancy_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

func orphans(t *testing.T, env *testdb.Env, org string) occupancy.Orphans {
	t.Helper()
	var o occupancy.Orphans
	err := env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{org}}, func(tx pgx.Tx) (err error) {
		o, err = occupancy.FindOrphans(context.Background(), tx)
		return
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// ADR-014 item 9: every blocking booking has an occupancy row and every booking occupancy row has a blocking booking.
func TestConsistency_DetectsDeliberateOrphans(t *testing.T) {
	env := testdb.Setup(t)
	ctx := context.Background()
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	var b booking.Booking
	err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) (err error) {
		b, err = booking.Create(ctx, tx, booking.CreateInput{UserID: testfixture.ID(900), CourtID: f.Court.ID, IdempotencyKey: "k",
			Start: testfixture.Tomorrow(17), End: testfixture.Tomorrow(18), Now: time.Now()})
		return
	})
	if err != nil {
		t.Fatal(err)
	}
	if o := orphans(t, env, testdb.OrgA); len(o.OccupancyWithoutBooking)+len(o.BlockingBookingWithoutOccupancy) != 0 {
		t.Fatalf("a consistent database reported orphans: %+v", o)
	}

	// An occupancy row with no booking.
	ghost := testfixture.ID(500)
	if _, err := env.Owner.Exec(ctx, `INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during)
		VALUES ($1, $2, 'booking', $3, tstzrange($4, $5, '[)'))`, f.Court.ID, testdb.OrgA, ghost, testfixture.Tomorrow(10), testfixture.Tomorrow(11)); err != nil {
		t.Fatal(err)
	}
	// A blocking booking whose occupancy row vanished.
	if _, err := env.Owner.Exec(ctx, `DELETE FROM court_occupancy WHERE source_id = $1`, b.ID); err != nil {
		t.Fatal(err)
	}
	o := orphans(t, env, testdb.OrgA)
	if len(o.OccupancyWithoutBooking) != 1 || o.OccupancyWithoutBooking[0] != ghost {
		t.Errorf("occupancy without booking: %v", o.OccupancyWithoutBooking)
	}
	if len(o.BlockingBookingWithoutOccupancy) != 1 || o.BlockingBookingWithoutOccupancy[0] != b.ID {
		t.Errorf("booking without occupancy: %v", o.BlockingBookingWithoutOccupancy)
	}
	if other := orphans(t, env, testdb.OrgB); len(other.OccupancyWithoutBooking)+len(other.BlockingBookingWithoutOccupancy) != 0 {
		t.Errorf("orphans leaked across tenants: %+v", other)
	}
}

func TestConsistency_NonBlockingBookingMustNotHoldOccupancy(t *testing.T) {
	env := testdb.Setup(t)
	ctx := context.Background()
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	var b booking.Booking
	_ = env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) (err error) {
		b, err = booking.Create(ctx, tx, booking.CreateInput{UserID: testfixture.ID(900), CourtID: f.Court.ID, IdempotencyKey: "k",
			Start: testfixture.Tomorrow(17), End: testfixture.Tomorrow(18), Now: time.Now()})
		return
	})
	// Force a cancelled booking that still holds its court (the bug this check exists to catch).
	if _, err := env.Owner.Exec(ctx, `ALTER TABLE bookings DISABLE TRIGGER bookings_guard`); err != nil {
		t.Fatal(err)
	}
	defer env.Owner.Exec(ctx, `ALTER TABLE bookings ENABLE TRIGGER bookings_guard`)
	if _, err := env.Owner.Exec(ctx, `UPDATE bookings SET status = 'cancelled' WHERE id = $1`, b.ID); err != nil {
		t.Fatal(err)
	}
	if o := orphans(t, env, testdb.OrgA); len(o.OccupancyWithoutBooking) != 1 || o.OccupancyWithoutBooking[0] != b.ID {
		t.Fatalf("a cancelled booking that holds the court was not reported: %+v", o)
	}
}
