package payment

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/audit"
	"backspin/backend/internal/booking"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/refund"
	"backspin/backend/internal/testfixture"
)

// One Troops request trail: book, pay, verify, reschedule, cancel, request, approve (a different person) and complete
// the refund. The audit trail answers who approved the refund and when, with one correlation ID per request.
func TestE2E_TroopsAuditTrail(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "troops-a1", 3, 17, 19, slipA)

	ctx := audit.WithCorrelation(context.Background(), "req-resched")
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := booking.Reschedule(ctx, tx, move(b, f.Court.ID, 4, 17, 19))
		return err
	})
	newStart := testfixture.Day(4, 17)
	var res CancelResult
	ctx = audit.WithCorrelation(context.Background(), "req-cancel")
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		res, err = CancelBooking(ctx, tx, CancelInput{BookingID: b.ID, ActorID: staff1, Reason: "cannot play", Initiator: refund.Customer, Now: newStart.Add(-30 * time.Hour)})
		return
	})
	approveAt := time.Now()
	ctx = audit.WithCorrelation(context.Background(), "req-approve")
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error { return ApproveRefund(ctx, tx, res.RefundID, staff2, approveAt) })
	if err := complete(t, env, res.RefundID, staff2, "KBANK-A-0001"); err != nil {
		t.Fatal(err)
	}

	// The whole trail for this organization, in order.
	var all []audit.Entry
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		all, err = audit.List(context.Background(), tx, testdb.OrgA, staff1, audit.Filter{}, time.Now())
		return
	})
	var actions []string
	for _, e := range all {
		actions = append(actions, e.Action)
	}
	want := []string{audit.PriceRulePub, audit.PolicyPublish, audit.SlipVerify, audit.BookingResched, audit.RefundRequest, audit.BookingCancel, audit.RefundApprove, audit.RefundComplete}
	if len(actions) != len(want) {
		t.Fatalf("trail %v, want %v", actions, want)
	}
	for i := range want {
		if actions[i] != want[i] {
			t.Fatalf("trail %v, want %v", actions, want)
		}
	}
	// Who approved this refund, and when?
	var who []audit.Entry
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		who, err = audit.List(context.Background(), tx, testdb.OrgA, staff1, audit.Filter{TargetType: "refund", TargetID: res.RefundID, Action: audit.RefundApprove}, time.Now())
		return
	})
	if len(who) != 1 || who[0].ActorID != staff2 || who[0].CorrelationID != "req-approve" || who[0].At.Sub(approveAt).Abs() > time.Second {
		t.Fatalf("approval entry: %+v", who)
	}
	for _, e := range all {
		if e.Action == audit.BookingResched && e.CorrelationID != "req-resched" || e.Action == audit.BookingCancel && e.CorrelationID != "req-cancel" {
			t.Errorf("correlation id not carried: %+v", e)
		}
	}
	// The request that cancelled also requested the refund: one correlation id, two events.
	if count(t, env, "SELECT count(*) FROM audit_events WHERE correlation_id = 'req-cancel'") != 2 {
		t.Fatal("cancel request should have produced exactly its cancel and refund-request events")
	}
	if count(t, env, "SELECT count(*) FROM audit_events WHERE action = 'audit.read'") != 2 {
		t.Fatal("each read must be audited")
	}
}
