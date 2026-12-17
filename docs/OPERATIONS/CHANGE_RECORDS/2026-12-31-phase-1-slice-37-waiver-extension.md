# Change record: Extend the Phase 1 entry-gate waiver to slice 37 (unread count and read all)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; requirement T1-REQ-017 (notifications); design `docs/superpowers/specs/2026-12-31-phase1-slice37-notification-unread-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice37-notification-unread.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_37_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope B ("เลือก B เขียนเอกสารออกแบบสไลซ์ 37"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": stacked on the slice 35 branch with no migration; `GET /me/notifications/unread-count` and `POST /me/notifications/read-all` as specified; no delete, cleanup, filter by kind or change to the list) and told me to execute the plan ("ดำเนินการ").
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- `GET /api/v1/me/notifications/unread-count` answers `{"unread": N}`: an exact count of the caller's own unread notifications (no cap).
- `POST /api/v1/me/notifications/read-all` (Idempotency-Key, wrapped for replay) marks every unread notification of the caller read and answers `{"marked": N}`; rows already read keep their first read time; a second call with a new key answers 0; a retry with the same key replays the first answer.
- **No migration, role, grant or dependency**: the customer role already had `SELECT` and `UPDATE (read_at)` with row policies limiting every statement to the caller's rows. Contract updated.

## Why
A client could not show a badge (no count) and a player with more than 50 unread notices could not tell how many there were; clearing the list took one call per row.

## Impact and risk
The count scans the caller's unread rows and has no cap, and there is no cleanup of old notifications yet, so its cost grows with a player's history until a retention job exists. Read all changes only `read_at`.

## Follow-up
Enter approver name and end date; cleanup and retention of old notifications (needs a delete grant and a decision); the pull request is stacked on slice 35 (pull request 40, on 39, 38, 37, 36, 34).
