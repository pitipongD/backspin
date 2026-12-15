# Phase 1 — Gate status (updated 2026-12-02)

**Status:** Snapshot written from the repository and from commands actually run on 2026-12-02 (`scripts/check.sh` exited 0). It replaces the 2026-11-30 snapshot. It is not an approval. Phase 1 items 1, 2 and the item 10 framework were started under the owner's waiver (`CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md`, approver name and end date still to be entered). No product code was added after 2026-11-30; the work since then is documentation, review and tooling (traceability script, draft CI file).

## 1. Entry gates (from `PHASE_1_BACKLOG.md`)
| Gate | Status | Evidence and what is still needed |
|---|---|---|
| P0 requirements reviewed and approved (REQ-001–007, 017, 021, 022, 024) | **Not met** (waived for items 1, 2 and the item 10 framework only) | All 24 requirements are Draft v2 and none is approved. Reviews exist for all 24 (`REQ_REVIEWS/`) and step 1 fixes were applied: header and wording corrections and 176 proposed ACs (T1-AC-221 to 396, marked **[PROPOSED]**), so the total is 396. Contradictions and decision-dependent gaps are untouched. Open points are listed in `P0_DECISIONS_BACKLOG.md` and `P1_P2_DECISIONS_BACKLOG.md` |
| DR-03 / ADR-015 toolchain and CI decided | **Not met** | ADR-015 is In review. Versions in use: Go 1.27.4, Fiber v3.7.0, pgx v5.13.0, Node 26.13.1, React 19.3.1, TypeScript 7.0.2, Vite 8.4.0, PostgreSQL 18, Redis 8 (digest-pinned). CI platform, test tooling and pooler mode are undecided. A draft workflow exists as `infrastructure/ci/github-actions-ci.yml.draft` and is not active |
| DR-04 / ADR-004 identity decided | **Not met** | Blocks item 3 (identity, sessions, MFA, authorization middleware). Nothing identity-related was built |
| Accepted: ADR-007, ADR-013, ADR-014; DR-05, DR-11, DR-12, DR-28 | **Met in the repository, approver names missing** | Seven draft change records exist and need the approver's name (`CHANGE_RECORDS/`). The reviews found open points inside the accepted ADRs: DR-54 (outbox ordering), DR-55 (cross-tenant rows under RLS, late-payment re-claim) |
| Workshop decisions DR-08, 09, 10, 25 (and DR-07) recorded | **Partly met** | Session run in chat on 2026-11-30 with the product owner only (no venue, finance, support or engineering input): DR-08, 09 and 10 decided; DR-25 approach decided with no values; DR-07 per-line rounding decided with mode and remainder owner left to finance. Open blocker for item 8: the policy for staff-entered pay-later, cash and comped bookings (REQ-005 OD-8). The reviews also found that the late-payment path (`expired → confirmed` or a new booking) is not settled (DR-55) |

