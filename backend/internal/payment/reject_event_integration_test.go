package payment

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// Slice 35: a rejected slip is announced to the booking's player through the outbox.

func rejectedEvents(t *testing.T, env *testdb.Env, bookingID string) []map[string]any {
	t.Helper()
	rs, err := env.Owner.Query(context.Background(), `SELECT payload::text FROM outbox_events WHERE aggregate_id = $1 AND event_type = 'payment.rejected'`, bookingID)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var out []map[string]any
	for rs.Next() {
		var raw string
		var m map[string]any
		if err := rs.Scan(&raw); err != nil || json.Unmarshal([]byte(raw), &m) != nil {
			t.Fatalf("payload %q: %v", raw, err)
		}
		out = append(out, m)
	}
	return out
}

func TestPayment_RejectSlipEnqueuesOneRejectedEvent(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, in := ready(t, env, f, "k", time.Now())
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error { return RejectSlip(context.Background(), tx, in.ID, verifier, "slip is blurry") })
	evs := rejectedEvents(t, env, b.ID)
	if len(evs) != 1 {
		t.Fatalf("events: %v", evs)
	}
	e := evs[0]
	if e["booking_id"] != b.ID || e["user_id"] != b.UserID || e["payment_id"] != in.ID || e["amount_minor"] != float64(in.AmountMinor) || e["currency"] != "THB" || e["hold_expires_at"] == nil || len(e) != 6 {
		t.Errorf("payload: %v", e)
	}
	raw, _ := json.Marshal(e)
	for _, banned := range []string{"blurry", "reason", "slip_ref", "slip_sha256", "verified_by"} {
		if contains(string(raw), banned) {
			t.Errorf("payload mentions %q: %s", banned, raw)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestPayment_RejectTwiceKeepsOneEvent(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, in := ready(t, env, f, "k", time.Now())
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error { return RejectSlip(context.Background(), tx, in.ID, verifier, "first") })
	if err := run(t, env, testdb.OrgA, func(tx pgx.Tx) error { return RejectSlip(context.Background(), tx, in.ID, verifier, "second") }); !errors.Is(err, ErrNotPending) {
		t.Fatalf("second rejection: %v", err)
	}
	if n := len(rejectedEvents(t, env, b.ID)); n != 1 {
		t.Fatalf("%d events", n)
	}
}

func TestPayment_RejectWithExpiredHoldStillEnqueues(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, in := ready(t, env, f, "k", time.Now().Add(-3*time.Hour))
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error { return RejectSlip(context.Background(), tx, in.ID, verifier, "late") })
	evs := rejectedEvents(t, env, b.ID)
	if len(evs) != 1 {
		t.Fatalf("events: %v", evs)
	}
	at, err := time.Parse(time.RFC3339, evs[0]["hold_expires_at"].(string))
	if err != nil || !at.Before(time.Now()) {
		t.Errorf("the deadline should be in the past: %v %v", evs[0]["hold_expires_at"], err)
	}
}

func TestPayment_RejectRolledBackLeavesNoEvent(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b, in := ready(t, env, f, "k", time.Now())
	boom := errors.New("rolled back")
	err := run(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		if err := RejectSlip(context.Background(), tx, in.ID, verifier, "x y"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) || len(rejectedEvents(t, env, b.ID)) != 0 {
		t.Fatalf("err %v, events %v", err, rejectedEvents(t, env, b.ID))
	}
}
