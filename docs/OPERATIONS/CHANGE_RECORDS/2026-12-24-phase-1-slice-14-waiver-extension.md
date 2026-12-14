# Change record: Extend the Phase 1 entry-gate waiver to slice 14 (identity core)

- **Date:** 2026-12-24
- **Decision or change ID:** DR-04 answers (`2026-12-24-dr-04-identity-decision.md`); REQ-001 T1-AC-001, 005, 075, 077, 078, 079, 080 at service level; extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 1 to 13 extension records; design `docs/superpowers/specs/2026-12-24-phase1-slice14-identity-core-design.md`; plan `docs/superpowers/plans/2026-12-24-phase1-slice14-identity-core.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-24: answered the DR-04 questions, chose PBKDF2 from the standard library, approved the written design and chose inline execution of the plan. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
Adds `internal/identity` and migration `0018_identity.sql`: users with email and phone, registration with a verification code, password sign-in, opaque sessions with rotating refresh credentials and reuse detection, database-backed throttling, security events, and a local-only verification channel. Waives the unmet entry gates only for this scope.

Not waived and not started: HTTP endpoints and cookies, MFA and step-up, memberships, roles, invitations, organization creation, deriving `app.org_ids`, recovery, adding a second identifier later, real SMS or email providers, foreign keys from `bookings.user_id`.

## Why
Every booking carries a `user_id` that points at nothing and nothing sets `app.user_id`. Without identity there is no endpoint, staff role or real customer.

## Impact
One migration (new tables and grants), one Go package, tests, documentation. No new dependency (standard library only), no new database role, no external service. **Residual risk:** identity tables are platform scope and have no row-level security, so other code running as the API role could read hash columns; privileges are limited by column, and a separate identity role is recorded as an option.

## Risks and rollback
Provisional thresholds could be wrong until Security signs off. Rollback: revert the branch; the migration is forward-only, so after it is applied a new migration would drop the tables.

## Follow-up
- Enter approver name and end date here and in the earlier records.
- Security sign-off on DR-29 values; MFA; providers; roles and memberships; HTTP.
- **Extension 15 (2026-12-24):** this record.
