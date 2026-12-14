# Phase 1 Slice 14 (Troops): Identity Core Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A service-level identity core: registration with a verified identifier, sign-in, opaque sessions with rotating refresh credentials and reuse detection, database-backed throttling, and a local-only verification channel.

**Architecture:** New package `internal/identity` over one migration `0018_identity.sql`. Platform-scope tables (no `organization_id`, no RLS), column privileges for `backspin_app`, all secrets stored as hashes. Callers pass a `pgx.Tx` as elsewhere; this package never starts a tenant context.

**Tech Stack:** Go 1.27.4 standard library only (`crypto/pbkdf2`, `crypto/rand`, `crypto/sha256`, `crypto/subtle`), pgx v5, PostgreSQL 18.

**Spec:** `docs/superpowers/specs/2026-12-24-phase1-slice14-identity-core-design.md`

## Global Constraints

- No new dependency, no toolchain change, no new database role or external service (CLAUDE.md). `golang.org/x/crypto` stays indirect.
- Never log or return a password, code, credential or hash; tests assert it.
- Failure responses must be indistinguishable for unknown identifier, wrong password and unverified account; unknown identifiers cost the same hashing work.
- Throttling lives in the database and fails closed; it must not depend on Redis.
- Thresholds, code length and expiry, password minimum length, PBKDF2 iterations, access and refresh lifetimes are configuration values with defaults in one `Config` struct (DR-29 and OD-5 are unset): code length 6, code expiry 10 min, max code attempts 5, sign-in failures per identifier 5 and per source 20 within 15 min, password minimum 10, PBKDF2 iterations 600000, access lifetime 15 min, refresh lifetime 30 days. Tests use a low iteration count.
- Commits: none in this plan; the user asks for the commit. Create branch `phase1-slice14-identity-core` from the tip of `phase1-slice13-hold-lock-order` before the first edit.
- Test env: `/private/tmp/claude-501/s/903802699700/scratchpad/env.sh` exports the `TEST_DATABASE_*` variables (never print `.env`); run Go tests with `-p 1 -timeout`; gate `bash scripts/check.sh` with `/Applications/Docker.app/Contents/Resources/bin` on PATH. No `timeout` command on this Mac. An applied migration must not be edited (checksum guard).

## Review Focus

- A concurrent double completion of one registration, or two registrations by email and phone spellings that normalise equal, never yields two users.
- A refresh credential used twice (sequentially or concurrently) never yields two live sessions' worth of credentials, and revokes the family.
- Responses and timings do not reveal whether an identifier exists; a taken identifier gets a notice, not a code.
- Throttling still applies when Redis is absent (this slice has none) and survives a process restart (counters in the database).
- No secret appears in any error text, security event or captured log line.
- The local channel cannot be built outside the local environment.

---

### Task 1: Schema, hashing, normalisation and tokens

**Files:**
- Create: `backend/migrations/0018_identity.sql`, `backend/internal/identity/identity.go` (package doc, `Config`, errors), `backend/internal/identity/password.go`, `backend/internal/identity/identifier.go`, `backend/internal/identity/token.go`
- Test: `backend/internal/identity/password_test.go`, `identifier_test.go`, `token_test.go`, `backend/tests/sql/identity_test.sql` (follow the pattern of the existing SQL tests and add the file to whatever list the SQL runner or `scripts/check.sh` uses)

