# Phase 1 slice 56 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice56-staff-invitations`, cut from `main` at `5e8840b`. Its pull request targets `main`. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-56-waiver-extension.md` (Extension 56). Design and plan under `docs/superpowers/`.

## What was built
- `backend/migrations/0029_invitations.sql` and `backend/tests/sql/invitations_test.sql`; `invitations` added to the `deny_all` list of `rls_customer_actor_test.sql` and to the denied list of `rls_customer_test.sql` (found only by the full `check.sh`; the first run failed there).
- `backend/internal/membership/invitation.go` (`CreateInvitation`, `ListInvitations`, the three provisional constants, `ErrTooManyInvitations`); `readScope` factored out of `ListMembers` in `members.go` (same behaviour, now shared).
- `backend/internal/platform/httpapi/invitation_routes.go`; registration in `server.go`; domain error row in `domain_errors.go`; audit action `invitation.create`.
- Contract: `createInvitation`, `listInvitations`, `x-domain-errors` entry.
- Test cleanup (`testdb.go`) removes `invitations` rows; an `invitation.create` exerciser in `payment/audit_integration_test.go` (control: wrong action name made the coverage test fail with "emitted 0 events").

## Verified by actual runs
`scripts/check.sh` exit 0 (third run); 765 Go tests passed, 0 failed, 0 skipped with `-race` (744 on main + 21 new); `scripts/db.sh test` exit 0. The first two `check.sh` runs failed, on the audit coverage exerciser and on the customer-role classification; both fixed. Gate line in `PHASE_1_GATE_STATUS.md`. Controls (each changed the code, watched the intended test fail, restored from a saved copy and checked with `diff`): venue check dropped (manager invites on another venue); advisory lock dropped (both parallel tests fail, three of three runs); expiry filter dropped from the cap count; `staff.manage` hand-on allowed; held-functions check dropped; replay wrapper removed (the walk test and the replay test fail); database side: customer-actor policy dropped (`rls_customer_actor_test` fails) and `UPDATE` granted (`invitations_test` fails), both in rolled-back transactions.

## What was NOT done
- No accept, cancel or email; the invitation gives its invitee nothing yet.
- No control for "the email is never logged": the test scans the captured log, but I did not find a way to inject a log line from a route without changing the harness, so that test's sensitivity is not proven.
- No independent review (self-review only).
- Approver name and end date in the change record are blank.

## Review focus
Uniform answer with and without an account; a non-owner cannot exceed their reach (venue, role, functions, `staff.manage`); expiry ignored in duplicate check, cap and list; parallel identical invites make one row and parallel at the cap never exceed it; the email is absent from logs, audit rows and replay bodies other than the caller's own; actor-mode deny; no `UPDATE` or `DELETE` grant.

## Side effect to know
Migration 0029 is applied to the shared test database, so `db.sh test` on `main` fails with "table invitations has row-level security but no actor-mode classification" until this branch merges.
