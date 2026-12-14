package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/refund"
	"backspin/backend/internal/testfixture"
)

// Slice 22: staff decide and complete refunds.

const transferRef = "TRF-7731-DISTINCT"

// refundWorld adds a staff member of the other organization and helpers to create requested refunds.
type refundWorld struct {
	*staffWorld
	orgBTok string
}

func newRefundWorld(t *testing.T) *refundWorld {
	t.Helper()
	w := &refundWorld{staffWorld: newStaffWorld(t)}
	id := w.h.user(t, "ownerb@example.com")
	w.h.member(t, id, testdb.OrgB, "owner", "", nil)
	w.orgBTok = w.h.signIn(t, "ownerb@example.com").Access
	return w
}

// requested confirms the booking's payment, cancels the booking as its player 48 hours before the start and returns
// the requested refund.
func (w *refundWorld) requested(t *testing.T, org, bookingID, paymentID, player string) string {
	t.Helper()
	ctx := context.Background()
	w.confirm(t, paymentID, w.userID(t, "owner@example.com"))
	var start time.Time
	if err := w.h.env.Owner.QueryRow(ctx, `SELECT starts_at FROM bookings WHERE id = $1`, bookingID).Scan(&start); err != nil {
		t.Fatal(err)
	}
	var id string
	err := w.h.env.App.WithTenantTx(ctx, w.h.tenant(org), func(tx pgx.Tx) error {
		r, err := payment.CancelBooking(ctx, tx, payment.CancelInput{BookingID: bookingID, ActorID: player, Reason: "cannot play", Initiator: refund.Customer, Now: start.Add(-48 * time.Hour)})
		id = r.RefundID
		return err
	})
	if err != nil || id == "" {
		t.Fatalf("refund: %q %v", id, err)
	}
	return id
}

