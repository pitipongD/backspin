package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// Slice 33: a keyed write that succeeded is answered again, byte for byte, when it is retried with the same key.

type keyed struct {
	Code   int
	Body   []byte
	Replay string
}

// send is sendBlackout that also returns the Idempotent-Replay header.
func (w *blackoutWorld) send(t *testing.T, method, path string, body any, tok, key string) keyed {
	t.Helper()
	var rdr io.Reader
	switch v := body.(type) {
	case nil:
	case string:
		rdr = strings.NewReader(v)
	default:
		raw, _ := json.Marshal(v)
		rdr = strings.NewReader(string(raw))
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	resp, err := w.h.app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return keyed{resp.StatusCode, b, resp.Header.Get("Idempotent-Replay")}
}

func (w *blackoutWorld) storedAnswers(t *testing.T) (n int) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM idempotent_responses`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func TestIdempotent_RetryOfABlackoutReturnsTheFirstAnswerAndWritesNothingMore(t *testing.T) {
	w := newBlackoutWorld(t)
	body := spanBody(testfixture.Day(5, 8), testfixture.Day(5, 10), "rain")
	first := w.send(t, http.MethodPost, blackoutsPath(w.cA1), body, w.closeTok, "idem-key-0001")
	second := w.send(t, http.MethodPost, blackoutsPath(w.cA1), body, w.closeTok, "idem-key-0001")
	if first.Code != http.StatusCreated || second.Code != http.StatusCreated {
		t.Fatalf("statuses %d %d: %s", first.Code, second.Code, second.Body)
	}
	if string(first.Body) != string(second.Body) {
		t.Errorf("the retry's body differs:\n%s\n%s", first.Body, second.Body)
	}
	if first.Replay != "" || second.Replay != "true" {
		t.Errorf("replay headers: first %q second %q", first.Replay, second.Replay)
	}
	if n := w.blackoutRows(t, w.cA1); n != 1 {
		t.Errorf("%d blackouts, want 1", n)
	}
	if n := w.storedAnswers(t); n != 1 {
		t.Errorf("%d stored answers, want 1", n)
	}
}

func TestIdempotent_SameKeyWithAnotherBodyIs422KeyReused(t *testing.T) {
	w := newBlackoutWorld(t)
	w.send(t, http.MethodPost, blackoutsPath(w.cA1), spanBody(testfixture.Day(5, 8), testfixture.Day(5, 10), "rain"), w.closeTok, "idem-key-0002")
	got := w.send(t, http.MethodPost, blackoutsPath(w.cA1), spanBody(testfixture.Day(6, 8), testfixture.Day(6, 10), "rain"), w.closeTok, "idem-key-0002")
	wantError(t, "other body", got.Code, got.Body, http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED", "")
	if n := w.blackoutRows(t, w.cA1); n != 1 {
		t.Errorf("%d blackouts, want 1", n)
	}
}

func TestIdempotent_SameKeyOnAnotherRouteIs422KeyReused(t *testing.T) {
	w := newBlackoutWorld(t)
	created := w.send(t, http.MethodPost, blackoutsPath(w.cA1), spanBody(testfixture.Day(5, 8), testfixture.Day(5, 10), "rain"), w.closeTok, "idem-key-0003")
	var b blackoutOut
	if err := json.Unmarshal(created.Body, &b); err != nil || b.ID == "" {
		t.Fatalf("create: %d %s", created.Code, created.Body)
	}
	got := w.send(t, http.MethodPost, liftPath(b.ID), map[string]string{"reason": "dry"}, w.closeTok, "idem-key-0003")
	wantError(t, "other route", got.Code, got.Body, http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED", "")
	if rows := w.listBlackouts(t, w.cA1, w.closeTok); len(rows) != 1 || rows[0].LiftedAt != nil {
		t.Errorf("the blackout was lifted by a request that reused the key: %+v", rows)
	}
}

// Every write route (any method but GET, HEAD and OPTIONS) is wrapped, except the hold (booking.Create keeps its own key table), mark-read (a repeat is
// harmless) and the sign-in family. A route added later fails here with its name.
func TestIdempotent_EveryMutatingRouteIsWrappedOrExempt(t *testing.T) {
	w := newWriterWorld(t)
	exempt := map[string]bool{"/api/v1/booking-holds": true, "/api/v1/me/notifications/:id/read": true}
	n := 0
	for _, r := range w.h.app.GetRoutes(true) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions || exempt[r.Path] || strings.HasPrefix(r.Path, "/api/v1/auth/") {
			continue
		}
		n++
		if !isWrapped(r.Method, r.Path) {
			t.Errorf("%s %s is not idempotent-wrapped", r.Method, r.Path)
		}
	}
	if n < 10 {
		t.Errorf("only %d write routes found; the route walk is broken", n)
	}
}

func TestIdempotent_RetryOfAPlayerCancelReplaysTheFirstAnswer(t *testing.T) {
	w := newWriterWorld(t)
	h := w.hold(t, w.newTok, "cancel-hold-033", 6)
	first := w.cancelKeyed(t, w.newTok, h.Booking.ID, "idem-cancel-01")
	second := w.cancelKeyed(t, w.newTok, h.Booking.ID, "idem-cancel-01")
	if first.Code != http.StatusOK || second.Code != http.StatusOK || string(first.Body) != string(second.Body) || second.Replay != "true" || first.Replay != "" {
		t.Fatalf("first %+v second %+v", first, second)
	}
	var n int
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM outbox_events WHERE aggregate_id = $1 AND event_type = 'booking.cancelled'`, h.Booking.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d cancel events: %v", n, err)
	}
}

