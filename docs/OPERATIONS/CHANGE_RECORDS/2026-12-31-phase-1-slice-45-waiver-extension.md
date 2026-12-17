# Change record: Extend the Phase 1 entry-gate waiver to slice 45 (list my organizations)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; T1-REQ-002, AUTHORIZATION_MATRIX section 5; T1-AC-066; design `docs/superpowers/specs/2026-12-31-phase1-slice45-my-organizations-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice45-my-organizations.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_45_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: chose scope A ("เลือก A เขียนเอกสารออกแบบสไลซ์ 45"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": no migration; answer limited to id, legal name, display name and roles, cap 100; read-only scope, stacked on slice 44), and asked to proceed ("ดำเนินการ").
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- `membership.MyOrganizations` and `GET /api/v1/me/organizations`: the organizations where the caller holds an active, unexpired membership, with `id`, `legal_name`, `display_name` and the distinct roles held, ordered by display name then id, at most 100 (provisional). Empty list when none. Contract operation `listMyOrganizations`.
- **No migration, role, grant, dependency or new error code.** `GET /me` is unchanged.

## Why
After slice 44 a person can create an organization but clients cannot show its name or the person's role: `GET /me` returns ids only.

## Impact and risk
Read-only; it returns only the caller's own organizations, already visible to them under row-level security. The 100 cap is provisional and has no pagination.

## Follow-up
Enter approver name and end date. Next candidates: member list, grant and revoke routes (need a way to identify a person to add), invitations.
