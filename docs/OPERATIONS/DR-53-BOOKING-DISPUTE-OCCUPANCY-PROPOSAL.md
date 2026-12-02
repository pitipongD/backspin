# DR-53 proposal: booking dispute and occupancy semantics (draft)

**Status:** Draft proposal written 2026-12-02 for the decider (Product + Architecture). Nothing here is decided. It changes no state list, no ADR and no BR. A change to the frozen BR-004 state list needs a change record (`BUSINESS_RULES.md` BR-004; DR-05).
**Decision row:** `DECISION_REGISTER.md` DR-53 (REQ-005 OD-7, ADR-014 open points, BR-004). Related: DR-55 (late-payment re-claim, `tournament_block` under RLS), DR-46 (dispute policy), DR-17 (venue-initiated cancellation).
**What it unblocks:** the occupancy consistency job in Phase 1 item 7 (the `completed` question), the booking state machine in item 8 (transition table), REQ-018's dispute lifecycle (its C1), and REQ-019's utilisation read model (REQ-019 §7 names `court_occupancy` as a source).

## 1. What the documents say today
- **BR-004** (frozen 2026-11-30): blocking states are `held`, `awaiting_payment`, `confirmed`, `checked_in`. "All other states release it", which includes `completed`, `disputed`, `no_show`, `cancelled`, `expired` and `rejected`.
- **ADR-014 item 3:** moving to a non-blocking state deletes the occupancy row in the same transaction, and then adds "completed bookings may keep their row". These two statements disagree. The ADR's open points name this.
- **ADR-014 item 9:** a consistency job checks that every blocking booking has exactly one matching occupancy row and every occupancy row has a live source. The rule for `completed` decides what the job asserts.
- **REQ-005:** `completed`, `no_show` and `cancelled` can go to `disputed`, only after the booked interval has ended or the booking was already released, because `disputed` is non-blocking. A dispute raised earlier is tracked on the dispute record only. Outcome states are not defined (OD-7).
- **REQ-018:** disputes cover service not provided, wrong charge, venue cancellation and no-show contests. Refunds go through REQ-007's approval path. A late dispute may be rejected or routed to an exception (OD-2).
- **REQ-019 §7** lists `court_occupancy` among the sources of utilisation reports.

## 2. Three questions

### Q1. Does `completed` keep its `court_occupancy` row?
| Option | What it means | Consequences |
|---|---|---|
| A. Delete the row on completion | Follow BR-004 and ADR-014 item 3 literally: every non-blocking state has no row | The consistency job is simple: rows exist exactly for the four blocking states, blackouts and tournament blocks. Exclusion constraint never has to consider past bookings. Utilisation history must come from `bookings` (and blackouts), not from `court_occupancy`. `completed` to `disputed` and back needs no occupancy change |
| B. Keep the row for `completed` | Follow the second sentence of ADR-014 item 3; clarify BR-004 | A non-blocking state would hold a row, so BR-004's list is no longer the whole truth about blocking. Past rows cost storage and keep the exclusion constraint checking history. A staff back-dated entry for an interval that already has a kept row is rejected, which may or may not be wanted. Needs a BR-004 clarification and a change record |
| C. Move history to a separate table | Delete from `court_occupancy` on completion and write a non-blocking history row (for reports) | Keeps the blocking table small and the BR intact; adds a table and a write on every completion |
The interval of a `completed` booking has already ended (it moves to `completed` after the booked end time), so deleting its row cannot reopen a slot that could still be played. The real difference is reporting and back-dating.
**Proposal:** A, with utilisation read models built from `bookings` plus blackouts and tournament matches (REQ-019 §7 would then name `bookings` instead of, or in addition to, `court_occupancy`). Reasons: it matches BR-004 as frozen, keeps the invariant "a row exists if and only if the source is blocking", and avoids a BR change. Confirm with Product that reports do not need occupancy-level history that bookings cannot give.