**Interfaces (produces):**
- `type Config struct{...}` with the defaults listed above and `func DefaultConfig() Config`.
- `var ErrInvalidIdentifier, ErrWeakPassword, ErrInvalidCredentials, ErrThrottled, ErrInvalidCode, ErrInvalidSession` (generic messages; none says which part was wrong).
- `func HashPassword(pw string, iterations int) (string, error)` returns `pbkdf2-sha256$<iterations>$<salt b64>$<hash b64>`; `func VerifyPassword(pw, encoded string) (ok bool, needsRehash func(minIterations int) bool)` or an equivalent two-value API, constant-time compare.
- `func NormalizeIdentifier(raw string) (kind string, normalized string, err error)`: kind is `email` or `phone`; email is trimmed and lowercased and must contain exactly one `@` with non-empty parts and no spaces; phone strips spaces, dashes and parentheses, turns a leading `0` plus nine digits into `+66…`, otherwise requires `+` and 8 to 15 digits.
- `func NewToken() (plain string, hash []byte, err error)`: 32 random bytes base64url, hash is SHA-256; `func HashToken(plain string) []byte`.
- Tables: `users(id uuid pk, email_normalized text unique, phone_e164 text unique, email_verified_at, phone_verified_at, password_hash text not null, status text check in ('active','disabled'), created_at)` with a CHECK that at least one identifier is present and verified; `verification_challenges(id, kind, identifier_normalized, purpose check ('register'), code_hash bytea, password_hash text, attempts int, expires_at, consumed_at, created_at)` with a partial unique index on `(kind, identifier_normalized)` where `consumed_at IS NULL` is NOT used (a new Start replaces the open challenge: delete then insert inside the transaction); `sessions(id, user_id, access_hash bytea unique, access_expires_at, device_meta text, created_at, revoked_at)`; `refresh_tokens(id, session_id, token_hash bytea unique, expires_at, used_at, created_at)`; `auth_failures(id, scope check in ('identifier','source'), key_hash bytea, occurred_at)` indexed on `(scope, key_hash, occurred_at)`; `security_events(id, kind, user_id null, session_id null, source text, detail jsonb, occurred_at)`. Grants: `backspin_app` gets SELECT, INSERT and UPDATE on the columns it needs (UPDATE only on `used_at`, `revoked_at`, `attempts`, `consumed_at`, `access_hash`, `access_expires_at`, `password_hash`), INSERT on events, DELETE on `verification_challenges` and `auth_failures`; `backspin_worker` gets nothing. No RLS; the migration comment states why.

- [ ] **Step 1: Write failing tests.** `TestHashPassword_RoundTrip` (verifies, wrong password fails, two hashes of one password differ, iteration count recorded); `TestVerifyPassword_FlagsLowIterations`; `TestVerifyPassword_RejectsMalformedHashes` (empty, wrong scheme, bad base64 never panic and return false); `TestNormalizeIdentifier_Table` (case and whitespace for email; `0812345678`, `081-234-5678`, `+66 81 234 5678` all give `+66812345678`; `+14155550123` kept; `12345`, `a@`, `@b`, `a b@c.d`, `a@@b` rejected); `TestNewToken_UniqueAndHashed` (1000 tokens distinct, hash matches `HashToken`, plain not equal to hash); SQL test: both identifiers null violates the CHECK, a duplicate email or phone violates the unique index, unverified-only user violates the CHECK, `backspin_app` cannot UPDATE `users.email_normalized` or DELETE a session, `backspin_worker` cannot SELECT `users`.
- [ ] **Step 2: Run to verify they fail.** Run: `go test -p 1 ./internal/identity -count=1 -timeout 120s` and the SQL test runner as `scripts/check.sh` does it. Expected: build failure (package missing) and the SQL test failing on a missing table.
- [ ] **Step 3: Implement** the migration and the four files. PBKDF2 via `crypto/pbkdf2.Key(sha256.New, password, salt, iterations, 32)`; compare with `subtle.ConstantTimeCompare`. Salt 16 random bytes.
- [ ] **Step 4: Run to verify they pass**, plus `bash scripts/db.sh migrate` and the SQL tests. Expected: ok everywhere.
- [ ] **Step 5: Negative control:** replace the constant-time compare with `bytes.Equal`-style early exit is not testable; instead remove the `status`/verified CHECK from the migration copy and confirm the SQL test fails (then restore). Record that timing is not tested directly.

### Task 2: Registration and the local channel

**Files:**
- Create: `backend/internal/identity/channel.go`, `backend/internal/identity/register.go`
- Test: `backend/internal/identity/register_integration_test.go`, `channel_test.go`

**Interfaces:**
- Consumes: Task 1 (`Config`, hashing, normalisation, tokens, tables).
- Produces: `type Channel interface { SendCode(ctx, kind, to, code string) error; SendNotice(ctx, kind, to, notice string) error }`; `type LocalSink` implementing it with `Messages() []Message` (kind, to, code or notice); `func NewLocalSink(env string) (*LocalSink, error)` returning `ErrNotLocal` unless `env == "local"` (check how the project names its environment in `internal/platform/config` and use that value); `func StartRegistration(ctx, tx pgx.Tx, ch Channel, cfg Config, now time.Time, identifier, password string) error` (returns nil whether or not the identifier is taken; returns `ErrInvalidIdentifier` or `ErrWeakPassword` only for input errors that reveal nothing about accounts); `func CompleteRegistration(ctx, tx pgx.Tx, cfg Config, now time.Time, identifier, code string) (userID string, err error)`.
- Rules: Start deletes any open challenge for the same identifier and inserts a new one with a 6-digit code (crypto/rand, zero padded), stores only `code_hash` (SHA-256 of the code) and the password hash; a taken identifier (a user with that normalised value verified) gets `SendNotice` and no challenge. Complete checks expiry and attempts (increment on wrong code; at the limit the challenge is consumed and `security_events` gets `code_attempts_exceeded`), then inserts the user with the identifier verified and `ON CONFLICT DO NOTHING` semantics so a concurrent completion makes exactly one user and the loser gets `ErrInvalidCode`; the challenge is marked consumed in the same transaction.

