package membership

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/testdb"
)

// Slice 56: invitations, the sending side (T1-REQ-002). An invitation grants nothing; it records who was asked.

const (
	managerOther = 7 // manager of venue 2 in org A
	staffManage  = 8 // staff of venue 1 holding staff.manage
)

func (h *harness) invWorld(t *testing.T) {
	t.Helper()
	h.world(t)
	h.seed(t, uid(managerOther), testdb.OrgA, RoleManager, vid(2), nil, nil)
	h.seed(t, uid(staffManage), testdb.OrgA, RoleStaff, vid(1), []string{"staff.manage", "bookings.view"}, nil)
}

func (h *harness) invite(actor, org string, in InvitationInput, now time.Time) (Invitation, error) {
	var out Invitation
	err := h.run(actor, org, func(tx pgx.Tx) (err error) {
		out, err = CreateInvitation(context.Background(), tx, actor, org, in, now)
		return
	})
	return out, err
}

func (h *harness) invitations(actor, org string, now time.Time) ([]Invitation, error) {
	var out []Invitation
	err := h.run(actor, org, func(tx pgx.Tx) (err error) {
		out, err = ListInvitations(context.Background(), tx, actor, org, now)
		return
	})
	return out, err
}

func staffIn(email string, venue int, fns ...string) InvitationInput {
	return InvitationInput{Email: email, Role: RoleStaff, VenueID: vid(venue), Functions: fns}
}

func TestCreateInvitation_OwnerMayInviteAnyRole(t *testing.T) {
	h := newHarness(t)
	h.invWorld(t)
	for _, in := range []InvitationInput{
		{Email: "New.Owner@Example.com ", Role: RoleOwner},
		{Email: "mgr@example.com", Role: RoleManager, VenueID: vid(2)},
		staffIn("staff@example.com", 1, "bookings.view", "checkin"),
	} {
		inv, err := h.invite(uid(owner1), testdb.OrgA, in, t0)
		if err != nil {
			t.Fatalf("%v: %v", in, err)
		}
		if inv.ID == "" || inv.Status != "pending" || inv.Role != in.Role || !inv.ExpiresAt.Equal(t0.Add(InvitationLifetime)) {
			t.Fatalf("%+v", inv)
		}
		if inv.Email != strings.ToLower(strings.TrimSpace(in.Email)) {
			t.Fatalf("email not normalized: %q", inv.Email)
		}
	}
	if n := h.count(t, `SELECT count(*) FROM invitations WHERE organization_id = $1`, testdb.OrgA); n != 3 {
		t.Fatalf("rows %d", n)
	}
}

