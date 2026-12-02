# T1-REQ-010-TOURNAMENT-SETUP

**Domain:** Tournament Setup  
**Priority:** P1  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15). Contains no tournament rules: formats, scoring, eligibility and tie-breaks come from an approved, versioned rule profile (ADR-008, still open). The platform must not invent or approximate rules.  
**Business rules:** BR-010, BR-001, BR-013 (a selected rule profile carries its scoring settings; scoring itself is REQ-014), BR-015 (notices), BR-016 (AI drafts)  
**Decisions:** ADR-008 (rule profiles, Open), ADR-013 (cross-tenant court use), ADR-014 (both accepted; the RLS point for cross-tenant rows is open, DR-55)

## 1. Purpose
Let an authorised organizer create, configure and publish a tournament with a versioned rule profile, categories, fees, venues and schedule window, and freeze that configuration when registration opens, with controlled and notified amendments.

## 2. Actors
Tournament organizer and director (event-scoped roles); venue owner (grants court use); platform operations (verifies organizers for official events, REQ-022); players (view published event); AI assistant (drafts only).

## 3. Scope
**In:** event creation and lifecycle up to registration open; rule profile selection and versioning; categories; entry fees and refund terms; venues and court grants; event timezone; publication; amendments after freeze; cancellation of an event.  
**Out:** registration (REQ-011), draw (REQ-012), scheduling (REQ-013), scoring (REQ-014); rating integrations (ADR-009); prize pools and gambling (excluded by Master Spec §7).

## 4. Preconditions
Organizer identity and event-scoped role (REQ-001). Official or sanctioned events require organizer verification (REQ-022, DR-23). At least one approved rule profile exists (ADR-008).

## 5. Main flows
**Create draft:** organizer enters title, dates, venue(s), timezone and categories → selects a rule profile version → system validates it supports the chosen formats (unsupported or ambiguous formats are rejected, never approximated, BR-010) → draft saved (T1-AC-033).  
**Configure:** set categories (event type, gender/category, age band, skill band, capacity), fees and cancellation terms, entry window, eligibility from the rule profile, and court grants with venue owners (`tournament_court_grants`).  
**Publish:** validation of all required content → publication shows dates, venue timezone, format, scoring, eligibility, fees and cancellation terms (T1-AC-034) → registration opens → **configuration freeze**.  
**Amend after freeze:** change request with reason and impact analysis → approval → versioned amendment → participants notified and audit written (T1-AC-035, BR-010). Without approval it cannot be published.  
**Cancel event:** authorised cancellation → refund path for paid entries (REQ-007) → notifications.

**[PROPOSED] event states:** `draft → published → registration_open → registration_closed → in_progress → completed → archived`, plus `cancelled`. Final list **[OD-2]**.

## 6. Alternate and failure flows
- Rule profile missing or version not approved: cannot publish.
- Format unsupported by the engine: rejected with explicit reason.
- Court grant not given by the venue: event cannot reserve those courts (ADR-013).
- Amendment attempted by an unauthorised user or without required approval: denied and audited.
- Organizer unverified for an official event: cannot mark the event official or sanctioned.
- Concurrent edits: version conflict response (ETag).

## 7. Data entities
Existing: `tournaments`, `tournament_rule_profiles`, `tournament_categories`.  
**[PROPOSED]** `tournament_amendments` (version, reason, impact, approved_by, notified_at), `tournament_court_grants` (see `DATABASE_DESIGN.md`), `tournament_fees` (category, amount_minor, currency), `tournament_venues` to support multi-venue events (current `tournaments.venue_id` is single-venue) **[OD-3]**. Event timezone is authoritative for local schedules.

## 8. Permissions
Organizer/director: manage own event. Venue owner: grant or revoke court use for own venue. Operations: verify organizers, review official-event claims. Players: read published events. AI: draft only, human approval required (BR-016).

