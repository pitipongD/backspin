# Review of T1-REQ-005 Availability & Booking (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner approves it and the name is recorded. No requirement text was changed in this review.
**Reviewed against:** `T1-REQ-005-AVAILABILITY-BOOKING.md`, BR-003 to BR-007, `ADR-0014-COURT-OCCUPANCY-CONCURRENCY.md`, `ADR-0002-OPEN-DECISIONS.md`, `AUTHORIZATION_MATRIX.md` §7, `TRACEABILITY_MATRIX.md` (§2, §3, §4), `DECISION_REGISTER.md` (DR-05, 09, 10, 25, 53, 55), the REQ-003 review.
**Method:** read every section and AC, compared the transition table with BR-004 and DR-09, and compared the permissions with the authorization matrix. I did not check §7 against `DATABASE_DESIGN.md` and did not read REQ-006 or REQ-007 to see which of the gaps below they already cover.

## 1. Mapping check
ACs 015–019 and 091–097 are mapped (BR-004 to 015–019, 024, 091–096; BR-003 to 015, 018, 091, 094, 097). AC-092 (late payment) and AC-019 (refund or fee from the snapshot) also touch BR-006 and BR-007; the header lists both. Propose adding AC-092 to the BR-006 row and AC-019 to the BR-007 row (already there). Link changes only.

## 2. Contradictions (stop condition: report, do not choose)
| # | Conflict | Sources | Needed from |
|---|---|---|---|
| C1 | **Late payment needs a transition the table forbids.** DR-09 and §6 say a payment after expiry confirms the booking if the interval is still free. The table calls `expired` terminal and has no `expired → confirmed`. Either a new transition is added, or the late payment creates a new booking. The ADR-014 re-claim step is open (DR-55). | §5 table and terminal states vs §6, AC-092, OD-2 | Architecture + Product (DR-55) |
| C2 | **Reschedule.** OD-6 defers reschedule to a later release (cancel and rebook at launch). REQ-003 OD-1 and the authorization matrix (§7, "resolve maintenance conflict: reschedule / cancel") assume a manager can reschedule a booking hit by maintenance. | REQ-005 OD-6 vs REQ-003 OD-1, AUTHORIZATION_MATRIX §7 | Product (DR-17, DR-25) |
| C3 | **Overrides versus the transition table.** §5 says any pair not listed is invalid. AC-095 and BR-004 allow staff overrides including "status correction". It is not stated whether an override may make a transition the table forbids (for example `completed → confirmed`). | §5, AC-095 | Product + Security |
| C4 | **Cancellation of a confirmed booking by the venue.** `confirmed → cancelled` covers "customer or venue". There is no `rejected` path for a confirmed booking whose venue is suspended or court blocked (REQ-002 OD-4). Only `awaiting_payment → rejected` exists. | §5 table, REQ-002 OD-4 | Product (DR-17) |
| C5 | **Cited decision still Open.** The header lists ADR-002 (payments) as a decision. It is `Open` in `ADR-0002`. | Header | Owner |

## 3. Gaps in acceptance criteria
1. **Transition table.** §12 tests all valid and invalid pairs, but no AC says an unlisted transition is rejected, and no AC says every transition writes a `booking_events` row (actor, reason, time). AC-095 covers overrides only.
2. **Duplicate hold request.** §6 says a duplicate hold returns the same result and cites AC-017, but AC-017 covers confirmation only. A duplicate hold must not create a second hold or count twice against the per-user cap.
3. **Per-user cap on holds (DR-25).** Approach decided, no value, no AC.
4. **Quote checks at hold creation.** §4 and §5 require a valid, unexpired quote and say client-supplied price is never trusted. AC-094 covers duration, increment, buffer and horizon only. (REQ-006 may cover the quote; confirm there.)
5. **Cancellation versus payment race.** A customer cancels `awaiting_payment` while the provider confirms payment. The outcome (refund, no confirmation) has no AC.
6. **Venue suspended or court blocked between hold and payment.** §6 says confirmation fails safely and the refund path starts. AC-081 and AC-226 (REQ-002) cover new holds only.
7. **Ownership.** §8 says a player sees and cancels own bookings only. §12 tests cross-tenant booking access. No AC covers player A reading or cancelling player B's booking, or staff of another venue.
8. **Staff-entered bookings (BR-004, OD-8).** The rule "no walk-in, cash, pay-later or comped booking may confirm without verified payment until the policy is written" is stated in BR-004 and OD-8 but has no AC. It can be written now and replaced when the policy is approved.
9. **Snapshots.** `quote_snapshot` and `policy_snapshot` are stored at booking time. No AC says they are immutable afterwards or that a later price or policy change does not alter an existing booking.
10. **Provider outage.** §6 says the booking stays `awaiting_payment` until expiry with no phantom confirmation or duplicate charge. REQ-007 may carry it; no REQ-005 AC.
11. **Availability results.** The availability query derives free intervals from hours minus blocking occupancy (§5). No AC says it excludes all blocking states, treats expired holds as free (partly AC-091) and returns the venue timezone for every field (AC-097 covers display).

I did not write these ACs. Gaps 1, 2, 5, 6, 7, 8, 9, 11 can be drafted now. Gap 3 needs a DR-25 value, gap 4 needs a check of REQ-006, and gap 10 needs a check of REQ-007.

## 4. Smaller points
- **Check-in actor.** The table says "authorized actor" for `confirmed → checked_in`. The matrix gives check-in to staff with the `checkin` function, managers and owners. Players cannot self check-in. Say so.
- **No-show automation.** "Approved automation" is not defined. The matrix allows staff with `bookings.manage` after the window. Keep the automation as a later decision.
- **Organizer bookings.** The matrix lets the tournament organizer create a hold or booking. §3 puts tournament use of courts out of scope (REQ-013). Confirm whether ORG creates ordinary bookings.
- **`draft`.** The table has `draft → cancelled` but no expiry for an abandoned `draft`. Quote expiry makes it harmless, but a cleanup rule is not stated.
- **Phase 1 impact.** Phase 1 item 8 (occupancy and booking) is blocked by OD-8 and DR-25 values; gap 8 (the interim AC) does not unblock it.

## 4a. Step 1 applied (2026-12-02)
- Wording: header marks ADR-002 as Open (C5). BR links: AC-092 added to the BR-006 row.
- Gaps 1, 2, 5, 6, 7, 8, 9, 11: added proposed T1-AC-243 to 250 (invalid transitions and events, duplicate hold, cancel versus payment race, venue unbookable before payment, ownership, staff-entered bookings interim rule, immutable snapshots, availability endpoint).
- Not done: C1 (DR-55), C2 and C4 (DR-17, DR-25), C3 (Product and Security), gap 3 (DR-25 value), gap 4 (REQ-006 AC-251 to 257 now cover quote checks, but the hold-time check is still to be confirmed), gap 10 (see REQ-007 AC-263), OD-8.

## 5. Recommendation
Do not approve REQ-005 yet.
1. **Now (wording):** fix the BR links in §1 and correct the header (C5).
2. **Draft ACs now:** gaps 1, 2, 5, 6, 7, 8, 9, 11.
3. **Decisions:** C1 (DR-55), C2 and C4 (DR-17, DR-25), C3 (Product and Security).
4. **After DR-25 values and review of REQ-006 and REQ-007:** gaps 3, 4, 10, and OD-8 in full.
