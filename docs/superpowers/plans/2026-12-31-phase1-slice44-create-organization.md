# Phase 1 slice 44 (Troops): create an organization and become its first owner — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `POST /api/v1/organizations` lets any signed-in user create an organization and become its first and only owner, in one transaction, through one `SECURITY DEFINER` function, with no INSERT right granted on `organizations`.

**Architecture:** Migration 0028 adds `app.create_organization(user_id, legal_name, display_name, max_owned)` (pinned `search_path`, `EXECUTE` to `backspin_app` only). `membership.CreateOrganization` calls it, widens the transaction's organization context to the new id for the audit inserts, and records `organization.create` and `membership.grant`. A replay-wrapped route exposes it. Error table, contract and audit coverage follow.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18, stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice44-create-organization-design.md` (approved: approach A, migration 0028 and Extension 44 with a contract change, stacked on slice 42; any signed-in user may create an organization and becomes its owner, at most five owned (provisional); no platform approval or verification; stops at creation; privilege-sensitive, no independent review).

## Global Constraints
- **Exactly one new migration, 0028**; no INSERT grant on `organizations`; no new role, dependency, service or table (so the RLS completeness lists need no new entry; confirm by running them). A migration changed after being applied locally is refused: get it right before the first apply, or add 0029 and say so.
- The function takes the user id as a parameter, so the **Go layer passes only the authenticated user** (`PrincipalOf`), never a body value; the body has exactly `legal_name` and `display_name` (strict JSON, 1 to 200 characters after trimming, no other field).
- The creator is the only owner from the first row (the last-owner rule must hold); the owner membership has no venue, no functions, no expiry.
- At most `MaxOwnedOrganizations` (default **5**, provisional, an `AuthOptions` field) active owner memberships per user; counted under an advisory lock on the user so two concurrent creations cannot both pass.
- Replay-wrapped like the other keyed writes; `TestIdempotent_EveryMutatingRouteIsWrappedOrExempt` must pass without an exemption.
- Error table, contract `x-domain-errors` and the route's responses agree (T1-AC-066); the audit coverage test (T1-AC-274) has an exerciser for `organization.create`.
- Tests first and watched red; no password-like literals; nothing committed until the user says so; `bash scripts/check.sh` exit 0.

## Review Focus
- **Function owner and FORCE RLS:** `organizations` and `memberships` force RLS and have no INSERT policy for the function's owner; 0016's definer function warns that this works only when the owner bypasses RLS (a superuser as in local development). If the production owner is bound by RLS the function would fail. State this in the migration comment and the handoff; the SQL test runs as the local owner and says so: Task 1.
- **Spoofed user id:** nothing in SQL can stop `backspin_app` from calling the function with another user's id (it is a parameter); the guarantee is that the route passes only the principal. Pin that at route level (a body field naming another user is refused) and say the SQL layer does not prevent it: Tasks 1 and 3.
- **Atomicity:** a failure after the function ran (for example an audit insert refused) leaves no organization and no membership: Task 2.
- **Concurrency of the limit:** two simultaneous creations by a user who is at the limit minus one make one organization, not two: Task 1 (advisory lock) and Task 3.
- **A user with no organizations** has an empty tenant context; the route must work for them, and after creation the next request's tenant context includes the new organization: Task 3.

---

### Task 1: migration 0028 and its SQL test

**Files:**
- Create: `backend/migrations/0028_create_organization.sql`, `backend/tests/sql/create_organization_test.sql`

**Interfaces:**
- Produces: `app.create_organization(p_user uuid, p_legal_name text, p_display_name text, p_max_owned integer) RETURNS TABLE (organization_id uuid, membership_id uuid)`; raises SQLSTATE `P0001` with message `organization_limit_reached` when the user already has `p_max_owned` active owner memberships, `22023` (invalid_parameter_value) for a blank name or an unknown or disabled user.

