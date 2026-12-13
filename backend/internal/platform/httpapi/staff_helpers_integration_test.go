package httpapi

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/booking"
	"backspin/backend/internal/cancellation"
	"backspin/backend/internal/payment"
	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

// staffWorld: organization A with two venues (v1, v2) and organization B with one (vB), a booking with a pending
// slip in each, and signed-in staff with different grants.
type staffWorld struct {
	h *authHarness
	// ids
	cA1, cA2, cB        string // courts
	vA1, vA2, vB        string // venues
	bA1, bA2, bB        string // bookings (awaiting payment, slip submitted)
	pA1, pA2, pB        string // payments (intents)
	customer            string
	owner, mgr1         string // access tokens
	finStaff, deskStaff string
	noGrant             string
}

func (h *authHarness) tenant(org string) database.TenantContext {
	return database.TenantContext{OrgIDs: []string{org}}
}

func (w *staffWorld) bookWithSlip(t *testing.T, org, courtID, key, sha string, startH int) (bookingID, paymentID string) {
	t.Helper()
	ctx, now := context.Background(), w.h.opts.Now()
	err := w.h.env.App.WithTenantTx(ctx, w.h.tenant(org), func(tx pgx.Tx) error {
		b, err := booking.Create(ctx, tx, booking.CreateInput{UserID: w.customer, CourtID: courtID, IdempotencyKey: key,
			Start: testfixture.Tomorrow(startH), End: testfixture.Tomorrow(startH + 2), Now: now})
		if err != nil {
			return err
		}
		in, err := payment.CreateIntent(ctx, tx, b.ID, now)
		if err != nil {
			return err
		}
		if _, err = payment.SubmitSlip(ctx, tx, payment.SlipInput{BookingID: b.ID, SlipRef: "slip-" + sha[:4], SlipSHA256: strings.Repeat(sha, 8), Now: now}); err != nil {
			return err
		}
		bookingID, paymentID = b.ID, in.ID
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return
}

func newStaffWorld(t *testing.T) *staffWorld {
	t.Helper()
	h := newAuthHarness(t)
	f1 := testfixture.New(t, h.env, testdb.OrgA, testfixture.DefaultPolicy())
	f2 := testfixture.New(t, h.env, testdb.OrgA, testfixture.DefaultPolicy())
	fB := testfixture.New(t, h.env, testdb.OrgB, testfixture.DefaultPolicy())
	for _, f := range []testfixture.Fixture{f1, f2} {
		publishWindowPolicy(t, h, testdb.OrgA, f.Venue.ID)
	}
	w := &staffWorld{h: h, cA1: f1.Court.ID, cA2: f2.Court.ID, cB: fB.Court.ID, vA1: f1.Venue.ID, vA2: f2.Venue.ID, vB: fB.Venue.ID}
	w.customer = h.user(t, "customer@example.com")
	w.bA1, w.pA1 = w.bookWithSlip(t, testdb.OrgA, w.cA1, "k-a1-xxxxxxxx", "aaaa1111", 17)
	w.bA2, w.pA2 = w.bookWithSlip(t, testdb.OrgA, w.cA2, "k-a2-xxxxxxxx", "aaaa2222", 17)
	w.bB, w.pB = w.bookWithSlip(t, testdb.OrgB, w.cB, "k-b1-xxxxxxxx", "bbbb1111", 17)
	h.member(t, h.user(t, "owner@example.com"), testdb.OrgA, "owner", "", nil)
	h.member(t, h.user(t, "mgr1@example.com"), testdb.OrgA, "manager", w.vA1, nil)
	h.member(t, h.user(t, "fin@example.com"), testdb.OrgA, "staff", w.vA1, []string{"bookings.manage", "bookings.view", "reports.view"})
	h.member(t, h.user(t, "desk@example.com"), testdb.OrgA, "staff", w.vA1, []string{"checkin", "bookings.view"})
	h.user(t, "nogrant@example.com")
	tok := func(email string) string { return h.signIn(t, email).Access }
	w.owner, w.mgr1, w.finStaff, w.deskStaff, w.noGrant = tok("owner@example.com"), tok("mgr1@example.com"), tok("fin@example.com"), tok("desk@example.com"), tok("nogrant@example.com")
	return w
}

const windowOpens, windowCloses = 30, 15 // minutes before and after the start

func publishWindowPolicy(t *testing.T, h *authHarness, org, venue string) {
	t.Helper()
	opens, closes := windowOpens, windowCloses
	err := h.env.App.WithTenantTx(context.Background(), h.tenant(org), func(tx pgx.Tx) error {
		_, err := cancellation.Publish(context.Background(), tx, cancellation.Policy{VenueID: venue, OrganizationID: org,
			EffectiveFrom: time.Now().Add(-time.Hour), VenueCancelRefundPercent: 100,
			CustomerTiers:       []cancellation.Tier{{MinHoursBefore: 24, RefundPercent: 100}, {MinHoursBefore: 0, RefundPercent: 0}},
			CheckInOpensMinutes: &opens, CheckInClosesMinutes: &closes})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// confirm verifies a payment through the service as the given verifier, using the amount of its intent.
func (w *staffWorld) confirm(t *testing.T, paymentID, verifier string) {
	t.Helper()
	ctx := context.Background()
	var amount int64
	if err := w.h.env.Owner.QueryRow(ctx, `SELECT amount_minor FROM payment_intents WHERE id = $1`, paymentID).Scan(&amount); err != nil {
		t.Fatal(err)
	}
	err := w.h.env.App.WithTenantTx(ctx, w.h.tenant(testdb.OrgA), func(tx pgx.Tx) error {
		_, err := payment.VerifySlip(ctx, tx, payment.VerifyInput{PaymentID: paymentID, VerifierID: verifier, ReceivedMinor: amount, Now: w.h.opts.Now()})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (w *staffWorld) bookingStatus(t *testing.T, id string) string {
	t.Helper()
	var s string
	if err := w.h.env.Owner.QueryRow(context.Background(), `SELECT status FROM bookings WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

var _ = time.Second
