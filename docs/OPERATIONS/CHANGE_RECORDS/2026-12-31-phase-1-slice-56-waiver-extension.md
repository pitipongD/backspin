# Change record: Extend the Phase 1 entry-gate waiver to slice 56 (invite a person to an organization, sending side)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; T1-REQ-002, AUTHORIZATION_MATRIX section 4 (row "Invite or revoke venue staff"), T1-AC-004; owner decision 2 of package 5 (how to identify a person: option A); design `docs/superpowers/specs/2026-12-31-phase1-slice56-staff-invitations-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice56-staff-invitations.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_56_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: decision 2 answered "เลือก A แจ้งผู้ถูกเชิญเองได้" (an invitation is bound to the invitee's verified email and delivered in the application; the inviter tells the invitee outside the system; no email service), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": a new migration and table, the sending side only, a contract change), and chose native execution ("Native").
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- **Migration 0029:** table `invitations` (organization, normalized email, role, venue, functions, status, inviter, created and expiry times), row-level security forced, a restrictive actor-mode policy, `SELECT` and `INSERT` policies for the organization's members, `GRANT SELECT, INSERT` to `backspin_app` only (no `UPDATE`, no `DELETE`; nothing for the worker or customer role). **No new role, no function, no extension, no dependency.**
- `membership.CreateInvitation`, `membership.ListInvitations`; `POST` and `GET /api/v1/organizations/{organization_id}/invitations` (`createInvitation`, `listInvitations`); audit action `invitation.create`; domain error `INVITATION_LIMIT_REACHED` (409). `POST` is replay-wrapped.
- Who may invite: an owner any role (including `owner`) on any venue; a manager `staff` on their venues, any known function; staff holding `staff.manage` `staff` on their venue with functions they hold themselves, never `staff.manage`. Non-members get 404, other members 403.
- **An invitation grants nothing.** There is no accept, cancel, revoke or email sending in this slice.

## Rulings and provisional numbers (the owner's to change)
- At most **50** unexpired pending invitations per organization; list limit **200**; an invitation lasts **14 days** (T1-REQ-002 says "configured period").
- A repeat counts as the same invitation only if email, role, venue and functions are all equal; it is answered with the existing row and writes nothing.
- Duplicate and cap checks run in code under a per-organization advisory lock, because a unique index cannot ignore expired rows.
- Owners may invite role `owner` (the design said "any role").

## Why
Decision 2 is answered, and nobody could bring a second person into an organization: the grant service has no route and there was no way to name a person who has no account yet.

## Impact and risk
- **Personal data:** the invited email is stored and shown to the owner, managers and `staff.manage` staff who may see the invitation; it is not logged and not written to the audit event (tested). The answer to a create does not reveal whether the email has an account (nothing looks it up).
- The shared database already has migration 0029 applied; until this branch is merged, `scripts/db.sh test` on `main` fails because `invitations` is not classified in the actor-mode test of `main`.
- Accepting an invitation will need either a policy letting a signed-in user read invitations addressed to their verified email, or a definer function; that is tied to the deferred decision 1 (production owner role, ADR-015) and is a later slice.

## Follow-up
Enter approver name and end date. Next slices: the invitee's side (list mine, accept), cancelling an invitation (not a membership route), a notification path if the owner later wants one.
