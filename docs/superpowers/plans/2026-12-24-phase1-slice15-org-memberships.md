# Phase 1 Slice 15 (Troops): Organization Memberships And Roles Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Organization memberships (owner, manager, staff) with audited grant and revoke under role rules, a venue-function authorization check, and the bridge from an authenticated user to a tenant context.

**Architecture:** New package `internal/membership` over migration `0019_memberships.sql`. `memberships` is a tenant table with RLS (ADR-013) plus a rule that lets a user read their own rows, so the organization lookup can run before any organization is known. Authority is checked in Go; RLS is defence in depth. Grants and revokes write audit events through the existing `audit` package in the same transaction.

**Tech Stack:** Go 1.27.4 standard library, pgx v5, PostgreSQL 18.

**Spec:** `docs/superpowers/specs/2026-12-24-phase1-slice15-org-memberships-design.md`

## Global Constraints

- No new dependency, no new database role, no external service, no toolchain change (CLAUDE.md).
- Platform roles, two-person approval, elevation, MFA, HTTP, invitations and organization creation are out of scope. The first owner has no runtime path: tests insert it with `env.Owner`.
- Errors must reveal nothing across tenants: use generic `ErrForbidden`, `ErrNotFound`, `ErrInvalid`; an actor from another organization gets `ErrNotFound`-style answers, never "exists in another tenant".
- The function catalogue (ten names from `AUTHORIZATION_MATRIX.md`: `bookings.view`, `bookings.manage`, `checkin`, `courts.manage`, `hours.manage`, `blackouts.manage`, `pricing.manage`, `staff.manage`, `finance.view`, `reports.view`) lives in one Go list and one SQL check.
- Commits: none in this plan; the user asks for the commit. Create branch `phase1-slice15-org-memberships` from the tip of `phase1-slice14-identity-core` before the first edit.
- Test env: `/private/tmp/claude-501/s/903802699700/scratchpad/env.sh` exports the `TEST_DATABASE_*` variables (never print `.env`); run Go tests with `-p 1 -timeout`; gate `bash scripts/check.sh` with `/Applications/Docker.app/Contents/Resources/bin` on PATH. No `timeout` command on this Mac. An applied migration must not be edited (checksum guard). The secret scanner rejects literal password-like strings in tests: build them at run time.
- Known flake from slice 13: `TestPayment_CreateRacingLateVerifyNeverDeadlocks` can fail under `-race`; report it by name if it does, do not hide it.

## Review Focus

- A manager or staff member can never gain a role above their own, on another venue, or in another organization (escalation and cross-tenant).
- A revoked, expired or other-venue grant never authorizes; the last active owner can never be removed.
- RLS alone (the application role with a foreign or empty context) hides other tenants' memberships, and the own-rows rule exposes only the caller's own.
- A grant and its audit event commit or roll back together.
- Concurrent revocations of the last two owners never leave the organization with none.

---

### Task 1: Schema, catalogue and RLS

**Files:**
- Create: `backend/migrations/0019_memberships.sql`, `backend/internal/membership/membership.go` (package doc, role and function constants, `Functions()`, errors)
- Modify: `backend/internal/platform/testdb/testdb.go` (add `memberships` to the tenant tables cleaned, before `venues`)
- Test: `backend/tests/sql/rls_memberships_test.sql`, `backend/internal/membership/membership_test.go`

**Interfaces (produces):**
- Constants `RoleOwner = "owner"`, `RoleManager = "manager"`, `RoleStaff = "staff"`; `func Functions() []string` returns the ten catalogue names; errors `ErrForbidden`, `ErrNotFound`, `ErrInvalid`, `ErrLastOwner`.
- Table `memberships(id uuid pk, user_id uuid not null, organization_id uuid not null references organizations, role text check in the three roles, venue_id uuid null, functions text[] not null default '{}', status text check ('active','revoked') default 'active', granted_by uuid not null, granted_at timestamptz not null, expires_at timestamptz null, revoked_by uuid null, revoked_at timestamptz null, version int)`. Checks: owner has no venue and no functions; manager has a venue and no functions; staff has a venue; every function is in the catalogue (`functions <@ ARRAY[...]`); revoked rows have `revoked_at` and `revoked_by`. The venue must belong to the same organization: use a composite foreign key `(venue_id, organization_id)` to `venues (id, organization_id)`; if `venues` has no such unique key, add `UNIQUE (id, organization_id)` to `venues` in this migration. A partial unique index on `(user_id, organization_id, role, coalesce(venue_id, '00000000-0000-0000-0000-000000000000'))` where `status = 'active'`.
- RLS enabled and forced. Policies: SELECT for `backspin_app` and `backspin_worker` using `organization_id = ANY (app.current_org_ids()) OR user_id = app.current_user_id()`; INSERT for `backspin_app` with check `organization_id = ANY (app.current_org_ids())`; UPDATE for `backspin_app` using and with check `organization_id = ANY (app.current_org_ids())`. Grants: SELECT, INSERT to `backspin_app`; `UPDATE (status, revoked_by, revoked_at, version)` to `backspin_app`; SELECT to `backspin_worker`. No DELETE.

