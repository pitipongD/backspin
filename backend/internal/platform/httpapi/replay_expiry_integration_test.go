package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	"backspin/backend/internal/platform/replay"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// Slice 41: what a repeated keyed write does once its stored answer has expired (slice 38). After the window the same
// key and body reach the service again; these tests send the repeat through the real wrapper and read the database to
// see whether anything happened a second time. Tests only.

// expireStoredAnswers ages every stored answer past the window as the database owner, runs the expiry job body
// through the worker pool, and fails the test if any stored answer remains.
func expireStoredAnswers(t *testing.T, env *testdb.Env) {
	t.Helper()
	ctx := context.Background()
	if _, err := env.Owner.Exec(ctx, `UPDATE idempotent_responses SET created_at = now() - interval '25 hours'`); err != nil {
		t.Fatal(err)
	}
	if _, err := replay.Expire(ctx, testdb.OpenWorker(t), replay.Window, replay.Batch, replay.MaxRounds); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := env.Owner.QueryRow(ctx, `SELECT count(*) FROM idempotent_responses`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d stored answers remain after expiry (%v)", n, err)
	}
}

// effectTables are the tables a repeated write could add rows to a second time.
var effectTables = []string{"audit_events", "outbox_events", "ledger_transactions", "ledger_entries", "payment_intents", "payment_exceptions",
	"refunds", "bookings", "booking_events", "booking_reschedules", "court_blackouts", "court_occupancy", "notifications"}

type snapshot map[string]int