- [ ] **Step 1: Write failing tests.** `TestStartRegistration_SameResponseWhetherTakenOrFree` (both return nil; free gets a code message, taken gets a notice message and no challenge row); `TestStartRegistration_ReplacesTheOpenChallenge`; `TestCompleteRegistration_CreatesOneVerifiedUser` (email and phone variants); `TestCompleteRegistration_WrongCodeCountsAndLocks` (5 wrong codes then the right one fails, event written); `TestCompleteRegistration_ExpiredCode`; `TestCompleteRegistration_ConcurrentCompletionsMakeOneUser` (20 goroutines, one challenge replayed by copying the row for each of them is not allowed: use one challenge and 20 completions with the right code; exactly one nil error, one user row); `TestRegistration_EquivalentSpellingsAreOneIdentity` (`Alice@Example.com ` then `alice@example.com`; `0812345678` then `+66812345678`); `TestRegistration_NeverStoresPlainSecrets` (query every text and bytea column of the tables for the plain password and plain code); `TestNewLocalSink_RefusesNonLocal` (`staging`, `production`, empty).
- [ ] **Step 2: Run to verify they fail.** Run: `go test -p 1 ./internal/identity -run 'Registration|LocalSink' -count=1 -timeout 120s`. Expected: build failure, then failures on missing behaviour.
- [ ] **Step 3: Implement** both files; code comparison with `subtle.ConstantTimeCompare` on hashes.
- [ ] **Step 4: Run to verify they pass.**
- [ ] **Step 5: Negative controls** (restore each): drop the unique index on `users.email_normalized` in a scratch DB copy or comment the conflict handling, so the concurrency test fails; make Start return a distinct error for a taken identifier, so the response test fails; store the plain code in `code_hash`, so the no-plain-secrets test fails.

### Task 3: Sign-in, throttling, sessions and refresh rotation

**Files:**
- Create: `backend/internal/identity/signin.go`, `backend/internal/identity/session.go`, `backend/internal/identity/throttle.go`
- Test: `backend/internal/identity/signin_integration_test.go`, `session_integration_test.go`, `throttle_integration_test.go`

**Interfaces:**
- Consumes: Tasks 1 and 2.
- Produces: `type Credentials struct{ Access, Refresh string; AccessExpiresAt, RefreshExpiresAt time.Time; SessionID string }`; `type Principal struct{ UserID, SessionID string }`; `func SignIn(ctx, tx, cfg, now, identifier, password, source, device string) (Credentials, error)`; `func Authenticate(ctx, tx, now, access string) (Principal, error)`; `func Refresh(ctx, tx, cfg, now, refresh string) (Credentials, error)`; `func SignOut(ctx, tx, sessionID string) error`; `func RevokeAllSessions(ctx, tx, userID string) error`. Failures return only `ErrInvalidCredentials`, `ErrThrottled` or `ErrInvalidSession`.
- Rules: SignIn first checks the throttle (failures in the window per hashed identifier and per source label, counted from `auth_failures`; at or over the limit returns `ErrThrottled` and writes a `throttled` security event once per window); an unknown identifier verifies the password against a fixed dummy hash of the same iteration count; every failure inserts an `auth_failures` row for both scopes; success deletes the identifier's failures, creates a session with a new access credential and a refresh credential, and re-hashes the password when `needsRehash`. Authenticate matches `access_hash` with unexpired and unrevoked session. Refresh runs `SELECT ... FOR UPDATE` on the refresh row: unknown, expired or revoked-session → `ErrInvalidSession`; `used_at` set → revoke the session (all its refresh rows unusable), write `refresh_reuse` event, return `ErrInvalidSession`; otherwise mark used, rotate `access_hash` and issue a new refresh row. Two concurrent refreshes of one credential: the second blocks on the row lock, then sees `used_at` and revokes the family (the first request's new credentials die with it; recorded as the intended behaviour).

