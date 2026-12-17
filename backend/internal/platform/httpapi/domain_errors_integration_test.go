package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/court"
	"backspin/backend/internal/occupancy"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/player"
	"backspin/backend/internal/pricing"
	"backspin/backend/internal/testfixture"
)

// Slice 24: service errors answer with the status and the domain code of the contract's x-domain-errors, except 404,
// which stays the generic NOT_FOUND so unknown and somebody-else's ids give identical bodies.

func wantError(t *testing.T, label string, code int, body []byte, status int, domain string, field string) {
	t.Helper()
	if code != status {
		t.Errorf("%s: status %d, want %d: %s", label, code, status, body)
		return
	}
	e := decodeError(t, body)
	if e.Code != domain {
		t.Errorf("%s: code %q, want %q", label, e.Code, domain)
	}
	switch {
	case field == "" && len(e.FieldErrors) != 0, field != "" && (len(e.FieldErrors) != 1 || e.FieldErrors[0].Field != field):
		t.Errorf("%s: field errors %+v, want %q", label, e.FieldErrors, field)
	}
}

func TestDomainErrors_NotFoundBodiesStayIdentical(t *testing.T) {
	w := newRescheduleWorld(t)
	bid := w.confirmedAt(t, w.cA1, 10)
	player := w.h.signIn(t, "customer@example.com").Access
	unknown := "00000000-0000-4000-8000-000000000009"
	var first string
	for label, c := range map[string]struct {
		path string
		tok  string
		body any
	}{
		"reschedule, own player":    {"/api/v1/bookings/" + bid + "/reschedule", player, moveTo(w.cA1b, 16, 18, "x")},
		"reschedule, other org":     {"/api/v1/bookings/" + bid + "/reschedule", w.orgBTok, moveTo(w.cA1b, 16, 18, "x")},
		"reschedule, unknown":       {"/api/v1/bookings/" + unknown + "/reschedule", w.owner, moveTo(w.cA1b, 16, 18, "x")},
		"cancel, other org":         {"/api/v1/bookings/" + bid + "/cancel", w.orgBTok, reasonBody},
		"cancel, unknown":           {"/api/v1/bookings/" + unknown + "/cancel", w.owner, reasonBody},
		"refund approve, other org": {"/api/v1/refunds/" + unknown + "/approve", w.orgBTok, map[string]string{}},
		"refund approve, unknown":   {"/api/v1/refunds/" + unknown + "/approve", w.owner, map[string]string{}},
	} {
		resp, body := postKey(t, w.staffWorld, c.path, c.body, c.tok, "notfound-key-001")
		wantError(t, label, resp.StatusCode, body, http.StatusNotFound, "NOT_FOUND", "")
		if s := stable(t, body); first == "" {
			first = s
		} else if s != first {
			t.Errorf("%s: the 404 body differs", label)
		}
	}
}

func TestDomainErrors_CheckInWindowIs422WithItsCode(t *testing.T) {
	w := newStaffWorld(t)
	w.confirm(t, w.pA1, w.userID(t, "owner@example.com"))
	tok := w.at(t, w.startOf(t, w.bA1).Add(-2*time.Hour), "desk@example.com")
	resp, body := postKey(t, w, "/api/v1/bookings/"+w.bA1+"/check-in", map[string]string{}, tok, "window-key-001")
	wantError(t, "early check-in", resp.StatusCode, body, http.StatusUnprocessableEntity, "OUTSIDE_CHECK_IN_WINDOW", "")
}

