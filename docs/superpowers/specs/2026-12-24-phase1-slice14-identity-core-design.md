# Design: Phase 1 slice 14 (Troops) — identity core: users, verification, sessions, refresh rotation

Status: **Draft for approval** (2026-12-24). Branch from the tip of `phase1-slice13-hold-lock-order` (PRs 10 to 14 are unmerged). Opens Phase 1 item 3 after the owner's answers on DR-04 (see "Decision basis").

## Decision basis (owner's answers in chat, 2026-12-24)
Q1 **A**: authentication is built into the Go monolith behind one `identity` package boundary. Q2 **both** identifiers: one verified at registration, the other addable later; one active identity per normalised email and per normalised E.164 number. Q4 **opaque session credential** plus rotating refresh credential, both stored hashed, grants resolved from the database on every request. Q5 **as proposed**: a local stand-in verification channel that is refused outside local development. Password hashing: **PBKDF2-HMAC-SHA256 from the standard library** (`crypto/pbkdf2`), upgradeable. Q3 was not answered: this slice uses a password plus a verified identifier (the proposal's default) and builds **no MFA**; that assumption is recorded, not decided. DR-29 numbers are not set: every threshold is a configuration value with a stated default.

## Intent and why
Every booking carries a `user_id` that points at nothing, and `app.user_id` is never set by anything. Without identity there is no HTTP endpoint, no staff role, no real customer. This slice builds the service-level core and proves the security properties that are testable without HTTP: one identity per identifier under concurrency, no account enumeration, refresh reuse revokes the session family, attempts are throttled and the throttle survives Redis being absent.

## Goals (service level, package `internal/identity`, one migration `0018_identity.sql`)
- **Registration** (T1-AC-001, 078, 080): `StartRegistration(identifier, password)` creates a pending challenge (hashed code, expiry, attempt counter, the password hash held with it) and sends the code through the `Channel`. `CompleteRegistration(identifier, code)` creates the user inside one transaction. The response of Start is identical whether the identifier is free or taken (a taken identifier gets an "already registered" notice through the channel instead of a code). Two concurrent completions for one identifier yield exactly one user (unique indexes, not a lock).
- **Sign-in** (T1-AC-078, 075): `SignIn(identifier, password, device)` returns an access credential and a refresh credential for a new session; failure is one indistinguishable error for unknown identifier, wrong password and unverified account, and unknown identifiers cost the same hashing time. Failures are counted per identifier and per source in the database; past the threshold, sign-in and code checks are refused and a security event is written. Counters never depend on Redis.
- **Authenticate** (ADR-013 prerequisite): `Authenticate(accessCredential)` returns the principal (user ID, session ID) if the session is active and unexpired. It does not yet return organizations: memberships do not exist (non-goal), so the tenant context stays empty until the roles slice.
- **Refresh rotation** (T1-AC-005): `Refresh(refreshCredential)` marks the presented credential used and issues a new pair; presenting a used or revoked credential revokes the whole session family, writes a security event and returns the same generic error. Concurrent refreshes with one credential: exactly one succeeds, the other triggers the revocation.
- **Revocation primitives**: `SignOut(session)` and `RevokeAllSessions(user)` (T1-AC-079 needs it later). Revoked sessions fail `Authenticate` on the next call (propagation bound zero).
- **Password hashing**: PBKDF2-HMAC-SHA256, per-user random salt, iteration count read from configuration (default 600000; tests use a small value), stored as a self-describing string; `SignIn` reports when a hash is below the current setting and re-hashes it with the password just proven.
- **Local channel**: `Channel` interface (`SendCode`, `SendNotice`); `LocalSink` records messages for tests; `NewLocalSink(env)` refuses to build unless the environment is local, and the worker and server startup refuse a non-local environment configured with it.
- **Decision record**: change record for DR-04 (Q1, Q2, Q4, Q5 and the Q3 assumption), register row updated, REQ-001 OD-1, OD-2 and OD-5 notes, `P0_DECISIONS_BACKLOG.md` 1.1 updated, waiver extension 15.

## Non-goals
HTTP endpoints, cookies, CSRF; MFA and step-up (T1-AC-076); memberships, roles, invitations, organization creation, deriving `app.org_ids` and `app.elevation_id`; recovery and password reset; adding or changing a second identifier after registration; social sign-in; real SMS or email providers (DR-18, DR-15); DR-29 thresholds; foreign keys from `bookings.user_id` (a later migration once users exist in every environment; no data migration needed because bookings so far are test data, to be confirmed).

## Anti-goals
- A code, password, credential or token ever written to a log, an error, an audit event or a security event.
- A response or a timing that tells a caller whether an identifier is registered.
- A rate limit that fails open, or that lives only in Redis.
- Two active users for one normalised identifier, or a user without a verified identifier.
- A refresh credential that works twice, or a revoked session that still authenticates.
- The local channel working outside local development.

## Constraints
No new dependency (standard library only: `crypto/pbkdf2`, `crypto/rand`, `crypto/sha256`, `crypto/subtle`). Identity tables are platform scope, not tenant scope: they have no `organization_id` and **no row-level security** (a pre-sign-in lookup has no tenant or user context to filter by). Instead the migration gives `backspin_app` only the column privileges it needs, and the secrets columns (`password_hash`, `code_hash`, `token_hash`, `access_hash`) are used only inside `internal/identity`. This is a residual risk, recorded in the handoff and the ADR note: any other code running as `backspin_app` could read them. A separate database role for identity is the alternative; it is a new privilege and is not added without approval.

## Approaches
A. **Own package and own tables, platform scope, stdlib crypto (chosen).** Matches the owner's Q1 answer, no dependency.
B. As A but with a dedicated `backspin_identity` role and RLS. Stronger isolation of secrets; adds a role, a connection pool and an operations change. Deferred: raise it at review.
C. Wait for MFA and roles before starting. Rejected: nothing else can proceed without users and sessions, and this core is independent of both.

## Facts found
- No `users` table exists; `bookings.user_id` has no foreign key (migration 0009 says it waits for identity). `app.user_id` is defined in migration 0001 but nothing sets it.
- `crypto/pbkdf2` is in Go 1.27's standard library; `golang.org/x/crypto` is only an indirect dependency and stays so.
- Roles: `backspin_app`, `backspin_worker`. Existing audit events (slice 6) are tenant-scoped; identity events have no organization, so a separate `security_events` table is added (C3, no personal data beyond the user ID and a coarse source), unless the audit table turns out to accept a null organization (the builder checks first and records the choice).

## Tests (written first; named negative control for each security property)
Registration: Start twice for one identifier gives identical responses and one live challenge's worth of effect; a taken identifier gets a notice, not a code; wrong code increments attempts and locks at the threshold; expired code refused; 20 concurrent completions of one identifier give exactly one user; email normalisation (case, whitespace) and phone normalisation to E.164 (`0812345678` to `+66812345678`; other numbers must already be E.164) map equivalent spellings to one identity; a user always has a verified identifier. Sign-in: unknown, wrong password and unverified account return the same error; throttling after the threshold, per identifier and per source, with a security event, and a database-only counter (Redis absent); hash upgrade on sign-in. Sessions: authenticate valid, expired and revoked credentials; refresh rotates; reuse of an old credential revokes the family and the new credential stops working; 20 concurrent refreshes of one credential give one success and a revoked family; `RevokeAllSessions`. Secrets: a test greps every error string, security event row and captured log line of a full registration, sign-in and refresh run for the password, code and credentials. Channel: `NewLocalSink` refuses a non-local environment. Negative controls: dropping the unique index (concurrency test fails), skipping the family revocation (reuse test fails), different errors for unknown identifier (enumeration test fails), counting attempts in memory only (restart test fails).

## Left to the builder
Column names and sizes, code length and expiry defaults (configuration), the security event kinds, the exact password policy (minimum length default 10, configurable), whether source throttling keys on an IP string supplied by the caller (yes: the caller supplies a coarse source label, this slice does not read headers).

## Open points for the handoff
Residual risk of platform-scope secrets without RLS; no MFA; the `bookings.user_id` foreign key; PBKDF2 versus argon2 upgrade path; real channel providers; the DR-29 numbers; no independent review.
