package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"backspin/backend/internal/platform/testdb"
)

// Slice 23: staff cancel a booking on the shared cancel route, as the venue.

type staffCancelWorld struct {
	*writerWorld
	orgBTok string
}

func newStaffCancelWorld(t *testing.T) *staffCancelWorld {
	t.Helper()
	w := &staffCancelWorld{writerWorld: newWriterWorld(t)}
	id := w.h.user(t, "ownerb2@example.com")
	w.h.member(t, id, testdb.OrgB, "owner", "", nil)
	w.orgBTok = w.h.signIn(t, "ownerb2@example.com").Access
	return w
}

// asStaff signs the staff member in with the clock set before the booking's start.
func (w *staffCancelWorld) asStaff(t *testing.T, email, bookingID string, before time.Duration) string {
	t.Helper()
	return w.at(t, w.startOf(t, bookingID).Add(-before), email)
}

type refundRow struct {
	ID, Status, Initiator, RequestedBy string
	Amount                             int64
}

func (w *staffCancelWorld) refundOf(t *testing.T, bookingID string) (r refundRow, ok bool) {
	t.Helper()
	err := w.h.env.Owner.QueryRow(context.Background(), `SELECT id::text, status, initiator, requested_by::text, amount_minor FROM refunds WHERE booking_id = $1`, bookingID).
		Scan(&r.ID, &r.Status, &r.Initiator, &r.RequestedBy, &r.Amount)
	return r, err == nil
}

