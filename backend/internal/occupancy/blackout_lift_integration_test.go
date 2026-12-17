package occupancy

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
)

// Slice 29: a blackout is created and lifted by a known user, and both leave an audit event.

func lift(env *testdb.Env, actor, id, reason string, now time.Time) error {
	return env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		return LiftBlackout(context.Background(), tx, actor, id, reason, now)
	})
}

func occupancyOf(t *testing.T, env *testdb.Env, source string) (n int) {
	t.Helper()
	if err := env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM court_occupancy WHERE source_id = $1`, source).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func TestApplyBlackout_WritesOneAuditEventWithActorAndReason(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	res, err := blackout(context.Background(), env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, ActorID: uid(970), Start: future(9), End: future(12), Reason: "resurfacing", Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	var typ, actor, reason, detail string
	rows, err := env.Owner.Query(context.Background(), `SELECT actor_type, COALESCE(actor_id::text, ''), reason, detail::text FROM audit_events WHERE action = 'court.blackout' AND target_id = $1`, res.BlackoutID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		n++
		if err := rows.Scan(&typ, &actor, &reason, &detail); err != nil {
			t.Fatal(err)
		}
	}
	if n != 1 || typ != "user" || actor != uid(970) || reason != "court blackout created: resurfacing" || !strings.Contains(detail, f.court.ID) {
		t.Fatalf("%d events: %s %s %q %s", n, typ, actor, reason, detail)
	}
}

func TestApplyBlackout_WithoutActorIsASystemEvent(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	res, err := blackout(context.Background(), env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, Start: future(9), End: future(10), Reason: "x", Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	var typ, reason string
	if err := env.Owner.QueryRow(context.Background(), `SELECT actor_type, reason FROM audit_events WHERE action = 'court.blackout' AND target_id = $1`, res.BlackoutID).Scan(&typ, &reason); err != nil || typ != "system" || !strings.HasSuffix(reason, "(no actor known)") {
		t.Fatalf("%s %q %v", typ, reason, err)
	}
}

func TestLiftBlackout_FreesTheIntervalForAHold(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	ctx := context.Background()
	res, err := blackout(ctx, env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, ActorID: uid(970), Start: future(9), End: future(12), Reason: "rain", Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	in := HoldInput{CourtID: f.court.ID, SourceID: uid(1101), Start: future(10), End: future(11), Now: time.Now()}
	if _, err := hold(ctx, env, testdb.OrgA, in); !errors.Is(err, ErrSlotUnavailable) {
		t.Fatalf("a blackout must block the hold, got %v", err)
	}
	if err := lift(env, uid(971), res.BlackoutID, "wrong day", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := hold(ctx, env, testdb.OrgA, in); err != nil {
		t.Fatalf("the lifted interval must be free: %v", err)
	}
}

func TestLiftBlackout_KeepsOtherSourcesAndPastRows(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	now := time.Now()
	// two bookings inside the blackout split it into three rows: one that ended before now, two that end after it
	seedBookingHoldAt(t, env, f, uid(1201), now.Add(-2*time.Hour), now.Add(-time.Hour))
	seedBookingHoldAt(t, env, f, uid(1202), now.Add(time.Hour), now.Add(2*time.Hour))
	res, err := blackout(context.Background(), env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, ActorID: uid(970), Start: now.Add(-3 * time.Hour), End: now.Add(3 * time.Hour), Reason: "storm", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if res.InsertedRanges != 3 {
		t.Fatalf("setup: %d ranges", res.InsertedRanges)
	}
	if err := lift(env, uid(971), res.BlackoutID, "storm passed", now); err != nil {
		t.Fatal(err)
	}
	if n := occupancyOf(t, env, res.BlackoutID); n != 1 {
		t.Errorf("rows of the lifted blackout: %d, want 1 (the one that ended before now)", n)
	}
	for _, b := range []string{uid(1201), uid(1202)} {
		if n := occupancyOf(t, env, b); n != 1 {
			t.Errorf("the booking's row was touched: %s %d", b, n)
		}
	}
}

func TestLiftBlackout_KeepsTheRecord(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	res, err := blackout(context.Background(), env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, ActorID: uid(970), Start: future(9), End: future(12), Reason: "painting", Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if err := lift(env, uid(971), res.BlackoutID, "cancelled job", time.Now()); err != nil {
		t.Fatal(err)
	}
	var reason, liftReason, by string
	var lo, hi time.Time
	var liftedAt *time.Time
	if err := env.Owner.QueryRow(context.Background(), `SELECT reason, lift_reason, lifted_by::text, lower(during), upper(during), lifted_at FROM court_blackouts WHERE id = $1`, res.BlackoutID).Scan(&reason, &liftReason, &by, &lo, &hi, &liftedAt); err != nil {
		t.Fatal(err)
	}
	if reason != "painting" || liftReason != "cancelled job" || by != uid(971) || liftedAt == nil || !lo.Equal(future(9)) || !hi.Equal(future(12)) {
		t.Fatalf("record: %q %q %s %v %v %v", reason, liftReason, by, lo, hi, liftedAt)
	}
	var typ, who, r string
	if err := env.Owner.QueryRow(context.Background(), `SELECT actor_type, actor_id::text, reason FROM audit_events WHERE action = 'court.blackout_lift' AND target_id = $1`, res.BlackoutID).Scan(&typ, &who, &r); err != nil || typ != "user" || who != uid(971) || r != "court blackout lifted: cancelled job" {
		t.Fatalf("lift audit: %s %s %q %v", typ, who, r, err)
	}
}

func TestLiftBlackout_Errors(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	res, err := blackout(context.Background(), env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, ActorID: uid(970), Start: future(9), End: future(12), Reason: "x", Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if err := lift(env, uid(971), res.BlackoutID, "  ", time.Now()); !errors.Is(err, ErrReasonRequired) {
		t.Errorf("blank reason: %v", err)
	}
	if err := lift(env, uid(971), uid(1301), "x", time.Now()); !errors.Is(err, ErrBlackoutNotFound) {
		t.Errorf("unknown: %v", err)
	}
	if err := lift(env, uid(971), res.BlackoutID, "x", future(13)); !errors.Is(err, ErrBlackoutEnded) {
		t.Errorf("ended: %v", err)
	}
	if err := lift(env, uid(971), res.BlackoutID, "first", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := lift(env, uid(971), res.BlackoutID, "second", time.Now()); !errors.Is(err, ErrBlackoutLifted) {
		t.Errorf("twice: %v", err)
	}
}

func TestLiftBlackout_ParallelOnlyOneWins(t *testing.T) {
	env := testdb.Setup(t)
	f := newFixture(t, env, testdb.OrgA, defaultPolicy())
	res, err := blackout(context.Background(), env, testdb.OrgA, BlackoutInput{CourtID: f.court.ID, ActorID: uid(970), Start: future(9), End: future(12), Reason: "x", Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	out := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); out <- lift(env, uid(971), res.BlackoutID, "race", time.Now()) }()
	}
	wg.Wait()
	close(out)
	won := 0
	for err := range out {
		if err == nil {
			won++
		} else if !errors.Is(err, ErrBlackoutLifted) {
			t.Errorf("unexpected: %v", err)
		}
	}
	var n int
	_ = env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_events WHERE action = 'court.blackout_lift' AND target_id = $1`, res.BlackoutID).Scan(&n)
	if won != 1 || n != 1 {
		t.Fatalf("winners %d, audit events %d", won, n)
	}
}

// seedBookingHoldAt inserts a bare booking and its occupancy row over an arbitrary interval.
func seedBookingHoldAt(t *testing.T, env *testdb.Env, f fixture, id string, start, end time.Time) {
	t.Helper()
	ctx := context.Background()
	if _, err := env.Owner.Exec(ctx, `
INSERT INTO bookings (id, user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency)
VALUES ($1, $2, $3, $4, $5, $6, $7, 'Asia/Bangkok', 'confirmed', '{}', '{}', 30000, 'THB')`, id, uid(900), testdb.OrgA, f.venue.ID, f.court.ID, start, end); err != nil {
		t.Fatal(err)
	}
	if _, err := env.Owner.Exec(ctx, `INSERT INTO court_occupancy (court_id, organization_id, source_type, source_id, during) VALUES ($1, $2, 'booking', $3, tstzrange($4, $5, '[)'))`, f.court.ID, testdb.OrgA, id, start, end); err != nil {
		t.Fatal(err)
	}
}
