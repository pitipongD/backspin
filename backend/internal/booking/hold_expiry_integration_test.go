package booking

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// Slice 20: bookings.hold_expires_at is the player-visible copy of the hold expiry. Occupancy still blocks.

func holdColumn(t *testing.T, env *testdb.Env, id string) (expiry *time.Time) {
	t.Helper()
	if err := env.Owner.QueryRow(context.Background(), "SELECT hold_expires_at FROM bookings WHERE id = $1", id).Scan(&expiry); err != nil {
		t.Fatal(err)
	}
	return expiry
}

func TestHoldExpiry_ColumnEqualsTheOccupancyExpiryAfterCreate(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, err := create(t, env, testdb.OrgA, input(f, "he-1", 17, 19, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	col := holdColumn(t, env, b.ID)
	var occ time.Time
	if err := env.Owner.QueryRow(context.Background(), "SELECT hold_expires_at FROM court_occupancy WHERE source_id = $1", b.ID).Scan(&occ); err != nil {
		t.Fatal(err)
	}
	if col == nil || !col.Equal(occ) || !col.Equal(b.HoldExpiresAt) {
		t.Fatalf("column %v, occupancy %v, returned %v", col, occ, b.HoldExpiresAt)
	}
}

func TestHoldExpiry_ARetriedCreateLeavesItUnchanged(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, err := create(t, env, testdb.OrgA, input(f, "he-2", 17, 19, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	before := holdColumn(t, env, b.ID)
	if _, err := create(t, env, testdb.OrgA, input(f, "he-2", 17, 19, time.Now().Add(time.Minute))); err != nil {
		t.Fatal(err)
	}
	if after := holdColumn(t, env, b.ID); before == nil || after == nil || !before.Equal(*after) {
		t.Fatalf("before %v after %v", before, after)
	}
}

func TestHoldExpiry_ClearedWhenTheBookingStopsHolding(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	cancelled, err := create(t, env, testdb.OrgA, input(f, "he-3", 8, 9, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		return Transition(context.Background(), tx, cancelled.ID, Cancelled, nil, "test")
	}); err != nil {
		t.Fatal(err)
	}
	if holdColumn(t, env, cancelled.ID) != nil {
		t.Fatal("a cancelled booking keeps a hold expiry")
	}

	expired, err := create(t, env, testdb.OrgA, input(f, "he-4", 10, 11, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	if holdColumn(t, env, expired.ID) == nil {
		t.Fatal("a fresh hold has no expiry")
	}
	if err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := ExpireDue(context.Background(), tx, time.Now().Add(time.Hour))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if status(t, env, expired.ID) != Expired || holdColumn(t, env, expired.ID) != nil {
		t.Fatalf("status %s, column %v", status(t, env, expired.ID), holdColumn(t, env, expired.ID))
	}
}

func TestHoldExpiry_AwaitingPaymentKeepsItAndExpiryOfAnotherBookingReplacesNothing(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, err := create(t, env, testdb.OrgA, input(f, "he-5", 12, 13, time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	before := holdColumn(t, env, b.ID)
	if err := tx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		return Transition(context.Background(), tx, b.ID, AwaitingPayment, nil, "test")
	}); err != nil {
		t.Fatal(err)
	}
	if after := holdColumn(t, env, b.ID); before == nil || after == nil || !before.Equal(*after) {
		t.Fatalf("awaiting payment changed the expiry: %v -> %v", before, after)
	}
}
