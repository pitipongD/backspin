package identity

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Principal is the authenticated caller. It carries no organizations yet: memberships do not exist, so the tenant
// context derived from it stays empty until the roles slice.
type Principal struct {
	UserID, SessionID string
}

// Authenticate resolves an access credential. It checks the database on every call, so revocation takes effect at
// the next request (propagation bound zero). Every failure is ErrInvalidSession.
func Authenticate(ctx context.Context, db DB, now time.Time, access string) (Principal, error) {
	if access == "" {
		return Principal{}, ErrInvalidSession
	}
	var p Principal
	err := inTx(ctx, db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
SELECT s.user_id::text, s.id::text FROM sessions s JOIN users u ON u.id = s.user_id
WHERE s.access_hash = $1 AND s.revoked_at IS NULL AND s.access_expires_at > $2 AND u.status = 'active'`,
			HashToken(access), now).Scan(&p.UserID, &p.SessionID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidSession
		}
		return err
	})
	if err != nil {
		return Principal{}, err
	}
	return p, nil
}

// Refresh rotates the refresh credential: the presented one becomes used and a new pair is issued. Presenting a
// used credential revokes the whole session and writes a security event (T1-AC-005). The refresh row is locked, so
// of several concurrent uses of one credential exactly one succeeds and the rest revoke the session.
func Refresh(ctx context.Context, db DB, cfg Config, now time.Time, refresh string) (Credentials, error) {
	if refresh == "" {
		return Credentials{}, ErrInvalidSession
	}
	var creds Credentials
	err := inTx(ctx, db, func(tx pgx.Tx) error {
		var (
			rtID, sessionID, userID string
			used                    *time.Time
			expires                 time.Time
			revoked                 *time.Time
		)
		err := tx.QueryRow(ctx, `
SELECT rt.id::text, rt.session_id::text, s.user_id::text, rt.used_at, rt.expires_at, s.revoked_at
FROM refresh_tokens rt JOIN sessions s ON s.id = rt.session_id
WHERE rt.token_hash = $1 FOR UPDATE OF rt`, HashToken(refresh)).Scan(&rtID, &sessionID, &userID, &used, &expires, &revoked)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidSession
		}
		if err != nil {
			return err
		}
		if revoked != nil {
			return ErrInvalidSession
		}
		if used != nil {
			if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL`, sessionID, now); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO security_events (kind, user_id, session_id, occurred_at) VALUES ('refresh_reuse', $1, $2, $3)`, userID, sessionID, now); err != nil {
				return err
			}
			return commitThenFail{ErrInvalidSession}
		}
		if !now.Before(expires) {
			return ErrInvalidSession
		}
		if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET used_at = $2 WHERE id = $1`, rtID, now); err != nil {
			return err
		}
		access, accessHash, err := NewToken()
		if err != nil {
			return err
		}
		next, nextHash, err := NewToken()
		if err != nil {
			return err
		}
		creds = Credentials{Access: access, Refresh: next, AccessExpiresAt: now.Add(cfg.AccessTTL), RefreshExpiresAt: now.Add(cfg.RefreshTTL), SessionID: sessionID}
		if _, err := tx.Exec(ctx, `UPDATE sessions SET access_hash = $2, access_expires_at = $3 WHERE id = $1`, sessionID, accessHash, creds.AccessExpiresAt); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO refresh_tokens (session_id, token_hash, expires_at, created_at) VALUES ($1, $2, $3, $4)`,
			sessionID, nextHash, creds.RefreshExpiresAt, now)
		return err
	})
	if err != nil {
		return Credentials{}, err
	}
	return creds, nil
}

// SignOut revokes one session. Revoking an unknown or already revoked session is not an error.
func SignOut(ctx context.Context, db DB, now time.Time, sessionID string) error {
	return inTx(ctx, db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL`, sessionID, now)
		return err
	})
}

// RevokeAllSessions revokes every session of a user (recovery and security response, T1-AC-079) and writes one event.
func RevokeAllSessions(ctx context.Context, db DB, now time.Time, userID string) error {
	return inTx(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, userID, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO security_events (kind, user_id, occurred_at) VALUES ('sessions_revoked', $1, $2)`, userID, now)
		return err
	})
}
