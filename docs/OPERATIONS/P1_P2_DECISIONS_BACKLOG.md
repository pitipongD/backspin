# P1 and P2 decisions needed — one-page list by decider (2026-12-02)

**Status:** Draft summary by Claude of the open points found in the thirteen P1 and P2 requirement reviews (`REQ_REVIEWS/`: REQ-008 to 016, 018 to 020, 023). It is not an approval and it decides nothing. Rows that need legal or accounting advice are marked ⚖: this list gives none. It is the companion of `P0_DECISIONS_BACKLOG.md`; it does not repeat the P0 rows.
**Source:** `docs/OPERATIONS/REQ_REVIEWS/T1-REQ-008` to `-023-REVIEW.md` (written R8 to R23 below) and `DECISION_REGISTER.md` (tiers P1, P2 and G). "Blocks" says what waits for the answer. "R14-C2" means "review of REQ-014, item C2".
**How to use:** send each section to its decider; when a row is decided, record it in a change record (`CHANGE_RECORDS/`), update the requirement, the register row and the review item in the same change, then remove it here.
**Scope note:** none of these requirements is in the Phase 1 gate. Rows marked **(early)** touch P0 work (a state, a table or an event the P0 slice will create) and are worth deciding before that code is written.

## 0. Owner: roles that do not exist yet
| # | Decision | Blocks |
|---|---|---|
| 0.1 | Name a **Tournament Product Owner**. Fifteen rows below (sections 1 and 2) are addressed to that role and no one holds it. | All of section 1; REQ-010 to 014 approval |
| 0.2 | Name an owner for moderation and support staffing (Operations) | REQ-009, REQ-018 |

## 1. Tournament Product Owner (with Architecture, Operations or Legal where marked)
Most rows depend on ADR-008 (rule profiles, still Open). Decide DR-35 first; it names the formats of the first release.

| # | Decision | Review item | Blocks |
|---|---|---|---|
| 1.1 | **DR-35 engine scope:** rule profiles, formats, scoring profiles, seeding and bye policies, PRNG algorithm and version pinning, multi-venue events | R10-C7, R12 §4, R13-C6, R14 gap 1 | REQ-010 to 014 ACs for formats, scoring and draw |
| 1.2 | **DR-36 governance:** the event state list; when configuration freezes and what is frozen; who approves amendments, re-draws and result corrections (one person or two); dispute window and adjudicator | R10-C1, C2, C3; R12-C8; R14-C6, C7 | REQ-010 AC-035, 150; REQ-012 AC-163; REQ-014 AC-047, 178 |
| 1.3 | **Official and sanctioned events:** what the words mean, who may mark an event official, what organizer verification proves ⚖ | R10-C8 | REQ-010 AC-151 |
| 1.4 | **DR-37 registration:** when capacity is taken, what `confirmed` requires, waitlist promotion and its order against draw replacement, doubles capacity, refund and substitution by withdrawal timing, rating use in eligibility ⚖ | R11-C1, C3, C5; R12-C2, C3 | REQ-011 AC-036, 156, 159, 160; REQ-012 AC-163 |
| 1.5 | Eligibility exceptions: who may approve, whether an organizer may approve their own or a related entry, and what happens to a draw when eligibility changes after the freeze | R11-C7; R12-C5 | REQ-011 AC-037, 157 |
| 1.6 | Draw regeneration: limits, visibility and audit of discarded drafts; where the seed comes from; whether a second person approves the first draw | R12-C4, C8 | REQ-012 AC-161 |
| 1.7 | Who is told of a draw revision (all entrants or the affected) and what the impact analysis must contain | R12-C6 | REQ-012 AC-041, 163 |
| 1.8 | Doubles: capacity unit (pairs or players), invitation and partner-change rules after the draw | R11-C3; R12-C7 | REQ-011, REQ-012 |
| 1.9 | **DR-38 scheduling:** solver approach (spike first), what availability data is collected for players and officials, weather and delay authority and resume rules, how a draw revision affects a published schedule, court-use charges between organizer and venue (with Finance) | R13-C4, C6, C7, C8 | REQ-013 AC-170, 171; payments |
| 1.10 | **DR-39 live scoring:** one scorer or arbitration, live-feed mechanism (SSE or WebSocket), who owns standings and tie-break calculation (G-19) | R14-C2, C9 | REQ-014 AC-045, 174, 176; round-robin advancement (REQ-012) |
| 1.11 | Result handling: whether a completed but unverified match has a public wording, how offline conflicts are resolved and which clock orders events, what a correction does to rounds already played, whether `postponed` is a result or a schedule state | R14-C3, C4, C5, C6, C8 | REQ-014 AC-177, 179, 047 |
| 1.12 | Who owns tournament result disputes (REQ-014 and REQ-018 each point at the other) | R14-C1; R18-C2 | REQ-014 §14; REQ-018 §3 |

