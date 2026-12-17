# Phase 1 Slice 45: List My Organizations Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `GET /api/v1/me/organizations` lists the caller's organizations with names and roles.

**Architecture:** One query function in `internal/membership` (memberships joined to organizations, grouped, roles aggregated) run in the caller's tenant transaction; one read route; one contract operation. No migration.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18 (stdlib only).

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice45-my-organizations-design.md`

## Global Constraints
- No migration, role, grant, dependency or new service.
- Same membership rule as `ActiveOrganizations`: status `active`, `expires_at` null or after now, user status `active`.
- Answer `{"organizations": [...]}`, never null; fields `id`, `legal_name`, `display_name`, `roles` only; ordered by display name then id; cap 100 (provisional).
- GET: no `Idempotency-Key`. Tests first and watched red. `bash scripts/check.sh` exit 0.
- Tests must remove what they create (`ForgetOrganization`), no password-like literals.

## Review Focus
- A user holding two roles in one organization appears once with both roles (test in Task 1).
- Revoked and expired memberships do not list the organization (Task 1).
- Another user's organization never appears even when it shares a name (Task 1).
- A disabled user gets an empty list, not an error (Task 1).
- An organization where the user's only membership is another user's row is absent; empty answer is `[]` not `null` (Task 2).

---

### Task 1: Query function

**Files:** Create `backend/internal/membership/my_organizations.go`, `backend/internal/membership/my_organizations_integration_test.go`.

**Interfaces:**
- Produces: `type MyOrganization struct{ ID, LegalName, DisplayName string; Roles []string }`; `func MyOrganizations(ctx context.Context, tx pgx.Tx, userID string, now time.Time) ([]MyOrganization, error)`; `const MyOrganizationsLimit = 100`.

- [ ] **Step 1: Write failing tests** (harness `newHarness`, `h.world`, `h.run`, `h.seed`, `uid`, `t0`): `TestMyOrganizations_ListsNamesAndRolesOfActiveMemberships` (owner1 sees OrgA with roles `["owner"]`; manager1 sees OrgA `["manager"]`); `..._TwoRolesInOneOrganizationAppearOnceSorted` (seed owner and staff for one user in OrgA: one entry, roles `["owner","staff"]`); `..._RevokedAndExpiredAreAbsent` (revoke via `RevokeMembership`, and a membership with `expires_at` before `t0`); `..._NeverShowsAnotherUsersOrganization` (outsider sees only OrgB); `..._DisabledUserGetsAnEmptyList`; `..._OrderedByDisplayNameAndCapped` (limit is the constant; assert order of OrgA/OrgB by display name "Club A" before "Club B").
- [ ] **Step 2: Run** `go test -p 1 -count=1 ./internal/membership -run MyOrganizations`. Expected: build failure, `MyOrganizations` undefined.
- [ ] **Step 3: Implement `MyOrganizations`** in `my_organizations.go`: invalid user id returns an empty non-nil slice; one query joining `memberships m`, `organizations o`, `users u` with the `ActiveOrganizations` rule, `GROUP BY o.id`, `array_agg(DISTINCT m.role ORDER BY m.role)`, `ORDER BY o.display_name, o.id LIMIT 100`. Run in a transaction whose context carries the user and their organizations (the caller's).
- [ ] **Step 4: Run** the same command. Expected: PASS. Then `go vet ./internal/membership`.

### Task 2: Route and contract

**Files:** Create `backend/internal/platform/httpapi/my_organizations_routes.go` and `my_organizations_routes_integration_test.go`; Modify `server.go` (register next to `registerOrganizationRoutes`), `contracts/openapi/openapi-v1.json`.

**Interfaces:**
- Consumes: `membership.MyOrganizations` (Task 1); `Authenticator`, `PrincipalOf`, `TenantOf`, `a.Pool.WithTenantTx`, `a.now()`, harness `newAuthHarness`, `h.user`, `h.signIn`, `h.member`, `bearer`, `do`, `createOrg`, `orgBody` (slice 44 test helpers).
- Produces: `registerMyOrganizationRoutes(app *fiber.App, a *AuthOptions, routes map[string]bool)`; route `GET /api/v1/me/organizations`; operation `listMyOrganizations`.

- [ ] **Step 1: Write failing tests:** `TestMyOrganizationsRoute_ListsWhatThePersonBelongsTo` (member of OrgA as owner and OrgB as staff: two entries with roles, ordered by display name); `..._AfterCreatingAnOrganizationItIsListedAsOwner` (uses `createOrg`); `..._EmptyIsAnEmptyArrayNotNull` (body contains `"organizations":[]`); `..._NeedsAToken` (401); `..._OtherUsersOrganizationNeverAppears`.
- [ ] **Step 2: Run** `go test -p 1 -count=1 ./internal/platform/httpapi -run MyOrganizationsRoute`. Expected: 404 failures (route missing).
- [ ] **Step 3: Implement the route:** `routes["GET /api/v1/me/organizations"] = true`; `app.Get(path, Authenticator(a), handler)`; handler runs `MyOrganizations` in `a.Pool.WithTenantTx(ctx, tc, ...)`, answers `fiber.Map{"organizations": list}` with a non-nil list.
- [ ] **Step 4: Contract:** add path `/me/organizations` with `listMyOrganizations` (`x-implemented: true`, bearer security, 200 schema with `organizations` array of `{id, legal_name, display_name, roles[]}` and a description naming the 100 cap, 401/default shared error). No new domain error.
- [ ] **Step 5: Run** `go test -p 1 -count=1 ./internal/platform/httpapi ./internal/contract`. Expected: ok both.

### Task 3: Controls, records, gate

**Files:** Create `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-45-waiver-extension.md`, `docs/OPERATIONS/PHASE_1_SLICE_45_HANDOFF.md`; Modify `CHANGELOG.md`, `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`.

- [ ] **Step 1: Controls** (backup to scratchpad, weaken, run, restore, `diff`): remove the expiry condition (expiry test must fail); remove the user filter so rows of other users join (the other-user and roles tests must fail). Expected: named failures, then restored identical.
- [ ] **Step 2: Records** as in slice 44 (Extension 45, no migration, contract change, limits: cap 100 provisional, no member list, self-review).
- [ ] **Step 3: Gate:** `gofmt -l backend` empty; `go test -race -p 1 -count=1 -v ./...` (base 634, 0 failed, 0 skipped); `-count=5 -race` on `internal/membership` and the new route tests; `bash scripts/db.sh test`; `bash scripts/check.sh` exit 0. Expected: all pass; record the real numbers.
