package identity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/jackc/pgx/v5"
)

// Throttling counts failures in the database (never in Redis or memory), so it fails closed and survives a
// restart. Keys are hashes: the table and the events never hold a raw identifier or source label.
const (
	scopeIdentifier = "identifier"
	scopeSource     = "source"
)

func throttleKey(scope, value string) []byte {
	sum := sha256.Sum256([]byte(scope + ":" + value))
	return sum[:]
}

func failuresInWindow(ctx context.Context, tx pgx.Tx, scope string, key []byte, now time.Time, window time.Duration) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM auth_failures WHERE scope = $1 AND key_hash = $2 AND occurred_at > $3`,
		scope, key, now.Add(-window)).Scan(&n)
	return n, err
}

// throttled reports whether sign-in is refused for this identifier or source. The first refusal in a window
// writes one security event per key.
func throttled(ctx context.Context, tx pgx.Tx, cfg Config, now time.Time, idKey, srcKey []byte, source string) (bool, error) {
	for _, c := range []struct {
		scope string
		key   []byte
		limit int
	}{{scopeIdentifier, idKey, cfg.FailuresPerIdentifier}, {scopeSource, srcKey, cfg.FailuresPerSource}} {
		n, err := failuresInWindow(ctx, tx, c.scope, c.key, now, cfg.FailureWindow)
		if err != nil {
			return false, err
		}
		if n < c.limit {
			continue
		}
		short := hex.EncodeToString(c.key)[:16]
		var seen int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM security_events WHERE kind = 'throttled' AND detail->>'key' = $1 AND occurred_at > $2`,
			short, now.Add(-cfg.FailureWindow)).Scan(&seen); err != nil {
			return false, err
		}
		if seen == 0 {
			if _, err := tx.Exec(ctx, `INSERT INTO security_events (kind, source, detail, occurred_at) VALUES ('throttled', $1, jsonb_build_object('scope', $2::text, 'key', $3::text), $4)`,
				shortSource(source), c.scope, short, now); err != nil {
				return false, err
			}
		}
		return true, nil
	}
	return false, nil
}

func recordFailure(ctx context.Context, tx pgx.Tx, now time.Time, idKey, srcKey []byte) error {
	_, err := tx.Exec(ctx, `INSERT INTO auth_failures (scope, key_hash, occurred_at) VALUES ($1, $2, $4), ($3, $5, $4)`,
		scopeIdentifier, idKey, scopeSource, now, srcKey)
	return err
}

func shortSource(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}
