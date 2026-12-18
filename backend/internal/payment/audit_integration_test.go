package payment

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/audit"
	"backspin/backend/internal/booking"
	"backspin/backend/internal/court"
	"backspin/backend/internal/membership"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/pricing"
	"backspin/backend/internal/refund"
	"backspin/backend/internal/testfixture"
)

func auditCount(t *testing.T, env *testdb.Env, action string) int {
	t.Helper()
	return count(t, env, "SELECT count(*) FROM audit_events WHERE action = $1", action)
}

// exercisers run one real flow that must emit the named action exactly once.
var exercisers = map[string]func(t *testing.T, env *testdb.Env){
	"slip.verify": func(t *testing.T, env *testdb.Env) {
		f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
		confirmedAt(t, env, f, f.Court.ID, "a1", 3, 17, 19, slipA)
	},
	"slip.reject": func(t *testing.T, env *testdb.Env) {
		f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
		b, in := ready(t, env, f, "a2", time.Now())
		mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error { return RejectSlip(context.Background(), tx, in.ID, verifier, "blurry slip") })
		_ = b
	},
	"booking.cancel": func(t *testing.T, env *testdb.Env) {
		f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
		publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
		b, _ := confirmed(t, env, f, "a3")
		if _, err := cancel(t, env, cancelIn(b, refund.Customer, 48*time.Hour)); err != nil {
			t.Fatal(err)
		}
	},
	"organization.create": func(t *testing.T, env *testdb.Env) { organizationFlow(t, env) },
	"invitation.create":   func(t *testing.T, env *testdb.Env) { invitationFlow(t, env, false) },
	"invitation.accept":   func(t *testing.T, env *testdb.Env) { invitationFlow(t, env, true) },
	"court.create":        func(t *testing.T, env *testdb.Env) { courtFlow(t, env, "create") },
	"court.update":        func(t *testing.T, env *testdb.Env) { courtFlow(t, env, "update") },
	"court.status":        func(t *testing.T, env *testdb.Env) { courtFlow(t, env, "status") },
	"court.hours_replace": func(t *testing.T, env *testdb.Env) { courtFlow(t, env, "hours") },
	"membership.grant":    func(t *testing.T, env *testdb.Env) { membershipFlow(t, env, false) },
	"membership.revoke":   func(t *testing.T, env *testdb.Env) { membershipFlow(t, env, true) },
	"refund.request":      func(t *testing.T, env *testdb.Env) { refundFlow(t, env, 0) },
	"refund.approve":      func(t *testing.T, env *testdb.Env) { refundFlow(t, env, 1) },
	"refund.reject":       func(t *testing.T, env *testdb.Env) { refundFlow(t, env, -1) },
	"refund.complete":     func(t *testing.T, env *testdb.Env) { refundFlow(t, env, 2) },
	"booking.reschedule": func(t *testing.T, env *testdb.Env) {
		f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
		publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
		b := confirmedAt(t, env, f, f.Court.ID, "a4", 3, 17, 19, slipA)
		if _, err := reschedule(t, env, move(b, f.Court.ID, 4, 17, 19)); err != nil {
			t.Fatal(err)
		}
	},
	"booking.check_in": func(t *testing.T, env *testdb.Env) {
		_, b := windowBooking(t, env, "a5")
		if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, b.Start)); err != nil {
			t.Fatal(err)
		}
	},
	"booking.complete": func(t *testing.T, env *testdb.Env) {
		_, b := windowBooking(t, env, "a6")
		if _, err := life(t, env, testdb.OrgA, booking.CheckIn, lin(b, b.Start)); err != nil {
			t.Fatal(err)
		}
		if _, err := life(t, env, testdb.OrgA, booking.Complete, lin(b, b.End)); err != nil {
			t.Fatal(err)
		}
	},
	"booking.no_show": func(t *testing.T, env *testdb.Env) {
		_, b := windowBooking(t, env, "a7")
		if _, err := life(t, env, testdb.OrgA, booking.MarkNoShow, lin(b, b.Start.Add(time.Hour))); err != nil {
			t.Fatal(err)
		}
	},
	"policy.publish": func(t *testing.T, env *testdb.Env) {
		f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
		publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	},
	"price_rule.publish": func(t *testing.T, env *testdb.Env) {
		testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy()) // the fixture publishes one rule
	},
	"court.blackout": func(t *testing.T, env *testdb.Env) {
		f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
		blackoutFlow(t, env, f, false)
	},
	"court.blackout_lift": func(t *testing.T, env *testdb.Env) {
		f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
		blackoutFlow(t, env, f, true)
	},
	"price_rule.retire": func(t *testing.T, env *testdb.Env) {
		f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
		var id string
		if err := env.Owner.QueryRow(context.Background(), `SELECT id::text FROM price_rules WHERE venue_id = $1 AND status = 'published' LIMIT 1`, f.Venue.ID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		err := env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
			_, err := pricing.Retire(context.Background(), tx, staff1, id, "audit coverage")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	},
	"venue.create":    func(t *testing.T, env *testdb.Env) { venueAuditFlow(t, env, 1) },
	"venue.edit":      func(t *testing.T, env *testdb.Env) { venueAuditFlow(t, env, 2) },
	"venue.submit":    func(t *testing.T, env *testdb.Env) { venueAuditFlow(t, env, 3) },
	"venue.publish":   func(t *testing.T, env *testdb.Env) { venueAuditFlow(t, env, 4) },
	"venue.unpublish": func(t *testing.T, env *testdb.Env) { venueAuditFlow(t, env, 5) },
}

