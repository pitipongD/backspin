# Change record: Extend the Phase 1 entry-gate waiver to slice 49 (integration branch and replay of the nine setup writes)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; T1-REQ-005, T1-REQ-007 (idempotent writes); owner decision 6 of `PHASE_1_REVIEW_PACKAGE_5.md` (wrap all nine routes); design `docs/superpowers/specs/2026-12-31-phase1-slice49-integration-idempotent-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice49-integration-idempotent.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_49_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: chose option A with "ครอบ replay ทั้ง 9 ตัว", approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ") and the plan with three local merge commits (the request "ดำเนินการ" followed the plan that stated them). Not a signed record.
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- A branch with slices 27, 28 and 30 merged onto the slice 46 head (three local merge commits), conflicts resolved by hand.
- The nine setup POST routes are registered through `idempotent(...)` in the `add` helper of each route file; guards stay outside the wrapper.
- Contract: description and `Idempotent-Replay` header on the nine operations. Tests: `idempotent_setup_integration_test.go`.
- **No migration, role, grant, dependency or new error code.** The 24-hour window is unchanged.

## Why
The merged stack failed one test because nine writes were not replay-safe: a retried create made a second court, venue or rule, and a retried transition answered 409 instead of the first answer.

## Impact and risk
Writes that return 2xx are stored in `idempotent_responses` (already existing) for 24 hours; a client that reused one key for different requests now gets 422 `IDEMPOTENCY_KEY_REUSED` (three existing tests did this and were changed). PATCH and PUT routes of these slices are not wrapped. One merge order, resolved by the code's author; no independent review.

## Follow-up
Enter approver name and end date. The owner still decides the real merge order and whether to use this branch.
