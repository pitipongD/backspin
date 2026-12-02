# T1-REQ-013-SCHEDULING-ALLOCATION

**Domain:** Scheduling & Court Allocation  
**Priority:** P1  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15). Rest intervals, weather policy and other event constraints come from the event's rule profile (ADR-008, open).  
**Business rules:** BR-012, BR-010, BR-015 (notification of changes), BR-016 (AI draft), BR-017  
**Decisions:** ADR-014 (occupancy), ADR-013 (cross-tenant court grants), ADR-008

## 1. Purpose
Produce feasible match schedules and court allocations that respect players, officials and court constraints, and publish them only after organizer approval, with auditable rescheduling and participant notification.

## 2. Actors
Organizer/director (approves, reschedules); venue staff (court availability, grants); officials; players and teams; scheduler (system); AI assistant (draft only).

## 3. Scope
**In:** match list from approved draws; constraints (court availability, surface, lighting, maintenance, capacity, rest interval, official availability, player availability if collected); proposal generation; infeasibility reporting; approval and publication; rescheduling; weather delay and suspension handling; court occupancy writes for tournament matches.  
**Out:** draw generation (REQ-012); score entry (REQ-014); consumer court booking (REQ-005), though both use the same occupancy mechanism.

## 4. Preconditions
Draw published (REQ-012). Court grants exist for courts owned by other organizations (REQ-010, ADR-013). Rule profile supplies rest intervals and delay policy.

## 5. Main flows
**Generate proposal:** scheduler takes matches, courts with availability windows, officials, constraints → computes a proposal **or reports infeasibility with the violated constraints** (T1-AC-043). The proposal never silently violates a constraint.  
**Approve and publish:** organizer reviews, adjusts, approves → publication writes `tournament_block` rows into `court_occupancy` in one transaction → participants and officials notified (T1-AC-044).  
**Reschedule:** authorised actor changes time or court → validation against all constraints → old and new values, reason and actor recorded (BR-012) → affected participants and officials notified.  
**Weather:** suspension and resume/restart handled per rule profile; affected matches enter a revised proposal.

**Hard constraints [PROPOSED]:** no player/team, court or official has overlapping assignments (T1-AC-042); minimum rest per rule profile; court availability and blackouts. **Soft preferences** (fairness, finish times, travel) only affect ranking among feasible proposals **[OD-2]**.

## 6. Alternate and failure flows
- No feasible schedule: report conflicts and suggestions (extend days, add courts); do not publish.
- Court taken by a consumer booking or blackout after proposal but before publish: occupancy insert conflicts; proposal marked stale with the conflicting items (T1-AC-170).
- Grant revoked or expired: affected matches unscheduled and flagged.
- Official unavailable: reassign or flag.
- Reschedule collides with another match: rejected with reason.
- Concurrent reschedules: version conflict response.
- Solver time limit reached: return best feasible partial result clearly labeled partial, never presented as complete.

## 7. Data entities
Existing: `matches`, `match_participants`, `match_schedule_revisions`.  
**[PROPOSED]** `schedule_proposals` (version, status, constraints_snapshot, created_by), `schedule_conflicts`, `official_assignments`, `delay_events` (reason, start, end, policy). Court time for matches is materialised in `court_occupancy` with `source_type = 'tournament_block'`. Every proposal records input hash and solver version for reproducibility.

## 8. Permissions
Organizer/director: generate, approve, publish, reschedule for their event. Venue managers: grant courts, see blocks on their courts. Officials and players: read their assignments. Only the scheduling service writes `tournament_block` rows. Cross-tenant use requires a grant (ADR-013).

## 9. Business rules
BR-012: no overlapping matches for a player or team; configurable minimum rest; court availability, surface, capacity, maintenance, lighting and event constraints considered; scheduler produces a proposal and the organizer approves publication; reschedules record old/new, reason, actor and affected participants; weather delay and suspension support resume/restart policy.