// refundFlow confirms and cancels a booking (one refund requested), then goes `steps` further: 1 approve, 2 approve and
// complete, -1 reject, 0 stop.
func refundFlow(t *testing.T, env *testdb.Env, steps int) {
	t.Helper()
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, _ := confirmed(t, env, f, "a8")
	c := cancelIn(b, refund.Customer, 48*time.Hour)
	c.ActorID = staff1
	r, err := cancel(t, env, c)
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case steps >= 1:
		if err := approve(t, env, r.RefundID, staff2); err != nil {
			t.Fatal(err)
		}
		if steps >= 2 {
			if err := complete(t, env, r.RefundID, staff2, "KBANK-0001"); err != nil {
				t.Fatal(err)
			}
		}
	case steps < 0:
		if err := run(t, env, testdb.OrgA, func(tx pgx.Tx) error {
			return RejectRefund(context.Background(), tx, r.RefundID, staff2, "amount wrong", time.Now())
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// @T1-AC-274
// @T1-AC-064
func TestAudit_T1_AC_274_EveryCoveredActionEmitsExactlyOne(t *testing.T) {
	for _, a := range audit.Covered {
		ex, ok := exercisers[a.Name]
		if !ok {
			t.Errorf("covered action %q has no exerciser: add one or remove it from audit.Covered", a.Name)
			continue
		}
		t.Run(a.Name, func(t *testing.T) {
			env := testdb.Setup(t)
			ex(t, env)
			if n := auditCount(t, env, a.Name); n != 1 {
				t.Fatalf("%s emitted %d events, want exactly 1", a.Name, n)
			}
			// Every event carries the fields of T1-AC-275 and the right target type.
			if count(t, env, `SELECT count(*) FROM audit_events WHERE action = $1 AND target_type = $2 AND length(btrim(reason)) > 0
AND length(btrim(correlation_id)) > 0 AND `+tenantCondition(a.Name), a.Name, a.TargetType, testdb.OrgA) != 1 {
				t.Fatalf("%s event lacks tenant, target type %s, reason or correlation id", a.Name, a.TargetType)
			}
		})
	}
	for name := range exercisers {
		found := false
		for _, a := range audit.Covered {
			found = found || a.Name == name
		}
		if !found {
			t.Errorf("exerciser %q is not in audit.Covered", name)
		}
	}
}

func TestAudit_EventRecordsWhoWhatAndAmount(t *testing.T) {
	env := testdb.Setup(t)
	refundFlow(t, env, 2)
	var actor, reason string
	var amount float64
	if err := env.Owner.QueryRow(context.Background(), `SELECT actor_id::text, reason, (detail->>'amount_minor')::float FROM audit_events WHERE action = 'refund.approve'`).Scan(&actor, &reason, &amount); err != nil {
		t.Fatal(err)
	}
	if actor != staff2 || reason == "" || amount != 60000 {
		t.Fatalf("approve event: actor=%s reason=%q amount=%v", actor, reason, amount)
	}
	if err := env.Owner.QueryRow(context.Background(), `SELECT actor_id::text FROM audit_events WHERE action = 'refund.request'`).Scan(&actor); err != nil || actor != staff1 {
		t.Fatalf("request actor %s %v", actor, err)
	}
}

func TestAudit_RepeatsWriteNoSecondEvent(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, _ := confirmed(t, env, f, "r1")
	c := cancelIn(b, refund.Customer, 48*time.Hour)
	c.ActorID = staff1
	var rid string
	for i := 0; i < 3; i++ {
		r, err := cancel(t, env, c)
		if err != nil {
			t.Fatal(err)
		}
		rid = r.RefundID
	}
	if auditCount(t, env, "booking.cancel") != 1 || auditCount(t, env, "refund.request") != 1 {
		t.Fatalf("repeated cancel: cancel=%d request=%d", auditCount(t, env, "booking.cancel"), auditCount(t, env, "refund.request"))
	}
	if err := approve(t, env, rid, staff2); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := complete(t, env, rid, staff2, "KBANK-1"); err != nil {
			t.Fatal(err)
		}
	}
	if auditCount(t, env, "refund.complete") != 1 {
		t.Fatalf("repeated complete: %d events", auditCount(t, env, "refund.complete"))
	}
	// A repeated verification of an already verified payment is not a new action.
	var pid string
	_ = env.Owner.QueryRow(context.Background(), `SELECT id::text FROM payment_intents WHERE booking_id = $1`, b.ID).Scan(&pid)
	if r, err := verify(env, t, testdb.OrgA, pid, 60000, time.Now()); err != nil || r.Outcome != "already_verified" {
		t.Fatalf("re-verify: %+v %v", r, err)
	}
	if auditCount(t, env, "slip.verify") != 1 {
		t.Fatalf("re-verify wrote a second event: %d", auditCount(t, env, "slip.verify"))
	}
}

func TestAudit_ParallelCallsOneEvent(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, _ := confirmed(t, env, f, "p1")
	c := cancelIn(b, refund.Customer, 48*time.Hour)
	c.ActorID = staff1
	r, err := cancel(t, env, c)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = approve(t, env, r.RefundID, staff2) }()
	}
	wg.Wait()
	if auditCount(t, env, "refund.approve") != 1 {
		t.Fatalf("approve events: %d", auditCount(t, env, "refund.approve"))
	}
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _ = complete(t, env, r.RefundID, staff2, "KBANK-P") }()
	}
	wg.Wait()
	if auditCount(t, env, "refund.complete") != 1 {
		t.Fatalf("complete events: %d", auditCount(t, env, "refund.complete"))
	}
}

