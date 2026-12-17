package membership

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
)

// Slice 44: a signed-in user creates an organization and becomes its first and only owner.

func (h *harness) create(t *testing.T, user, legal, display string, max int) (Created, error) {
	t.Helper()
	var c Created
	err := h.env.App.WithTenantTx(context.Background(), database.TenantContext{UserID: user}, func(tx pgx.Tx) (err error) {
		c, err = CreateOrganization(context.Background(), tx, user, legal, display, max, t0)
		return
	})
	if err == nil {
		h.env.ForgetOrganization(t, c.OrganizationID)
	}
	return c, err
}

func (h *harness) countRows(t *testing.T, sql string, args ...any) (n int) {
	t.Helper()
	if err := h.env.Owner.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func TestCreateOrganization_MakesTheOrganizationTheOnlyOwnerAndTwoAuditEvents(t *testing.T) {
	h := newHarness(t)
	c, err := h.create(t, uid(1), "  Club One Co ", " Club One ", 5)
	if err != nil || c.OrganizationID == "" || c.MembershipID == "" {
		t.Fatalf("%+v %v", c, err)
	}
	if n := h.countRows(t, `SELECT count(*) FROM organizations WHERE id = $1 AND legal_name = 'Club One Co' AND display_name = 'Club One'`, c.OrganizationID); n != 1 {
		t.Fatalf("organization rows: %d", n)
	}
	if n := h.countRows(t, `SELECT count(*) FROM memberships WHERE organization_id = $1`, c.OrganizationID); n != 1 {
		t.Fatalf("%d memberships, want 1", n)
	}
	if n := h.countRows(t, `SELECT count(*) FROM memberships WHERE id = $1 AND user_id = $2 AND role = 'owner' AND status = 'active' AND venue_id IS NULL`, c.MembershipID, uid(1)); n != 1 {
		t.Fatalf("the user is not the active owner")
	}
	for _, action := range []string{"organization.create", "membership.grant"} {
		if n := h.countRows(t, `SELECT count(*) FROM audit_events WHERE organization_id = $1 AND action = $2 AND actor_id = $3`, c.OrganizationID, action, uid(1)); n != 1 {
			t.Errorf("%s events by the user: %d, want 1", action, n)
		}
	}
	if n := h.countRows(t, `SELECT count(*) FROM audit_events WHERE organization_id = $1 AND action = 'organization.create' AND target_id = $1`, c.OrganizationID); n != 1 {
		t.Errorf("the organization.create event does not point at the organization")
	}
}

func TestCreateOrganization_BlankNamesAreInvalidAndWriteNothing(t *testing.T) {
	h := newHarness(t)
	before := h.countRows(t, `SELECT count(*) FROM organizations`)
	for name, in := range map[string][2]string{"blank legal": {"   ", "x"}, "blank display": {"x", ""}, "long legal": {string(make([]byte, 201)), "x"}} {
		if _, err := h.create(t, uid(1), in[0], in[1], 5); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if after := h.countRows(t, `SELECT count(*) FROM organizations`); after != before {
		t.Fatalf("organizations %d -> %d", before, after)
	}
}

func TestCreateOrganization_OverTheLimitIsErrTooManyOrganizations(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 2; i++ {
		if _, err := h.create(t, uid(1), "Co", "Co", 2); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	before := h.countRows(t, `SELECT count(*) FROM organizations`)
	if _, err := h.create(t, uid(1), "Co", "Co", 2); !errors.Is(err, ErrTooManyOrganizations) {
		t.Fatalf("third: %v", err)
	}
	if _, err := h.create(t, uid(2), "Co", "Co", 2); err != nil {
		t.Fatalf("another user: %v", err)
	}
	if after := h.countRows(t, `SELECT count(*) FROM organizations`); after != before+1 {
		t.Fatalf("organizations %d -> %d", before, after)
	}
}

func TestCreateOrganization_UnknownUserIsInvalid(t *testing.T) {
	h := newHarness(t)
	if _, err := h.create(t, uid(99), "Co", "Co", 5); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown user: %v", err)
	}
}

// If anything after the function fails, the transaction rolls back: no organization, no membership.
func TestCreateOrganization_AFailureAfterTheFunctionLeavesNothing(t *testing.T) {
	h := newHarness(t)
	before := h.countRows(t, `SELECT count(*) FROM organizations`)
	boom := errors.New("boom")
	err := h.env.App.WithTenantTx(context.Background(), database.TenantContext{UserID: uid(1)}, func(tx pgx.Tx) error {
		if _, err := CreateOrganization(context.Background(), tx, uid(1), "Co", "Co", 5, t0); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("%v", err)
	}
	if after := h.countRows(t, `SELECT count(*) FROM organizations`); after != before {
		t.Fatalf("organizations %d -> %d", before, after)
	}
	if n := h.countRows(t, `SELECT count(*) FROM memberships WHERE user_id = $1`, uid(1)); n != 0 {
		t.Fatalf("%d memberships left", n)
	}
}

// The transaction's organization context is widened to the new organization and no further.
func TestCreateOrganization_WidensTheContextToTheNewOrganizationOnly(t *testing.T) {
	h := newHarness(t)
	h.world(t)
	var sawNew, sawOther int
	var created Created
	err := h.env.App.WithTenantTx(context.Background(), database.TenantContext{UserID: uid(1), OrgIDs: []string{"11111111-1111-1111-1111-111111111111"}}, func(tx pgx.Tx) (err error) {
		created, err = CreateOrganization(context.Background(), tx, uid(1), "Co", "Co", 5, t0)
		if err != nil {
			return err
		}
		if err = tx.QueryRow(context.Background(), `SELECT count(*) FROM organizations WHERE id = $1`, created.OrganizationID).Scan(&sawNew); err != nil {
			return err
		}
		return tx.QueryRow(context.Background(), `SELECT count(*) FROM organizations WHERE id = '22222222-2222-2222-2222-222222222222'`).Scan(&sawOther)
	})
	if err != nil {
		t.Fatal(err)
	}
	h.env.ForgetOrganization(t, created.OrganizationID)
	if sawNew != 1 || sawOther != 0 {
		t.Fatalf("new %d, other %d", sawNew, sawOther)
	}
}