- [ ] **Step 1: Write the SQL test (red).** As `backspin_app` (use the file's existing role-switching pattern from `rls_organizations_test.sql`): a direct `INSERT INTO organizations` is refused; calling the function with a valid user creates one organization and exactly one active `owner` membership for that user (`venue_id` null, `functions` empty, `granted_by` = the user); blank or whitespace names, an unknown user and a `disabled` user are refused with `22023`; with `p_max_owned = 2` the third call by the same user is refused with `organization_limit_reached`, and a second user's first call still works; negative control: the same direct INSERT as the app role fails after the function exists. Add the new file to whatever list `scripts/db.sh test` walks if it needs one.
- [ ] **Step 2: Run to see it fail.** Run: `bash scripts/db.sh test` Expected: the new file fails with `function app.create_organization ... does not exist`.
- [ ] **Step 3: Write the migration.** Function `LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public`; trims names; checks the user exists and `status = 'active'`; takes `pg_advisory_xact_lock(hashtextextended(p_user::text, 0))`; counts `memberships` with `role = 'owner' AND status = 'active' AND user_id = p_user`; inserts the organization (version 1) and the owner membership (`granted_by = p_user`, `granted_at = now()`). `REVOKE ALL ... FROM PUBLIC; GRANT EXECUTE ... TO backspin_app;` and nothing to the worker or customer roles. The header comment states the owner-role caveat above and that the user id is a parameter.
- [ ] **Step 4: Apply and run.** Run: `bash scripts/db.sh migrate && bash scripts/db.sh test` Expected: all SQL files pass, including the new one. Also run the two completeness tests (`rls_customer_test.sql`, `rls_customer_actor_test.sql`): unchanged, since no table was added.

### Task 2: service and audit

**Files:**
- Create: `backend/internal/membership/organization.go`
- Modify: `backend/internal/audit/actions.go` (add `OrganizationCreate = "organization.create"`, target type `organization`, to the constants and to `Covered`), `backend/internal/payment/audit_integration_test.go` (an exerciser for it)
- Test: `backend/internal/membership/organization_integration_test.go`

**Interfaces:**
- Consumes: `app.create_organization` (Task 1).
- Produces: `type Created struct{ OrganizationID, MembershipID string }`; `func CreateOrganization(ctx context.Context, tx pgx.Tx, userID, legalName, displayName string, maxOwned int, now time.Time) (Created, error)`; `var ErrTooManyOrganizations = errors.New("membership: too many organizations")` (the existing `ErrInvalid` is used for names).

- [ ] **Step 1: Write the failing tests:** `TestCreateOrganization_MakesTheOrganizationAndTheOnlyOwnerAndTwoAuditEvents` (the user is the only active member, role owner; audit events `organization.create` and `membership.grant` exist with actor = the user and the new organization id); `TestCreateOrganization_BlankNamesAreInvalid` (`ErrInvalid`, nothing written); `TestCreateOrganization_OverTheLimitIsErrTooManyOrganizations`; `TestCreateOrganization_AFailureAfterTheFunctionLeavesNothing` (force the audit insert to fail, for example by cancelling the context or a name that makes `audit.Record` invalid, and assert no organization row and no membership); `TestCreateOrganization_WidensTheContextToTheNewOrganizationOnly` (after the call the transaction can read the new organization and cannot read another organization's rows); the audit coverage test gains `organization.create`.
- [ ] **Step 2: Run to see them fail.** Run: `go test -p 1 -count=1 ./internal/membership ./internal/payment -run 'CreateOrganization|AuditCoverage' -v` Expected: build failure (`CreateOrganization` undefined), then FAIL on the missing audit exerciser.
- [ ] **Step 3: Implement `CreateOrganization`:** validate and trim names (1 to 200 characters), call the function (map `P0001 organization_limit_reached` to `ErrTooManyOrganizations`, `22023` to `ErrInvalid`), then widen the context for this transaction only with `set_config('app.org_ids', <existing ids plus the new id>, true)` (read the current setting first; a named unexported helper, with a comment that it exists solely because the organization did not exist when the transaction began), then `audit.Record` for `organization.create` and `membership.grant` (reason "first owner of a new organization").
- [ ] **Step 4: Run again.** Expected: PASS, and the rest of `./internal/membership ./internal/audit ./internal/payment` still passes.

### Task 3: route, error table, contract

**Files:**
- Create: `backend/internal/platform/httpapi/organization_routes.go`
- Modify: `backend/internal/platform/httpapi/auth.go` (`AuthOptions.MaxOwnedOrganizations int`, default 5), the file that registers route groups (next to `registerNotificationRoutes`), `domain_errors.go`, `contracts/openapi/openapi-v1.json`
- Test: `backend/internal/platform/httpapi/organization_routes_integration_test.go`

**Interfaces:**
- Consumes: `membership.CreateOrganization`, `membership.ErrTooManyOrganizations`.
- Produces: `POST /api/v1/organizations` (any authenticated user; `Idempotency-Key` required; wrapped by `idempotent`): 201 `{"id","legal_name","display_name","role":"owner"}`; errors 400 (strict JSON), 401, 409 `ORGANIZATION_LIMIT_REACHED`, 422 validation. Error table row `{"membership.ErrTooManyOrganizations", membership.ErrTooManyOrganizations, http.StatusConflict, "ORGANIZATION_LIMIT_REACHED"}` and the same entry in `x-domain-errors`; operation `createOrganization`.

- [ ] **Step 1: Write the failing tests:** `TestOrganizationRoutes_CreateMakesTheCallerTheOwnerAndTheNextRequestSeesIt` (a user with no organization: 201; the next request's tenant context lists the new organization, shown through an existing owner-only read such as the memberships or venue list that the world offers, or a database check of `memberships`); `TestOrganizationRoutes_RetryWithTheSameKeyReplaysTheFirstAnswer` (one organization); `TestOrganizationRoutes_ABodyNamingAnotherUserOrOrganizationIsRefused` (unknown fields 400, nothing written); `TestOrganizationRoutes_BlankOrLongNamesAre422`; `TestOrganizationRoutes_TheSixthOrganizationIs409` (with the limit set to 2 in the test world); `TestOrganizationRoutes_TwoSimultaneousCreationsAtTheLimitMakeOneMore` (limit 2, user already owns 1, two requests with different keys: one 201, one 409, two owned in total); `TestOrganizationRoutes_NeedsAToken` (401). The existing wrapped-routes and contract tests must pass without exemptions.
- [ ] **Step 2: Run to see them fail.** Run: `go test -p 1 -count=1 ./internal/platform/httpapi -run 'TestOrganizationRoutes|TestIdempotent_Every|TestContract' -v` Expected: FAIL (route missing, 404 or 405), and the contract tests failing once only one of table and contract has the new code.
- [ ] **Step 3: Implement the route** per the Interfaces block: the actor is `PrincipalOf(c).UserID`; run in a transaction with `TenantContext{UserID, OrgIDs: tenant orgs}` (empty orgs are fine); map errors through `serviceFailure` with the new table row; add the contract operation, responses (201, 400, 401, 409, 422) and error entry; register the route in the same place as the other self-service routes and in the route map the wrapped-routes test reads.
- [ ] **Step 4: Run again.** Expected: PASS, including the full `httpapi` package.

### Task 4: controls, records, gate

**Files:** Modify `CHANGELOG.md`, `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`, `docs/SECURITY/AUTHORIZATION_MATRIX.md` (implementation-status note only, if the file keeps one for membership; no cell changes); Create `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-44-waiver-extension.md` (Extension 44: migration 0028, contract change, privilege-sensitive, no independent review), `docs/OPERATIONS/PHASE_1_SLICE_44_HANDOFF.md`.

- [ ] **Step 1: Controls**, each restored and diff-checked: the advisory lock removed (the concurrency tests fail, or are shown to be flaky, and the handoff says which); the limit check removed (limit tests fail); an `INSERT` grant on `organizations` added to `backspin_app` in a throw-away copy of the migration run against a scratch database only if one exists, otherwise the SQL negative control stands alone and the handoff says so (do not alter the shared local database); the route passes a body user id instead of the principal (the spoof test fails).
- [ ] **Step 2: Records:** change record, handoff (what was built; runs; controls; the owner-role caveat and the spoofed-parameter limit stated plainly; limits: no approval, no verification, no invitation, edit, suspend or MFA; a venue route (slice 30, not merged) is where the new owner would go next), changelog bullet, backlog and gate rows.
- [ ] **Step 3: Gate:** `gofmt -l backend` empty; full `go test -race -p 1 -count=1 -v ./...` (base 621; 0 failed, 0 skipped); `-count=5 -race` on `internal/membership` and the organization route tests; `bash scripts/db.sh test`; `bash scripts/check.sh` exit 0; self-review stated honestly; `wrap_up` asking to commit slice 44.