## 2. Product
| # | Decision | Review item | Blocks |
|---|---|---|---|
| 2.1 | **DR-40 player profile:** default visibility and who "others" are; friends model; whether date of birth is collected; rating model at launch (self-declared only?); whether event participation overrides a private profile ⚖ | R8-C1, C2, C3, C4, C6 | REQ-008 AC-144, 147, 148; REQ-011, REQ-014 public lists |
| 2.2 | Blocks versus existing shared activity: two blocked players who share a booking, a match or an entry | R8-C5; R9-C7 | REQ-008 AC-146, REQ-009 |
| 2.3 | **DR-43 community:** messaging at launch, waiting list for full matches, what "full" counts (accepted only or plus pending), match and request state lists, whose visibility applies, coarse location for unlinked matches | R9-C1, C2, C3, C4, C6, C10 | REQ-009 AC-031, 191, 192 |
| 2.4 | **DR-44 membership:** what an included hour is worth and where it is reserved (quote, hold or confirmation), expiry of unused hours, behaviour of confirmed bookings when a membership is suspended, whether a plan survives venue suspension ⚖ | R15-C4, C5, C6, C7, C9, C10 | REQ-015 AC-198, 199, 200, 202 |
| 2.5 | **DR-45 coaching:** one booking or two for coach and court, group lesson minimums and their refunds, coach cancellation penalties and replacement, court maintenance versus a lesson, who confirms completion | R16-C2, C5, C6, C7, C12 | REQ-016 AC-052, 203, 204 |
| 2.6 | **DR-46 reviews and disputes:** review window, labels and anonymity, venue reply rules, dispute window, penalty ladder, retaliation signals, whether a booking in dispute can be reviewed | R18-C4, C6, C8, C9, C13 | REQ-018 AC-056, 208 to 213 |
| 2.7 | **DR-53 (early):** outcome states of a `disputed` booking and whether a dispute before play blocks the slot | R18-C1 | REQ-005 state machine; REQ-018 |
| 2.8 | **DR-41 analytics:** metric catalogue, freshness (near real time or daily), small-count suppression for venue as well as platform reports, timezone for platform reports | R19-C7, C8, C10 | REQ-019 AC-058, 181 |
| 2.9 | **DR-47 AI assistant:** first personas and tools, which actions are low risk, whether a user may approve their own consequential action, disclosure wording and Thai quality bar, cost budget | R20-C1, C3, C11 | REQ-020 AC-061, 063, 218, 219 |
| 2.10 | **DR-42 mobile:** web-only or app at launch (decides which ACs have a subject), minimum OS and browser versions, whether a version gate may block payment recovery, where staff check-in and scoring ship | R23-C1, C6, C10, C11 | REQ-023 AC-185, 186, 190 |
| 2.11 | Push and lock-screen content: what counts as sensitive in a preview | R23-C13 | REQ-023 AC-055 link |
| 2.12 | Prize or wager fields in an event: say "no field exists" or reject such content | R10 §4 | REQ-010 |

