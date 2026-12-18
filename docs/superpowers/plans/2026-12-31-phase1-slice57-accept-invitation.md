# Phase 1 Slice 57: The Invitee's Side of an Invitation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A signed-in user with a verified email sees their own pending invitations and accepts one, which creates exactly the membership the invitation offers.

**Architecture:** Migration 0030 adds three narrow read/update policies and one column grant (no definer function, no policy on `memberships`). `membership.ListMyInvitations` and `membership.AcceptInvitation` run in the caller's tenant transaction; accept widens `app.org_ids` inside the transaction to the organization of the row the database just showed to this user (the same `set_config` widening `CreateOrganization` already does, `organization.go:76`), then inserts through the existing `memberships_insert` policy. Routes `GET /me/invitations` and `POST /me/invitations/:invitation_id/accept` (replay-wrapped).

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18, stdlib only. No new dependency.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice57-accept-invitation-design.md`

## Global Constraints
- Approved: one new migration `0030_invitee_policies.sql`, contract change, audit action `invitation.accept`, change record Extension 57 (approver and end date blank). No definer function, no decline or cancel, no membership revoke route, no email.
- **Ruling 1 (differs from the design's count of policies):** the design said two policies. The invitee's list must show the organization's display name, and `organizations_select` only shows an organization to its members, so a **third** narrow policy is needed: `SELECT` on `organizations` for rows named by a pending invitation addressed to the caller. Nothing else about the organization is added; the code selects `display_name` only. This is said again in the change record and the final message.
- **Ruling 2:** expiry cannot be enforced in a policy (the policy has no application clock); it is enforced in code with the injected `now`, as in slice 56. Policies enforce only the addressee and `pending` to `accepted`.
- Verified email = `users.email_verified_at IS NOT NULL` and `users.email_normalized` equal to the invitation's `email_normalized`. The `users` table has no row-level security, and `backspin_app` can already read it.
- Every refusal (no such invitation, not addressed to the caller, expired, already accepted, unverified email) is the same `404`. No `users` lookup by anyone else's email. The email never appears in logs, audit rows or replay-stored bodies.
- The membership copies the invitation exactly (role, venue, functions); `granted_by` = the inviter; no expiry on the membership. If the caller already holds an identical active membership (the `memberships_one_active` unique index), the invitation is still marked accepted and the existing membership id is returned.
- Shared database at 0001 to 0029; `bash scripts/db.sh migrate` applies 0030; no reset. One DB-using run at a time. **Disclose:** until this merges, `scripts/db.sh test` on `main` may fail on 0030 only if a SQL test there enumerates policies (expected: it does not; check and report).
- Commit and push only when the user asks (one commit "Phase 1 slice 57 for Troops: ..." with trailer `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`; hooks on; PR base `main`); never print or commit `.env`; no password-like literals in tests; never `git checkout` a modified file; controls restored from saved copies and `diff`-verified.

## Review Focus
- An invitation addressed to someone else cannot be read, accepted or probed by id (same `404`, same body, same timing class) — test with a second user.
- An unverified email never matches, even when the string equals; a verified user with different case or spacing matches through the normalized form.
- Accepting copies role, venue and functions exactly and cannot be widened by the request body (the route takes none; a body is refused).
- Expired, already accepted and repeated accepts: expired is `404`; a second accept of the same invitation is `404`; two simultaneous accepts make one membership (row lock) and one succeeds.
- Accepting twice from a retry with the same `Idempotency-Key` replays the first answer.
- The invitee can read nothing about an organization beyond the ones that invited them, and nothing about other people's invitations; the UPDATE policy allows only `pending` to `accepted` on `status` (other columns and other transitions fail).
- Audit `invitation.accept` has the inviter-free detail (invitation id, role, venue, functions, membership id) and no email.

---

### Task 1: Migration 0030 and its SQL test

**Files:** Create `backend/migrations/0030_invitee_policies.sql`, `backend/tests/sql/invitee_policies_test.sql`.

**Interfaces:** Produces policies `invitations_invitee_select` (SELECT, `backspin_app`: `email_normalized = (SELECT u.email_normalized FROM users u WHERE u.id = app.current_user_id() AND u.email_verified_at IS NOT NULL)`), `invitations_invitee_update` (UPDATE, `backspin_app`: USING the same condition and `status = 'pending'`, WITH CHECK the same condition and `status = 'accepted'`), `organizations_invitee_select` (SELECT on `organizations`, `backspin_app`: `id IN (SELECT organization_id FROM invitations WHERE status = 'pending')` — evaluated under the invitee select policy, so only the caller's rows); and `GRANT UPDATE (status) ON invitations TO backspin_app`. The existing restrictive customer-actor policy still applies.

- [ ] **Step 1: Write the failing SQL test** (rolled back, same shape as `invitations_test.sql`): a user with a verified email sees only invitations addressed to that email; an unverified user with the same email sees none; the user can move their own pending invitation to accepted; cannot set `cancelled`, cannot go back to `pending`, cannot change `role` or `email_normalized` (privilege error), cannot touch another user's invitation (0 rows), cannot DELETE; the user can read the inviting organization and no other; as the customer actor everything is denied.
- [ ] **Step 2:** `bash scripts/db.sh psql < backend/tests/sql/invitee_policies_test.sql`. Expected: FAIL (the invitee sees no rows).
- [ ] **Step 3: Write the migration** (header: purpose, what it does not do, forward-only, ruling 1 and 2 above).
- [ ] **Step 4:** `bash scripts/db.sh migrate`, run the new file and `invitations_test.sql` and `rls_customer_actor_test.sql`. Expected: all exit 0. Controls in rolled-back transactions: drop `email_verified_at IS NOT NULL` from the select policy (unverified test fails); widen the update `WITH CHECK` (the `cancelled` test fails).

### Task 2: `membership.ListMyInvitations` and `membership.AcceptInvitation`

**Files:** Create `backend/internal/membership/invitee.go`, `backend/internal/membership/invitee_integration_test.go`; Modify `backend/internal/audit/actions.go` (`InvitationAccept = "invitation.accept"`, target type `invitation`), `backend/internal/payment/audit_integration_test.go` (exerciser), `backend/internal/platform/testdb/testdb.go` only if cleanup needs it.

**Interfaces:**
- Produces `type MyInvitation struct { ID, OrganizationID, OrganizationName, Role, VenueID string; Functions []string; CreatedAt, ExpiresAt time.Time }`; `func ListMyInvitations(ctx, tx pgx.Tx, userID string, now time.Time) ([]MyInvitation, error)` (unexpired pending, newest first, `MyInvitationsLimit = 50`); `type Accepted struct { MembershipID, OrganizationID, Role, VenueID string; Functions []string }`; `func AcceptInvitation(ctx, tx pgx.Tx, userID, invitationID string, now time.Time) (Accepted, error)`; `ErrInvitationNotFound` is `ErrNotFound`.
- Consumes the tenant tx of the caller (user id set, any org ids); widens `app.org_ids` inside accept.

- [ ] **Step 1: Write failing integration tests** (harness `newHarness`, `h.world`, helpers from slice 56): list shows only the caller's own, with organization name; none for an unverified user; none after expiry; accept creates the exact membership (role, venue, functions, `granted_by` = inviter) and marks accepted; repeat accept `ErrNotFound`; another user's id `ErrNotFound`; expired `ErrNotFound`; unknown and malformed ids `ErrNotFound`; an identical existing membership: invitation accepted, same membership id returned, one active row; two parallel accepts: one success, one `ErrNotFound`, one membership; audit row has the action, the membership id, no email; accepting does not widen the caller's other organizations (their context is not left widened after the transaction — a second transaction sees only its own).
- [ ] **Step 2:** `cd backend && go test -p 1 -count=1 ./internal/membership/ -run 'MyInvitations|AcceptInvitation'`. Expected: FAIL to compile (undefined).
- [ ] **Step 3: Implement** `ListMyInvitations` (join `organizations` for `display_name`; the policies do the addressee filtering, the code adds `status = 'pending' AND expires_at > now`) and `AcceptInvitation`: `SELECT ... FROM invitations WHERE id = $1 AND status = 'pending' AND expires_at > $2 FOR UPDATE` (no row: `ErrNotFound`); widen `app.org_ids` with the invitation's organization; `UPDATE invitations SET status = 'accepted' WHERE id = $1`; insert the membership with `ON CONFLICT DO NOTHING` on the active-unique index and read the existing id on conflict; `audit.Record` action `invitation.accept`. All in the caller's transaction.
- [ ] **Step 4:** Run the package. Expected: PASS. Controls (restore from saved copy, `diff`): drop the expiry filter; drop `FOR UPDATE` (the parallel test fails); copy `functions` from the request instead of the row is not possible by construction, so instead make the insert use the wrong role (the exact-copy test fails); drop the `ON CONFLICT` handling (the duplicate test fails).

### Task 3: Routes

**Files:** Create `backend/internal/platform/httpapi/invitee_routes.go`, `backend/internal/platform/httpapi/invitee_routes_integration_test.go`; Modify `server.go` (register), nothing in `domain_errors.go` (no new domain error).

**Interfaces:** Produces `GET /api/v1/me/invitations` (`{"invitations":[{id, organization_id, organization_name, role, venue_id, functions, created_at, expires_at}]}`) and `POST /api/v1/me/invitations/:invitation_id/accept` (no body; any body is refused 400; 200 with `{membership_id, organization_id, role, venue_id, functions}`; every refusal 404; replay-wrapped with `idempotent`).

- [ ] **Step 1: Write failing route tests:** full flow (owner invites by slice 56's route, the invitee signs in with a verified email, lists, accepts, then `GET /me/organizations` and the member list show the new membership); another signed-in user gets 404 for the same id and an identical body; unverified-email account gets an empty list and 404; expired 404; second accept 404; same `Idempotency-Key` replays with `Idempotent-Replay: true` and one membership; no token 401; a body is 400; the email absent from the captured log; the walk test (`TestIdempotent_EveryMutatingRouteIsWrappedOrExempt`) names the new POST until it is wrapped.
- [ ] **Step 2:** Run `go test -p 1 -count=1 ./internal/platform/httpapi/ -run 'Invitee|Idempotent_EveryMutating'`. Expected: FAIL.
- [ ] **Step 3: Implement** the two handlers following `my_organizations_routes.go` (tenant context from `TenantOf(c)`; uuid check on the path id, malformed is 404) and register them in `server.go`.
- [ ] **Step 4:** Run. Expected: PASS. Controls: remove the `idempotent` wrapper (walk test and replay test fail).

### Task 4: Contract, documents and gate

**Files:** Modify `contracts/openapi/openapi-v1.json` (`listMyInvitations`, `acceptInvitation`, shared schemas by value as in slice 56, `Idempotent-Replay` header copied from an existing 2xx), `docs/SECURITY/AUTHORIZATION_MATRIX.md` (note), `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`, `CHANGELOG.md` (under `### Added`); Create `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-57-waiver-extension.md`, `docs/OPERATIONS/PHASE_1_SLICE_57_HANDOFF.md`.