- [ ] **Step 1: Write failing tests.** SQL test `rls_memberships_test.sql` (pattern of the existing `rls_*_test.sql`, synthetic data, rolled back): constraints reject an owner with a venue, a manager without a venue, a staff row with an unknown function, a venue of another organization, a duplicate active row, a revoked row without `revoked_at`; as `backspin_app` with context org A and user U1: sees A's rows and U1's own row in B, not B's other rows; with empty context sees nothing; with user context only (no orgs) sees exactly that user's own rows; cannot insert into B; cannot update `role` or `user_id` (column privilege) or delete; `backspin_worker` can select under the same rule and cannot write. Go test `TestFunctions_IsTheTenMatrixNames` asserts the list.
- [ ] **Step 2: Run to verify they fail.** Run: `bash scripts/db.sh migrate && bash scripts/db.sh test` and `go test ./internal/membership -count=1`. Expected: SQL test fails on a missing table; package build failure.
- [ ] **Step 3: Implement** the migration, the package skeleton and the `testdb` cleanup entry.
- [ ] **Step 4: Run to verify they pass** (same commands). Expected: exit 0, ok.
- [ ] **Step 5: Negative controls** (on a scratch copy or by editing a not-yet-applied variant; the applied migration must not be edited — use `psql` to create a scratch table with the weakened policy): own-rows rule removed, then a user-only context returns nothing; organization condition removed from the select policy, then a foreign context reads other tenants. Record that these were run against scratch tables.

### Task 2: Grant, revoke, last owner, audit

**Files:**
- Create: `backend/internal/membership/grant.go`
- Modify: `backend/internal/audit/actions.go` (add `MembershipGrant = "membership.grant"`, `MembershipRevoke = "membership.revoke"` and their `Covered` entries with target type `membership`), and the audit coverage test exerciser list (find where `Covered` is walked and add exercisers)
- Test: `backend/internal/membership/grant_integration_test.go`

**Interfaces:**
- Consumes: Task 1 table and constants; `audit.Record(ctx, tx, audit.Event{...})` (read its `Event` fields and `validate` first).
- Produces: `type Grant struct{ UserID, OrganizationID, Role, VenueID string; Functions []string; ExpiresAt *time.Time }`; `func GrantMembership(ctx, tx pgx.Tx, actorID string, g Grant, reason string, now time.Time) (membershipID string, err error)`; `func RevokeMembership(ctx, tx pgx.Tx, actorID, membershipID, reason string, now time.Time) error`. `tx` is a tenant transaction whose context includes the organization.
- Rules: the actor's authority comes from their own active, unexpired memberships in that organization. Owner: any role in the organization (owner, manager or staff; venue must belong to it). Manager: only `staff`, only for venues on which they hold a manager membership, functions within the catalogue. Staff and anyone else: `ErrForbidden`. A user may not grant to themselves. Unknown role, function or missing venue: `ErrInvalid`. Revoke follows the same authority (manager only revokes staff of their venues); revoking an owner row when it is the last active owner returns `ErrLastOwner`; two concurrent revocations of the last two owners must leave one: lock the organization's active owner rows (`SELECT ... FOR UPDATE`) before counting. A membership of another organization is `ErrNotFound`. Each success writes its audit event with reason, actor, target membership, role, venue and functions in `detail`, in the same transaction.

- [ ] **Step 1: Write failing tests.** Table-driven authority cases: owner grants manager, staff and co-owner (allowed); manager grants staff on own venue (allowed), staff on another venue, manager, owner (refused, `ErrForbidden`); staff grants anything (refused); self grant refused; unknown function and role `ErrInvalid`; venue of another organization `ErrInvalid`; expired actor membership refused; duplicate active grant refused; revoke by owner, by manager of own venue, refused for a manager revoking a manager or another venue's staff; `ErrLastOwner` for the last owner; `TestRevoke_TwoOwnersConcurrentlyLeavesOne` (goroutines, the second gets `ErrLastOwner`); cross-tenant: an owner of A revoking B's membership gets `ErrNotFound`; each success has exactly one audit event with the expected fields and a failed call has none; `TestGrant_RollsBackWithItsAuditEvent` (force the audit write to fail through an invalid reason or a cancelled context and assert no membership row remains). Audit coverage test now includes the two new actions.
- [ ] **Step 2: Run to verify they fail**, **Step 3: Implement**, **Step 4: Run to verify they pass** with `go test -p 1 ./internal/membership ./internal/audit -count=1 -timeout 300s`, then `-race -count=3` on the membership package.
- [ ] **Step 5: Negative controls** (restore each): manager allowed to grant `manager` (escalation test fails); venue ownership check removed (other-venue test fails); last-owner guard removed (`ErrLastOwner` test fails); the lock removed (concurrent test fails or, if it never fails, say so and rely on the deterministic gate trick from slice 14: hold the owner rows from outside, release together).

