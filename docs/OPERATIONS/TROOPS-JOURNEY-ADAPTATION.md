# Troops Journey adaptation: mapping a venue's TO-BE journey to BACKSPIN (draft proposal)

**Status:** Draft proposal written 2026-12-13. Nothing here is decided. It changes no BR, REQ, ADR or state list; every rule is **[PROPOSED]** and every venue-specific answer is **[CONFIRM WITH VENUE]**. Provisional IDs `TJ-R*` and `TJ-AC-*` are used so they cannot collide with real `T1-AC` numbers (highest seen: T1-AC-373); real numbers are assigned when a rule is merged.
**Design:** `docs/superpowers/specs/2026-12-13-troops-journey-adaptation-design.md` (approach A, venue-configurable policy, plus C, two phases).
**Related decisions:** DR-09, DR-10, DR-25, DR-28, DR-45, DR-55; BR-003 to BR-008; gaps G-03 (rescheduling) and G-04 (walk-in/cash/pay-later/comped).

# 1. Scope and sources
Source: "Troops Journey" PDF for Troops – Sukumwit (1 page). It has an AS-IS (LINE chat, one Google Sheet per month by court and day, slip posted to an admin LINE group, manual coach pay) and a TO-BE for two journeys: **court booking** (customer) and **coach booking and package** (coach, trainee, admin), plus a note page of business rules and unanswered questions.
Caveat: the PDF text was extracted without its diagram; the order of some notes is reconstructed and arrows were not inspected. The rain rule is read as: if more than 40 minutes were played, the slot counts as a used full hour; if fewer than 40 minutes, the customer gets a token to book a full hour later. **[CONFIRM WITH VENUE]**

# 2. Mapping
| ID | Journey / TO-BE step | AS-IS today | Platform capability | Gap |
|---|---|---|---|---|
| M-01 | Court 1: browse pricing and availability | Customer chats LINE admin | REQ-004 discovery, REQ-005 availability (advisory until hold, BR-003) | none |
| M-02 | Court 2: choose court, date, time (1 h unit) | Admin checks Google Sheet | REQ-005 slot grid, duration and increment are venue config (DR-25) | value 1 h not set |
| M-03 | Court 3: review and confirm booking | Admin confirms date/time in chat | REQ-005 hold plus REQ-006 server quote (BR-005) | none |
| M-04 | Court 4: pay and upload slip | Bank transfer, slip to LINE | REQ-007 payments; BR-006 forbids "paid" without verification | manual slip method undefined (DR-10, G-04) → TJ-R1 |
| M-05 | Court 5: admin verifies payment and court | Admin records in Google Sheet | BR-004 `awaiting_payment → confirmed`; staff override needs reason and audit | verification rules, ledger posting → TJ-R1 |
| M-06 | Court 6: customer receives confirmation | Admin replies in LINE | REQ-017 notifications (BR-015) | LINE channel not in scope of REQ-017 **[CONFIRM WITH VENUE]** |
| M-07 | Walk-in booking window (10 days) | Admin decides | BR-003 booking horizon (DR-25) | per-actor horizon → TJ-R2 |
| M-08 | Cancel up to 3 times; reschedule once, 24 h notice | Admin handles chat | BR-007 configurable windows and limits (DR-17) | count limit and reschedule rule absent (G-03) → TJ-R3 |
| M-09 | Rain: admin marks closure with time | Admin judges, chat | BR-007 weather closure has its own policy path | threshold and token → TJ-R5 |
| M-10 | Coach 1: admin sets up packages, prices, coaches, courts | Not systematic | REQ-015 plan definition; REQ-016 coach profiles | package time-band, coach allow-list → TJ-R6, TJ-R7 |
| M-11 | Coach 2-3: sell package (10 sessions); trainee buys | Coach sells, trainee transfers, admin confirms | REQ-015 purchase through order, entitlement on verified payment (T1-AC-049) | manual payment as TJ-R1; payee OD-1 |
| M-12 | Coach 4, 5: agree schedule; book sessions; manage court availability | Coach books in sheet 1 month ahead, by the 20th | REQ-016 coach and court allocated atomically (T1-AC-051); priority window (REQ-015) | coach horizon and monthly lock → TJ-R2 |
| M-13 | Coach 6-7: view schedule; reschedule or cancel by policy | Chat | BR-007 policy snapshot (T1-AC-052) | TJ-R3 |
| M-14 | Coach 8: check in by QR; deduct 1 session | Admin deducts by hand | REQ-015 ledgered consumption (T1-AC-198, 199) | check-in trigger → TJ-R8 |
| M-15 | Coach 9-10: admin reviews monthly classes and coach payment | Spreadsheet, monthly | BR-006 payouts; REQ-016 settlement lines (T1-AC-205) | monthly report → TJ-R9 |
| M-16 | Coach 11: trainee tracks package usage | Not available | REQ-015 balance from ledger (T1-AC-050) | none |

