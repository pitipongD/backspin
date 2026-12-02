# T1-REQ-014-SCORING-RESULTS

**Domain:** Scoring & Results  
**Priority:** P1  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15). Scoring formats and result semantics come from the event's rule profile (ADR-008, open). ITF Rules of Tennis are a reference baseline only (BR-013); verify the current rulebook for each sanctioned event.  
**Business rules:** BR-013, BR-010, BR-015 (notices), BR-017. BR-014 covers platform reviews and disputes and does not define the tournament dispute workflow (see the REQ-014 review, C1)  
**Decisions:** ADR-008 (Open), ADR-013 (event-scoped scorer roles)

## 1. Purpose
Record match scores through a validated scoring engine, produce verified results, publish them, and handle corrections and disputes with a complete audit history.

## 2. Actors
Referee, chair umpire, scorer (event-scoped); organizer/director (verifies, publishes, corrects); players (view, raise disputes); public viewers (live and final scores); system (engine).

## 3. Scope
**In:** scoring profiles (standard advantage games, no-ad, standard tie-break, match tie-break, configured set formats per BR-013); score events; match states; result types (completed, walkover, retired, default, abandoned, postponed, disputed); verification and publication; corrections; live score feed; offline score entry and sync.  
**Out:** draw and schedule (REQ-012/013); standings calculation beyond match results [gap G-19]; official ratings (ADR-009); video/line-calling (out of scope per Master Spec §7).

## 4. Preconditions
Match exists in a published schedule (REQ-013) with participants; scoring profile resolved from the rule profile, never inferred from the tournament label; scorer holds an event-scoped role.

## 5. Main flows
**Point entry:** scorer submits a score event (client-generated event ID, expected sequence) → engine validates the transition under the profile → event appended, state recomputed (T1-AC-045). Invalid transitions are rejected without changing prior state (T1-AC-046).  
**Completion:** engine marks the match complete when the profile's conditions are met; result drafted with `result_type` and score JSON.  
**Verify and publish:** authorised official verifies → publishes → result becomes immutable to ordinary users; standings and next-round updates are triggered through events.  
**Non-standard endings:** walkover, retirement, default, abandonment recorded with status and score semantics defined by the rule profile (T1-AC-048).  
**Correction:** authorised user opens a correction with reason → approval per policy → new result version, prior value retained, participants notified (T1-AC-047).  
**Dispute:** player or captain raises a dispute inside the window defined by the rule profile → match shows `disputed` → resolved by authorised official with recorded decision.

**Live score:** public view shows live, delayed, disputed or final state and its last-updated time.

## 6. Alternate and failure flows
- Duplicate submission of the same event ID: idempotent, no double point.
- Out-of-order or gap in sequence: rejected with the expected sequence so the client can resync.
- Two scorers on one match: a single active scorer is assigned; conflicting submissions are rejected **[OD-2]**.
- Offline entry: queued locally with original event IDs and timestamps, reconciled on reconnect; server state wins and conflicts are surfaced, not silently overwritten (T1-AC-177).
- Unsupported scoring profile: match cannot start.
- Correction after downstream events (next-round draw updates): impact analysis shown before approval.

## 7. Data entities
Existing: `match_score_events` (append-only), `match_results`, `matches`, `match_participants`.  
**[PROPOSED]** `score_event.client_event_id` (unique per match), `scorer_assignments`, `result_versions` (version, prior_value_ref, reason, actor), `result_disputes`, `scoring_profiles` (versioned, referenced by rule profile). Score state is derived from the event log and can be rebuilt.

## 8. Permissions
Scorer/referee: enter scores for assigned matches. Director/organizer: verify, publish, correct. Players: view, raise disputes for their match. Public: view published and live states. Ordinary users cannot edit published results (BR-013).

## 9. Business rules
BR-013: scoring engine supports the listed formats; rule profile determines scoring; legal score transitions validated; result statuses as listed; published results immutable to ordinary users; correction requires authorised workflow, reason, prior value and audit.

