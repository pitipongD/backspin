# Phase 1 Slice 46: List Organization Members Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `GET /api/v1/organizations/{organization_id}/members` lists the memberships the caller is allowed to see.

**Architecture:** One query function in `internal/membership` deciding scope in SQL from the caller's own active memberships; one read route in `httpapi` mapping `ErrNotFound`/`ErrForbidden` to 404/403; one contract operation. No migration.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18 (stdlib only).

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice46-list-members-design.md`

## Global Constraints
- No migration, role, grant, dependency or new service.
- Only active, unexpired memberships of active users; owner sees all of the organization; manager and staff holding `staff.manage` see only memberships on their own venues (never owners, never other venues); organization-wide rows (venue null) are owner-only.
- Fields: `id`, `user_id`, `email`, `role`, `venue_id` (empty string for owners), `functions`, `granted_at`, `expires_at` (null when none); order owner, manager, staff, then venue, then email; cap 200 (provisional); answer `{"members": [...]}`, never null.
- Non-member of the organization: 404 (same as a missing organization). Member without the right: 403. Never log emails.
- Tests first and watched red; tests remove what they create; no password-like literals. `bash scripts/check.sh` exit 0.

## Review Focus
- A manager must not see owners or another venue's staff (Task 1).
- Staff without `staff.manage` gets 403, with it sees own venue only (Tasks 1 and 2).
- A path id of an organization the caller is not in answers the same as a nonexistent one (Task 2).
- A user holding both a manager role on venue 1 and staff on venue 2 sees both venues' rows only where each role qualifies (Task 1).
- Revoked and expired rows and a disabled member are absent; empty scope is `[]` (Tasks 1 and 2).

---

### Task 1: Query function

**Files:** Create `backend/internal/membership/members.go`, `backend/internal/membership/members_integration_test.go`.

**Interfaces:**
- Produces: `type Member struct{ ID, UserID, Email, Role, VenueID string; Functions []string; GrantedAt time.Time; ExpiresAt *time.Time }`; `func ListMembers(ctx context.Context, tx pgx.Tx, actorID, organizationID string, now time.Time) ([]Member, error)`; `const MembersLimit = 200`. Returns `ErrNotFound` when the actor has no active membership in the organization, `ErrForbidden` when they have one but none that manages members.

- [ ] **Step 1: Write failing tests** (harness `newHarness`, `h.world`, `h.seed`, `h.run`, `uid`, `vid`, `t0`; world: owners 1 and 2, manager 3 of venue 1, staff 4 of venue 1 with `bookings.view`, outsider 6 owner of OrgB): `TestListMembers_OwnerSeesEveryMembershipOrderedWithEmail`; `..._ManagerSeesOnlyOwnVenueStaffNotOwners` (add staff on venue 2: manager 3 does not see it; sees staff 4 and, since the manager's own row is on venue 1, itself); `..._StaffWithStaffManageSeesOwnVenueOnly` (seed a staff member with `staff.manage` on venue 1); `..._StaffWithoutTheFunctionIsForbidden`; `..._NonMemberIsNotFound` (outsider asks for OrgA, and a random uuid); `..._ManagerAndStaffOnDifferentVenuesSeesEachWhereItQualifies` (same user manager on venue 1 and staff without `staff.manage` on venue 2: sees venue 1 rows only); `..._RevokedExpiredAndDisabledAreAbsent`; `..._CapConstant` (`MembersLimit == 200`).
- [ ] **Step 2: Run** `go test -p 1 -count=1 ./internal/membership -run ListMembers`. Expected: build failure, `ListMembers` undefined.
- [ ] **Step 3: Implement `ListMembers`** in `members.go`: load the actor's active rows in the organization (role, venue, functions; same activity rule as `Can`); none → `ErrNotFound`; owner among them → all rows; else the set of venues where they are manager or staff with `staff.manage`; empty set → `ErrForbidden`; query memberships joined to users for the organization with the same activity rule, `venue_id = ANY($venues)` when not owner, ordered per constraints, limit 200. Non-nil empty slice.
- [ ] **Step 4: Run** the same command. Expected: PASS; `go vet ./internal/membership`.

### Task 2: Route and contract

**Files:** Create `backend/internal/platform/httpapi/member_routes.go` and `member_routes_integration_test.go`; Modify `server.go` (register after `registerMyOrganizationRoutes`), `contracts/openapi/openapi-v1.json`, and the error handling table only if a mapping is missing (membership errors are mapped in the route, not the table, to avoid new domain codes; the contract test's internal list already names them).

**Interfaces:**
- Consumes: `membership.ListMembers` (Task 1); `Authenticator`, `PrincipalOf`, `a.Pool.WithTenantTx` with `database.TenantContext{UserID, OrgIDs: [organization]}`, `a.now()`, `database.IsUUID`, `writeError`; test helpers `newAuthHarness`, `h.user`, `h.signIn`, `h.member`, `bearer`, `do`.
- Produces: `registerMemberRoutes(app, a, routes)`; `GET /api/v1/organizations/:organization_id/members`; operation `listMembers`.

- [ ] **Step 1: Write failing tests:** `TestMemberRoutes_OwnerListsMembersWithEmail`; `..._ManagerSeesOwnVenueOnly`; `..._StaffWithoutFunctionGets403`; `..._NonMemberAndUnknownOrganizationAre404Identically` (compare `stable` bodies); `..._BadIdIs404`; `..._EmptyScopeIsNotNull` is covered by owner of an organization with only themselves (`"members"` has one entry) and by an expired-only case; `..._NeedsAToken` (401); `..._NoEmailInTheLogs` (the harness log buffer does not contain the member's email after the call).
- [ ] **Step 2: Run** `go test -p 1 -count=1 ./internal/platform/httpapi -run MemberRoutes`. Expected: failures (404 route missing).
- [ ] **Step 3: Implement the route:** register in `routes`; UUID check else `writeError(c, 404)`; tenant context scoped to the one organization; map `ErrNotFound` to 404 and `ErrForbidden` to 403 via `writeError`; answer `fiber.Map{"members": list}` with RFC 3339 UTC times.
- [ ] **Step 4: Contract:** add path `/organizations/{organization_id}/members` with `listMembers` (`x-implemented: true`, bearer security, path parameter, 200 schema as in the constraints with `maxItems: 200`, 401, 403, 404 shared error response, description stating the scope rules and cap).
- [ ] **Step 5: Run** `go test -p 1 -count=1 ./internal/platform/httpapi ./internal/contract`. Expected: ok both.

### Task 3: Controls, records, gate

**Files:** Create `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-46-waiver-extension.md`, `docs/OPERATIONS/PHASE_1_SLICE_46_HANDOFF.md`; Modify `CHANGELOG.md`, `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`.

- [ ] **Step 1: Controls** (backup to scratchpad, weaken, run, restore, `diff`): drop the venue scoping for non-owners (the manager and staff tests must fail); drop the expiry condition on listed rows (a test where an expired row sits beside a live one must fail; add that case if the first run fails nothing); treat staff without the function as allowed (the 403 tests must fail). Expected: named failures, then restored identical.
- [ ] **Step 2: Records** as in slice 45 (Extension 46, no migration, contract change, email shown to the stated people only, cap 200, self-review, limits).
- [ ] **Step 3: Gate:** `gofmt -l backend` empty; `go test -race -p 1 -count=1 -v ./...` (base 646, 0 failed, 0 skipped); `-count=5 -race` on `internal/membership` and the member route tests; `bash scripts/db.sh test`; `bash scripts/check.sh` exit 0. Record the real numbers.