## 2. What exists and was actually run
`scripts/check.sh` exits 0 (run 2026-12-02). It runs: secret scan (gitleaks); `check-traceability`; migrations (idempotent) and runtime roles; `gofmt`, `go vet`, `go build`, `go test -race` for the API, config, database and outbox packages; frontend typecheck, build and `npm audit` (0 vulnerabilities in production dependencies); SQL tests for row-level security and outbox privileges.
| Area | Built | Verified by |
|---|---|---|
| Local services | PostgreSQL 18 and Redis 8 in Docker, bound to 127.0.0.1 | Both containers healthy |
| Migrations | 0001 roles and tenant-context functions; 0002 `organizations` with RLS; 0003 outbox and inbox | Applied twice (second run skipped), SQL tests |
| API skeleton | `/healthz`, `/readyz` (database check), error envelope, correlation ID, panic containment, graceful shutdown | Unit tests; real run on 2026-11-30: `/readyz` 503 with the database stopped, 200 after restart |
| Tenant access | `WithTenantTx` with parameterised, transaction-local context | Integration tests; negative control (RLS off) fails the tests |
| Outbox and worker | Enqueue, ordered claiming, idempotent consumers, retry and dead status, lease fencing; no handlers | Integration tests with the race detector; ordering guard removed on purpose makes two tests fail |
| Frontend | React/TypeScript/Vite skeleton with Thai resource keys | `npm run build` |
| Slice 1 inventory, pricing, occupancy | Migrations 0004 to 0007; `court`, `pricing`, `occupancy` packages (2026-12-13) | `scripts/check.sh` exit 0; 34 tests; negative control on the exclusion constraint |
| Slice 2 booking, slip payment, ledger | Migrations 0008 to 0010; `ledger`, `booking`, `payment` packages, occupancy consistency check (2026-12-14) | `scripts/check.sh` exit 0; 118 Go tests passed (40 new), 8 SQL test files; negative control on the verification locks |
| Slice 3 cancellation and manual refund | Migrations 0011 and 0012; `cancellation`, `refund` packages, `payment/refund.go` (2026-12-15) | `scripts/check.sh` exit 0; 146 Go tests passed (28 new), 10 SQL test files; negative control on the refund locks (9 of 25 rounds failed without them) |
| Slice 4 reschedule of a confirmed booking | Migration 0013; `booking/reschedule.go`; policy values in the snapshot (2026-12-16) | `scripts/check.sh` exit 0; 168 Go tests passed (22 new), 11 SQL test files; negative control on the booking lock (parallel tests failed without it, 25 of 25 passed with it) |
| Slice 5 check-in, completion and no-show | Migration 0014; `booking/lifecycle.go`; check-in window in the snapshot (2026-12-17) | `scripts/check.sh` exit 0; 187 Go tests passed (19 new), 11 SQL test files; negative control on the booking lock (racing test failed without it, 25 of 25 passed with it) |
| Slice 6 audit events | Migration 0015; `internal/audit`; audit calls in the slice 2 to 5 services (2026-12-18) | `scripts/check.sh` exit 0; 205 Go tests passed (18 new), 12 SQL test files; negative control: removing a call failed the coverage test; ignoring the error did not fail the fail-closed test (aborted transaction), see the handoff |
| Slice 7 observability baseline | Correlation propagation, access log, metrics, `/metrics` internal only (2026-12-19) | `scripts/check.sh` exit 0; 221 Go tests passed (16 new); five negative controls failed as expected and were restored; traces, alerts, backups and restore drills not built, see the handoff |
| Slice 8 OpenAPI contract draft | `contracts/openapi/openapi-v1.json`, `internal/contract` tests (2026-12-20) | `scripts/check.sh` exit 0; 230 Go tests passed (9 new); seven negative controls failed as expected and were restored; no handlers, no generated client, no OpenAPI validator, see the handoff |
| Slice 9 expiry sweeper | Migration 0016; `internal/platform/jobs`; `booking.Sweep`; worker wiring (2026-12-21) | `scripts/check.sh` exit 0; 248 Go tests passed (18 new), 13 SQL test files; six negative controls failed as expected and were restored; real worker run expired a seeded hold; see the handoff |
| Slice 10 availability grid | `internal/availability`; contract operation `getCourtAvailability` (2026-12-22) | `scripts/check.sh` exit 0; 266 Go tests passed (18 new), 13 SQL test files; six negative controls failed as expected and were restored; the consistency test books every slot of three days against `booking.Create`; see the handoff |
| Slice 11 late-slip re-claim | migration `0017_reclaim_guard`; `occupancy.Reclaim`, `booking.Reclaim`, `payment.VerifySlip` outcome `confirmed_late`; sweeper lock order (2026-12-23) | `scripts/check.sh` exit 0; 282 Go tests passed (16 new), 14 SQL test files; eight negative controls failed as expected and were restored; the sweeper-versus-verification race reproduced a deadlock before the fix and passed after; see the handoff |
| Slice 12 daily venue report | `internal/report`; contract operation `getVenueDailyReport` (2026-12-24) | `scripts/check.sh` exit 0; 297 Go tests passed (15 new), 14 SQL test files (no migration); five negative controls failed as expected and were restored; money figures checked against sums taken straight from the ledger; see the handoff |
| Slice 13 hold lock order | `occupancy.clearExpiredHolds` used by `CreateHold` and `ApplyBlackout` (2026-12-24) | `scripts/check.sh` exit 0; 302 Go tests passed (5 new), 14 SQL test files (no migration); the race test deadlocked three runs of three before the change and passed after; two negative controls failed as expected and were restored; see the handoff |
| Slice 14 identity core | migration 0018; `internal/identity` (2026-12-24) | `scripts/check.sh` exit 0; 330 Go tests passed in one race run (28 new) and 329 passed with 1 failure in another (the slice 13 race test, an insert-versus-update deadlock that remains; see the handoff), 15 SQL test files (1 new); negative controls failed as expected and were restored |
| Slice 15 organization memberships | migration 0019; `internal/membership` (2026-12-24) | `scripts/check.sh` exit 0; 347 Go tests passed (17 new), 16 SQL test files (1 new); negative controls failed as expected and were restored; RLS policy variants checked on a scratch table; no independent review; see the handoff |
| Slice 16 court lock for late re-claim | `booking.Reclaim`; ADR-014 note (2026-12-24) | see `PHASE_1_SLICE_16_HANDOFF.md` for the verified counts; no independent review |
| Slice 17 HTTP authentication and authorization | `internal/platform/httpapi` (2026-12-24) | `scripts/check.sh` exit 0; 370 Go tests passed (22 new), 0 failed, 0 skipped; negative controls failed as expected; no independent review, no real-client or proxy test; see the handoff |
| Slice 18 staff routes | `internal/platform/httpapi`, OpenAPI contract (2026-12-24) | `scripts/check.sh` exit 0; 390 Go tests passed (20 new), 0 failed, 0 skipped; negative controls failed as expected; no independent review, no real-client test; see the handoff |
| Slice 19 player read access | migration 0020 (customer role); `database.WithCustomerTx`; `internal/platform/httpapi` player routes, OpenAPI contract (2026-12-25) | `scripts/check.sh` exit 0; 406 Go tests passed (16 new), 0 failed, 0 skipped; 17 SQL test files (1 new); negative controls failed as expected; no independent review | 
| Slice 20 player writes | migration 0021; `internal/player`; `database.WithActorTx`; `internal/platform/httpapi` write routes, OpenAPI contract (2026-12-26) | `scripts/check.sh` exit 0; 438 Go tests passed (32 new), 0 failed, 0 skipped; 18 SQL test files (1 new); negative controls failed as expected; no independent review | 
| Slice 21 player cancel | migration 0022; `player.Cancel`; cancel route; OpenAPI contract (2026-12-27) | `scripts/check.sh` exit 0; 455 Go tests passed (17 new), 0 failed, 0 skipped; 18 SQL test files; negative controls failed as expected except two noted in the handoff; no independent review | 
| Slice 22 refund routes | `RefundResolver`; refund decision routes and venue list; OpenAPI contract (2026-12-28) | `scripts/check.sh` exit 0; 469 Go tests passed (14 new), 0 failed, 0 skipped; 18 SQL test files (no migration); negative controls failed as expected (three needed stronger tests first); no independent review | 
| Slice 23 staff cancel and reschedule | venue cancel on the shared cancel route; reschedule route; shared start rule; contract (2026-12-29) | `scripts/check.sh` exit 0; 481 Go tests passed (12 new), 0 failed, 0 skipped; 18 SQL test files (no migration); negative controls failed as expected (two first passed or did not build and were redone); no independent review | 
| Slice 24 error contract alignment | `domain_errors.go` table; statuses and codes follow `x-domain-errors`; two-way contract test (2026-12-30) | `scripts/check.sh` exit 0; 489 Go tests passed (8 new), 0 failed, 0 skipped; 18 SQL test files (no migration); negative controls failed as expected (two needed a direct test first); no independent review | 
| Slice 25 pricing errors and date checks | pricing rows in the error table; date rows; contract change for two date errors (2026-12-31) | `scripts/check.sh` exit 0; 494 Go tests passed (5 new), 0 failed, 0 skipped; 18 SQL test files (no migration); the 500 reproduced before the fix; negative controls failed as expected; no independent review | 
| Slice 26 review package | `PHASE_1_REVIEW_PACKAGE.md` (2026-12-31) | `scripts/check.sh` exit 0; 494 Go tests passed, 0 failed, 0 skipped (unchanged, no code); 18 SQL test files; every path and test name in the package checked to exist; five cited tests run; no independent review has happened | 
| Slice 29 blackout routes | migration 0023; `occupancy.LiftBlackout`; blackout routes; OpenAPI contract (2026-12-31) | `scripts/check.sh` exit 0; 509 Go tests passed (15 new), 0 failed, 0 skipped; 19 SQL test files (1 new); negative controls failed as expected (the migration controls by hand on the local database; several redone after a first pass or a build error); no independent review; migration applied to the local database only |
| Slice 31 cancel bookings in a blackout | `occupancy.CoverBlackout`; `payment.CloseCourtCancellingBookings`; blackout route flag and contract (2026-12-31) | `scripts/check.sh` exit 0; 527 Go tests passed (18 new), 0 failed, 0 skipped; 19 SQL test files (no migration); negative controls recorded in the handoff (one not pinned); stacked on slice 29; no independent review; DR-17 compensation and notice open |
| Traceability | `scripts/check-traceability`: AC IDs defined once, no dangling references, 24 requirements, all Draft | Run by `check.sh`, passes |