# 3. Proposed rules

### TJ-R1 Manual bank-transfer payment with slip **[PROPOSED]**
Fills the policy gap named in BR-004 (staff-entered and manual payments, DR-10, G-04) for the slip case.
- Method `bank_transfer_slip`. Booking is `held` → `awaiting_payment` as usual; occupancy stays blocked while it is `awaiting_payment`.
- The customer uploads a slip (private file, class by `DATA_CLASSIFICATION.md`). An authorised venue staff member verifies amount, account and time, then posts one ledger entry; only then does the booking become `confirmed` (BR-006 intact: never "paid" by upload alone).
- Policy values: hold duration for this method (must exceed the admin review window; DR-25), who may verify, amount tolerance.
- A slip that arrives or is verified after the hold expired follows DR-09 and DR-55 part B: confirm only if the interval is still free, otherwise refund.
- Required in the final rule: audit event per verification, rejection reason, ledger posting, treatment of cash received at the counter (same ledger path).
- **Implementation status (2026-12-14, slice 2):** the slip path is built at service and database level (`internal/payment`): intent, slip reference and hash, duplicate-slip refusal, staff verification, one balanced ledger posting, confirmation and a `booking.confirmed` event in one transaction; a late receipt is ledgered and parked as an exception. Still open: who may verify (DR-04), hold length (DR-25), amount tolerance (exact match is implemented), cash at the counter, audit events, slip file storage, the refund path and the late-payment re-claim. Draft policy: `MANUAL-SLIP-PAYMENT-POLICY-DRAFT.md`.
- TJ-AC-1: Given a booking awaiting payment, when a slip is uploaded and not yet verified, then the booking is not confirmed and the court stays blocked until the hold expires.
- TJ-AC-2: Given the same slip image or reference is attached to two bookings, when staff verify, then only one payment is accepted and the other is rejected with a reason.
- TJ-AC-3: Given staff verify a slip after the hold expired, when the interval is taken, then the booking is not confirmed and the refund path is started (REQ-005 T1-AC-092, REQ-007 T1-AC-137).
  - **Implementation status (2026-12-23, slice 11):** the other half of DR-09 is built: when the slot is still free and the booking has not started, a late verification confirms the booking (`confirmed_late`) at the price paid. The cut-off is the start of the booking, with no maximum lateness (product owner); a per-venue limit is not built.
- TJ-AC-4: Given staff verify a slip, when it commits, then a ledger entry and an audit event with the staff identity exist and verification is idempotent on retry.

