# Phase 1 slice 37 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice37-notification-unread`, **stacked on `phase1-slice35-slip-rejected-notice`** (pull request 40, on 39, 38, 37, 36, 34; none merged); its pull request targets the slice 35 branch. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-37-waiver-extension.md` (Extension 37). Design: `docs/superpowers/specs/2026-12-31-phase1-slice37-notification-unread-design.md`. Plan: `docs/superpowers/plans/2026-12-31-phase1-slice37-notification-unread.md`. Nothing committed or pushed when this was written.

## What was built
- `GET /api/v1/me/notifications/unread-count` → `{"unread": N}`: `SELECT count(*) FROM notifications WHERE read_at IS NULL` in the customer role (the row policy supplies the owner); exact, no cap.
- `POST /api/v1/me/notifications/read-all` → `{"marked": N}`: `UPDATE notifications SET read_at = $now WHERE read_at IS NULL`, wrapped by the slice 33 replay (`idempotent`), so a retry with the same key replays the first answer.
- Contract: `getUnreadNotificationCount`, `markAllNotificationsRead` (422 declared for the shared rule, never returned). No migration (21 SQL files as before). Tests: 7 new in `httpapi`; no existing test changed.

## Verified by actual runs (2026-12-31)
- `go test -race -p 1 -count=1 -v ./...` exit 0: **587 top-level passed (580 on the slice 35 base plus 7 new), 0 failed, 0 skipped**, 22 packages ok. `-count=5 -race` and `bash scripts/check.sh` results are in the wrap-up of this build.
- Controls, each restored and diff-checked, that failed the intended tests: count without the unread filter; update without the unread filter; the POST not wrapped (the retry test and the slice 33 completeness test failed); count capped at 50.
- The first version of the "not wrapped" control did not build (a bracket); it was redone with an identity function and then failed as intended.

## Rulings made while building
1. The existing mark-one route is exempt from replay (its answer does not change on a retry); read all is **wrapped**, because its answer (`marked`) would change from N to 0 on a retry and a client that lost the first response would be misled.
2. The count is exact and uncapped, as approved; its cost grows with a player's history until a cleanup exists (change record, impact).

## Not built, not verified
- **Not built:** delete, cleanup and retention of old notifications, a filter by kind, a change to the list route (still cut at 50), a push or e-mail channel.
- **Not verified:** no independent review (self-review by the author); the count's cost on a very large history (not measured); the pull request is stacked and cannot merge before pull requests 34, 36, 37, 38, 39 and 40.

## Decisions that can force rework
A retention rule for notifications (and the delete grant it needs); a cap on the count if histories grow.