- [ ] **Step 1: Write failing tests.** `TestSignIn_UnknownWrongAndUnverifiedAreTheSameError` (compare `errors.Is` and the error text); `TestSignIn_CreatesSessionAndAuthenticates`; `TestSignIn_ThrottlesPerIdentifierAndPerSource` (limit then `ErrThrottled` even with the right password; event written once per window; a different identifier from another source is unaffected; window passing clears it); `TestThrottle_SurvivesRestart` (counters read from the database through a fresh transaction on a new pool); `TestSignIn_RehashesLowIterationHash` (insert a user hashed at low iterations, sign in under a higher setting, stored hash changes and still verifies); `TestAuthenticate_ExpiredRevokedAndUnknown`; `TestRefresh_RotatesAndOldCredentialIsRejected`; `TestRefresh_ReuseRevokesTheFamily` (reuse an old refresh credential: error, event, and the newest access and refresh credentials stop working); `TestRefresh_ConcurrentUseOfOneCredential` (20 goroutines: at most one success, session revoked afterwards if more than one attempt reached the row, no panic, no deadlock); `TestRevokeAllSessions_AndSignOut`; `TestNoSecretsInErrorsEventsOrLogs` (run register, sign-in, failed sign-in, refresh, reuse with a captured `slog` handler; search errors, `security_events.detail`, and log output for the password, code, access and refresh credentials and hashes).
- [ ] **Step 2: Run to verify they fail**, then **Step 3: Implement** and **Step 4: Run to verify they pass** with `go test -p 1 ./internal/identity -count=1 -timeout 300s`, then `-race`.
- [ ] **Step 5: Negative controls** (restore each): skip the family revocation on reuse → `TestRefresh_ReuseRevokesTheFamily` fails; return a distinct error for an unknown identifier → the same-error test fails; skip the dummy hash and measure nothing (timing is not tested; record this); count failures in a package variable instead of the table → `TestThrottle_SurvivesRestart` fails; drop `FOR UPDATE` in Refresh → the concurrency test fails or shows two successes.

### Task 4: Documentation, decision record and gate

**Files:**
- Create: `docs/OPERATIONS/PHASE_1_SLICE_14_HANDOFF.md`, `docs/OPERATIONS/CHANGE_RECORDS/2026-12-24-dr-04-identity-decision.md`, `docs/OPERATIONS/CHANGE_RECORDS/2026-12-24-phase-1-slice-14-waiver-extension.md` ("Extension 15", approver name and end date blank)
- Modify: waiver pointer line, `DECISION_REGISTER.md` DR-04 row (decided in part: Q1, Q2, Q4, Q5; Q3 assumption; thresholds open), `T1-REQ-001-IDENTITY-ACCESS.md` OD-1, OD-2, OD-5 notes (OD-5: values are configuration), ADR-004 status note, `P0_DECISIONS_BACKLOG.md` 1.1, `PHASE_1_BACKLOG.md` item 3 row (partly done: core only), `PHASE_1_GATE_STATUS.md`, `CHANGELOG.md`, the config documentation if one lists configuration values, and `scripts/check-traceability` mappings if a new `@T1-AC-` tag needs registering (tag the tests with `@T1-AC-001`, `005`, `075`, `078`, `079` as relevant)

- [ ] **Step 1: Docs.** The decision record states the owner's answers (name of approver left blank, how it was given), the Q3 assumption, what remains open (DR-29 numbers, MFA, providers, region and legal review). The handoff states the real numbers, negative controls and results, rulings (code replaces the open challenge; concurrent refresh revokes the family; platform-scope tables without RLS and the residual risk; no timing test; the sink env value used), what is not built, and that no independent review was run.
- [ ] **Step 2: Gate.** Run `bash scripts/check.sh` (expect exit 0), then `go test -race -p 1 -count=1 -v ./...` and count `--- PASS`, `--- FAIL`, `--- SKIP` (baseline 302 passed, 0 failed, 0 skipped; SQL test files 14 plus the new one). Also run `go test -race -p 1 ./internal/identity -count=5`.
- [ ] **Step 3: Report** in Thai with real numbers and rulings; do not commit.
