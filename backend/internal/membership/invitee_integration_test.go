package membership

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

// Slice 57: the invitee's side. The invited person (user `target`, verified email m5@example.com) is in no organization.

const (
	inviteeEmail = "m5@example.com"
	unverified   = 9 // typed the email m5-unverified only; verified a phone
)

func (h *harness) inviteeWorld(t *testing.T) {
	t.Helper()
	h.invWorld(t)
	if _, err := h.env.Owner.Exec(context.Background(), `INSERT INTO users (id, email_normalized, email_verified_at, phone_e164, phone_verified_at, password_hash)
VALUES ($1, 'unverified9@example.com', NULL, '+66822222222', now(), 'pbkdf2-sha256$1$a$b') ON CONFLICT DO NOTHING`, uid(unverified)); err != nil {
		t.Fatal(err)
	}
}

// asUser runs fn in a transaction of the user with no organization (what the route gives a person with none).
func (h *harness) asUser(user string, fn func(tx pgx.Tx) error) error {
	return h.env.App.WithTenantTx(context.Background(), database.TenantContext{UserID: user}, fn)
}

func (h *harness) myInvitations(user string, now time.Time) ([]MyInvitation, error) {
	var out []MyInvitation
	err := h.asUser(user, func(tx pgx.Tx) (err error) {
		out, err = ListMyInvitations(context.Background(), tx, user, now)
		return
	})
	return out, err
}

func (h *harness) accept(user, id string, now time.Time) (Accepted, error) {
	var out Accepted
	err := h.asUser(user, func(tx pgx.Tx) (err error) {
		out, err = AcceptInvitation(context.Background(), tx, user, id, now)
		return
	})
	return out, err
}