### Q2. May a dispute raised before play block the slot?
Today a pre-play complaint cannot move an upcoming `confirmed` booking to `disputed`, because `disputed` frees the court. Cases that arise before play: the venue disputes a charge, the player says the venue cancelled, a payment is contested.
| Option | What it means | Consequences |
|---|---|---|
| A. Keep as proposed in REQ-005 | `disputed` only after the interval ended or the booking is released; earlier disputes live on the dispute record while the booking keeps its state | No change to BR-004 or ADR-014. A booking can be `confirmed` (court blocked) with an open dispute; the record must not change the booking's state or free the court. Pre-play remedies go through cancellation, refund or support, not through `disputed` |
| B. Add a blocking `disputed` for pre-play disputes | The slot stays blocked while disputed | Changes the frozen state list or BR-004 (two meanings of `disputed`, one blocking and one not); the consistency job and the exclusion rows need the same rule; risk of a contested slot blocked indefinitely |
| C. Reject disputes before the interval ends | The platform accepts a dispute only after the booked time | Simple and consistent with `disputed` being non-blocking; pre-play issues (a wrong charge) must use the payment dispute and refund path of REQ-007, so REQ-018 must say that |
**Proposal:** A, with C's wording for the dispute window: REQ-018 says a booking dispute (the `disputed` state) opens after the interval ends, and anything earlier is a support case or a payment contest handled by cancellation, refund or REQ-007 chargeback records, without changing the booking state. Confirm with Product and Finance that no pre-play case needs the slot held.

### Q3. What are the outcome states of `disputed`?
| Option | What it means | Consequences |
|---|---|---|
| A. `disputed` is temporary and returns to the prior state | The booking returns to `completed`, `no_show` or `cancelled`; the outcome (no action, refund, partial refund, venue notice or penalty) is stored on the dispute decision (`dispute_decisions`, REQ-018 §7) | No new booking states. The prior state must be recorded (in the `booking_events` row that moved it to `disputed`). A refund is a payment event (REQ-007), not a booking state. All three prior states are non-blocking, so occupancy never changes |
| B. New outcome states (for example upheld, rejected) | The booking ends in a dispute-specific state | Changes the frozen state list: needs a change record and new transitions, and loses the underlying state unless it is stored separately |
| C. `disputed` is terminal | The booking stays `disputed` and the outcome lives on the dispute | Loses whether the booking was completed, cancelled or a no-show in the status field; reports and policy lookups must join to events |
**Proposal:** A. Add to the transition table: `disputed` to the recorded prior state, only when a dispute decision exists; `disputed` to anything else is invalid; a second dispute on a `disputed` booking merges into the open case (REQ-018 §6). The decision, the actor and the reason are audited (REQ-021).

## 3. If the proposals were accepted: what would change
| Item | Change |
|---|---|
| BR-004 | Add one sentence: the prior state of a `disputed` booking is recorded and restored on closure; no new states. A change record (BR-004 is frozen) |
| ADR-014 | Item 3: remove "Completed bookings may keep their row"; remove the two open points on `completed` and `disputed`; note that the consistency job asserts rows only for the four blocking states, blackouts and tournament blocks |
| REQ-005 | Transition table: `disputed` returns to the recorded prior state; OD-7 closed; a pre-play dispute does not change the booking state |
| REQ-018 | C1 closed; dispute window wording (Q2); outcome stored on `dispute_decisions` (Q3); AC-211 unchanged (refund through REQ-007) |
| REQ-019 §7 | Utilisation read models source from `bookings`, blackouts and tournament matches |
| Tests | Transition test for `completed` to `disputed` to `completed` with no occupancy change; consistency job test that a `completed` booking has no row; a test that opening a pre-play dispute leaves the booking and the court unchanged |
| Backlogs | Remove DR-53 from `P1_P2_DECISIONS_BACKLOG.md` (2.7 and 5.1 parts) and from the register |

## 4. What this does not decide
- The dispute window and evidence rules (DR-46, OD-2).
- Who may refund and the thresholds (DR-16) and the late-payment re-claim (DR-55).
- Venue-initiated cancellation and compensation (DR-17).
- Whether a venue stays bookable while disputes are open against it (REQ-022 and REQ-002 status rules).
- Tournament match disputes (REQ-014; see `P1_P2_DECISIONS_BACKLOG.md` 1.12).

## 5. Suggested order
1. Q1 now: it blocks the consistency job in Phase 1 item 7 and is mostly an Architecture decision with Product confirming reports.
2. Q3 before the item 8 transition table is written.
3. Q2 can follow with REQ-018, but its answer decides whether BR-004 needs a change record, so settle it before the state machine is frozen in code.
