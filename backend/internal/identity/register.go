package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// codeHash is the stored form of a verification code: the code is short, so it is bound to the identifier, and the
// challenge is protected by its expiry and attempt limit rather than by the hash.
func codeHash(identifier, code string) []byte {
	sum := sha256.Sum256([]byte(identifier + ":" + code))
	return sum[:]
}

func newCode(digits int) (string, error) {
	max := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", digits, n), nil
}

func userExists(ctx context.Context, tx pgx.Tx, kind, normalized string) (bool, error) {
	col := "email_normalized"
	if kind == KindPhone {
		col = "phone_e164"
	}
	var one int
	err := tx.QueryRow(ctx, "SELECT 1 FROM users WHERE "+col+" = $1", normalized).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// StartRegistration begins a registration (T1-AC-001). A free identifier gets a code and an open challenge that
// holds the password hash; a taken one gets a notice instead and no challenge. The answer is nil in both cases
// (T1-AC-078), and both do the same hashing work. Only input errors that say nothing about accounts are returned.
func StartRegistration(ctx context.Context, db DB, ch Channel, cfg Config, now time.Time, identifier, password string) error {
	kind, norm, err := NormalizeIdentifier(identifier)
	if err != nil {
		return err
	}
	if utf8.RuneCountInString(password) < cfg.PasswordMinLength {
		return ErrWeakPassword
	}
	pwHash, err := HashPassword(password, cfg.PBKDF2Iterations)
	if err != nil {
		return err
	}
	return inTx(ctx, db, func(tx pgx.Tx) error {
		taken, err := userExists(ctx, tx, kind, norm)
		if err != nil {
			return err
		}
		if taken {
			return ch.SendNotice(ctx, kind, norm, "already_registered")
		}
		code, err := newCode(cfg.CodeDigits)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM verification_challenges WHERE kind = $1 AND identifier_normalized = $2`, kind, norm); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO verification_challenges (kind, identifier_normalized, purpose, code_hash, password_hash, expires_at, created_at)
VALUES ($1, $2, 'register', $3, $4, $5, $6)`, kind, norm, codeHash(norm, code), pwHash, now.Add(cfg.CodeTTL), now); err != nil {
			return err
		}
		return ch.SendCode(ctx, kind, norm, code)
	})
}

// CompleteRegistration verifies the code and creates the user (T1-AC-001). Wrong codes are counted and persist
// even though the call fails; at the limit the challenge is consumed and a security event is written. Concurrent
// completions of one challenge, or of two challenges for one identifier, create exactly one user (T1-AC-080).
func CompleteRegistration(ctx context.Context, db DB, cfg Config, now time.Time, identifier, code string) (string, error) {
	kind, norm, err := NormalizeIdentifier(identifier)
	if err != nil {
		return "", ErrInvalidCode
	}
	var userID string
	err = inTx(ctx, db, func(tx pgx.Tx) error {
		var (
			id, pwHash string
			stored     []byte
			attempts   int
			expires    time.Time
		)
		err := tx.QueryRow(ctx, `
SELECT id::text, code_hash, password_hash, attempts, expires_at FROM verification_challenges
WHERE kind = $1 AND identifier_normalized = $2 AND consumed_at IS NULL
ORDER BY created_at DESC, id LIMIT 1 FOR UPDATE`, kind, norm).Scan(&id, &stored, &pwHash, &attempts, &expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidCode
		}
		if err != nil {
			return err
		}
		if !now.Before(expires) || attempts >= cfg.MaxCodeAttempts {
			return ErrInvalidCode
		}
		if subtle.ConstantTimeCompare(stored, codeHash(norm, code)) != 1 {
			attempts++
			if _, err := tx.Exec(ctx, `UPDATE verification_challenges SET attempts = $2::int, consumed_at = CASE WHEN $2::int >= $3::int THEN $4::timestamptz ELSE NULL END WHERE id = $1`,
				id, attempts, cfg.MaxCodeAttempts, now); err != nil {
				return err
			}
			if attempts >= cfg.MaxCodeAttempts {
				if _, err := tx.Exec(ctx, `INSERT INTO security_events (kind, detail, occurred_at) VALUES ('code_attempts_exceeded', jsonb_build_object('purpose', 'register', 'kind', $1::text), $2)`, kind, now); err != nil {
					return err
				}
			}
			return commitThenFail{ErrInvalidCode}
		}
		col, verified := "email_normalized", "email_verified_at"
		if kind == KindPhone {
			col, verified = "phone_e164", "phone_verified_at"
		}
		err = tx.QueryRow(ctx, `INSERT INTO users (`+col+`, `+verified+`, password_hash, created_at, updated_at) VALUES ($1, $2, $3, $2, $2)
ON CONFLICT (`+col+`) DO NOTHING RETURNING id::text`, norm, now, pwHash).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			// another challenge for the same identifier completed first
			return commitThenFail{consumeAndFail(ctx, tx, id, now)}
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE verification_challenges SET consumed_at = $2 WHERE id = $1`, id, now)
		return err
	})
	if err != nil {
		return "", err
	}
	return userID, nil
}

// consumeAndFail closes a challenge whose identifier was registered meanwhile and returns the generic error.
func consumeAndFail(ctx context.Context, tx pgx.Tx, id string, now time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE verification_challenges SET consumed_at = $2 WHERE id = $1`, id, now); err != nil {
		return err
	}
	return ErrInvalidCode
}