## 10. API and events
`POST /tournaments/{id}/schedule` (propose), `GET /tournaments/{id}/schedule`, `POST /tournaments/{id}/schedule/publish`, `PATCH /matches/{id}/schedule`, `POST /tournaments/{id}/delays`.  
Events: `schedule.proposed`, `schedule.published`, `match.rescheduled`, `delay.declared`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-042
Given matches and court inventory are supplied, when a schedule proposal is generated, then no player/team, court or official has overlapping assignments.

### T1-AC-043
Given minimum rest and court constraints exist, when no feasible schedule is found, then the engine reports conflicts rather than silently violating constraints.

### T1-AC-044
Given a schedule is published, when a match changes time/court, then affected participants and officials are notified.

New:

### T1-AC-167
Given a schedule proposal is published, when it commits, then the occupancy rows for all matches are created in one transaction, or none are.

### T1-AC-168
Given a proposal has not been approved by an authorised organizer, when publication is attempted, then it is rejected; AI-generated proposals remain drafts (BR-016).

### T1-AC-169
Given a reschedule is requested, when processed, then old and new time and court, reason, actor and affected participants are recorded.

### T1-AC-170
Given a court is booked or blacked out between proposal and publication, when publication runs, then the conflict is detected, the proposal is marked stale, and the conflicting matches are listed.

### T1-AC-171
Given a weather delay is declared, when the rule profile defines suspension and resume policy, then affected matches are rescheduled by that policy and participants are notified.

### T1-AC-172
Given the same inputs and solver version, when a proposal is generated twice, then the result is identical (or differences are explained by a recorded seed).

### T1-AC-317
Given a schedule is checked, when a match uses a court that violates the constraints in BR-012 (availability, surface, lighting, capacity, maintenance or blackout), then the schedule is rejected or the match is flagged and cannot be published. **[PROPOSED]**

### T1-AC-318
Given a minimum rest interval comes from the rule profile, when two matches of one participant are scheduled, then exactly the minimum is allowed and less is rejected. **[PROPOSED]**

### T1-AC-319
Given the solver returns a partial result after the time limit, when it is shown, then it is labelled partial and cannot be published as a complete schedule. **[PROPOSED]**

### T1-AC-320
Given a `tournament_block` row is written, when the write is processed, then only the scheduling service may write it, direct writes by venues, consumers or API calls are denied, and every insert checks the court grant (ADR-014). **[PROPOSED]**

### T1-AC-321
Given a tournament block and a consumer hold target the same court and interval, when both commit concurrently, then exactly one succeeds. **[PROPOSED]**

### T1-AC-322
Given a match is rescheduled, when the request is processed, then only authorised users may do it, concurrent reschedules return a version conflict, and the match and its occupancy rows change in one transaction. **[PROPOSED]**

### T1-AC-323
Given a schedule is requested, when the caller is an organizer or venue manager, then organizers see only their own event and venue managers see only blocks on their own courts. **[PROPOSED]**

### T1-AC-324
Given a schedule is published or a match is rescheduled or delayed, when the action commits, then an append-only audit event is persisted. **[PROPOSED]**

## 12. Test cases
Conflict matrix (player, team, court, official); rest-interval boundary; infeasibility reporting; court blocked after proposal; grant revocation; weather suspension and resume; concurrent reschedule; reproducibility; large-event solver performance and time-limit behaviour; notification fan-out.

## 13. Telemetry
Schedule generation time and feasibility rate, reschedules after publication, delay events, notification lag, stale-proposal conflicts.

## 14. Dependencies
REQ-003, REQ-005 (shared occupancy), REQ-010, REQ-012, REQ-014, REQ-017; ADR-013, ADR-014, ADR-008.

## 15. Open decisions
- OD-1 Solver approach (rule-based heuristic vs constraint solver) and effort bound; spike needed.
- OD-2 Soft preferences supported at launch.
- OD-3 Whether player availability and travel constraints are collected.
- OD-4 Official availability and assignment model.
- OD-5 Weather and suspension policy parameters (rule profile).
- OD-6 Event court-use charges between organizer and venue (payments).
