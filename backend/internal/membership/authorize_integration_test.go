package membership

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/identity"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
)

func (h *harness) can(actor, org, venue, fn string, now time.Time) bool {
	var ok bool
	err := h.run(actor, org, func(tx pgx.Tx) (err error) {
		ok, err = Can(context.Background(), tx, actor, org, venue, fn, now)
		return
	})
	if err != nil {
		panic(err)
	}
	return ok
}

// @T1-AC-002
func TestCan_Matrix(t *testing.T) {
	h := newHarness(t)
	h.seed(t, uid(owner1), testdb.OrgA, RoleOwner, "", nil, nil)
	h.seed(t, uid(manager1), testdb.OrgA, RoleManager, vid(1), nil, nil)
	h.seed(t, uid(staff1), testdb.OrgA, RoleStaff, vid(1), []string{"bookings.view", "checkin"}, nil)
	h.seed(t, uid(outsider), testdb.OrgB, RoleOwner, "", nil, nil)
	for _, fn := range Functions() {
		for _, c := range []struct {
			name  string
			actor int
			venue string
			want  bool
		}{
			{"owner, venue 1", owner1, vid(1), true},
			{"owner, venue 2", owner1, vid(2), true},
			{"manager, own venue", manager1, vid(1), true},
			{"manager, other venue", manager1, vid(2), false},
			{"staff, own venue", staff1, vid(1), fn == "bookings.view" || fn == "checkin"},
			{"staff, other venue", staff1, vid(2), false},
			{"nobody", target, vid(1), false},
		} {
			if got := h.can(uid(c.actor), testdb.OrgA, c.venue, fn, t0); got != c.want {
				t.Errorf("%s / %s: got %v, want %v", c.name, fn, got, c.want)
			}
		}
	}
	// an owner of B is nobody in A, even when the context names A, and a venue of B is not a venue of A
	if h.can(uid(outsider), testdb.OrgA, vid(1), "bookings.view", t0) {
		t.Error("the owner of another organization was authorized")
	}
	if h.can(uid(owner1), testdb.OrgA, vid(3), "bookings.view", t0) {
		t.Error("an owner was authorized on a venue of another organization")
	}
	if h.can(uid(owner1), testdb.OrgA, vid(1), "root.everything", t0) {
		t.Error("an unknown function was authorized")
	}
	if !h.can(uid(owner1), testdb.OrgA, "", "finance.view", t0) {
		t.Error("an owner holds organization-wide functions")
	}
	if h.can(uid(manager1), testdb.OrgA, "", "finance.view", t0) {
		t.Error("a manager holds no organization-wide function")
	}
}

// @T1-AC-077
func TestCan_RevokedAndExpiredDenyOnTheNextCall(t *testing.T) {
	h := newHarness(t)
	h.seed(t, uid(owner1), testdb.OrgA, RoleOwner, "", nil, nil)
	soon := t0.Add(time.Hour)
	mid := h.seed(t, uid(manager1), testdb.OrgA, RoleManager, vid(1), nil, nil)
	h.seed(t, uid(staff1), testdb.OrgA, RoleStaff, vid(1), []string{"checkin"}, &soon)
	if !h.can(uid(manager1), testdb.OrgA, vid(1), "bookings.manage", t0) || !h.can(uid(staff1), testdb.OrgA, vid(1), "checkin", t0) {
		t.Fatal("both must be authorized before revocation and expiry")
	}
	if err := h.revoke(uid(owner1), testdb.OrgA, mid); err != nil {
		t.Fatal(err)
	}
	if h.can(uid(manager1), testdb.OrgA, vid(1), "bookings.manage", t0) {
		t.Fatal("a revoked manager must be denied on the next call")
	}
	if !h.can(uid(staff1), testdb.OrgA, vid(1), "checkin", soon.Add(-time.Second)) {
		t.Fatal("staff must still be authorized before the expiry")
	}
	if h.can(uid(staff1), testdb.OrgA, vid(1), "checkin", soon) {
		t.Fatal("expired staff must be denied")
	}
}

// @T1-AC-077
func TestCan_DisabledUserDenied(t *testing.T) {
	h := newHarness(t)
	h.seed(t, uid(owner1), testdb.OrgA, RoleOwner, "", nil, nil)
	if _, err := h.env.Owner.Exec(context.Background(), `UPDATE users SET status = 'disabled' WHERE id = $1`, uid(owner1)); err != nil {
		t.Fatal(err)
	}
	if h.can(uid(owner1), testdb.OrgA, vid(1), "bookings.view", t0) {
		t.Fatal("a disabled user must not be authorized")
	}
	orgs, err := activeOrgs(h, uid(owner1), t0)
	if err != nil || len(orgs) != 0 {
		t.Fatalf("a disabled user has no organizations: %v %v", orgs, err)
	}
}

func activeOrgs(h *harness, user string, now time.Time) ([]string, error) {
	var out []string
	err := h.env.App.WithTenantTx(context.Background(), database.TenantContext{UserID: user}, func(tx pgx.Tx) (err error) {
		out, err = ActiveOrganizations(context.Background(), tx, user, now)
		return
	})
	return out, err
}

