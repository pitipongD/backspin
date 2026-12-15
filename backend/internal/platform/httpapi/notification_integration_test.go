package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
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
