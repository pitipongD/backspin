# Workshop brief — DR-17 Venue-initiated cancellation, maintenance conflicts, venue suspension and weather

**Status:** Draft facilitation brief. It expands decision sheet 4.5 of `PRODUCT_WORKSHOP_PACK.md` and is meant to run separately from `WORKSHOP_DR-07-08-09-10-25.md`. Recommendations are drafting suggestions, not decisions. No numeric value (notice period, compensation, refund tier) is proposed here: those come from product, finance and legal in the session.  
**Phase 0 link:** backlog items 1 and 12 (`PHASE_0_BACKLOG.md`).  
**Legal flag ⚖:** consumer-facing cancellation and refund wording, and any compensation, need qualified Thai legal review. Engineering and this brief do not decide them.

## 1. What must be decided
DR-17 consolidates these open decisions: REQ-003 OD-1 and OD-2, REQ-002 OD-4, REQ-006 OD-6 and OD-7, and the venue-cancellation path in BR-007.

| # | Question | Source |
|---|---|---|
| Q1 | How confirmed bookings hit by maintenance or a blackout are resolved: reschedule with the player's consent, or cancel under the venue-cancellation policy with a full refund. Who approves, and what notice applies | REQ-003 OD-1, T1-AC-010, T1-AC-088, ADR-014 item 6 |
| Q2 | Minimum notice for maintenance and compensation (if any) for venue-initiated cancellation | REQ-003 OD-2, BR-007 |
| Q3 | Weather closures: a separate policy path from other venue cancellations (BR-007). Refund in full or credit; who may declare a closure; platform minimum vs per-venue setting | BR-007, REQ-006 OD-6 |
| Q4 | Effect of venue suspension (by the platform or the owner) on existing confirmed bookings: cancel and refund through the venue-cancellation path, or honour | REQ-002 OD-4, T1-AC-081 |
| Q5 | Limits on what a venue may configure for player-initiated cancellation: minimum and maximum refund tiers within platform policy | REQ-006 OD-7, BR-018 |
| Q6 | Money flow for venue-initiated refunds: who funds them, who bears the provider fee, whether they are approved automatically or go through the approval thresholds | BR-006, REQ-007 refund flow, DR-16, DR-13 |

## 2. What the repository already fixes (do not reopen)
- A blackout blocks new bookings immediately; existing bookings are never silently modified and must enter a resolution workflow (T1-AC-010, T1-AC-088).
- A blackout and a new hold for the same interval cannot both succeed (T1-AC-087; ADR-014 item 6: the blackout locks the court row, computes free sub-ranges, emits `booking.conflict_detected` for overlapping bookings, and claims the freed range when each booking is cancelled or rescheduled).
- Cancellation and refund eligibility use the policy snapshot attached to the booking (BR-004, BR-007), so a venue policy change never alters an existing booking's terms.
- Venue-cancellation and weather policies are separate paths from player-initiated cancellation (BR-007); refund calculation must be deterministic and explainable.
- The authorization matrix already lets the player accept a reschedule offer ("Resolve maintenance conflict", matrix §7) and lets venue staff with `bookings.manage` cancel or reschedule; every staff override needs a reason and an audit event.
- Refunds are traceable and approved by amount or risk threshold (BR-006, REQ-007); AI cannot approve them (BR-016).
- Venue statuses are decided (DR-12). Suspension blocks new holds (T1-AC-081); its effect on confirmed bookings is the open point Q4.

## 3. Attendees
| Role | Needed for |
|---|---|
| Product owner (decides) | All |
| Legal observer ⚖ | Wording, compensation, consumer terms (Q2, Q3, Q5) |
| Finance representative | Q6 |
| Venue operations, 2–3 venues including an outdoor-court venue | Q1, Q3 |
| Customer support or operations lead | Complaint patterns, notice expectations |
| Engineering lead | Feasibility of the resolution workflow and refund path |
| Note-taker | Capture table |

Names are not recorded yet; enter them before the session.

## 4. Pre-work
| # | Task | Owner | Done |
|---|---|---|---|
| 1 | Venues describe how maintenance and weather cancellations are handled today: how often, how much notice customers get, what customers receive (refund, credit, reschedule) | unassigned | |
| 2 | Support lists real complaints about venue-initiated cancellations | unassigned | |
| 3 | Finance states how a refund and its provider fee would be treated against a venue's payable (input needed even though DR-13 is open) | unassigned | |
| 4 | Legal reviews the options in §6 and flags any that cannot be offered to consumers as worded | unassigned | |
| 5 | Engineering sketches the player-facing flow for each option (offer, accept, decline, expiry) and the data needed to tell a venue-initiated cancellation from a player-initiated one | unassigned | |
| 6 | Send pre-reads and the agenda (draft invitation: `WORKSHOP_INVITATIONS.md`) | unassigned | |

## 5. Pre-reads (about 30 minutes)
1. `BUSINESS_RULES.md` BR-004, BR-006, BR-007, BR-018.
2. `REQUIREMENTS/T1-REQ-003-COURT-INVENTORY.md` §5, §6, §15; `T1-REQ-002-ORGANIZATION-VENUE.md` §5 and §15; `T1-REQ-006-PRICING-POLICY.md` §15.
3. `ADR/ADR-0014-COURT-OCCUPANCY-CONCURRENCY.md` item 6.
4. `SECURITY/AUTHORIZATION_MATRIX.md` §7 and §8.
5. This file §6.

