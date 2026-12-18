# Phase 1 slice 57 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice57-accept-invitation`, cut from `main` at `ec0388d` (slice 56 merged). Its pull request targets `main`. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-57-waiver-extension.md` (Extension 57). Design and plan under `docs/superpowers/`.

## What was built
- `backend/migrations/0030_invitee_policies.sql`; `backend/tests/sql/invitee_policies_test.sql`; `invitations_test.sql` updated for the new column grant.
- `backend/internal/membership/invitee.go` (`ListMyInvitations`, `AcceptInvitation`); `invitee_integration_test.go`.
- `backend/internal/platform/httpapi/invitee_routes.go` and its tests; registration in `server.go`.
- Audit action `invitation.accept` with an exerciser in `payment/audit_integration_test.go`.
- Contract: `listMyInvitations`, `acceptInvitation`. The responses name the organization as an object (`organization.id`, `organization.display_name`) because the contract test forbids a field called `organization_id` in responses; the accept operation declares 422 because the contract test requires mutating operations to declare 409 or 422.

## Verified by actual runs
`scripts/check.sh` exit 0 (first run); 778 Go tests passed, 0 failed, 0 skipped with `-race` (765 on main + 13 new); `scripts/db.sh test` exit 0 on this branch. Gate line in `PHASE_1_GATE_STATUS.md`. Controls (each changed the code, watched the intended test fail, restored from a saved copy and checked with `diff`): SQL: verified-email check dropped from the select policy; update `WITH CHECK` widened (both in rolled-back transactions). Go, domain: expiry filter dropped; row lock dropped (2 of 3 runs failed: the unique index hides the race some of the time); wrong role copied; existing-membership fallback removed; `granted_by` set to the invitee; email added to the audit detail. Routes: replay wrapper removed; body allowed; refusal changed to 403.

## Side effect to know
Migration 0030 is applied to the shared test database. `scripts/db.sh test` on `main` fails in the old `invitations_test.sql` (its "no UPDATE for the app role" assertion) until this branch merges.

## What was NOT done
- **Routes were written before their tests** in Task 3 (the domain tests and SQL tests were red first). The route tests were then run against working code, and three controls proved they can fail.
- The explicit addressee condition in the Go queries repeats the policy; no control separates the two, so a control on only one of them would still be caught by the other (defence in depth, not independently proven).
- No decline, cancel, email; no independent review (self-review only); approver name and end date blank.
- **A third policy beyond the approved two** (organizations): see the change record.

## Review focus
Another user cannot read, accept or probe an invitation (same 404 and body); an unverified email never matches; the membership equals the invitation; parallel accepts make one membership; replay; no email in logs or audit; the organizations policy exposes only organizations that invited the caller.
