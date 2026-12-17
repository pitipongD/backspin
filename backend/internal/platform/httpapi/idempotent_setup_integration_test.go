package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"backspin/backend/internal/platform/testdb"
)

// Slice 49: the nine setup writes of slices 27, 28 and 30 are wrapped for replay like the other writes.

var keySeq atomic.Int64

// freshKey is a key no earlier request used. Since slice 49 the setup writes store their answers, so a test that
// sends different requests must not reuse one key for them.
func freshKey(prefix string) string { return fmt.Sprintf("%s-%06d", prefix, keySeq.Add(1)) }

// sendK is a request with a key that also returns the Idempotent-Replay header.
func (w *writerWorld) sendK(t *testing.T, method, path string, body any, tok, key string) keyed {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rdr = strings.NewReader(string(raw))
	}
	req := httptest.NewRequest(method, path, rdr)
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

func (w *writerWorld) storedCount(t *testing.T) (n int) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM idempotent_responses`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func (w *writerWorld) count(t *testing.T, q string, args ...any) (n int) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

// replayed sends the same keyed request twice and checks that the second is the first's answer, byte for byte,
// marked as a replay, and that the effect (a row or an audit event count) moved by exactly one.
func replayed(t *testing.T, label string, send func() keyed, wantCode int, effect func() int) keyed {
	t.Helper()
	before := effect()
	first, second := send(), send()
	if first.Code != wantCode || second.Code != wantCode {
		t.Fatalf("%s: statuses %d then %d, want %d: %s | %s", label, first.Code, second.Code, wantCode, first.Body, second.Body)
	}
	if string(first.Body) != string(second.Body) {
		t.Errorf("%s: the retry's body differs:\n%s\n%s", label, first.Body, second.Body)
	}
	if first.Replay != "" || second.Replay != "true" {
		t.Errorf("%s: replay headers: first %q second %q", label, first.Replay, second.Replay)
	}
	if got := effect() - before; got != 1 {
		t.Errorf("%s: the effect moved by %d, want 1", label, got)
	}
	return first
}

func keyReused(t *testing.T, label string, got keyed) {
	t.Helper()
	wantError(t, label, got.Code, got.Body, http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED", "")
}

func TestIdempotent_CourtSetupWritesReplayAndAreNotStoredWhenTheyFail(t *testing.T) {
	w := newSetupWorld(t)
	courtsIn := func() int { return w.count(t, `SELECT count(*) FROM courts WHERE venue_id = $1`, w.vA1) }
	createPath := "/api/v1/venues/" + w.vA1 + "/courts"
	replayed(t, "create court", func() keyed {
		return w.sendK(t, http.MethodPost, createPath, map[string]any{"name": "Replayed"}, w.courtsTok, "setup-rp-0001")
	}, http.StatusCreated, courtsIn)
	statusPath := "/api/v1/courts/" + w.cA1 + "/status"
	replayed(t, "court status", func() keyed {
		return w.sendK(t, http.MethodPost, statusPath, map[string]any{"status": "maintenance"}, w.courtsTok, "setup-rp-0002")
	}, http.StatusOK, func() int { return w.auditCount(t, "court.status", w.cA1) })

	keyReused(t, "status with the create key", w.sendK(t, http.MethodPost, statusPath, map[string]any{"status": "active"}, w.courtsTok, "setup-rp-0001"))

	// a refused write is not stored: the same key and body run again once the state allows it
	draft := w.createCourt(t, w.courtsTok, w.vA1, "setup-rp-0003", map[string]any{"name": "Draft"})
	draftPath := "/api/v1/courts/" + draft.ID + "/status"
	body := map[string]any{"status": "maintenance"}
	if got := w.sendK(t, http.MethodPost, draftPath, body, w.courtsTok, "setup-rp-0004"); got.Code != http.StatusConflict {
		t.Fatalf("draft to maintenance: %d %s", got.Code, got.Body)
	}
	if _, err := w.h.env.Owner.Exec(context.Background(), `UPDATE courts SET status = 'active' WHERE id = $1`, draft.ID); err != nil {
		t.Fatal(err)
	}
	if got := w.sendK(t, http.MethodPost, draftPath, body, w.courtsTok, "setup-rp-0004"); got.Code != http.StatusOK || got.Replay != "" {
		t.Errorf("the retry after the state changed: %d replay %q %s", got.Code, got.Replay, got.Body)
	}

	// a request the guard refuses is not stored either
	stored := w.storedCount(t)
	if got := w.sendK(t, http.MethodPost, createPath, map[string]any{"name": "Nope"}, w.hoursTok, "setup-rp-0005"); got.Code != http.StatusForbidden {
		t.Errorf("a holder of another function: %d %s", got.Code, got.Body)
	}
	if n := w.storedCount(t); n != stored {
		t.Errorf("a refused request stored %d answers", n-stored)
	}
}

func TestIdempotent_CourtCreateSimultaneousRequestsHaveOneEffect(t *testing.T) {
	w := newSetupWorld(t)
	path := "/api/v1/venues/" + w.vA1 + "/courts"
	before := w.count(t, `SELECT count(*) FROM courts WHERE venue_id = $1`, w.vA1)
	const n = 6
	out := make([]keyed, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			out[i] = w.sendK(t, http.MethodPost, path, map[string]any{"name": "Parallel"}, w.courtsTok, "setup-rp-0010")
		}(i)
	}
	wg.Wait()
	for i, r := range out {
		if r.Code != http.StatusCreated || string(r.Body) != string(out[0].Body) {
			t.Errorf("request %d: %d %s", i, r.Code, r.Body)
		}
	}
	if got := w.count(t, `SELECT count(*) FROM courts WHERE venue_id = $1`, w.vA1) - before; got != 1 {
		t.Errorf("%d courts made, want 1", got)
	}
}

func TestIdempotent_PriceRuleAndPolicyWritesReplay(t *testing.T) {
	w := newPolicyWorld(t)
	rules := func() int { return w.priceRows(t, w.vA1) }
	rule := replayed(t, "publish price rule", func() keyed {
		return w.sendK(t, http.MethodPost, rulesPath(w.vA1), ruleBody(nil), w.priceTok, "price-rp-0001")
	}, http.StatusCreated, rules)
	var r ruleOut
	if err := json.Unmarshal(rule.Body, &r); err != nil || r.ID == "" {
		t.Fatalf("rule: %s %v", rule.Body, err)
	}
	replayed(t, "retire price rule", func() keyed {
		return w.sendK(t, http.MethodPost, retirePath(r.ID), map[string]string{"reason": "replay"}, w.priceTok, "price-rp-0002")
	}, http.StatusOK, func() int {
		return w.count(t, `SELECT count(*) FROM audit_events WHERE action = 'price_rule.retire' AND target_id = $1`, r.ID)
	})
	replayed(t, "publish policy", func() keyed {
		return w.sendK(t, http.MethodPost, policiesPath(w.vA1), policyBody(nil), w.priceTok, "price-rp-0003")
	}, http.StatusCreated, func() int { return w.policyRows(t, w.vA1) })

	keyReused(t, "policy with the rule's key", w.sendK(t, http.MethodPost, policiesPath(w.vA1), policyBody(nil), w.priceTok, "price-rp-0001"))
	keyReused(t, "retire with the policy's key", w.sendK(t, http.MethodPost, retirePath(r.ID), map[string]string{"reason": "again"}, w.priceTok, "price-rp-0003"))

	stored := w.storedCount(t)
	if got := w.sendK(t, http.MethodPost, rulesPath(w.vA1), ruleBody(nil), w.courtsTok, "price-rp-0005"); got.Code != http.StatusForbidden {
		t.Errorf("a holder of another function: %d %s", got.Code, got.Body)
	}
	if n := w.storedCount(t); n != stored {
		t.Errorf("a refused request stored %d answers", n-stored)
	}
}

func TestIdempotent_VenueWritesReplay(t *testing.T) {
	w := newVenueWorld(t)
	var created venueOut
	first := replayed(t, "create venue", func() keyed {
		return w.sendK(t, http.MethodPost, venueCreatePath(testdb.OrgA), venueCreateBody("Replay Venue"), w.owner, "venue-rp-0001")
	}, http.StatusCreated, func() int { return w.venueCount(t) })
	if err := json.Unmarshal(first.Body, &created); err != nil || created.ID == "" {
		t.Fatalf("venue: %s %v", first.Body, err)
	}
	w.addCourt(t, created.ID, "active")
	audit := func(action string) func() int {
		return func() int { return w.audit(t, action, created.ID) }
	}
	step := func(suffix, key string) keyed {
		return w.sendK(t, http.MethodPost, "/api/v1/venues/"+created.ID+suffix, map[string]any{}, w.owner, key)
	}
	replayed(t, "submit", func() keyed { return step("/submit", "venue-rp-0002") }, http.StatusOK, audit("venue.submit"))
	w.exec(t, `UPDATE venues SET status = 'approved' WHERE id = $1`, created.ID)
	replayed(t, "publish", func() keyed { return step("/publish", "venue-rp-0003") }, http.StatusOK, audit("venue.publish"))
	replayed(t, "unpublish", func() keyed { return step("/unpublish", "venue-rp-0004") }, http.StatusOK, audit("venue.unpublish"))

	keyReused(t, "publish with the create key", step("/publish", "venue-rp-0001"))
}

// Slice 50: the three PATCH and PUT writes replay as well.

func TestIdempotent_CourtEditAndHoursReplay(t *testing.T) {
	w := newSetupWorld(t)
	courtPath := "/api/v1/courts/" + w.cA1
	replayed(t, "edit court", func() keyed {
		return w.sendK(t, http.MethodPatch, courtPath, map[string]any{"name": "Renamed once"}, w.courtsTok, "edit-rp-0001")
	}, http.StatusOK, func() int { return w.auditCount(t, "court.update", w.cA1) })
	replayed(t, "replace hours", func() keyed {
		return w.sendK(t, http.MethodPut, w.hoursPath(w.cA1), map[string]any{"windows": weekWindows("08:00", "20:00")}, w.hoursTok, "edit-rp-0002")
	}, http.StatusOK, func() int { return w.auditCount(t, "court.hours_replace", w.cA1) })

	// the key is the caller's: the owner uses one key for an edit, then for the hours of the same court
	if got := w.sendK(t, http.MethodPatch, courtPath, map[string]any{"name": "By owner"}, w.owner, "edit-rp-0005"); got.Code != http.StatusOK {
		t.Fatalf("owner edit: %d %s", got.Code, got.Body)
	}
	keyReused(t, "hours with the edit key", w.sendK(t, http.MethodPut, w.hoursPath(w.cA1), map[string]any{"windows": weekWindows("09:00", "21:00")}, w.owner, "edit-rp-0005"))
	keyReused(t, "same key, other body", w.sendK(t, http.MethodPatch, courtPath, map[string]any{"name": "Changed body"}, w.courtsTok, "edit-rp-0001"))

	// a refused edit stores nothing
	stored := w.storedCount(t)
	if got := w.sendK(t, http.MethodPatch, courtPath, map[string]any{"name": "Nope"}, w.hoursTok, "edit-rp-0003"); got.Code != http.StatusForbidden {
		t.Errorf("a holder of another function: %d %s", got.Code, got.Body)
	}
	if n := w.storedCount(t); n != stored {
		t.Errorf("a refused request stored %d answers", n-stored)
	}
	// a failed edit is not stored: the corrected request with the same key runs
	bad := w.sendK(t, http.MethodPatch, courtPath, map[string]any{"name": ""}, w.courtsTok, "edit-rp-0004")
	if bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("an empty name: %d %s", bad.Code, bad.Body)
	}
	if got := w.sendK(t, http.MethodPatch, courtPath, map[string]any{"name": "Fixed"}, w.courtsTok, "edit-rp-0004"); got.Code != http.StatusOK || got.Replay != "" {
		t.Errorf("the corrected retry: %d replay %q %s", got.Code, got.Replay, got.Body)
	}
}

func TestIdempotent_VenueEditReplay(t *testing.T) {
	w := newVenueWorld(t)
	v := w.create(t, "edit-rp-0010", "Edit Venue")
	path := "/api/v1/venues/" + v.ID
	first := replayed(t, "edit venue", func() keyed {
		return w.sendK(t, http.MethodPatch, path, map[string]any{"version": v.Version, "name": "Edited once"}, w.owner, "edit-rp-0011")
	}, http.StatusOK, func() int { return w.audit(t, "venue.edit", v.ID) })
	var got venueOut
	if err := json.Unmarshal(first.Body, &got); err != nil || got.Version != v.Version+1 {
		t.Fatalf("first answer: %s %v", first.Body, err)
	}
	if now := w.get(t, v.ID, w.owner); now.Version != v.Version+1 {
		t.Errorf("the version moved to %d, want %d (one edit)", now.Version, v.Version+1)
	}

	keyReused(t, "same key, other body", w.sendK(t, http.MethodPatch, path, map[string]any{"version": v.Version, "name": "Other"}, w.owner, "edit-rp-0011"))
	keyReused(t, "venue edit with the create key", w.sendK(t, http.MethodPatch, path, map[string]any{"version": got.Version, "name": "X"}, w.owner, "edit-rp-0010"))

	// a failed edit is not stored
	bad := w.sendK(t, http.MethodPatch, path, map[string]any{"version": got.Version, "name": ""}, w.owner, "edit-rp-0012")
	if bad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("an empty name: %d %s", bad.Code, bad.Body)
	}
	if ok := w.sendK(t, http.MethodPatch, path, map[string]any{"version": got.Version, "name": "Fixed"}, w.owner, "edit-rp-0012"); ok.Code != http.StatusOK || ok.Replay != "" {
		t.Errorf("the corrected retry: %d replay %q %s", ok.Code, ok.Replay, ok.Body)
	}

	// a refused edit stores nothing
	stored := w.storedCount(t)
	if r := w.sendK(t, http.MethodPatch, path, map[string]any{"version": 1, "name": "Nope"}, w.mgrA2, "edit-rp-0013"); r.Code < 400 {
		t.Errorf("a manager of another venue: %d %s", r.Code, r.Body)
	}
	if n := w.storedCount(t); n != stored {
		t.Errorf("a refused request stored %d answers", n-stored)
	}
}
