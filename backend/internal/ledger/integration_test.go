package ledger

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"testing"

	"github.com/jackc/pgx/v5"

	"backspin/backend/internal/platform/database"
	"backspin/backend/internal/platform/testdb"
)

func ref(n int) string { return fmt.Sprintf("c0000000-0000-4000-8000-%012d", n) }

func receipt(org string, n int, amount int64) Posting {
	return Posting{OrganizationID: org, Kind: "receipt", ReferenceType: "payment", ReferenceID: ref(n), Currency: "THB",
		Lines: lines(amount, amount)}
}

func inTx(t *testing.T, env *testdb.Env, org string, fn func(tx pgx.Tx) error) error {
	t.Helper()
	return env.App.WithTenantTx(context.Background(), database.TenantContext{OrgIDs: []string{org}}, fn)
}

func TestLedger_PostIsIdempotent(t *testing.T) {
	env := testdb.Setup(t)
	ctx := context.Background()
	var first, second string
	var c1, c2 bool
	err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) (err error) {
		if first, c1, err = Post(ctx, tx, receipt(testdb.OrgA, 1, 30000)); err != nil {
			return err
		}
		second, c2, err = Post(ctx, tx, receipt(testdb.OrgA, 1, 30000))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !c1 || c2 || first != second {
		t.Fatalf("a repeated posting must return the first transaction: %v %v %s %s", c1, c2, first, second)
	}
	var n int
	if err := env.Owner.QueryRow(ctx, "SELECT count(*) FROM ledger_entries WHERE transaction_id = $1", first).Scan(&n); err != nil || n != 2 {
		t.Fatalf("exactly two entries expected: %d %v", n, err)
	}
	_ = inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		b, err := Balance(ctx, tx, testdb.OrgA, "bank_received", "THB")
		if err != nil || b != 30000 {
			t.Errorf("bank_received balance: %d %v", b, err)
		}
		return nil
	})
}

// @T1-AC-131
func TestLedger_T1_AC_131_DatabaseRefusesUnbalancedEvenWithoutValidation(t *testing.T) {
	env := testdb.Setup(t)
	ctx := context.Background()
	err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		p := receipt(testdb.OrgA, 2, 100)
		if _, _, err := Post(ctx, tx, p); err != nil {
			return err
		}
		// Bypass the Go validation: add a lone entry to an existing transaction. The deferred trigger must refuse at commit.
		_, err := tx.Exec(ctx, `INSERT INTO ledger_entries (transaction_id, account_id, organization_id, direction, amount_minor, currency)
			SELECT t.id, a.id, t.organization_id, 'debit', 1, 'THB' FROM ledger_transactions t
			JOIN ledger_accounts a ON a.organization_id = t.organization_id AND a.account_type = 'bank_received'
			WHERE t.reference_id = $1`, ref(2))
		return err
	})
	if err == nil {
		t.Fatal("an unbalanced transaction was committed")
	}
}

// @T1-AC-132
func TestLedger_T1_AC_132_RuntimeRoleCannotUpdateOrDelete(t *testing.T) {
	env := testdb.Setup(t)
	ctx := context.Background()
	if err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error { _, _, err := Post(ctx, tx, receipt(testdb.OrgA, 3, 500)); return err }); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{"UPDATE ledger_entries SET amount_minor = 1", "DELETE FROM ledger_entries", "DELETE FROM ledger_transactions", "UPDATE ledger_accounts SET currency = 'USD'"} {
		err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, stmt); return err })
		if err == nil {
			t.Errorf("%q succeeded for the runtime role", stmt)
		}
	}
}

func TestLedger_CrossTenantInvisible(t *testing.T) {
	env := testdb.Setup(t)
	ctx := context.Background()
	if err := inTx(t, env, testdb.OrgB, func(tx pgx.Tx) error { _, _, err := Post(ctx, tx, receipt(testdb.OrgB, 4, 700)); return err }); err != nil {
		t.Fatal(err)
	}
	_ = inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM ledger_entries").Scan(&n); err != nil || n != 0 {
			t.Errorf("org A saw org B entries: %d %v", n, err)
		}
		return nil
	})
	// Posting for another organization under org A's context is refused by row-level security.
	err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error { _, _, err := Post(ctx, tx, receipt(testdb.OrgB, 5, 1)); return err })
	if err == nil {
		t.Fatal("cross-tenant posting succeeded")
	}
}

func TestLedger_BalanceFollowsPostings(t *testing.T) {
	env := testdb.Setup(t)
	ctx := context.Background()
	rng := rand.New(rand.NewSource(42))
	var total int64
	err := inTx(t, env, testdb.OrgA, func(tx pgx.Tx) error {
		for i := 0; i < 25; i++ {
			amt := int64(rng.Intn(100000) + 1)
			if _, created, err := Post(ctx, tx, receipt(testdb.OrgA, 100+i, amt)); err != nil || !created {
				return fmt.Errorf("post %d: %v %v", i, created, err)
			}
			total += amt
		}
		bank, err := Balance(ctx, tx, testdb.OrgA, "bank_received", "THB")
		if err != nil {
			return err
		}
		held, err := Balance(ctx, tx, testdb.OrgA, "booking_funds_held", "THB")
		if err != nil {
			return err
		}
		if bank != total || held != -total || bank+held != 0 {
			return errors.New(fmt.Sprintf("balances do not follow postings: bank=%d held=%d total=%d", bank, held, total))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
