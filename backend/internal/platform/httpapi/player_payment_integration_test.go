package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/payment"
	"backspin/backend/internal/platform/testdb"
)

// Slice 35: a player reads the payment intents of their own booking.

type playerPayment struct {
	PaymentID string `json:"payment_id"`
	Status    string `json:"status"`
	Submitted string `json:"submitted_at"`
	Reason    string `json:"rejection_reason"`
	Amount    struct {
		AmountMinor int64  `json:"amount_minor"`
		Currency    string `json:"currency"`
	} `json:"amount"`
}

func (w *playerWorld) myPayments(t *testing.T, bookingID, tok string) (int, []playerPayment, []byte) {
	t.Helper()
	resp, body := do(t, w.h.app, http.MethodGet, "/api/v1/bookings/"+bookingID+"/payments", bearer(tok))
	var out struct {
		Items []playerPayment `json:"items"`
	}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, &out); err != nil || out.Items == nil {
			t.Fatalf("payments: %s %v", body, err)
		}
	}
	return resp.StatusCode, out.Items, body
}

// rejectThenResubmit has staff reject the booking's pending slip and the player submit a new one.
func (w *playerWorld) rejectThenResubmit(t *testing.T, paymentID, bookingID, reason string) string {
	t.Helper()
	if resp, body := postKey(t, w.staffWorld, "/api/v1/payments/"+paymentID+"/reject", map[string]string{"reason": reason}, w.finStaff, "rej-"+paymentID[:8]); resp.StatusCode != http.StatusOK {
		t.Fatalf("reject: %d %s", resp.StatusCode, body)
	}
	var id string
	err := w.h.env.App.WithTenantTx(context.Background(), w.h.tenant(testdb.OrgA), func(tx pgx.Tx) error {
		in, err := payment.CreateIntent(context.Background(), tx, bookingID, w.h.opts.Now())
		if err != nil {
			return err
		}
		id = in.ID
		_, err = payment.SubmitSlip(context.Background(), tx, payment.SlipInput{BookingID: bookingID, SlipRef: "slip-second", SlipSHA256: strings.Repeat("d", 64), Now: w.h.opts.Now()})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestPlayerPayments_ListsOwnIntentsNewestFirstWithReasonOnlyOnFailed(t *testing.T) {
	w := newPlayerWorld(t)
	second := w.rejectThenResubmit(t, w.pA1, w.bA1, "blurry slip")
	code, items, body := w.myPayments(t, w.bA1, w.customerTok)
	if code != http.StatusOK || len(items) != 2 || items[0].PaymentID != second || items[1].PaymentID != w.pA1 {
		t.Fatalf("list: %d %s", code, body)
	}
	if items[0].Status != "pending" || items[0].Reason != "" || items[0].Submitted == "" || items[0].Amount.AmountMinor <= 0 || items[0].Amount.Currency != "THB" {
		t.Errorf("newest: %+v", items[0])
	}
	if items[1].Status != "failed" || items[1].Reason != "blurry slip" {
		t.Errorf("oldest: %+v", items[1])
	}
}

func TestPlayerPayments_NoInternalFields(t *testing.T) {
	w := newPlayerWorld(t)
	w.rejectThenResubmit(t, w.pA1, w.bA1, "blurry slip")
	_, _, body := w.myPayments(t, w.bA1, w.customerTok)
	for _, banned := range []string{"slip_ref", "slip_sha256", "verified_by", "verified_at", "user_id", "organization_id", "slip-second"} {
		if strings.Contains(string(body), banned) {
			t.Errorf("the list contains %q: %s", banned, body)
		}
	}
}

func TestPlayerPayments_OtherPlayersUnknownAndMalformedIdsAnswerAlike(t *testing.T) {
	w := newPlayerWorld(t)
	c1, _, b1 := w.myPayments(t, w.bA1, w.otherTok) // someone else's booking
	c2, _, b2 := w.myPayments(t, "c0000000-0000-4000-8000-00000000ffff", w.customerTok)
	c3, _, b3 := w.myPayments(t, "not-a-uuid", w.customerTok)
	c4, _, b4 := w.myPayments(t, w.bA1, w.owner) // staff of the venue are not the booking's player
	for i, c := range []int{c1, c2, c3, c4} {
		if c != http.StatusNotFound {
			t.Errorf("case %d: %d", i+1, c)
		}
	}
	if stable(t, b1) != stable(t, b2) || stable(t, b2) != stable(t, b3) || stable(t, b3) != stable(t, b4) {
		t.Errorf("the 404 bodies differ:\n%s\n%s\n%s\n%s", b1, b2, b3, b4)
	}
	if resp, _ := do(t, w.h.app, http.MethodGet, "/api/v1/bookings/"+w.bA1+"/payments", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no token: %d", resp.StatusCode)
	}
}

func TestPlayerPayments_EmptyListForABookingWithoutIntents(t *testing.T) {
	w := newPlayerWorld(t)
	code, items, body := w.myPayments(t, w.otherBook, w.otherTok)
	if code != http.StatusOK || len(items) != 0 || !strings.Contains(string(body), `"items":[]`) {
		t.Fatalf("empty: %d %s", code, body)
	}
}

func TestPlayerPayments_LimitCutsTheList(t *testing.T) {
	w := newPlayerWorld(t)
	w.rejectThenResubmit(t, w.pA1, w.bA1, "blurry slip")
	old := maxBookingPayments
	maxBookingPayments = 1
	t.Cleanup(func() { maxBookingPayments = old })
	if _, items, _ := w.myPayments(t, w.bA1, w.customerTok); len(items) != 1 || items[0].Status != "pending" {
		t.Fatalf("with a limit of 1: %+v", items)
	}
}