func TestStaffCancel_ConfirmedBookingGetsAVenueRefundRequestedByTheStaffMember(t *testing.T) {
	w := newStaffCancelWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	tok := w.asStaff(t, "fin@example.com", w.bA1, time.Hour) // one hour before: the customer tier is 0%, the venue's is 100%
	amount, _ := w.paymentAmount(t, w.pA1)
	code, body := w.cancel(t, tok, w.bA1, "cancel-key-0001", map[string]string{"reason": "court closed for rain"})
	var out cancelBody
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil || out.BookingStatus != "cancelled" || out.RefundID == "" || out.Refund == nil || out.Refund.Percent != 100 || out.Refund.Amount.AmountMinor != amount {
		t.Fatalf("%d %s %v", code, body, err)
	}
	r, ok := w.refundOf(t, w.bA1)
	fin := w.userID(t, "fin@example.com")
	if !ok || r.Status != "requested" || r.Initiator != "venue" || r.RequestedBy != fin || r.Amount != amount || r.ID != out.RefundID {
		t.Fatalf("refund row: %+v %v", r, ok)
	}
	var actor, initiator string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT actor_id::text, detail->>'initiator' FROM audit_events WHERE action = 'booking.cancel' AND target_id = $1`, w.bA1).Scan(&actor, &initiator); err != nil || actor != fin || initiator != "venue" {
		t.Fatalf("audit: %q %q %v", actor, initiator, err)
	}
	if got := w.bookingStatus(t, w.bA1); got != "cancelled" {
		t.Fatalf("booking is %s", got)
	}
	for _, f := range []string{w.customer, "organization_id", "user_id", "requested_by"} {
		if strings.Contains(strings.ToLower(string(body)), strings.ToLower(f)) {
			t.Errorf("the answer contains %q", f)
		}
	}
}

func TestStaffCancel_UnpaidBookingIsReleasedWithNoRefund(t *testing.T) {
	w := newStaffCancelWorld(t)
	h := w.hold(t, w.newTok, "staff-hold-0001", 6)
	tok := w.at(t, w.h.opts.Now(), "fin@example.com")
	code, body := w.cancel(t, tok, h.Booking.ID, "cancel-key-0002", reasonBody)
	var out cancelBody
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil || out.BookingStatus != "cancelled" || out.RefundID != "" {
		t.Fatalf("%d %s", code, body)
	}
	if _, ok := w.refundOf(t, h.Booking.ID); ok {
		t.Fatal("an unpaid booking got a refund")
	}
	w.hold(t, w.otherTok, "staff-hold-0002", 6) // the slot is free again
}

func TestStaffCancel_TheRequesterCannotApproveTheVenueRefund(t *testing.T) {
	w := newStaffCancelWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	tok := w.asStaff(t, "fin@example.com", w.bA1, 48*time.Hour)
	if code, body := w.cancel(t, tok, w.bA1, "cancel-key-0003", reasonBody); code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	r, _ := w.refundOf(t, w.bA1)
	if code, body := w.postP(t, "/api/v1/refunds/"+r.ID+"/approve", map[string]string{}, tok, "approve-key-001"); code != http.StatusConflict {
		t.Fatalf("the requester approving: %d %s", code, body)
	}
	owner := w.at(t, w.h.opts.Now(), "owner@example.com")
	if code, body := w.postP(t, "/api/v1/refunds/"+r.ID+"/approve", map[string]string{}, owner, "approve-key-002"); code != http.StatusOK {
		t.Fatalf("another holder approving: %d %s", code, body)
	}
}

// Review focus 2: staff cancelling their own booking get the customer's terms.
func TestStaffCancel_OwnBookingGetsCustomerTerms(t *testing.T) {
	w := newStaffCancelWorld(t)
	fin := w.userID(t, "fin@example.com")
	bid, pid := w.bookFor(t, fin, "own-staff-book-1")
	w.confirm(t, pid, w.userID(t, "owner@example.com"))
	tok := w.asStaff(t, "fin@example.com", bid, time.Hour) // customer tier 0% here; the venue's would be 100%
	code, body := w.cancel(t, tok, bid, "cancel-key-0004", reasonBody)
	var out cancelBody
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil || out.RefundID != "" || out.Refund == nil || out.Refund.Percent != 0 {
		t.Fatalf("%d %s", code, body)
	}
	if _, ok := w.refundOf(t, bid); ok {
		t.Fatal("staff cancelling their own booking got the venue refund")
	}
}

func TestStaffCancel_AfterTheStartIs409AndARepeatKeepsTheFirstResult(t *testing.T) {
	w := newStaffCancelWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	w.confirm(t, w.pA2, w.userID(t, "owner@example.com"))
	late := w.asStaff(t, "fin@example.com", w.bA1, -time.Minute)
	if code, body := w.cancel(t, late, w.bA1, "late-key-00001", reasonBody); code != http.StatusConflict {
		t.Fatalf("after the start: %d %s", code, body)
	}
	if got := w.bookingStatus(t, w.bA1); got != "confirmed" {
		t.Fatalf("booking is %s", got)
	}
	// bA2 belongs to venue 2, where fin has no function: use the owner for it
	tok := w.at(t, w.startOf(t, w.bA2).Add(-48*time.Hour), "owner@example.com")
	code, body := w.cancel(t, tok, w.bA2, "late-key-00002", reasonBody)
	var first, again cancelBody
	if err := json.Unmarshal(body, &first); code != http.StatusOK || err != nil || first.RefundID == "" {
		t.Fatalf("%d %s", code, body)
	}
	tok = w.at(t, w.startOf(t, w.bA2).Add(time.Hour), "owner@example.com")
	code, body = w.cancel(t, tok, w.bA2, "late-key-00002", reasonBody)
	if err := json.Unmarshal(body, &again); code != http.StatusOK || err != nil || again.RefundID != first.RefundID {
		t.Fatalf("repeat: %d %s", code, body)
	}
}

func TestStaffCancel_ParallelCancelsMakeOneRefund(t *testing.T) {
	w := newStaffCancelWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	tok := w.asStaff(t, "fin@example.com", w.bA1, 48*time.Hour)
	var wg sync.WaitGroup
	codes := make([]int, 8)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, _ := postKey(t, w.staffWorld, w.cancelPath(w.bA1), reasonBody, tok, "par-key-000001")
			codes[i] = resp.StatusCode
		}()
	}
	wg.Wait()
	for i, c := range codes {
		if c != http.StatusOK {
			t.Errorf("call %d: %d", i, c)
		}
	}
	if n := w.refundRows(t, w.bA1); n != 1 {
		t.Fatalf("%d refund rows", n)
	}
}

// Review focus 1.
func TestStaffCancel_OtherVenueOtherOrganizationAndPlayersAreRefused(t *testing.T) {
	w := newStaffCancelWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	before := w.denials(t)
	if code, body := w.cancel(t, w.deskStaff, w.bA1, "ref-key-000001", reasonBody); code != http.StatusForbidden {
		t.Fatalf("staff without bookings.manage: %d %s", code, body)
	}
	if code, body := w.cancel(t, w.finStaff, w.bA2, "ref-key-000002", reasonBody); code != http.StatusForbidden {
		t.Fatalf("staff of another venue: %d %s", code, body)
	}
	if w.denials(t) != before+2 {
		t.Fatalf("denial events %d -> %d", before, w.denials(t))
	}
	var first string
	for label, c := range map[string]struct{ tok, id string }{
		"other player": {w.otherTok, w.bA1}, "other organization": {w.orgBTok, w.bA1},
		"unknown": {w.owner, "00000000-0000-4000-8000-000000000009"}, "malformed": {w.owner, "not-a-uuid"},
	} {
		code, body := w.cancel(t, c.tok, c.id, "ref-key-000003", reasonBody)
		if code != http.StatusNotFound {
			t.Fatalf("%s: %d %s", label, code, body)
		}
		if s := stable(t, body); first == "" {
			first = s
		} else if s != first {
			t.Fatalf("%s: the 404 body differs", label)
		}
	}
	if w.denials(t) != before+2 {
		t.Fatal("404 answers must not write denial events")
	}
	if got := w.bookingStatus(t, w.bA1); got != "confirmed" || w.refundRows(t, w.bA1) != 0 || w.bookingStatus(t, w.bA2) != "awaiting_payment" {
		t.Fatalf("a refused request changed a booking: %s", got)
	}
}

func TestStaffCancel_NeedsAKeyAndAValidReason(t *testing.T) {
	w := newStaffCancelWorld(t)
	for _, key := range []string{"", "short", strings.Repeat("k", 129)} {
		if code, body := w.cancel(t, w.finStaff, w.bA1, key, reasonBody); code != http.StatusBadRequest {
			t.Errorf("key %q: %d %s", key, code, body)
		}
	}
	for name, body := range map[string]any{"empty": map[string]string{"reason": ""}, "blank": map[string]string{"reason": "  "}, "501": map[string]string{"reason": strings.Repeat("x", 501)}} {
		if code, b := w.cancel(t, w.finStaff, w.bA1, "val-key-000001", body); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, code, b)
		}
	}
	if code, _ := w.cancel(t, w.finStaff, w.bA1, "val-key-000002", map[string]any{"reason": "x", "initiator": "customer"}); code != http.StatusBadRequest {
		t.Errorf("unknown field: %d", code)
	}
	if got := w.bookingStatus(t, w.bA1); got != "awaiting_payment" {
		t.Fatalf("a refused request changed the booking: %s", got)
	}
}
