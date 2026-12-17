package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"backspin/backend/internal/platform/replay"
	"backspin/backend/internal/platform/testdb"
)

// Slice 32: a player lists their own notifications and marks them read (customer database role, own rows only).

type notificationOut struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	BookingID string         `json:"booking_id"`
	Payload   map[string]any `json:"payload"`
	CreatedAt string         `json:"created_at"`
	ReadAt    *string        `json:"read_at"`
}

// notify inserts a notification for a user, `ago` before now.
func (w *playerWorld) notify(t *testing.T, user, key string, ago time.Duration) string {
	t.Helper()
	var id string
	if err := w.h.env.Owner.QueryRow(context.Background(), `
INSERT INTO notifications (user_id, kind, booking_id, payload, dedupe_key, created_at)
VALUES ($1, 'booking_confirmed', $2, '{"starts_at":"2030-01-01T10:00:00Z"}', $3, now() - make_interval(secs => $4)) RETURNING id::text`,
		user, w.bA1, key, ago.Seconds()).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (w *playerWorld) listNotifications(t *testing.T, tok, query string) []notificationOut {
	t.Helper()
	code, body := w.get(t, "/api/v1/me/notifications"+query, tok)
	var out struct {
		Items []notificationOut `json:"items"`
	}
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil || out.Items == nil {
		t.Fatalf("list: %d %s %v", code, body, err)
	}
	return out.Items
}

func TestNotifications_PlayerListsOnlyOwnNewestFirst(t *testing.T) {
	w := newPlayerWorld(t)
	customer := w.userID(t, "customer@example.com")
	oldest := w.notify(t, customer, "a", 3*time.Hour)
	newest := w.notify(t, customer, "b", time.Minute)
	middle := w.notify(t, customer, "c", time.Hour)
	other := w.notify(t, w.otherID, "d", time.Minute)
	got := w.listNotifications(t, w.customerTok, "")
	if len(got) != 3 || got[0].ID != newest || got[1].ID != middle || got[2].ID != oldest {
		t.Fatalf("customer list: %+v", got)
	}
	if got := w.listNotifications(t, w.otherTok, ""); len(got) != 1 || got[0].ID != other {
		t.Fatalf("other player's list: %+v", got)
	}
	if got := w.listNotifications(t, w.emptyTok, ""); len(got) != 0 {
		t.Fatalf("a player with none: %+v", got)
	}
}

func TestNotifications_UnreadFilterAndLimit(t *testing.T) {
	w := newPlayerWorld(t)
	customer := w.userID(t, "customer@example.com")
	if _, err := w.h.env.Owner.Exec(context.Background(), `
INSERT INTO notifications (user_id, kind, booking_id, dedupe_key, created_at)
SELECT $1, 'booking_confirmed', $2, 'k' || g, now() - make_interval(secs => g) FROM generate_series(1, 55) g`, customer, w.bA1); err != nil {
		t.Fatal(err)
	}
	if got := w.listNotifications(t, w.customerTok, ""); len(got) != 50 {
		t.Fatalf("%d items, want the limit of 50", len(got))
	}
	first := w.listNotifications(t, w.customerTok, "")[0].ID
	if code, body := w.postP(t, "/api/v1/me/notifications/"+first+"/read", map[string]string{}, w.customerTok, "notify-read-0001"); code != http.StatusOK {
		t.Fatalf("mark read: %d %s", code, body)
	}
	unread := w.listNotifications(t, w.customerTok, "?unread=true")
	if len(unread) != 50 || unread[0].ID == first {
		t.Fatalf("unread list still holds the read one or is short: %d", len(unread))
	}
	for _, n := range unread {
		if n.ReadAt != nil {
			t.Fatalf("a read notification in the unread list: %+v", n)
		}
	}
}

func TestNotifications_MarkReadKeepsTheFirstTime(t *testing.T) {
	w := newPlayerWorld(t)
	id := w.notify(t, w.userID(t, "customer@example.com"), "a", time.Minute)
	var first notificationOut
	code, body := w.postP(t, "/api/v1/me/notifications/"+id+"/read", map[string]string{}, w.customerTok, "notify-read-0002")
	if err := json.Unmarshal(body, &first); code != http.StatusOK || err != nil || first.ReadAt == nil || first.ID != id || first.Kind != "booking_confirmed" || first.Payload["starts_at"] == nil {
		t.Fatalf("first: %d %s %v", code, body, err)
	}
	w.h.setNow(w.h.opts.Now().Add(5 * time.Second)) // the clock of the test harness is fixed: move it so a rewrite would show
	var second notificationOut
	code, body = w.postP(t, "/api/v1/me/notifications/"+id+"/read", map[string]string{}, w.customerTok, "notify-read-0003")
	if err := json.Unmarshal(body, &second); code != http.StatusOK || err != nil || second.ReadAt == nil || *second.ReadAt != *first.ReadAt {
		t.Fatalf("second: %d %s %v", code, body, err)
	}
}

func TestNotifications_AnotherPlayersAndUnknownIdsAre404WithTheSameBody(t *testing.T) {
	w := newPlayerWorld(t)
	mine := w.notify(t, w.userID(t, "customer@example.com"), "a", time.Minute)
	ref := ""
	for _, id := range []string{mine, "c0000000-0000-4000-8000-0000000009ee", "not-a-uuid"} {
		code, body := w.postP(t, "/api/v1/me/notifications/"+id+"/read", map[string]string{}, w.otherTok, "notify-read-0004")
		if code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", id, code, body)
		}
		if ref == "" {
			ref = stable(t, body)
		} else if stable(t, body) != ref {
			t.Errorf("404 bodies differ for %s", id)
		}
	}
	var read *time.Time
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT read_at FROM notifications WHERE id = $1`, mine).Scan(&read); err != nil || read != nil {
		t.Fatalf("another player's request changed the row: %v %v", read, err)
	}
}

func TestNotifications_NeedASignedInUserAndAnIdempotencyKey(t *testing.T) {
	w := newPlayerWorld(t)
	id := w.notify(t, w.userID(t, "customer@example.com"), "a", time.Minute)
	if code, _ := w.get(t, "/api/v1/me/notifications", ""); code != http.StatusUnauthorized {
		t.Errorf("list without a token: %d", code)
	}
	if code, _ := w.postP(t, "/api/v1/me/notifications/"+id+"/read", map[string]string{}, "", "notify-read-0005"); code != http.StatusUnauthorized {
		t.Errorf("mark read without a token: %d", code)
	}
	code, body := w.postP(t, "/api/v1/me/notifications/"+id+"/read", map[string]string{}, w.customerTok, "")
	wantError(t, "no key", code, body, http.StatusBadRequest, "BAD_REQUEST", "Idempotency-Key")
}

func TestNotifications_ResponsesHoldNoUserOrOrganizationFields(t *testing.T) {
	w := newPlayerWorld(t)
	w.notify(t, w.userID(t, "customer@example.com"), "a", time.Minute)
	_, body := w.get(t, "/api/v1/me/notifications", w.customerTok)
	for _, f := range []string{"user_id", "organization_id", "dedupe_key", "email"} {
		if strings.Contains(strings.ToLower(string(body)), f) {
			t.Errorf("the list contains %q: %s", f, body)
		}
	}
}

func TestNotifications_StaffTokenSeesOnlyTheirOwnPlayerRows(t *testing.T) {
	w := newPlayerWorld(t)
	w.notify(t, w.userID(t, "customer@example.com"), "a", time.Minute)
	mine := w.notify(t, w.userID(t, "owner@example.com"), "b", time.Minute)
	got := w.listNotifications(t, w.owner, "")
	if len(got) != 1 || got[0].ID != mine {
		t.Fatalf("the organization owner's list: %+v", got)
	}
}

// Slice 37: unread count and read all.

func (w *playerWorld) unreadCount(t *testing.T, tok string) int {
	t.Helper()
	code, body := w.get(t, "/api/v1/me/notifications/unread-count", tok)
	var out struct {
		Unread *int `json:"unread"`
	}
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil || out.Unread == nil {
		t.Fatalf("unread count: %d %s %v", code, body, err)
	}
	return *out.Unread
}

func (w *playerWorld) readAll(t *testing.T, tok, key string) (int, int, []byte) {
	t.Helper()
	code, body := w.postP(t, "/api/v1/me/notifications/read-all", map[string]string{}, tok, key)
	var out struct {
		Marked *int `json:"marked"`
	}
	n := -1
	if code == http.StatusOK {
		if err := json.Unmarshal(body, &out); err != nil || out.Marked == nil {
			t.Fatalf("read all: %d %s %v", code, body, err)
		}
		n = *out.Marked
	}
	return code, n, body
}

func TestNotifications_UnreadCountIsExactAndOwnRowsOnly(t *testing.T) {
	w := newPlayerWorld(t)
	me, other := w.userID(t, "customer@example.com"), w.otherID
	if n := w.unreadCount(t, w.customerTok); n != 0 {
		t.Fatalf("a player with none: %d", n)
	}
	read := w.notify(t, me, "r0", time.Hour)
	for i := 1; i <= 3; i++ {
		w.notify(t, me, "u"+string(rune('0'+i)), time.Duration(i)*time.Minute)
	}
	for i := 1; i <= 2; i++ {
		w.notify(t, other, "o"+string(rune('0'+i)), time.Duration(i)*time.Minute)
	}
	if code, _ := w.postP(t, "/api/v1/me/notifications/"+read+"/read", map[string]string{}, w.customerTok, "unread-mark-0001"); code != http.StatusOK {
		t.Fatalf("mark: %d", code)
	}
	if n := w.unreadCount(t, w.customerTok); n != 3 {
		t.Errorf("own unread: %d, want 3", n)
	}
	if n := w.unreadCount(t, w.otherTok); n != 2 {
		t.Errorf("the other player's unread: %d, want 2", n)
	}
	// past the list limit of 50 the count is still exact
	for i := 0; i < 57; i++ {
		w.notify(t, me, "bulk-"+strings.Repeat("x", i%7)+string(rune('a'+i/7))+string(rune('a'+i%7)), time.Duration(i+10)*time.Second)
	}
	if n := w.unreadCount(t, w.customerTok); n != 60 {
		t.Errorf("with 60 unread: %d", n)
	}
	if got := len(w.listNotifications(t, w.customerTok, "?unread=true")); got != 50 {
		t.Errorf("the list stays cut at 50: %d", got)
	}
}

func TestNotifications_ReadAllMarksOnlyTheCallersUnread(t *testing.T) {
	w := newPlayerWorld(t)
	me := w.userID(t, "customer@example.com")
	w.notify(t, me, "a", time.Minute)
	w.notify(t, me, "b", 2*time.Minute)
	w.notify(t, w.otherID, "c", time.Minute)
	code, n, body := w.readAll(t, w.customerTok, "read-all-0001")
	if code != http.StatusOK || n != 2 {
		t.Fatalf("read all: %d %s", code, body)
	}
	if got := w.unreadCount(t, w.customerTok); got != 0 {
		t.Errorf("after read all: %d unread", got)
	}
	if got := w.unreadCount(t, w.otherTok); got != 1 {
		t.Errorf("the other player's row was touched: %d unread", got)
	}
}

func TestNotifications_ReadAllKeepsTheFirstReadTime(t *testing.T) {
	w := newPlayerWorld(t)
	me := w.userID(t, "customer@example.com")
	first := w.notify(t, me, "a", time.Minute)
	w.notify(t, me, "b", 2*time.Minute)
	var before notificationOut
	code, body := w.postP(t, "/api/v1/me/notifications/"+first+"/read", map[string]string{}, w.customerTok, "readall-first-1")
	if err := json.Unmarshal(body, &before); code != http.StatusOK || err != nil || before.ReadAt == nil {
		t.Fatalf("mark: %d %s %v", code, body, err)
	}
	w.h.setNow(w.h.opts.Now().Add(10 * time.Second))
	if code, n, body := w.readAll(t, w.customerTok, "read-all-0002"); code != http.StatusOK || n != 1 {
		t.Fatalf("read all: %d %s", code, body)
	}
	for _, it := range w.listNotifications(t, w.customerTok, "") {
		if it.ID == first && (it.ReadAt == nil || *it.ReadAt != *before.ReadAt) {
			t.Errorf("the first read time changed: %v then %v", *before.ReadAt, it.ReadAt)
		}
		if it.ReadAt == nil {
			t.Errorf("a row is still unread: %+v", it)
		}
	}
}

func TestNotifications_ReadAllSecondCallMarksZero(t *testing.T) {
	w := newPlayerWorld(t)
	w.notify(t, w.userID(t, "customer@example.com"), "a", time.Minute)
	if _, n, _ := w.readAll(t, w.customerTok, "read-all-0003"); n != 1 {
		t.Fatalf("first: %d", n)
	}
	if code, n, body := w.readAll(t, w.customerTok, "read-all-0004"); code != http.StatusOK || n != 0 {
		t.Fatalf("second with a new key: %d %s", code, body)
	}
}

func TestNotifications_ReadAllRetryWithTheSameKeyReplaysTheFirstAnswer(t *testing.T) {
	w := newPlayerWorld(t)
	me := w.userID(t, "customer@example.com")
	w.notify(t, me, "a", time.Minute)
	w.notify(t, me, "b", 2*time.Minute)
	_, n1, b1 := w.readAll(t, w.customerTok, "read-all-0005")
	_, n2, b2 := w.readAll(t, w.customerTok, "read-all-0005")
	if n1 != 2 || n2 != 2 || stable(t, b1) != stable(t, b2) {
		t.Fatalf("first %d %s, retry %d %s", n1, b1, n2, b2)
	}
	if _, n3, _ := w.readAll(t, w.customerTok, "read-all-0006"); n3 != 0 {
		t.Errorf("a new key marks nothing more: %d", n3)
	}
}

func TestNotifications_NewRoutesNeedASignedInUserAndReadAllAKey(t *testing.T) {
	w := newPlayerWorld(t)
	if code, _ := w.get(t, "/api/v1/me/notifications/unread-count", ""); code != http.StatusUnauthorized {
		t.Errorf("count without a token: %d", code)
	}
	if code, _, _ := w.readAll(t, "", "read-all-0007"); code != http.StatusUnauthorized {
		t.Errorf("read all without a token: %d", code)
	}
	code, _, body := w.readAll(t, w.customerTok, "")
	wantError(t, "no key", code, body, http.StatusBadRequest, "BAD_REQUEST", "Idempotency-Key")
}

func TestNotifications_NewRoutesHoldNoUserOrOrganizationFields(t *testing.T) {
	w := newPlayerWorld(t)
	w.notify(t, w.userID(t, "customer@example.com"), "a", time.Minute)
	_, body := w.get(t, "/api/v1/me/notifications/unread-count", w.customerTok)
	_, _, b2 := w.readAll(t, w.customerTok, "read-all-0008")
	for _, b := range [][]byte{body, b2} {
		for _, banned := range []string{"user_id", "organization_id", "email"} {
			if strings.Contains(string(b), banned) {
				t.Errorf("%q in %s", banned, b)
			}
		}
	}
}

// Slice 38: once a stored answer has expired its key is new again; inside the window it still replays.
func TestIdempotent_AKeyIsNewAgainOnceItsAnswerExpired(t *testing.T) {
	w := newPlayerWorld(t)
	worker := testdb.OpenWorker(t)
	me := w.userID(t, "customer@example.com")
	w.notify(t, me, "a", time.Minute)
	w.notify(t, me, "b", 2*time.Minute)
	if _, n, _ := w.readAll(t, w.customerTok, "expiry-key-0001"); n != 2 {
		t.Fatalf("first: %d", n)
	}
	// inside the window: a run of the job keeps the answer, and the retry still replays "2"
	if _, err := replay.Expire(context.Background(), worker, replay.Window, replay.Batch, replay.MaxRounds); err != nil {
		t.Fatal(err)
	}
	if _, n, _ := w.readAll(t, w.customerTok, "expiry-key-0001"); n != 2 {
		t.Fatalf("a retry inside the window did not replay: %d", n)
	}
	// past the window: the job removes the answer and the same key runs again (nothing is unread, so it marks 0)
	if _, err := w.h.env.Owner.Exec(context.Background(), `UPDATE idempotent_responses SET created_at = now() - interval '25 hours'`); err != nil {
		t.Fatal(err)
	}
	if _, err := replay.Expire(context.Background(), worker, replay.Window, replay.Batch, replay.MaxRounds); err != nil {
		t.Fatal(err)
	}
	if _, n, _ := w.readAll(t, w.customerTok, "expiry-key-0001"); n != 0 {
		t.Errorf("after expiry the key did not run again: marked %d", n)
	}
}
