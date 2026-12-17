# Phase 1 slice 30: venue setup routes — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans (the owner chose inline execution, "Native", for every slice). Steps use checkbox (`- [ ]`) syntax.

**Goal:** An organization owner creates a venue and its policy over HTTP; the owner or the venue's manager lists, reads, edits, submits, publishes and unpublishes it, with one transition table, optimistic concurrency and audit.

**Architecture:** Service functions in `court` (new file `venue_setup.go`) take a tenant transaction, lock the venue row, check the transition table, write, bump `version` and write one audit event. Two role checks in `membership` (`IsOwner`, `CanManageVenue`) back a new guard `RequireVenueRole` and an owner check in the create handler. Routes are thin; errors go through the existing `domainErrors` table and the OpenAPI `x-domain-errors`.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18, stdlib only. No migration, role, grant or dependency (`venues` and `venue_policies` already allow insert and update for `backspin_app`).

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice30-venue-routes-design.md` (approved by the owner on 2026-12-31: "อนุมัติ ทั้งสามข้อตามที่เสนอ"). Branch `phase1-slice30-venue-routes`, cut from `main` at `9681564`. Change record is Extension 31.

## Global Constraints
- Stdlib only; ask before any dependency, toolchain change, new service, new database role or migration (none is planned; if one turns out to be needed, stop and ask).
- Commit, push and open a PR only when the owner says so; no commit in this plan. Never enable auto-merge. No subagents.
- TDD: each test is written first and watched failing for the right reason; negative controls are restored and diff-checked; never claim a pass without the run.
- Venue statuses and transitions exactly as T1-REQ-002 §5: `draft`→`pending_review`; `pending_review`→`approved`/`rejected`; `rejected`→`draft`; `approved`→`published`; `published`→`unpublished`; `unpublished`→`published`; `approved`/`published`/`unpublished`→`suspended`; `suspended`→`unpublished`; `approved`/`published`/`unpublished`→`pending_review`. Any other pair is invalid.
- Bounds: name 1–120 characters after trim; `slot_minutes` 15–240; `booking_horizon_days` 1–365; `hold_ttl_seconds` 60–3600; `buffer_minutes` 0–120. Timezone must load as an IANA name and must not be empty, `Local`, or contain `..`, a backslash or a space.
- Timezone editable only in `draft` or `rejected`; name and policy editable in any status except `archived`.
- Create: owner of the body's `organization_id` only. Everything else: owner of the venue's organization or manager of that venue. Staff never, whatever functions they hold.
- 403 for a missing role (same body, one `authz.denied` event); 404 identical for foreign and unknown venue ids; every write needs an Idempotency-Key and strict JSON; one audit event per write in the same transaction.
- New audit actions: `venue.create`, `venue.edit`, `venue.submit`, `venue.publish`, `venue.unpublish` (target type `venue`), each in `audit.Covered` with an exerciser in `backend/internal/payment/audit_integration_test.go`.
- Error rows: `court.ErrVenueNotFound` 404; `ErrVenueTransition` 409 `VENUE_STATE_CONFLICT`; `ErrVenueVersionConflict` 409 `VERSION_CONFLICT`; `ErrVenueNotReady` (type `*VenueNotReadyError`) 422 `VENUE_NOT_READY`; `ErrVenueInvalid` 422 `VALIDATION_FAILED`. 404 rows answer the generic body. Each row also in `x-domain-errors`.
- Helper names in new test files are prefixed `venue` (other open slices add helpers to the same packages).
- Test setup: `source /private/tmp/claude-501/s/903802699700/scratchpad/env.sh >/dev/null`, then `cd backend`; Go tests `-p 1`; Docker on PATH for `scripts/db.sh` and `scripts/check.sh`; macOS `sed -i ''` (BSD sed has no `\|`); backups for controls in the scratchpad.

## Review Focus
1. Owner of organization A creates under organization B's path (or an unknown or malformed one): 403, nothing written; a body naming an organization is refused as an unknown field. Test: `TestVenues_CreateNamingAnotherOrganizationIsDenied`.
2. Two parallel PATCHes with the same `version`: exactly one 200, the other 409 `VERSION_CONFLICT`, one audit event. Test: `TestVenues_ParallelEditsOneWins`.
3. A manager of venue A1 against venue A2 of the same organization, venue staff holding every function, and a revoked manager: all 403 (the last at once, no cache). Test: `TestVenues_RolesMatrix`.
4. Timezone hazards (`""`, `Local`, `../x`, `Asia/Bangkok ` with a space, 500 characters, wrong case) are 422, never 500. Test: `TestVenues_TimezoneRules`.
5. Submit with only archived or no courts, and publish with only `draft` or `maintenance` courts, answer 422 `VENUE_NOT_READY` listing the gap and leave status and version unchanged. Test: `TestVenues_ReadinessGates`.
6. After unpublish, a new hold on its court is refused (T1-AC-081); after publish with an active court it succeeds. Test: `TestVenues_PublishAndUnpublishDecideBookability`.

---

### Task 1: Venue lifecycle in `court`, audit actions, role checks in `membership`

**Files:**
- Create: `backend/internal/court/venue_setup.go`, `backend/internal/court/venue_setup_integration_test.go`, `backend/internal/membership/venue_role_integration_test.go`
- Modify: `backend/internal/membership/authorize.go` (two functions), `backend/internal/audit/actions.go`, `backend/internal/payment/audit_integration_test.go`

**Interfaces:**
- Produces (court):
  - `type VenueView struct{ ID, OrganizationID, Name, Timezone, Status string; Version int; Policy VenuePolicy }`
  - `type NewVenueDraft struct{ OrganizationID, Name, Timezone string; Policy VenuePolicy }`
  - `type VenueEdit struct{ Name, Timezone *string; SlotMinutes, BookingHorizonDays, HoldTTLSeconds, BufferMinutes *int }`
  - `type VenueNotReadyError struct{ Missing []string }` (`Is` matches `ErrVenueNotReady`; Missing values `courts`, `active_court`)
  - errors `ErrVenueNotFound`, `ErrVenueTransition`, `ErrVenueVersionConflict`, `ErrVenueNotReady`, `ErrVenueInvalid`
  - `VenueCanTransition(from, to string) bool`; `ValidateTimezone(name string) error`; `ValidateVenuePolicy(p VenuePolicy) (field string, err error)`
  - `CreateVenueDraft(ctx, tx, actorID string, in NewVenueDraft) (VenueView, error)` (venue and policy rows together, audit `venue.create`)
  - `LoadVenue(ctx, tx pgx.Tx, venueID string) (VenueView, error)`
  - `EditVenue(ctx, tx, actorID, venueID string, version int, e VenueEdit) (VenueView, error)` (audit `venue.edit`, detail lists changed field names only)
  - `SubmitVenue`, `PublishVenue`, `UnpublishVenue (ctx, tx, actorID, venueID string) (VenueView, error)`
- Produces (membership): `IsOwner(ctx, tx, actorID, organizationID string, now time.Time) (bool, error)`; `CanManageVenue(ctx, tx, actorID, organizationID, venueID string, now time.Time) (bool, error)` (owner of the organization, or manager of that venue; revoked, expired, disabled user, other venue, other organization are false; same rules as `Can`).
- Produces (audit): constants `VenueCreate`, `VenueEdit`, `VenueSubmit`, `VenuePublish`, `VenueUnpublish`.

- [ ] **Step 1: Write the failing tests.**
  - `venue_setup_integration_test.go` (court package, fixtures `testdb.Setup`, org `testdb.OrgA`): `TestVenueCanTransition_AllSixtyFourPairs` (a table of the allowed pairs from Global Constraints; every other of the 8×8 pairs is false); `TestValidateTimezone` (accepts `Asia/Bangkok`, `UTC`; rejects `""`, `Local`, `../x`, `Asia/Bangkok ` , 500 characters); `TestValidateVenuePolicy_Bounds` (each bound at its edge accepted and one beyond rejected, the returned field name matches); `TestCreateVenueDraft_WritesVenueAndPolicyTogether` (status `draft`, version 1; a policy that fails the database check, for example by passing a policy that `ValidateVenuePolicy` accepts but a forced error in the same transaction, leaves no venue row: use a rolled-back transaction and count rows); `TestEditVenue_VersionAndRules` (stale version → `ErrVenueVersionConflict`, version +1 on success; timezone change in `approved` → `ErrVenueTransition`; name edit in `published` leaves status; `archived` refuses every edit; empty edit → `ErrVenueInvalid`); `TestSubmitPublishUnpublish_StateAndReadiness` (submit needs one non-archived court else `*VenueNotReadyError{courts}`; publish needs one `active` court else `{active_court}`; wrong source status → `ErrVenueTransition`; each success bumps version by 1); `TestVenueAudit_OneEventEachWithActor` (five actions, actor id and target id as expected, edit detail contains field names and not the policy numbers). Use `ErrVenueTransition` for the timezone-in-wrong-status refusal (it maps to 409 `VENUE_STATE_CONFLICT`).
  - `venue_role_integration_test.go` (membership package, reuse that package's membership fixtures): `TestIsOwner_And_CanManageVenue` covering owner, manager of the venue, manager of another venue, staff with every function granted, revoked, expired, disabled user, other organization, malformed ids.
  - Extend `payment/audit_integration_test.go`: exercisers for the five actions (each runs the matching service function once as a known actor); `TestAudit_T1_AC_274_EveryCoveredActionEmitsExactlyOne` then covers them once the `Covered` rows exist.

- [ ] **Step 2: Run them and watch them fail** (`go test -p 1 -count=1 ./internal/court ./internal/membership ./internal/payment -run 'Venue|IsOwner|T1_AC_274'`). Expected: build failure for the missing symbols; after adding stubs that return an error, each new test fails by assertion, not by a typo.

- [ ] **Step 3: Implement** the court functions in `venue_setup.go`. Each mutating function runs `SELECT ... FROM venues WHERE id = $1 FOR UPDATE` first (unknown or invisible id → `ErrVenueNotFound`), then checks the rule, then `UPDATE venues SET ..., version = version + 1, updated_at = now() WHERE id = $1`. `EditVenue` adds `AND version = $n` and returns `ErrVenueVersionConflict` on zero rows after the lock confirmed the venue exists (re-read the version under the lock and compare). Policy edits use `SetVenuePolicy` with the merged values. `ValidateTimezone` calls `time.LoadLocation` after the textual checks. Add `IsOwner` and `CanManageVenue` to `authorize.go` with the same membership query as `Can`. Add the five audit constants and `Covered` rows.

- [ ] **Step 4: Run the tests** from Step 2 and then `go test -race -p 1 -count=1 ./internal/court ./internal/membership ./internal/payment ./internal/audit`. Expected: ok.

- [ ] **Step 5: Negative controls** (apply, run, restore from backup, `diff -q`): (a) drop one allowed pair from the table (`published`→`unpublished`): the 64-pair test fails; (b) remove `FOR UPDATE` from `EditVenue`: `TestEditVenue_VersionAndRules` or the parallel test in Task 3 should fail, otherwise state in the handoff that it is not pinned; (c) allow timezone edits in `approved`: the edit test fails; (d) `CanManageVenue` returns true for any manager of the organization: the role test fails; (e) drop the audit call from `SubmitVenue`: the audit test and `T1_AC_274` fail; (f) publish without the active-court check: the readiness test fails. Control commands are one-line `sed -i ''` or a short Python replace with an assert that the text matched.

### Task 2: Routes, guard, error rows

**Files:**
- Create: `backend/internal/platform/httpapi/venue_routes.go`, `backend/internal/platform/httpapi/venue_integration_test.go`
- Modify: `backend/internal/platform/httpapi/guard.go` (new `RequireVenueRole`), `staff_routes.go` (one `registerVenueRoutes(app, a, routes)` call next to the other register calls), `domain_errors.go`, `domain_errors_integration_test.go` (add a 404 case `court.ErrVenueNotFound` to `TestDomainErrors_ServiceFailureBranches`)

**Interfaces:**
- Consumes: everything Task 1 produces; `WithTenantTx`, `PrincipalOf`, `RequireFunctionFor`-style scope via `VenueResolver()`, `recordDenial`, `decodeBody`, `idempotencyKey`, `writeFieldErrorStatus`, `serviceFailure`.
- Produces: `RequireVenueRole(a *AuthOptions, param string, r Resolver) fiber.Handler` (same 403 and denial event as `RequireFunction`, function name recorded as `venue.manage`); `registerVenueRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool)`; the seven routes of the spec, except that the two reads are `GET /api/v1/staff/venues` and `GET /api/v1/staff/venues/{id}` (ruling: `GET /api/v1/venues` and `/venues/{id}` are the player reads); JSON field `version` in every venue body; PATCH body fields `version` (required integer ≥1), `name`, `timezone`, `slot_minutes`, `booking_horizon_days`, `hold_ttl_seconds`, `buffer_minutes`; create is `POST /api/v1/organizations/{id}/venues` (ruling: T1-AC-066 forbids `organization_id` in bodies and responses; the venue JSON has no `organization_id`), POST body fields `name`, `timezone`, `policy` object with the four policy fields (all required).

- [ ] **Step 1: Write the failing tests** (`venueWorld` embedding `*writerWorld`; members: an owner of org A, a second owner of org B, a manager of `vA1`, a manager of `vA2`, staff with every function on `vA1`; draft venues created by the fixture where a test needs one):
  - `TestVenues_OwnerCreatesDraftWithPolicy` (201, `draft`, version 1, policy echoed; row counts; audit actor).
  - `TestVenues_CreateNamingAnotherOrganizationIsDenied` (Review Focus 1; also a malformed organization id and a manager (not owner) → 403, denial events counted, no rows).
  - `TestVenues_RolesMatrix` (Review Focus 3: every route for manager of the other venue, staff with all functions, unauthenticated 401, revoked manager 403 at once; counts denials).
  - `TestVenues_ForeignAndUnknownAre404` (identical bodies; no write).
  - `TestVenues_ListAndGet` (owner sees all venues of the organization, a manager only theirs, newest name order, at most 100, other organization's venues never appear).
  - `TestVenues_ValidationBounds` (each bound one beyond → 422 `VALIDATION_FAILED` with the field name; empty PATCH body 422 `request`; unknown field 400; missing `version` 422 `version`).
  - `TestVenues_TimezoneRules` (Review Focus 4; plus timezone change in `approved` → 409 `VENUE_STATE_CONFLICT`).
  - `TestVenues_ParallelEditsOneWins` (Review Focus 2).
  - `TestVenues_ReadinessGates` (Review Focus 5; unchanged status and version).
  - `TestVenues_SubmitPublishUnpublishLifecycle` (draft → submit 200 → publish 409 while `pending_review` → test moves it to `approved` with an owner-pool UPDATE standing in for the platform step → publish 200 → unpublish 200 → publish 200 again; versions rise by 1 each time; audit events counted).
  - `TestVenues_PublishAndUnpublishDecideBookability` (Review Focus 6, via `w.hold`).
  - `TestVenues_EveryWriteNeedsAnIdempotencyKey` (missing or short key → 400 on all five write routes, nothing written).

- [ ] **Step 2: Run and watch them fail** (`go test -p 1 -count=1 ./internal/platform/httpapi -run 'TestVenues_'`). Expected: 404 on every route (not registered), each test failing by assertion.

- [ ] **Step 3: Implement** `RequireVenueRole` in `guard.go` (resolve scope, `membership.CanManageVenue` in a tenant transaction, else `recordDenial` and 403), the routes, and the error rows. The create handler runs `idempotencyKey`, `decodeBody`, then the owner check (`membership.IsOwner` on the body's organization; malformed id counts as denied), then validation, then `court.CreateVenueDraft` inside `WithTenantTx` with the caller's tenant context (the owner check already proved membership; a body naming an organization outside the tenant is denied before any write). The list route is SQL in the handler joining `memberships` for owners (all venues of their organizations) and managers (their venue ids), at most 100, ordered by name then id. Error rows per Global Constraints.

- [ ] **Step 4: Run** the Step 2 command, then `go test -race -p 1 -count=1 ./internal/platform/httpapi ./internal/contract`. Expected: ok (the contract tests fail until Task 3, so run only httpapi here if the contract test names the new rows).

- [ ] **Step 5: Negative controls:** (a) guard uses `Can(..., "courts.manage")` instead of `CanManageVenue`: roles matrix fails; (b) create skips the owner check: Review Focus 1 test fails; (c) 409 rows removed from the table: lifecycle and table-equals-contract tests fail; (d) `ErrVenueNotFound` row given a domain code: `TestDomainErrors_ServiceFailureBranches` fails; (e) list returns every venue of the tenant to a manager: list test fails. Restore each and diff.

### Task 3: OpenAPI contract

**Files:** Modify `contracts/openapi/openapi-v1.json`, `backend/internal/contract/contract_test.go` (remove any now-mapped court error from the `internal` map if one is listed there).

- [ ] **Step 1: Add** operations `createVenue`, `listVenues`, `getVenue`, `updateVenue`, `submitVenue`, `publishVenue`, `unpublishVenue` (paths `/venues`, `/venues/{id}`, `/venues/{id}/submit`, `/publish`, `/unpublish`; `x-implemented: true`; write operations take the Idempotency-Key parameter and reference `#/components/responses/Error`), schemas `Venue`, `VenuePolicy`, `VenueCreateRequest`, `VenueUpdateRequest`, and five `x-domain-errors` entries. Write the file with `json.dumps(indent=2, ensure_ascii=False)` and a trailing newline after checking the round trip of the untouched file is byte-equal.
- [ ] **Step 2: Run** `go test -race -p 1 -count=1 ./internal/contract ./internal/platform/httpapi`. Expected: ok. Then remove one `x-domain-errors` entry and watch `TestDomainErrors_TableEqualsContract` and `TestContract_EveryDomainErrorHasAMapping` fail; restore and diff.