## 6. Decision sheets

### Q1 Maintenance and blackout conflicts
- **A (recommended default in the register):** the venue may reschedule only with the player's consent; otherwise it cancels and the player is refunded in full, with notice.
- **B:** as A, plus compensation (for example credit) when notice is short (see Q2).
- **C:** the venue chooses per case with platform limits.

Questions: what happens if the player does not respond to a reschedule offer (offer expiry, then cancel with refund, or keep the booking)? Who approves a venue-initiated cancellation: the venue manager alone, or also the platform above some volume? Can a venue cancel many bookings in bulk, and if so what limits apply? Which player-facing states and notifications are needed (offer, accepted, declined, expired, cancelled by venue)?

### Q2 Notice and compensation
Questions: is there a minimum notice for planned maintenance? Is compensation required, optional or not offered at launch? If offered, who funds it, and does it count as a refund or a credit? ⚖ Any promise made to consumers needs legal review.

### Q3 Weather
- **A:** weather closures follow the same full-refund rule as Q1.
- **B:** credit instead of refund for weather.
- **C (pack option):** configurable per venue with a platform minimum.

Questions: who declares a weather closure (venue staff with `bookings.manage`)? Does it apply to outdoor courts only? Is there a required reason or evidence? Does the refund or credit apply automatically to all affected bookings? ⚖ Whether a credit instead of a refund is acceptable to consumers needs legal review.

### Q4 Venue suspension and existing bookings
- **A:** suspension by the platform cancels affected confirmed bookings through the venue-cancellation path with full refund and notice.
- **B:** confirmed bookings are honoured unless the suspension reason prevents it.
- **C:** decided case by case by platform operations.

Questions: does an owner-initiated unpublish differ from a platform suspension? Who handles stranded players? What is shown to players?

### Q5 Limits on venue-configured refund tiers
Questions: what is the platform minimum refund for player-initiated cancellation (if any) and what is the maximum a venue may retain? Are tiers shown to the player before payment in plain Thai (BR-007, BR-018)? Does a venue change affect only future bookings (it must, per the policy snapshot rule)? ⚖ Consumer-protection limits on retained fees need legal review.

### Q6 Money flow
Questions: is a venue-initiated refund funded from the venue's payable (deducted in the next settlement statement, BR-018) or paid by the platform and recovered? Who bears the provider fee on the refund (compare DR-09)? Are venue-initiated full refunds approved automatically by policy or do they use the approval thresholds (DR-16)? Record the answers as questions for DR-13 and DR-16 if finance cannot decide.

## 7. Agenda (about 2 hours)
| Time | Item | Output |
|---|---|---|
| 0:00 | Goals; what is already fixed (§2); how decisions are recorded | Shared frame |
| 0:10 | Q1 maintenance conflicts (30 min) | Chosen option, offer and expiry rule, approver |
| 0:40 | Q2 notice and compensation (20 min) | Rule or deferral to legal with date |
| 1:00 | Q3 weather (20 min) | Chosen option, who declares |
| 1:20 | Break (10 min) | |
| 1:30 | Q4 suspension (15 min) | Chosen option |
| 1:45 | Q5 refund-tier limits (15 min) | Rule or deferral to legal with date |
| 2:00 | Q6 money flow and read-back (15 min) | Completed capture table |

Ground rules: decide, or defer with a named owner and a date. Do not decide DR-13 or DR-16 here; record the dependency.

## 8. Decision capture table
| Q | Final wording | Chosen option | Rule or values | Decided by (name) | Date | Follow-ups (owner, due) | Documents to update |
|---|---|---|---|---|---|---|---|
| Q1 | | | | | | | REQ-003 (OD-1), BR-007, REQ-005, matrix §7, REQ-017 templates |
| Q2 | | | | | | | REQ-003 (OD-2), BR-007 |
| Q3 | | | | | | | BR-007, REQ-006 (OD-6) |
| Q4 | | | | | | | REQ-002 (OD-4, T1-AC-081), REQ-022 |
| Q5 | | | | | | | REQ-006 (OD-7), BR-007, BR-018 |
| Q6 | | | | | | | REQ-007, BR-006, DR-13, DR-16 |

## 9. After the session
1. Write a change record with the named approver for the DR-17 decision (`CHANGE_RECORDS/TEMPLATE.md`); mark DR-17 Decided in `DECISION_REGISTER.md`.
2. Update `BUSINESS_RULES.md` BR-007 (separate venue-cancellation and weather paths), the matching ODs in REQ-002, REQ-003 and REQ-006, and the CONFIGURABLE register for any new configurable values.
3. Check whether bookings need a field to tell venue-initiated from player-initiated cancellation (the REQ-005 transition table has `confirmed → cancelled` for both) and whether the booking state list needs a change record (BR-004 states are frozen).
4. Add acceptance criteria through a requirement review; close TRACEABILITY_MATRIX gap G-06 only when they exist.
5. Send the consumer-facing wording to legal before it reaches UI or notification templates (REQ-017).
6. Hand deferred items to named owners with dates.

## 10. Parking lot
DR-13 provider and merchant model; DR-16 approval thresholds; DR-14 tax treatment of refunds and credits; DR-21 retention of dispute evidence; REQ-018 dispute handling.
