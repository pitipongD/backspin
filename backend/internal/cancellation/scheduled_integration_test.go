package cancellation

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

func TestLoadScheduled_EarliestFutureVersionOnly(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	now := time.Now()
	publish(t, env, f.Venue.ID, now.Add(-time.Hour), Tier{24, 100}, Tier{0, 0})
	v2 := publish(t, env, f.Venue.ID, now.Add(2*time.Hour), Tier{24, 50}, Tier{0, 0})
	publish(t, env, f.Venue.ID, now.Add(4*time.Hour), Tier{24, 20}, Tier{0, 0})
	get := func(after time.Time) *Policy {
		var p *Policy
		if err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
			p, err = LoadScheduled(context.Background(), tx, f.Venue.ID, after)
			return
		}); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := get(now); p == nil || p.ID != v2.ID || p.Version != 2 || len(p.CustomerTiers) != 2 {
		t.Fatalf("scheduled after now: %+v", p)
	}
	if p := get(now.Add(5 * time.Hour)); p != nil {
		t.Fatalf("nothing is scheduled after the last version: %+v", p)
	}
}