// bookFor books 12:00-14:00 tomorrow on court cA1 for a user and returns the booking and its payment.
func (w *staffWorld) bookFor(t *testing.T, user, key string) (string, string) {
	t.Helper()
	ctx, now := context.Background(), w.h.opts.Now()
	var bid, pid string
	err := w.h.env.App.WithTenantTx(ctx, w.h.tenant(testdb.OrgA), func(tx pgx.Tx) error {
		b, err := booking.Create(ctx, tx, booking.CreateInput{UserID: user, CourtID: w.cA1, IdempotencyKey: key, Start: testfixture.Tomorrow(12), End: testfixture.Tomorrow(14), Now: now})
		if err != nil {
			return err
		}
		in, err := payment.CreateIntent(ctx, tx, b.ID, now)
		if err != nil {
			return err
		}
		if _, err = payment.SubmitSlip(ctx, tx, payment.SlipInput{BookingID: b.ID, SlipRef: "slip-self", SlipSHA256: strings.Repeat("c", 64), Now: now}); err != nil {
			return err
		}
		bid, pid = b.ID, in.ID
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return bid, pid
}

func (w *refundWorld) refundStatus(t *testing.T, id string) string {
	t.Helper()
	var s string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT status FROM refunds WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (w *refundWorld) ledgerPosts(t *testing.T, id string) (n int) {
	t.Helper()
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT count(*) FROM ledger_transactions WHERE reference_type = 'refund' AND reference_id = $1`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (w *refundWorld) act(t *testing.T, action, id string, body any, tok, key string) (int, []byte) {
	t.Helper()
	resp, b := postKey(t, w.staffWorld, "/api/v1/refunds/"+id+"/"+action, body, tok, key)
	return resp.StatusCode, b
}

// bodyFor is a valid body of each action.
func bodyFor(action string) map[string]string {
	switch action {
	case "reject":
		return map[string]string{"reason": "does not match"}
	case "complete":
		return map[string]string{"transfer_reference": transferRef}
	}
	return map[string]string{}
}

var actions = []string{"approve", "reject", "complete"}

type refundOut struct {
	RefundID string `json:"refund_id"`
	Status   string `json:"status"`
}

func TestRefundRoutes_ApproveThenCompleteLedgersOnceAndAudits(t *testing.T) {
	w := newRefundWorld(t)
	id := w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer)
	code, body := w.act(t, "approve", id, map[string]string{}, w.finStaff, k1)
	var out refundOut
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil || out.Status != "approved" || out.RefundID != id {
		t.Fatalf("approve: %d %s", code, body)
	}
	code, body = w.act(t, "complete", id, map[string]string{"transfer_reference": transferRef}, w.finStaff, k2)
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil || out.Status != "completed" {
		t.Fatalf("complete: %d %s", code, body)
	}
	if n := w.ledgerPosts(t, id); n != 1 {
		t.Fatalf("%d ledger transactions", n)
	}
	fin := w.userID(t, "fin@example.com")
	for _, action := range []string{"refund.approve", "refund.complete"} {
		var actor string
		if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT actor_id::text FROM audit_events WHERE action = $1 AND target_id = $2`, action, id).Scan(&actor); err != nil || actor != fin {
			t.Fatalf("%s: actor %q %v", action, actor, err)
		}
	}
}

func TestRefundRoutes_RejectNeedsAReasonAndFreesThePayment(t *testing.T) {
	w := newRefundWorld(t)
	id := w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer)
	for name, reason := range map[string]string{"empty": "", "blank": "  ", "501": strings.Repeat("x", 501)} {
		if code, body := w.act(t, "reject", id, map[string]string{"reason": reason}, w.finStaff, k1); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	code, body := w.act(t, "reject", id, map[string]string{"reason": "slip does not match"}, w.finStaff, k2)
	var out refundOut
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil || out.Status != "rejected" {
		t.Fatalf("%d %s", code, body)
	}
	if got := w.refundStatus(t, id); got != "rejected" || w.ledgerPosts(t, id) != 0 {
		t.Fatalf("refund is %s", got)
	}
}

func TestRefundRoutes_TheRequesterCannotDecide(t *testing.T) {
	w := newRefundWorld(t)
	fin := w.userID(t, "fin@example.com")
	bid, pid := w.bookFor(t, fin, "self-book-0001")
	id := w.requested(t, testdb.OrgA, bid, pid, fin)
	for _, action := range []string{"approve", "reject"} {
		body := map[string]string{}
		if action == "reject" {
			body["reason"] = "mine"
		}
		if code, body := w.act(t, action, id, body, w.finStaff, k1); code != http.StatusForbidden || decodeError(t, body).Code != "SELF_APPROVAL_FORBIDDEN" {
			t.Errorf("%s by the requester: %d %s", action, code, body)
		}
	}
	if got := w.refundStatus(t, id); got != "requested" {
		t.Fatalf("refund is %s", got)
	}
	if code, body := w.act(t, "approve", id, map[string]string{}, w.owner, k2); code != http.StatusOK {
		t.Fatalf("another person: %d %s", code, body)
	}
}

func TestRefundRoutes_WrongStateIs409AndACompleteRepeatIs200(t *testing.T) {
	w := newRefundWorld(t)
	id := w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer)
	if code, body := w.act(t, "complete", id, map[string]string{"transfer_reference": transferRef}, w.finStaff, k1); code != http.StatusConflict {
		t.Fatalf("complete a requested refund: %d %s", code, body)
	}
	if code, _ := w.act(t, "approve", id, map[string]string{}, w.finStaff, k1); code != http.StatusOK {
		t.Fatal("approve")
	}
	if code, body := w.act(t, "approve", id, map[string]string{}, w.finStaff, k2); code != http.StatusConflict {
		t.Fatalf("approve twice: %d %s", code, body)
	}
	if code, body := w.act(t, "reject", id, map[string]string{"reason": "late"}, w.finStaff, k2); code != http.StatusConflict {
		t.Fatalf("reject an approved refund: %d %s", code, body)
	}
	for i := 0; i < 2; i++ {
		if code, body := w.act(t, "complete", id, map[string]string{"transfer_reference": transferRef}, w.finStaff, k3); code != http.StatusOK {
			t.Fatalf("complete #%d: %d %s", i, code, body)
		}
	}
	if n := w.ledgerPosts(t, id); n != 1 {
		t.Fatalf("%d ledger transactions", n)
	}
}

func TestRefundRoutes_ParallelCompletesPostOnce(t *testing.T) {
	w := newRefundWorld(t)
	id := w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer)
	if code, _ := w.act(t, "approve", id, map[string]string{}, w.finStaff, k1); code != http.StatusOK {
		t.Fatal("approve")
	}
	var wg sync.WaitGroup
	codes := make([]int, 8)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, _ := postKey(t, w.staffWorld, "/api/v1/refunds/"+id+"/complete", map[string]string{"transfer_reference": transferRef}, w.finStaff, k2)
			codes[i] = resp.StatusCode
		}()
	}
	wg.Wait()
	for i, c := range codes {
		if c != http.StatusOK {
			t.Errorf("call %d: %d", i, c)
		}
	}
	if n := w.ledgerPosts(t, id); n != 1 {
		t.Fatalf("%d ledger transactions", n)
	}
}

