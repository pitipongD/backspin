package identity

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// Credentials are what a successful sign-in or refresh returns. Only their hashes are stored.
type Credentials struct {
	Access, Refresh                   string
	AccessExpiresAt, RefreshExpiresAt time.Time
	SessionID                         string
}

var (
	dummyMu     sync.Mutex
	dummyHashes = map[int]string{}
)

// dummyHash is verified against when the identifier is unknown, so an unknown identifier costs the same hashing
// work as a wrong password.
func dummyHash(iterations int) string {
	dummyMu.Lock()
	defer dummyMu.Unlock()
	h, ok := dummyHashes[iterations]
	if !ok {
		h, _ = HashPassword("dummy-password-for-equal-work", iterations)
		dummyHashes[iterations] = h
	}
	return h
}

// SignIn checks the password and starts a session. Unknown identifier, wrong password, disabled user and an
// identifier that is not an account all return ErrInvalidCredentials (T1-AC-078). Failures are counted in the
// database and persist; past the threshold the call returns ErrThrottled even for the right password (T1-AC-075).
// source is a coarse label supplied by the caller (for example a network prefix), never read from headers here.
func SignIn(ctx context.Context, db DB, cfg Config, now time.Time, identifier, password, source, device string) (Credentials, error) {
	kind, norm, nerr := NormalizeIdentifier(identifier)
	if nerr != nil {
		norm = "invalid:" + identifier
	}
	if source == "" {
		source = "unknown"
	}
	idKey, srcKey := throttleKey(scopeIdentifier, norm), throttleKey(scopeSource, source)
	var creds Credentials
	err := inTx(ctx, db, func(tx pgx.Tx) error {
		blocked, err := throttled(ctx, tx, cfg, now, idKey, srcKey, source)
		if err != nil {
			return err
		}
		if blocked {
			return commitThenFail{ErrThrottled}
		}
		var uid, stored string
		found := false
		if nerr == nil {
			col := "email_normalized"
			if kind == KindPhone {
				col = "phone_e164"
			}
			err := tx.QueryRow(ctx, `SELECT id::text, password_hash FROM users WHERE `+col+` = $1 AND status = 'active'`, norm).Scan(&uid, &stored)
			if err == nil {
				found = true
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if !found {
			stored = dummyHash(cfg.PBKDF2Iterations)
		}
		ok, iters := VerifyPassword(password, stored)
		if !found || !ok {
			if err := recordFailure(ctx, tx, now, idKey, srcKey); err != nil {
				return err
			}
			return commitThenFail{ErrInvalidCredentials}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM auth_failures WHERE scope = $1 AND key_hash = $2`, scopeIdentifier, idKey); err != nil {
			return err
		}
		if iters < cfg.PBKDF2Iterations {
			upgraded, err := HashPassword(password, cfg.PBKDF2Iterations)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = $3 WHERE id = $1`, uid, upgraded, now); err != nil {
				return err
			}
		}
		creds, err = newSession(ctx, tx, cfg, now, uid, device)
		return err
	})
	if err != nil {
		return Credentials{}, err
	}
	return creds, nil
}

func newSession(ctx context.Context, tx pgx.Tx, cfg Config, now time.Time, userID, device string) (Credentials, error) {
	access, accessHash, err := NewToken()
	if err != nil {
		return Credentials{}, err
	}
	refresh, refreshHash, err := NewToken()
	if err != nil {
		return Credentials{}, err
	}
	c := Credentials{Access: access, Refresh: refresh, AccessExpiresAt: now.Add(cfg.AccessTTL), RefreshExpiresAt: now.Add(cfg.RefreshTTL)}
	if len(device) > 200 {
		device = device[:200]
	}
	if err := tx.QueryRow(ctx, `INSERT INTO sessions (user_id, access_hash, access_expires_at, device_meta, created_at) VALUES ($1, $2, $3, $4, $5) RETURNING id::text`,
		userID, accessHash, c.AccessExpiresAt, device, now).Scan(&c.SessionID); err != nil {
		return Credentials{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO refresh_tokens (session_id, token_hash, expires_at, created_at) VALUES ($1, $2, $3, $4)`,
		c.SessionID, refreshHash, c.RefreshExpiresAt, now); err != nil {
		return Credentials{}, err
	}
	return c, nil
}
