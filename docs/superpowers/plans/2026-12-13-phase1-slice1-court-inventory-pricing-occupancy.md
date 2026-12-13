# Phase 1 Slice 1 (Troops): Court Inventory, Price Rules, Occupancy and Holds — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Deliver Phase 1 items 5 (data and service level), 6 and 7 for the Troops Sukumwit pilot: venue/court inventory with hours, versioned price rules, and atomic court holds under a database exclusion constraint, all tenant-isolated.

**Architecture:** Forward-only SQL migrations 0004 to 0006 under `backend/migrations/` with RLS on every tenant table (ADR-013); Go packages `internal/court`, `internal/pricing`, `internal/occupancy` that run inside `database.WithTenantTx`; no HTTP endpoints (identity DR-04 is open). Troops values are rows in a venue policy table, never constants (DR-25). Occupancy follows ADR-014 exactly.

**Tech Stack:** Go 1.27.4, pgx v5.13.0 (existing), PostgreSQL 18 with `btree_gist` (already enabled in 0001). **No new dependencies.**

**Spec:** `docs/ADR/ADR-0014-COURT-OCCUPANCY-CONCURRENCY.md`, `docs/BUSINESS_RULES.md` (BR-002/003/005), `T1-REQ-003/005/006`, `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` (TJ-R2, TJ-R6). Read `backend/migrations/0002_organizations.sql` and `backend/internal/platform/database/database.go` first and copy their conventions.

## Global Constraints

- Waiver: slice runs under an extension of `CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` (Task 1). Nothing may depend on DR-04, DR-10 policy, DR-53 or DR-55 decisions.
- Forward-only migrations; local synthetic data only; `.env` is never committed or printed.
- Timestamps UTC `timestamptz`; intervals half-open `[start, end)` (BR-003); venue timezone is an IANA name; local open/close are `time` columns (DATABASE_DESIGN.md §).
- Money is integer minor units plus ISO currency; no floats (BR-005).
- Every tenant table: `organization_id uuid NOT NULL`, `ENABLE` and `FORCE ROW LEVEL SECURITY`, SELECT/INSERT/UPDATE policies `organization_id = ANY (app.current_org_ids())`, composite foreign keys carrying `organization_id`; runtime roles get only the grants they need; no DELETE grant unless stated.
- Court status set: `draft, active, maintenance, suspended, archived`; venue status set (DR-12): `draft, pending_review, approved, published, rejected, suspended, unpublished, archived`.
- A court is bookable only when `active`, its venue is `published`, it has operating hours covering the interval, and a published price rule exists (BR-002).
- Every test that proves an acceptance criterion carries the ID in its name, e.g. `TestHold_T1_AC_015_...`; results must be reported only from actual runs of `scripts/check.sh`.
- Do not add dependencies, change toolchain versions or add external services (CLAUDE.md); commit only when the user asks.

## Review Focus

- Hold request whose interval crosses midnight or a DST-free Thailand day boundary (Asia/Bangkok has no DST) stored and compared in UTC without off-by-one-hour errors.
- Many parallel holds on the same court and adjacent (not overlapping) intervals: all adjacent succeed, exactly one overlapping succeeds.
- Expired hold with the worker not running is overwritten by a new hold and cannot be revived (T1-AC-091).
- Two organizations with identically named venues/courts: no cross-tenant read, insert or hold, including via a forged `court_id`.
- Price rule at exactly 18:00 and rules of equal specificity: boundary follows the stored rule, equal-specificity overlap is rejected at publish.

## Task 1: Change record, scope note and tracking

