package identity

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// DB starts a transaction. *database.Pool satisfies it. Identity functions take a DB rather than a transaction
// because failure counters, attempt counters and family revocation must commit even when the call returns an
// error; a caller's rolled-back transaction would silently undo them.
type DB interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// commitThenFail makes inTx commit the work done so far and then return err.
type commitThenFail struct{ err error }

func (c commitThenFail) Error() string { return c.err.Error() }
func (c commitThenFail) Unwrap() error { return c.err }

// inTx runs fn in a transaction: commit when fn returns nil, roll back on any other error, except that a
// commitThenFail commits first and then returns the wrapped error.
func inTx(ctx context.Context, db DB, fn func(tx pgx.Tx) error) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	ferr := fn(tx)
	var keep commitThenFail
	if ferr == nil || errors.As(ferr, &keep) {
		if cerr := tx.Commit(ctx); cerr != nil {
			return cerr
		}
		if ferr != nil {
			return keep.err
		}
		return nil
	}
	_ = tx.Rollback(ctx)
	return ferr
}
