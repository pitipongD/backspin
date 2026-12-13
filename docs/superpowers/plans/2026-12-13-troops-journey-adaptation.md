# Troops Journey Adaptation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Produce one docs-only deliverable, `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md`, that maps Troops Sukumwit's TO-BE journey onto TENNIS ONE requirements and proposes the missing rules.

**Architecture:** Venue-configurable policy (approach A) delivered in two phases (C). The deliverable only *proposes*; `BUSINESS_RULES.md` and `T1-REQ-*` files are not edited. Style follows existing proposals such as `docs/OPERATIONS/DR-55-CROSS-TENANT-AND-LATE-PAYMENT-PROPOSAL.md` (read it first for headings and tone).

**Tech Stack:** Markdown only. Verification by `grep`/`ls`.

**Spec:** `docs/superpowers/specs/2026-12-13-troops-journey-adaptation-design.md`

## Global Constraints

- No code, no edits to existing REQ/BR/ADR files; no new dependencies.
- Troops values are [CONFIGURABLE] venue policy, never hard-coded (BR register, DR-25, DR-28).
- Never weaken BR-006: payment is not "paid" without verification; booking states stay `draft → held → awaiting_payment → confirmed → checked_in → completed` (BR-004).
- Money in integer minor units (BR-005); times UTC, venue timezone for display (BR-003).
- Every proposed item is tagged **[PROPOSED]**; venue-confirmable answers tagged **[CONFIRM WITH VENUE]**.
- Proposed acceptance criteria use provisional IDs `TJ-AC-n` (real `T1-AC` numbers are assigned at merge, to avoid collisions; the highest seen is T1-AC-373).
- Source facts come from the PDF as read: booking unit 1 h; walk-in horizon 10 days (or 1 week); coach horizon 1 month, next month done by the 20th; cancel 3 times (config); reschedule once, 24 h notice; bank transfer only; rain >40 min counts as 1 h, <40 min gives a token for a full hour, admin marks rain with time; package day/night price, difference 100 THB around 18:00.
- Write in English with Thai terms for Troops-specific words where useful; no secrets or personal data.

## Review Focus

- Admin verifies a slip after the hold has expired: follows DR-09/DR-55 re-validation, never silently confirms a taken slot.
- Same slip uploaded twice or for two bookings: only one payment is accepted.
- Rain marked for an interval that overlaps bookings of several courts and a coach package session: each gets token/credit exactly once.
- Customer holds day package and books a night slot: the extra is a quote line, and a second player adds extra only once per session.
- Coach cancels or is replaced by the backup coach after the package sold: balance, payee and settlement follow the stored terms.

## Task 1: Skeleton and AS-IS → TO-BE mapping table

**Files:**
- Create: `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md`

**Interfaces:**
- Produces: section headings `## 1. Scope and sources`, `## 2. Mapping`, `## 3. Proposed rules`, `## 4. Proposed answers to open questions`, `## 5. Venue policy values (Troops)`, `## 6. Phasing`, `## 7. Open items`; mapping row IDs `M-01…`, referenced by Task 2.

- [ ] **Step 1: Read** `DR-55-CROSS-TENANT-AND-LATE-PAYMENT-PROPOSAL.md` and copy its header/status block format.
- [ ] **Step 2: Write section 1** (source PDF, date 2026-12-13, status Draft, approach A+C, link to the spec, note that PDF text order was reconstructed from extracted text and diagram arrows were not inspected).
- [ ] **Step 3: Write section 2** as a table with columns `ID | Journey (Customer court / Coach package) | AS-IS | TO-BE | Platform capability (REQ/BR/AC) | Gap`, one row per TO-BE step: customer steps 1-6 (browse, choose court/date/time, review/confirm, pay + upload slip, admin verify, confirmed) and coach/package steps 1-11 (set up packages, sell, buy, book session, manage court availability, view/manage schedule, check-in QR, review monthly classes, review coach payment, track usage). Take the platform column from the mapping table in the spec; cite only existing IDs.
- [ ] **Step 4: Verify** with `grep -c '^| M-' docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md`; expected ≥ 17.

## Task 2: Proposed rules with provisional acceptance criteria

**Files:**
- Modify: `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` (section 3)

**Interfaces:**
- Consumes: mapping row IDs from Task 1.
- Produces: rule IDs `TJ-R1…TJ-R9` and `TJ-AC-1…` used by sections 5-7.

Each rule gets: statement, why (PDF source line), related BR/REQ/DR, policy values it introduces, and 2-3 Given/When/Then criteria. Rules:

