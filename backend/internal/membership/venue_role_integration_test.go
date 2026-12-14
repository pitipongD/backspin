package membership

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/testdb"
)

// Slice 30: the role checks behind venue setup (owner creates a venue; owner or that venue's manager manages it).

func (h *harness) venueRole(actor, org, venue string, now time.Time) (owner, manage bool) {
	err := h.run(actor, org, func(tx pgx.Tx) (err error) {
		if owner, err = IsOwner(context.Background(), tx, actor, org, now); err != nil {
			return err
		}
		manage, err = CanManageVenue(context.Background(), tx, actor, org, venue, now)
		return
	})
	if err != nil {
		panic(err)
	}
	return
}

func TestVenueRoles_OwnerAndManagerOnly(t *testing.T) {
	h := newHarness(t)
	allFns := Functions()
	h.seed(t, uid(owner1), testdb.OrgA, RoleOwner, "", nil, nil)
	h.seed(t, uid(manager1), testdb.OrgA, RoleManager, vid(1), nil, nil)
	h.seed(t, uid(staff1), testdb.OrgA, RoleStaff, vid(1), allFns, nil)
	h.seed(t, uid(outsider), testdb.OrgB, RoleOwner, "", nil, nil)
	for _, c := range []struct {
		name          string
		actor         int
		org, venue    string
		owner, manage bool
	}{
		{"owner, venue 1", owner1, testdb.OrgA, vid(1), true, true},
		{"owner, venue 2", owner1, testdb.OrgA, vid(2), true, true},
		{"manager, own venue", manager1, testdb.OrgA, vid(1), false, true},
		{"manager, other venue of the organization", manager1, testdb.OrgA, vid(2), false, false},
		{"staff holding every function", staff1, testdb.OrgA, vid(1), false, false},
		{"nobody", target, testdb.OrgA, vid(1), false, false},
		{"owner of another organization", outsider, testdb.OrgA, vid(1), false, false},
		{"owner, venue of another organization", owner1, testdb.OrgA, vid(3), true, false},
		{"owner, malformed venue", owner1, testdb.OrgA, "not-a-uuid", true, false},
		{"owner, empty venue", owner1, testdb.OrgA, "", true, false},
	} {
		owner, manage := h.venueRole(uid(c.actor), c.org, c.venue, t0)
		if owner != c.owner || manage != c.manage {
			t.Errorf("%s: owner %v manage %v, want %v %v", c.name, owner, manage, c.owner, c.manage)
		}
	}
}

func TestVenueRoles_RevokedExpiredAndDisabledDenyOnTheNextCall(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	soon := t0.Add(time.Hour)
	mid := h.seed(t, uid(manager1), testdb.OrgA, RoleManager, vid(1), nil, nil)
	h.seed(t, uid(owner1), testdb.OrgA, RoleOwner, "", nil, &soon)
	if _, m := h.venueRole(uid(manager1), testdb.OrgA, vid(1), t0); !m {
		t.Fatal("setup: the manager must pass")
	}
	if _, err := h.env.Owner.Exec(ctx, `UPDATE memberships SET status = 'revoked', revoked_at = now(), revoked_by = user_id WHERE id = $1`, mid); err != nil {
		t.Fatal(err)
	}
	if _, m := h.venueRole(uid(manager1), testdb.OrgA, vid(1), t0); m {
		t.Error("a revoked manager still passes")
	}
	if o, _ := h.venueRole(uid(owner1), testdb.OrgA, vid(1), t0); !o {
		t.Fatal("setup: the owner must pass before expiry")
	}
	if o, m := h.venueRole(uid(owner1), testdb.OrgA, vid(1), soon.Add(time.Minute)); o || m {
		t.Error("an expired owner still passes")
	}
	if _, err := h.env.Owner.Exec(ctx, `UPDATE users SET status = 'disabled' WHERE id = $1`, uid(owner1)); err != nil {
		t.Fatal(err)
	}
	if o, m := h.venueRole(uid(owner1), testdb.OrgA, vid(1), t0); o || m {
		t.Error("a disabled user still passes")
	}
}