func TestDomainErrors_RescheduleErrorsCarryTheirStatusAndCode(t *testing.T) {
	w := newRescheduleWorld(t)
	moved := w.confirmedAt(t, w.cA1, 6)
	if code, body := w.resched(t, w.finStaff, moved, "domain-key-0001", moveTo(w.cA1b, 8, 10, "first")); code != http.StatusOK {
		t.Fatalf("setup: %d %s", code, body)
	}
	w.confirmedAt(t, w.cA1b, 14)
	fresh := w.confirmedAt(t, w.cA1, 18)
	unpaid := w.bA1
	unknownCourt := "00000000-0000-4000-8000-000000000009"
	var courtBody string
	for label, c := range []struct {
		name   string
		id     string
		body   map[string]string
		status int
		code   string
		field  string
	}{
		{"limit used up", moved, moveTo(w.cA1, 12, 14, "again"), 409, "RESCHEDULE_LIMIT_REACHED", ""},
		{"slot taken", fresh, moveTo(w.cA1b, 14, 16, "taken"), 409, "BOOKING_SLOT_UNAVAILABLE", ""},
		{"not confirmed", unpaid, moveTo(w.cA1b, 12, 14, "unpaid"), 409, "RESCHEDULE_NOT_ALLOWED", ""},
		{"price differs", fresh, moveTo(w.cA1b, 10, 13, "longer"), 422, "RESCHEDULE_PRICE_DIFFERS", ""},
		{"other venue", fresh, moveTo(w.cA2, 12, 14, "venue"), 422, "RESCHEDULE_WRONG_VENUE", "new_court_id"},
		{"unknown court", fresh, moveTo(unknownCourt, 12, 14, "unknown"), 422, "COURT_NOT_BOOKABLE", "new_court_id"},
		{"court of another organization", fresh, moveTo(w.cB, 12, 14, "org"), 422, "COURT_NOT_BOOKABLE", "new_court_id"},
	} {
		_ = label
		code, body := w.resched(t, w.finStaff, c.id, "domain-key-0002", c.body)
		wantError(t, c.name, code, body, c.status, c.code, c.field)
		if c.code == "COURT_NOT_BOOKABLE" {
			if s := stable(t, body); courtBody == "" {
				courtBody = s
			} else if s != courtBody {
				t.Errorf("%s: an unknown court and another organization's court must answer alike", c.name)
			}
		}
	}
	late := w.confirmedAt(t, w.cA1, 20)
	tok := w.at(t, testfixture.Day(3, 20).Add(-time.Hour), "fin@example.com")
	code, body := w.resched(t, tok, late, "domain-key-0003", moveTo(w.cA1b, 10, 12, "late"))
	wantError(t, "too little notice", code, body, http.StatusUnprocessableEntity, "RESCHEDULE_NOTICE_TOO_SHORT", "")
}

func TestDomainErrors_SelfApprovalIs403AndTheRefundIsUnchanged(t *testing.T) {
	w := newRescheduleWorld(t)
	bid := w.confirmedAt(t, w.cA1, 10)
	if code, body := w.cancel(t, w.finStaff, bid, "domain-key-0004", reasonBody); code != http.StatusOK {
		t.Fatalf("cancel: %d %s", code, body)
	}
	r, ok := w.refundOf(t, bid)
	if !ok || r.Status != "requested" {
		t.Fatalf("refund: %+v %v", r, ok)
	}
	code, body := w.postP(t, "/api/v1/refunds/"+r.ID+"/approve", map[string]string{}, w.finStaff, "domain-key-0005")
	wantError(t, "requester approving", code, body, http.StatusForbidden, "SELF_APPROVAL_FORBIDDEN", "")
	if after, _ := w.refundOf(t, bid); after.Status != "requested" {
		t.Fatalf("the refund is %s", after.Status)
	}
}

