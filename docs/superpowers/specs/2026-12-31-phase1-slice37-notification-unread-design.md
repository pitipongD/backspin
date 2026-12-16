# Phase 1 slice 37 (Troops): unread count and "read all" for player notifications (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice37-notification-unread`, cut from `phase1-slice35-slip-rejected-notice` (pull request 40; chain 34, 36 to 40, none merged). Requirement: T1-REQ-017 (notifications). Builds on slice 32 (in-app notifications), slice 33 (replay wrapper) and slice 35 (a fourth notification kind).

## Intent and why
A player now receives in-app notices for a confirmed booking, a reschedule, a venue cancel and a rejected slip (the last is the one they must act on within the hold). The client can list them (`GET /me/notifications`, newest first, at most 50, optional `unread=true`) and mark one read. It cannot show a badge: there is no count, and a player with more than 50 unread notices cannot tell how many there are. Clearing a list one id at a time is also a call per row. The slice 32 handoff names "unread count" as not built; "read all" is the natural pair.

## Findings from the code
- `notification_routes.go` runs both routes in the customer database role (`WithCustomerTx`): migration 0024 gives it `SELECT` on `notifications`, `UPDATE (read_at)` only, and row policies that restrict every statement to `user_id = app.current_user_id()`. A count and a bulk `UPDATE ... SET read_at` fit inside those grants and policies: **no migration, no new grant or role**.
- `idempotent.go` (slice 33) wraps the POST routes of the player and staff APIs, and `TestIdempotent_EveryMutatingRouteIsWrappedOrExempt` fails for any mutating route that is neither wrapped nor exempt. A new "read all" POST must therefore be wrapped.
- The contract test requires a mutating operation to declare a 409 or 422; slice 32 declared 422 on the read route for that reason although it is never returned.
- `notifications_user_idx` is `(user_id, created_at DESC, id)`; the row policy puts `user_id` first in every plan, so a count of one player's unread rows reads that player's rows only. There is no cleanup of old rows yet, so the number of rows per player only grows.
- The mark-one route uses `COALESCE(read_at, $now)`: marking an already-read notice keeps its first read time. The same rule is the right one for "read all".

## Goals
- `GET /api/v1/me/notifications/unread-count` answering `{"unread": N}`: the number of the caller's notifications with no `read_at`. Exact (no cap); only the caller's own rows (row policy); no other field.
- `POST /api/v1/me/notifications/read-all` (needs `Idempotency-Key`, wrapped for replay) marking every unread notification of the caller read at the server clock, answering `{"marked": N}` (N = how many changed; zero is a normal 200). Already-read rows keep their first read time. A second call marks zero.
- Contract: operations `getUnreadNotificationCount` and `markAllNotificationsRead` (the latter with 422 declared as on the read route, plus 401), `x-implemented: true`; authorization matrix status line; change record (Extension 37, no migration); handoff.

## Non-goals and anti-goals
- No delete, no archive, no "mark unread", no cleanup of old rows (that needs a delete grant and a retention decision), no push or e-mail, no filter by kind, no paging change to the list.
- Anti-goal: no way for one player to count or mark another player's notifications; the user id never appears in a request or response (T1-AC-066).
- Anti-goal: "read all" must not touch rows that arrive while it runs and are not yet committed; it acts on what the statement sees.

## Approaches
- **A. Two small routes (recommended).** A cheap count for the badge, one call to clear. Trade-off: two more operations in the contract.
- **B. Add `unread_count` to the list answer.** No new GET. Trade-off: the badge then needs the whole list with payloads (50 rows) on every poll, and a list answered with `unread=true` would return a count that equals its length at most 50, which hides the very case that motivated this.
- **C. Count and read-all only through query flags on existing routes** (`GET ...?count=true`, `POST .../read?all=true`). Trade-off: overloads one route with two shapes of answer and a mutating flag on a path that names one id; harder to guard and to describe in the contract.

I recommend A.

## Design (approach A)
- Both routes go in `notification_routes.go` next to the existing two, with `Authenticator` and `WithCustomerTx`.
- Count: `SELECT count(*) FROM notifications WHERE read_at IS NULL` (the policy supplies the owner).
- Read all: `UPDATE notifications SET read_at = $1 WHERE read_at IS NULL` in one statement; the row count is the answer. Requires the `Idempotency-Key` header checked for shape (as the other POST routes) and is registered in the replay wrapper list so a retry with the same key returns the first answer.
- Tests (integration, with the notification world used for slice 32 and the player test world): count of zero for a player with none; count after events; count ignores read rows; another player's rows are never counted; read-all marks the caller's unread only (a second player's unread stays unread); first read times of already-read rows are kept; a second read-all answers `marked: 0`; a retry with the same key replays the first answer (`marked: 2`, not 0); no token is 401; the response contains no `user_id`. Controls: count without the read filter, update without the read filter (touches read rows), update with a policy-free role is not possible so the SQL test gets an added assertion that a customer cannot update any column but `read_at` in bulk, wrapper registration removed (the slice 33 completeness test fails).
- Records: contract, authorization matrix line, change record (Extension 37), backlog and gate rows, changelog, handoff.

## Constraints
- Stdlib only; no migration, role, grant or dependency. Tests first and watched red; negative controls restored and diff-checked; `scripts/check.sh` exit 0 before wrap-up (on this branch the local database is at the same migration level, so a green run is expected and will be reported either way).

## Left to the builder
Exact SQL, response field names beyond `unread` and `marked`, and whether the list's `unread=true` limit of 50 needs a sentence in the contract description.

## Questions for approval
1. May this branch stack on the slice 35 branch (pull request against it), with no migration, and stop to ask if anything turns out to need a schema or grant change?
2. Are the two routes right: `GET /me/notifications/unread-count` answering `{"unread": N}` (exact, caller's own rows only) and `POST /me/notifications/read-all` answering `{"marked": N}`, wrapped for replay, keeping the first read time of rows already read?
3. Is the boundary right: no delete, no cleanup, no filter by kind, no change to the list route in this slice?
