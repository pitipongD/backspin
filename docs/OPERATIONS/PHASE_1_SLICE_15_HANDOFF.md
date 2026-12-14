# Phase 1 slice 15 (Troops): handoff note for review

**Status:** Draft, written 2026-12-24 on branch `phase1-slice15-org-memberships`, cut from the tip of `phase1-slice14-identity-core` (pull requests 10 to 15 are open; merge them first). Built under `CHANGE_RECORDS/2026-12-24-phase-1-slice-15-waiver-extension.md` (extension 16). Design: `docs/superpowers/specs/2026-12-24-phase1-slice15-org-memberships-design.md`; plan: `docs/superpowers/plans/2026-12-24-phase1-slice15-org-memberships.md`.

**What this is not:** an API, platform roles, MFA or a reviewed authorization system. Privilege-sensitive code with no independent review.

## What was built
| Area | Files |
|---|---|
| Table `memberships` (owner, manager, staff; venue and functions; status, expiry, revocation), RLS with an own-rows rule, column grants, no DELETE | `backend/migrations/0019_memberships.sql` |
| Roles, errors, the ten-name function catalogue | `backend/internal/membership/membership.go` |
| `GrantMembership`, `RevokeMembership` (authority, self-grant, last owner, audit in the same transaction) | `backend/internal/membership/grant.go` |
| `Can`, `ActiveOrganizations`, `TenantContextFor` | `backend/internal/membership/authorize.go` |
| Audit actions `membership.grant`, `membership.revoke` in `audit.Covered`, with exercisers in the coverage test | `backend/internal/audit/actions.go`, `backend/internal/payment/audit_integration_test.go` |
| Tests: 17 Go test functions in the package (one table test with 19 cases) and `tests/sql/rls_memberships_test.sql`; test cleanup includes `memberships` | `internal/membership/*_test.go`, `backend/tests/sql/rls_memberships_test.sql`, `internal/platform/testdb/testdb.go` |

## Verified by actual runs (2026-12-24)
- `bash scripts/check.sh` exit 0 ("all local checks passed").
- `go test -race -p 1 -count=1 -v ./...` exit 0: **347 passed, 0 failed, 0 skipped** (baseline 330; 17 new); 16 SQL test files (one new). The membership package also passed `-race -count=5`. The slice 13 race test did not fail in this run; it is still known to be flaky (see the slice 14 handoff).
- Tests for grants and revocation, `Can` and the context bridge were written first and seen failing (build failure) before the code. The SQL test failed once on a wrong expectation of mine (the user context was still set) and was corrected.
- Negative controls, each failed the intended tests and was restored: manager allowed to grant manager; venue check removed; last-owner guard removed; owner-row lock removed (the concurrent test uses an outside lock held until both requests wait, then releases them together); self-grant allowed; expiry ignored (in authority and in `Can`); user status ignored; revoked rows counted (in `Can` and in `ActiveOrganizations`); manager authorized on any venue. For the policies, variants were created on a scratch table in a rolled-back transaction: an organization condition removed (a foreign context then saw 2 rows) and the own-rows rule removed (a user context then saw 0), both contradicting the SQL test's expectations of 3 and 2.

## Not built, not verified
- HTTP; MFA enforcement (T1-AC-076); platform roles, two-person approval, elevation; invitations; creating organizations and the first owner (no runtime path: tests insert it with the owner connection); a worker job or an audit event when a membership expires (expiry already denies on the next call); a security audit of **denied** attempts, so T1-AC-003 is only partly met; migrating existing services to call `Can`.
- Behaviour under several processes; the audit atomicity test proves rollback when the audit write fails at the database level, but swallowing the audit error in Go did not make it fail, because a failed statement aborts the transaction anyway.
- No fresh-context review. A reviewer should read `grant.go` (authority rules and the owner lock) and the policies in `0019_memberships.sql` first.

## Rulings made while building
1. `Can` also checks that the venue belongs to the organization with an explicit query; removing it did not fail any test because RLS already hides foreign venues. It is kept as defence in depth, untested on its own.
2. A cross-tenant revoke is `ErrNotFound` (the row is invisible); a refused grant by an actor with no authority in the organization is `ErrForbidden`. Both reveal nothing about other tenants.
3. Grant errors from the database (unknown user, foreign venue, duplicate active grant) map to `ErrInvalid`; a duplicate is therefore reported as invalid, not as a conflict.
4. Revoking an owner locks the organization's active owner rows (id order) before counting; other revokes lock the target row. Expired owners do not count as active.
5. Organization-wide functions (empty venue) are available to owners only.
6. `testdb` removes `memberships` before `users` (foreign key), so the order of its cleanup changed.
7. The `membership` exercisers live in the payment package's audit coverage test because that is where the coverage walk is.

## Decisions that can force rework
The function catalogue (still `[PROPOSED]`); whether a manager may revoke other managers; whether `ErrInvalid` for a duplicate grant should be a distinct error; DR-16 elevation and platform roles; the first-owner path with organization creation.