func TestDomainErrors_NoPolicyKeyReusedAndHoldErrors(t *testing.T) {
	w := newWriterWorld(t)
	// a hold on an unknown court
	code, body := w.postP(t, "/api/v1/booking-holds", slotBody("00000000-0000-4000-8000-000000000009", 12), w.newTok, "dom-hold-0001")
	wantError(t, "hold on an unknown court", code, body, http.StatusUnprocessableEntity, "COURT_NOT_BOOKABLE", "")
	// the same key for a different slot
	w.hold(t, w.newTok, "dom-hold-0002", 6)
	code, body = w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, 8), w.newTok, "dom-hold-0002")
	wantError(t, "key reused", code, body, http.StatusUnprocessableEntity, "IDEMPOTENCY_KEY_REUSED", "")
	// the fourth hold
	for i, h := range []int{12, 14} {
		w.hold(t, w.newTok, "dom-cap-000"+string(rune('1'+i)), h)
	}
	code, body = w.postP(t, "/api/v1/booking-holds", slotBody(w.cA1, 15), w.newTok, "dom-cap-0004")
	wantError(t, "fourth hold", code, body, http.StatusConflict, "TOO_MANY_HOLDS", "")
	// a paid booking whose venue has no cancellation policy (organization B)
	ctx, now := context.Background(), w.h.opts.Now()
	w.h.member(t, w.h.user(t, "ownerb4@example.com"), testdb.OrgB, "owner", "", nil)
	verifier := w.userID(t, "ownerb4@example.com")
	var amount int64
	pid := w.pB
	if err := w.h.env.Owner.QueryRow(ctx, `SELECT amount_minor FROM payment_intents WHERE id = $1`, pid).Scan(&amount); err != nil {
		t.Fatal(err)
	}
	if err := w.h.env.App.WithTenantTx(ctx, w.h.tenant(testdb.OrgB), func(tx pgx.Tx) error {
		_, err := payment.VerifySlip(ctx, tx, payment.VerifyInput{PaymentID: pid, VerifierID: verifier, ReceivedMinor: amount, Now: now})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	tok := w.h.signIn(t, "ownerb4@example.com").Access
	code, body = w.cancel(t, tok, w.bB, "dom-nopol-0001", reasonBody)
	wantError(t, "no cancellation policy", code, body, http.StatusUnprocessableEntity, "REFUND_NEEDS_MANUAL_DECISION", "")
	if got := w.bookingStatus(t, w.bB); got != "confirmed" {
		t.Fatalf("a refused cancel changed the booking: %s", got)
	}
}

func TestDomainErrors_BodiesCarryNothingElse(t *testing.T) {
	w := newRescheduleWorld(t)
	fresh := w.confirmedAt(t, w.cA1, 18)
	_, body := w.resched(t, w.finStaff, fresh, "domain-key-0006", moveTo(w.cA1b, 10, 13, "longer"))
	var raw map[string]map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range raw["error"] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(raw) != 1 || len(keys) != 4 || keys[0] != "code" || keys[1] != "correlation_id" || keys[2] != "field_errors" || keys[3] != "message" {
		t.Fatalf("envelope: %v %s", keys, body)
	}
}

// serviceFailure on its own: the branches no route can reach with a guard in front (a service that reports not found
// after the guard let the request through, a service-level invalid input).
func TestDomainErrors_ServiceFailureBranches(t *testing.T) {
	app := fiber.New()
	errs := map[string]error{
		"notfound-booking": booking.ErrNotFound, "notfound-payment": payment.ErrNotFound, "notfound-player": player.ErrNotFound, "notfound-court": court.ErrNotFound, "notfound-venue": court.ErrVenueNotFound,
		"venue-notready": &court.VenueNotReadyError{Missing: []string{"courts"}}, "venue-version": court.ErrVenueVersionConflict,
		"invalid-booking": booking.ErrInvalidInput, "invalid-payment": payment.ErrInvalidInput,
		"pricing-norule": pricing.ErrNoRule, "pricing-currency": pricing.ErrCurrencyMismatch, "pricing-interval": pricing.ErrInvalidInterval,
		"notfound-blackout": occupancy.ErrBlackoutNotFound, "notfound-pricerule": pricing.ErrRuleNotFound, "pricing-overlap": fmt.Errorf("%w: rules a and b", pricing.ErrOverlap), "toomany": payment.ErrTooManyConflicts, "internal": occupancy.ErrSourceConflict, "unexpected": errors.New("boom"),
	}
	app.Get("/:name", func(c fiber.Ctx) error { return serviceFailure(c, errs[c.Params("name")]) })
	get := func(name string) (int, []byte) {
		resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/"+name, nil))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, body
	}
	var first string
	for _, n := range []string{"notfound-booking", "notfound-payment", "notfound-player", "notfound-court", "notfound-venue"} {
		code, body := get(n)
		wantError(t, n, code, body, http.StatusNotFound, "NOT_FOUND", "")
		if s := stable(t, body); first == "" {
			first = s
		} else if s != first {
			t.Errorf("%s: the 404 body differs", n)
		}
	}
	code, body := get("venue-notready")
	wantError(t, "venue-notready", code, body, http.StatusUnprocessableEntity, "VENUE_NOT_READY", "courts")
	code, body = get("venue-version")
	wantError(t, "venue-version", code, body, http.StatusConflict, "VERSION_CONFLICT", "")
	for _, n := range []string{"invalid-booking", "invalid-payment"} {
		code, body := get(n)
		wantError(t, n, code, body, http.StatusBadRequest, "INVALID_REQUEST", "")
	}
	for n, want := range map[string]struct {
		status int
		code   string
	}{"pricing-norule": {422, "NO_PRICE_FOR_INTERVAL"}, "pricing-currency": {422, "PRICE_CURRENCY_MISMATCH"}, "pricing-interval": {400, "INVALID_INTERVAL"}, "toomany": {422, "TOO_MANY_CONFLICTS"}} {
		code, body := get(n)
		wantError(t, n, code, body, want.status, want.code, "")
	}
	if code, _ := get("pricing-overlap"); code != http.StatusInternalServerError {
		t.Errorf("a price overlap answered %d, want 500", code)
	}
	code, body = get("internal")
	wantError(t, "internal conflict", code, body, http.StatusConflict, "CONFLICT", "")
}
