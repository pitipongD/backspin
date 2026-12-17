# Phase 1 slice 33 (Troops): idempotent replay for write routes (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice33-idempotent-replay`, cut from `phase1-slice32-player-notifications` (pull request 37; chain 34, 36, 37, none merged). Requirement: T1-AC-066 area (Idempotency-Key on mutating routes; contract rule that mutating operations declare 409 or 422).

## Intent and why
Every mutating route requires an `Idempotency-Key`, but only the player hold (`booking.Create`) honours it. The other routes check the header's shape and run the request again. A player or clerk whose network drops after the server committed will retry, and gets a second effect or a different answer: a second blackout, a second refund request, a lost list of cancelled bookings (the slice 31 handoff calls this out). The goal is that a retry with the same key and the same body returns the first answer and does nothing.

## Findings from the code
- `idempotency_keys` exists (migration 0009) but is organization-scoped, stores only a `response_ref` text, and the API role can insert and select, not update or delete. `booking.Create` uses it with the booking id as the reference and rebuilds the answer from the booking. That works for a resource that can be re-read, not for an answer made of several parts.
- Eleven handlers call `idempotencyKey(c)`: blackout create and lift, four player writes (hold, payment intent, slip, cancel), five staff writes, and the notification mark-read added in slice 32. Hold is already covered; mark-read is harmless to repeat.
- A player's organization is only known after the route resolves the court or booking, so a wrapper cannot fill `organization_id` before the handler runs. That is why the existing table does not fit a generic wrapper.
- Reuse with a different body already has an error row: 422 `IDEMPOTENCY_KEY_REUSED`.

## Goals
- Same user, same route, same key, same body: the stored status and body come back byte for byte, with header `Idempotent-Replay: true`, and nothing is written again.
- Same key, different body or different route: 422 `IDEMPOTENCY_KEY_REUSED`.
- Two requests with the same key at the same moment run one after the other, so the second one replays.

## Non-goals and anti-goals
- No change to the services or to what any route does the first time.
- No replay of failures: only 2xx answers are stored, so a retry after a 4xx or 5xx is evaluated again (a rejected request that is fixed and retried must not be stuck).
- No cleanup job and no expiry in this slice. Anti-goal: a stored answer must never be shown to another user.
- No cross-user or cross-organization lookup; no new role.

## Approaches
- **A. Wrapper around each handler, own table, own transaction (recommended).** A new table `idempotent_responses` keyed by user, route and key hash holds the request hash, status and body. A wrapper takes a per-key advisory lock in a short transaction, looks the key up, runs the handler if absent, stores a 2xx answer, and commits. One piece of code for ten routes. Trade-off: the handler's own transaction commits before the answer is stored, so a crash between the two leaves a committed effect with no stored answer and a retry would repeat it. That window is a few milliseconds.
- **B. Store inside each handler's transaction.** Atomic, no window. Trade-off: ten handlers change, each in a different transaction mode (tenant, actor, customer), and the answer must be built inside the transaction. More code, more risk of mistakes per route.
- **C. Reuse `idempotency_keys` and rebuild answers from resources.** No migration. Trade-off: does not work for answers made of several parts (closure results), needs the organization up front, and a per-route rebuild.

I recommend A: it fixes the duplicate-effect problem for every route at once, and the crash window is small and written down.

## Design (approach A)
- Migration 0025: `idempotent_responses(id, actor_id uuid, scope text, key_hash text, request_hash text, status smallint, body jsonb, created_at)`, unique `(actor_id, scope, key_hash)`, row level security by `actor_id = app.current_user_id()`, grants INSERT and SELECT to `backspin_app`, nothing else, no update or delete, no new role. `scope` is the method and route pattern; `key_hash` and `request_hash` are SHA-256 of the key and of the method, path and body.
- A wrapper `idempotent(a, handler)` in `httpapi`, applied where the routes are registered: validates the key shape (as now), opens a transaction that sets the user id and takes `pg_advisory_xact_lock` on the hash of actor, scope and key, reads the row; same request hash: send the stored answer; other hash: 422; none: run the handler, and if it answered 2xx insert the row; commit and send.
- The wrapper holds the lock while the handler runs on its own connection from the same pool, so the pool must have a spare connection per concurrent keyed request (checked by a test with a small pool).
- Routes covered: blackout create and lift, payment intent, slip, player cancel, and the five staff writes. Not wrapped: hold (`booking.Create` already does it, and the two must not conflict) and mark-read (repeat is harmless, first read time kept).
- Contract: header `Idempotent-Replay` on 2xx of covered operations; 422 `IDEMPOTENCY_KEY_REUSED` declared where missing.

## Constraints
- One migration (0025) needs approval (CLAUDE.md). Anything beyond it, or a new role or grant on another table: stop and ask.
- No new dependency; stdlib and existing packages only.
- Tests: written first and watched red; real database; negative controls restored and diff-checked; `scripts/check.sh` exit 0 before wrap-up.

## Left to the builder
Names of helper functions, how the body is stored (bytes as jsonb text), how the wrapper captures status and body from Fiber, how the advisory lock key is derived from the hash.

## Questions for approval
1. May I add migration 0025 (the table above, `backspin_app` INSERT and SELECT only, no new role), and stack this branch on the slice 32 branch with the pull request against it?
2. Is the scope right: the ten routes listed (not hold, not mark-read), only 2xx answers stored, a retry after a failure re-evaluated, and the small crash window accepted and written in the handoff?
3. May stored answers be kept without expiry or cleanup in this slice (a key can never be reused with a different request for that user and route), with the cleanup job left for a later slice?
