# Phase 1 slice 25: pricing errors and date checks Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A hold or reschedule onto an unpriced interval answers with the contract's pricing error instead of a 500, and the two date checks and the contract agree.

**Architecture:** Add rows to the slice 24 table `domainErrors` (pricing errors, and the two date errors with 422 `VALIDATION_FAILED`); `serviceFailure` already serves rows; the date routes keep their own field error. The two-way test keeps table and contract equal. No migration.

**Tech Stack:** Go 1.27.4, Fiber v3; stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice25-pricing-errors-and-date-checks-design.md` (approved 2026-12-31: pricing rows as in the contract, price overlap stays 500, date checks stay 422 with the contract's two entries changed to 422 `VALIDATION_FAILED`, first reproduce the 500).

## Global Constraints

- No new dependency, DB role, toolchain change, architecture change, service or migration (if a test shows one is needed, stop and ask).
- Tests first and watched red; controls restored from backup copies, never `git checkout`; never claim a result without a run.
- Envelope unchanged: `{error: {code, message, field_errors, correlation_id}}`; message stays the generic text of the status; no price, rule id or amount in any error body.
- Run Go tests with `-p 1`; env from `source /private/tmp/claude-501/s/903802699700/scratchpad/env.sh`; Docker CLI on PATH for `scripts/check.sh`; macOS `sed -i ''`.
- Docs: change record Extension 26 (approver name and end date blank; name the contract change), pointer in the waiver file, backlog row, gate row, CHANGELOG, handoff `PHASE_1_SLICE_25_HANDOFF.md`.

## Review Focus

1. A court open longer than its prices cover: hold and reschedule onto the uncovered hour answer 422 `NO_PRICE_FOR_INTERVAL` and leave nothing behind (no hold row, booking unchanged, no occupancy change).
2. A price overlap is still a 500 with the generic body and no rule ids in it.
3. The grid still shows `no_price` for the same slot (unchanged).
4. The date checks answer as before (422, one field error `date`); the contract and the table say 422 `VALIDATION_FAILED` for both.
5. The two-way test fails when only the table or only the contract changes for the new rows.

---

### Task 1: Reproduce the 500, then map the pricing errors

**Files:**
- Modify: `backend/internal/platform/httpapi/domain_errors.go`, `backend/internal/testfixture/fixture.go` (a helper for a venue whose prices cover less than its open hours; place it next to `AddCourt`)
- Test: `backend/internal/platform/httpapi/pricing_errors_integration_test.go`

**Interfaces:**
- Consumes: `domainErrors`, `domainFor`, `serviceFailure` from slice 24; `pricing.ErrNoRule`, `pricing.ErrCurrencyMismatch`, `pricing.ErrInvalidInterval`, `pricing.ErrOverlap`; `pricing.Publish`.
- Produces: rows `pricing.ErrNoRule` 422 `NO_PRICE_FOR_INTERVAL`, `pricing.ErrCurrencyMismatch` 422 `PRICE_CURRENCY_MISMATCH`, `pricing.ErrInvalidInterval` 400 `INVALID_INTERVAL`; `testfixture.NewPartiallyPriced(t, env, org, pol) Fixture` (open 06:00 to 22:00, one rule 06:00 to 18:00).

- [ ] **Step 1: Write the failing test** `TestPricingErrors_HoldOnAnUnpricedHourIs422` first against the unchanged code and run it: **Expected: it fails with a 500** (that is the reproduction; if it passes, stop, report that the 500 does not exist and drop Task 1's mapping, per the approved rule). Then add: `TestPricingErrors_RescheduleOntoAnUnpricedHourIs422AndChangesNothing` (confirmed booking, move to 18:00 to 19:00 on a second court of the partially priced venue; booking, history and occupancy unchanged); `TestPricingErrors_TheGridStillShowsNoPrice` (same hour, reason `no_price`); `TestPricingErrors_OverlapStaysA500WithAGenericBody` (two rules of equal specificity over one hour published through the owner connection; hold answers 500; body is the generic `INTERNAL_ERROR` text and contains no rule id); direct `serviceFailure` cases for `ErrCurrencyMismatch` (422 `PRICE_CURRENCY_MISMATCH`) and `ErrInvalidInterval` (400 `INVALID_INTERVAL`), as in `TestDomainErrors_ServiceFailureBranches`.
- [ ] **Step 2: Run, expect failures.** `go test -p 1 ./internal/platform/httpapi -run PricingErrors`. Expected: the unpriced hold and reschedule fail with 500 (record the output in the ledger).
- [ ] **Step 3: Implement** the three rows and the fixture helper. Overlap gets no row.
- [ ] **Step 4: Run the package.** `go test -race -p 1 ./internal/platform/httpapi -count=1`. Expected: ok, except the two-way test, which fails until Task 2 changes the contract list (it must name the three new rows as the failing reason).
- [ ] **Step 5: Negative controls (each fails a named test, then restore):** the `ErrNoRule` row removed; `ErrNoRule` mapped to 409; `ErrInvalidInterval` mapped to 422; an overlap row added.

### Task 2: Date rows, contract, docs and gate

**Files:**
- Modify: `backend/internal/platform/httpapi/domain_errors.go` (rows `availability.ErrInvalidDate` and `report.ErrInvalidDate`, 422 `VALIDATION_FAILED`; they document the routes' own mapping and are not used by `serviceFailure`), `contracts/openapi/openapi-v1.json` (`x-domain-errors` entries for the two date errors: 422 `VALIDATION_FAILED`), `backend/internal/platform/httpapi/domain_errors_contract_test.go` (remove the five entries that become rows from `notServedByTheTable`: the two date errors and the three pricing errors)
- Test: `backend/internal/platform/httpapi/domain_errors_contract_test.go`, existing date tests
- Docs: change record `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-25-waiver-extension.md` and pointer in `2026-11-30-phase-1-entry-gates-waiver.md`, `PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `CHANGELOG.md`, `PHASE_1_SLICE_25_HANDOFF.md`

