package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"

	"backspin/backend/internal/platform/testdb"
)

// Slice 56: invitations, the sending side. An invitation grants nothing; the answers never depend on whether the
// email has an account.

type invitationOut struct {
	ID        string   `json:"id"`
	Email     string   `json:"email"`
	Role      string   `json:"role"`
	VenueID   string   `json:"venue_id"`
	Functions []string `json:"functions"`
	Status    string   `json:"status"`
	CreatedAt string   `json:"created_at"`
	ExpiresAt string   `json:"expires_at"`
}

func invitationsPath(org string) string { return "/api/v1/organizations/" + org + "/invitations" }

// invWorld adds to the member world: a staff.manage holder on venue 1, an outsider with no membership, and a key counter.
type invWorld struct {
	*memberWorld
	manageTok, outsiderTok string
	n                      int
}

func newInvWorld(t *testing.T) *invWorld {
	t.Helper()
	w := &invWorld{memberWorld: newMemberWorld(t)}
	mg := w.h.user(t, "manage@example.com")
	w.h.member(t, mg, testdb.OrgA, "staff", w.venue1, []string{"staff.manage"})
	w.h.user(t, "outsider@example.com")
	w.manageTok = w.h.signIn(t, "manage@example.com").Access
	w.outsiderTok = w.h.signIn(t, "outsider@example.com").Access
	return w
}

func (w *invWorld) key() string { w.n++; return fmt.Sprintf("inv-key-%04d", w.n) }

func (w *invWorld) invite(t *testing.T, tok, org string, body any) keyed {
	t.Helper()
	return sendKeyed(t, w.h, invitationsPath(org), body, tok, w.key())
}

func (w *invWorld) staffBody(email string) map[string]any {
	return map[string]any{"email": email, "role": "staff", "venue_id": w.venue1, "functions": []string{"bookings.view"}}
}

func (w *invWorld) list(t *testing.T, tok, org string) (int, []invitationOut) {
	t.Helper()
	resp, body := do(t, w.h.app, http.MethodGet, invitationsPath(org), bearer(tok))
	var out struct {
		Invitations []invitationOut `json:"invitations"`
	}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatalf("%s %v", body, err)
		}
	}
	return resp.StatusCode, out.Invitations
}

