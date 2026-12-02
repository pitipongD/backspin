# T1-REQ-012-DRAW-SEEDING

**Domain:** Draw & Seeding  
**Priority:** P1  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15). Seeding, bye and replacement policies are defined by the event's approved rule profile (ADR-008, open); this document defines how the platform records, reproduces and audits whatever policy is chosen.  
**Business rules:** BR-010, BR-011, BR-016 (AI draft), BR-001, BR-015 (notices), BR-017  
**Decisions:** ADR-008 (Open), ADR-009 (seeds from an external rating, OD-4; Open)

## 1. Purpose
Generate competition draws deterministically from frozen entries and a recorded rule profile, algorithm version and seed; require human approval before publication; and handle post-publication changes with full version history and notification.

## 2. Actors
Tournament organizer/director (generates, approves, publishes); players and participants (view); referee/scorer (consume); AI assistant (may draft only, BR-016); system.

## 3. Scope
**In:** entry freeze; seeding input and policy; draw generation for formats the engine supports (single elimination, double elimination, round robin, group-to-knockout, consolation, configured structures per BR-010); bye allocation; draw versions; approval and publication; corrections after publication; standings inputs for group stages.  
**Out:** scheduling (REQ-013), scoring (REQ-014), rating calculation (ADR-009). Formats outside the engine are rejected, not approximated.

## 4. Preconditions
Event is published with a frozen configuration and rule profile (REQ-010); entries closed or explicitly frozen (REQ-011); seeds, if any, provided by an authorised person with source recorded.

## 5. Main flows
**Freeze entries:** organizer closes entries → eligible confirmed entries are locked as an input set → input hash computed.  
**Generate:** organizer selects category and format → engine runs with recorded **input hash, rule-profile version, algorithm version and random seed** → produces a draw version in `draft` (T1-AC-039).  
**Review and approve:** organizer reviews, may regenerate (new version) → approves → publish → participants notified.  
**Byes:** if draw size is not a power of two (single elimination), byes are allocated according to the event's published policy (T1-AC-040).  
**Post-publication change:** authorised correction creates a new draw version with reason, actor, impact analysis and participant notifications; prior version retained (T1-AC-041).

**Determinism [PROPOSED]:** the random generator is a named, versioned algorithm implemented inside the project (not reliant on a language default that can change between releases); every release test replays golden inputs and requires identical draws. The algorithm identifier is stored on each draw.

## 6. Alternate and failure flows
- Entries not frozen or unpaid entries included contrary to policy: generation blocked.
- Rule profile ambiguous or format unsupported: generation rejected with reason.
- Seed list inconsistent with entries (unknown or ineligible player): rejected.
- Withdrawal after publication: replacement, lucky loser or walkover per rule profile; creates a draw revision (T1-AC-163).
- Concurrent generation attempts: one active draft per category version; second gets a conflict.
- AI-generated draw: stored as draft only; cannot publish without human approval (T1-AC-165).

## 7. Data entities
Existing: `draws`, `draw_nodes`.  
**[PROPOSED]** `draw_inputs` (entry set, seeds, source, input_hash), `draw_revisions` (from_version, to_version, reason, actor, impact, notified_at), `rng_algorithm` identifier on `draws`, `draw_approvals`. Draw publication is an audited, transactional state change.

## 8. Permissions
Organizer/director generate, approve and publish for their event. Referees and players read published draws only. Support access only through audited elevation. Draw changes after publication need an authorised reason (BR-010).

## 9. Business rules
BR-010: draw generation deterministic from recorded inputs and seed; version and audit retained; bye allocation, seeding, lucky-loser, withdrawal and replacement rules explicit per event; re-draw after publication needs authorised approval, reason, impact analysis and notification. BR-016: AI draw is a draft until approved.

## 10. API and events
`POST /tournaments/{id}/draws` (generate), `GET /tournaments/{id}/draws`, `POST /draws/{id}/approve`, `/publish`, `/revise`, `GET /draws/{id}/versions`.  
Events: `draw.generated`, `draw.published`, `draw.revised`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-039
Given eligible entries are frozen, when a draw is generated with a recorded algorithm version and seed, then the same inputs reproduce the same draw.

### T1-AC-040
Given draw size is not a power of two, when single-elimination draw is generated, then byes are allocated according to the event's published policy.

### T1-AC-041
Given a published draw is changed, when authorized correction occurs, then prior draw version, reason, actor and participant notifications are retained.

New:

### T1-AC-161
Given a draw is generated, when it is stored, then input hash, rule-profile version, algorithm identifier, algorithm version and seed are recorded and immutable.

### T1-AC-162
Given golden inputs for draw sizes 2, 3, 4, 5, 8, 16 and 32 and irregular counts, when the engine runs on a new release, then the output is byte-identical to the stored expected draws.

### T1-AC-163
Given a withdrawal occurs after publication, when the rule profile defines replacement, lucky loser or walkover, then the draw is revised accordingly, a revision record is stored, and affected participants are notified.

### T1-AC-164
Given seeds are supplied, when a draw is generated, then seed placement follows the event's approved seeding policy and invalid seed input is rejected.

### T1-AC-165
Given a draw is produced by AI or an automated suggestion, when it is saved, then its status is draft and publication requires explicit organizer approval.

### T1-AC-166
Given a draw is published, when any user without the authorised role attempts to alter it, then the request is denied and audited.

### T1-AC-311
Given a draft draw exists for a category version, when a second generation is requested concurrently, then exactly one active draft exists and the other request receives a conflict. **[PROPOSED]**

### T1-AC-312
Given a draw is a draft, when a player requests it, then it is not returned; players read published draws only. **[PROPOSED]**

### T1-AC-313
Given a draw is to be published, when publication runs, then an approval record is required and publication is atomic: the whole draw becomes visible or nothing does. **[PROPOSED]**

### T1-AC-314
Given a stored draw, when it is reproduced, then the algorithm version recorded with it is still runnable and the same input hash and seed give the same draw. **[PROPOSED]**

### T1-AC-315
Given a user without the organizer role, or an organizer of another event, when they read or edit a draft draw, then the request is denied. **[PROPOSED]**

### T1-AC-316
Given a draw is generated, approved, published or revised, when the action commits, then an append-only audit event is persisted, including discarded drafts. **[PROPOSED]**

## 12. Test cases
From `TEST_STRATEGY.md`: draw sizes 2, 3, 4, 5, 8, 16, 32 and irregular counts; byes and seed placement per approved policy; withdrawals before and after publication; round-robin tie-break ordering; doubles identity validation. Plus: reproducibility across releases (golden files); concurrent generation; format-unsupported rejection; revision history integrity; notification fan-out.

## 13. Telemetry
Draw generation time, regeneration count before approval, post-publication revisions, determinism-check failures (expected zero).

## 14. Dependencies
REQ-010, REQ-011, REQ-013, REQ-014, REQ-017, REQ-021; ADR-008.

## 15. Open decisions
- OD-1 Seeding and bye policies available at launch (from ADR-008 rule profiles).
- OD-2 Formats supported by the first release of the engine.
- OD-3 PRNG choice and how its version is pinned.
- OD-4 Whether seeds can come from an external rating source (ADR-009).
- OD-5 Who can approve a post-publication re-draw (organizer alone or additional approver).
- OD-6 Tie-break and standings rules for group stages (rule profile).