func TestCreateInvitation_ManagerOnlyStaffOnOwnVenue(t *testing.T) {
	h := newHarness(t)
	h.invWorld(t)
	if _, err := h.invite(uid(manager1), testdb.OrgA, staffIn("a@example.com", 1, "checkin"), t0); err != nil {
		t.Fatalf("own venue staff: %v", err)
	}
	for name, in := range map[string]InvitationInput{
		"other venue": staffIn("b@example.com", 2, "checkin"),
		"a manager":   {Email: "c@example.com", Role: RoleManager, VenueID: vid(1)},
		"an owner":    {Email: "d@example.com", Role: RoleOwner},
	} {
		if _, err := h.invite(uid(manager1), testdb.OrgA, in, t0); !errors.Is(err, ErrForbidden) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestCreateInvitation_StaffManageHolderInvitesOnlyWithinTheirReach(t *testing.T) {
	// staffManage holds staff.manage and bookings.view on venue 1.
	h := newHarness(t)
	h.invWorld(t)
	if _, err := h.invite(uid(staffManage), testdb.OrgA, staffIn("a@example.com", 1, "bookings.view"), t0); err != nil {
		t.Fatalf("a function they hold: %v", err)
	}
	if _, err := h.invite(uid(staffManage), testdb.OrgA, staffIn("a2@example.com", 1), t0); err != nil {
		t.Fatalf("no functions: %v", err)
	}
	for name, in := range map[string]InvitationInput{
		"a function they do not hold": staffIn("b@example.com", 1, "checkin"),
		"staff.manage itself":         staffIn("c@example.com", 1, "staff.manage"),
		"another venue":               staffIn("d@example.com", 2, "bookings.view"),
		"a manager":                   {Email: "e@example.com", Role: RoleManager, VenueID: vid(1)},
		"an owner":                    {Email: "f@example.com", Role: RoleOwner},
	} {
		if _, err := h.invite(uid(staffManage), testdb.OrgA, in, t0); !errors.Is(err, ErrForbidden) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// staff without staff.manage invite nobody
	if _, err := h.invite(uid(staff1), testdb.OrgA, staffIn("g@example.com", 1, "bookings.view"), t0); !errors.Is(err, ErrForbidden) {
		t.Fatalf("staff without the right: %v", err)
	}
}

func TestCreateInvitation_NonMemberIsNotFound(t *testing.T) {
	h := newHarness(t)
	h.invWorld(t)
	if _, err := h.invite(uid(outsider), testdb.OrgA, staffIn("a@example.com", 1), t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outsider: %v", err)
	}
	if _, err := h.invite(uid(owner1), "00000000-0000-4000-8000-000000000001", staffIn("a@example.com", 1), t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown organization: %v", err)
	}
	// a malformed actor id never reaches the database (the transaction itself is a valid one)
	err := h.run(uid(owner1), testdb.OrgA, func(tx pgx.Tx) error {
		_, err := CreateInvitation(context.Background(), tx, "not-a-uuid", testdb.OrgA, staffIn("a@example.com", 1), t0)
		return err
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("bad actor: %v", err)
	}
}

func TestCreateInvitation_InvalidInputs(t *testing.T) {
	h := newHarness(t)
	h.invWorld(t)
	long := strings.Repeat("a", 250) + "@example.com"
	for name, in := range map[string]InvitationInput{
		"blank email":           staffIn("  ", 1),
		"no at sign":            staffIn("nobody", 1),
		"phone number":          staffIn("0812345678", 1),
		"overlong email":        staffIn(long, 1),
		"unknown role":          {Email: "a@example.com", Role: "root", VenueID: vid(1)},
		"owner with a venue":    {Email: "a@example.com", Role: RoleOwner, VenueID: vid(1)},
		"manager without venue": {Email: "a@example.com", Role: RoleManager},
		"manager with function": {Email: "a@example.com", Role: RoleManager, VenueID: vid(1), Functions: []string{"checkin"}},
		"staff without venue":   {Email: "a@example.com", Role: RoleStaff},
		"venue of another org":  staffIn("a@example.com", 3),
		"venue not a uuid":      {Email: "a@example.com", Role: RoleStaff, VenueID: "x"},
		"unknown function":      staffIn("a@example.com", 1, "root.everything"),
	} {
		if _, err := h.invite(uid(owner1), testdb.OrgA, in, t0); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if n := h.count(t, `SELECT count(*) FROM invitations`); n != 0 {
		t.Fatalf("rows %d", n)
	}
}

func TestCreateInvitation_RepeatReturnsSameRow(t *testing.T) {
	h := newHarness(t)
	h.invWorld(t)
	first, err := h.invite(uid(owner1), testdb.OrgA, staffIn("a@example.com", 1, "checkin", "bookings.view"), t0)
	if err != nil {
		t.Fatal(err)
	}
	// same invitation, spelled differently and with the functions in another order, by another inviter
	again, err := h.invite(uid(manager1), testdb.OrgA, staffIn(" A@Example.com", 1, "bookings.view", "checkin"), t0.Add(time.Hour))
	if err != nil || again.ID != first.ID || !again.ExpiresAt.Equal(first.ExpiresAt) {
		t.Fatalf("%+v %v", again, err)
	}
	if n := h.count(t, `SELECT count(*) FROM invitations`); n != 1 {
		t.Fatalf("rows %d", n)
	}
	if n := h.count(t, `SELECT count(*) FROM audit_events WHERE organization_id = $1 AND action = 'invitation.create'`, testdb.OrgA); n != 1 {
		t.Fatalf("a repeat must not write a second audit event: %d", n)
	}
}

func TestCreateInvitation_DifferentFunctionsMakesNewRow(t *testing.T) {
	h := newHarness(t)
	h.invWorld(t)
	a, _ := h.invite(uid(owner1), testdb.OrgA, staffIn("a@example.com", 1, "checkin"), t0)
	b, err := h.invite(uid(owner1), testdb.OrgA, staffIn("a@example.com", 1, "checkin", "bookings.view"), t0)
	if err != nil || b.ID == a.ID {
		t.Fatalf("%+v %v", b, err)
	}
}

func TestCreateInvitation_ExpiredIsIgnored(t *testing.T) {
	h := newHarness(t)
	h.invWorld(t)
	old, _ := h.invite(uid(owner1), testdb.OrgA, staffIn("a@example.com", 1), t0)
	later := t0.Add(InvitationLifetime + time.Minute)
	fresh, err := h.invite(uid(owner1), testdb.OrgA, staffIn("a@example.com", 1), later)
	if err != nil || fresh.ID == old.ID || !fresh.ExpiresAt.Equal(later.Add(InvitationLifetime)) {
		t.Fatalf("%+v %v", fresh, err)
	}
}

func (h *harness) fillPending(t *testing.T, n int, expires time.Time) {
	t.Helper()
	for i := 0; i < n; i++ {
		if _, err := h.env.Owner.Exec(context.Background(), `INSERT INTO invitations (organization_id, email_normalized, role, invited_by, created_at, expires_at)
VALUES ($1, $2, 'owner', $3, $4, $5)`, testdb.OrgA, fmt.Sprintf("fill%d@example.com", i), uid(owner1), t0.Add(-time.Hour), expires); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCreateInvitation_CapCountsOnlyUnexpiredPending(t *testing.T) {
	h := newHarness(t)
	h.invWorld(t)
	h.fillPending(t, MaxPendingInvitations, t0.Add(time.Hour))
	if _, err := h.invite(uid(owner1), testdb.OrgA, staffIn("a@example.com", 1), t0); !errors.Is(err, ErrTooManyInvitations) {
		t.Fatalf("at the cap: %v", err)
	}
	// a repeat of an existing pending invitation is not a new one and is answered even at the cap
	if _, err := h.env.Owner.Exec(context.Background(), `UPDATE invitations SET email_normalized = 'a@example.com', role = 'staff',
 venue_id = $1 WHERE id = (SELECT id FROM invitations LIMIT 1)`, vid(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := h.invite(uid(owner1), testdb.OrgA, staffIn("a@example.com", 1), t0); err != nil {
		t.Fatalf("repeat at the cap: %v", err)
	}
	// once they have expired, they no longer count
	if _, err := h.invite(uid(owner1), testdb.OrgA, staffIn("b@example.com", 1), t0.Add(2*time.Hour)); err != nil {
		t.Fatalf("after expiry: %v", err)
	}
}

func TestCreateInvitation_ParallelIdenticalMakeOne(t *testing.T) {
	h := newHarness(t)
	h.invWorld(t)
	var wg sync.WaitGroup
	ids := make([]string, 6)
	for i := range ids {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			inv, err := h.invite(uid(owner1), testdb.OrgA, staffIn("a@example.com", 1, "checkin"), t0)
			if err != nil {
				t.Error(err)
				return
			}
			ids[i] = inv.ID
		}(i)
	}
	wg.Wait()
	if n := h.count(t, `SELECT count(*) FROM invitations`); n != 1 {
		t.Fatalf("rows %d", n)
	}
	for _, id := range ids {
		if id != ids[0] {
			t.Fatalf("different answers %v", ids)
		}
	}
}

func TestCreateInvitation_ParallelAtCapNeverExceeds(t *testing.T) {
	h := newHarness(t)
	h.invWorld(t)
	h.fillPending(t, MaxPendingInvitations-1, t0.Add(time.Hour))
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = h.invite(uid(owner1), testdb.OrgA, staffIn(fmt.Sprintf("p%d@example.com", i), 1), t0)
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, e := range errs {
		switch {
		case e == nil:
			ok++
		case !errors.Is(e, ErrTooManyInvitations):
			t.Fatal(e)
		}
	}
	if n := h.count(t, `SELECT count(*) FROM invitations WHERE organization_id = $1`, testdb.OrgA); ok != 1 || n != MaxPendingInvitations {
		t.Fatalf("succeeded %d, rows %d", ok, n)
	}
}

func TestCreateInvitation_AuditRowHasNoEmail(t *testing.T) {
	h := newHarness(t)
	h.invWorld(t)
	inv, err := h.invite(uid(owner1), testdb.OrgA, staffIn("secret.person@example.com", 1, "checkin"), t0)
	if err != nil {
		t.Fatal(err)
	}
	var detail, target, actor string
	if err := h.env.Owner.QueryRow(context.Background(), `SELECT detail::text, target_id::text, actor_id::text FROM audit_events
WHERE organization_id = $1 AND action = 'invitation.create'`, testdb.OrgA).Scan(&detail, &target, &actor); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(detail), "secret") || strings.Contains(detail, "@") {
		t.Fatalf("audit detail holds the email: %s", detail)
	}
	if target != inv.ID || actor != uid(owner1) || !strings.Contains(detail, "checkin") || !strings.Contains(detail, vid(1)) {
		t.Fatalf("%s %s %s", detail, target, actor)
	}
}

func TestListInvitations_ScopeAndExpiry(t *testing.T) {
	h := newHarness(t)
	h.invWorld(t)
	a, _ := h.invite(uid(owner1), testdb.OrgA, staffIn("a@example.com", 1), t0)
	b, _ := h.invite(uid(owner1), testdb.OrgA, staffIn("b@example.com", 2), t0)
	o, _ := h.invite(uid(owner1), testdb.OrgA, InvitationInput{Email: "o@example.com", Role: RoleOwner}, t0)
	ids := func(l []Invitation) []string {
		out := []string{}
		for _, i := range l {
			out = append(out, i.ID)
		}
		return out
	}
	for name, c := range map[string]struct {
		actor int
		want  []string
	}{
		"owner sees all":                    {owner1, []string{a.ID, b.ID, o.ID}},
		"manager of venue 1 sees venue 1":   {manager1, []string{a.ID}},
		"manager of venue 2 sees venue 2":   {managerOther, []string{b.ID}},
		"staff.manage staff sees its venue": {staffManage, []string{a.ID}},
	} {
		got, err := h.invitations(uid(c.actor), testdb.OrgA, t0)
		if err != nil || !sameSet(ids(got), c.want) {
			t.Fatalf("%s: %v %v", name, ids(got), err)
		}
	}
	if _, err := h.invitations(uid(staff1), testdb.OrgA, t0); !errors.Is(err, ErrForbidden) {
		t.Fatalf("staff without the right: %v", err)
	}
	if _, err := h.invitations(uid(outsider), testdb.OrgA, t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outsider: %v", err)
	}
	got, err := h.invitations(uid(owner1), testdb.OrgA, t0.Add(InvitationLifetime+time.Minute))
	if err != nil || len(got) != 0 {
		t.Fatalf("expired rows must not be listed: %v %v", got, err)
	}
	if got, _ := h.invitations(uid(owner1), testdb.OrgA, t0); got[0].Email == "" || got[0].CreatedAt.IsZero() {
		t.Fatalf("%+v", got[0])
	}
}
