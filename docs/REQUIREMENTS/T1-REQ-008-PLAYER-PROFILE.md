# T1-REQ-008-PLAYER-PROFILE

**Domain:** Player Profile  
**Priority:** P1  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15)  
**Business rules:** BR-009, BR-001, BR-017 (export, deletion and retention go through REQ-021; no AC here tests them yet)  
**Decisions:** ADR-009 (rating model, Open), ADR-011 (minors, Open); data classes in `docs/SECURITY/DATA_CLASSIFICATION.md`

## 1. Purpose
Let a player manage their identity on the platform, playing preferences and privacy, and present skill information honestly, without implying official ratings or exposing data beyond what the player consented to.

## 2. Actors
Player (owner); other players (viewers, blockers); venue staff and organizers (limited, purpose-bound views such as entry or booking contact); platform moderators (reports); system (rating calculation, if any).

## 3. Scope
**In:** profile fields (display name, avatar, preferences, handedness, self-declared level, languages); per-field visibility; rating records with provenance; block and report; profile data export and deletion via REQ-021; age/eligibility declaration needed by tournaments (REQ-011).  
**Out:** open matches and messaging (REQ-009); junior accounts and guardian flows (blocked by ADR-011); official or federation ratings (ADR-009); reviews (REQ-018).

## 4. Preconditions
Verified identity (REQ-001). Privacy notice and consent text approved for the fields collected (REQ-021).

## 5. Main flows
**Edit profile:** player edits fields → server validates → saves with version → audit only for privileged changes.  
**Visibility:** each field set has a visibility (`private`, `friends`, `public`) **[PROPOSED]**; every read resolves viewer relationship server-side and returns only permitted fields (T1-AC-027). Default for new profiles is the most private setting that still lets bookings work, meaning the minimum booking fields (T1-AC-144) **[OD-1]**.  
**Rating display:** a rating always shows its source type: `self_declared`, `platform_estimated` or `externally_verified` (BR-009). The platform never labels its own estimate as an official rating (T1-AC-028).  
**Block/report:** blocking removes mutual discovery, messaging and open-match interaction (T1-AC-029); reports create a moderation item (REQ-018).

## 6. Alternate and failure flows
- Invalid or abusive content in free text: validation and moderation path; no silent edit by staff.
- Viewer not permitted: field omitted, not "hidden" in a way that reveals existence where that matters.
- Blocked user attempts contact: rejected with a generic result.
- Rating source unavailable: show last known with source and date, never an unlabeled number.
- Declared age below the approved threshold (ADR-011): public profile, matching and messaging stay disabled until that policy is accepted (T1-AC-148).

## 7. Data entities
Existing: `user_profiles`, `player_profiles`, `player_rating_records`, `player_relationships`.  
**[PROPOSED]** `profile_visibility` (user, field group, level), `blocks` (blocker, blocked, created_at) as the relationship type for hard blocks, rating record fields `rating_type`, `value`, `source`, `source_ref`, `effective_at`. Date of birth, if collected, is C3 (`DATA_CLASSIFICATION.md`); only the derived age band is exposed.

## 8. Permissions
Players edit only their own profile. Viewers see fields per visibility and relationship. Venue staff and organizers see only what a booking or entry requires. Moderators see reported content with audited access. Platform admins have no default profile access.

## 9. Business rules
BR-009: ratings labeled as platform-estimated, self-declared or externally verified; no unlabeled official claims; consented profile fields only; block/report/privacy settings override discovery and messaging; junior profiles require approved guardian workflow.

## 10. API and events
`GET/PATCH /me/profile`, `GET /players/{id}` (visibility-filtered), `PUT /me/profile/visibility`, `POST/DELETE /me/blocks`, `GET /me/ratings`.  
Events: `profile.updated`, `rating.recorded`, `user.blocked`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-027
Given a player edits profile visibility, when another user views the profile, then only consented fields are exposed.

### T1-AC-028
Given a rating is displayed, when its provenance is self-declared or platform-calculated, then the source/type is labeled and not represented as official rating.

### T1-AC-029
Given a user blocks another user, when discovery or messaging is attempted, then the block policy is enforced.

New:

### T1-AC-144
Given a new profile is created, when no visibility choice has been made, then only the minimum fields required for bookings are visible to others, per the approved default (OD-1).

### T1-AC-145
Given a rating record is stored, when it is created, then rating type, source and effective date are mandatory and an external rating cannot be set without a verified source reference.

### T1-AC-146
Given two users block each other or one blocks the other, when either searches for or requests contact with the other, then neither sees the other in discovery and no request is created.

### T1-AC-147
Given a profile is requested by a viewer through any API (profile, search, open match, tournament entry list), when the response is built, then the same visibility rules are applied, with no endpoint exposing fields the profile endpoint would hide.

### T1-AC-148
Given a user's declared age is under the approved threshold, when they try to enable public profile or matching, then the action is blocked until the minors policy (ADR-011) permits it.

### T1-AC-293
Given a user is not the owner of a profile, when they try to edit it through any endpoint, then the request is denied and no field changes. **[PROPOSED]**

### T1-AC-294
Given a caller requests player profiles, when identifiers are guessed or iterated, then no caller can list or scrape profiles beyond what the search rules and each profile's visibility allow, and identifiers are not guessable. **[PROPOSED]**

### T1-AC-295
Given a player changes a visibility setting, when any later read occurs (profile endpoint, search read model, caches), then the new setting applies, within the freshness bound set for REQ-004. **[PROPOSED]**

### T1-AC-296
Given a rating record exists, when it is corrected, then a new record is created with its own effective date and the old record is kept; only the system or an authorised process creates `platform_estimated` or `externally_verified` records. **[PROPOSED]**

### T1-AC-297
Given a platform administrator has no elevated access, when they request a player's profile, then only fields their function allows are returned; any wider read goes through elevation (REQ-022) and is audited. **[PROPOSED]**

### T1-AC-298
Given a user reports a profile, when the report is saved, then a moderation item is created and the reporter's identity is not disclosed to the reported user. **[PROPOSED]**

## 12. Test cases
Visibility matrix (field group × relationship × viewer role); block symmetry across discovery, messaging and open matches; rating label presence in every rendering; cross-endpoint visibility parity; DSR export contains profile data; age-gate behaviour; moderation access audit.

## 13. Telemetry
Profile completeness rate, visibility-setting distribution, block and report counts, rating-source mix. No per-person profile content in telemetry.

## 14. Dependencies
REQ-001, REQ-009, REQ-011, REQ-018, REQ-021; ADR-009, ADR-011.

## 15. Open decisions
- OD-1 Default visibility for new profiles and which fields are ever public.
- OD-2 Rating model: self-declared only at launch, or platform-estimated as well (ADR-009).
- OD-3 Whether date of birth is collected and how age is verified.
- OD-4 Friends model (mutual follow vs request/accept).
- OD-5 Profile retention after account deletion.
