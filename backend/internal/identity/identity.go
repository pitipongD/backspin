// Package identity is the service-level core of authentication (Phase 1 item 3, DR-04 answers of 2026-12-24):
// registration with a verified identifier, password sign-in, opaque sessions and rotating refresh credentials with
// reuse detection, and database-backed throttling. It has no HTTP, no MFA, no roles and no organizations: the
// tenant context stays empty until memberships exist.
//
// Every secret (password, verification code, access and refresh credentials) is stored as a hash and never appears
// in an error, a security event or a log line. Failures that could reveal whether an account exists return the same
// generic errors. Platform-scope tables have no row-level security; see migration 0018 for the residual risk.
package identity

import (
	"errors"
	"time"
)

// Errors. None says which part of a credential was wrong.
var (
	ErrInvalidIdentifier  = errors.New("identity: invalid identifier")
	ErrWeakPassword       = errors.New("identity: password does not meet the policy")
	ErrInvalidCredentials = errors.New("identity: invalid credentials")
	ErrThrottled          = errors.New("identity: too many attempts, try again later")
	ErrInvalidCode        = errors.New("identity: invalid or expired code")
	ErrInvalidSession     = errors.New("identity: invalid session")
	ErrNotLocal           = errors.New("identity: the local channel is only available in local development")
)

// Config holds every value DR-29 and OD-5 have not set yet. They are configuration, never constants in the logic;
// the defaults are provisional and need the security owner's sign-off.
type Config struct {
	CodeDigits            int
	CodeTTL               time.Duration
	MaxCodeAttempts       int
	FailuresPerIdentifier int
	FailuresPerSource     int
	FailureWindow         time.Duration
	PasswordMinLength     int
	PBKDF2Iterations      int
	AccessTTL             time.Duration
	RefreshTTL            time.Duration
}

// DefaultConfig returns the provisional defaults.
func DefaultConfig() Config {
	return Config{
		CodeDigits: 6, CodeTTL: 10 * time.Minute, MaxCodeAttempts: 5,
		FailuresPerIdentifier: 5, FailuresPerSource: 20, FailureWindow: 15 * time.Minute,
		PasswordMinLength: 10, PBKDF2Iterations: 600000,
		AccessTTL: 15 * time.Minute, RefreshTTL: 30 * 24 * time.Hour,
	}
}
