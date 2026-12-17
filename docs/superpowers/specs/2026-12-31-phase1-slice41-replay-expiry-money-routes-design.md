# Phase 1 slice 41 (Troops): what a repeated write does once its stored answer has expired (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice41-replay-expiry-money-routes`, cut from `phase1-slice39-worker-registry` (pull request 44; chain 34, 36 to 40, 42 to 44, none merged). Requirements: slice 33 (idempotent replay), slice 38 (expiry of stored answers), T1-AC-066 and the payment and refund rules of BR-004 to BR-012. **Tests only: no migration, no production code, no contract change** (unless a real defect is found; see the decision rule).

## Intent and why
Slice 33 answers a retried keyed write from a stored copy; slice 38 deletes the copy after 24 hours, so after that the same key and body are a new request that runs the service again. Review package 3 (section 4.2) says that of the 15 wrapped write routes only one (read-all) was ever tested after expiry, and asks the owner what should happen for money-moving routes. Nobody knows today whether a repeat a day later is harmless. Before the owner decides anything about the window, there should be a measured answer: for each route, what does the repeat do?

## Findings from the code (reading, not yet running)
The services appear to be idempotent **by state**, which is what the older comment on the key header says. From the service code on this branch:
- `payment.CreateIntent`: if the booking is no longer `held` or `awaiting_payment` it fails (`ErrBookingNotPayable`); if an intent is `created` or `pending` it returns that one instead of making another.
- `payment.SubmitSlip`: needs `awaiting_payment`; for an intent already `pending` it compares the slip hash (`slip_sha256 = $2`) so the same slip again is accepted without a second effect; a different slip is handled by the same branch.
- `payment.VerifySlip`: `succeeded` returns `already_verified` (200, no new effect); `pending` proceeds; anything else is `ErrNotPending`. **Note:** a repeat after expiry may therefore answer `already_verified` where the first answer said `verified`: same effect, different body.
- `payment.CompleteRefund`: `completed` returns nil (a repeat changes nothing); `approved` posts the ledger transaction; anything else is `ErrRefundState`. `ApproveRefund` and `RejectRefund` go through one `decide` function (not yet read; the requester cannot approve).
- Not yet read: `RejectSlip`, `decide`, the player cancel and refund request, `reschedule`, the lifecycle routes (check-in, complete, no-show) and blackout create and lift. For a blackout **create** nothing in what I have read prevents a second row with the same span (the first answer was the only guard); that is a guess to be tested, not a claim.
- Existing tests cover the in-window repeat (slice 33) and one post-expiry route (slice 38, read-all). They use worlds that exist already (`playerWorld`, `blackoutWorld`, the staff and payment worlds of slices 20 to 35).

## Goals
- A table-driven HTTP test through the real wrapper for each route in scope: send the write with a key; age its stored answer past the window as the database owner; run `replay.Expire` through the worker pool; send the **same key and body** again; record (a) the status and whether it is a replay, (b) whether the database state changed a second time (rows or amounts: payment intents, ledger postings, refund status, outbox events, booking status, blackouts), (c) whether the answer differs from the first.
- The result is written down per route in the slice's handoff as a table: "no second effect", "same effect, different answer", "refused with a state error", or "second effect".
- The tests keep that result: a route whose repeat has no second effect gets an assertion of that; a change in the service that made it double-effect would fail the test.

## Scope
- **Required (the money-moving routes):** `POST /payment-intents`, `/payment-intents/:id/slip`, `/payments/:id/verify`, `/payments/:id/reject`, `/refunds/:id/approve`, `/refunds/:id/reject`, `/refunds/:id/complete`.
- **Required (money-adjacent):** `/bookings/:id/cancel` (starts a refund for a paid booking) and `/bookings/:id/reschedule`.
- **If the existing worlds reach them with little setup:** check-in, complete, no-show, blackout create and lift. Any not covered are named in the handoff as **not examined**, not skipped silently.

## Non-goals and anti-goals
- No change to the window, the job, the wrapper, any service or the database. No new migration, grant or dependency.
- **Anti-goal: fixing a defect inside this slice.** If a money-moving route does something twice, the slice stops there for that route and reports it (name, steps, what doubled); it is not pinned as "expected", and it is not fixed without a new decision.
- Not measuring performance, not testing the real worker process, not reading outbox consumers' effects beyond counting events for the route under test.

## Decision rule for what a test pins
- No second effect, or same effect with a different answer, or a clean state error: pinned, named for what happens (for example `…RepeatAfterExpiryAnswersAlreadyVerified`).
- A second effect on a **money** route: **not pinned**; the test for that route is left out and the finding goes first in the handoff and in the wrap-up for the owner to decide.
- A second effect on a **non-money** route (for example a duplicate blackout): pinned under a name that says so (`…RepeatAfterExpiryMakesASecondBlackout`) so the behaviour is recorded and a later decision flips it, and listed in the handoff as a finding.

## Constraints
- Stdlib only; tests first where a test can be red (a test of existing behaviour is first watched against a deliberately wrong assertion to prove it can fail); negative controls: remove the `replay.Expire` call (the repeat must then replay, so the test's "executes again" check fails), and for one route weaken a service guard in a throw-away edit to see the test notice the second effect, restored and diff-checked. `bash scripts/check.sh` exit 0 before wrap-up (the local database is at the same migration level as this stack).

## Approaches
- **A. HTTP tests through the wrapper, one table for the routes (recommended).** Exercises exactly what a client would hit, including the replay wrapper and expiry job. Trade-off: each route needs a world in the right state (a paid booking, a pending slip, an approved refund); some setup is long.
- **B. Service-level tests only.** Easy setup. Trade-off: skips the wrapper and expiry, so it tests the guards but not what actually happens after expiry; it cannot show a difference between the first and second answers as a client sees them.
- **C. Review the guards by reading and write the result up.** Cheapest. Trade-off: it is the reasoning I already did above and it is exactly what the owner cannot rely on; it would repeat the unmeasured claim in nicer words.

I recommend A.

## Left to the builder
Names and layout of the table, the helper that ages answers and runs the expiry, which existing worlds to extend for each route, and the choice of which non-money routes the existing worlds reach.

## Questions for approval
1. May this slice be tests only on a branch stacked on the slice 39 branch, with no migration and no production change, and stop to report (not fix) if a real defect turns up?
2. Is the scope right: the seven money-moving routes and cancel and reschedule required, the other five attempted only where the existing test worlds reach them and otherwise named as not examined?
3. Is the decision rule right: a second effect on a money route is reported and not pinned; a second effect on a non-money route is pinned under a name that says so and listed as a finding?