// @T1-AC-002
func TestActiveOrganizations_OnlyActiveUnexpired(t *testing.T) {
	h := newHarness(t)
	past := t0.Add(-time.Minute)
	h.seed(t, uid(owner1), testdb.OrgA, RoleOwner, "", nil, nil)
	h.seed(t, uid(owner1), testdb.OrgB, RoleOwner, "", nil, &past) // expired in B
	h.seed(t, uid(manager1), testdb.OrgA, RoleManager, vid(1), nil, nil)
	h.seed(t, uid(manager1), testdb.OrgA, RoleStaff, vid(2), []string{"checkin"}, nil) // two rows in A: one organization
	got, err := activeOrgs(h, uid(owner1), t0)
	if err != nil || !reflect.DeepEqual(got, []string{testdb.OrgA}) {
		t.Fatalf("owner1: %v %v", got, err)
	}
	if got, _ := activeOrgs(h, uid(manager1), t0); !reflect.DeepEqual(got, []string{testdb.OrgA}) {
		t.Fatalf("manager1 must list A once: %v", got)
	}
	if got, _ := activeOrgs(h, uid(staff1), t0); len(got) != 0 {
		t.Fatalf("a user with no membership has no organization: %v", got)
	}
	// revocation removes it
	var id string
	_ = h.env.Owner.QueryRow(context.Background(), `SELECT id::text FROM memberships WHERE user_id = $1 AND role = 'owner'`, uid(owner1)).Scan(&id)
	if _, err := h.env.Owner.Exec(context.Background(), `UPDATE memberships SET status = 'revoked', revoked_at = now(), revoked_by = user_id WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if got, _ := activeOrgs(h, uid(owner1), t0); len(got) != 0 {
		t.Fatalf("a revoked membership must not count: %v", got)
	}
}

// @T1-AC-003
func TestTenantContextFor_WorksBeforeAnyOrganizationIsKnown(t *testing.T) {
	h := newHarness(t)
	h.seed(t, uid(owner1), testdb.OrgA, RoleOwner, "", nil, nil)
	h.seed(t, uid(owner1), testdb.OrgB, RoleOwner, "", nil, nil)
	h.seed(t, uid(outsider), testdb.OrgB, RoleOwner, "", nil, nil)
	tc, err := TenantContextFor(context.Background(), h.env.App, uid(owner1), t0)
	if err != nil || tc.UserID != uid(owner1) || !reflect.DeepEqual(tc.OrgIDs, []string{testdb.OrgA, testdb.OrgB}) {
		t.Fatalf("%+v %v", tc, err)
	}
}

// @T1-AC-003
func TestTenantContextFor_NoMembershipsMeansNoTenantAccess(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.seed(t, uid(outsider), testdb.OrgB, RoleOwner, "", nil, nil)
	tc, err := TenantContextFor(ctx, h.env.App, uid(staff1), t0)
	if err != nil || len(tc.OrgIDs) != 0 {
		t.Fatalf("%+v %v", tc, err)
	}
	var venues int
	if err := h.env.App.WithTenantTx(ctx, tc, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM venues`).Scan(&venues)
	}); err != nil || venues != 0 {
		t.Fatalf("a user with no organization must see no venue: %d %v", venues, err)
	}
}

// @T1-AC-002
// The whole chain: register and sign in through identity, authenticate, derive the tenant context from memberships,
// then read through row-level security.
func TestTenantContext_EndToEnd(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	cfg := identity.DefaultConfig()
	cfg.PBKDF2Iterations = 1000
	sink, err := identity.NewLocalSink("test")
	if err != nil {
		t.Fatal(err)
	}
	pw := strings.Join([]string{"correct", "horse", "battery"}, " ")
	if err := identity.StartRegistration(ctx, h.env.App, sink, cfg, t0, "manager@example.com", pw); err != nil {
		t.Fatal(err)
	}
	userID, err := identity.CompleteRegistration(ctx, h.env.App, cfg, t0, "manager@example.com", sink.LastCode("manager@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	defer h.env.Owner.Exec(ctx, `DELETE FROM memberships WHERE user_id = $1`, userID)
	h.seed(t, userID, testdb.OrgA, RoleManager, vid(1), nil, nil)
	creds, err := identity.SignIn(ctx, h.env.App, cfg, t0, "manager@example.com", pw, "s1", "d")
	if err != nil {
		t.Fatal(err)
	}
	p, err := identity.Authenticate(ctx, h.env.App, t0, creds.Access)
	if err != nil {
		t.Fatal(err)
	}
	tc, err := TenantContextFor(ctx, h.env.App, p.UserID, t0)
	if err != nil || !reflect.DeepEqual(tc.OrgIDs, []string{testdb.OrgA}) {
		t.Fatalf("%+v %v", tc, err)
	}
	var own, foreign int
	if err := h.env.App.WithTenantTx(ctx, tc, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM venues WHERE id = $1`, vid(1)).Scan(&own); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM venues WHERE id = $1`, vid(3)).Scan(&foreign)
	}); err != nil {
		t.Fatal(err)
	}
	if own != 1 || foreign != 0 {
		t.Fatalf("own venue %d, other organization's venue %d", own, foreign)
	}
	// and the authorization check works for the signed-in manager
	if err := h.env.App.WithTenantTx(ctx, tc, func(tx pgx.Tx) error {
		ok, err := Can(ctx, tx, p.UserID, testdb.OrgA, vid(1), "bookings.manage", t0)
		if err != nil || !ok {
			return errors.New("the signed-in manager must be authorized on their venue")
		}
		ok, err = Can(ctx, tx, p.UserID, testdb.OrgA, vid(2), "bookings.manage", t0)
		if err != nil || ok {
			return errors.New("the signed-in manager must not be authorized on another venue")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