- [ ] **Step 1: TJ-R1 manual slip payment.** Method `bank_transfer_slip`: booking stays `awaiting_payment`; slip stored as private file; admin verification posts a ledger entry then confirms; hold TTL ≥ admin review window (value is policy); duplicate slip or amount mismatch rejected; late verification after expiry re-validates the slot (DR-09/DR-55) else refund path. Criteria include the duplicate-slip and expired-hold cases from Review Focus. Mark that this *is* the DR-10 policy gap and lists who may verify, audit event, and ledger treatment as required content.
- [ ] **Step 2: TJ-R2 booking horizons by actor** (walk-in 10 days, coach 1 month, coach deadline "next month by the 20th") as policy values per role.
- [ ] **Step 3: TJ-R3 cancellation count** (3, config) and **TJ-R4 reschedule** (limit 1, notice 24 h, coach and court re-selected explicitly; fills G-03).
- [ ] **Step 4: TJ-R5 rain** (admin weather closure with start/end; threshold 40 min; ≥ threshold counts as a used full hour, below issues a `token` entitlement entry valid for one full-hour booking; applies per affected booking once, idempotent).
- [ ] **Step 5: TJ-R6 package time-band and extras** (package has `day|night` band; cross-band use produces an "extra" quote line equal to the band difference; extra player, racket rental, ball basket, new balls are optional add-on lines; second player pays extra on site recorded as a staff-entered payment under TJ-R1).
- [ ] **Step 6: TJ-R7 package–coach binding** (allow-list of coaches, primary + backup; payee follows the coach who delivers or sells per venue term, settlement split via REQ-016 AC-205; payee model remains OD-1).
- [ ] **Step 7: TJ-R8 session deduction** (QR check-in/completion posts one ledger entry atomically and idempotently, REQ-015 AC-198/199) and **TJ-R9 monthly coach settlement report** (per coach, from completed sessions, finance approval, Phase B).
- [ ] **Step 8: Verify** `grep -c '^### TJ-R' docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` equals 9 and every rule has at least two `TJ-AC-` lines.

## Task 3: Answers, policy values, phasing, open items

**Files:**
- Modify: `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` (sections 4-7)

**Interfaces:**
- Consumes: rule IDs from Task 2.

- [ ] **Step 1: Section 4**, answers to the PDF's open questions, copied from the spec's list, each tagged **[CONFIRM WITH VENUE]**; add package expiry as an open value, backup coach rule, and "coach adds lesson to a court-only booking".
- [ ] **Step 2: Section 5**, table `Policy value | Troops value | Scope (venue/role) | Rule | DR`, rows: booking unit 1 h; walk-in horizon 10 days; coach horizon 1 month; coach deadline day 20; cancellation count 3; reschedule limit 1; reschedule notice 24 h; rain threshold 40 min; day/night price difference 100 THB at 18:00; package size 10 sessions; payment method bank transfer only. Mark values not given in the PDF as `not set`.
- [ ] **Step 3: Section 6**, Phase A (TJ-R1, R2, R3, R4, R5 for court bookings) and Phase B (TJ-R6-R9, REQ-015/016, blocked by OD-1, DR-45, ADR-010).
- [ ] **Step 4: Section 7**, list decisions needing owners: DR-10 policy approval, DR-45, OD-1, ADR-010 tax on prepaid packages, package expiry, refund of unused package.
- [ ] **Step 5: Verify** all seven headings exist: `grep -c '^## [1-7]\.' docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` expected 7.

## Task 4: Cross-reference check and handoff

**Files:**
- Modify: `docs/OPERATIONS/TROOPS-JOURNEY-ADAPTATION.md` (fixes only)

- [ ] **Step 1: Existence check.** Extract every `T1-AC-\d+`, `BR-\d+`, `DR-\d+`, `OD-\d+`, `REQ-\d+` cited and confirm each exists with `grep -rq` under `docs/`; fix or remove any that do not.
- [ ] **Step 2: Consistency check.** Confirm no rule contradicts BR-004/006 (no booking confirms without verified payment) and no Troops number appears outside section 5 except as a quoted policy default.
- [ ] **Step 3: Handoff note.** Append a short "Handoff for Codex review" section (what is proposed, what is unverified, what was not run) as `CLAUDE.md` requires; state that nothing was tested because the change is docs-only.
- [ ] **Step 4: Commit** the spec, plan and deliverable by path only when the user asks for a commit; message `Add Troops journey adaptation proposal (docs only)`.