## 3. Finance and Legal ⚖
| # | Decision | Review item | Blocks |
|---|---|---|---|
| 3.1 | **Event cancellation refunds:** the refund path for paid entries, who bears the provider fee, limits on what organizers may set | R10-C4; R11-C4 | REQ-010 AC-153; REQ-011 |
| 3.2 | **Entry payment:** who pays for a doubles entry (captain or share); whether a fee or cancellation terms are snapshotted for an entry as bookings are | R11-C4, C9; R10-C9 | REQ-011, REQ-006 reuse |
| 3.3 | **DR-44 recurring billing and money model:** provider support for recurring charges, who is the seller for platform or organization scope plans, who funds platform discounts, tax and revenue recognition of prepaid hours, cancellation effect and refunds of used benefits, stored-value rules | R15-C1, C2, C3, C8 | REQ-015 AC-200; REQ-007 settlement |
| 3.4 | **DR-45 coach relationship:** employee, contractor or platform payee; tax, liability and who is the payee in the split | R16-C1 | REQ-016 AC-205; REQ-007 |
| 3.5 | **DR-46 legal position:** review content, takedown, venue right of reply, dispute window versus the provider chargeback window, evidence retention | R18-C3, C9, C10 | REQ-018 |
| 3.6 | **DR-47 AI terms:** provider, region, prompt and output retention, no-training terms, transcript retention and data subject requests | R20-C10 | REQ-020 |
| 3.7 | **Minors (ADR-011 / DR-34):** age threshold and guardian flow; whether tournament entry, lessons, open matches and the assistant are gated | R8-C3; R9-C11; R11 gap 10; R16-C9; R20-C12 | REQ-008 AC-148; REQ-009 AC-196; REQ-016 AC-207 |
| 3.8 | Public lists naming players (entries, draws, schedules, results, live scores): visibility and legal basis | R8-C4; R11-C8; R14-C10 | REQ-011 AC-147; REQ-012 to 014 |
| 3.9 | Message and evidence retention against moderation needs (message expiry, dispute evidence, report runs) | R9-C5; R18-C10; R19-C11 | REQ-009 AC-195; REQ-018; REQ-019 |
| 3.10 | Venue-level report data class (revenue and refunds are C3) and what a role without `finance.view` may see | R19-C3 | REQ-019 AC-058; matrix |

## 4. Security (with Engineering)
| # | Decision | Review item | Blocks |
|---|---|---|---|
| 4.1 | **Authorization matrix rows to add:** tournaments (create, edit, publish, amend, cancel), open matches, Moderator, Referee/Scorer, Coach, Guardian, AI, and report export; event-scoped roles and who grants the first organizer role | R10-C6, gap 1; R14 gap 5; R16-C11; R18-C7; R19-C4 | Every P1 and P2 ACs on isolation |
| 4.2 | **DR-55 (early):** the policy or controlled write path for `tournament_block` rows across tenants; what happens to a published schedule when a court grant is revoked | R13-C1, C2 | REQ-013; REQ-010 AC-152 |
| 4.3 | Audit list: add publish, amend, cancel, draw and result actions, entry exceptions, dispute decisions, membership adjustments, device revocation, approval decisions and kill-switch changes to REQ-021's audited classes | R10 gap 10; R11 gap 11; R12 gap 10; R13 gap 10; R14 gap 12; R15 gap 11; R16 gap 11; R18 gap 10; R19 gap 10; R20 gap 16; R23 gap 14 | REQ-021 AC-110; all those ACs |
| 4.4 | **AI boundary:** AI tools may not call publish, approve, reschedule, correct or verify; who is the actor when an approver executes a consequential action; kill switch scope, interval and whether two people engage it; what the assistant returns for C3 data and for citations that could leak | R20-C1, C2, C4, C5, C6, C8 | REQ-020 AC-062, 215 to 217 |
| 4.5 | **Devices and sessions:** how a device links to a session and refresh-token family (ADR-004), who may revoke a device, where the push token is stored and in what class, cached data on lost devices, rooted-device policy and certificate pinning | R23-C3, C4, C5, C8, C12 | REQ-023 AC-185, 188; ADR-004 |
| 4.6 | Fraud and integrity: draw regeneration, scorer collusion and live-score spoofing, whether a public live feed is a betting-input risk | R12-C4; R14 §4 | REQ-012, REQ-014; THREAT_MODEL §8 |
| 4.7 | Elevated report runs: what the venue sees of a platform access and how it is recorded | R19-C5 | REQ-019 AC-184; REQ-022 |

