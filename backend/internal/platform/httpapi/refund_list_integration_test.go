package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// Slice 22: GET /api/v1/venues/:id/refunds.

type refundItem struct {
	RefundID        string `json:"refund_id"`
	BookingID       string `json:"booking_id"`
	Status          string `json:"status"`
	Kind            string `json:"kind"`
	Initiator       string `json:"initiator"`
	Percent         int    `json:"percent"`
	Explanation     string `json:"explanation"`
	Reason          string `json:"reason"`
	RequestedAt     string `json:"requested_at"`
	DecidedAt       string `json:"decided_at"`
	RejectionReason string `json:"rejection_reason"`
	CompletedAt     string `json:"completed_at"`
	Amount          struct {
		AmountMinor int64  `json:"amount_minor"`
		Currency    string `json:"currency"`
	} `json:"amount"`
}

func (w *refundWorld) list(t *testing.T, venue, query, tok string) (int, []refundItem, []byte) {
	t.Helper()
	code, body := do(t, w.h.app, http.MethodGet, "/api/v1/venues/"+venue+"/refunds"+query, bearer(tok))
	var out struct {
		Items []refundItem `json:"items"`
	}
	if code.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
	}
	return code.StatusCode, out.Items, body
}

func TestRefundList_ShowsOnlyTheVenuesOpenRefundsNewestFirst(t *testing.T) {
	w := newRefundWorld(t)
	r1 := w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer) // venue 1, play at 17:00
	bid, pid := w.bookFor(t, w.customer, "list-book-0001")      // venue 1, play at 12:00, so it was requested earlier
	r2 := w.requested(t, testdb.OrgA, bid, pid, w.customer)
	w.requested(t, testdb.OrgA, w.bA2, w.pA2, w.customer) // venue 2: not in the list of venue 1
	code, items, body := w.list(t, w.vA1, "", w.finStaff)
	if code != http.StatusOK || len(items) != 2 || items[0].RefundID != r1 || items[1].RefundID != r2 {
		t.Fatalf("%d %s", code, body)
	}
	it := items[0]
	if it.Status != "requested" || it.Kind != "cancellation" || it.Initiator != "customer" || it.Percent != 100 || it.Amount.AmountMinor <= 0 || it.Amount.Currency != "THB" ||
		it.Explanation == "" || it.Reason != "cannot play" || it.RequestedAt == "" || it.BookingID != w.bA1 || it.DecidedAt != "" || it.CompletedAt != "" {
		t.Fatalf("%+v", it)
	}
	// an approved one stays in the default list, a rejected one leaves it
	if c, _ := w.act(t, "approve", r1, map[string]string{}, w.finStaff, k1); c != http.StatusOK {
		t.Fatal("approve")
	}
	if c, _ := w.act(t, "reject", r2, map[string]string{"reason": "no"}, w.finStaff, k2); c != http.StatusOK {
		t.Fatal("reject")
	}
	_, items, body = w.list(t, w.vA1, "", w.finStaff)
	if len(items) != 1 || items[0].Status != "approved" || items[0].DecidedAt == "" {
		t.Fatalf("%s", body)
	}
}

func TestRefundList_StatusFilterAndValidation(t *testing.T) {
	w := newRefundWorld(t)
	r1 := w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer)
	if c, _ := w.act(t, "reject", r1, map[string]string{"reason": "does not match"}, w.finStaff, k1); c != http.StatusOK {
		t.Fatal("reject")
	}
	code, items, body := w.list(t, w.vA1, "?status=rejected", w.finStaff)
	if code != http.StatusOK || len(items) != 1 || items[0].RejectionReason != "does not match" {
		t.Fatalf("%d %s", code, body)
	}
	for _, q := range []string{"?status=requested", "?status=completed", "?status=approved"} {
		if _, items, _ := w.list(t, w.vA1, q, w.finStaff); len(items) != 0 {
			t.Errorf("%s: %d items", q, len(items))
		}
	}
	for _, q := range []string{"?status=bogus", "?status=", "?status=requested,approved", "?status=REQUESTED"} {
		code, _, body := w.list(t, w.vA1, q, w.finStaff)
		if code != http.StatusUnprocessableEntity || len(decodeError(t, body).FieldErrors) != 1 || decodeError(t, body).FieldErrors[0].Field != "status" {
			t.Errorf("%s: %d %s", q, code, body)
		}
	}
}

