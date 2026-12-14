package membership

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"backspin/backend/internal/platform/testdb"
)

const (
	owner1   = 1
	owner2   = 2
	manager1 = 3
	staff1   = 4
	target   = 5
	outsider = 6
)

// world: org A with owners 1 and 2, manager 3 of venue 1, staff 4 of venue 1 (bookings.view); org B owner 6.
func (h *harness) world(t *testing.T) {
	t.Helper()
	h.seed(t, uid(owner1), testdb.OrgA, RoleOwner, "", nil, nil)
	h.seed(t, uid(owner2), testdb.OrgA, RoleOwner, "", nil, nil)
	h.seed(t, uid(manager1), testdb.OrgA, RoleManager, vid(1), nil, nil)
	h.seed(t, uid(staff1), testdb.OrgA, RoleStaff, vid(1), []string{"bookings.view"}, nil)
	h.seed(t, uid(outsider), testdb.OrgB, RoleOwner, "", nil, nil)
}

// @T1-AC-004
func TestGrant_AuthorityMatrix(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	staffFns := []string{"bookings.view", "checkin"}
	cases := []struct {
		name  string
		actor int
		g     Grant
		want  error
	}{
		{"owner grants manager", owner1, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleManager, VenueID: vid(2)}, nil},
		{"owner grants staff", owner1, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleStaff, VenueID: vid(1), Functions: staffFns}, nil},
		{"owner grants co-owner", owner1, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleOwner}, nil},
		{"manager grants staff on own venue", manager1, Grant{UserID: uid(7), OrganizationID: testdb.OrgA, Role: RoleStaff, VenueID: vid(1), Functions: staffFns}, nil},
		{"manager grants staff on another venue", manager1, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleStaff, VenueID: vid(2), Functions: staffFns}, ErrForbidden},
		{"manager grants manager", manager1, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleManager, VenueID: vid(1)}, ErrForbidden},
		{"manager grants owner", manager1, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleOwner}, ErrForbidden},
		{"staff grants staff", staff1, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleStaff, VenueID: vid(1), Functions: staffFns}, ErrForbidden},
		{"owner grants themselves a second role", owner1, Grant{UserID: uid(owner1), OrganizationID: testdb.OrgA, Role: RoleManager, VenueID: vid(1)}, ErrForbidden},
		{"manager grants themselves staff", manager1, Grant{UserID: uid(manager1), OrganizationID: testdb.OrgA, Role: RoleStaff, VenueID: vid(1), Functions: staffFns}, ErrForbidden},
		{"outsider owner grants in organization A", outsider, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleOwner}, ErrForbidden},
		{"unknown function", owner1, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleStaff, VenueID: vid(1), Functions: []string{"root.everything"}}, ErrInvalid},
		{"unknown role", owner1, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: "admin"}, ErrInvalid},
		{"venue of another organization", owner1, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleManager, VenueID: vid(3)}, ErrInvalid},
		{"manager without a venue", owner1, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleManager}, ErrInvalid},
		{"owner with a venue", owner1, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleOwner, VenueID: vid(1)}, ErrInvalid},
		{"manager with functions", owner1, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleManager, VenueID: vid(1), Functions: staffFns}, ErrInvalid},
		{"unknown user", owner1, Grant{UserID: "c3000000-0000-4000-8000-999999999999", OrganizationID: testdb.OrgA, Role: RoleOwner}, ErrInvalid},
		{"bad user id", owner1, Grant{UserID: "not-a-uuid", OrganizationID: testdb.OrgA, Role: RoleOwner}, ErrInvalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rowsBefore := h.count(t, `SELECT count(*) FROM memberships`)
			auditBefore := h.count(t, `SELECT count(*) FROM audit_events WHERE action = 'membership.grant'`)
			org := testdb.OrgA
			if c.actor == outsider {
				org = testdb.OrgB // the outsider's own tenant context; the grant still names organization A
			}
			_, err := h.grant(uid(c.actor), org, c.g)
			if !errors.Is(err, c.want) && !(c.want == nil && err == nil) {
				t.Fatalf("want %v, got %v", c.want, err)
			}
			wantDelta := 0
			if c.want == nil {
				wantDelta = 1
			}
			if got := h.count(t, `SELECT count(*) FROM memberships`) - rowsBefore; got != wantDelta {
				t.Fatalf("membership rows changed by %d, want %d (result %v)", got, wantDelta, err)
			}
			if got := h.count(t, `SELECT count(*) FROM audit_events WHERE action = 'membership.grant'`) - auditBefore; got != wantDelta {
				t.Fatalf("audit events changed by %d, want %d", got, wantDelta)
			}
		})
	}
}