- [ ] **Step 1:** Contract entries; run `go test -p 1 -count=1 ./internal/contract/ ./internal/platform/httpapi/`. Expected: PASS (counts are computed).
- [ ] **Step 2:** Documents: what changed, rulings 1 and 2, no decline or cancel, the owner tells the invitee, the shared-database side effect, `db.sh test` effect on `main` (checked, not assumed).
- [ ] **Step 3: Gate:** `gofmt -l .` empty; `go vet ./...`; `go test -race -p 1 -count=1 ./...`; `bash scripts/db.sh test`; `bash scripts/check.sh` (expect exit 0; the first run of slice 56 failed on the audit exerciser and on `rls_customer_test.sql`, so look at those first); conflict-marker grep; `git diff --name-only main` lists only this slice's files; Go counts from a `-v` run; then `mcp__ccd_turn__wrap_up`.

---

**Self-review:** design points 1 to 3 map to Tasks 1 to 4; non-goals have no task. The one deviation from the approved design is ruling 1 (a third policy), disclosed above and in the change record. Risk: Task 1's `organizations` policy subquery reads `invitations` under RLS; if PostgreSQL reports recursion, replace it with a `STABLE` helper `app.invited_org_ids()` that is not `SECURITY DEFINER` and say so in the ledger before continuing.