func (w *staffWorld) cancelKeyed(t *testing.T, tok, id, key string) keyed {
	t.Helper()
	raw, _ := json.Marshal(reasonBody)
	req := httptest.NewRequest(http.MethodPost, w.cancelPath(id), strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Idempotency-Key", key)
	resp, err := w.h.app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return keyed{resp.StatusCode, b, resp.Header.Get("Idempotent-Replay")}
}

// A staff write in tenant mode: an honest second check-in answers changed:false, a replay is the first answer.
func TestIdempotent_RetryOfAStaffCheckInReplaysTheFirstAnswer(t *testing.T) {
	w := newStaffWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	tok := w.at(t, w.startOf(t, w.bA1), "desk@example.com")
	path := "/api/v1/bookings/" + w.bA1 + "/check-in"
	r1, b1 := postKey(t, w, path, map[string]string{}, tok, "idem-checkin-01")
	r2, b2 := postKey(t, w, path, map[string]string{}, tok, "idem-checkin-01")
	if r1.StatusCode != http.StatusOK || r2.StatusCode != http.StatusOK || string(b1) != string(b2) || r2.Header.Get("Idempotent-Replay") != "true" {
		t.Fatalf("first %d %s; second %d %s", r1.StatusCode, b1, r2.StatusCode, b2)
	}
	if !strings.Contains(string(b2), `"changed":true`) {
		t.Errorf("the replay is not the first answer: %s", b2)
	}
}

func TestIdempotent_TwoSimultaneousRequestsWithTheSameKeyHaveOneEffect(t *testing.T) {
	w := newBlackoutWorld(t)
	body := spanBody(testfixture.Day(5, 8), testfixture.Day(5, 10), "rain")
	const n = 8
	out := make([]keyed, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			out[i] = w.send(t, http.MethodPost, blackoutsPath(w.cA1), body, w.closeTok, "idem-key-0010")
		}(i)
	}
	wg.Wait()
	replays := 0
	for i, r := range out {
		if r.Code != http.StatusCreated || string(r.Body) != string(out[0].Body) {
			t.Errorf("request %d: %d %s", i, r.Code, r.Body)
		}
		if r.Replay == "true" {
			replays++
		}
	}
	if replays != n-1 {
		t.Errorf("%d replays, want %d", replays, n-1)
	}
	if rows := w.blackoutRows(t, w.cA1); rows != 1 {
		t.Errorf("%d blackouts, want 1", rows)
	}
}

func TestIdempotent_AFailedFirstRequestIsNotStored(t *testing.T) {
	w := newBlackoutWorld(t)
	bad := map[string]any{"starts_at": "tomorrow", "ends_at": "later", "reason": "x"}
	first := w.send(t, http.MethodPost, blackoutsPath(w.cA1), bad, w.closeTok, "idem-key-0011")
	if first.Code != http.StatusUnprocessableEntity || w.storedAnswers(t) != 0 {
		t.Fatalf("bad request: %d %s, stored %d", first.Code, first.Body, w.storedAnswers(t))
	}
	good := w.send(t, http.MethodPost, blackoutsPath(w.cA1), spanBody(testfixture.Day(5, 8), testfixture.Day(5, 10), "rain"), w.closeTok, "idem-key-0011")
	if good.Code != http.StatusCreated || good.Replay != "" {
		t.Fatalf("corrected request: %d %s replay %q", good.Code, good.Body, good.Replay)
	}
}

func TestIdempotent_AnotherUserWithTheSameKeyRunsOnTheirOwn(t *testing.T) {
	w := newBlackoutWorld(t)
	w.h.member(t, w.h.user(t, "second@example.com"), testdb.OrgA, "staff", w.vA1, []string{"blackouts.manage"})
	tok2 := w.h.signIn(t, "second@example.com").Access
	a := w.send(t, http.MethodPost, blackoutsPath(w.cA1), spanBody(testfixture.Day(5, 8), testfixture.Day(5, 10), "rain"), w.closeTok, "idem-key-0012")
	b := w.send(t, http.MethodPost, blackoutsPath(w.cA1), spanBody(testfixture.Day(6, 8), testfixture.Day(6, 10), "wind"), tok2, "idem-key-0012")
	if a.Code != http.StatusCreated || b.Code != http.StatusCreated || b.Replay != "" || strings.Contains(string(b.Body), "rain") {
		t.Fatalf("first %d %s; second %d %s replay %q", a.Code, a.Body, b.Code, b.Body, b.Replay)
	}
	if rows := w.blackoutRows(t, w.cA1); rows != 2 || w.storedAnswers(t) != 2 {
		t.Errorf("%d blackouts, %d stored answers, want 2 and 2", rows, w.storedAnswers(t))
	}
}

func TestIdempotent_APermissionRemovedBetweenTryAndRetryIs403NotAReplay(t *testing.T) {
	w := newBlackoutWorld(t)
	body := spanBody(testfixture.Day(5, 8), testfixture.Day(5, 10), "rain")
	if first := w.send(t, http.MethodPost, blackoutsPath(w.cA1), body, w.closeTok, "idem-key-0013"); first.Code != http.StatusCreated {
		t.Fatalf("first: %d %s", first.Code, first.Body)
	}
	if _, err := w.h.env.Owner.Exec(context.Background(), `UPDATE memberships SET functions = '{}' WHERE user_id = (SELECT id FROM users WHERE email_normalized = 'blackouts@example.com')`); err != nil {
		t.Fatal(err)
	}
	got := w.send(t, http.MethodPost, blackoutsPath(w.cA1), body, w.closeTok, "idem-key-0013")
	if got.Code != http.StatusForbidden || got.Replay != "" || strings.Contains(string(got.Body), `"court_id"`) {
		t.Fatalf("retry after losing the permission: %d %s", got.Code, got.Body)
	}
}
