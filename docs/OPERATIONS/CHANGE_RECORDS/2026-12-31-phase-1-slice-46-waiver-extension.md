# Change record: Extend the Phase 1 entry-gate waiver to slice 46 (list the members of an organization)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; T1-REQ-002, AUTHORIZATION_MATRIX section 5 (row "Invite or revoke venue staff"), T1-AC-004, T1-AC-066; design `docs/superpowers/specs/2026-12-31-phase1-slice46-list-members-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice46-list-members.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_46_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: chose scope A ("เลือก A เขียนเอกสารออกแบบสไลซ์ 46"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": no migration; owner sees all, manager and `staff.manage` staff see their venues only, fields including email, cap 200, 404 for a non-member and 403 for a member without the right; read-only scope, stacked on slice 45), and asked to proceed ("ดำเนินการ").
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- `membership.ListMembers` and `GET /api/v1/organizations/{organization_id}/members`: active, unexpired memberships of active users, with `id`, `user_id`, `email`, `role`, `venue_id`, `functions`, `granted_at`, `expires_at`. Owner sees all; manager and staff holding `staff.manage` see only memberships on the venues where they hold that right (never owners). Ordered owner, manager, staff, venue, email; at most 200 (provisional). Contract operation `listMembers`.
- **No migration, role, grant, dependency or new error code.**

## Why
Nobody could see who belongs to an organization; the grant and revoke services have no routes, and a person needs this read before either.

## Impact and risk
Read-only. **The answer includes members' emails (personal data)**, shown only to the people named above and not written to logs (tested). A non-member gets 404 identical to an unknown organization. Cap 200 without pagination.

## Follow-up
Enter approver name and end date. Next: revoke route, and a decision on how to identify a person to add (email lookup versus invitation), which has privacy consequences.