### Task 4: Records, full gate, handoff

**Files:**
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-30-waiver-extension.md` (Extension 31; approver name and end date blank; approval quoted; "no migration, role, grant or dependency"), `docs/OPERATIONS/PHASE_1_SLICE_30_HANDOFF.md`
- Modify: `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` (pointer line), `docs/OPERATIONS/PHASE_1_BACKLOG.md` (row before the "3, 4 (identity, authorization)" row), `docs/OPERATIONS/PHASE_1_GATE_STATUS.md` (row before "Traceability"), `CHANGELOG.md` (bullet before the slice 26 bullet), `docs/SECURITY/AUTHORIZATION_MATRIX.md` (status line: venue create/edit/submit/publish enforced by role checks; approve and reject not built)

- [ ] **Step 1: Write the records.** The handoff must say, in plain words, that approval is not built: until a platform slice exists, an operator moves `pending_review` to `approved` by a database action by hand, and it must say which exact status change that is and that it bypasses the audit trail unless the operator writes one. Also list rulings, controls that did not fail, and what is not built (address and contact columns, organization routes, archive, suspension, re-review on sensitive edits beyond refusing the timezone edit).
- [ ] **Step 2: Full gate.** `bash scripts/check.sh` (Expected: exit 0, "all local checks passed"); `cd backend && go test -race -p 1 -count=1 -v ./... > <scratchpad>/full30.log` (Expected: exit 0; count `--- PASS` top-level lines, `--- FAIL` 0, `--- SKIP` 0; baseline on `main` is 494, record the new total); `-count=5` on `court`, `membership`, `httpapi`, `contract`, `payment`, `audit` (Expected: exit 0); SQL test files unchanged at 18.
- [ ] **Step 3: Self-review** the whole branch diff as a separate pass (no subagent), recorded honestly as a self-review; any finding gets a failing test first.
- [ ] **Step 4: Stop.** No commit, push or PR; call `wrap_up` asking whether to commit slice 30.