// @T1-AC-004
func TestGrant_DuplicateActiveGrantRefused(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	g := Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleManager, VenueID: vid(2)}
	if _, err := h.grant(uid(owner1), testdb.OrgA, g); err != nil {
		t.Fatal(err)
	}
	if _, err := h.grant(uid(owner1), testdb.OrgA, g); !errors.Is(err, ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
}

// @T1-AC-077
func TestGrant_ExpiredActorCannotGrant(t *testing.T) {
	h := newHarness(t)
	past := t0.Add(-time.Minute)
	h.seed(t, uid(owner1), testdb.OrgA, RoleOwner, "", nil, nil)
	h.seed(t, uid(manager1), testdb.OrgA, RoleManager, vid(1), nil, &past)
	g := Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleStaff, VenueID: vid(1), Functions: []string{"checkin"}}
	if _, err := h.grant(uid(manager1), testdb.OrgA, g); !errors.Is(err, ErrForbidden) {
		t.Fatalf("an expired manager must not grant: %v", err)
	}
}

// @T1-AC-004
func TestGrant_WritesOneAuditEventWithTheFacts(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	id, err := h.grant(uid(manager1), testdb.OrgA, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleStaff, VenueID: vid(1), Functions: []string{"checkin"}})
	if err != nil {
		t.Fatal(err)
	}
	var actor, tgt, reason, role, venue string
	if err := h.env.Owner.QueryRow(context.Background(), `SELECT actor_id::text, target_id::text, reason, detail->>'role', detail->>'venue_id' FROM audit_events WHERE action = 'membership.grant'`).Scan(&actor, &tgt, &reason, &role, &venue); err != nil {
		t.Fatal(err)
	}
	if actor != uid(manager1) || tgt != id || reason != "test reason" || role != RoleStaff || venue != vid(1) {
		t.Fatalf("event facts: %s %s %s %s %s", actor, tgt, reason, role, venue)
	}
}

// @T1-AC-004
func TestGrant_RollsBackWithItsAuditEvent(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	ctx := context.Background()
	// make every audit insert fail, as a full disk or a broken trigger would
	if _, err := h.env.Owner.Exec(ctx, `
CREATE OR REPLACE FUNCTION public.zz_fail_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'audit write failed on purpose'; END $$;`); err != nil {
		t.Fatal(err)
	}
	if _, err := h.env.Owner.Exec(ctx, `CREATE TRIGGER zz_fail_audit BEFORE INSERT ON audit_events FOR EACH ROW EXECUTE FUNCTION public.zz_fail_audit()`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = h.env.Owner.Exec(ctx, `DROP TRIGGER IF EXISTS zz_fail_audit ON audit_events`)
		_, _ = h.env.Owner.Exec(ctx, `DROP FUNCTION IF EXISTS public.zz_fail_audit()`)
	}()
	_, err := h.grant(uid(owner1), testdb.OrgA, Grant{UserID: uid(target), OrganizationID: testdb.OrgA, Role: RoleOwner})
	if err == nil {
		t.Fatal("a grant whose audit write fails must fail")
	}
	if n := h.count(t, `SELECT count(*) FROM memberships WHERE user_id = $1`, uid(target)); n != 0 {
		t.Fatalf("the membership survived a failed audit: %d rows", n)
	}
}

