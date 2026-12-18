# Phase 1 slice 56: invite a person to an organization, the sending side (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice56-staff-invitations`, cut from `main` at `5e8840b`. Code, one new migration (0029), contract and change record. T1-REQ-001 and T1-REQ-002 ("owner or manager invites by a verified identifier; the invitee accepts; the grant is scoped to a venue and a function set; the invitation expires"), THREAT_MODEL T-03 (no account enumeration), DATA_CLASSIFICATION (email is C2, never logged).

## Intent
Today an organization can be created (slice 44), listed (45) and its members listed (46), but nobody can be added to it. Owner decision 2 of review package 5 is made: **an invitation bound to the invitee's verified email, delivered inside the app, with the inviter telling the invitee outside the system** (the owner accepts that for the pilot; no email service is added). This slice builds the sending side only.

## Why the slice stops before accepting
Accepting must write a membership in an organization the invitee does not belong to yet. Under row-level security that needs either a third `SECURITY DEFINER` function or a narrow policy. A definer function would add a dependency on owner decision 1 (the production owner role, ADR-015), which is deferred and now has a test showing what fails (slice 55). Whether accepting uses a policy or a function is a design question for the next slice and is not decided here. Nothing in this slice relies on a privileged owner.

## Goals
1. **Migration 0029:** table `invitations` (id, organization_id, email_normalized, role, venue_id, functions, status `pending|accepted|cancelled|expired`, invited_by, created_at, expires_at; the same scope check as `memberships`; venue must belong to the organization). Row-level security forced, tenant policy `organization_id = ANY (app.current_org_ids())`; the runtime role gets SELECT and INSERT, no UPDATE, no DELETE, no definer function; the worker and customer roles get nothing. One pending invitation per organization, email, role and venue (partial unique index). The migration is classified in the actor-mode check that already covers every row-level-security table.
2. **`POST /organizations/{id}/invitations`** (`createInvitation`): body `{email, role, venue_id?, functions?}`. Who may invite follows the matrix: an owner any role on any venue of the organization; a manager, and staff holding `staff.manage`, only `staff` on the venues where they hold that right (the scope rule of slice 46). Replay-wrapped (`Idempotency-Key`, as every write). Provisional caps: 50 pending invitations per organization; expiry 14 days (the requirement says "configured period"; both numbers are provisional and listed for the owner).
3. **The answer never says whether the email has an account** (T-03): a new invitation and a repeat of the same pending one return the same body and status; no account lookup is made; the email appears in no log and no audit row (an audit row names the invitation id, role and venue only).
4. **`GET /organizations/{id}/invitations`** (`listInvitations`): the pending, unexpired invitations the actor may see, same scope rule, cap 200, the email shown to those who may invite (the same position as slice 46 for the member list).
5. Audit action `invitation.create`; contract, change record Extension 56, handoff.

## Non-goals
Accepting, declining and listing an invitee's own invitations (next slice); cancelling an invitation (separate, later; this is not membership revocation, which the owner ruled out as an HTTP route); sending an email or any notification; new roles or functions; changing existing memberships.

## Approaches
- **A (chosen): invitation bound to a verified email, create and list first.** Smallest piece that delivers value (the owner can record who they invited) and touches no privileged path.
- **B: create, list, accept in one slice.** One round of work, but accepting forces the policy-or-function decision and a cross-tenant write in the same change as a new table.
- **C: invite by a one-time code instead of an email.** No personal data stored, but anyone holding the code could accept; it does not match "verified identifier".

## Honest limits
Until accepting exists, an invitation grants nothing. The pilot depends on the owner telling the invitee. Caps and expiry are provisional. The inviter learns whether the invitee has an account only by the invitee failing to see the invitation later, not from the API. Self-review only; slice 44's independent review is still open.

## Approval points
1. Scope: create and list invitations, one new migration (0029) with its table and policy, no definer function, no accept route; the contract, change record, audit action and handoff included.
2. Rules: who may invite as stated above; uniform answer (no account lookup, no email in logs or audit); provisional caps 50 pending / 200 listed and 14-day expiry, listed for the owner.
3. Delivery: branch from `main`, pull request base `main`, one commit only when you ask; the new migration, the table and the contract change are approved by this answer.