### Task 3: Authorization check and tenant context bridge

**Files:**
- Create: `backend/internal/membership/authorize.go`
- Test: `backend/internal/membership/authorize_integration_test.go`

**Interfaces:**
- Consumes: Tasks 1 and 2; `database.TenantContext`, `database.Pool.WithTenantTx`; `users.status` from slice 14.
- Produces: `func Can(ctx, tx pgx.Tx, actorID, organizationID, venueID, function string, now time.Time) (bool, error)` (owner: all functions on all venues of the organization; manager: all on the venue; staff: only granted functions on the venue; revoked, expired, other venue, other organization, unknown function: false); `func ActiveOrganizations(ctx, tx pgx.Tx, userID string, now time.Time) ([]string, error)` (distinct organization IDs of the user's active, unexpired memberships, only when the user is active; sorted); `func TenantContextFor(ctx, pool *database.Pool, userID string, now time.Time) (database.TenantContext, error)` (opens a transaction with `TenantContext{UserID: userID}` and no organizations, calls `ActiveOrganizations`, returns `TenantContext{UserID, OrgIDs}`).

- [ ] **Step 1: Write failing tests.** `TestCan_Matrix` over owner, manager, staff with and without the function, for own venue, other venue of the same organization, other organization, every catalogue function; `TestCan_RevokedAndExpiredDenyOnTheNextCall`; `TestCan_DisabledUserDenied`; `TestActiveOrganizations_OnlyActiveUnexpired`; `TestTenantContextFor_WorksBeforeAnyOrganizationIsKnown` (the application pool, context with the user only, finds memberships in two organizations); `TestTenantContextFor_NoMembershipsMeansNoTenantAccess` (empty `OrgIDs`, and a query through `WithTenantTx` with that context returns no bookings of any organization); `TestTenantContext_EndToEnd` (sign in through `identity`, authenticate, `TenantContextFor`, then read a venue of the organization and fail to read another organization's venue).
- [ ] **Step 2: Run to verify they fail**, **Step 3: Implement**, **Step 4: Run to verify they pass** (including `-race -count=3`).
- [ ] **Step 5: Negative controls** (restore each): drop the venue condition in `Can` (other-venue case fails); drop the expiry filter (expired case fails); drop the user status check (disabled case fails); return all memberships regardless of status (revoked case fails).

### Task 4: Documentation and gate

**Files:**
- Create: `docs/OPERATIONS/PHASE_1_SLICE_15_HANDOFF.md`, `docs/OPERATIONS/CHANGE_RECORDS/2026-12-24-phase-1-slice-15-waiver-extension.md` ("Extension 16", approver name and end date blank)
- Modify: waiver pointer line; `PHASE_1_BACKLOG.md` item 3 row (memberships done at service level; platform roles, MFA, invitations, HTTP not); `PHASE_1_GATE_STATUS.md` row and the §6 note about `app.org_ids` derivation and the missing `organizations` INSERT path; `CHANGELOG.md`; `AUTHORIZATION_MATRIX.md` (one line that organization roles are implemented at service level); REQ-001 AC mapping notes if the traceability check needs tags (`@T1-AC-002`, `003`, `004`, `077`); the audit coverage documentation if it lists actions

- [ ] **Step 1: Docs.** The handoff states real numbers, negative controls and results, rulings (what was a call), what is not built (no denial audit for T1-AC-003, no expiry audit event, no first-owner path, no HTTP, MFA, platform roles, invitations), that the function catalogue is a proposal, and that no independent review was run on this privilege-sensitive slice.
- [ ] **Step 2: Gate.** Run `bash scripts/check.sh` (expect exit 0), then `go test -race -p 1 -count=1 -v ./...` and count `--- PASS`, `--- FAIL`, `--- SKIP` (baseline 330 passed in the best run; SQL test files 15 plus one). Run the membership package with `-race -count=5`. If the slice 13 flaky test fails, name it.
- [ ] **Step 3: Report** in Thai with real numbers and rulings; do not commit.
