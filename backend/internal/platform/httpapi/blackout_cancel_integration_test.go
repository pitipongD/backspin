package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// Slice 31: closing a court can cancel the bookings inside it (needs bookings.manage as well as blackouts.manage).

type cancelWorld struct {
	*blackoutWorld
	closer, approver string // tokens
}

func newCancelWorld(t *testing.T) *cancelWorld {
	t.Helper()
	w := &cancelWorld{blackoutWorld: newBlackoutWorld(t)}
	w.h.member(t, w.h.user(t, "closer@example.com"), testdb.OrgA, "staff", w.vA1, []string{"blackouts.manage", "bookings.manage"})
	w.h.member(t, w.h.user(t, "approver@example.com"), testdb.OrgA, "staff", w.vA1, []string{"bookings.manage"})
	w.closer = w.h.signIn(t, "closer@example.com").Access
	w.approver = w.h.signIn(t, "approver@example.com").Access
	return w
}

type cancelOut struct {
	blackoutOut
	Cancelled []struct {
		BookingID         string `json:"booking_id"`
		RefundID          string `json:"refund_id"`
		RefundAmountMinor int64  `json:"refund_amount_minor"`
	} `json:"cancelled_bookings"`
	Skipped []struct {
		BookingID string `json:"booking_id"`
		Reason    string `json:"reason"`
	} `json:"skipped_bookings"`
	raw string
}

func (w *cancelWorld) closeAndCancel(t *testing.T, tok, key string, start, end time.Time, flag any) (int, cancelOut, []byte) {
	t.Helper()
	body := spanBody(start, end, "resurfacing")
	if flag != nil {
		body["cancel_conflicting_bookings"] = flag
	}
	code, raw := w.sendBlackout(t, http.MethodPost, blackoutsPath(w.cA1), body, tok, key)
	var out cancelOut
	_ = json.Unmarshal(raw, &out)
	out.raw = string(raw)
	return code, out, raw
}

func TestBlackoutCancel_FlagFalseOnlyReports(t *testing.T) {
	w := newCancelWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	for _, flag := range []any{nil, false} {
		code, out, raw := w.closeAndCancel(t, w.closeTok, "bc-key-"+time.Now().Format("150405.000000"), testfixture.Tomorrow(16), testfixture.Tomorrow(20), flag)
		if code != http.StatusCreated || len(out.Conflicts) != 1 || out.Conflicts[0] != w.bA1 || out.Cancelled == nil || len(out.Cancelled) != 0 || out.Skipped == nil || len(out.Skipped) != 0 {
			t.Fatalf("flag %v: %d %s", flag, code, raw)
		}
		if got := w.bookingStatus(t, w.bA1); got != "confirmed" {
			t.Fatalf("flag %v changed the booking to %s", flag, got)
		}
		w.sendBlackout(t, http.MethodPost, liftPath(out.ID), map[string]string{"reason": "again"}, w.closeTok, "bc-lift-"+time.Now().Format("150405.000000"))
	}
}

func TestBlackoutCancel_FlagTrueCancelsAnswersTheListsAndBlocksTheTime(t *testing.T) {
	w := newCancelWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	amount, _ := w.paymentAmount(t, w.pA1)
	code, out, raw := w.closeAndCancel(t, w.closer, "bc-key-0001", testfixture.Tomorrow(16), testfixture.Tomorrow(20), true)
	if code != http.StatusCreated || len(out.Conflicts) != 1 || len(out.Cancelled) != 1 || len(out.Skipped) != 0 {
		t.Fatalf("%d %s", code, raw)
	}
	c := out.Cancelled[0]
	r, ok := w.refundOf(t, w.bA1)
	if c.BookingID != w.bA1 || c.RefundID == "" || c.RefundAmountMinor != amount || !ok || r.ID != c.RefundID || r.Status != "requested" || r.Initiator != "venue" || r.Amount != amount {
		t.Fatalf("cancel %+v refund %+v %v", c, r, ok)
	}
	if got := w.bookingStatus(t, w.bA1); got != "cancelled" {
		t.Fatalf("booking is %s", got)
	}
	if got := w.bookingStatus(t, w.bA2); got != "awaiting_payment" {
		t.Fatalf("another court's booking is %s", got)
	}
	// The freed hour is blocked for the length of the closure.
	code, body := w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, 17), w.newTok, "bc-hold-0001")
	wantError(t, "hold on the freed hour", code, body, http.StatusConflict, "BOOKING_SLOT_UNAVAILABLE", "")
	for _, f := range []string{"organization_id", "user_id", "requested_by"} {
		if contains := strings.Contains(strings.ToLower(out.raw), f); contains {
			t.Errorf("the answer contains %q", f)
		}
	}
}

func TestBlackoutCancel_NeedsBookingsManageOrNothingIsWritten(t *testing.T) {
	w := newCancelWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	rows, before := w.blackoutRows(t, w.cA1), w.denials(t)
	code, _, raw := w.closeAndCancel(t, w.closeTok, "bc-key-0002", testfixture.Tomorrow(16), testfixture.Tomorrow(20), true)
	if code != http.StatusForbidden {
		t.Fatalf("%d %s", code, raw)
	}
	if w.blackoutRows(t, w.cA1) != rows || w.bookingStatus(t, w.bA1) != "confirmed" || w.denials(t)-before != 1 {
		t.Fatalf("a refused request wrote something (rows %d, denials %d)", w.blackoutRows(t, w.cA1), w.denials(t)-before)
	}
}