func TestRefundList_HidesIdentitiesAndTheTransferReference(t *testing.T) {
	w := newRefundWorld(t)
	id := w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer)
	for _, c := range []struct {
		action string
		body   map[string]string
	}{{"approve", map[string]string{}}, {"complete", map[string]string{"transfer_reference": transferRef}}} {
		if code, b := w.act(t, c.action, id, c.body, w.finStaff, k1+c.action); code != http.StatusOK {
			t.Fatalf("%s: %d %s", c.action, code, b)
		}
	}
	code, items, body := w.list(t, w.vA1, "?status=completed", w.finStaff)
	if code != http.StatusOK || len(items) != 1 || items[0].CompletedAt == "" {
		t.Fatalf("%d %s", code, body)
	}
	low := strings.ToLower(string(body))
	for _, f := range []string{w.customer, w.userID(t, "fin@example.com"), testdb.OrgA, "requested_by", "user_id", "organization_id", "transfer", strings.ToLower(transferRef)} {
		if strings.Contains(low, strings.ToLower(f)) {
			t.Errorf("the list contains %q", f)
		}
	}
}

func TestRefundList_NeedsTheFunctionOnTheVenue(t *testing.T) {
	w := newRefundWorld(t)
	w.requested(t, testdb.OrgA, w.bA1, w.pA1, w.customer)
	if resp, _ := do(t, w.h.app, http.MethodGet, "/api/v1/venues/"+w.vA1+"/refunds", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token: %d", resp.StatusCode)
	}
	before := w.denials(t)
	if code, _, body := w.list(t, w.vA2, "", w.finStaff); code != http.StatusForbidden {
		t.Fatalf("another venue: %d %s", code, body)
	}
	if code, _, body := w.list(t, w.vA1, "", w.deskStaff); code != http.StatusForbidden {
		t.Fatalf("without bookings.manage: %d %s", code, body)
	}
	if w.denials(t) != before+2 {
		t.Fatalf("denial events %d -> %d", before, w.denials(t))
	}
	if code, _, body := w.list(t, w.vA1, "", w.orgBTok); code != http.StatusNotFound {
		t.Fatalf("other organization: %d %s", code, body)
	}
	if code, items, _ := w.list(t, w.vA1, "", w.owner); code != http.StatusOK || len(items) != 1 {
		t.Fatalf("owner: %d %d", code, len(items))
	}
}

func TestRefundList_CapsAtOneHundred(t *testing.T) {
	w := newRefundWorld(t)
	ctx := context.Background()
	var court, venue, org string
	if err := w.h.env.Owner.QueryRow(ctx, `SELECT c.id::text, c.venue_id::text, c.organization_id::text FROM courts c WHERE c.id = $1`, w.cA1).Scan(&court, &venue, &org); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 101; i++ {
		start := testfixture.Day(2+i/10, 6+i%10).UTC()
		var bid, pid string
		if err := w.h.env.Owner.QueryRow(ctx, `INSERT INTO bookings (user_id, organization_id, venue_id, court_id, starts_at, ends_at, timezone, status, quote_snapshot, policy_snapshot, price_total_minor, currency)
VALUES ($1, $2, $3, $4, $5, $6, 'Asia/Bangkok', 'cancelled', '{}', '{}', 100, 'THB') RETURNING id::text`, w.customer, org, venue, court, start, start.Add(time.Hour)).Scan(&bid); err != nil {
			t.Fatal(err)
		}
		if err := w.h.env.Owner.QueryRow(ctx, `INSERT INTO payment_intents (organization_id, booking_id, method, amount_minor, currency, status) VALUES ($1, $2, 'bank_transfer_slip', 100, 'THB', 'succeeded') RETURNING id::text`, org, bid).Scan(&pid); err != nil {
			t.Fatal(err)
		}
		if _, err := w.h.env.Owner.Exec(ctx, `INSERT INTO refunds (organization_id, payment_id, booking_id, kind, initiator, status, amount_minor, currency, percent, explanation, reason, requested_by, requested_at)
VALUES ($1, $2, $3, 'cancellation', 'customer', 'requested', 50, 'THB', 50, $4, 'seed', $5, $6)`, org, pid, bid, fmt.Sprint("seed ", i), w.customer, start.Add(-72*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	code, items, body := w.list(t, w.vA1, "", w.finStaff)
	if code != http.StatusOK || len(items) != 100 {
		t.Fatalf("%d items %s", len(items), body[:80])
	}
}
