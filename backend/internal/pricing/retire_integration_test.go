package pricing

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
)

const retireActor = "c0000000-0000-4000-8000-000000000961"

func publishOne(t *testing.T, env *testdb.Env, venueID string, amount int64) Rule {
	t.Helper()
	var r Rule
	err := env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) (err error) {
		r, err = Publish(context.Background(), tx, Rule{VenueID: venueID, OrganizationID: testdb.OrgA, WeekdayMask: all, FromMinute: 360, ToMinute: 1080, AmountMinor: amount, Currency: "THB", PerMinutes: 60, PublishedBy: retireActor})
		return
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func retire(env *testdb.Env, id, reason string) (r Rule, err error) {
	err = env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) (e error) {
		r, e = Retire(context.Background(), tx, retireActor, id, reason)
		return
	})
	return
}

func TestRetire_ARetiredRuleNoLongerPricesAndFreesItsSlot(t *testing.T) {
	env := testdb.Setup(t)
	v := venueIn(t, env, testdb.OrgA)
	first := publishOne(t, env, v.ID, 30000)
	got, err := retire(env, first.ID, "typo")
	if err != nil || got.ID != first.ID || got.VenueID != v.ID {
		t.Fatalf("retire: %+v %v", got, err)
	}
	var rules []Rule
	_ = env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) (err error) {
		rules, err = LoadPublished(context.Background(), tx, v.ID)
		return
	})
	if len(rules) != 0 {
		t.Fatalf("a retired rule is still published: %+v", rules)
	}
	second := publishOne(t, env, v.ID, 35000) // same minutes: refused while the first was published
	if second.Version != first.Version+1 {
		t.Errorf("version %d, want %d", second.Version, first.Version+1)
	}
	var status string
	var amount int64
	var from, to int
	if err := env.Owner.QueryRow(context.Background(), `SELECT status, amount_minor, from_minute, to_minute FROM price_rules WHERE id = $1`, first.ID).Scan(&status, &amount, &from, &to); err != nil {
		t.Fatal(err)
	}
	if status != "retired" || amount != 30000 || from != 360 || to != 1080 {
		t.Errorf("retired row changed: %s %d %d %d", status, amount, from, to)
	}
}

func TestRetire_TwiceIsErrRuleRetired(t *testing.T) {
	env := testdb.Setup(t)
	v := venueIn(t, env, testdb.OrgA)
	r := publishOne(t, env, v.ID, 30000)
	if _, err := retire(env, r.ID, "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := retire(env, r.ID, "two"); !errors.Is(err, ErrRuleRetired) {
		t.Fatalf("want ErrRuleRetired, got %v", err)
	}
}

func TestRetire_UnknownIdIsErrRuleNotFound(t *testing.T) {
	env := testdb.Setup(t)
	if _, err := retire(env, "c0000000-0000-4000-8000-0000000009ff", "x"); !errors.Is(err, ErrRuleNotFound) {
		t.Fatalf("want ErrRuleNotFound, got %v", err)
	}
}

func TestRetire_WritesOneAuditEventWithActorAndReason(t *testing.T) {
	env := testdb.Setup(t)
	v := venueIn(t, env, testdb.OrgA)
	r := publishOne(t, env, v.ID, 30000)
	if _, err := retire(env, r.ID, "wrong amount"); err != nil {
		t.Fatal(err)
	}
	rows, err := env.Owner.Query(context.Background(), `SELECT actor_type, COALESCE(actor_id::text, ''), reason, detail::text FROM audit_events WHERE action = 'price_rule.retire' AND target_id = $1`, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var typ, actor, reason, detail string
		if err := rows.Scan(&typ, &actor, &reason, &detail); err != nil {
			t.Fatal(err)
		}
		n++
		if typ != "user" || actor != retireActor || reason != "price rule retired: wrong amount" {
			t.Errorf("event: %s %s %q", typ, actor, reason)
		}
		if !strings.Contains(detail, v.ID) || strings.Contains(detail, "30000") {
			t.Errorf("detail must name the venue and carry no amount: %s", detail)
		}
	}
	if n != 1 {
		t.Fatalf("%d audit events, want 1", n)
	}
}

func TestRetire_ParallelOnlyOneWins(t *testing.T) {
	env := testdb.Setup(t)
	v := venueIn(t, env, testdb.OrgA)
	r := publishOne(t, env, v.ID, 30000)
	var wg sync.WaitGroup
	res := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := retire(env, r.ID, "race")
			res <- err
		}()
	}
	wg.Wait()
	close(res)
	ok := 0
	for err := range res {
		if err == nil {
			ok++
		} else if !errors.Is(err, ErrRuleRetired) {
			t.Errorf("unexpected error: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("%d winners, want 1", ok)
	}
	var n int
	_ = env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE action = 'price_rule.retire' AND target_id = $1`, r.ID).Scan(&n)
	if n != 1 {
		t.Errorf("%d audit events, want 1", n)
	}
}
