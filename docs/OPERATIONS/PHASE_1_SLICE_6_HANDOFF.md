# Phase 1 slice 6 (Troops): handoff note for review

**Status:** Draft, written 2026-12-18 on branch `phase1-slice6-audit-events`. Built under `CHANGE_RECORDS/2026-12-18-phase-1-slice-6-waiver-extension.md`; no requirement is approved and nothing here is a decision (REQ-021 is a draft and its action list is `[PROPOSED]`). Plan: `docs/superpowers/plans/2026-12-18-phase1-slice6-audit-events.md`. Nothing is committed yet.

**The recorded actor proves nothing.** Identity (DR-04) is not built; every event stores the unchecked identifier the service was given. The Phase 1 exit criterion "Audit entries exist for privileged and financial actions" is met only in the sense that the actions built so far write events; it is not met for actions, roles or surfaces that do not exist yet, nor for failed attempts.

## What was built
| Area | Files | Covers |
|---|---|---|
| Append-only `audit_events`: tenant isolated (RLS), insert and select only for the runtime role, a trigger that refuses UPDATE and DELETE for every role including the owner, shape constraints (reason, correlation id, actor rule, object detail), insertion order (`seq`) and the database clock (`recorded_at`) | `backend/migrations/0015_audit_events.sql`, `backend/tests/sql/rls_audit_events_test.sql` | T1-AC-064, 111, 275, BR-017 |
| `internal/audit`: `Record` (validates, correlation id from the context or generated), `WithCorrelation`, `List` (tenant scoped, filters, limit, and its own `audit.read` event), action names and the `Covered` list | `backend/internal/audit` | T1-AC-116, 274, 275 |
| One event per state-changing call, in the same transaction, for: slip verification and rejection, cancellation, refund request, approval, rejection and completion, reschedule, check-in, completion, no-show, policy and price-rule publication | `payment/payment.go`, `payment/refund.go`, `booking/reschedule.go`, `booking/lifecycle.go`, `cancellation/cancellation.go`, `pricing/pricing.go` | T1-AC-064, 110, 274 |
| Tests: coverage walk over `audit.Covered`, repeats and ten-parallel calls, fail-closed rollback of three actions, no sensitive values, end-to-end trail | `payment/audit_integration_test.go`, `payment/e2e_audit_test.go`, `audit/*_test.go` | |
| Documents | `AUDIT-COVERAGE-DRAFT.md`, the slice 6 change record | |

## Verified by actual runs (2026-12-18)
- `bash scripts/check.sh` exit 0 (see the final run recorded in the session), migrations 0001 to 0015, 12 SQL test files.
- `go test -race -p 1 -v ./...` with the same environment as `check.sh`: 205 top-level tests passed, 0 failed, 0 skipped. New in this slice: 18 (audit 7, payment 11).
- Negative control A: with the audit call removed from `CompleteRefund`, the coverage test (`.../refund.complete`) and four other audit tests failed; restored, all passed.
- **Negative control B did not discriminate, and that is a finding:** with the audit error ignored in `CompleteRefund`, the fail-closed test still passed. The reason is that a failed INSERT aborts the PostgreSQL transaction, so the later commit fails anyway. The fail-closed guarantee for storage failures therefore comes from the aborted transaction, not from callers returning the error. It does not cover errors raised before any SQL runs (an invalid event): there, a caller that ignored the error would commit. No public path can currently produce an invalid event because the callers validate first; `Record`'s error is still returned everywhere.
- Forced audit failure (`CHECK (false)` on the table) rolled back a cancellation with refund, a refund completion and a reschedule completely (booking status, refunds, ledger, occupancy, history).
- The runtime role cannot UPDATE or DELETE audit rows (privileges) and the owner cannot either (trigger); another tenant's rows are neither visible nor insertable.
- Ten parallel approvals and ten parallel completions leave one event each; repeated cancel and complete calls and a repeated verification leave no second event.
- Canary strings (a transfer reference, the slip hash, the slip reference) do not appear anywhere in the stored events of a full flow.

## Not built, not verified
- *Update 2026-12-19: the correlation ID in audit events now also reaches outbox rows and the worker (slice 7, `PHASE_1_SLICE_7_HANDOFF.md`).*
- Not covered: failed attempts and cross-tenant probes (a rolled-back transaction loses its own row), venue and court administration, role and grant changes, support elevation, exports, data-subject requests, consents, retention, legal holds, hash chaining or external storage (OD-4), tenant-visible scope (OD-5, DR-24), platform-wide read, HTTP, notifications.
- Not run: load tests, vulnerability scan beyond `npm audit`, SAST, frontend lint, a log-scanning canary test (T1-AC-115). No fresh-context code review has been done on this slice.
- A database superuser can disable the trigger (the test cleanup does, through `session_replication_role`); protection against that is storage and backup level, as REQ-021 section 7 says.

## Rulings made while building (proposals for the reviewer)
1. `cancellation.Publish` and `pricing.Publish` had no actor. I added an optional `PublishedBy`; when empty the event is a `system` event whose reason says no actor is known. This is a placeholder for identity, not a claim that the system published it. (The plan said "none in this slice".)
2. `audit.List` takes the organization id as a parameter (the plan's signature had none), because the `audit.read` event needs one. A tenant asking for another tenant's organization reads no rows and its own `audit.read` insert is refused by RLS, so the call errors.
3. The read model is named `Entry` (the plan called it `Record`, which is the function).
4. The table has `seq` (insertion order, used for ordering), `occurred_at` (the business time the caller supplies, so tests control it) and `recorded_at` (database clock). A caller can pass a backdated `occurred_at`; `recorded_at` cannot be set by it.
5. Actions without a human reason field store a fixed description: slip verification ("slip verification decided: <outcome>"), refund approval, refund completion, check-in and completion. Giving them a reason field is an open decision.
6. `slip.verify` is written for every outcome that changed state (confirmed, late receipt, first amount mismatch); a repeated mismatch and an already-verified repeat write nothing.
7. One cancellation writes `refund.request` before `booking.cancel` (the refund row is created first); both share the request's correlation ID.
8. Events hold ids, statuses, versions and minor-unit amounts; the transfer reference, slip data and explanation text are not copied.
9. `audit.read` records the filters and the number of rows returned, not the rows; its target is the organization.
10. Migration 0015 was edited once after I had applied it locally (to add `seq` and `recorded_at`). I reverted my own part by hand in the local development database (dropped the table and function, deleted the `schema_migrations` row) and applied the final file; nothing else was touched.
11. `testdb` deletes audit rows during cleanup by switching triggers off for its own transaction with the local superuser; the application roles cannot do this.

## Decisions that can force rework
REQ-021 approval (event fields, covered-action list, which reads are audited), OD-4 (hash chaining or external immutable storage), OD-5 and DR-24 (who sees which events), DR-04 (what an actor is; signatures that need an actor or a reason), whether failed attempts are audited (needs a separate transaction or a different mechanism), DR-21 (retention of audit events).