func takeSnapshot(t *testing.T, env *testdb.Env) snapshot {
	t.Helper()
	s := snapshot{}
	for _, tb := range effectTables {
		var n int
		if err := env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM `+tb).Scan(&n); err != nil {
			t.Fatal(err)
		}
		s[tb] = n
	}
	return s
}

// changed lists the tables whose row count differs, as "table +n".
func (before snapshot) changed(after snapshot) []string {
	var out []string
	for _, tb := range effectTables {
		if d := after[tb] - before[tb]; d != 0 {
			out = append(out, tb+" "+signed(d))
		}
	}
	sort.Strings(out)
	return out
}

func signed(n int) string {
	if n > 0 {
		return "+" + itoa(n)
	}
	return itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// send posts a keyed write and returns status, body and the replay header.
func sendKeyed(t *testing.T, h *authHarness, path string, body any, tok, key string) keyed {
	t.Helper()
	hdr := bearer(tok)
	hdr["Idempotency-Key"] = key
	resp, b := post(t, h.app, path, body, hdr)
	defer func() { _, _ = io.Copy(io.Discard, resp.Body) }()
	return keyed{resp.StatusCode, b, resp.Header.Get("Idempotent-Replay")}
}

func TestReplayExpiry_HarnessAgesTheAnswerSoARepeatIsNotAReplay(t *testing.T) {
	w := newWriterWorld(t)
	h := w.hold(t, w.newTok, "hold-key-e001", 8)
	body := map[string]string{"booking_id": h.Booking.ID}
	first := sendKeyed(t, w.h, "/api/v1/payment-intents", body, w.newTok, "intent-key-e01")
	again := sendKeyed(t, w.h, "/api/v1/payment-intents", body, w.newTok, "intent-key-e01")
	if first.Code != http.StatusCreated || again.Replay != "true" || string(first.Body) != string(again.Body) {
		t.Fatalf("in the window: first %+v, repeat %+v", first, again)
	}
	expireStoredAnswers(t, w.h.env)
	third := sendKeyed(t, w.h, "/api/v1/payment-intents", body, w.newTok, "intent-key-e01")
	if third.Replay != "" {
		t.Fatalf("after expiry the repeat was still a replay: %+v", third)
	}
}

func TestReplayExpiry_PaymentIntentRepeatReturnsTheActiveIntent(t *testing.T) {
	w := newWriterWorld(t)
	h := w.hold(t, w.newTok, "hold-key-e002", 8)
	body := map[string]string{"booking_id": h.Booking.ID}
	first := sendKeyed(t, w.h, "/api/v1/payment-intents", body, w.newTok, "intent-key-e02")
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := sendKeyed(t, w.h, "/api/v1/payment-intents", body, w.newTok, "intent-key-e02")
	if repeat.Replay != "" || first.Code != http.StatusCreated || repeat.Code != http.StatusCreated {
		t.Fatalf("first %+v, repeat %+v", first, repeat)
	}
	if string(first.Body) != string(repeat.Body) {
		t.Errorf("the repeat names another intent:\n%s\n%s", first.Body, repeat.Body)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
}

func TestReplayExpiry_SlipRepeatWithTheSameSlipChangesNothing(t *testing.T) {
	w := newWriterWorld(t)
	h := w.hold(t, w.newTok, "hold-key-e003", 8)
	_, ib := w.postP(t, "/api/v1/payment-intents", map[string]string{"booking_id": h.Booking.ID}, w.newTok, "intent-key-e03")
	id := jsonField(t, ib, "id")
	path := "/api/v1/payment-intents/" + id + "/slip"
	body := map[string]string{"slip_reference": "ref-e", "slip_sha256": strings.Repeat("ab", 32)}
	first := sendKeyed(t, w.h, path, body, w.newTok, "slip-key-e0003")
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := sendKeyed(t, w.h, path, body, w.newTok, "slip-key-e0003")
	if first.Code != http.StatusOK || repeat.Code != http.StatusOK || repeat.Replay != "" || string(first.Body) != string(repeat.Body) {
		t.Fatalf("first %+v, repeat %+v", first, repeat)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
}

func TestReplayExpiry_CancelOfAnUnpaidHoldRepeatAnswersTheSameAndWritesNothing(t *testing.T) {
	w := newWriterWorld(t)
	h := w.hold(t, w.newTok, "hold-key-e004", 8)
	first := w.cancelKeyed(t, w.newTok, h.Booking.ID, "cancel-key-e04")
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := w.cancelKeyed(t, w.newTok, h.Booking.ID, "cancel-key-e04")
	if first.Code != http.StatusOK || repeat.Code != http.StatusOK || repeat.Replay != "" || string(first.Body) != string(repeat.Body) {
		t.Fatalf("first %+v, repeat %+v", first, repeat)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
}

// jsonField reads one top-level string field of a JSON body.
func jsonField(t *testing.T, body []byte, name string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	v, _ := m[name].(string)
	if v == "" {
		t.Fatalf("no %q in %s", name, body)
	}
	return v
}

func TestReplayExpiry_VerifyRepeatAnswersAlreadyVerifiedWithoutASecondEffect(t *testing.T) {
	w := newStaffWorld(t)
	amt, cur := w.paymentAmount(t, w.pA1)
	path := "/api/v1/payments/" + w.pA1 + "/verify"
	first := sendKeyed(t, w.h, path, recv(amt, cur), w.finStaff, "verify-key-e01")
	if first.Code != http.StatusOK || !strings.Contains(string(first.Body), `"outcome":"confirmed"`) {
		t.Fatalf("first: %+v", first)
	}
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := sendKeyed(t, w.h, path, recv(amt, cur), w.finStaff, "verify-key-e01")
	// same effect, a different answer: the repeat does not say "confirmed" again
	if repeat.Code != http.StatusOK || repeat.Replay != "" || !strings.Contains(string(repeat.Body), "already_verified") {
		t.Fatalf("repeat: %+v", repeat)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
	if got := w.bookingStatus(t, w.bA1); got != "confirmed" || w.auditCount(t, "slip.verify", w.pA1) != 1 {
		t.Errorf("booking %s, verify events %d", got, w.auditCount(t, "slip.verify", w.pA1))
	}
}

func TestReplayExpiry_RejectSlipRepeatIsRefusedAndWritesNothing(t *testing.T) {
	w := newStaffWorld(t)
	path := "/api/v1/payments/" + w.pA1 + "/reject"
	body := map[string]string{"reason": "slip is for another day"}
	first := sendKeyed(t, w.h, path, body, w.finStaff, "reject-key-e01")
	if first.Code != http.StatusOK {
		t.Fatalf("first: %+v", first)
	}
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := sendKeyed(t, w.h, path, body, w.finStaff, "reject-key-e01")
	if repeat.Replay != "" || repeat.Code != http.StatusConflict || !strings.Contains(string(repeat.Body), "PAYMENT_NOT_PENDING") {
		t.Fatalf("the repeat was not refused: %+v", repeat)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
	if w.auditCount(t, "slip.reject", w.pA1) != 1 {
		t.Errorf("%d slip.reject events", w.auditCount(t, "slip.reject", w.pA1))
	}
}

// refund routes: a requested refund is made by the world helper (a paid booking cancelled by its player).
func TestReplayExpiry_RefundApproveRepeatIsRefusedAndChangesNothing(t *testing.T) {
	w := newRefundWorld(t)
	id := w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer)
	path := "/api/v1/refunds/" + id + "/approve"
	first := sendKeyed(t, w.h, path, map[string]string{}, w.finStaff, "refund-key-e01")
	if first.Code != http.StatusOK {
		t.Fatalf("first: %+v", first)
	}
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := sendKeyed(t, w.h, path, map[string]string{}, w.finStaff, "refund-key-e01")
	if repeat.Replay != "" || repeat.Code != http.StatusConflict || !strings.Contains(string(repeat.Body), "REFUND_STATE_CONFLICT") {
		t.Fatalf("the repeat was not refused as a state conflict: %+v", repeat)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
	if got := w.refundStatus(t, id); got != "approved" || w.ledgerPosts(t, id) != 0 {
		t.Errorf("refund is %s with %d ledger transactions", got, w.ledgerPosts(t, id))
	}
}

func TestReplayExpiry_RefundRejectRepeatIsRefusedAndChangesNothing(t *testing.T) {
	w := newRefundWorld(t)
	id := w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer)
	path := "/api/v1/refunds/" + id + "/reject"
	body := map[string]string{"reason": "slip does not match"}
	first := sendKeyed(t, w.h, path, body, w.finStaff, "refund-key-e02")
	if first.Code != http.StatusOK {
		t.Fatalf("first: %+v", first)
	}
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := sendKeyed(t, w.h, path, body, w.finStaff, "refund-key-e02")
	if repeat.Replay != "" || repeat.Code != http.StatusConflict || !strings.Contains(string(repeat.Body), "REFUND_STATE_CONFLICT") {
		t.Fatalf("the repeat was not refused as a state conflict: %+v", repeat)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
	if got := w.refundStatus(t, id); got != "rejected" {
		t.Errorf("refund is %s", got)
	}
}

func TestReplayExpiry_RefundCompleteRepeatPostsNoSecondLedgerTransaction(t *testing.T) {
	w := newRefundWorld(t)
	id := w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer)
	if code, body := w.act(t, "approve", id, map[string]string{}, w.finStaff, "refund-key-e03"); code != http.StatusOK {
		t.Fatalf("approve: %d %s", code, body)
	}
	path := "/api/v1/refunds/" + id + "/complete"
	body := map[string]string{"transfer_reference": transferRef}
	first := sendKeyed(t, w.h, path, body, w.finStaff, "refund-key-e04")
	if first.Code != http.StatusOK || w.ledgerPosts(t, id) != 1 {
		t.Fatalf("first: %+v, %d ledger transactions", first, w.ledgerPosts(t, id))
	}
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := sendKeyed(t, w.h, path, body, w.finStaff, "refund-key-e04")
	if repeat.Replay != "" || repeat.Code != http.StatusOK || !strings.Contains(string(repeat.Body), `"status":"completed"`) {
		t.Fatalf("repeat: %+v", repeat)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
	if got := w.refundStatus(t, id); got != "completed" || w.ledgerPosts(t, id) != 1 {
		t.Errorf("refund is %s with %d ledger transactions", got, w.ledgerPosts(t, id))
	}
}

// A paid booking cancelled by staff as the venue starts a refund request (the staff cancel world has the cancel route);
// the repeat must not start a second one.
func TestReplayExpiry_CancelOfAPaidBookingRepeatStartsNoSecondRefund(t *testing.T) {
	w := newStaffCancelWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	tok := w.asStaff(t, "fin@example.com", w.bA1, time.Hour)
	body := map[string]string{"reason": "court closed for rain"}
	path := "/api/v1/bookings/" + w.bA1 + "/cancel"
	first := sendKeyed(t, w.h, path, body, tok, "cancel-key-e05")
	if first.Code != http.StatusOK {
		t.Fatalf("first: %d %s", first.Code, first.Body)
	}
	if _, ok := w.refundOf(t, w.bA1); !ok {
		t.Fatal("the first cancel started no refund")
	}
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := sendKeyed(t, w.h, path, body, tok, "cancel-key-e05")
	if repeat.Replay != "" {
		t.Fatalf("the repeat was a replay: %+v", repeat)
	}
	// same effect, a different answer: the same refund id, without the explanation the first answer carried
	if repeat.Code != http.StatusOK || jsonField(t, repeat.Body, "refund_id") != jsonField(t, first.Body, "refund_id") ||
		jsonField(t, repeat.Body, "booking_status") != "cancelled" || strings.Contains(string(repeat.Body), "explanation") {
		t.Errorf("the repeat names another refund or outcome:\n%s\n%s", first.Body, repeat.Body)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
}

// The other routes the existing worlds reach. Non-money routes: what happens is pinned under a name that says it.
func TestReplayExpiry_RescheduleRepeatMovesTheBookingOnlyOnce(t *testing.T) {
	w := newRescheduleWorld(t)
	bid := w.confirmedAt(t, w.cA1, 10)
	path := "/api/v1/bookings/" + bid + "/reschedule"
	body := moveTo(w.cA1b, 16, 18, "court closed for repairs")
	first := sendKeyed(t, w.h, path, body, w.finStaff, "resched-key-e01")
	if first.Code != http.StatusOK || !strings.Contains(string(first.Body), `"changed":true`) {
		t.Fatalf("first: %+v", first)
	}
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := sendKeyed(t, w.h, path, body, w.finStaff, "resched-key-e01")
	// same effect, a different answer: changed is false the second time
	if repeat.Code != http.StatusOK || repeat.Replay != "" || !strings.Contains(string(repeat.Body), `"changed":false`) || !strings.Contains(string(repeat.Body), `"reschedule_no":1`) {
		t.Fatalf("repeat: %+v", repeat)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
	if s := w.snap(t, bid); s.Count != 1 || w.history(t, bid) != 1 {
		t.Errorf("booking after the repeat: %+v, %d history rows", s, w.history(t, bid))
	}
}

func TestReplayExpiry_CheckInRepeatAnswersChangedFalseAndWritesNothing(t *testing.T) {
	w := newStaffWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	tok := w.at(t, w.startOf(t, w.bA1), "desk@example.com")
	path := "/api/v1/bookings/" + w.bA1 + "/check-in"
	first := sendKeyed(t, w.h, path, map[string]string{}, tok, "checkin-key-e01")
	if first.Code != http.StatusOK || !strings.Contains(string(first.Body), `"changed":true`) {
		t.Fatalf("first: %+v", first)
	}
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := sendKeyed(t, w.h, path, map[string]string{}, tok, "checkin-key-e01")
	if repeat.Code != http.StatusOK || repeat.Replay != "" || !strings.Contains(string(repeat.Body), `"changed":false`) {
		t.Fatalf("repeat: %+v", repeat)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
}

// FINDING (not a money route): after the stored answer expired, a repeat of a blackout create makes a second blackout
// with its own id; nothing else in the service stops a second row for the same span. Recorded here so a later decision
// (a window, a unique span, a longer key life) flips it on purpose.
func TestReplayExpiry_BlackoutCreateRepeatMakesASecondBlackout(t *testing.T) {
	w := newBlackoutWorld(t)
	body := spanBody(testfixture.Day(5, 8), testfixture.Day(5, 10), "rain")
	first := w.send(t, http.MethodPost, blackoutsPath(w.cA1), body, w.closeTok, "black-key-e01")
	if first.Code != http.StatusCreated {
		t.Fatalf("first: %+v", first)
	}
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := w.send(t, http.MethodPost, blackoutsPath(w.cA1), body, w.closeTok, "black-key-e01")
	if repeat.Code != http.StatusCreated || repeat.Replay != "" || jsonField(t, repeat.Body, "id") == jsonField(t, first.Body, "id") {
		t.Fatalf("repeat: %+v", repeat)
	}
	if n := w.blackoutRows(t, w.cA1); n != 2 {
		t.Errorf("%d blackouts after the repeat, want 2 (the finding)", n)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); strings.Join(d, ",") != "audit_events +1,court_blackouts +1" {
		t.Errorf("rows added by the repeat: %v", d)
	}
}

func TestReplayExpiry_BlackoutLiftRepeatIsRefusedAndWritesNothing(t *testing.T) {
	w := newBlackoutWorld(t)
	made := w.send(t, http.MethodPost, blackoutsPath(w.cA1), spanBody(testfixture.Day(5, 8), testfixture.Day(5, 10), "rain"), w.closeTok, "black-key-e02")
	if made.Code != http.StatusCreated {
		t.Fatalf("create: %+v", made)
	}
	id := jsonField(t, made.Body, "id")
	lift := map[string]string{"reason": "wrong day"}
	first := w.send(t, http.MethodPost, liftPath(id), lift, w.closeTok, "black-key-e03")
	if first.Code != http.StatusOK {
		t.Fatalf("lift: %+v", first)
	}
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := w.send(t, http.MethodPost, liftPath(id), lift, w.closeTok, "black-key-e03")
	if repeat.Code != http.StatusConflict || repeat.Replay != "" || !strings.Contains(string(repeat.Body), "BLACKOUT_STATE_CONFLICT") {
		t.Fatalf("repeat: %+v", repeat)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
}

func TestReplayExpiry_CompleteRepeatAnswersChangedFalseAndWritesNothing(t *testing.T) {
	w := newStaffWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	var start, end time.Time
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT starts_at, ends_at FROM bookings WHERE id = $1`, w.bA1).Scan(&start, &end); err != nil {
		t.Fatal(err)
	}
	if r := sendKeyed(t, w.h, "/api/v1/bookings/"+w.bA1+"/check-in", map[string]string{}, w.at(t, start, "desk@example.com"), "life-key-e001"); r.Code != http.StatusOK {
		t.Fatalf("check-in: %+v", r)
	}
	tok := w.at(t, end, "desk@example.com")
	path := "/api/v1/bookings/" + w.bA1 + "/complete"
	first := sendKeyed(t, w.h, path, map[string]string{}, tok, "life-key-e002")
	if first.Code != http.StatusOK || !strings.Contains(string(first.Body), `"completed"`) {
		t.Fatalf("first: %+v", first)
	}
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := sendKeyed(t, w.h, path, map[string]string{}, tok, "life-key-e002")
	if repeat.Code != http.StatusOK || repeat.Replay != "" || !strings.Contains(string(repeat.Body), `"status":"completed"`) || !strings.Contains(string(repeat.Body), `"changed":false`) {
		t.Fatalf("repeat: %+v", repeat)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
}

func TestReplayExpiry_NoShowRepeatAnswersChangedFalseAndWritesNothing(t *testing.T) {
	w := newStaffWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	tok := w.at(t, w.startOf(t, w.bA1).Add(windowCloses*time.Minute+time.Minute), "fin@example.com")
	path := "/api/v1/bookings/" + w.bA1 + "/no-show"
	body := map[string]string{"reason": "absent"}
	first := sendKeyed(t, w.h, path, body, tok, "life-key-e003")
	if first.Code != http.StatusOK || !strings.Contains(string(first.Body), `"no_show"`) {
		t.Fatalf("first: %+v", first)
	}
	expireStoredAnswers(t, w.h.env)
	before := takeSnapshot(t, w.h.env)
	repeat := sendKeyed(t, w.h, path, body, tok, "life-key-e003")
	if repeat.Code != http.StatusOK || repeat.Replay != "" || !strings.Contains(string(repeat.Body), `"status":"no_show"`) || !strings.Contains(string(repeat.Body), `"changed":false`) {
		t.Fatalf("repeat: %+v", repeat)
	}
	if d := before.changed(takeSnapshot(t, w.h.env)); len(d) != 0 {
		t.Errorf("the repeat changed rows: %v", d)
	}
}