## 9. Business rules
BR-010: versioned rule profile (governing rules, format, scoring, eligibility, tie-break, walkover/retirement/default, dispute process); configuration frozen at publication or registration opening except controlled amendment with notification and audit; unsupported formats rejected.

## 10. API and events
`POST/GET/PATCH /tournaments`, `GET /tournaments/{id}`, `POST /tournaments/{id}/publish`, `/amendments`, `/cancel`, `GET /rule-profiles`.  
Events: `tournament.published`, `tournament.registration_opened`, `tournament.amended`, `tournament.cancelled`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-033
Given an authorized organizer creates an event, when required event details and rule profile are valid, then a draft tournament is created.

### T1-AC-034
Given an event is published, when participants view it, then dates, venue timezone, format, scoring, eligibility, fees and cancellation terms are visible.

### T1-AC-035
Given event rules are amended after registration opens, when approval is missing, then the amendment cannot be published.

New:

### T1-AC-149
Given a rule profile is selected, when the event format is not supported by it or by the engine, then the event cannot be published and the reason is shown.

### T1-AC-150
Given registration has opened, when any frozen configuration is changed, then the change creates a new version, preserves the prior one, and notifies registered participants.

### T1-AC-151
Given an event is marked official or sanctioned, when the organizer is not verified, then publication is blocked.

### T1-AC-152
Given an event uses courts of another organization, when the court grant is missing, expired or revoked, then court allocation for that event is denied.

### T1-AC-153
Given an event is cancelled after paid entries exist, when the cancellation commits, then every paid entry is routed to the approved refund path and participants are notified.

### T1-AC-154
Given an AI assistant proposes event configuration, when it is saved, then it remains a draft until a human organizer approves publication.

### T1-AC-299
Given a tournament is in a state, when a transition not in the approved state list is requested, then it is rejected and each accepted transition is recorded with actor and time. **[PROPOSED]**

### T1-AC-300
Given a tournament is published, when its rule profile is checked, then an approved profile version is required, the event stays pinned to that version, and later profile changes do not alter it. **[PROPOSED]**

### T1-AC-301
Given a category is saved, when it is validated, then capacity above zero is required, age and skill ranges must be valid and not contradictory, and duplicate categories are rejected. **[PROPOSED]**

### T1-AC-302
Given an organizer edits a tournament, when the request is processed, then only their own event is reachable and another tenant's event is denied. **[PROPOSED]**

### T1-AC-303
Given two edits to the same tournament, when the second carries a stale version, then it returns a version conflict and nothing is overwritten. **[PROPOSED]**

### T1-AC-304
Given a tournament is published, amended or cancelled, or an organizer is verified, when the action commits, then an append-only audit event is persisted. **[PROPOSED]**

### T1-AC-305
Given an AI tool acts in an organizer's session, when it requests publish, amend or cancel, then the request is refused; it can only create drafts (BR-016). **[PROPOSED]**

### T1-AC-306
Given fees are saved, when they are validated, then amounts are integer minor units with a currency, a free event is stated explicitly, and negative amounts are rejected. **[PROPOSED]**

## 12. Test cases
State-transition table; rule-profile and format validation matrix; freeze enforcement and amendment versioning; notification of participants on amendment; court-grant revocation mid-event; cross-tenant event access; multi-venue event; event timezone display; cancellation with refunds; concurrent edit conflict.

## 13. Telemetry
Event setup time (Master Spec §12), drafts to published ratio, amendments after freeze, unsupported-format rejections.

## 14. Dependencies
REQ-001, REQ-007, REQ-011–014, REQ-017, REQ-021, REQ-022; ADR-008, ADR-013.

## 15. Open decisions
- OD-1 Rule profiles available at launch and who maintains them (ADR-008).
- OD-2 Final event state list.
- OD-3 Multi-venue events at launch.
- OD-4 Organizer verification criteria for official events (DR-23).
- OD-5 Approval authority for post-freeze amendments (organizer alone, or second approver).
- OD-6 Cancellation and refund terms an organizer may set within platform policy.
