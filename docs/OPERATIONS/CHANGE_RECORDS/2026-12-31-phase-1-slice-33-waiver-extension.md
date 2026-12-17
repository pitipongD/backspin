# Change record: Extend the Phase 1 entry-gate waiver to slice 33 (idempotent replay for write routes)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; requirement area T1-AC-066 (Idempotency-Key on mutating routes); design `docs/superpowers/specs/2026-12-31-phase1-slice33-idempotent-replay-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice33-idempotent-replay.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_33_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope A ("เลือก A เขียนเอกสารออกแบบสไลซ์ 33"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": migration 0025 allowed and stacked on the slice 32 branch; ten-plus routes in scope, only 2xx stored, crash window accepted; no expiry or cleanup in this slice) and told me to execute the plan ("ดำเนินการต่อ").
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- **Migration 0025 (one, approved):** table `idempotent_responses` (actor, key hash, request hash, status 200-299, body bytes), unique `(actor_id, key_hash)`, row level security enabled and forced. **Grants:** `backspin_app` SELECT and INSERT only, on rows whose actor is the caller; nothing for `backspin_worker` or `backspin_customer`; no update or delete; denied in actor mode. **No new database role.**
- **Wrapper** `idempotent` in `internal/platform/httpapi`, applied after authentication and the function guard to every write route except the hold (own key handling in `booking.Create`), mark-read (harmless to repeat) and `/auth/*`: 14 routes (blackout create and lift, payment verify and reject, check-in, complete, no-show, reschedule, refund approve, reject and complete, payment intent, slip, player cancel).
- **Behaviour:** same key and same request returns the first 2xx answer byte for byte with header `Idempotent-Replay: true` and runs nothing; same key with another method, path or body is 422 `IDEMPOTENCY_KEY_REUSED`; failures are not stored; two simultaneous requests with one key run one after the other. Contract updated.
- **No dependency, external service or new role.**

## Why
A retry after a dropped connection repeated the effect or lost the first answer (for example the list of bookings a closure cancelled).

## Impact and risk
- **Crash window:** the handler commits before the answer is stored; a crash between the two leaves an effect with no stored answer and a retry repeats it.
- Each keyed request holds one extra database connection while it runs.
- Stored answers are kept without expiry or cleanup, so a key can never be reused for another request by the same user.
- Clients that reused one key for different requests now get 422; three existing tests did and were changed.

## Follow-up
Enter approver name and end date; a cleanup job with a worker delete grant; storing the answer inside the handler's transaction if the window matters; the pull request is stacked on slice 32 (pull request 37, on 36, on 34).