func TestMyInvitations_OnlyTheCallersOwnWithTheOrganizationName(t *testing.T) {
	h := newHarness(t)
	h.inviteeWorld(t)
	mine, _ := h.invite(uid(owner1), testdb.OrgA, staffIn(inviteeEmail, 1, "checkin"), t0)
	if _, err := h.invite(uid(owner1), testdb.OrgA, staffIn("someone.else@example.com", 1), t0); err != nil {
		t.Fatal(err)
	}
	got, err := h.myInvitations(uid(target), t0)
	if err != nil || len(got) != 1 || got[0].ID != mine.ID || got[0].OrganizationID != testdb.OrgA || got[0].OrganizationName == "" ||
		got[0].Role != RoleStaff || got[0].VenueID != vid(1) || !sameSet(got[0].Functions, []string{"checkin"}) {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := h.myInvitations(uid(outsider), t0); err != nil || len(got) != 0 {
		t.Fatalf("another user: %+v %v", got, err)
	}
	if got, err := h.myInvitations(uid(target), t0.Add(InvitationLifetime+time.Minute)); err != nil || len(got) != 0 {
		t.Fatalf("expired: %+v %v", got, err)
	}
}

func TestMyInvitations_AnUnverifiedEmailMatchesNothing(t *testing.T) {
	h := newHarness(t)
	h.inviteeWorld(t)
	if _, err := h.invite(uid(owner1), testdb.OrgA, staffIn("unverified9@example.com", 1), t0); err != nil {
		t.Fatal(err)
	}
	if got, err := h.myInvitations(uid(unverified), t0); err != nil || len(got) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	inv, _ := h.invitations(uid(owner1), testdb.OrgA, t0)
	if _, err := h.accept(uid(unverified), inv[0].ID, t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
}

func TestAcceptInvitation_CreatesExactlyTheOfferedMembership(t *testing.T) {
	h := newHarness(t)
	h.inviteeWorld(t)
	inv, _ := h.invite(uid(manager1), testdb.OrgA, staffIn(inviteeEmail, 1, "checkin", "bookings.view"), t0)
	acc, err := h.accept(uid(target), inv.ID, t0.Add(time.Hour))
	if err != nil || acc.MembershipID == "" || acc.OrganizationID != testdb.OrgA || acc.Role != RoleStaff || acc.VenueID != vid(1) {
		t.Fatalf("%+v %v", acc, err)
	}
	var role, venue, grantedBy, status string
	var fns []string
	var exp *time.Time
	if err := h.env.Owner.QueryRow(context.Background(), `SELECT role, COALESCE(venue_id::text, ''), functions, granted_by::text, status, expires_at FROM memberships WHERE id = $1`,
		acc.MembershipID).Scan(&role, &venue, &fns, &grantedBy, &status, &exp); err != nil {
		t.Fatal(err)
	}
	if role != RoleStaff || venue != vid(1) || !sameSet(fns, []string{"checkin", "bookings.view"}) || grantedBy != uid(manager1) || status != "active" || exp != nil {
		t.Fatalf("%s %s %v %s %s %v", role, venue, fns, grantedBy, status, exp)
	}
	if n := h.count(t, `SELECT count(*) FROM invitations WHERE id = $1 AND status = 'accepted'`, inv.ID); n != 1 {
		t.Fatalf("invitation not marked accepted")
	}
	// the new member now passes the same checks as any member
	if !h.can(uid(target), testdb.OrgA, vid(1), "checkin", t0.Add(2*time.Hour)) || h.can(uid(target), testdb.OrgA, vid(1), "finance.view", t0.Add(2*time.Hour)) {
		t.Fatal("the membership does not carry exactly the offered functions")
	}
	// the invitation is gone from the list, and a second accept is refused
	if got, _ := h.myInvitations(uid(target), t0.Add(time.Hour)); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	if _, err := h.accept(uid(target), inv.ID, t0.Add(time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second accept: %v", err)
	}
}

func TestAcceptInvitation_EveryRefusalIsNotFound(t *testing.T) {
	h := newHarness(t)
	h.inviteeWorld(t)
	inv, _ := h.invite(uid(owner1), testdb.OrgA, staffIn(inviteeEmail, 1), t0)
	for name, c := range map[string]struct {
		user int
		id   string
		now  time.Time
	}{
		"another user":        {outsider, inv.ID, t0},
		"expired":             {target, inv.ID, t0.Add(InvitationLifetime + time.Second)},
		"unknown id":          {target, "99999999-9999-4999-8999-999999999999", t0},
		"malformed id":        {target, "not-a-uuid", t0},
		"the inviter himself": {owner1, inv.ID, t0},
	} {
		if _, err := h.accept(uid(c.user), c.id, c.now); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := h.count(t, `SELECT count(*) FROM memberships WHERE user_id = $1`, uid(target)); n != 0 {
		t.Fatalf("a refused accept made %d memberships", n)
	}
	if n := h.count(t, `SELECT count(*) FROM invitations WHERE status <> 'pending'`); n != 0 {
		t.Fatalf("a refused accept changed the invitation")
	}
}

func TestAcceptInvitation_AnIdenticalMembershipIsReturnedNotDuplicated(t *testing.T) {
	h := newHarness(t)
	h.inviteeWorld(t)
	existing := h.seed(t, uid(target), testdb.OrgA, RoleStaff, vid(1), []string{"checkin"}, nil)
	inv, _ := h.invite(uid(owner1), testdb.OrgA, staffIn(inviteeEmail, 1, "checkin"), t0)
	acc, err := h.accept(uid(target), inv.ID, t0)
	if err != nil || acc.MembershipID != existing {
		t.Fatalf("%+v %v (existing %s)", acc, err, existing)
	}
	if n := h.count(t, `SELECT count(*) FROM memberships WHERE user_id = $1 AND status = 'active'`, uid(target)); n != 1 {
		t.Fatalf("%d active memberships", n)
	}
	if n := h.count(t, `SELECT count(*) FROM invitations WHERE id = $1 AND status = 'accepted'`, inv.ID); n != 1 {
		t.Fatal("invitation not marked accepted")
	}
}

func TestAcceptInvitation_ParallelAcceptsMakeOneMembership(t *testing.T) {
	h := newHarness(t)
	h.inviteeWorld(t)
	inv, _ := h.invite(uid(owner1), testdb.OrgA, InvitationInput{Email: inviteeEmail, Role: RoleOwner}, t0)
	var wg sync.WaitGroup
	errs := make([]error, 5)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = h.accept(uid(target), inv.ID, t0)
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, e := range errs {
		switch {
		case e == nil:
			ok++
		case !errors.Is(e, ErrNotFound):
			t.Fatal(e)
		}
	}
	if n := h.count(t, `SELECT count(*) FROM memberships WHERE user_id = $1`, uid(target)); ok != 1 || n != 1 {
		t.Fatalf("succeeded %d, memberships %d", ok, n)
	}
}

func TestAcceptInvitation_AuditRowHasNoEmailAndTheContextIsNotLeftWidened(t *testing.T) {
	h := newHarness(t)
	h.inviteeWorld(t)
	inv, _ := h.invite(uid(owner1), testdb.OrgA, staffIn(inviteeEmail, 1, "checkin"), t0)
	acc, err := h.accept(uid(target), inv.ID, t0)
	if err != nil {
		t.Fatal(err)
	}
	var detail, tgt, actor string
	if err := h.env.Owner.QueryRow(context.Background(), `SELECT detail::text, target_id::text, actor_id::text FROM audit_events WHERE organization_id = $1 AND action = 'invitation.accept'`,
		testdb.OrgA).Scan(&detail, &tgt, &actor); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(detail, "@") || tgt != inv.ID || actor != uid(target) || !strings.Contains(detail, acc.MembershipID) {
		t.Fatalf("%s %s %s", detail, tgt, actor)
	}
	// a later transaction of the same user starts from its own context again: no organization is visible without a membership row
	err = h.asUser(uid(outsider), func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM invitations`).Scan(&n); err != nil || n != 0 {
			t.Errorf("leaked %d invitations (%v)", n, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
