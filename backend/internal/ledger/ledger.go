// Package ledger posts balanced, immutable double-entry transactions (T1-REQ-007, BR-006). The database refuses an
// unbalanced transaction (deferred constraint trigger) and gives the runtime role no UPDATE or DELETE; this package
// validates first so callers get a clear error, and makes every posting idempotent per business event.
//
// Account types are provisional until finance decides DR-13 and DR-14.
package ledger

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Errors returned by this package.
var (
	ErrUnbalanced     = errors.New("ledger: debits and credits differ")
	ErrInvalidPosting = errors.New("ledger: invalid posting")
)

var accountTypes = map[string]bool{"bank_received": true, "booking_funds_held": true}
var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

// Line is one side of a posting. AmountMinor is in minor units and must be positive.
type Line struct {
	AccountType string
	Debit       bool
	AmountMinor int64
}

// Posting is one balanced ledger transaction. (OrganizationID, Kind, ReferenceType, ReferenceID) identifies the
// business event: posting it twice returns the first transaction and writes nothing.
type Posting struct {
	OrganizationID, Kind, ReferenceType, ReferenceID, Description, Currency string
	Lines                                                                   []Line
}

// Validate checks a posting without touching the database.
func (p Posting) Validate() error {
	switch {
	case p.OrganizationID == "" || strings.TrimSpace(p.Kind) == "" || strings.TrimSpace(p.ReferenceType) == "" || p.ReferenceID == "":
		return fmt.Errorf("%w: missing organization, kind or reference", ErrInvalidPosting)
	case !currencyPattern.MatchString(p.Currency):
		return fmt.Errorf("%w: currency", ErrInvalidPosting)
	case len(p.Lines) < 2:
		return fmt.Errorf("%w: at least two lines", ErrInvalidPosting)
	}
	var debit, credit int64
	for _, l := range p.Lines {
		if !accountTypes[l.AccountType] {
			return fmt.Errorf("%w: account type %q", ErrInvalidPosting, l.AccountType)
		}
		if l.AmountMinor <= 0 {
			return fmt.Errorf("%w: amounts must be positive", ErrInvalidPosting)
		}
		if l.Debit {
			debit += l.AmountMinor
		} else {
			credit += l.AmountMinor
		}
	}
	if debit != credit {
		return fmt.Errorf("%w: debit %d, credit %d", ErrUnbalanced, debit, credit)
	}
	return nil
}

// Post writes the posting inside the caller's transaction. created is false when the same business event was
// already posted; the first transaction's ID is returned and nothing is written.
func Post(ctx context.Context, tx pgx.Tx, p Posting) (txID string, created bool, err error) {
	if err := p.Validate(); err != nil {
		return "", false, err
	}
	err = tx.QueryRow(ctx, `
INSERT INTO ledger_transactions (organization_id, kind, reference_type, reference_id, description)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (organization_id, kind, reference_type, reference_id) DO NOTHING
RETURNING id::text`, p.OrganizationID, p.Kind, p.ReferenceType, p.ReferenceID, p.Description).Scan(&txID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
SELECT id::text FROM ledger_transactions
WHERE organization_id = $1 AND kind = $2 AND reference_type = $3 AND reference_id = $4`,
			p.OrganizationID, p.Kind, p.ReferenceType, p.ReferenceID).Scan(&txID)
		return txID, false, err
	}
	if err != nil {
		return "", false, err
	}
	for _, l := range p.Lines {
		accountID, err := accountID(ctx, tx, p.OrganizationID, l.AccountType, p.Currency)
		if err != nil {
			return "", false, err
		}
		direction := "credit"
		if l.Debit {
			direction = "debit"
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO ledger_entries (transaction_id, account_id, organization_id, direction, amount_minor, currency)
VALUES ($1, $2, $3, $4, $5, $6)`, txID, accountID, p.OrganizationID, direction, l.AmountMinor, p.Currency); err != nil {
			return "", false, err
		}
	}
	return txID, true, nil
}

// accountID gets or creates the organization's account. The runtime role cannot update accounts, so creation is
// INSERT ... DO NOTHING followed by a read.
func accountID(ctx context.Context, tx pgx.Tx, org, accountType, currency string) (string, error) {
	if _, err := tx.Exec(ctx, `
INSERT INTO ledger_accounts (organization_id, account_type, currency) VALUES ($1, $2, $3)
ON CONFLICT (organization_id, account_type, currency) DO NOTHING`, org, accountType, currency); err != nil {
		return "", err
	}
	var id string
	err := tx.QueryRow(ctx, `SELECT id::text FROM ledger_accounts WHERE organization_id = $1 AND account_type = $2 AND currency = $3`,
		org, accountType, currency).Scan(&id)
	return id, err
}

// Balance returns debits minus credits for the organization's account (positive for a debit balance).
func Balance(ctx context.Context, tx pgx.Tx, org, accountType, currency string) (int64, error) {
	var b int64
	err := tx.QueryRow(ctx, `
SELECT COALESCE(sum(CASE e.direction WHEN 'debit' THEN e.amount_minor ELSE -e.amount_minor END), 0)::bigint
FROM ledger_entries e JOIN ledger_accounts a ON a.id = e.account_id
WHERE a.organization_id = $1 AND a.account_type = $2 AND a.currency = $3`, org, accountType, currency).Scan(&b)
	return b, err
}