// Review focus 1.
func TestRefundRoutes_OtherVenueAndOtherOrganizationAreRefused(t *testing.T) {
	w := newRefundWorld(t)
	id := w.requested(t, testdb.OrgA, w.bA2, w.pA2, w.customer) // a refund of venue 2; fin staff only has venue 1
	for _, action := range actions {
		before := w.denials(t)
		if code, body := w.act(t, action, id, bodyFor(action), w.finStaff, k1); code != http.StatusForbidden {
			t.Fatalf("%s by staff of another venue: %d %s", action, code, body)
		}
		if w.denials(t) != before+1 {
			t.Fatalf("%s: denial events %d -> %d", action, before, w.denials(t))
		}
	}
	var first string
	for label, c := range map[string]struct{ tok, id string }{
		"other organization": {w.orgBTok, id}, "unknown": {w.owner, "00000000-0000-4000-8000-000000000009"},
		"malformed": {w.owner, "not-a-uuid"}, "no membership": {w.noGrant, id},
	} {
		for _, action := range actions {
			code, body := w.act(t, action, c.id, bodyFor(action), c.tok, k2)
			if code != http.StatusNotFound {
				t.Fatalf("%s %s: %d %s", label, action, code, body)
			}
			if s := stable(t, body); first == "" {
				first = s
			} else if s != first {
				t.Fatalf("%s %s: the 404 body differs", label, action)
			}
		}
	}
	if got := w.refundStatus(t, id); got != "requested" {
		t.Fatalf("refund is %s", got)
	}
}

func TestRefundRoutes_NeedsTheFunctionAndAKey(t *testing.T) {
	w := newRefundWorld(t)
	id := w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer)
	if resp, _ := post(t, w.h.app, "/api/v1/refunds/"+id+"/approve", map[string]string{}, map[string]string{"Idempotency-Key": k1}); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token: %d", resp.StatusCode)
	}
	for _, action := range actions {
		if code, body := w.act(t, action, id, bodyFor(action), w.deskStaff, k1); code != http.StatusForbidden {
			t.Fatalf("%s by staff without bookings.manage: %d %s", action, code, body)
		}
	}
	for _, key := range []string{"", "short", strings.Repeat("k", 129)} {
		for _, action := range actions {
			if code, body := w.act(t, action, id, bodyFor(action), w.finStaff, key); code != http.StatusBadRequest {
				t.Errorf("%s with key %q: %d %s", action, key, code, body)
			}
		}
	}
	if got := w.refundStatus(t, id); got != "requested" {
		t.Fatalf("refund is %s", got)
	}
}

func TestRefundRoutes_BodiesAreStrict(t *testing.T) {
	w := newRefundWorld(t)
	id := w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer)
	if code, _ := w.act(t, "approve", id, map[string]any{"amount": 1}, w.finStaff, k1); code != http.StatusBadRequest {
		t.Errorf("approve with a field: %d", code)
	}
	if code, _ := w.act(t, "reject", id, `{"reason":"x"} {}`, w.finStaff, k1); code != http.StatusBadRequest {
		t.Errorf("reject with trailing data: %d", code)
	}
	if code, _ := w.act(t, "approve", id, map[string]string{}, w.finStaff, k2); code != http.StatusOK {
		t.Fatal("approve")
	}
	for name, c := range map[string]struct {
		body any
		want int
	}{
		"extra field": {map[string]any{"transfer_reference": "x", "amount": 1}, http.StatusBadRequest},
		"empty":       {map[string]string{"transfer_reference": ""}, http.StatusUnprocessableEntity},
		"blank":       {map[string]string{"transfer_reference": "  "}, http.StatusUnprocessableEntity},
		"201 chars":   {map[string]string{"transfer_reference": strings.Repeat("x", 201)}, http.StatusUnprocessableEntity},
		"missing":     {map[string]string{}, http.StatusUnprocessableEntity},
	} {
		if code, body := w.act(t, "complete", id, c.body, w.finStaff, k3); code != c.want {
			t.Errorf("complete %s: %d %s, want %d", name, code, body, c.want)
		}
	}
	if got := w.refundStatus(t, id); got != "approved" {
		t.Fatalf("refund is %s", got)
	}
}

// Review focus 4: the transfer reference is stored on the refund and nowhere else.
func TestRefundRoutes_TheTransferReferenceStaysOut(t *testing.T) {
	w := newRefundWorld(t)
	id := w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer)
	// a failing completion (the refund is only requested) must not leak it either
	code, body := w.act(t, "complete", id, map[string]string{"transfer_reference": transferRef}, w.finStaff, k1)
	if code != http.StatusConflict || strings.Contains(string(body), transferRef) {
		t.Fatalf("failing completion: %d %s", code, body)
	}
	if code, _ := w.act(t, "approve", id, map[string]string{}, w.finStaff, k2); code != http.StatusOK {
		t.Fatal("approve")
	}
	code, body = w.act(t, "complete", id, map[string]string{"transfer_reference": transferRef}, w.finStaff, k3)
	if code != http.StatusOK || strings.Contains(string(body), transferRef) {
		t.Fatalf("completion: %d %s", code, body)
	}
	var audits string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT COALESCE(string_agg(reason || detail::text || correlation_id, ' '), '') FROM audit_events WHERE target_id = $1`, id).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(audits, transferRef) || strings.Contains(w.h.logs.String(), transferRef) {
		t.Fatal("the transfer reference leaked into an audit event or the logs")
	}
	var stored string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT transfer_ref FROM refunds WHERE id = $1`, id).Scan(&stored); err != nil || stored != transferRef {
		t.Fatalf("the refund row holds %q %v", stored, err)
	}
}
