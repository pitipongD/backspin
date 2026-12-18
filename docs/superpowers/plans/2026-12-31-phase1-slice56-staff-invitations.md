# Phase 1 Slice 56: Staff Invitations (sending side) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `POST` and `GET /organizations/{organization_id}/invitations`: record and list pending invitations bound to a verified email, with no account lookup and no definer function.

**Architecture:** Migration 0029 adds `invitations` with forced RLS (tenant policy, customer-actor deny-all, app role SELECT and INSERT only). `membership.CreateInvitation` / `ListInvitations` follow slices 44 and 46 (tenant transaction of the actor, org widened by the route's `TenantContext`, audit in the same transaction); routes follow `organization_routes.go` (create, replay-wrapped) and `member_routes.go` (list). Duplicate and cap rules are enforced in code under a per-organization advisory lock, because a unique index cannot ignore expired rows.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18, stdlib only. No new dependency.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice56-staff-invitations-design.md`

## Global Constraints
- Approved: one new migration `0029_invitations.sql`, one new table, contract change, audit action `invitation.create`, change record Extension 56 (approver and end date blank, as every record). No definer function, no accept route, no email, no cancel route, no membership revoke route.
- Never log or audit the email (C2). The audit detail holds invitation id, role, venue id and functions only. Responses never depend on whether an account exists; no `users` lookup by the invited email.
- Provisional numbers, each a named constant, listed in the change record for the owner: `MaxPendingInvitations = 50`, `InvitationsListLimit = 200`, `InvitationLifetime = 14 * 24h`.
- Shared database at migrations 0001 to 0028; `bash scripts/db.sh migrate` applies 0029 to it; no reset. One DB-using run at a time. **Side effect to disclose:** once 0029 is applied locally, `scripts/db.sh test` on `main` (which lacks 0029's classification) ends with "table invitations has row-level security but no actor-mode classification" until this branch merges.
- Commit and push only when the user asks (one commit "Phase 1 slice 56 for Troops: ..." with trailer `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`; hooks on; PR base `main`); never print or commit `.env`; no password-like literals in tests; never `git checkout` a modified file; controls that weaken code are restored from a saved copy and `diff`-verified.

## Review Focus
- Same answer for an invitee with and without an account, and for a new and a repeated pending invitation (status and body shape equal; only `id` may repeat or differ): test both.
- A non-owner must not be able to invite beyond their reach: staff at another venue, role `manager` or `owner`, a function they do not hold, or `staff.manage` unless they are a manager (ruling below). Test each.
- Expired pending invitations are ignored by the duplicate check and the cap (a repeat after expiry makes a new row); expired rows are not listed.
- Two simultaneous identical invitations make one row (advisory lock); two simultaneous invitations at 49 pending do not exceed the cap.
- The email never appears in the log output, the audit row or the replay-stored error bodies; `Idempotency-Key` replay returns the first answer and makes no second row.
- The migration keeps `invitations` denied in actor mode and unreadable and unwritable by the worker and customer roles; the table has no UPDATE or DELETE grant for the app role.
- Rulings to ledger: owners may invite role `owner` (design text "any role"); non-owner non-manager inviters may grant only functions they hold and never `staff.manage`; a repeat counts as the same only if email, role, venue and functions are all equal.

---

### Task 1: Migration 0029 and its SQL test

**Files:** Create `backend/migrations/0029_invitations.sql`, `backend/tests/sql/invitations_test.sql`; Modify `backend/tests/sql/rls_customer_actor_test.sql` (add `'invitations'` to `deny_all`).

**Interfaces:** Produces table `invitations(id uuid pk default gen_random_uuid(), organization_id uuid not null, email_normalized text not null, role text not null, venue_id uuid, functions text[] not null default '{}', status text not null default 'pending' check in ('pending','accepted','cancelled','expired'), invited_by uuid not null references users(id), created_at timestamptz not null, expires_at timestamptz not null check (expires_at > created_at))`, composite FK `(venue_id, organization_id)` to `venues`, the same `role`/`venue`/`functions` scope checks and known-functions list as `memberships`, index `(organization_id, status, expires_at)`.

- [ ] **Step 1: Write the failing SQL test** `invitations_test.sql` (rolled back): app role with tenant context inserts for its organization and reads them; refused for another organization (RLS); no UPDATE or DELETE (`insufficient_privilege`); scope check rejects `owner` with a venue, `manager` without a venue, `staff` without a venue, an unknown function, a venue of another organization; actor `customer` sees nothing and cannot insert; `backspin_worker` and `backspin_customer` have no privilege. Add `'invitations'` to `deny_all` in `rls_customer_actor_test.sql`.
- [ ] **Step 2:** Run `bash scripts/db.sh psql < backend/tests/sql/invitations_test.sql`. Expected: FAIL, relation `invitations` does not exist.
- [ ] **Step 3: Write the migration** (header comment in the style of 0028: purpose, what it does not do, forward-only): table, checks, index, `ENABLE` and `FORCE ROW LEVEL SECURITY`, policy `invitations_select` and `invitations_insert` for `backspin_app` on `organization_id = ANY (app.current_org_ids())`, restrictive `invitations_customer_actor_all` as in 0025, `GRANT SELECT, INSERT ON invitations TO backspin_app`.
- [ ] **Step 4:** `bash scripts/db.sh migrate`, then the two SQL files. Expected: both exit 0.
- [ ] **Step 5: Control:** drop the restrictive customer-actor policy from a copy of the migration run in a rolled-back transaction, and show the classification test fails; separately grant UPDATE and show `invitations_test.sql` fails. Restore, `diff`.

### Task 2: Domain functions and audit action

**Files:** Create `backend/internal/membership/invitation.go`, `backend/internal/membership/invitation_integration_test.go`; Modify `backend/internal/audit/actions.go` (+`InvitationCreate = "invitation.create"`, target type `invitation`), `backend/internal/payment/audit_integration_test.go` (coverage of the new action as slice 44 did).

**Interfaces:**
- Produces: `type Invitation struct { ID, Email, Role, VenueID string; Functions []string; Status string; CreatedAt, ExpiresAt time.Time }`; `type InvitationInput struct { Email, Role, VenueID string; Functions []string }`; `func CreateInvitation(ctx, tx pgx.Tx, actorID, organizationID string, in InvitationInput, now time.Time) (Invitation, error)`; `func ListInvitations(ctx, tx pgx.Tx, actorID, organizationID string, now time.Time) ([]Invitation, error)`; errors `ErrTooManyInvitations` (new), reuse `ErrNotFound`, `ErrForbidden`, `ErrInvalid`; constants `MaxPendingInvitations`, `InvitationsListLimit`, `InvitationLifetime`.
- Consumes: `ListMembers`'s scope derivation (factor the active-membership read into an unexported helper `actorScope(ctx, tx, actorID, organizationID, now) (found, owner bool, managerVenues, manageVenues map[string]bool, own map[string][]string, err error)` and make `ListMembers` use it, unchanged in behaviour: its existing tests must stay green).

- [ ] **Step 1: Write failing integration tests** (names as the cases in Review Focus): `TestCreateInvitation_OwnerMayInviteAnyRole`, `..._ManagerOnlyStaffOnOwnVenue`, `..._StaffManageSubsetOfOwnFunctionsNoStaffManage`, `..._NonMemberIsNotFound`, `..._MemberWithoutRightIsForbidden`, `..._InvalidInputs` (blank/overlong/invalid email, unknown role, role/venue mismatch, venue of another organization, unknown function), `..._RepeatReturnsSameRow`, `..._DifferentFunctionsMakesNewRow`, `..._ExpiredIsIgnored`, `..._CapCountsOnlyUnexpiredPending`, `..._ParallelIdenticalMakeOne`, `..._ParallelAtCapNeverExceeds`, `..._AuditRowHasNoEmail`, `TestListInvitations_ScopeAndExpiry`. Email normalization: reuse the registration normalizer (locate it in the identity package and call it; do not write a second one).
- [ ] **Step 2:** `cd backend && go test -p 1 -count=1 ./internal/membership/ -run 'Invitation'`. Expected: FAIL (undefined).
- [ ] **Step 3:** Implement `CreateInvitation` (validate input; read scope; authorize; `pg_advisory_xact_lock(hashtextextended('invite:'||organizationID,0))`; look for an unexpired pending row equal in normalized email, role, venue and sorted functions and return it; count unexpired pending, `ErrTooManyInvitations` at the cap; insert; audit `invitation.create` with detail role, venue id, functions; return) and `ListInvitations` (scope as `ListMembers`: owner all, others only their venues; unexpired pending only; ordered by `created_at desc, id`; limit). No query touches `users` by the invited email.
- [ ] **Step 4:** Same command. Expected: PASS; then `go test -p 1 -count=1 ./internal/membership/` all green (slice 46 tests unchanged).
- [ ] **Step 5: Controls**, each restored and `diff`-verified: drop the venue check in the manager path (expect the manager test to fail); drop the advisory lock (expect `ParallelIdenticalMakeOne` to fail; if it does not fail reliably, say so); drop the expiry filter in the cap count (expect the cap test to fail).

### Task 3: Routes

**Files:** Create `backend/internal/platform/httpapi/invitation_routes.go`, `invitation_routes_integration_test.go`; Modify `server.go` (register), `domain_errors.go` (+`{"membership.ErrTooManyInvitations", membership.ErrTooManyInvitations, http.StatusConflict, "INVITATION_LIMIT_REACHED"}`).

**Interfaces:** Consumes Task 2. Produces: `POST /api/v1/organizations/:organization_id/invitations` (201, body `{id, email, role, venue_id, functions, status, expires_at}`; 404 not member or bad id; 403 no right; 422 field errors `email`, `role`, `venue_id`, `functions`; 409 `INVITATION_LIMIT_REACHED`), wrapped by `idempotent(a, http.MethodPost, path, h)` and registered in `routes`; `GET` same path (200 `{invitations: [...]}`).

- [ ] **Step 1: Write failing route tests**: statuses above; the same status and body keys for an invitee with an account and one without; `Idempotency-Key` replay returns the first answer with `Idempotent-Replay: true` and leaves one row; a different body with the same key is `422 IDEMPOTENCY_KEY_REUSED`; a captured log of the whole run contains neither invited email; the body cannot name another organization or inviter (unknown fields rejected as in slice 44); list scope for owner, manager and `staff.manage` staff; the walk test `TestIdempotent_EveryMutatingRouteIsWrappedOrExempt` stays green.
- [ ] **Step 2:** `cd backend && go test -p 1 -count=1 ./internal/platform/httpapi/ -run 'Invitation|Idempotent_EveryMutating'`. Expected: FAIL (route missing, walk test names `POST /api/v1/organizations/:organization_id/invitations` only after registration; the domain-error table test fails until the contract row exists in Task 4).
- [ ] **Step 3:** Implement the two routes in `invitation_routes.go` following `organization_routes.go` and `member_routes.go` (`decodeBody`, field errors, `serviceFailure`, `database.TenantContext{UserID, OrgIDs: []string{org}}`), register in `server.go`.
- [ ] **Step 4:** Same command after Task 4 step 1 (contract row). Expected: PASS.
- [ ] **Step 5: Control:** return `exists: true/false` in the create body from a `users` lookup in a copy and show the uniform-answer test fails; restore, `diff`.

### Task 4: Contract, documents and gate

**Files:** Modify `contracts/openapi/openapi-v1.json` (two operations `createInvitation`, `listInvitations`, schemas `Invitation`, `InvitationInput`, error entry `INVITATION_LIMIT_REACHED` in `x-domain-errors`, `Idempotent-Replay` header on the POST as slice 49 did), `backend/internal/contract/contract_test.go` and `client_check_test.go` (operation and type counts), `docs/SECURITY/AUTHORIZATION_MATRIX.md` (row "Invite or revoke venue staff": invite create and list in slice 56, accept not yet, revoke not a route), `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `PHASE_1_GATE_STATUS.md`, `CHANGELOG.md`; Create `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-56-waiver-extension.md` (Extension 56: migration 0029, new table, contract change, the three provisional numbers, approver and end date blank), `docs/OPERATIONS/PHASE_1_SLICE_56_HANDOFF.md`.

- [ ] **Step 1:** Add the contract entries first and run `go test -p 1 -count=1 ./internal/contract/ ./internal/platform/httpapi/ -run 'Contract|DomainErrors'`; update only the counts that changed by exactly the two operations and their schemas and say so. Expected: PASS.
- [ ] **Step 2:** Write the documents (state: no accept yet, an invitation grants nothing, the owner tells the invitee, provisional numbers, the three rulings, the shared-database side effect).
- [ ] **Step 3: Gate:** `cd backend && gofmt -l .` empty; `go vet ./...`; `go test -race -p 1 -count=1 ./...`; `bash scripts/db.sh test`; `bash scripts/check.sh` (expect exit 0 on this branch since it carries the classification); conflict-marker grep; `git diff --name-only main` lists only this slice's files; record Go pass/fail counts from a `-v` run; then `mcp__ccd_turn__wrap_up`.

---

**Self-review:** design goals 1 to 5 map to Tasks 1 to 4; non-goals have no task; the three rulings are in Review Focus and the ledger. The risk to watch is Task 2 step 3: factoring `actorScope` out of `ListMembers` must not change its behaviour (its tests are the guard). If the registration normalizer cannot be reused without exporting it, export it and say so rather than copying it.