// @T1-AC-004
func TestRevoke_AuthorityAndAudit(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	staffRow := h.seed(t, uid(target), testdb.OrgA, RoleStaff, vid(1), []string{"checkin"}, nil)
	otherStaff := h.seed(t, uid(7), testdb.OrgA, RoleStaff, vid(2), []string{"checkin"}, nil)
	managerRow := h.seed(t, uid(8), testdb.OrgA, RoleManager, vid(2), nil, nil)
	if err := h.revoke(uid(staff1), testdb.OrgA, staffRow); !errors.Is(err, ErrForbidden) {
		t.Fatalf("staff revoking: %v", err)
	}
	if err := h.revoke(uid(manager1), testdb.OrgA, otherStaff); !errors.Is(err, ErrForbidden) {
		t.Fatalf("manager revoking staff of another venue: %v", err)
	}
	if err := h.revoke(uid(manager1), testdb.OrgA, managerRow); !errors.Is(err, ErrForbidden) {
		t.Fatalf("manager revoking a manager: %v", err)
	}
	if err := h.revoke(uid(manager1), testdb.OrgA, staffRow); err != nil {
		t.Fatalf("manager revoking own venue's staff: %v", err)
	}
	if err := h.revoke(uid(owner1), testdb.OrgA, managerRow); err != nil {
		t.Fatalf("owner revoking a manager: %v", err)
	}
	if err := h.revoke(uid(owner1), testdb.OrgA, managerRow); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoking twice: %v", err)
	}
	if n := h.count(t, `SELECT count(*) FROM audit_events WHERE action = 'membership.revoke'`); n != 2 {
		t.Fatalf("two revoke events expected, got %d", n)
	}
	if n := h.count(t, `SELECT count(*) FROM memberships WHERE status = 'revoked' AND revoked_by IS NOT NULL AND revoked_at IS NOT NULL`); n != 2 {
		t.Fatalf("two revoked rows expected, got %d", n)
	}
}

// @T1-AC-003
func TestRevoke_CrossTenantIsNotFound(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	other := h.seed(t, uid(7), testdb.OrgB, RoleStaff, vid(3), []string{"checkin"}, nil)
	// an owner of A, acting in A's context, targets a membership of B
	if err := h.revoke(uid(owner1), testdb.OrgA, other); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if n := h.count(t, `SELECT count(*) FROM memberships WHERE id = $1 AND status = 'active'`, other); n != 1 {
		t.Fatal("the other tenant's membership was touched")
	}
	// a user who owns B but acts with a context that names only A must not revoke in B either
	if err := h.revoke(uid(outsider), testdb.OrgA, other); !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrForbidden) {
		t.Fatalf("a foreign context must not revoke: %v", err)
	}
	if n := h.count(t, `SELECT count(*) FROM memberships WHERE id = $1 AND status = 'active'`, other); n != 1 {
		t.Fatal("the other tenant's membership was touched through the own-rows rule")
	}
}

// @T1-AC-004
func TestRevoke_LastOwnerIsProtected(t *testing.T) {
	h := newHarness(t)
	o1 := h.seed(t, uid(owner1), testdb.OrgA, RoleOwner, "", nil, nil)
	o2 := h.seed(t, uid(owner2), testdb.OrgA, RoleOwner, "", nil, nil)
	if err := h.revoke(uid(owner1), testdb.OrgA, o2); err != nil {
		t.Fatal(err)
	}
	if err := h.revoke(uid(owner1), testdb.OrgA, o1); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("want ErrLastOwner, got %v", err)
	}
	// an expired owner does not count as active
	past := t0.Add(-time.Minute)
	h.seed(t, uid(7), testdb.OrgA, RoleOwner, "", nil, &past)
	if err := h.revoke(uid(owner1), testdb.OrgA, o1); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("an expired owner must not count: %v", err)
	}
}

// @T1-AC-004
// Two owners revoke each other at the same time. The organization must keep one.
func TestRevoke_TwoOwnersConcurrentlyLeavesOne(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	o1 := h.seed(t, uid(owner1), testdb.OrgA, RoleOwner, "", nil, nil)
	o2 := h.seed(t, uid(owner2), testdb.OrgA, RoleOwner, "", nil, nil)
	// hold both owner rows from outside so both requests reach the lock together, then release them at once
	gate, err := h.env.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gate.Exec(ctx, `SELECT 1 FROM memberships WHERE id IN ($1, $2) FOR UPDATE`, o1, o2); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i, c := range []struct {
		actor int
		row   string
	}{{owner1, o2}, {owner2, o1}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = h.revoke(uid(c.actor), testdb.OrgA, c.row)
		}()
	}
	time.Sleep(500 * time.Millisecond)
	if err := gate.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	ok := 0
	for _, err := range results {
		if err == nil {
			ok++
		} else if !errors.Is(err, ErrLastOwner) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || h.count(t, `SELECT count(*) FROM memberships WHERE organization_id = $1 AND role = 'owner' AND status = 'active'`, testdb.OrgA) != 1 {
		t.Fatalf("exactly one revoke may win and one owner must remain: ok=%d results=%v", ok, results)
	}
}
