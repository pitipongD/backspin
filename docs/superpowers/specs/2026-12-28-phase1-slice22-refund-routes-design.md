# Phase 1 slice 22: staff decide and complete refunds, and see which are waiting (design)

Status: awaiting approval, 2026-12-28. Touches the money path (BR-016, DR-16 open) and the authorization matrix. Builds on slices 18 (staff routes behind the function guard) and 21 (player cancel creates requested refunds). The owner chose scope A on 2026-12-28.

## Intent and why
A player's cancellation creates a refund request that nobody can act on over HTTP, and staff have no way to see which requests wait. This slice lets venue staff list the open refunds of their venue, approve or reject a request, and record that the money was transferred back, which posts the ledger entry. The pilot venue can then close the money loop before real payments.

## What I found (shapes the design)
- `payment.ApproveRefund`, `RejectRefund` and `CompleteRefund` exist and are tested (slice 3): requester and approver must differ (`ErrSelfApproval`), a decision needs state `requested`, completion needs `approved`, completion posts the compensating ledger transaction (booking funds held against bank received) and a repeat on a completed refund changes nothing, the bank reference is stored on the refund row and kept out of the audit event.
- The contract has the three routes (`x-implemented: false`; reject takes `{reason}`, complete takes `{transfer_reference}`, answers `{refund_id, status}`) and no way to list refunds.
- The function catalogue has no refund function. The matrix uses `bookings.manage` for "request refund" and reserves "approve refund over threshold" for the platform roles FIN and ADM, which do not exist yet. The threshold and who decides below it are DR-16, undecided.
- A refund row has an organization and a booking; the venue comes through the booking, like payments.

## Goals
1. `GET /api/v1/venues/:id/refunds?status=` lists the venue's refunds, newest request first, default the open ones (`requested`, `approved`); `status` may be one of the four states.
2. `POST /api/v1/refunds/:id/approve`, `/reject` (`{reason}`), `/complete` (`{transfer_reference}`), each answering `{refund_id, status}`.
3. All four need the function `bookings.manage` on the refund's venue (list: on the venue), through the existing function guard: a refund of another organization or an unknown id is 404, a visible one without the function is 403.
4. The requester can never decide their own request (a staff member who is also the booking's player gets 409), and a decision or completion in the wrong state is 409.
5. Every write needs `Idempotency-Key`; a repeat of `complete` on a completed refund returns 200 and changes nothing; a repeat of approve or reject is 409 (state no longer requested).

## Non-goals
Thresholds and platform approval roles (DR-16); automatic refunds; partial refunds or changing the amount; a refund request by staff for another reason; player view of refund status; payouts, settlement and reconciliation; notifications; staff cancellation of a booking.

## Anti-goals
Deciding or completing a refund of another organization or venue; the transfer reference echoed in any response or written to logs or the audit event; a refund list that shows the player's identity or contact data; money posted twice for one refund; a decision by the person who requested it.

## Constraints
Stdlib only; no new dependency, role, toolchain or service; no migration is expected (staff paths use the tenant policies that already allow refunds and ledger); `scripts/check.sh` green, tests first, negative controls, handoff and docs.

## Approaches considered
- **R1, chosen:** thin routes over the existing services with the existing function guard and a new refund resolver; plus one read route. No new rules, no new function.
- R2: add a `refunds.decide` function to the catalogue (migration 0019 list and `membership.go`) so refund decisions can be granted separately from booking management. Better separation of duties but it changes the catalogue the owner approved in DR-11; deferred until DR-16 decides who decides.
- R3: only the three POST routes, no list (the owner declined it as not usable).

## Decisions I made (correct me)
1. **Function:** `bookings.manage`, as the matrix gives for requesting a refund and as slice 18 gave for verifying a slip. Managers and owners hold it everywhere; staff hold it only if granted. Recorded as a limit: DR-16's approval threshold is not enforced, any amount can be decided by any holder of the function other than the requester.
2. **Venue scope:** the function is checked on the refund's venue via its booking (`RefundResolver`: refund → booking → venue), so staff of another venue of the same organization get 403.
3. **List answer:** each item has `refund_id`, `booking_id`, `status`, `kind`, `initiator`, `amount` (minor units, currency), `percent`, `explanation`, `reason` (the player's cancellation reason), `requested_at`, `decided_at` and `completed_at` when present. No user ids, no transfer reference, no rejection text beyond `rejection_reason` for rejected ones. At most 100 items, ordered `requested_at` descending then id; no paging yet (the pilot has few).
4. **Complete:** `transfer_reference` trimmed, 1 to 200 characters (422 otherwise); never in a response, a log line or an audit event. A test reads the logs for it.
5. **Reject reason:** required, trimmed, at most 500 characters (422), stored as the rejection reason and in the audit event as the service does.
6. **Complete by the approver is allowed** (the service has no rule against it; the matrix asks only requester ≠ approver). Flagged for the owner.
7. **Errors:** `ErrSelfApproval`, `ErrRefundState`, `ErrOverRefund` are 409; invalid input 422; not found 404 (same body for unknown and not-visible refunds).
8. **Contract:** the three operations become implemented; new operation `listVenueRefunds` with a `Refund` schema is added (the one new API surface).

## Left to the builder
Test names and fixtures; SQL of the list query (index use is not needed at this size); wording of change record and handoff.

## Questions for the owner
1. Approve using `bookings.manage` with no amount threshold for now (DR-16 stays open and is written down as a limit), instead of waiting for platform roles.
2. Allow the approver to also record the transfer (no separate person for completion).
3. The new read route `GET /venues/:id/refunds` as described (an addition to the contract).