## 10. API and events
`POST /matches/{id}/score-events`, `GET /matches/{id}`, `POST /matches/{id}/result/verify`, `/publish`, `POST /matches/{id}/corrections`, `POST /matches/{id}/disputes`, public live feed `GET /matches/{id}/live` (SSE/WebSocket per architecture §5, clients reconcile with the API).  
Events: `score.recorded`, `match.completed`, `result.published`, `result.corrected`, `result.disputed`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-045
Given an event scoring profile, when legal points are entered, then the scoring engine validates game/set/match transitions.

### T1-AC-046
Given an invalid score transition is submitted, when validated, then it is rejected without corrupting prior score state.

### T1-AC-047
Given a result is published, when correction is requested, then only authorized users can initiate a reasoned correction workflow and history is retained.

### T1-AC-048
Given a match ends by walkover, retirement, default or abandonment, when result is recorded, then status and score semantics follow the event rule profile.

New:

### T1-AC-173
Given a score event with an existing client event ID is submitted again, when processed, then no additional point is recorded and the original outcome is returned.

### T1-AC-174
Given a score event arrives out of sequence, when validated, then it is rejected with the expected sequence number and score state is unchanged.

### T1-AC-175
Given a match has no resolvable scoring profile, when scoring is attempted, then it is blocked and the profile is never inferred from the tournament name.

### T1-AC-176
Given a result is verified and published, when downstream bracket or standings updates run, then they are driven by the published event and are repeatable without duplicate effects.

### T1-AC-177
Given scores were entered offline, when the device reconnects, then events are reconciled against server state, conflicts are listed for resolution, and no event is silently dropped or duplicated.

### T1-AC-178
Given a dispute is raised within the permitted window, when processed, then the match shows disputed, the final result is withheld or marked, and the resolution, decider and reason are recorded.

### T1-AC-179
Given live score is displayed publicly, when it is delayed or disputed, then the view states the last update time and that state, and never presents an unverified result as final.

### T1-AC-325
Given a match reaches the completion conditions of its scoring profile, when the engine evaluates it, then a result is drafted once and further points for that match are rejected. **[PROPOSED]**

### T1-AC-326
Given a match has score events, when its state is rebuilt from the event log, then the rebuilt state equals the stored state. **[PROPOSED]**

### T1-AC-327
Given each supported scoring profile, when property-based tests run, then no legal event sequence reaches an illegal state and replaying the same events always gives the same state. **[PROPOSED]**

### T1-AC-328
Given a user who is not the assigned scorer, or whose assignment was revoked, when they submit a score event, then it is denied. **[PROPOSED]**

### T1-AC-329
Given a result is to be published, when verification and publication run, then only an authorised official may do each, publication requires prior verification, and publication is atomic. **[PROPOSED]**

### T1-AC-330
Given a published result, when an ordinary user tries to edit it directly, then the request is rejected and the result is unchanged. **[PROPOSED]**

### T1-AC-331
Given a player or organizer acts on a match, when the request is processed, then players reach only their own match and organizers only their own event. **[PROPOSED]**

### T1-AC-332
Given a result is verified, published or corrected, or a dispute is decided, when the action commits, then an append-only audit event is persisted. **[PROPOSED]**

### T1-AC-333
Given an AI tool acts for a user, when it tries to enter, verify, publish or correct a score, then the request is refused (BR-016). **[PROPOSED]**

## 12. Test cases
From `TEST_STRATEGY.md`: score transition and property-based tests for each scoring profile; result correction audit and notification. Plus: duplicate and out-of-order events; concurrent scorers; each non-standard ending under a sample profile; offline sync reconciliation; immutable published results; correction impact on bracket; live feed reconnect; authorization (non-assigned scorer denied).

## 13. Telemetry
Score entry latency, rejected-transition rate, correction and dispute rate (Master Spec §12), offline sync conflicts, live-feed lag.

## 14. Dependencies
REQ-010, REQ-012, REQ-013, REQ-017, REQ-018 (platform dispute tooling only; tournament result disputes have no owner yet, DR-36), REQ-021; ADR-008.

## 15. Open decisions
- OD-1 Scoring profiles supported at launch.
- OD-2 One active scorer per match vs multiple with arbitration.
- OD-3 Dispute window and who adjudicates (rule profile and event).
- OD-4 Who may correct a published result and whether two-person approval applies.
- OD-5 Live-score delivery mechanism (SSE vs WebSocket) and public visibility rules.
- OD-6 Standings and tie-break calculation ownership (gap G-19).
