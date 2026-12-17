# Change record: Extend the Phase 1 entry-gate waiver to slice 50 (replay of PATCH and PUT writes)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; T1-REQ-005, T1-REQ-007 (idempotent writes); continues slice 49 and owner decision 6 of `PHASE_1_REVIEW_PACKAGE_5.md`; design `docs/superpowers/specs/2026-12-31-phase1-slice50-patch-put-replay-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice50-patch-put-replay.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_50_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: chose option A ("เลือก A เขียนเอกสารออกแบบสไลซ์ 50"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ") and said "ดำเนินการ" for the plan. Not a signed record.
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- `PATCH /courts/{id}`, `PUT /courts/{id}/operating-hours` and `PATCH /venues/{id}` go through the replay wrapper (the `add` helpers wrap POST, PATCH and PUT).
- The walk test covers every write method except GET, HEAD and OPTIONS.
- Contract: description and `Idempotent-Replay` header on the three operations. `AUTHORIZATION_MATRIX.md`: one stale sentence corrected.
- **No migration, role, grant, dependency or new error code.** The 24-hour window is unchanged.

## Why
A retried venue edit answered 409 instead of the first answer; a retried hours replacement hit a database conflict; a retried court edit audited twice.

## Impact and risk
Same as slice 49: 2xx answers are stored for 24 hours; a client that reuses one key for different requests now gets 422 `IDEMPOTENCY_KEY_REUSED` (one existing test did this and was changed). Stacked on the integration candidate of slice 49; one merge order; no independent review.

## Follow-up
Enter approver name and end date.
