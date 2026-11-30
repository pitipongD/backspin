# Phase 1 — Gate status (2026-11-30)

**Status:** Snapshot written from the repository and from commands actually run on 2026-11-30. It is not an approval. Phase 1 items 1, 2 and the item 10 framework were started under the owner's waiver (`CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md`, approver name still to be entered).

## 1. Entry gates (from `PHASE_1_BACKLOG.md`)
| Gate | Status | Evidence and what is still needed |
|---|---|---|
| P0 requirements reviewed and approved (REQ-001–007, 017, 021, 022, 024) | **Not met** (waived for items 1, 2 and the item 10 framework only) | All 24 requirements are Draft v2; none approved. 104 of 220 acceptance criteria are not yet mapped to a business rule (`TRACEABILITY_MATRIX.md` §10) |
| DR-03 / ADR-015 toolchain and CI decided | **Not met** | ADR-015 is In review. Versions in use: Go 1.27.4, Fiber v3.7.0, pgx v5.13.0, Node 26.13.1, React 19.3.1, TypeScript 7.0.2, Vite 8.4.0, PostgreSQL 18, Redis 8 (digest-pinned). CI platform, test tooling and pooler mode are undecided |
| DR-04 / ADR-004 identity decided | **Not met** | Blocks item 3 (identity, sessions, MFA, authorization middleware). Nothing identity-related was built |
| Accepted: ADR-007, ADR-013, ADR-014; DR-05, DR-11, DR-12, DR-28 | **Met in the repository, approver names missing** | Seven draft change records exist and need the approver's name (`CHANGE_RECORDS/`) |
| Workshop decisions DR-08, 09, 10, 25 (and DR-07) recorded | **Partly met** | Session run in chat on 2026-11-30 with the product owner only (no venue, finance, support or engineering input): DR-08, 09 and 10 decided; DR-25 approach decided with no values; DR-07 per-line rounding decided with mode and remainder owner left to finance. New blocker for item 8: the policy for staff-entered pay-later, cash and comped bookings (REQ-005 OD-8) |

## 2. What exists and was actually run
`scripts/check.sh` exits 0. It runs: migrations (idempotent) and runtime roles; `gofmt`, `go vet`, `go build`, `go test -race` for the API, config, database and outbox packages; frontend typecheck, build and `npm audit` (0 vulnerabilities in production dependencies); SQL tests for row-level security and outbox privileges.
| Area | Built | Verified by |
|---|---|---|
| Local services | PostgreSQL 18 and Redis 8 in Docker, bound to 127.0.0.1 | Both containers healthy |
| Migrations | 0001 roles and tenant-context functions; 0002 `organizations` with RLS; 0003 outbox and inbox | Applied twice (second run skipped), SQL tests |
| API skeleton | `/healthz`, `/readyz` (database check), error envelope, correlation ID, panic containment, graceful shutdown | Unit tests; real run: `/readyz` 503 with the database stopped, 200 after restart |
| Tenant access | `WithTenantTx` with parameterised, transaction-local context | Six integration tests; negative control (RLS off) fails the tests |
| Outbox and worker | Enqueue, ordered claiming, idempotent consumers, retry and dead status, lease fencing; no handlers | Thirteen integration tests with the race detector; ordering guard removed on purpose makes two tests fail |
| Frontend | React/TypeScript/Vite skeleton with Thai resource keys | `npm run build` |

## 3. Phase 1 exit criteria (from `PHASE_1_BACKLOG.md`)
| Criterion | Status |
|---|---|
| Concurrency test shows no overlapping blocking occupancy under parallel hold attempts | **Not started** (needs `court_occupancy`, item 7) |
| Cross-tenant access tests fail closed for every tenant-owned resource | **Partial**: only `organizations` exists and is tested at both the SQL and Go level |
| Duplicate and replayed webhooks do not double-confirm or double-ledger | **Not started** (items 9) |
| Audit entries exist for privileged and financial actions | **Not started** (item 4) |
| Tests tagged with T1-AC IDs; results reported from actual runs | **Not met**: results are from actual runs, but no test carries an AC tag yet and `scripts/check-traceability` does not exist |

## 4. Not covered by any check yet
Secret scanning of the working tree and staged changes is now covered (gitleaks v8.30.1, pre-commit hook, `scripts/check.sh`); the history scan found nothing in the first commit.

Frontend lint and unit tests; Go vulnerability scan; SAST; a CI platform file; load or performance tests; accessibility checks; any test of the 220 acceptance criteria. The first commit (`43cc12f`, 118 files) was made on 2026-11-30 on a local `main` branch with a repo-local author identity; there is no remote, no review trail and no CI.

## 5. Risks created by starting under the waiver
- Requirements and decisions are unapproved, so tables and code may be reworked. The scaffold is small: three migrations and four Go packages.
- `organizations` has no INSERT path and no identity link, so tenant creation and `app.org_ids` derivation are unspecified until DR-04 is decided.
- The outbox ordering approach, the treatment of `dead` events and the provisional tuning values are proposals (DR-54).
- The Go module path `tennisone/backend` is a placeholder. Local `.env` holds random synthetic passwords and is ignored by git (`git check-ignore` confirms); it must never be committed.
- ADR-015 versions differ from the first proposal (Go 1.27.4 instead of 1.26.x).

## 6. Recommended order from here
1. Owner: enter approver names on the seven change records and the waiver, and accept or amend ADR-015.
2. Owner: collect venue and finance evidence for the DR-25 values, DR-07 mode and remainder owner, and the DR-10 staff-entered booking policy (items 6 to 9 depend on them); hold the DR-17 session.
3. Owner and Security: decide DR-04 (identity) so item 3 can start; start the long-lead items (DR-13, 14, 15, 21, 23, 51).
4. Review and approve the P0 requirements, map the 104 unmapped acceptance criteria, and tag tests with AC IDs.
5. Engineering: decide DR-52 (test tooling, CI platform), initialise git, add lint, secret scan, vulnerability scan and a CI file.
6. Only then resume items 3 onward (identity, venue/court, hours and pricing, occupancy and booking, payments with the mock adapter).
