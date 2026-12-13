package booking

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// @T1-AC-016
// A booking whose row lock is held elsewhere (a slip verification in progress) is skipped by the sweeper: it does
// not wait, does not delete the booking's occupancy row, and expires the booking at the next run.
func TestExpireDue_SkipsABookingThatAVerificationHolds(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	t0 := time.Now()
	b, err := create(t, env, testdb.OrgA, input(f, "sk", 17, 19, t0))
	if err != nil {
		t.Fatal(err)
	}
	late := t0.Add(20 * time.Minute)
	locked, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
			if _, err := LockForUpdate(context.Background(), tx, b.ID); err != nil {
				return err
			}
			close(locked)
			<-release
			return nil
		})
	}()
	<-locked
	var once sync.Once
	free := func() { once.Do(func() { close(release) }) }
	defer free() // a failing assertion must not leave the lock held
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var n int
	start := time.Now()
	if err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) (err error) {
		n, err = ExpireDue(ctx, tx, late)
		return err
	}); err != nil {
		t.Fatalf("sweep while the booking is locked: %v", err)
	}
	if time.Since(start) > 2*time.Second || n != 0 {
		t.Fatalf("the sweeper waited or expired a locked booking: %v, n=%d", time.Since(start), n)
	}
	if status(t, env, b.ID) != Held || count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 1 {
		t.Fatal("a locked booking was touched")
	}
	free()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	sweep(t, env, late)
	if status(t, env, b.ID) != Expired || count(t, env, "SELECT count(*) FROM court_occupancy WHERE source_id = $1", b.ID) != 0 {
		t.Fatal("the next run should expire it")
	}
}
