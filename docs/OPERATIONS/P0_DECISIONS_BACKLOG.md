# P0 decisions needed — one-page list by decider (2026-12-02)

**Status:** Draft summary by Claude of the open points found in the eleven P0 requirement reviews (`REQ_REVIEWS/`). It is not an approval and it decides nothing. Each row names the review item so the decider can read the context. Rows that need legal advice are marked ⚖: this list does not give legal or accounting advice.
**Source:** `docs/OPERATIONS/REQ_REVIEWS/T1-REQ-001` to `-024-REVIEW.md` (R1 to R24 below), `DECISION_REGISTER.md`. "Blocks" says what waits for the answer. IDs such as R5-C1 mean "review of REQ-005, item C1".
**How to use:** send each section to its decider; when a row is decided, record it in a change record (`CHANGE_RECORDS/`), update the requirement and the register row in the same change, then remove it here.

## 0. Owner: housekeeping that blocks everything
| # | Decision | Blocks |
|---|---|---|
| 0.1 | Enter approver names on the seven change records and the Phase 1 waiver (and an end date for the waiver) | Phase 1 gate; every approval below |
| 0.2 | Accept or amend ADR-015 (toolchain and CI, In review; DR-03) | CI, lint and test tooling (DR-52) |

## 1. Security (with Engineering)
| # | Decision | Review item | Blocks |
|---|---|---|---|
| 1.1 | **DR-04 identity (decided in part 2026-12-24, see its change record; open: MFA factor, DR-29 values, providers):** managed or custom auth, primary identifier (email, phone or both), session and refresh model, token lifetime and permission propagation bound; also the status of ADR-004 and ADR-011 | R1-F1, F2, F6 | Phase 1 item 3; REQ-001 AC-001, 005, 077; REQ-002 invitation ACs |
| 1.2 | **DR-29** lockout and rate-limit thresholds, OTP length and expiry | R1-F2 | REQ-001 AC-075 |
| 1.3 | **MFA reading:** sign-in MFA plus step-up for the actions the matrix marks ✔M (the matrix's proposed reading), and what "privileged action" means | R1-F3, R22-C7 | REQ-001 AC-076, REQ-022 AC-122 |
| 1.4 | **Retention versus append-only:** how erasure, minimisation and retention apply to audit and ledger rows that the application role cannot update or delete (pseudonymisation, crypto-shredding, partition drop, or exclusion) ⚖ | R21-C1 | REQ-021 AC-111 to 114, REQ-007 AC-132; DR-21, OD-3 |
| 1.5 | **Audit mechanics (DR-24):** same-transaction write or external immutable storage; what happens when the audit write for a denied request fails; one store or two for security events | R21-C2, C3, C4 | Phase 1 item 4 beyond AC-110 and 111 |
| 1.6 | Which roles read, export and process audit data (finance? a "security reviewer"?); tenant-visible audit scope | R21-C6, R22-C3 | REQ-021 AC-276; authorization matrix |
| 1.7 | **Platform access without elevation:** which tenant data finance, reviewers and operations may read as part of their function, and what always needs elevation | R22-C1 | REQ-022 AC-069, 118; matrix §8 |
| 1.8 | **Dual control:** two-person always or only above a threshold for commission, refunds, payouts and elevation approval (with DR-16) | R22-C2 | REQ-022 AC-121, 280 |
| 1.9 | Whether a staff override may make a transition the booking table forbids | R5-C3 | REQ-005 AC-095, 243 |
| 1.10 | **Redis down:** which rate limits fail closed or move to the database (authentication and OTP must not fail open) | R24-C3 | REQ-024 AC-288, REQ-001 AC-075 |
| 1.11 | Correlation ID from clients: accept with validation or always generate | R24-C8 | REQ-024 AC-291 |
| 1.12 | Security-sensitive settings (payment provider mode, mock adapter): one person or two | R22 §4, R7 §4 | REQ-022 AC-282, REQ-007 §4 |

## 2. Product
| # | Decision | Review item | Blocks |
|---|---|---|---|
| 2.1 | **Who can suspend** a venue, a court, an organization, a user (owner or platform only), and the target states on reinstatement | R2-C1, R3-C3, R22-C5 | REQ-002 §5 and §8, REQ-003 status list, REQ-022 AC-119, 281 |
| 2.2 | **DR-56:** does a venue stay listed during re-review | R2-C4 | REQ-002 AC-224 |
| 2.3 | Venue lifecycle details: publish with zero courts (blocked or hidden), archive a suspended venue, withdraw a submission, who sets a court to `suspended` | R2 gap 8, §4; R3-C3 | REQ-002, REQ-003 |
| 2.4 | **Court status `maintenance` versus blackout interval:** what the status adds | R3-C2 | REQ-003 AC-010 |
| 2.5 | **DR-26** overnight operating windows, DST rule, timezone change once bookings exist | R3 gap 2, R2 OD-5, OD-6 | REQ-003 AC-086, REQ-002 AC-082 |
| 2.6 | **DR-27** surface, lighting and facility catalogue; shared courts | R3 §4 | REQ-003 AC-009 |
| 2.7 | **DR-19** freshness bound, maximum availability date range, Thai search approach, owner diagnostics scope | R4 | REQ-004 AC-123, 128 |
| 2.8 | **DR-20** sponsored placement at launch, ranking inputs and disclosure wording ⚖ | R4-C5 | REQ-004 AC-014, 239 |
| 2.9 | **DR-25 values** (hold duration, check-in window, horizon, increments, buffers, hold cap) with venue operations | R5 gap 3, R6-C3 | REQ-005 AC-094, REQ-006 AC-257, Phase 1 item 8 |
| 2.10 | **OD-8:** policy for staff-entered walk-in, cash, pay-later and comped bookings | R5 gap 8 | Phase 1 item 8; REQ-005 AC-248 |
| 2.11 | **Reschedule:** deferred (REQ-005 OD-6) or assumed by the maintenance workflow (REQ-003 OD-1) | R5-C2, R6-C4 | REQ-003 AC-010, 088 |
| 2.12 | Confirmed bookings when a venue is suspended or a court is blocked: honour, cancel with refund, or other ⚖ (DR-17) | R5-C4, R22-C6, R2 OD-4 | REQ-002 AC-081, REQ-005 table |
| 2.13 | **Quote lifetime versus hold:** what happens if a quote expires after the hold exists; use of the word "checkout" | R6-C3 | REQ-006 AC-022, 103, 257 |
| 2.14 | Stacking order and who configures it; how a booking that crosses a peak boundary is priced; what a promotion is at launch | R6-C7, gap 2, §4 | REQ-006 AC-098, rule schema |
| 2.15 | **DR-18:** in-app inbox in launch scope, channels, quiet hours | R17-C3 | REQ-017 |

## 3. Finance and Legal ⚖
| # | Decision | Review item | Blocks |
|---|---|---|---|
| 3.1 | **DR-13 / ADR-002:** payment provider, merchant model, who holds funds, settlement, payout method, chargeback liability | R7-C4, C6 | Real payments; REQ-007 gaps 12 to 14 |
| 3.2 | **DR-07:** rounding mode and who bears remainders | R6-C5, R7-C6 | REQ-006 AC-099, REQ-007 |
| 3.3 | **DR-14 / ADR-010:** tax and receipts; whether commission is shown to the player | R6-C6 | REQ-006 AC-102 |
| 3.4 | **DR-16:** refund and payout thresholds, who may execute below the threshold, whether the late-payment refund (DR-09) is pre-approved above the threshold, support-elevation maximum duration | R7-C1, R22 gap 2 | REQ-007 AC-134, 137, REQ-022 AC-117 |
| 3.5 | Ledger chart of accounts (player funds, venue payable, platform fee, provider fee, refunds, chargebacks, rounding) | R7-C5 | REQ-007 AC-131, 136 |
| 3.6 | **DR-21:** data protection owner, request SLAs, retention per data class, consent text, log and notification retention, backups | R21, R4 OD-7, R17 OD-6 | REQ-021 AC-112 to 114, REQ-017, REQ-004 |
| 3.7 | Which notification categories are mandatory under PDPA and consumer rules | R17-C4 | REQ-017 AC-105 |
| 3.8 | **DR-17** venue-initiated cancellation, notice and compensation; limits on venue-configured refund tiers | R3 OD-1, OD-2, R6 gap 6 | REQ-003 AC-010, REQ-006 |
| 3.9 | **DR-23:** documents and KYC level for Thai organisations | R2 OD-2 | REQ-002 AC-085 |
| 3.10 | **DR-15 / ADR-005:** hosting, data region, cross-border limits | R21 OD-7, R24 OD-6 | REQ-024 AC-073, 285 |

## 4. Architecture
| # | Decision | Review item | Blocks |
|---|---|---|---|
| 4.1 | **DR-55:** re-claim step after a late payment, and whether it needs an `expired → confirmed` transition or a new booking | R5-C1 | REQ-005 AC-092, REQ-007 AC-137 |
| 4.2 | **DR-30:** payment and refund state lists (partial refunds, `disputed`) | R7-C2 | REQ-007 AC-258 |
| 4.3 | `orders` versus bookings as the payment subject | R7-C3 | REQ-007 §7, REQ-005 §5 |
| 4.4 | Separate the `/webhooks/{provider}` paths for payments and delivery receipts | R17-C5 | REQ-007, REQ-017 |
| 4.5 | What links a booking, its payment webhook and its notifications (a stored ID); what makes readiness fail; "tenant-safe" log and metric dimensions | R24-C1, C4, C7 | REQ-024 AC-138, 142 |
| 4.6 | **ADR-012 / ADR-006:** search engine and map provider | R4-C3 | REQ-004 read model |
| 4.7 | Event names: agree one name per event across REQ-001, 002, 007, 017 and 022 (`staff.invited` or `staff.assigned`, `payment.refunded` or `refund.completed`, `account.suspended` or `user.suspended`) | R17-C1, R22-C4 | REQ-017 catalogue |

## 5. Engineering and DevOps
| # | Decision | Review item | Blocks |
|---|---|---|---|
| 5.1 | **DR-52** test tooling, CI platform, assertable performance targets; **DR-22** alert thresholds, load model, on-call and severity, RPO and RTO | R4 gap 10, R24-C5 | REQ-004, REQ-024 AC gaps 1 and 9; CI file |
| 5.2 | Runbooks for queue lag and reconciliation mismatch (each AC-141 alert needs one) | R24-C6 | REQ-024 AC-141 |

## 6. Suggested order
1. **0.1, 0.2** (owner, no analysis needed).
2. **1.1 and 1.2** (DR-04, DR-29): they unblock Phase 1 item 3 and the REQ-001 and REQ-002 ACs.
3. **2.9, 2.10 and 3.4** (DR-25 values, OD-8, DR-16): they unblock Phase 1 item 8 (booking).
4. **3.1, 3.2, 4.1, 4.2** (provider, rounding, late payment, payment states): they unblock item 9 (payments).
5. **1.4, 1.5 and 3.6** (retention versus append-only, audit mechanics): the first slice of item 4 (AC-110, 111) can start without them, the rest cannot.
6. Everything else can be decided as each module is reached.

## 7. What is not here
Decisions for P1 and P2 requirements (REQ-008 to 016, 018 to 020, 023) are in `P1_P2_DECISIONS_BACKLOG.md` and `DECISION_REGISTER.md`.