// breakAudit makes every further audit insert fail, like an unavailable audit store, until the test ends.
func breakAudit(t *testing.T, env *testdb.Env) {
	t.Helper()
	ctx := context.Background()
	if _, err := env.Owner.Exec(ctx, `ALTER TABLE audit_events ADD CONSTRAINT zz_audit_unavailable CHECK (false) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.Owner.Exec(ctx, `ALTER TABLE audit_events DROP CONSTRAINT IF EXISTS zz_audit_unavailable`)
	})
}

// @T1-AC-110
func TestAudit_T1_AC_110_FailedWriteRollsBackCancellation(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, _ := confirmed(t, env, f, "f1")
	breakAudit(t, env)
	if _, err := cancel(t, env, cancelIn(b, refund.Customer, 48*time.Hour)); err == nil {
		t.Fatal("a cancellation whose audit write failed must fail")
	}
	if bookingStatus(t, env, b.ID) != booking.Confirmed || count(t, env, "SELECT count(*) FROM refunds") != 0 {
		t.Fatal("cancellation partly applied")
	}
	if n, _ := occupied(t, env, b.ID); n != 1 {
		t.Fatal("occupancy released although the cancellation failed")
	}
}

// @T1-AC-110
func TestAudit_T1_AC_110_FailedWriteRollsBackRefundCompletion(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, _ := confirmed(t, env, f, "f2")
	c := cancelIn(b, refund.Customer, 48*time.Hour)
	c.ActorID = staff1
	r, err := cancel(t, env, c)
	if err != nil {
		t.Fatal(err)
	}
	if err := approve(t, env, r.RefundID, staff2); err != nil {
		t.Fatal(err)
	}
	ledgerBefore := count(t, env, "SELECT count(*) FROM ledger_transactions")
	breakAudit(t, env)
	if err := complete(t, env, r.RefundID, staff2, "KBANK-F"); err == nil {
		t.Fatal("a refund completion whose audit write failed must fail")
	}
	status, _, _, _, _ := refundRow(t, env, r.RefundID)
	if status != "approved" || count(t, env, "SELECT count(*) FROM ledger_transactions") != ledgerBefore {
		t.Fatalf("completion partly applied: status=%s", status)
	}
}

// @T1-AC-110
func TestAudit_T1_AC_110_FailedWriteRollsBackReschedule(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishReschedulePolicy(t, env, f.Venue.ID, 1, 24)
	b := confirmedAt(t, env, f, f.Court.ID, "f3", 3, 17, 19, slipA)
	breakAudit(t, env)
	if _, err := reschedule(t, env, move(b, f.Court.ID, 4, 17, 19)); err == nil {
		t.Fatal("a reschedule whose audit write failed must fail")
	}
	_, s, _, n := slot(t, env, b.ID)
	if !s.Equal(testfixture.Day(3, 17)) || n != 0 || count(t, env, "SELECT count(*) FROM booking_reschedules") != 0 {
		t.Fatal("reschedule partly applied")
	}
	if occ, perm := occupied(t, env, b.ID); occ != 1 || !perm {
		t.Fatal("occupancy changed")
	}
}

func TestAudit_PublishWithAndWithoutActor(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		_, err := pricing.Publish(context.Background(), tx, pricing.Rule{VenueID: f.Venue.ID, OrganizationID: testdb.OrgA, CourtID: f.Court.ID, WeekdayMask: 127,
			FromMinute: 360, ToMinute: 1320, AmountMinor: 35000, Currency: "THB", PerMinutes: 60, PublishedBy: staff1})
		return err
	})
	var typ, actor string
	if err := env.Owner.QueryRow(context.Background(), `SELECT actor_type, COALESCE(actor_id::text, '') FROM audit_events WHERE action = 'price_rule.publish' AND detail->>'court_scoped' = 'true'`).Scan(&typ, &actor); err != nil {
		t.Fatal(err)
	}
	if typ != "user" || actor != staff1 {
		t.Fatalf("publish with an actor: %s %s", typ, actor)
	}
	// The fixture publishes without an actor: recorded as a system event whose reason says so.
	var reason string
	if err := env.Owner.QueryRow(context.Background(), `SELECT actor_type, reason FROM audit_events WHERE action = 'price_rule.publish' AND actor_type = 'system'`).Scan(&typ, &reason); err != nil || reason == "" {
		t.Fatalf("publish without an actor: %v %q", err, reason)
	}
}

func TestAudit_NoSensitiveValuesInEvents(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishPolicy(t, env, f.Venue.ID, 100, standardTiers...)
	b, _ := confirmed(t, env, f, "s1")
	c := cancelIn(b, refund.Customer, 48*time.Hour)
	c.ActorID = staff1
	r, err := cancel(t, env, c)
	if err != nil {
		t.Fatal(err)
	}
	if err := approve(t, env, r.RefundID, staff2); err != nil {
		t.Fatal(err)
	}
	const secretRef = "KBANK-CANARY-9931"
	if err := complete(t, env, r.RefundID, staff2, secretRef); err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{secretRef, slipA, "slip-" + slipA[:4]} {
		if n := count(t, env, `SELECT count(*) FROM audit_events WHERE row_to_json(audit_events)::text LIKE '%' || $1 || '%'`, needle); n != 0 {
			t.Errorf("audit events contain %q (%d rows)", needle, n)
		}
	}
	if auditCount(t, env, "refund.complete") != 1 {
		t.Fatal("the refund completion was not audited at all")
	}
}

func TestAudit_RefusedActionWritesNoEvent(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	b := newBooking(t, env, f, "e1", user1, 17, 19, time.Now())
	c := cancelIn(b, refund.Customer, time.Hour)
	c.Reason = " "
	if _, err := cancel(t, env, c); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("want ErrInvalidInput, got %v", err)
	}
	if auditCount(t, env, audit.BookingCancel) != 0 {
		t.Fatal("a refused action wrote an audit event")
	}
}

// membershipFlow seeds an owner of organization A with the owner connection (the first owner has no runtime path),
// then grants a staff role through the service and, when revoke is set, ends it.
func membershipFlow(t *testing.T, env *testdb.Env, revoke bool) {
	t.Helper()
	ctx := context.Background()
	ownerID, staffID := testfixture.ID(970), testfixture.ID(971)
	for i, id := range []string{ownerID, staffID} {
		if _, err := env.Owner.Exec(ctx, `INSERT INTO users (id, email_normalized, email_verified_at, password_hash) VALUES ($1, $2, now(), 'pbkdf2-sha256$1$a$b')`,
			id, []string{"owner-audit@example.com", "staff-audit@example.com"}[i]); err != nil {
			t.Fatal(err)
		}
	}
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	if _, err := env.Owner.Exec(ctx, `INSERT INTO memberships (user_id, organization_id, role, granted_by, granted_at) VALUES ($1, $2, 'owner', $1, now())`, ownerID, testdb.OrgA); err != nil {
		t.Fatal(err)
	}
	var mid string
	if err := run(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		mid, err = membership.GrantMembership(ctx, tx, ownerID, membership.Grant{UserID: staffID, OrganizationID: testdb.OrgA,
			Role: membership.RoleStaff, VenueID: f.Venue.ID, Functions: []string{"checkin"}}, "audit coverage", time.Now())
		return
	}); err != nil {
		t.Fatal(err)
	}
	if revoke {
		if err := run(t, env, testdb.OrgA, func(tx pgx.Tx) error {
			return membership.RevokeMembership(ctx, tx, ownerID, mid, "audit coverage", time.Now())
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// blackoutFlow closes the fixture court for tomorrow 09:00 to 12:00 as staff1 and, when lifting, reopens it.
func blackoutFlow(t *testing.T, env *testdb.Env, f testfixture.Fixture, lift bool) {
	t.Helper()
	ctx := context.Background()
	err := env.App.WithTenantTx(ctx, database.TenantContext{OrgIDs: []string{testdb.OrgA}}, func(tx pgx.Tx) error {
		res, err := occupancy.ApplyBlackout(ctx, tx, occupancy.BlackoutInput{CourtID: f.Court.ID, ActorID: staff1, Start: testfixture.Tomorrow(9), End: testfixture.Tomorrow(12), Reason: "audit coverage", Now: time.Now()})
		if err != nil || !lift {
			return err
		}
		return occupancy.LiftBlackout(ctx, tx, staff1, res.BlackoutID, "audit coverage", time.Now())
	})
	if err != nil {
		t.Fatal(err)
	}
}

// tenantCondition is the tenant check of the coverage test: events belong to the fixture organization, except the
// creation of an organization, whose event belongs to the organization it made (and points at it).
func tenantCondition(action string) string {
	if action == audit.OrganizationCreate {
		return "organization_id = target_id AND $3::uuid IS NOT NULL"
	}
	return "organization_id = $3"
}

// organizationFlow creates an organization as a signed-in user through the one controlled path.
func organizationFlow(t *testing.T, env *testdb.Env) {
	t.Helper()
	ctx := context.Background()
	user := testfixture.ID(972)
	if _, err := env.Owner.Exec(ctx, `INSERT INTO users (id, email_normalized, email_verified_at, password_hash) VALUES ($1, 'org-audit@example.com', now(), 'pbkdf2-sha256$1$a$b')`, user); err != nil {
		t.Fatal(err)
	}
	var c membership.Created
	if err := env.App.WithTenantTx(ctx, database.TenantContext{UserID: user}, func(tx pgx.Tx) (err error) {
		c, err = membership.CreateOrganization(ctx, tx, user, "Audit Co", "Audit", 5, time.Now())
		return
	}); err != nil {
		t.Fatal(err)
	}
	env.ForgetOrganization(t, c.OrganizationID)
}

// invitationFlow seeds an owner of organization A and invites a person by email through the service (slice 56) and,
// when accept is set, has that person accept (slice 57).
func invitationFlow(t *testing.T, env *testdb.Env, accept bool) {
	t.Helper()
	ctx := context.Background()
	ownerID := testfixture.ID(973)
	if _, err := env.Owner.Exec(ctx, `INSERT INTO users (id, email_normalized, email_verified_at, password_hash) VALUES ($1, 'invite-audit@example.com', now(), 'pbkdf2-sha256$1$a$b')`, ownerID); err != nil {
		t.Fatal(err)
	}
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	if _, err := env.Owner.Exec(ctx, `INSERT INTO memberships (user_id, organization_id, role, granted_by, granted_at) VALUES ($1, $2, 'owner', $1, now())`, ownerID, testdb.OrgA); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = env.Owner.Exec(ctx, `DELETE FROM invitations WHERE invited_by = $1`, ownerID) })
	var inv membership.Invitation
	if err := run(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		inv, err = membership.CreateInvitation(ctx, tx, ownerID, testdb.OrgA, membership.InvitationInput{Email: "invitee@example.com",
			Role: membership.RoleStaff, VenueID: f.Venue.ID, Functions: []string{"checkin"}}, time.Now())
		return
	}); err != nil {
		t.Fatal(err)
	}
	if !accept {
		return
	}
	invitee := testfixture.ID(974)
	if _, err := env.Owner.Exec(ctx, `INSERT INTO users (id, email_normalized, email_verified_at, password_hash) VALUES ($1, 'invitee@example.com', now(), 'pbkdf2-sha256$1$a$b')`, invitee); err != nil {
		t.Fatal(err)
	}
	if err := env.App.WithTenantTx(ctx, database.TenantContext{UserID: invitee}, func(tx pgx.Tx) error {
		_, err := membership.AcceptInvitation(ctx, tx, invitee, inv.ID, time.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// courtFlow runs one court setup call by the venue staff and returns; the audit test counts its event.
func courtFlow(t *testing.T, env *testdb.Env, which string) {
	t.Helper()
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	ctx := context.Background()
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		switch which {
		case "create":
			_, err := court.Create(ctx, tx, verifier, court.NewCourt{VenueID: f.Venue.ID, OrganizationID: testdb.OrgA, Name: "Court 2", Surface: "hard", Capacity: 4})
			return err
		case "update":
			name := "Renamed"
			_, err := court.Edit(ctx, tx, verifier, f.Court.ID, court.CourtEdit{Name: &name})
			return err
		case "status":
			return court.ChangeStatus(ctx, tx, verifier, f.Court.ID, court.StatusMaintenance, time.Now())
		default:
			_, err := court.ChangeHours(ctx, tx, verifier, f.Court.ID, []court.Window{{Weekday: 1, Open: "08:00", Close: "20:00"}}, nil, time.Now())
			return err
		}
	})
}

// venueAuditFlow creates a draft venue as staff1 and goes `upTo` steps: 1 create, 2 edit, 3 submit, 4 publish
// (a database update stands in for the platform approval, which is not built), 5 unpublish. Each step emits one event,
// so a test for one action runs the flow only as far as that action and still counts the others it passed.
func venueAuditFlow(t *testing.T, env *testdb.Env, upTo int) {
	t.Helper()
	ctx := context.Background()
	var v court.VenueView
	mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		v, err = court.CreateVenueDraft(ctx, tx, staff1, court.NewVenueDraft{OrganizationID: testdb.OrgA, Name: "Audit Venue", Timezone: "Asia/Bangkok",
			Policy: court.VenuePolicy{SlotMinutes: 60, BookingHorizonDays: 14, HoldTTLSeconds: 900}})
		return
	})
	if upTo >= 2 {
		name := "Audit Venue 2"
		mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error {
			_, err := court.EditVenue(ctx, tx, staff1, v.ID, 1, court.VenueEdit{Name: &name})
			return err
		})
	}
	if upTo >= 3 {
		if _, err := env.Owner.Exec(ctx, `INSERT INTO courts (venue_id, organization_id, name, status) VALUES ($1, $2, 'C', 'active')`, v.ID, testdb.OrgA); err != nil {
			t.Fatal(err)
		}
		mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error { _, err := court.SubmitVenue(ctx, tx, staff1, v.ID); return err })
	}
	if upTo >= 4 {
		if _, err := env.Owner.Exec(ctx, `UPDATE venues SET status = 'approved' WHERE id = $1`, v.ID); err != nil {
			t.Fatal(err)
		}
		mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error { _, err := court.PublishVenue(ctx, tx, staff1, v.ID); return err })
	}
	if upTo >= 5 {
		mustRun(t, env, testdb.OrgA, func(tx pgx.Tx) error { _, err := court.UnpublishVenue(ctx, tx, staff1, v.ID); return err })
	}
}
