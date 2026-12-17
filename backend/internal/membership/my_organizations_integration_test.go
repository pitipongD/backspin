package membership

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/testdb"
)

// Slice 45: a person lists the organizations they belong to, with names and roles.

func (h *harness) mine(t *testing.T, user string) []MyOrganization {
	t.Helper()
	ctx := context.Background()
	tc, err := TenantContextFor(ctx, h.env.App, user, t0)
	if err != nil {
		t.Fatal(err)
	}
	var out []MyOrganization
	if err := h.env.App.WithTenantTx(ctx, tc, func(tx pgx.Tx) (err error) {
		out, err = MyOrganizations(ctx, tx, user, t0)
		return
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMyOrganizations_ListsNamesAndRolesOfActiveMemberships(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	got := h.mine(t, uid(owner1))
	want := []MyOrganization{{ID: testdb.OrgA, LegalName: "Club A Co", DisplayName: "Club A", Roles: []string{"owner"}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("owner: %+v", got)
	}
	if got := h.mine(t, uid(manager1)); len(got) != 1 || !reflect.DeepEqual(got[0].Roles, []string{"manager"}) {
		t.Fatalf("manager: %+v", got)
	}
}

func TestMyOrganizations_TwoRolesInOneOrganizationAppearOnceSorted(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	h.seed(t, uid(target), testdb.OrgA, RoleStaff, vid(1), []string{"bookings.view"}, nil)
	h.seed(t, uid(target), testdb.OrgA, RoleOwner, "", nil, nil)
	got := h.mine(t, uid(target))
	if len(got) != 1 || !reflect.DeepEqual(got[0].Roles, []string{"owner", "staff"}) {
		t.Fatalf("%+v", got)
	}
}

func TestMyOrganizations_RevokedAndExpiredAreAbsent(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	past := t0.Add(-time.Minute)
	h.seed(t, uid(target), testdb.OrgA, RoleStaff, vid(1), []string{"bookings.view"}, &past)
	if got := h.mine(t, uid(target)); len(got) != 0 {
		t.Fatalf("expired: %+v", got)
	}
	id := h.seed(t, uid(7), testdb.OrgA, RoleStaff, vid(1), []string{"bookings.view"}, nil)
	if err := h.run(uid(owner1), testdb.OrgA, func(tx pgx.Tx) error {
		return RevokeMembership(context.Background(), tx, uid(owner1), id, "test", t0)
	}); err != nil {
		t.Fatal(err)
	}
	if got := h.mine(t, uid(7)); len(got) != 0 {
		t.Fatalf("revoked: %+v", got)
	}
}

func TestMyOrganizations_NeverShowsAnotherUsersOrganization(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	got := h.mine(t, uid(outsider))
	if len(got) != 1 || got[0].ID != testdb.OrgB {
		t.Fatalf("%+v", got)
	}
}

func TestMyOrganizations_DisabledUserGetsAnEmptyList(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	if _, err := h.env.Owner.Exec(context.Background(), `UPDATE users SET status = 'disabled' WHERE id = $1`, uid(owner1)); err != nil {
		t.Fatal(err)
	}
	got := h.mine(t, uid(owner1))
	if got == nil || len(got) != 0 {
		t.Fatalf("%#v", got)
	}
}

func TestMyOrganizations_OrderedByDisplayNameAndCapped(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	h.seed(t, uid(owner1), testdb.OrgB, RoleStaff, vid(3), []string{"bookings.view"}, nil)
	got := h.mine(t, uid(owner1))
	if len(got) != 2 || got[0].ID != testdb.OrgA || got[1].ID != testdb.OrgB {
		t.Fatalf("%+v", got)
	}
	if MyOrganizationsLimit != 100 {
		t.Fatalf("limit %d", MyOrganizationsLimit)
	}
}

// An expired role in an organization where the person also holds a live one is not listed (the organization itself
// is visible, so only the membership rule can hide the expired role).
func TestMyOrganizations_ExpiredRoleIsAbsentWhereALiveOneRemains(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	past := t0.Add(-time.Minute)
	h.seed(t, uid(target), testdb.OrgA, RoleStaff, vid(1), []string{"bookings.view"}, &past)
	h.seed(t, uid(target), testdb.OrgA, RoleManager, vid(1), nil, nil)
	got := h.mine(t, uid(target))
	if len(got) != 1 || !reflect.DeepEqual(got[0].Roles, []string{"manager"}) {
		t.Fatalf("%+v", got)
	}
}