## 5. Architecture
| # | Decision | Review item | Blocks |
|---|---|---|---|
| 5.1 | **Occupancy semantics (early):** whether `completed` keeps its `court_occupancy` row (DR-53); how a rescheduled match moves occupancy atomically and what happens when the new slot was booked by a consumer; the same for a coach (two rows created in one transaction, lock order) | R13-C1, C5; R16-C3, C4 | ADR-014; Phase 1 item 7; REQ-013, REQ-016 |
| 5.2 | Solver spike (OD-1) and reproducibility: timed-out partial results versus REQ-012's determinism | R13-C3 | REQ-013 AC-172 |
| 5.3 | Concurrency and ordering: two scorers and the sequence rule, offline clock versus sequence, the idempotency key lifetime on a client | R14-C2, C4; R23-C9 | REQ-014 AC-174, 177; REQ-023 |
| 5.4 | Ledger and settlement views: which source is authoritative for an unsettled period, who is told of a variance, how an old metric definition is kept when a read model is rebuilt, and whether a separate analytics store is needed | R19-C1, C2, C9, C12 | REQ-019 AC-180, 183 |
| 5.5 | Shared checkout for entries, memberships and lessons: which module prices them, snapshots fee and terms, and handles late payment (the `orders` question P0 R7-C3 and DR-55) | R10-C9; R11 gap 1; R15 gap 1; R16 gap 1 | REQ-006, REQ-007 reuse |
| 5.6 | Tables that overlap existing ones (`user_profiles` versus `player_profiles`, `blocks` versus relationships, `moderation_cases` shared by REQ-009 and 018, `tournament_venues`) | R8-C7; R9-C8; R10-C7 | ERD review |
| 5.7 | Event names for all P1 and P2 events, with recipients (same exercise as P0 item 4.7) | R9-C9; R10 to R20 and R23 event items | REQ-017 catalogue |

## 6. Engineering and DevOps
| # | Decision | Review item | Blocks |
|---|---|---|---|
| 6.1 | **DR-52 (with the P0 row 5.1):** assertable performance targets for the solver, score entry latency, live-feed lag, report latency and low-end mobile devices | R13 gap 12; R14 gap 15; R19 gap 14; R23 gap 11 | REQ-013, 014, 019, 023 AC gaps |
| 6.2 | Store accounts, signing and release ownership for any mobile app | R23 §4 | REQ-023; ADR-003 |
| 6.3 | Release gates: determinism check failures at zero (REQ-012), red-team review before each AI tool (REQ-020) | R12 §4; R20 gap 17 | REQ-012, REQ-020 |

## 7. Suggested order
1. **0.1** and **ADR-008 / DR-35 (1.1)**: nothing in section 1 can be decided without an owner and the format list.
2. **2.7 / DR-53 and 5.1 (occupancy)**, and **4.2 / DR-55**: they touch tables and states the P0 slice creates; decide them before that code is written (rows marked early).
3. **4.1 (authorization rows) and 4.3 (audit list)**: they are cheap and unblock the isolation and audit ACs of every P1 and P2 requirement.
4. **3.7 (minors) and 2.1 (profile policy)**: they gate REQ-008, 009, 011, 016 and 020 together.
5. **1.2, 1.4, 1.10 (tournament governance, registration, scoring)** before REQ-010 to 014 are built.
6. **3.3 and 3.4 (membership and coaching money model)** only after the P0 provider and tax decisions (P0 rows 3.1, 3.3).
7. Everything else when its module is reached.

## 8. What is not here
- The P0 rows (see `P0_DECISIONS_BACKLOG.md`).
- Decisions in the UX tier (DR-48 to DR-50) beyond the rows that point at them; they are in `DECISION_REGISTER.md`.
- Review items that need only a wording fix or an AC draft; those are listed in each review's recommendation.
- REQ-017, 021, 022 and 024 follow-ups that are P0 and already listed in the P0 file.