### TJ-R2 Booking horizon by actor **[PROPOSED]**
Horizon is a policy value per role: walk-in customer (Troops: 10 days; the PDF also says 1 week, **[CONFIRM WITH VENUE]**), coach (1 month ahead) and a coach monthly deadline (next month's booking complete by day 20).
- TJ-AC-5: Given a walk-in customer, when they request a slot beyond their horizon, then it is not offered and the quote or grid states why.
  - **Implementation status (2026-12-22, slice 10):** the venue-level horizon is applied by `internal/availability` and the grid states `beyond_horizon`; the horizon per role (walk-in, coach) is not built (DR-04).
- TJ-AC-6: Given a coach with an extended horizon, when a customer and a coach book at the boundary instant, then only the coach may book inside the extended window (same shape as REQ-015 T1-AC-361).
- TJ-AC-7: Given the coach monthly deadline passes, when a coach tries to add a next-month booking, then it is refused or sent for staff override with reason and audit.

### TJ-R3 Cancellation count and reschedule **[PROPOSED]**
- Cancellation: a per-customer count limit (Troops: 3, **[CONFIGURABLE]**) evaluated from the policy snapshot; what happens above the limit (fee, block, staff approval) is a venue value.
- Reschedule (G-03): limit per booking (Troops: 1), minimum notice (Troops: 24 h), and the court and coach are re-selected, so a reschedule is a new hold plus release of the old one in one transaction; the old interval is released only if the new hold succeeds.
- **Implementation status (2026-12-15, slice 3):** cancellation with a policy snapshot, a deterministic refund and a manual refund path are built at service and database level (`internal/cancellation`, `internal/refund`, `internal/payment/refund.go`). Not built: the per-customer count limit (its counting period is undefined). Draft policy: `CANCELLATION-REFUND-POLICY-DRAFT.md`.
- **Implementation status (2026-12-16, slice 4):** reschedule of a confirmed booking is built at service and database level (`booking.Reschedule`, migration 0013): limit and notice from the booking's policy snapshot, same venue, same price, one transaction, history recorded. TJ-AC-9 and TJ-AC-11 and the notice rule of TJ-AC-10 are tested; the "unless staff override" part of TJ-AC-10 is not built. Draft policy: `RESCHEDULE-POLICY-DRAFT.md`.
- **Implementation status (2026-12-17, slice 5):** court-booking check-in, completion and no-show are built at service and database level (`booking.CheckIn`, `Complete`, `MarkNoShow`, migration 0014). The coach package session deduction at check-in (TJ-R8) is not built. Draft policy: `CHECKIN-NOSHOW-POLICY-DRAFT.md`.
- TJ-AC-8: Given a customer has reached the cancellation limit, when they cancel again, then the rule configured for that case applies and the reason is shown before confirmation.
- TJ-AC-9: Given a booking was already rescheduled once, when the customer requests another reschedule, then it is refused with the policy reason.
- TJ-AC-10: Given a reschedule request less than the notice window before start, when it is processed, then it is refused unless staff override with reason and audit.
- TJ-AC-11: Given a reschedule whose new slot is taken, when it commits, then the original booking is unchanged.

### TJ-R4 Coach cancels **[PROPOSED]**
A coach-initiated cancellation uses the venue/coach-initiated policy path (BR-007): the trainee keeps the session (balance restored by compensating entry) or is refunded per policy; the coach cannot be penalised automatically until OD-4/DR-45 is decided. **[CONFIRM WITH VENUE]**
- TJ-AC-12: Given a coach cancels a confirmed session, when it commits, then the trainee's session is restored once, a notification is sent, and an audit event is stored.
- TJ-AC-12b: Given the cancellation is retried, when it is processed, then the session is restored at most once (T1-AC-359 pattern).

### TJ-R5 Rain closure, token and credit **[PROPOSED]**
- A staff weather event records court(s), start and end. It is the only trigger.
- Per affected booking: played time ≥ threshold (Troops: 40 min) counts as a used full hour; played time below it issues a `token` entitlement entry (one full-hour booking, expiry is a venue value) instead of a refund; an alternative per booking (full refund, or credit) is chosen by the venue policy and shown in the snapshot (the PDF lists cancel and refund, credit, or rebook as options).
- Package sessions affected by rain restore the session by compensating entry instead of issuing a token.
- TJ-AC-13: Given a weather event spanning several courts, when it is applied, then each affected booking receives its outcome exactly once and re-applying the same event changes nothing.
- TJ-AC-14: Given played time exactly at the threshold, when the outcome is computed, then the boundary behaviour is the one the policy states (inclusive or exclusive).
- TJ-AC-15: Given a token, when it is used for a booking, then it is consumed by a ledger entry in the same transaction as the confirmation and cannot be used twice (T1-AC-198, 199 pattern).

### TJ-R6 Package time-band and extras **[PROPOSED]**
- A package has a band, `day` or `night`. Using a lower-priced band package in a higher-priced slot produces an **extra** quote line equal to the band price difference (Troops: 100 THB around 18:00); the reverse produces no refund. Price rules still follow "most specific wins" (DR-28), so the extra is a computed line, not an override.
- Optional add-on lines: extra player (second player pays the extra on site), racket rental, ball basket, new balls. On-site payment is a staff-entered payment under TJ-R1.
- TJ-AC-16: Given a day package booking a night slot, when the quote is built, then it contains the band-difference extra as a quote line and the total is never negative.
- TJ-AC-17: Given a second player joins a one-person package session, when staff add the extra, then it is charged once for that session.
- TJ-AC-18: Given the slot starts exactly at 18:00, when the band is determined, then the venue's boundary rule applies.

### TJ-R7 Package–coach binding and payee **[PROPOSED]**
- A package has a primary coach and an allow-list of backup coaches. A session is delivered by one of them; changing coach re-allocates coach and court (REQ-016 T1-AC-051).
- Money follows the settlement terms in force at sale (T1-AC-205). The PDF says the sale goes to the coach who sold it; whether coaches are independent payees or employees is OD-1 and stays open.
- TJ-AC-19: Given a package with a backup coach, when the primary is unavailable, then only allow-listed coaches can be chosen.
- TJ-AC-20: Given a coach not on the allow-list, when a session is booked, then it is refused.

### TJ-R8 Session deduction at check-in **[PROPOSED]**
QR check-in (or staff completion) posts one ledger entry that consumes one session, atomically and idempotently.
- TJ-AC-21: Given a QR is scanned twice, when check-in is processed, then one session is consumed.
- TJ-AC-22: Given a package has one session left and two check-ins arrive concurrently, when they commit, then one consumes it (T1-AC-199).

### TJ-R9 Monthly coach settlement report **[PROPOSED]**
Per coach and month: completed sessions, amounts and refunds from the ledger, for finance approval before payout (BR-006). Phase B.
- TJ-AC-23: Given a month closes, when the report is generated, then each line is reproducible from ledger entries and totals equal the sum of the split terms in force at booking.
  - **Implementation status (2026-12-24, slice 12):** the first ledger-reproducible report exists for court bookings: `internal/report` gives a venue's money by posting day and bookings by play day (TJ-AC-23 shape: every money figure is a sum of ledger entries). The monthly coach settlement itself is not built (payee model, OD-1).
- TJ-AC-24: Given a session is cancelled after the report is generated, when it is corrected, then a compensating entry appears in the next period, not an edit of the closed one.

# 4. Proposed answers to the PDF's open questions **[CONFIRM WITH VENUE]**
| Question in the PDF | Proposed answer |
|---|---|
| After the booking cut-off, can a coach edit the schedule or only cancel? | Only a reschedule inside TJ-R3 limits, or staff override with reason; otherwise cancel |
| A new customer arrives while the monthly courts are already booked by coaches | The coach releases a slot; or admin uses a blocked slot with override and audit; never double-book (BR-003) |
| Can a customer hold several packages? Do packages expire? | Several: yes. Expiry: yes, explicit per package (value not set) |
| Package tied to the selling coach, backup coach allowed; new court and coach on reschedule? | Yes (TJ-R7). A reschedule re-selects court and coach in one transaction (TJ-R3) |
| Different conditions if the coach cancels? | Yes, TJ-R4: customer outcome favoured; no automatic coach penalty until OD-4/DR-45 |
| Customer booked a court only but a coach is free: add-on and price? | Allowed if coach and court are both free, as an add-on quote line using the lesson price; payee per TJ-R7 |
| How are coaches paid? | Monthly settlement report, finance approval (TJ-R9); payee model OD-1 |

# 5. Venue policy values (Troops)
| Value | Troops | Scope | Rule | Decision row |
|---|---|---|---|---|
| Booking unit | 1 hour | venue | TJ-R2 | DR-25 |
| Walk-in horizon | 10 days (PDF also: 1 week) | venue, role customer | TJ-R2 | DR-25 |
| Coach horizon | 1 month | venue, role coach | TJ-R2 | DR-25 |
| Coach monthly deadline | day 20 | venue, role coach | TJ-R2 | DR-25 |
| Cancellation count | 3 | venue | TJ-R3 | DR-17 |
| Reschedule limit / notice | 1 / 24 h | venue | TJ-R3 | DR-17 |
| Rain threshold | 40 min | venue | TJ-R5 | DR-17 |
| Token expiry | not set | venue | TJ-R5 | DR-25 |
| Band price difference, boundary | 100 THB, 18:00 | venue | TJ-R6 | DR-28 |
| Package size, expiry | 10 sessions, not set | package | TJ-R6, TJ-R7 | REQ-015 |
| Payment method | bank transfer only | venue | TJ-R1 | DR-10 |
| Hold duration for slip payments, review window | not set | venue | TJ-R1 | DR-25 |

# 6. Phasing
- **Phase A, court booking:** TJ-R1, TJ-R2 (walk-in), TJ-R3, TJ-R5 (court bookings). Needs REQ-003/005/006/007 (P0) and approval of the manual-payment policy.
- **Phase B, packages and coaches:** TJ-R2 (coach), TJ-R4, TJ-R6 to TJ-R9; REQ-015/016 (P2). Blocked by OD-1, DR-45 and ADR-010.

# 7. Open items needing an owner
1. Approve the manual-payment policy (TJ-R1) as the DR-10 policy for the slip case; Product and Finance.
2. DR-45 coaching rules and OD-1 payee model; Product, Legal and Finance.
3. ADR-010 tax and receipt treatment for prepaid packages; Finance.
4. Package expiry and refund of unused sessions (REQ-015 OD-3).
5. Venue confirmation of every **[CONFIRM WITH VENUE]** value above, including 10 days vs 1 week and the rain reading.
6. Whether LINE becomes a notification channel (REQ-017).

# 8. Handoff for Codex review
Written: this proposal only, as docs. Not changed: BR, REQ, ADR files. Not run: no tests or builds (documentation change); cross-references were checked by `grep` against `docs/`. Not verified: PDF diagram arrows and any figure not stated in the extracted text. Review focus: TJ-R1 against BR-004 and BR-006, TJ-R5 boundary and idempotency, and TJ-R6 extra computation against DR-28.