## 3. Phase 1 exit criteria (from `PHASE_1_BACKLOG.md`)
| Criterion | Status |
|---|---|
| Concurrency test shows no overlapping blocking occupancy under parallel hold attempts | **Not started** (needs `court_occupancy`, item 7; DR-53 asks whether `completed` keeps its occupancy row) |
| Cross-tenant access tests fail closed for every tenant-owned resource | **Partial**: only `organizations` exists and is tested at both the SQL and Go level |
| Duplicate and replayed webhooks do not double-confirm or double-ledger | **Not started** (item 9) |
| Audit entries exist for privileged and financial actions | **Not started** (item 4; the retention versus append-only question blocks parts of it, see `P0_DECISIONS_BACKLOG.md` 1.4) |
| Tests tagged with T1-AC IDs; results reported from actual runs | **Not met**: results are from actual runs and the traceability check exists, but no test carries an AC tag yet |

## 4. Traceability of the requirements
- 396 ACs are defined. 361 appear in a §2 business-rule row of `TRACEABILITY_MATRIX.md` and 35 are recorded as REQ-only (no business rule covers them). The mapping of the 104 ACs from the P1/P2 rewrites and of the proposed ACs 221 to 396 is a proposal made in the requirement reviews; it stays unconfirmed until the requirements are approved.
- Test status for every requirement is "Not started".