func (w *invWorld) rows(t *testing.T) int {
	t.Helper()
	var n int
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM invitations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestInvitationRoutes_OwnerCreatesAndTheListShowsIt(t *testing.T) {
	w := newInvWorld(t)
	k := w.invite(t, w.ownerTok, testdb.OrgA, w.staffBody(" New.Person@Example.com "))
	var out invitationOut
	if err := json.Unmarshal(k.Body, &out); k.Code != http.StatusCreated || err != nil {
		t.Fatalf("%+v %v", k, err)
	}
	if out.ID == "" || out.Email != "new.person@example.com" || out.Role != "staff" || out.VenueID != w.venue1 ||
		out.Status != "pending" || len(out.Functions) != 1 || out.CreatedAt == "" || out.ExpiresAt == "" {
		t.Fatalf("%+v", out)
	}
	code, list := w.list(t, w.ownerTok, testdb.OrgA)
	if code != http.StatusOK || len(list) != 1 || list[0].ID != out.ID {
		t.Fatalf("%d %+v", code, list)
	}
	var memberships int
	_ = w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM memberships WHERE organization_id = $1`, testdb.OrgA).Scan(&memberships)
	if memberships != 5 {
		t.Fatalf("an invitation must grant nothing: %d memberships, want the 5 seeded", memberships)
	}
}

func keysOf(t *testing.T, body []byte) []string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("%s %v", body, err)
	}
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// @T1-AC-078
func TestInvitationRoutes_TheAnswerDoesNotDependOnWhetherTheEmailHasAnAccount(t *testing.T) {
	w := newInvWorld(t)
	known := w.invite(t, w.ownerTok, testdb.OrgA, w.staffBody("staff2@example.com")) // has an account
	unknown := w.invite(t, w.ownerTok, testdb.OrgA, w.staffBody("nobody.at.all@example.com"))
	if known.Code != http.StatusCreated || unknown.Code != known.Code || strings.Join(keysOf(t, known.Body), ",") != strings.Join(keysOf(t, unknown.Body), ",") {
		t.Fatalf("known %d %s, unknown %d %s", known.Code, known.Body, unknown.Code, unknown.Body)
	}
	// the same pending invitation again, with another key: the same status and the same row
	again := w.invite(t, w.ownerTok, testdb.OrgA, w.staffBody("nobody.at.all@example.com"))
	var a, b invitationOut
	_ = json.Unmarshal(unknown.Body, &a)
	_ = json.Unmarshal(again.Body, &b)
	if again.Code != http.StatusCreated || a.ID != b.ID || a.ExpiresAt != b.ExpiresAt || w.rows(t) != 2 {
		t.Fatalf("%d %s, rows %d", again.Code, again.Body, w.rows(t))
	}
}

func TestInvitationRoutes_RetryWithTheSameKeyReplaysTheFirstAnswer(t *testing.T) {
	w := newInvWorld(t)
	body := w.staffBody("a@example.com")
	first := sendKeyed(t, w.h, invitationsPath(testdb.OrgA), body, w.ownerTok, "inv-replay-001")
	second := sendKeyed(t, w.h, invitationsPath(testdb.OrgA), body, w.ownerTok, "inv-replay-001")
	if first.Code != http.StatusCreated || second.Code != http.StatusCreated || second.Replay != "true" || string(first.Body) != string(second.Body) || w.rows(t) != 1 {
		t.Fatalf("first %+v second %+v rows %d", first, second, w.rows(t))
	}
	other := sendKeyed(t, w.h, invitationsPath(testdb.OrgA), w.staffBody("b@example.com"), w.ownerTok, "inv-replay-001")
	if other.Code != http.StatusUnprocessableEntity || !strings.Contains(string(other.Body), "IDEMPOTENCY_KEY_REUSED") || w.rows(t) != 1 {
		t.Fatalf("%+v rows %d", other, w.rows(t))
	}
}

func TestInvitationRoutes_WhoMayInvite(t *testing.T) {
	w := newInvWorld(t)
	cases := []struct {
		name string
		tok  string
		org  string
		body any
		want int
	}{
		{"manager invites staff on own venue", w.managerTok, testdb.OrgA, w.staffBody("m1@example.com"), http.StatusCreated},
		{"manager invites staff on another venue", w.managerTok, testdb.OrgA, map[string]any{"email": "m2@example.com", "role": "staff", "venue_id": w.venue2}, http.StatusForbidden},
		{"manager invites a manager", w.managerTok, testdb.OrgA, map[string]any{"email": "m3@example.com", "role": "manager", "venue_id": w.venue1}, http.StatusForbidden},
		{"manager invites an owner", w.managerTok, testdb.OrgA, map[string]any{"email": "m4@example.com", "role": "owner"}, http.StatusForbidden},
		{"staff without the right", w.staffTok, testdb.OrgA, w.staffBody("m5@example.com"), http.StatusForbidden},
		{"staff.manage holder, staff.manage itself", w.manageTok, testdb.OrgA, map[string]any{"email": "m6@example.com", "role": "staff", "venue_id": w.venue1, "functions": []string{"staff.manage"}}, http.StatusForbidden},
		{"staff.manage holder, a function they do not hold", w.manageTok, testdb.OrgA, map[string]any{"email": "m6b@example.com", "role": "staff", "venue_id": w.venue1, "functions": []string{"checkin"}}, http.StatusForbidden},
		{"staff.manage holder, no functions", w.manageTok, testdb.OrgA, map[string]any{"email": "m6c@example.com", "role": "staff", "venue_id": w.venue1}, http.StatusCreated},
		{"not a member", w.outsiderTok, testdb.OrgA, w.staffBody("m7@example.com"), http.StatusNotFound},
		{"unknown organization", w.ownerTok, "99999999-9999-4999-8999-999999999999", w.staffBody("m8@example.com"), http.StatusNotFound},
		{"organization id not a uuid", w.ownerTok, "not-a-uuid", w.staffBody("m9@example.com"), http.StatusNotFound},
		{"owner invites an owner", w.ownerTok, testdb.OrgA, map[string]any{"email": "m10@example.com", "role": "owner"}, http.StatusCreated},
	}
	for _, c := range cases {
		if k := w.invite(t, c.tok, c.org, c.body); k.Code != c.want {
			t.Errorf("%s: %d %s, want %d", c.name, k.Code, k.Body, c.want)
		}
	}
	if code := func() int {
		r, _ := do(t, w.h.app, http.MethodGet, invitationsPath(testdb.OrgA), nil)
		return r.StatusCode
	}(); code != http.StatusUnauthorized {
		t.Errorf("no token: %d", code)
	}
}

func TestInvitationRoutes_InvalidBodiesNameTheField(t *testing.T) {
	w := newInvWorld(t)
	cases := []struct {
		name  string
		body  any
		code  int
		field string
	}{
		{"email missing", map[string]any{"role": "owner"}, 422, "email"},
		{"email not an email", map[string]any{"email": "nobody", "role": "owner"}, 422, "email"},
		{"email is a phone number", map[string]any{"email": "0812345678", "role": "owner"}, 422, "email"},
		{"role missing", map[string]any{"email": "a@example.com"}, 422, "role"},
		{"role unknown", map[string]any{"email": "a@example.com", "role": "root"}, 422, "role"},
		{"owner with a venue", map[string]any{"email": "a@example.com", "role": "owner", "venue_id": w.venue1}, 422, "venue_id"},
		{"manager without a venue", map[string]any{"email": "a@example.com", "role": "manager"}, 422, "venue_id"},
		{"staff venue not a uuid", map[string]any{"email": "a@example.com", "role": "staff", "venue_id": "x"}, 422, "venue_id"},
		{"manager with functions", map[string]any{"email": "a@example.com", "role": "manager", "venue_id": w.venue1, "functions": []string{"checkin"}}, 422, "functions"},
		{"unknown function", map[string]any{"email": "a@example.com", "role": "staff", "venue_id": w.venue1, "functions": []string{"root.everything"}}, 422, "functions"},
		{"venue of another organization", map[string]any{"email": "a@example.com", "role": "staff", "venue_id": "99999999-9999-4999-8999-999999999999"}, 422, "venue_id"},
		{"names the inviter", map[string]any{"email": "a@example.com", "role": "owner", "invited_by": w.owner}, 400, ""},
		{"names an organization", map[string]any{"email": "a@example.com", "role": "owner", "organization_id": testdb.OrgB}, 400, ""},
		{"sets the status", map[string]any{"email": "a@example.com", "role": "owner", "status": "accepted"}, 400, ""},
		{"sets the expiry", map[string]any{"email": "a@example.com", "role": "owner", "expires_at": "2099-01-01T00:00:00Z"}, 400, ""},
		{"not an object", `["x"]`, 400, ""},
	}
	for _, c := range cases {
		k := w.invite(t, w.ownerTok, testdb.OrgA, c.body)
		if k.Code != c.code || (c.field != "" && !strings.Contains(string(k.Body), `"field":"`+c.field+`"`)) {
			t.Errorf("%s: %d %s", c.name, k.Code, k.Body)
		}
	}
	if w.rows(t) != 0 {
		t.Fatalf("rows %d", w.rows(t))
	}
}

func TestInvitationRoutes_TheCapAnswers409(t *testing.T) {
	w := newInvWorld(t)
	for i := 0; i < 50; i++ {
		if _, err := w.h.env.Owner.Exec(context.Background(), `INSERT INTO invitations (organization_id, email_normalized, role, invited_by, created_at, expires_at)
VALUES ($1, $2, 'owner', $3, now(), now() + interval '1 day')`, testdb.OrgA, fmt.Sprintf("fill%d@example.com", i), w.owner); err != nil {
			t.Fatal(err)
		}
	}
	k := w.invite(t, w.ownerTok, testdb.OrgA, w.staffBody("over@example.com"))
	if k.Code != http.StatusConflict || !strings.Contains(string(k.Body), "INVITATION_LIMIT_REACHED") {
		t.Fatalf("%+v", k)
	}
}

func TestInvitationRoutes_TheEmailIsNeverLogged(t *testing.T) {
	w := newInvWorld(t)
	for _, e := range []string{"needle.person@example.com", "needle.second@example.com"} {
		w.invite(t, w.ownerTok, testdb.OrgA, w.staffBody(e))
	}
	w.invite(t, w.ownerTok, testdb.OrgA, map[string]any{"email": "needle.bad@example.com", "role": "root"}) // refused
	w.list(t, w.ownerTok, testdb.OrgA)
	if logs := w.h.logs.String(); strings.Contains(logs, "needle") {
		t.Fatalf("an invited email reached the log")
	}
}

func TestInvitationRoutes_ListScope(t *testing.T) {
	w := newInvWorld(t)
	w.invite(t, w.ownerTok, testdb.OrgA, w.staffBody("v1@example.com"))
	w.invite(t, w.ownerTok, testdb.OrgA, map[string]any{"email": "v2@example.com", "role": "staff", "venue_id": w.venue2})
	w.invite(t, w.ownerTok, testdb.OrgA, map[string]any{"email": "o@example.com", "role": "owner"})
	for name, c := range map[string]struct {
		tok  string
		code int
		n    int
	}{
		"owner sees all":                        {w.ownerTok, 200, 3},
		"manager sees venue 1 only":             {w.managerTok, 200, 1},
		"staff.manage holder sees venue 1 only": {w.manageTok, 200, 1},
		"staff without the right":               {w.staffTok, 403, 0},
		"not a member":                          {w.outsiderTok, 404, 0},
	} {
		code, list := w.list(t, c.tok, testdb.OrgA)
		if code != c.code || len(list) != c.n {
			t.Errorf("%s: %d %+v", name, code, list)
		}
	}
	if code, _ := w.list(t, w.ownerTok, "not-a-uuid"); code != http.StatusNotFound {
		t.Errorf("bad id: %d", code)
	}
}
