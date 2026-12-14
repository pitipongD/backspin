# DR-55 proposal: cross-tenant court use under RLS, and the late-payment re-claim step (draft)

**Status:** Draft proposal written 2026-12-02 for the decider (Architecture + Security, with Product for part B). Nothing here is decided. It changes no ADR, BR or state list; a change to the frozen BR-004 states or an ADR needs a change record. No SQL was written or run; all function and policy descriptions are design sketches to be reviewed and tested before any migration.
**Implementation note (2026-12-23, slice 11):** part B option 1 is implemented for the manual slip path as a proposal, under `CHANGE_RECORDS/2026-12-23-phase-1-slice-11-waiver-extension.md`: a trigger-guarded `expired -> confirmed`, run inside the slip verification. The cut-off is the start of the booking (product owner). Part A (tournament blocks) is untouched.
**Decision row:** `DECISION_REGISTER.md` DR-55 (ADR-013 and ADR-014 open points). It has two parts that share one rule: only one place may create a court occupancy row, and the exclusion constraint decides who wins.
**What it unblocks:** the tournament scheduler (REQ-013), the late-payment handling in Phase 1 item 9 (REQ-005 AC-092, REQ-007 AC-137) and the booking transition table in item 8. Part B can start without part A.
**Depends on:** DR-09 (decided: re-validate and confirm only if the interval is still free; otherwise refund automatically, platform bears the provider fee), DR-16 (refund pre-approval), DR-53 (occupancy and `disputed` semantics).

# Part A: writing `tournament_block` rows across tenants

## A1. The problem
`tournament_block` rows carry the venue owner's `organization_id` (ADR-014 item 7). The organizer's `app.org_ids` does not include it, so an ordinary tenant policy (`organization_id = ANY(app.current_org_ids())`) would reject the insert, and widening that policy would let an organizer write into any organization's courts. ADR-013 rule 5 says cross-tenant use needs an explicit grant (`tournament_court_grants`), which the scheduler checks. The open point is the database-level mechanism that enforces it. Facts from the repository: the runtime roles `backspin_app` and `backspin_worker` are not owners and have no `BYPASSRLS` (migration 0001); ADR-014 item 10 says only the booking, courts and scheduling services write `court_occupancy` and direct writes are denied by database permissions; `tournament_court_grants` does not exist yet (class C2, changes audited, `DATA_CLASSIFICATION.md`); threat T-41 is an organizer abusing a forged or over-broad grant to block another organization's courts.

## A2. Options
| Option | How it works | Strengths | Weaknesses |
|---|---|---|---|
| 1. Controlled write function | The runtime role has no INSERT on `court_occupancy` for source type `tournament_block`. A function owned by a narrow role takes the grant, court, interval and match, checks the grant in SQL, and inserts. It is the only way to write these rows | The grant is verified inside the database even if the application has a bug; one place to review and test; the insert is in the caller's transaction, so the exclusion constraint and the match write commit together; ADR-013 already names this as the example | A function that runs with more rights than the caller is a classic risk: it needs a fixed search path, explicit schema names, a narrow owner, EXECUTE only for the intended roles, and tests that it cannot be used to insert another source type or another court. Logic lives in SQL |
| 2. Declarative RLS policy | An INSERT policy on `court_occupancy` for source type `tournament_block` with a check that an active grant row exists for the actor's organization and that court and interval. A column on the row names the grantee organization so the organizer can read the rows they wrote | No elevated function; policy is declarative and visible in the schema | The policy subquery reads the grants table, which belongs to the venue organization, so that table needs its own read policy for the grantee; policy complexity and the cost of the subquery on a hot table are unmeasured; a mistake gives empty results or open writes, which tests must catch (ADR-013 consequences) |
| 3. Scheduler role set by context | A dedicated scheduler role has an INSERT policy that requires a per-transaction setting (for example a grant identifier) set by the application after its own check | Simple SQL | The database trusts the application's variable; a bug that sets it wrongly gives a cross-tenant write. It is weaker than options 1 and 2 as defence in depth, which is the stated purpose of RLS in ADR-013 |
**Proposal:** option 1, as ADR-013 already suggests, with this minimum hardening for review: the function checks, inside SQL, that (a) the grant is active, not revoked and not expired at the time of the call; (b) the actor's organization is the grantee in `app.current_org_ids()`; (c) the court is inside the grant's scope and the whole interval is inside the grant's period; (d) the source type is fixed to `tournament_block`; (e) the `organization_id` of the new row is taken from the court, never from the caller; and (f) it writes an audit event. The delete path (releasing blocks when a match is rescheduled, a grant is revoked or an event is cancelled) goes through a sibling function with the same checks. Option 2 is the fallback if Security does not accept a privileged function.

## A3. Questions that the mechanism does not answer
- **Revocation and expiry after publication** (REQ-013 C2): the write check applies at insert time. What happens to rows that already exist when a grant is revoked or expires is a product and venue-rights decision (cancel the affected matches, hold them until the event ends, or require notice). The mechanism must make either possible: revocation should record the time, and the delete path must be callable by the scheduler or by an authorised venue action.
- **Read access:** the venue manager must see blocks on their own courts (REQ-013 §8). The organizer must see only blocks of their own event. Under option 1 the existing tenant policy gives the venue read access; the organizer's read needs a column or join that names the grantee, to be decided with the policy.
- **Who may create or revoke a grant** and whether a grant needs the venue's two-person approval (DR-11 covers platform roles only) is a REQ-010 and REQ-022 question. The mechanism assumes a grant row exists and is authentic.
- **Race with consumers:** a block and a consumer hold for the same interval are resolved by the exclusion constraint (REQ-013 AC-321, proposed): one wins. No extra rule is needed in the function, but its error must be reported to the scheduler as "slot unavailable", not as a permission error.

