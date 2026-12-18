package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"backspin/backend/internal/platform/testdb"
)

// Slice 57: the invitee's side. The invited person has a verified account and no membership.

const meInvitationsPath = "/api/v1/me/invitations"

type myInvitationOut struct {
	ID           string `json:"id"`
	Organization struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
	} `json:"organization"`
	Role      string   `json:"role"`
	VenueID   string   `json:"venue_id"`
	Functions []string `json:"functions"`
	ExpiresAt string   `json:"expires_at"`
}

type inviteeWorld struct {
	*invWorld
	inviteeTok, otherTok string
}

func newInviteeWorld(t *testing.T) *inviteeWorld {
	t.Helper()
	w := &inviteeWorld{invWorld: newInvWorld(t)}
	w.h.user(t, "invitee@example.com")
	w.h.user(t, "bystander@example.com")
	w.inviteeTok = w.h.signIn(t, "invitee@example.com").Access
	w.otherTok = w.h.signIn(t, "bystander@example.com").Access
	return w
}

func (w *inviteeWorld) mine(t *testing.T, tok string) (int, []myInvitationOut) {
	t.Helper()
	resp, body := do(t, w.h.app, http.MethodGet, meInvitationsPath, bearer(tok))
	var out struct {
		Invitations []myInvitationOut `json:"invitations"`
	}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatalf("%s %v", body, err)
		}
	}
	return resp.StatusCode, out.Invitations
}

func (w *inviteeWorld) accept(t *testing.T, tok, id, key string) keyed {
	t.Helper()
	return sendKeyed(t, w.h, meInvitationsPath+"/"+id+"/accept", "", tok, key)
}

func (w *inviteeWorld) inviteStaff(t *testing.T, email string) invitationOut {
	t.Helper()
	k := w.invite(t, w.ownerTok, testdb.OrgA, w.staffBody(email))
	var out invitationOut
	if k.Code != http.StatusCreated || json.Unmarshal(k.Body, &out) != nil {
		t.Fatalf("%+v", k)
	}
	return out
}

func TestInviteeRoutes_FullFlowFromInvitationToMembership(t *testing.T) {
	w := newInviteeWorld(t)
	inv := w.inviteStaff(t, " Invitee@Example.com ")
	code, list := w.mine(t, w.inviteeTok)
	if code != http.StatusOK || len(list) != 1 || list[0].ID != inv.ID || list[0].Organization.ID != testdb.OrgA || list[0].Organization.DisplayName == "" ||
		list[0].Role != "staff" || list[0].VenueID != w.venue1 || len(list[0].Functions) != 1 {
		t.Fatalf("%d %+v", code, list)
	}
	k := w.accept(t, w.inviteeTok, inv.ID, "acc-key-0001")
	var got struct {
		MembershipID string `json:"membership_id"`
		Organization struct {
			ID string `json:"id"`
		} `json:"organization"`
		Role      string   `json:"role"`
		VenueID   string   `json:"venue_id"`
		Functions []string `json:"functions"`
	}
	if err := json.Unmarshal(k.Body, &got); k.Code != http.StatusOK || err != nil || got.MembershipID == "" || got.Organization.ID != testdb.OrgA || got.Role != "staff" || got.VenueID != w.venue1 {
		t.Fatalf("%+v %v", k, err)
	}
	// the next requests see the organization: my organizations, then the owner's invitation list no longer shows it
	resp, body := do(t, w.h.app, http.MethodGet, "/api/v1/me/organizations", bearer(w.inviteeTok))
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), testdb.OrgA) {
		t.Fatalf("%d %s", resp.StatusCode, body)
	}
	if _, l := w.list(t, w.ownerTok, testdb.OrgA); len(l) != 0 {
		t.Fatalf("an accepted invitation is still listed as pending: %+v", l)
	}
	if code, l := w.mine(t, w.inviteeTok); code != http.StatusOK || len(l) != 0 {
		t.Fatalf("%d %+v", code, l)
	}
}