## 5. Not covered by any check yet
Frontend lint and unit tests; Go vulnerability scan; SAST; an active CI platform file; load or performance tests; accessibility checks; any test of the 396 acceptance criteria. Secret scanning of the working tree and staged changes is covered (gitleaks, pre-commit hook, `scripts/check.sh`). The repository is on a local `main` branch with a repo-local author identity; there is no remote, no review trail and no CI.

## 6. Risks created by starting under the waiver
- Requirements and decisions are unapproved, so tables and code may be reworked. The scaffold is small: three migrations and four Go packages.
- `organizations` has no INSERT path and no identity link, so tenant creation and `app.org_ids` derivation are unspecified until DR-04 is decided. **Update 2026-12-24 (slices 14 and 15):** DR-04 is decided in part and `membership.TenantContextFor` derives `app.org_ids` from memberships; `organizations` still has no INSERT path, so the first owner is inserted by an operator.
- The outbox ordering approach, the treatment of `dead` events and the provisional tuning values are proposals (DR-54).
- The reviews found points that touch tables and states Phase 1 will create: occupancy semantics (DR-53), the late-payment re-claim step (DR-55), the booking `disputed` state, event names (REQ-017 catalogue) and the retention versus append-only question. Deciding them after the code exists means rework.
- The Go module path `backspin/backend` is a placeholder. Local `.env` holds random synthetic passwords and is ignored by git (`git check-ignore` confirms); it must never be committed.
- ADR-015 versions differ from the first proposal (Go 1.27.4 instead of 1.26.x).

## 7. Recommended order from here
1. Owner: enter approver names on the seven change records and the waiver (with an end date), and accept or amend ADR-015.
2. Security and Engineering: decide DR-04 (identity) and DR-29 so item 3 can start; start the long-lead items (DR-13, 14, 15, 21, 23, 51).
3. Product with venue and finance evidence: DR-25 values, the DR-07 mode and remainder owner, the DR-10 staff-entered booking policy and DR-16 thresholds (items 6 to 9 depend on them); hold the DR-17 session.
4. Architecture: DR-53 and DR-55 before items 7 to 9, and DR-24 (audit mechanics) before item 4 goes beyond the first slice.
5. Review and approve the P0 requirements against the review files, and tag tests with AC IDs.
6. Engineering: decide DR-52 (test tooling, CI platform), activate lint, vulnerability scan and a CI file.
7. Only then resume items 3 onward (identity, venue/court, hours and pricing, occupancy and booking, payments with the mock adapter).

The detailed decision lists are `P0_DECISIONS_BACKLOG.md` and `P1_P2_DECISIONS_BACKLOG.md`.
