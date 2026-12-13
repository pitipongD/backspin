package payment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// @T1-AC-016
// A customer books the slot of a lapsed hold while staff verify that hold's slip. Both orders of arrival must end
// without a deadlock error and with exactly one live occupancy row on the court.
func TestPayment_CreateRacingLateVerifyNeverDeadlocks(t *testing.T) {
	env := testdb.Setup(t)
	for round := 0; round < 25; round++ {
		f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
		t0 := time.Now()
		a := newBooking(t, env, f, fmt.Sprintf("ra-%d", round), user1, 17, 19, t0)
		in := newIntent(t, env, a.ID, t0)
		if _, err := submit(t, env, a.ID, slipN(round), t0); err != nil {
			t.Fatal(err)
		}
		late := t0.Add(20 * time.Minute)
		var wg sync.WaitGroup
		var verr, cerr error
		wg.Add(2)
		go func() { defer wg.Done(); _, verr = verify(env, t, testdb.OrgA, in.ID, 60000, late) }()
		go func() {
			defer wg.Done()
			cerr = run(t, env, testdb.OrgA, func(tx pgx.Tx) error {
				_, err := booking.Create(context.Background(), tx, booking.CreateInput{UserID: user2, CourtID: f.Court.ID,
					IdempotencyKey: fmt.Sprintf("rb-%d", round), Start: a.Start, End: a.End, Now: late})
				return err
			})
		}()
		wg.Wait()
		for _, err := range []error{verr, cerr} {
			if err != nil && (strings.Contains(err.Error(), "deadlock") || !errors.Is(err, occupancy.ErrSlotUnavailable)) {
				t.Fatalf("round %d: verify=%v create=%v", round, verr, cerr)
			}
		}
		if verr != nil {
			t.Fatalf("round %d: verification failed: %v", round, verr)
		}
		if n := count(t, env, "SELECT count(*) FROM court_occupancy WHERE court_id = $1", f.Court.ID); n != 1 {
			t.Fatalf("round %d: %d occupancy rows on the court", round, n)
		}
	}
}