## A4. Tests the decision implies
Cross-tenant write by an organizer without a grant, with a revoked grant, with an expired grant, with a grant for another court or another period, and with a forged grant identifier; the function cannot insert a booking or blackout row or a row for another organization; direct INSERT by the runtime role is denied; the venue manager can read but not alter the block; an audit event exists for every insert and delete; the RLS-on, service-off and RLS-off, service-on runs from ADR-013 pass for this path.

# Part B: late payment after the hold expired (the re-claim step)

## B1. The problem
BR-004 and DR-09 say a verified payment that arrives after the hold expired is re-validated: the booking confirms only if the interval is still free; otherwise the payment is refunded automatically. ADR-014 item 5 rejects confirmation once the occupancy row is gone, and REQ-005's transition table calls `expired` terminal and has no `expired → confirmed` (REQ-005 review C1). The re-claim step, meaning the way a fresh occupancy row is inserted for a booking whose hold lapsed, is undefined. Also open: whether the original quote still holds (DR-08: an unexpired quote is honoured; an expired one needs a new quote), and how late is too late.

## B2. Options
| Option | What happens | Consequences |
|---|---|---|
| 1. Re-claim on the same booking | Add a guarded transition `expired → confirmed` that runs only inside the re-claim transaction. The transaction locks the court row `FOR SHARE`, inserts a new occupancy row, and if the exclusion constraint accepts it sets the booking to `confirmed`. If it conflicts, the transaction rolls back and the payment goes to the refund path (REQ-007 AC-137) | One booking and one payment stay linked, which keeps the ledger, the policy snapshot and the reconciliation simple. `expired` is no longer terminal, so REQ-005's terminal-state list, the transition table and BR-004's wording about terminal states need a change record. The guard (only from a verified late payment, only before a cut-off) must be tested |
| 2. New booking for the paid intent | The expired booking stays terminal. The system creates a new booking for the same user, court and interval, attaches the payment to it, and confirms it if the interval is free | No transition on the old booking. The payment's booking changes, which complicates the intent-to-booking link, idempotency and reconciliation; the user sees two bookings; the policy snapshot and quote must be recreated, which reopens the quote question; more states to test |
| 3. Never re-claim; always refund | Late payment always refunded | Simple, but contradicts DR-09 as decided; mentioned only to show that choosing it would reopen DR-09 |
**Proposal:** option 1. It keeps the payment-booking link and the audit trail on one record. The change record would name the new transition and its guard. Option 2 is the fallback if the owner will not accept a non-terminal `expired`.

## B3. Rules the re-claim step needs, for Product and Finance to set
| Rule | Question | Not decided here |
|---|---|---|
| Cut-off | A late payment is re-claimed only while the booking's start is in the future, or only within a fixed time after expiry, or never after the interval began | The cut-off value is Product's (DR-25 family); this proposal does not invent one |
| Price | The paid amount was calculated from the expired quote. Is a re-claim honoured at the paid price, or is the late payment refunded if the current price differs | Depends on DR-08 and REQ-006; honouring the paid price is simplest but needs Product's agreement |
| Fee and approval | The platform bears the provider fee on the automatic refund; the refund is pre-approved by policy, to be confirmed against DR-16 thresholds | Finance (DR-13, DR-16) |
| Notification | The user is told the outcome (confirmed late or refunded) | REQ-017 catalogue |
| Duplicates | A repeated webhook or a second late payment for the same intent does not confirm twice or refund twice (BR-004 idempotent confirmation, REQ-007 AC-137, 265) | Tests |

## B4. Where it runs
Only the booking service writes occupancy (ADR-014 item 10) and the booking owns its status. The payments module records the verified payment and emits its event through the outbox (ADR-007). The booking service consumes it idempotently through the inbox, attempts the re-claim, and emits either `booking.confirmed` or a refund request that follows REQ-007's approved refund path. The re-claim never runs inside the webhook handler itself, so a provider retry cannot run it twice.

## B5. Tests the decision implies
Late payment with the interval free (confirms once); with the interval taken by another hold or a blackout (refunded, no overlapping booking, AC-092); duplicate webhook after the re-claim; two late payments for one intent; payment arriving after the cut-off; a payment racing a new hold on the same slot, where the exclusion constraint decides; a payment arriving while the expiry worker runs; ledger shows the receipt and the refund exactly once.

# What each answer changes
| Answer | Documents and code that change |
|---|---|
| A (mechanism) | ADR-013 open point closed and ADR-014 item 7; `tournament_court_grants` design (REQ-010 AC-152, `DATABASE_DESIGN.md`); REQ-013 AC-320 and C1, C2; BR-012 (still silent on grants); threat T-41 control; AUTHORIZATION_MATRIX row for court grants; REQ-021 audited list |
| B (re-claim) | BR-004 (terminal states and the late-payment bullet), ADR-014 item 5 and the open point, REQ-005 transition table and OD-2, REQ-007 AC-137, `DATABASE_DESIGN.md`, change record for the new transition |
After the decision: change record in `CHANGE_RECORDS/`, update the register row and the open points in the same change, and remove `P0_DECISIONS_BACKLOG.md` 4.1 and `P1_P2_DECISIONS_BACKLOG.md` 4.2.

# Not decided here
The refund approval thresholds (DR-16), the provider and its refund rules (DR-13), the quote lifetime values (DR-08, DR-25), tournament policy for revoked grants (REQ-013 C2), and any production grant approval process (REQ-022).

# Suggested order
1. Part B before Phase 1 items 8 and 9: the transition table and the payment path depend on it.
2. Part A before the scheduler (REQ-013) is built; it is not needed for the Phase 1 slice.
3. Settle the cut-off, price and fee rules in B3 in the same session as DR-16 and DR-25.
