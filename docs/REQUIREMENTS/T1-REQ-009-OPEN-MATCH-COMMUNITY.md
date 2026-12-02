# T1-REQ-009-OPEN-MATCH-COMMUNITY

**Domain:** Open Match & Community  
**Priority:** P2  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15)  
**Business rules:** BR-009, BR-014 (moderation), BR-001, BR-015, BR-017  
**Decisions:** ADR-009 (rating, Open), ADR-011 (minors, Open); depends on REQ-008 privacy model

## 1. Purpose
Let players organise casual games and find partners by level and location, with host control, safe privacy defaults and moderation.

## 2. Actors
Host player; joining player; venue (optional linked booking); platform moderators; system.

## 3. Scope
**In:** create, edit and cancel open matches; level and capacity criteria; join requests and host accept/reject; waiting list for full matches; participant messaging limited to the match; report and block; moderation of reported content; notifications.  
**Out:** public social feed, friend graph beyond REQ-008, in-app chat as a general channel, paid matches and prize pools (excluded by Master Spec §7), junior matches (ADR-011).

## 4. Preconditions
Verified identity and profile (REQ-001, REQ-008). If the match is tied to a court, a valid booking exists and the host is its booker (REQ-005). Players under the approved age threshold are excluded until ADR-011 is accepted.

## 5. Main flows
**Create:** host sets time (with venue timezone), venue/court (optional link to a confirmed booking), level criteria, capacity, notes → match published as `open`.  
**Join:** player requests → server checks block lists, visibility, criteria and capacity → request `pending` → host accepts or rejects (T1-AC-030).  
**Full or cancelled:** requests rejected with a clear reason (T1-AC-031).  
**Cancel:** host cancels → participants notified; if a booking is linked, booking policy applies separately.  
**Report:** any participant reports content → moderation item → decision, moderator and reason audited (T1-AC-032).

## 6. Alternate and failure flows
- Concurrent requests for the last slot: only up to capacity are accepted (T1-AC-192).
- Host blocks a requester or vice versa: the match and requests are invisible to each other (T1-AC-146).
- Linked booking cancelled or expired: match flagged and participants notified; host chooses to cancel or relink.
- Host unavailable (no response): requests expire after a configured period **[OD-2]**.
- Abusive content: removal and warning per moderation policy.
- Level criteria cannot be evaluated (no rating): player sees why and can still request at host discretion **[OD-3]**.

## 7. Data entities
Existing: `open_matches`, `open_match_participants`, `reports`, `player_relationships`.  
**[PROPOSED]** `open_match_requests` (status, decided_by, decided_at), `open_match_messages` (match, sender, body, created_at, expires_at), `moderation_cases` (shared with REQ-018). Participant contact details stay hidden until acceptance. Exact home or precise location is never stored on the match.

## 8. Permissions
Host manages own match. Players see matches per profile visibility and blocks. Participants see messages for matches they are accepted into. Moderators access reported content with audit. Venue staff see only linked booking data.

## 9. Business rules
BR-009: ratings labeled by source; matching uses consented profile fields and configurable filters; block/report/privacy settings override discovery and messaging; junior profiles require approved guardian workflow. BR-014: moderation actions include reason and audit.

## 10. API and events
`POST/GET /open-matches`, `GET/PATCH /open-matches/{id}`, `POST /open-matches/{id}/requests`, `POST /open-match-requests/{id}/decision`, `POST /open-matches/{id}/cancel`, `POST /reports`.  
Events: `open_match.created|cancelled`, `open_match.request_created|decided`, `report.created`, `moderation.decided`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-030
Given a player creates an open match, when capacity and eligibility are configured, then matching users can request to join and the owner can accept/reject.

### T1-AC-031
Given a match is full or cancelled, when a user attempts to join, then the request is rejected with a clear reason.

### T1-AC-032
Given content is reported, when moderation review occurs, then status, decision, moderator and reason are auditable.

New:

### T1-AC-191
Given a player's visibility settings or blocks exclude them from a match, when discovery or join is attempted, then the match is hidden and the request rejected server-side.

### T1-AC-192
Given the last slot is requested by several players concurrently, when the host accepts, then accepted participants never exceed capacity.

### T1-AC-193
Given level criteria are shown, when a rating is used, then its source label is displayed and an unlabeled platform number is never presented as official.

### T1-AC-194
Given a match is cancelled by the host, when it commits, then pending and accepted participants are notified and the linked booking is not cancelled automatically.

### T1-AC-195
Given participants exchange messages, when the match ends or is cancelled, then messaging closes after the configured period and the content follows the retention policy.

### T1-AC-196
Given a user under the approved age threshold, when they try to create or join an open match, then the action is blocked until ADR-011 permits it.

### T1-AC-353
Given a request to join is pending or rejected, when another player views the match or the host, then contact details stay hidden until acceptance and no exact home location is stored or returned. **[PROPOSED]**

### T1-AC-354
Given a user is not an accepted participant, or is blocked by a participant, when they read or post match messages, then access is denied; posting is rate-limited and a blocked user's messages are not delivered. **[PROPOSED]**

### T1-AC-355
Given a player already has an active request for a match or is its host, when they request to join, then the request is rejected and no second request is created. **[PROPOSED]**

## 12. Test cases
Concurrent last-slot acceptance; block symmetry; visibility parity across discovery and match detail; host cancellation with and without linked booking; moderation audit; message access after acceptance and after match end; abuse-report flow; age gate.

## 13. Telemetry
Matches created and filled, request acceptance rate, time-to-fill, report rate, moderation turnaround. No message content in telemetry.

## 14. Dependencies
REQ-001, REQ-005, REQ-008, REQ-017, REQ-018, REQ-021; ADR-009, ADR-011.

## 15. Open decisions
- OD-1 Whether messaging exists at launch and its retention.
- OD-2 Request expiry and host-inactivity handling.
- OD-3 Host discretion when a player's level is unknown.
- OD-4 Cost sharing between participants (outside launch scope; split payment is DR-10).
- OD-5 Moderation policy and staffing for P2 launch.
