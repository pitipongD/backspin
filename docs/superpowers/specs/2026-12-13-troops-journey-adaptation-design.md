# Design: Adapt "Troops Journey" (AS-IS → TO-BE) to TENNIS ONE

Status: **Draft for approval** (2026-12-13). Docs-only; no code, no change to existing requirements until approved.
Source: `~/Downloads/Troops Journey.pdf` (Troops – Sukumwit, 1 page, AS-IS and TO-BE journeys).

## Intent and why
Troops Sukumwit runs on LINE chat, a monthly Google Sheet per court/day, bank-transfer slips posted to a LINE group, and manual monthly coach pay. We treat the **TO-BE** journey as the target and show how the platform serves it, so Troops can be the pilot venue and the same rules serve later venues.

## Goals
- One deliverable: `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` with:
  1. Table AS-IS step → TO-BE step → platform capability (REQ / BR / AC) → gap.
  2. **[PROPOSED]** rules for each gap, written as venue policy values, not code paths.
  3. Proposed answers to the PDF's open questions, flagged for the venue to confirm.
  4. Phasing: Phase A court booking + slip payment; Phase B packages, coaches, coach payout.
- Every Troops-specific number is a [CONFIGURABLE] venue policy value (DR-25 register), never hard-coded.

## Non-goals / anti-goals
- No implementation, no edits to `BUSINESS_RULES.md` or REQ files in this step (proposals only; merge after approval, as done for DR-04/24/53/55).
- No Troops-only code path. A design that only works for Troops is a failure.
- Do not weaken BR-006 (no "paid" without verification) to fit the slip flow.

## Approaches considered
- **A. Venue-configurable policy (chosen).** Generic engine, Troops values as config. Cost: must write manual-payment (DR-10) and reschedule (G-03) rules first.
- **B. Troops-specific flow.** Fastest, but violates the no-hard-coding rule (BR register, DR-28) and does not transfer.
- **C. Phasing (chosen with A).** Court booking + slip payment first; packages/coaches later (REQ-015/016 are P2; payee model OD-1 and DR-45 are open).
Chosen by the product owner on 2026-12-13: **A + C**.

## Mapping of TO-BE and Troops rules to the platform (summary)
| Troops rule / step | Platform fit | Proposal |
|---|---|---|
| Browse, pick court/date/time, confirm | REQ-005 hold → quote | As-is flow; booking unit 1 h = venue slot config |
| Upload slip, admin verifies | BR-006, DR-10 (policy unwritten) | New **manual payment method**: slip upload → `awaiting_payment` hold → admin verify → ledger entry → `confirmed`. Hold TTL must cover admin review; late verification follows DR-09/55 re-validation |
| Walk-in booking horizon 10 days; coach 1 month, complete by the 20th | BR-003 horizon (DR-25), REQ-015 priority window | Two horizon values by actor role; coach monthly-lock deadline as policy |
| Cancel up to 3 times (config) | BR-007 | Per-customer cancellation-count limit as policy value |
| Reschedule once, ≥24 h notice | G-03 (no rule) | Reschedule limit + notice window as policy; keeps coach/court re-selection explicit |
| Rain: admin marks time; >40 min counts as 1 h, <40 min → token for a full hour | BR-007 weather path | Weather closure event by staff with interval; threshold minutes as policy; token = entitlement entry (REQ-015 ledger) |
| Package day/night price; night package may play day, day package pays extra at night | REQ-015, DR-28 | Package carries time-band; extra charge computed by quote line (difference), not by price override |
| Two players, one package: pay extra on site | REQ-016 | Extra-player and equipment (racket, ball basket, new balls) as optional quote add-ons |
| Package bound to selling coach, backup coach allowed; money to selling coach | REQ-016, OD-1 | Allow-list of coaches per package; settlement split terms (T1-AC-205); payee model stays OD-1 |
| QR check-in deducts 1 session | T1-AC-198 | Deduction posted atomically at check-in/completion, idempotent |
| Monthly coach payout | BR-006 payouts | Monthly settlement report by coach; finance approval; Phase B |

## Proposed answers to the PDF's open questions (venue to confirm)
- Edit after the booking cut-off: allowed only as reschedule within policy; otherwise cancel.
- Multiple packages at once: yes. Expiry: yes, explicit per package (value to set).
- Coach cancels: full refund or free reschedule for the player, penalty per OD-4.
- Court-only booking that wants a coach: add-on lesson if coach and court are both free; priced as a quote line.

## Constraints
BR-003/004/005/006/007/008, DR-09/10/25/28/45, CLAUDE.md (docs first, wait for approval before implementing), existing Draft/[PROPOSED] conventions.

## Left to the builder
Exact AC numbering, wording of proposed rules, and file layout of the deliverable.