func TestBlackoutCancel_TheClosingPersonCannotApproveTheRefundButAnotherCan(t *testing.T) {
	w := newCancelWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	_, out, raw := w.closeAndCancel(t, w.closer, "bc-key-0003", testfixture.Tomorrow(16), testfixture.Tomorrow(20), true)
	if len(out.Cancelled) != 1 {
		t.Fatalf("%s", raw)
	}
	path := "/api/v1/refunds/" + out.Cancelled[0].RefundID + "/approve"
	code, body := w.sendBlackout(t, http.MethodPost, path, map[string]string{}, w.closer, "bc-appr-0001")
	wantError(t, "own approval", code, body, http.StatusForbidden, "SELF_APPROVAL_FORBIDDEN", "")
	if code, body = w.sendBlackout(t, http.MethodPost, path, map[string]string{}, w.approver, "bc-appr-0002"); code != http.StatusOK {
		t.Fatalf("second person: %d %s", code, body)
	}
}

func TestBlackoutCancel_StartedBookingIsSkippedAndReported(t *testing.T) {
	w := newCancelWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	start := w.startOf(t, w.bA1)
	tok := w.at(t, start.Add(30*time.Minute), "closer@example.com")
	code, out, raw := w.closeAndCancel(t, tok, "bc-key-0004", start.Add(30*time.Minute), start.Add(3*time.Hour), true)
	if code != http.StatusCreated || len(out.Cancelled) != 0 || len(out.Skipped) != 1 || out.Skipped[0].BookingID != w.bA1 || out.Skipped[0].Reason != "started" || len(out.Conflicts) != 1 {
		t.Fatalf("%d %s", code, raw)
	}
	if got := w.bookingStatus(t, w.bA1); got != "confirmed" {
		t.Fatalf("booking is %s", got)
	}
}

func TestBlackoutCancel_ForeignCourtIs404AndBadFlagIsRefused(t *testing.T) {
	w := newCancelWorld(t)
	rows := w.blackoutRows(t, w.cA1)
	code, body := w.sendBlackout(t, http.MethodPost, blackoutsPath(w.cA1), map[string]any{"starts_at": testfixture.Tomorrow(16).Format(time.RFC3339), "ends_at": testfixture.Tomorrow(20).Format(time.RFC3339), "reason": "x", "cancel_conflicting_bookings": true}, w.orgBTok, "bc-key-0005")
	if code != http.StatusNotFound {
		t.Fatalf("foreign: %d %s", code, body)
	}
	for name, raw := range map[string]string{
		"string flag": `{"starts_at":"` + testfixture.Tomorrow(16).Format(time.RFC3339) + `","ends_at":"` + testfixture.Tomorrow(20).Format(time.RFC3339) + `","reason":"x","cancel_conflicting_bookings":"yes"}`,
		"null flag":   `{"starts_at":"` + testfixture.Tomorrow(16).Format(time.RFC3339) + `","ends_at":"` + testfixture.Tomorrow(20).Format(time.RFC3339) + `","reason":"x","cancel_conflicting_bookings":null,"extra":1}`,
	} {
		if code, body := w.sendBlackout(t, http.MethodPost, blackoutsPath(w.cA1), raw, w.closer, "bc-key-0006"); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	if w.blackoutRows(t, w.cA1) != rows {
		t.Fatal("a refused request wrote a blackout")
	}
}

// Slice 42: bookings never count as closed time. Cancelling the bookings inside a span another blackout already covers
// still works; only a repeat that adds nothing is refused, and it cancels nothing.
func TestBlackoutCancel_BookingsInsideAnAlreadyClosedSpanAreStillCancelledOnceAndARepeatIsRefused(t *testing.T) {
	w := newCancelWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	if code, _, raw := w.closeAndCancel(t, w.closeTok, "bc-key-s42a", testfixture.Tomorrow(16), testfixture.Tomorrow(20), false); code != http.StatusCreated {
		t.Fatalf("report only: %d %s", code, raw)
	}
	code, out, raw := w.closeAndCancel(t, w.closer, "bc-key-s42b", testfixture.Tomorrow(16), testfixture.Tomorrow(20), true)
	if code != http.StatusCreated || len(out.Cancelled) != 1 || w.bookingStatus(t, w.bA1) != "cancelled" {
		t.Fatalf("cancel over a reported closure: %d %s", code, raw)
	}
	before := w.rowCounts(t, w.cA1)
	code, _, raw = w.closeAndCancel(t, w.closer, "bc-key-s42c", testfixture.Tomorrow(16), testfixture.Tomorrow(20), true)
	wantError(t, "a repeat that adds nothing", code, raw, http.StatusConflict, "BLACKOUT_ALREADY_CLOSED", "")
	if after := w.rowCounts(t, w.cA1); after != before {
		t.Fatalf("a refusal wrote rows: %+v -> %+v", before, after)
	}
}