func TestInviteeRoutes_EveryRefusalIsTheSame404(t *testing.T) {
	w := newInviteeWorld(t)
	inv := w.inviteStaff(t, "invitee@example.com")
	a := w.accept(t, w.otherTok, inv.ID, "acc-key-0101")                                 // someone else's
	b := w.accept(t, w.otherTok, "99999999-9999-4999-8999-999999999999", "acc-key-0102") // unknown
	c := w.accept(t, w.otherTok, "not-a-uuid", "acc-key-0103")                           // malformed
	d := w.accept(t, w.ownerTok, inv.ID, "acc-key-0104")                                 // the inviter
	for name, k := range map[string]keyed{"someone else's": a, "unknown": b, "malformed": c, "inviter": d} {
		if k.Code != http.StatusNotFound {
			t.Errorf("%s: %d %s", name, k.Code, k.Body)
		}
	}
	strip := func(b []byte) string {
		var m map[string]map[string]any
		_ = json.Unmarshal(b, &m)
		delete(m["error"], "correlation_id")
		out, _ := json.Marshal(m)
		return string(out)
	}
	if strip(a.Body) != strip(b.Body) || strip(a.Body) != strip(c.Body) || strip(a.Body) != strip(d.Body) {
		t.Errorf("the refusals differ: %s | %s | %s | %s", a.Body, b.Body, c.Body, d.Body)
	}
	if code, l := w.mine(t, w.otherTok); code != http.StatusOK || len(l) != 0 {
		t.Errorf("another user sees %+v", l)
	}
	var memberships int
	_ = w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM memberships WHERE organization_id = $1`, testdb.OrgA).Scan(&memberships)
	if memberships != 5 {
		t.Errorf("a refused accept changed memberships: %d", memberships)
	}
}

func TestInviteeRoutes_AnAccountWhoseEmailIsNotVerifiedSeesNothing(t *testing.T) {
	w := newInviteeWorld(t)
	uid := w.h.user(t, "unverified@example.com")
	tok := w.h.signIn(t, "unverified@example.com").Access
	// the account keeps the email but only a phone is verified (an account may have either)
	if _, err := w.h.env.Owner.Exec(context.Background(), `UPDATE users SET email_verified_at = NULL, phone_e164 = '+66833333333', phone_verified_at = now() WHERE id = $1`, uid); err != nil {
		t.Fatal(err)
	}
	inv := w.inviteStaff(t, "unverified@example.com")
	if code, l := w.mine(t, tok); code != http.StatusOK || len(l) != 0 {
		t.Fatalf("%d %+v", code, l)
	}
	if k := w.accept(t, tok, inv.ID, "acc-key-0201"); k.Code != http.StatusNotFound {
		t.Fatalf("%+v", k)
	}
}

func TestInviteeRoutes_ExpiredAndRepeatedAreNotFound(t *testing.T) {
	w := newInviteeWorld(t)
	inv := w.inviteStaff(t, "invitee@example.com")
	if k := w.accept(t, w.inviteeTok, inv.ID, "acc-key-0301"); k.Code != http.StatusOK {
		t.Fatalf("%+v", k)
	}
	if k := w.accept(t, w.inviteeTok, inv.ID, "acc-key-0302"); k.Code != http.StatusNotFound {
		t.Fatalf("a second accept: %+v", k)
	}
	inv2 := w.invite(t, w.ownerTok, testdb.OrgA, map[string]any{"email": "bystander@example.com", "role": "owner"})
	var o invitationOut
	_ = json.Unmarshal(inv2.Body, &o)
	w.h.advance(15 * 24 * time.Hour)
	tok := w.h.signIn(t, "bystander@example.com").Access
	if code, l := w.mine(t, tok); code != http.StatusOK || len(l) != 0 {
		t.Fatalf("expired is listed: %d %+v", code, l)
	}
	if k := w.accept(t, tok, o.ID, "acc-key-0303"); k.Code != http.StatusNotFound {
		t.Fatalf("expired accept: %+v", k)
	}
}

func TestInviteeRoutes_RetryWithTheSameKeyReplaysAndABodyIsRefused(t *testing.T) {
	w := newInviteeWorld(t)
	inv := w.inviteStaff(t, "invitee@example.com")
	if k := sendKeyed(t, w.h, meInvitationsPath+"/"+inv.ID+"/accept", map[string]any{"role": "owner"}, w.inviteeTok, "acc-key-0401"); k.Code != http.StatusBadRequest {
		t.Fatalf("a body: %+v", k)
	}
	first := w.accept(t, w.inviteeTok, inv.ID, "acc-key-0402")
	second := w.accept(t, w.inviteeTok, inv.ID, "acc-key-0402")
	if first.Code != http.StatusOK || second.Code != http.StatusOK || second.Replay != "true" || string(first.Body) != string(second.Body) {
		t.Fatalf("first %+v second %+v", first, second)
	}
	var n int
	_ = w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM memberships WHERE organization_id = $1`, testdb.OrgA).Scan(&n)
	if n != 6 {
		t.Fatalf("%d memberships, want 6 (5 seeded and one new)", n)
	}
	if r, _ := do(t, w.h.app, http.MethodGet, meInvitationsPath, nil); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token: %d", r.StatusCode)
	}
}

func TestInviteeRoutes_TheEmailIsNeverLogged(t *testing.T) {
	w := newInviteeWorld(t)
	before := len(w.h.logs.String())
	inv := w.inviteStaff(t, "invitee@example.com")
	w.mine(t, w.inviteeTok)
	w.accept(t, w.inviteeTok, inv.ID, "acc-key-0501")
	w.accept(t, w.otherTok, inv.ID, "acc-key-0502")
	if logs := w.h.logs.String()[before:]; strings.Contains(logs, "invitee@example.com") {
		t.Fatalf("an invited email reached the log")
	}
}
