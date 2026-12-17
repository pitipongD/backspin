package membership

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/testdb"
)

// Slice 46: who may see which memberships of an organization.

func (h *harness) members(t *testing.T, actor, org string) ([]Member, error) {
	t.Helper()
	var out []Member
	err := h.run(actor, org, func(tx pgx.Tx) (err error) {
		out, err = ListMembers(context.Background(), tx, actor, org, t0)
		return
	})
	return out, err
}

func memberUsers(ms []Member) []string {
	out := []string{}
	for _, m := range ms {
		out = append(out, m.UserID)
	}
	return out
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, x := range a {
		seen[x]++
	}
	for _, x := range b {
		seen[x]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}

func TestListMembers_OwnerSeesEveryMembershipOrderedWithEmail(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	got, err := h.members(t, uid(owner1), testdb.OrgA)
	if err != nil {
		t.Fatal(err)
	}
	if !sameSet(memberUsers(got), []string{uid(owner1), uid(owner2), uid(manager1), uid(staff1)}) {
		t.Fatalf("%v", memberUsers(got))
	}
	roles := []string{}
	for _, m := range got {
		roles = append(roles, m.Role)
	}
	if !reflect.DeepEqual(roles, []string{"owner", "owner", "manager", "staff"}) {
		t.Fatalf("order %v", roles)
	}
	if got[0].Email != "m1@example.com" || got[0].VenueID != "" || got[3].VenueID != vid(1) || !reflect.DeepEqual(got[3].Functions, []string{"bookings.view"}) {
		t.Fatalf("%+v", got)
	}
}

func TestListMembers_ManagerSeesOnlyOwnVenueStaffNotOwners(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	h.seed(t, uid(7), testdb.OrgA, RoleStaff, vid(2), []string{"bookings.view"}, nil)
	got, err := h.members(t, uid(manager1), testdb.OrgA)
	if err != nil {
		t.Fatal(err)
	}
	if !sameSet(memberUsers(got), []string{uid(manager1), uid(staff1)}) {
		t.Fatalf("%v", memberUsers(got))
	}
}

func TestListMembers_StaffWithStaffManageSeesOwnVenueOnly(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	h.seed(t, uid(7), testdb.OrgA, RoleStaff, vid(1), []string{"staff.manage"}, nil)
	h.seed(t, uid(8), testdb.OrgA, RoleStaff, vid(2), []string{"bookings.view"}, nil)
	got, err := h.members(t, uid(7), testdb.OrgA)
	if err != nil {
		t.Fatal(err)
	}
	if !sameSet(memberUsers(got), []string{uid(manager1), uid(staff1), uid(7)}) {
		t.Fatalf("%v", memberUsers(got))
	}
}

func TestListMembers_StaffWithoutTheFunctionIsForbidden(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	if _, err := h.members(t, uid(staff1), testdb.OrgA); !errors.Is(err, ErrForbidden) {
		t.Fatalf("%v", err)
	}
}

func TestListMembers_NonMemberIsNotFound(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	if _, err := h.members(t, uid(outsider), testdb.OrgA); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outsider: %v", err)
	}
	if _, err := h.members(t, uid(owner1), "99999999-9999-4999-8999-999999999999"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown organization: %v", err)
	}
}

func TestListMembers_ManagerAndStaffOnDifferentVenuesSeesEachWhereItQualifies(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	h.seed(t, uid(7), testdb.OrgA, RoleManager, vid(1), nil, nil)
	h.seed(t, uid(7), testdb.OrgA, RoleStaff, vid(2), []string{"bookings.view"}, nil)
	h.seed(t, uid(8), testdb.OrgA, RoleStaff, vid(2), []string{"bookings.view"}, nil)
	got, err := h.members(t, uid(7), testdb.OrgA)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range got {
		if m.VenueID != vid(1) {
			t.Fatalf("saw a row outside the venue it manages: %+v", m)
		}
	}
	if !sameSet(memberUsers(got), []string{uid(manager1), uid(staff1), uid(7)}) {
		t.Fatalf("%v", memberUsers(got))
	}
}

func TestListMembers_RevokedExpiredAndDisabledAreAbsent(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	past := t0.Add(-time.Minute)
	h.seed(t, uid(5), testdb.OrgA, RoleStaff, vid(1), []string{"bookings.view"}, &past)
	revoked := h.seed(t, uid(7), testdb.OrgA, RoleStaff, vid(1), []string{"bookings.view"}, nil)
	if err := h.run(uid(owner1), testdb.OrgA, func(tx pgx.Tx) error {
		return RevokeMembership(context.Background(), tx, uid(owner1), revoked, "test", t0)
	}); err != nil {
		t.Fatal(err)
	}
	h.seed(t, uid(8), testdb.OrgA, RoleStaff, vid(1), []string{"bookings.view"}, nil)
	if _, err := h.env.Owner.Exec(context.Background(), `UPDATE users SET status = 'disabled' WHERE id = $1`, uid(8)); err != nil {
		t.Fatal(err)
	}
	got, err := h.members(t, uid(owner1), testdb.OrgA)
	if err != nil {
		t.Fatal(err)
	}
	if !sameSet(memberUsers(got), []string{uid(owner1), uid(owner2), uid(manager1), uid(staff1)}) {
		t.Fatalf("%v", memberUsers(got))
	}
}

func TestListMembers_CapConstant(t *testing.T) {
	if MembersLimit != 200 {
		t.Fatalf("%d", MembersLimit)
	}
}