**Interfaces:**
- Consumes: Task 1 rows; `TestDomainErrors_TableEqualsContract`.
- Produces: the two-way test passes with the new rows; a test `TestDateChecks_AnswerWithTheTablesStatusAndCode` that calls the availability and report routes with a bad `date` and compares status and code with the table rows for `availability.ErrInvalidDate` and `report.ErrInvalidDate` (so the routes cannot drift from the table).

- [ ] **Step 1: Write the failing test** `TestDateChecks_AnswerWithTheTablesStatusAndCode` and shrink `notServedByTheTable`; run `go test -p 1 ./internal/platform/httpapi -run 'DateChecks|TableEqualsContract'`. Expected: FAIL (rows and contract entries missing).
- [ ] **Step 2: Add the rows and change the contract entries**; expected: ok. Verify the grid and report route tests still pass unchanged (`-run 'Availability|Report|Grid'`).
- [ ] **Step 3: Controls:** a date row with 400; the contract entry changed alone; the route answering 400 for the report date. Each must fail a named test; restore from backups.
- [ ] **Step 4: Documents** with the real numbers from the runs; rulings to record: the 500 reproduced (or not) with the recorded output; overlap stays a 500 and why; the date checks stay 422 and the contract changed (the one exception to "the contract is the authority"); the date rows are documentation, served by the routes themselves.
- [ ] **Step 5: Full gate.** `bash scripts/check.sh` expects exit 0; `go test -race -p 1 -count=1 -v ./...` expects 0 failed, 0 skipped (baseline 489 top-level passed); SQL files 18; `go test -race -p 1 ./internal/platform/httpapi ./internal/contract -count=5` ok. Self-review (no subagent unless asked), state it in the handoff, then wrap up and wait for "commit สไลซ์ 25".

## Self-review

- Spec coverage: goals 1 and 3 in Task 1; goal 2 in Task 1 (overlap test, no row); goal 4 in Task 2; anti-goals are Review Focus 1 to 3; the owner's three answers map to Task 1 (reproduce first, rows, overlap 500) and Task 2 (date decision).
- Types: `domainErrors`, `testfixture.NewPartiallyPriced`, the test names and the row names are used identically in both tasks.
- Proportion: signatures, tables and test names only.
