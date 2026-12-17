# Phase 1 slice 33 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice33-idempotent-replay`, **stacked on `phase1-slice32-player-notifications`** (pull request 37, itself on 36 and 34; none merged); its pull request targets the slice 32 branch. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-33-waiver-extension.md` (Extension 34). Design: `docs/superpowers/specs/2026-12-31-phase1-slice33-idempotent-replay-design.md`. Plan: `docs/superpowers/plans/2026-12-31-phase1-slice33-idempotent-replay.md`. Nothing committed or pushed when this was written.

## What was built
- **Migration 0025** `idempotent_responses` (applied to the **local database only**): unique `(actor_id, key_hash)`, status 200-299, body as bytes, row level security forced; `backspin_app` SELECT and INSERT on own rows; denied in actor mode; no access for worker and customer roles; no update or delete. No new role.
- **`idempotent(a, method, path, h)`** (`httpapi/idempotent.go`): after authentication and the function guard. In its own short transaction it takes an advisory lock on actor and key, looks the key up, and either replays (same request hash; header `Idempotent-Replay: true`), refuses (another method, path or body: 422 `IDEMPOTENCY_KEY_REUSED`) or runs the handler and stores a 2xx answer.
- **Wrapped (14):** blackout create and lift; payment verify and reject; check-in, complete, no-show, reschedule; refund approve, reject, complete; payment intent; slip; player cancel. **Not wrapped:** the hold (`booking.Create` keeps its own key table), mark-read, `/auth/*`. A test walks the served routes and names any other POST that is not wrapped, so a route added later (court setup, price, venue routes of other pull requests) fails until it is wrapped or listed.
- Contract: header `Idempotent-Replay` on the 2xx of the 14 operations, 422 declared, descriptions.
- Tests: 10 new in `httpapi` (3 blackout, completeness, player cancel, staff check-in, simultaneous, failed first request, other user, permission removed), 1 SQL file; 3 existing tests changed.

## Verified by actual runs (2026-12-31)
- `go test -race -p 1 -count=1 -v ./...` exit 0: **556 top-level passed (546 on the slice 32 base plus 10 new), 0 failed, 0 skipped**, 22 packages ok. 21 SQL test files. `-count=5 -race` on httpapi and contract: exit 0. `bash scripts/check.sh` exit 0 ("all local checks passed").
- Controls, each restored and diff-checked, that failed the intended tests: SQL (UPDATE granted, select policy open, insert policy open, worker SELECT granted); wrapper (lookup skipped, request hash ignored, header not set, store skipped, advisory lock removed, failures stored too, wrapper placed before the guard); registration (wraps removed: the completeness test named eleven routes).
- **Not pinned (did not fail):** looking the key up without the actor in the SQL (row level security already hides other users' rows, so the SQL test pins it, not the Go test); a small connection pool (no test builds one: the wrapper holds one connection while the handler uses another, so a pool of one deadlocks; not tested).
- First attempts that did not work: the first control build failed on an unused import (redone with the import kept); the completeness test's control passed nothing until the import was kept.

## Existing tests changed (they reused one key for different requests, or expected a second run)
1. `TestBlackouts_IntervalGuards`: one key per request.
2. `TestLifecycleRoutes_CheckInCompleteAndNoShow`: complete and no-show used the check-in key; each now has its own.
3. `TestPlayerCancel_AfterTheStartIs409ButARepeatKeepsItsAnswer`: the repeat with the same key is now the first answer including the refund breakdown; a new key keeps the service's own answer (no breakdown).
4. `TestStaffReschedule_MovesAConfirmedBookingAndAudits`: the retry with the same key is byte-identical; the service's own no-op is checked with a new key.

## Rulings made while building
1. Unique key is `(actor_id, key_hash)`, not the triple of the design, so the same key on another route is 422 as the design's goal says.
2. The body is stored as bytes (not jsonb) so the replay is byte for byte.
3. Only POST is wrapped on the blackout `add` helper (it also registers GET); the wrapper itself rechecks the key shape.
4. The wrapper records covered routes in a package-level set for the completeness test.

## Not built, not verified
- **Crash window:** the handler commits before the answer is stored; a crash between the two repeats the effect on a retry. Fix later by storing inside the handler's transaction.
- **No expiry or cleanup:** stored answers stay; a key can never be reused for another request by the same user. A cleanup job needs a worker delete grant (not given).
- **Held connection:** every keyed request keeps one connection idle in transaction while the handler runs; a statement or idle timeout on the database would cut it.
- **Not verified:** no independent review (self-review by the author); behaviour under real network retries; the pull request is stacked and cannot merge before pull requests 34, 36 and 37.
- **Migration** is applied to the local database only; a deployment must run 0025.

## Decisions that can force rework
Whether the window is acceptable once refunds are real money; retention of stored answers; moving the key into the handler transactions (approach B of the design).
