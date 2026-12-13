package report

import (
	"context"
	"testing"

	"backspin/backend/internal/platform/testdb"
	"backspin/backend/internal/testfixture"
)

func TestFoldMoney_TwoCurrenciesNeverMix(t *testing.T) {
	got := foldMoney([]moneyRow{
		{Currency: "USD", Kind: "receipt", Amount: 500, Count: 1},
		{Currency: "THB", Kind: "receipt", Amount: 90000, Count: 2},
		{Currency: "THB", Kind: "refund", RefundKind: "cancellation", Amount: 12000, Count: 1},
		{Currency: "THB", Kind: "refund", RefundKind: "late_payment", Amount: 3000, Count: 1},
	})
	if len(got) != 2 || got[0].Currency != "THB" || got[1].Currency != "USD" {
		t.Fatalf("order/length: %+v", got)
	}
	thb := got[0]
	if thb.ReceivedMinor != 90000 || thb.RefundedMinor != 15000 || thb.NetMinor != 75000 || thb.Receipts != 2 || thb.Refunds != 2 ||
		thb.RefundedByKind["cancellation"] != 12000 || thb.RefundedByKind["late_payment"] != 3000 {
		t.Fatalf("THB: %+v", thb)
	}
	if got[1].ReceivedMinor != 500 || got[1].RefundedMinor != 0 || got[1].NetMinor != 500 || got[1].RefundedByKind == nil {
		t.Fatalf("USD: %+v", got[1])
	}
}

// @T1-AC-137
func TestDay_MoneyReceivedRefundedAndNet(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishTiers(t, env, testdb.OrgA, f.Venue.ID)
	b1, _ := paidBooking(t, env, testdb.OrgA, f, "m1", 17, 19) // 600.00
	paidBooking(t, env, testdb.OrgA, f, "m2", 19, 20)          // 300.00
	refunded := refundedBooking(t, env, testdb.OrgA, b1)       // 20% of 600.00
	moveLedger(t, env)

	r, err := day(t, env, testdb.OrgA, f.Venue.ID, reportDate)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Money) != 1 {
		t.Fatalf("money: %+v", r.Money)
	}
	m := r.Money[0]
	if m.Currency != "THB" || m.ReceivedMinor != 90000 || m.RefundedMinor != refunded || m.NetMinor != 90000-refunded ||
		m.Receipts != 2 || m.Refunds != 1 || m.RefundedByKind["cancellation"] != refunded || m.RefundedByKind["late_payment"] != 0 {
		t.Fatalf("money = %+v (refunded %d)", m, refunded)
	}
	// The other days of the same venue show nothing.
	for _, d := range []string{"2026-12-23", "2026-12-25"} {
		if r2, _ := day(t, env, testdb.OrgA, f.Venue.ID, d); len(r2.Money) != 0 {
			t.Errorf("%s: %+v", d, r2.Money)
		}
	}
}

func TestDay_MoneyIsolatedByVenueAndTenant(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	other := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())   // second venue, same organization
	foreign := testfixture.New(t, env, testdb.OrgB, testfixture.DefaultPolicy()) // another organization
	paidBooking(t, env, testdb.OrgA, f, "i1", 17, 18)
	paidBooking(t, env, testdb.OrgA, other, "i2", 17, 20)
	paidBooking(t, env, testdb.OrgB, foreign, "i3", 17, 21)
	moveLedger(t, env)
	for name, c := range map[string]struct {
		org, venue string
		want       int64
	}{"venue 1": {testdb.OrgA, f.Venue.ID, 30000}, "venue 2": {testdb.OrgA, other.Venue.ID, 90000}, "other organization": {testdb.OrgB, foreign.Venue.ID, 120000}} {
		r, err := day(t, env, c.org, c.venue, reportDate)
		if err != nil || len(r.Money) != 1 || r.Money[0].ReceivedMinor != c.want || r.Money[0].Receipts != 1 {
			t.Errorf("%s: %+v %v", name, r.Money, err)
		}
	}
}

// @T1-AC-137
func TestDay_MoneyDayIsTheVenueLocalDay(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	paidBooking(t, env, testdb.OrgA, f, "z1", 17, 18)
	paidBooking(t, env, testdb.OrgA, f, "z2", 18, 19)
	ctx := context.Background()
	// 23:30 Bangkok on the 24th and 00:30 Bangkok on the 25th.
	if _, err := env.Owner.Exec(ctx, `UPDATE ledger_transactions SET posted_at = CASE WHEN id = (SELECT id FROM ledger_transactions ORDER BY id LIMIT 1)
THEN timestamptz '2026-12-24 16:30+00' ELSE timestamptz '2026-12-24 17:30+00' END`); err != nil {
		t.Fatal(err)
	}
	r24, _ := day(t, env, testdb.OrgA, f.Venue.ID, "2026-12-24")
	r25, _ := day(t, env, testdb.OrgA, f.Venue.ID, "2026-12-25")
	if len(r24.Money) != 1 || r24.Money[0].Receipts != 1 || len(r25.Money) != 1 || r25.Money[0].Receipts != 1 {
		t.Fatalf("24th: %+v, 25th: %+v", r24.Money, r25.Money)
	}
	// The same instants in a venue in Los Angeles (UTC-8) fall on the 24th, both.
	if _, err := env.Owner.Exec(ctx, `UPDATE venues SET timezone = 'America/Los_Angeles' WHERE id = $1`, f.Venue.ID); err != nil {
		t.Fatal(err)
	}
	la, _ := day(t, env, testdb.OrgA, f.Venue.ID, "2026-12-24")
	if len(la.Money) != 1 || la.Money[0].Receipts != 2 {
		t.Fatalf("Los Angeles 24th: %+v", la.Money)
	}
}

// @T1-AC-137
// The oracle: figures equal sums the test takes straight from the ledger, and the days add up to the account balance.
func TestDay_MoneyAgreesWithTheLedger(t *testing.T) {
	env := testdb.Setup(t)
	f := testfixture.New(t, env, testdb.OrgA, testfixture.DefaultPolicy())
	publishTiers(t, env, testdb.OrgA, f.Venue.ID)
	b1, _ := paidBooking(t, env, testdb.OrgA, f, "o1", 10, 12)
	paidBooking(t, env, testdb.OrgA, f, "o2", 13, 14)
	refundedBooking(t, env, testdb.OrgA, b1)
	moveLedger(t, env)
	ctx := context.Background()
	var debits, credits int64
	if err := env.Owner.QueryRow(ctx, `SELECT
  COALESCE(sum(e.amount_minor) FILTER (WHERE e.direction = 'debit'), 0), COALESCE(sum(e.amount_minor) FILTER (WHERE e.direction = 'credit'), 0)
FROM ledger_entries e JOIN ledger_accounts a ON a.id = e.account_id WHERE a.account_type = 'bank_received'`).Scan(&debits, &credits); err != nil {
		t.Fatal(err)
	}
	r, err := day(t, env, testdb.OrgA, f.Venue.ID, reportDate)
	if err != nil || len(r.Money) != 1 {
		t.Fatalf("%+v %v", r.Money, err)
	}
	m := r.Money[0]
	if m.ReceivedMinor != debits || m.RefundedMinor != credits || m.NetMinor != debits-credits {
		t.Fatalf("report %+v, ledger debits %d credits %d", m, debits, credits)
	}
}
