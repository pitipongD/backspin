# Change record: Extend the Phase 1 entry-gate waiver to slice 57 (the invitee's side of an invitation)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md` and Extension 56; T1-REQ-002, AUTHORIZATION_MATRIX section 4, THREAT_MODEL T-03; owner decision 2 of package 5 (option A); design `docs/superpowers/specs/2026-12-31-phase1-slice57-accept-invitation-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice57-accept-invitation.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_57_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: chose the narrow-policy approach ("เลือก A แล้ว merge #61 ก่อน"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": invitee list and accept routes, a new migration 0030 with narrow policies and a column grant and no definer function, no cancel or decline, the contract change), and chose native execution ("Native"). **The design named two policies; three were needed (see below). That addition was not in the approved text and is disclosed here for the owner to confirm.**
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- **Migration 0030:** policies for `backspin_app`: `invitations_invitee_select`, `invitations_invitee_update` (pending to accepted only, same addressee condition) and `organizations_invitee_select` (an organization is readable by a person who has a pending invitation from it); `GRANT UPDATE (status) ON invitations`. No definer function, no policy on `memberships`, no DELETE, no new role, no dependency.
- `membership.ListMyInvitations`, `membership.AcceptInvitation`; `GET /api/v1/me/invitations` (`listMyInvitations`) and `POST /api/v1/me/invitations/{invitation_id}/accept` (`acceptInvitation`, replay-wrapped, no body); audit action `invitation.accept`.
- Accepting creates the membership the invitation offers (role, venue, functions copied, no expiry, `granted_by` = the inviter). The organization is widened into that one transaction from the invitation row the database showed to the caller, then the membership is written through the existing `memberships_insert` policy.

## Rulings
- **Third policy (organizations).** Without it the invitee sees an invitation but not who sent it, because `organizations_select` shows an organization to its members only. At SQL level the invitee can read the whole row of an inviting organization; the application selects `display_name` only. Cost if wrong: the legal name is readable by anyone the organization invites.
- **Expiry is checked in code**, not in a policy (a policy has no application clock). The policies check only the addressee and the `pending` to `accepted` move.
- **Same exact membership already held:** the invitation is marked accepted and the existing membership is returned unchanged (its functions are not altered, even if the invitation offered different functions). Cost if wrong: an invitation can be consumed without widening an existing member's functions.
- **One 404 for every refusal**, including "unverified email" and "already accepted".
- The existing `invitations_test.sql` assertion "no UPDATE for the app role" was replaced by "UPDATE only of `status`, never of another column, and nothing is changed on a row not addressed to the caller".

## Why
Slice 56 let an organization record an invitation, but it granted nothing. Without this slice the pilot cannot bring a second person into an organization.

## Impact and risk
- **Personal data:** the caller sees only their own invitations; the email is not logged and not written to the audit event (tested).
- **Trust model:** like slices 15 and 44, the application decides which organization is in the context; a bug there could write a membership into the wrong organization. A test with a second user and a control (wrong role copied) cover the likely mistakes.
- **No decline, no cancel**, and no email: a mistaken invitation can only expire (14 days) or be accepted.
- The shared database already has 0030. **`scripts/db.sh test` on `main` now fails** in `invitations_test.sql` (it still asserts that the app role cannot update an invitation, which 0030 changes on purpose) until this branch merges; no new table, so no classification failure.

## Follow-up
Enter approver name and end date. Possible next slices: cancel and decline, a notification path, independent review of slices 44 to 57.
