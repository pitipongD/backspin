# Phase 1 slice 57: the invitee's side of an invitation (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice57-accept-invitation`, cut from `main` at `ec0388d` (slice 56 merged). Code, one new migration (0030), contract and change record. T1-REQ-002 ("the invitee accepts; the grant is scoped to a venue and a function set; the invitation expires"), THREAT_MODEL T-03, AUTHORIZATION_MATRIX section 4.

## Intent
Since slice 56 an organization can record who it invited, but the invitation grants nothing. This slice lets the invited person, signed in with the **verified email** the invitation names, see their own pending invitations and accept one, which creates the membership. The owner's answer to decision 2 (option A: the inviter tells the invitee outside the system) stands; nothing is sent.

## What it does
1. **Migration 0030:** two narrow policies on `invitations` for `backspin_app`, and one column grant. *(Amended during the plan: a third narrow policy, `SELECT` on `organizations` for an inviting organization, was needed to show the invitee who invited them. It is recorded as a ruling in the plan and the change record.)*
   - `SELECT` where `email_normalized` equals the verified email of the signed-in user (`app.current_user_id()` joined to `users` with `email_verified_at IS NOT NULL`).
   - `UPDATE (status)` on the same rows, only from `pending` to `accepted` (the check is in the policy, and the grant is the one column).
   - No `DELETE`, no definer function, no policy on `memberships` (see "How the membership is written").
2. **`GET /api/v1/me/invitations`** (`listMyInvitations`): the signed-in user's unexpired pending invitations, newest first, at most 50. Shows organization display name, role, venue id, functions, expiry; not the inviter's identity and not other people's email.
3. **`POST /api/v1/me/invitations/{invitation_id}/accept`** (`acceptInvitation`, replay-wrapped): one transaction, in this order: lock the invitation row; it must be pending, unexpired and addressed to the caller's verified email; mark it accepted; insert the membership with exactly the invitation's role, venue and functions (`granted_by` = the inviter); write audit `invitation.accept` (target the invitation, no email). A wrong, expired, already accepted or someone else's invitation gives the same `404`. A user who already holds that exact membership gets the invitation marked accepted and the existing membership returned (no duplicate, no error).
4. Contract operations, change record Extension 57, audit action, handoff, tests.

## How the membership is written
The accept code puts the invitation's organization into the tenant context of that one transaction and inserts through the existing `memberships_insert` policy, the way slice 44's and 15's services already do. **This is the application's trust model, not a new hole:** the organization id comes from the row the database just showed to this user, not from the request. A control proves that an invitation addressed to someone else cannot be accepted by guessing its id.

## Goals, non-goals, anti-goals
- Goals: the invite-to-membership flow works end to end for one pilot venue; the caller can only ever receive exactly what was offered.
- Non-goals: cancelling or declining an invitation; notifying anyone; re-sending; changing the 14-day lifetime; any membership revoke route (ruled out by the owner).
- Anti-goals: an account-enumeration channel (the answers for "no such invitation", "not yours" and "expired" are identical); granting anything beyond the invitation; accepting with an unverified email.

## Approaches
- **A (chosen): narrow policies, no definer function.** Avoids owner decision 1 (the production owner role, deferred), because nothing here runs as the function owner. Costs: two policies to get exactly right, tested with controls.
- **B: `app.accept_invitation` as a definer function.** One place for the checks, but under an RLS-bound owner it fails with 42501 (slice 55), so it waits for decision 1.
- **C: read side only.** Smaller, but the invitation stays useless.

## Honest limits
The pilot still depends on the inviter telling the invitee. No decline, no cancel: a mistaken invitation can only expire (14 days) or be accepted. Self-review only; slice 44's independent review is still open. The migration is applied to the shared test database, so `db.sh test` on `main` fails until this branch merges (same as slice 56); I will say so again at the end.

## Approval points
1. Scope: the invitee's list and accept routes, one new migration (0030) with two narrow policies and one column grant, no definer function, no cancel or decline; contract, change record, audit action `invitation.accept` and handoff included.
2. Rules: verified-email match only; one uniform `404` for every refusal; the membership copies the invitation exactly; an existing identical membership is returned, not duplicated; the audit event carries no email.
3. Delivery: branch from `main`, pull request base `main`, one commit only when you ask; the new migration and the contract change are approved by this answer.
