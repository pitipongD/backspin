package report

import (
	"context"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// moneyRow is one grouped result row of the money queries.
type moneyRow struct {
	Currency   string
	Kind       string // receipt or refund
	RefundKind string // for refunds: refunds.kind
	Amount     int64
	Count      int
}

// foldMoney turns grouped rows into one entry per currency. Currencies are never mixed.
func foldMoney(rows []moneyRow) []MoneyByCurrency {
	by := map[string]*MoneyByCurrency{}
	for _, r := range rows {
		m := by[r.Currency]
		if m == nil {
			m = &MoneyByCurrency{Currency: r.Currency, RefundedByKind: map[string]int64{"cancellation": 0, "late_payment": 0}}
			by[r.Currency] = m
		}
		switch r.Kind {
		case "receipt":
			m.ReceivedMinor += r.Amount
			m.Receipts += r.Count
		case "refund":
			m.RefundedMinor += r.Amount
			m.Refunds += r.Count
			m.RefundedByKind[r.RefundKind] += r.Amount
		}
	}
	out := make([]MoneyByCurrency, 0, len(by))
	for _, m := range by {
		m.NetMinor = m.ReceivedMinor - m.RefundedMinor
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out
}

// loadMoney sums the bank_received entries of the venue's receipts (debits) and refunds (credits) posted in
// [from, to). A transaction reaches the venue through its payment intent or refund and then the booking.
func loadMoney(ctx context.Context, tx pgx.Tx, venueID string, from, to time.Time) ([]MoneyByCurrency, error) {
	var rows []moneyRow
	q, err := tx.Query(ctx, `
SELECT e.currency::text, sum(e.amount_minor)::bigint, count(DISTINCT t.id)::int
FROM ledger_transactions t
JOIN ledger_entries e ON e.transaction_id = t.id AND e.organization_id = t.organization_id
JOIN ledger_accounts a ON a.id = e.account_id AND a.account_type = 'bank_received'
JOIN payment_intents p ON p.id = t.reference_id AND t.reference_type = 'payment_intent'
JOIN bookings b ON b.id = p.booking_id
WHERE t.kind = 'receipt' AND e.direction = 'debit' AND b.venue_id = $1 AND t.posted_at >= $2 AND t.posted_at < $3
GROUP BY e.currency`, venueID, from, to)
	if err != nil {
		return nil, err
	}
	for q.Next() {
		r := moneyRow{Kind: "receipt"}
		if err := q.Scan(&r.Currency, &r.Amount, &r.Count); err != nil {
			q.Close()
			return nil, err
		}
		rows = append(rows, r)
	}
	q.Close()
	if err := q.Err(); err != nil {
		return nil, err
	}
	q, err = tx.Query(ctx, `
SELECT e.currency::text, r.kind, sum(e.amount_minor)::bigint, count(DISTINCT t.id)::int
FROM ledger_transactions t
JOIN ledger_entries e ON e.transaction_id = t.id AND e.organization_id = t.organization_id
JOIN ledger_accounts a ON a.id = e.account_id AND a.account_type = 'bank_received'
JOIN refunds r ON r.id = t.reference_id AND t.reference_type = 'refund'
JOIN bookings b ON b.id = r.booking_id
WHERE t.kind = 'refund' AND e.direction = 'credit' AND b.venue_id = $1 AND t.posted_at >= $2 AND t.posted_at < $3
GROUP BY e.currency, r.kind`, venueID, from, to)
	if err != nil {
		return nil, err
	}
	for q.Next() {
		r := moneyRow{Kind: "refund"}
		if err := q.Scan(&r.Currency, &r.RefundKind, &r.Amount, &r.Count); err != nil {
			q.Close()
			return nil, err
		}
		rows = append(rows, r)
	}
	q.Close()
	if err := q.Err(); err != nil {
		return nil, err
	}
	return foldMoney(rows), nil
}