**Files:**
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-13-phase-1-slice-1-waiver-extension.md` (use `TEMPLATE.md`)
- Modify: `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` (one line pointing to the new record), `docs/OPERATIONS/PHASE_1_BACKLOG.md` progress table, `CHANGELOG.md`

- [ ] **Step 1:** Write the record: waives gates for items 5 (data/service level only), 6 (price rules and pure price calculation; no quote persistence) and 7 (occupancy and holds; no booking state machine, no payment); states approver name and end date as **to be entered**; lists that nothing depends on DR-04/10/53/55 and that `court_occupancy.source_id` has no foreign key until item 8 adds `bookings`.
- [ ] **Step 2:** Update the backlog progress table rows 5, 6, 7 as "In progress under extension" and add the CHANGELOG line.
- [ ] **Step 3: Verify:** `bash scripts/check-traceability` prints `traceability check passed`.

## Task 2: Venue and court inventory (migration 0004)

**Files:**
- Create: `backend/migrations/0004_venues_courts.sql`, `backend/tests/sql/rls_venues_courts_test.sql`, `backend/internal/court/court.go`, `backend/internal/court/court_test.go`, `backend/internal/court/integration_test.go`

**Interfaces:**
- Produces (SQL): tables `venues(id, organization_id, name, timezone, status, version, created_at, updated_at, UNIQUE(id, organization_id))`, `venue_policies(venue_id, organization_id, slot_minutes, booking_horizon_days, hold_ttl_seconds, buffer_minutes, PRIMARY KEY(venue_id))`, `courts(id, venue_id, organization_id, name, status, version, ..., UNIQUE(id, organization_id), FK (venue_id, organization_id))`, `court_operating_hours(id, court_id, organization_id, weekday smallint 0-6, local_open time, local_close time, effective_from date, effective_to date)`.
- Produces (Go): `type Repo struct`; `func (r *Repo) CreateVenue(ctx, tx pgx.Tx, in NewVenue) (Venue, error)`; `CreateCourt`, `SetCourtStatus(ctx, tx, id uuid.UUID-as-string, to CourtStatus) error` enforcing transitions `draft→active, active↔maintenance, active→suspended→active, non-archived→archived`; `SetOperatingHours`. IDs are `string` (no new UUID dependency).

- [ ] **Step 1: Write failing SQL test** `rls_venues_courts_test.sql`: org A role context cannot SELECT/INSERT/UPDATE org B venues, courts or hours; a court with a `venue_id` of another organization is rejected by the composite foreign key; `weekday`, `local_open < local_close` and status CHECKs reject bad rows. Run `scripts/db.sh test`; Expected: FAIL (tables missing).
- [ ] **Step 2: Write migration 0004** to satisfy it, following 0002's policy and GRANT style; `venue_policies` columns are CHECK > 0; no seeded Troops rows.
- [ ] **Step 3: Write failing Go tests** `TestCourt_T1_AC_009_ActivationRequiresHours` (activating a court without hours or a non-published venue is refused), `TestCourt_StatusTransitions` (table-driven allowed and refused pairs), `TestCourt_OperatingHoursRejectInverted` (open ≥ close, overlapping windows same weekday; overnight windows are refused until OD-3 is decided). Run `go test ./internal/court/...`; Expected: FAIL to compile.
- [ ] **Step 4: Implement** `internal/court` (`Repo` methods above) using `database.WithTenantTx` in the integration test; unit tests cover pure transition logic.
- [ ] **Step 5: Run** `bash scripts/check.sh`; Expected: exit 0, new tests listed as run.

## Task 3: Price rules and pure price calculation (migration 0005)

**Files:**
- Create: `backend/migrations/0005_price_rules.sql`, `backend/tests/sql/rls_price_rules_test.sql`, `backend/internal/pricing/pricing.go`, `backend/internal/pricing/pricing_test.go`, `backend/internal/pricing/integration_test.go`

**Interfaces:**
- Produces (SQL): `price_rules(id, venue_id, court_id NULL, organization_id, version int, status draft|published|retired, weekday_mask smallint, local_from time, local_to time, valid_from date, valid_to date NULL, amount_minor bigint CHECK >= 0, currency char(3), per_minutes int, created_at)`, immutable once `published` (UPDATE and DELETE denied by trigger; a new version supersedes).
- Produces (Go): `type Rule struct{...}`, `type Line struct{ Code string; AmountMinor int64; Currency string }`, `func Resolve(rules []Rule, court string, start, end time.Time, tz *time.Location) ([]Line, int64, error)` — most specific rule wins (court over venue, explicit date range over weekly pattern; DR-28); splits an interval at rule boundaries (for example 18:00) and returns one base line per segment; total never negative; returns `ErrNoRule` when any minute is uncovered; `func ValidatePublish(existing []Rule, candidate Rule) error` rejecting equal-specificity overlaps.

- [ ] **Step 1: Write failing unit tests** (pure Go): `TestResolve_DR28_CourtRuleBeatsVenueRule`, `TestResolve_SplitsAtBandBoundary` (17:00–19:00 with a 18:00 band change yields two lines with the two prices; Troops difference is data in the test, not code), `TestResolve_ExactlyAtBoundary`, `TestResolve_NoRuleIsError`, `TestValidatePublish_EqualSpecificityOverlapRejected`, `TestResolve_T1_AC_098_NeverNegative`. Run `go test ./internal/pricing/...`; Expected: FAIL.
- [ ] **Step 2: Implement** `internal/pricing` with integer arithmetic only (proration by whole minutes: `amount_minor * minutes / per_minutes` with the rounding mode left as a named constant `RoundHalfUp` and a comment pointing to DR-07, which finance has not decided).
- [ ] **Step 3: Write failing SQL test** for RLS and immutability of published rules; **write migration 0005**; run `scripts/db.sh test`; Expected: PASS.
- [ ] **Step 4: Add integration test** that loads published rules through `WithTenantTx` and resolves a Troops-style day/night interval from rows inserted by the test.
- [ ] **Step 5: Run** `bash scripts/check.sh`; Expected: exit 0.

## Task 4: Court occupancy and holds (migration 0006)

**Files:**
- Create: `backend/migrations/0006_court_occupancy.sql`, `backend/tests/sql/occupancy_privileges_test.sql`, `backend/internal/occupancy/occupancy.go`, `backend/internal/occupancy/occupancy_test.go`, `backend/internal/occupancy/integration_test.go`

**Interfaces:**
- Consumes: `courts`, `venue_policies` (Task 2).
- Produces (SQL): `court_occupancy(id, court_id, organization_id, source_type CHECK in ('booking','blackout','tournament_block'), source_id uuid NOT NULL, during tstzrange NOT NULL, hold_expires_at timestamptz NULL, created_at, EXCLUDE USING gist (court_id WITH =, during WITH &&), FK (court_id, organization_id))`; runtime role `backspin_app` gets SELECT, INSERT, DELETE; `backspin_worker` gets SELECT, DELETE (expiry cleanup); no UPDATE.
- Produces (Go): `type Service struct`; `func (s *Service) CreateHold(ctx, tx pgx.Tx, in HoldInput) (Hold, error)` where `HoldInput{CourtID, SourceID string; Start, End time.Time; Now time.Time}`; error `ErrSlotUnavailable`; behaviour per ADR-014 item 4: `SELECT ... FROM courts FOR SHARE`, validate slot increment, minimum duration and horizon from `venue_policies` (T1-AC-094), delete overlapping rows with `hold_expires_at < now`, insert `[start, end + buffer)` with `hold_expires_at = now + hold_ttl_seconds`; `func (s *Service) Release(ctx, tx, sourceID string) error`; `func (s *Service) ExpireDue(ctx, tx, now time.Time) (int, error)` as the worker optimisation.

- [ ] **Step 1: Write failing tests** (integration, real PostgreSQL via the existing test URLs): `TestHold_T1_AC_015_ParallelOverlapExactlyOneWins` (50 goroutines, same court, overlapping interval; exactly one success, the rest `ErrSlotUnavailable`; run with `-race`), `TestHold_T1_AC_018_AdjacentAllowedBufferBlocks` (two adjacent holds succeed with `buffer_minutes = 0`, second fails with a 15-minute buffer), `TestHold_T1_AC_091_ExpiredHoldNonBlockingWithoutWorker`, `TestHold_T1_AC_016_ExpireDueFreesSlot`, `TestHold_T1_AC_094_RejectsOffIncrementAndBeyondHorizon`, `TestHold_CrossTenantForgedCourtIDFailsClosed`, `TestHold_DirectUpdateDenied` (SQL privilege test: no UPDATE for runtime roles). Run; Expected: FAIL.
- [ ] **Step 2: Write migration 0006** with the exclusion constraint and grants; run `scripts/db.sh migrate` then `scripts/db.sh test`.
- [ ] **Step 3: Implement** `internal/occupancy`; the lost race on the constraint (`23P01`) maps to `ErrSlotUnavailable`; one transaction per call; no Redis, no application locks beyond `FOR SHARE` on the court row.
- [ ] **Step 4: Negative control:** temporarily drop the exclusion constraint in a scratch database and confirm `TestHold_T1_AC_015...` fails, then restore (record the result in the PR/notes; do not commit the drop).
- [ ] **Step 5: Run** `bash scripts/check.sh`; Expected: exit 0 with the new tests listed.

## Task 5: Blackout application (T1-AC-010, T1-AC-087)

**Files:**
- Create: `backend/migrations/0007_court_blackouts.sql`, `backend/internal/occupancy/blackout.go`, `backend/internal/occupancy/blackout_test.go`

**Interfaces:**
- Consumes: `Service` from Task 4.
- Produces: table `court_blackouts(id, court_id, organization_id, during tstzrange, reason text NOT NULL, created_at)`; `func (s *Service) ApplyBlackout(ctx, tx, in BlackoutInput) (BlackoutResult, error)` where `BlackoutResult{InsertedRanges int; ConflictSourceIDs []string}` per ADR-014 item 6: lock court `FOR UPDATE`, insert `blackout` rows for free sub-ranges only, return the confirmed or pending sources that overlap (no booking rows exist yet, so conflicts are reported by `source_id` and nothing is modified).

- [ ] **Step 1: Write failing tests:** `TestBlackout_T1_AC_087_RaceWithHoldExactlyOneOutcome` (parallel blackout and hold on one interval; never both), `TestBlackout_T1_AC_010_OverlappingSourcesReportedNotModified`, `TestBlackout_RequiresReason`.
- [ ] **Step 2: Implement** migration 0007 and `blackout.go`; run the tests; Expected: PASS.
- [ ] **Step 3: Run** `bash scripts/check.sh`; Expected: exit 0.

## Task 6: Troops dev seed, documentation and handoff

**Files:**
- Create: `backend/seeds/troops_sukumwit_dev.sql` (synthetic, dev only), `docs/OPERATIONS/PHASE_1_SLICE_1_HANDOFF.md`
- Modify: `scripts/db.sh` (`seed` subcommand), `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`, `docs/QA/TRACEABILITY_MATRIX.md` (test status for AC-009, 010, 015, 016, 018, 087, 091, 094, 098), `CHANGELOG.md`

- [ ] **Step 1:** Seed file inserts one organization, one venue "Troops Sukumwit" (timezone `Asia/Bangkok`, status `published`), courts, hours, a `venue_policies` row (slot 60, horizon 10, hold TTL, buffer 0) and day/night price rules with a band boundary at 18:00; values are data and marked **[CONFIRM WITH VENUE]**. Idempotent (`ON CONFLICT DO NOTHING`).
- [ ] **Step 2:** `scripts/db.sh seed` applies it; verify by `psql` count query; Expected: rows present, re-run changes nothing.
- [ ] **Step 3:** Update the docs listed above only with results from actual runs; write the handoff note (what was built, what was not run, open decisions that may force rework: DR-53, DR-55, OD-3, DR-07 rounding, DR-25 values).
- [ ] **Step 4:** Final `bash scripts/check.sh`; Expected: exit 0. Report test counts truthfully.
