package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/cancellation"
	"backspin/backend/internal/court"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/player"
	"backspin/backend/internal/testfixture"
)

// Slice 23: staff reschedule a confirmed booking.

type rescheduleWorld struct {
	*staffWorld
	cA1b    string // second court of venue 1
	orgBTok string
	slips   int
}

type snap struct {
	Court string
	Start time.Time
	Count int
}

func newRescheduleWorld(t *testing.T) *rescheduleWorld {
	t.Helper()
	sw := newStaffWorld(t)
	w := &rescheduleWorld{staffWorld: sw}
	sw.h.opts.Player = &player.Service{Pool: sw.h.env.App, MaxActiveHolds: 3, Now: sw.h.opts.Now}
	sw.h.rebuild()
	w.publishReschedulePolicy(t, sw.vA1)
	w.cA1b = testfixture.AddCourt(t, sw.h.env, testfixture.Fixture{Venue: court.Venue{ID: sw.vA1, OrganizationID: testdb.OrgA}}, "Court 1b").ID
	id := sw.h.user(t, "ownerb3@example.com")
	sw.h.member(t, id, testdb.OrgB, "owner", "", nil)
	w.orgBTok = sw.h.signIn(t, "ownerb3@example.com").Access
	return w
}

// confirmedAt books [startH, startH+2) on day +3 of the given court and confirms it under the policy with a reschedule limit.
func (w *rescheduleWorld) confirmedAt(t *testing.T, courtID string, startH int) string {
	t.Helper()
	ctx, now := context.Background(), w.h.opts.Now()
	w.slips++
	var bid, pid string
	err := w.h.env.App.WithTenantTx(ctx, w.h.tenant(testdb.OrgA), func(tx pgx.Tx) error {
		b, err := booking.Create(ctx, tx, booking.CreateInput{UserID: w.customer, CourtID: courtID, IdempotencyKey: "resched-book-" + string(rune('a'+w.slips)) + "-0001",
			Start: testfixture.Day(3, startH), End: testfixture.Day(3, startH+2), Now: now})
		if err != nil {
			return err
		}
		in, err := payment.CreateIntent(ctx, tx, b.ID, now)
		if err != nil {
			return err
		}
		sha := strings.Repeat(string("abcdef0123456789"[w.slips]), 64)
		if _, err = payment.SubmitSlip(ctx, tx, payment.SlipInput{BookingID: b.ID, SlipRef: "slip-rs-" + string(rune('a'+w.slips)), SlipSHA256: sha, Now: now}); err != nil {
			return err
		}
		bid, pid = b.ID, in.ID
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	w.confirm(t, pid, w.userID(t, "owner@example.com"))
	return bid
}

func (w *rescheduleWorld) snap(t *testing.T, bid string) (s snap) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT court_id::text, starts_at, reschedule_count FROM bookings WHERE id = $1`, bid).Scan(&s.Court, &s.Start, &s.Count); err != nil {
		t.Fatal(err)
	}
	return
}

func (w *rescheduleWorld) history(t *testing.T, bid string) (n int) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM booking_reschedules WHERE booking_id = $1`, bid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func (w *rescheduleWorld) resched(t *testing.T, tok, id, key string, body any) (int, []byte) {
	t.Helper()
	resp, b := postKey(t, w.staffWorld, "/api/v1/bookings/"+id+"/reschedule", body, tok, key)
	return resp.StatusCode, b
}

func moveTo(courtID string, startH, endH int, reason string) map[string]string {
	return map[string]string{"new_court_id": courtID, "new_starts_at": testfixture.Day(3, startH).Format(time.RFC3339), "new_ends_at": testfixture.Day(3, endH).Format(time.RFC3339), "reason": reason}
}

func TestStaffReschedule_MovesAConfirmedBookingAndAudits(t *testing.T) {
	w := newRescheduleWorld(t)
	bid := w.confirmedAt(t, w.cA1, 10)
	code, body := w.resched(t, w.finStaff, bid, "resched-key-001", moveTo(w.cA1b, 16, 18, "court closed for repairs"))
	var out struct {
		Booking      map[string]any `json:"booking"`
		RescheduleNo int            `json:"reschedule_no"`
		Changed      bool           `json:"changed"`
	}
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil || out.RescheduleNo != 1 || !out.Changed || out.Booking["court_id"] != w.cA1b || out.Booking["status"] != "confirmed" {
		t.Fatalf("%d %s %v", code, body, err)
	}
	if _, has := out.Booking["hold_expires_at"]; has || strings.Contains(string(body), "0001-01-01") || strings.Contains(string(body), "1970-01-01") {
		t.Fatalf("the answer shows an empty hold expiry: %s", body)
	}
	if s := w.snap(t, bid); s.Court != w.cA1b || !s.Start.Equal(testfixture.Day(3, 16)) || s.Count != 1 || w.history(t, bid) != 1 {
		t.Fatalf("booking after: %+v", s)
	}
	var onOld, onNew int
	_ = w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM court_occupancy WHERE source_type = 'booking' AND source_id = $1 AND court_id = $2`, bid, w.cA1).Scan(&onOld)
	_ = w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM court_occupancy WHERE source_type = 'booking' AND source_id = $1 AND court_id = $2`, bid, w.cA1b).Scan(&onNew)
	if onOld != 0 || onNew != 1 {
		t.Fatalf("occupancy old %d new %d", onOld, onNew)
	}
	var actor, reason string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT actor_id::text, reason FROM audit_events WHERE action = 'booking.reschedule' AND target_id = $1`, bid).Scan(&actor, &reason); err != nil || actor != w.userID(t, "fin@example.com") || reason != "court closed for repairs" {
		t.Fatalf("audit: %q %q %v", actor, reason, err)
	}
	// a retry with the same key is the first answer; the same move under a new key is the service's own no-op
	if c2, b2 := w.resched(t, w.finStaff, bid, "resched-key-001", moveTo(w.cA1b, 16, 18, "court closed for repairs")); c2 != code || string(b2) != string(body) {
		t.Fatalf("retry: %d %s", c2, b2)
	}
	code, body = w.resched(t, w.finStaff, bid, "resched-key-002", moveTo(w.cA1b, 16, 18, "court closed for repairs"))
	var again struct {
		RescheduleNo int  `json:"reschedule_no"`
		Changed      bool `json:"changed"`
	}
	if err := json.Unmarshal(body, &again); code != http.StatusOK || err != nil || again.Changed || again.RescheduleNo != 1 || w.history(t, bid) != 1 || w.auditCount(t, "booking.reschedule", bid) != 1 {
		t.Fatalf("repeat: %d %s", code, body)
	}
}

func TestStaffReschedule_RefusalsChangeNothing(t *testing.T) {
	w := newRescheduleWorld(t)
	moved := w.confirmedAt(t, w.cA1, 6)
	if code, body := w.resched(t, w.finStaff, moved, "resched-key-002", moveTo(w.cA1b, 8, 10, "first move")); code != http.StatusOK {
		t.Fatalf("setup: %d %s", code, body)
	}
	taken := w.confirmedAt(t, w.cA1b, 14)
	fresh := w.confirmedAt(t, w.cA1, 18)
	unpaid := w.bA1 // awaiting payment, slip submitted
	for name, c := range map[string]struct {
		id    string
		body  map[string]string
		want  int
		field string
	}{
		"limit used up":        {moved, moveTo(w.cA1, 12, 14, "second move"), http.StatusConflict, ""},
		"different price":      {fresh, moveTo(w.cA1b, 10, 13, "longer"), http.StatusUnprocessableEntity, ""},
		"slot taken":           {fresh, moveTo(w.cA1b, 14, 16, "taken"), http.StatusConflict, ""},
		"not confirmed":        {unpaid, moveTo(w.cA1b, 12, 14, "unpaid"), http.StatusConflict, ""},
		"court of other venue": {fresh, moveTo(w.cA2, 12, 14, "other venue"), http.StatusUnprocessableEntity, "new_court_id"},
		"court of other org":   {fresh, moveTo(w.cB, 12, 14, "other org"), http.StatusUnprocessableEntity, "new_court_id"},
		"unknown court":        {fresh, moveTo("00000000-0000-4000-8000-000000000009", 12, 14, "unknown"), http.StatusUnprocessableEntity, "new_court_id"},
		"malformed court":      {fresh, moveTo("not-a-uuid", 12, 14, "malformed"), http.StatusUnprocessableEntity, "new_court_id"},
	} {
		before, hist := w.snap(t, c.id), w.history(t, c.id)
		code, body := w.resched(t, w.finStaff, c.id, "resched-key-003", c.body)
		if code != c.want || (c.field != "" && !strings.Contains(string(body), c.field)) {
			t.Errorf("%s: %d %s", name, code, body)
		}
		if after := w.snap(t, c.id); after != before || w.history(t, c.id) != hist {
			t.Errorf("%s: a refused request changed the booking: %+v -> %+v", name, before, after)
		}
	}
	_ = taken
	// too little notice: the clock moves to an hour before the start
	late := w.confirmedAt(t, w.cA1, 20)
	tok := w.at(t, testfixture.Day(3, 20).Add(-time.Hour), "fin@example.com")
	before := w.snap(t, late)
	if code, body := w.resched(t, tok, late, "resched-key-004", moveTo(w.cA1b, 10, 12, "too late")); code != http.StatusUnprocessableEntity || w.snap(t, late) != before {
		t.Errorf("too little notice: %d %s", code, body)
	}
}

// Review focus 1 and 5.
func TestStaffReschedule_OtherVenueOrganizationAndPlayersAreRefused(t *testing.T) {
	w := newRescheduleWorld(t)
	bid := w.confirmedAt(t, w.cA1, 10)
	before, denials := w.snap(t, bid), w.denials(t)
	if code, body := w.resched(t, w.deskStaff, bid, "resched-key-005", moveTo(w.cA1b, 16, 18, "no function")); code != http.StatusForbidden {
		t.Fatalf("staff without bookings.manage: %d %s", code, body)
	}
	if code, body := w.resched(t, w.finStaff, w.bA2, "resched-key-006", moveTo(w.cA1b, 16, 18, "other venue")); code != http.StatusForbidden {
		t.Fatalf("staff of another venue: %d %s", code, body)
	}
	if w.denials(t) != denials+2 {
		t.Fatalf("denial events %d -> %d", denials, w.denials(t))
	}
	player := w.h.signIn(t, "customer@example.com").Access
	var first string
	for label, c := range map[string]struct{ tok, id string }{
		"the booking's own player": {player, bid}, "other organization": {w.orgBTok, bid},
		"unknown": {w.owner, "00000000-0000-4000-8000-000000000009"}, "malformed": {w.owner, "not-a-uuid"},
	} {
		code, body := w.resched(t, c.tok, c.id, "resched-key-007", moveTo(w.cA1b, 16, 18, "probe"))
		if code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", label, code, body)
		}
		if s := stable(t, body); first == "" {
			first = s
		} else if s != first {
			t.Fatalf("%s: the 404 body differs", label)
		}
	}
	// the function guard records one denial for each refusal, 404 included (slice 18)
	if d := w.denials(t); d != denials+2+4 || w.snap(t, bid) != before || w.history(t, bid) != 0 {
		t.Fatalf("a refused request wrote an event or changed the booking: denials %d -> %d, %+v -> %+v", denials, d, before, w.snap(t, bid))
	}
}

func TestStaffReschedule_BodyIsStrictAndNeedsAKey(t *testing.T) {
	w := newRescheduleWorld(t)
	bid := w.confirmedAt(t, w.cA1, 10)
	before := w.snap(t, bid)
	good := moveTo(w.cA1b, 16, 18, "ok")
	with := func(k, v string) map[string]string {
		m := moveTo(w.cA1b, 16, 18, "ok")
		m[k] = v
		return m
	}
	for _, key := range []string{"", "short", strings.Repeat("k", 129)} {
		if code, body := w.resched(t, w.finStaff, bid, key, good); code != http.StatusBadRequest {
			t.Errorf("key %q: %d %s", key, code, body)
		}
	}
	if code, _ := w.resched(t, w.finStaff, bid, "resched-key-008", map[string]any{"new_court_id": w.cA1b, "new_starts_at": good["new_starts_at"], "new_ends_at": good["new_ends_at"], "reason": "x", "actor": "someone"}); code != http.StatusBadRequest {
		t.Errorf("unknown field: %d", code)
	}
	for name, body := range map[string]map[string]string{
		"missing reason": with("reason", ""), "blank reason": with("reason", "   "), "501 characters": with("reason", strings.Repeat("x", 501)),
		"no offset":  with("new_starts_at", "2030-01-01T10:00:00"),
		"end before": with("new_ends_at", testfixture.Day(3, 15).Format(time.RFC3339)),
		"no court":   with("new_court_id", ""),
	} {
		if code, b := w.resched(t, w.finStaff, bid, "resched-key-009", body); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, code, b)
		}
	}
	if w.snap(t, bid) != before || w.history(t, bid) != 0 {
		t.Fatal("a refused request changed the booking")
	}
}

// publishReschedulePolicy publishes a cancellation policy with a reschedule limit of 1 and 24 hours of notice.
func (w *rescheduleWorld) publishReschedulePolicy(t *testing.T, venue string) {
	t.Helper()
	opens, closes, limit, notice := windowOpens, windowCloses, 1, 24
	err := w.h.env.App.WithTenantTx(context.Background(), w.h.tenant(testdb.OrgA), func(tx pgx.Tx) error {
		_, err := cancellation.Publish(context.Background(), tx, cancellation.Policy{VenueID: venue, OrganizationID: testdb.OrgA,
			EffectiveFrom: time.Now().Add(-time.Minute), VenueCancelRefundPercent: 100,
			CustomerTiers:   []cancellation.Tier{{MinHoursBefore: 24, RefundPercent: 100}, {MinHoursBefore: 0, RefundPercent: 0}},
			RescheduleLimit: &limit, RescheduleNoticeHours: &notice,
			CheckInOpensMinutes: &opens, CheckInClosesMinutes: &closes})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
