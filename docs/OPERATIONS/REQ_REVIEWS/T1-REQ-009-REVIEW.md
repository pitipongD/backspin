# Review of T1-REQ-009 Open Match & Community (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner approves it and the name is recorded. No requirement text was changed in this review. REQ-009 is P2: it is outside the Phase 1 gate and the first launch scope is still to be confirmed (DR-43). Age thresholds, minors' safeguarding and message retention are legal questions (DR-34, DR-21); this review gives no legal advice.
**Reviewed against:** `T1-REQ-009-OPEN-MATCH-COMMUNITY.md`, BR-009, BR-014, BR-015, BR-017, BR-001, `AUTHORIZATION_MATRIX.md`, `DATA_CLASSIFICATION.md`, `TRACEABILITY_MATRIX.md` (§2, §3, §10.1), `DECISION_REGISTER.md` (DR-43, DR-40, DR-34), and the reviews of REQ-008, REQ-017 and REQ-021.
**Method:** read every section and AC and compared them with BR-009, BR-014 and the REQ-008 findings. I did not read REQ-018, so moderation tooling is only cross-referenced.

## 1. Mapping check
The matrix lists REQ-009 under BR-009 (ACs 027–029 only through REQ-008) and BR-014 (AC-032). The proposal in §10.1 maps 030, 031, 193, 196 → BR-009; 191 → BR-009, BR-001; 192 → BR-009; 194 → BR-015; 195 → BR-017. Corrections to propose:
- **AC-192** (capacity under concurrency) is not a BR-009 rule; BR-009 is about profiles and matching. Record it as REQ-only. The matrix already flags it for review.
- **AC-195** (messaging closes and content follows retention): BR-017 and BR-009 (block overrides messaging).
- **AC-032** (moderation audit): BR-014 and BR-017.
ADR-009 and ADR-011 are cited as decisions; both are `Open`.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Waiting list is in scope but not specified.** §3 lists a waiting list for full matches. §5 rejects a request when the match is full (AC-031), §7 has no waiting-list entity, and no AC exists. A player cannot both be rejected and waitlisted. | §3 vs §5, §7, AC-031 | Product |
| C2 | **When is a match "full", and what do pending requests count?** §5 says the server checks capacity at request time. §6 and AC-192 say acceptance stops at capacity. Whether capacity counts accepted players only or accepted plus pending decides if a player is told "full" while the host still has pending requests. | §5, §6, AC-192 | Product |
| C3 | **No states.** A match is published as `open`, but no other states (`full`, `cancelled`, `completed`) and no request states (`pending`, `accepted`, `rejected`, `expired`, `withdrawn`) are defined, and no transitions. §7 lists `status` for requests only. | §5, §7 | Requirement editor + Product |
| C4 | **Messaging is in scope and open.** §3 includes participant messaging; OD-1 asks whether messaging exists at launch. Same pattern as the in-app inbox in REQ-017 (C3). | §3, OD-1, DR-43 | Product |
| C5 | **Message expiry versus moderation evidence.** §7 gives messages an `expires_at`. BR-014 requires dispute evidence to be retained under the approved schedule. A report about a message that expires first has nothing to review. | §7, BR-014, AC-195 | Product + Legal (DR-21) |
| C6 | **Whose visibility applies.** §8 says players see matches per "profile visibility and blocks". Whose profile (the host's), and whether a match has its own visibility (public, friends), is not said. AC-191 says "visibility settings", and the `friends` level has no model (REQ-008 C2). | §8, AC-191 | Product (DR-40) |
| C7 | **Already-accepted participants who block each other.** §6 says blocked users cannot see the match. If two accepted participants block each other, it is not said who leaves, or whether the match and messages stay visible to both (same open point as REQ-008 C5). | §6, AC-146 | Product |
| C8 | **Moderation depends on REQ-018.** `moderation_cases` is shared with REQ-018, whose tooling is later (out of scope in REQ-022). If REQ-009 launches first, reports have no workflow and no staffing (OD-5). | §7, §14, OD-5 | Product + Operations (DR-43) |
| C9 | **Event names.** REQ-017's catalogue has `open_match.request_decided` only. REQ-009 emits `open_match.created|cancelled`, `request_created` and `request_decided`. AC-194 requires participants to be told of a cancellation, which has no catalogue entry. | §10 vs REQ-017 §5 | Owners (see REQ-017 C1) |
| C10 | **Location without a venue.** Matches can be unlinked from a venue. §7 says precise or home location is never stored, but players "find partners by location". Which coarse location an unlinked match uses is not stated. | §1, §5, §7 | Product |
| C11 | **Age gate with no age source.** AC-196 depends on a declared age that REQ-001 and REQ-008 do not collect yet (REQ-008 C3). | AC-196 | Product + Legal (DR-34) |

## 3. Gaps in acceptance criteria
1. **Leaving and removal.** Players cannot withdraw a request or leave an accepted match, and a host cannot remove a participant. No flow and no AC.
2. **Host edits.** "Edit" is in scope. No AC says what happens when the host changes time, capacity or criteria after players are accepted (notification, capacity below accepted count).
3. **Duplicate and self requests.** No AC says a player cannot have two active requests for one match, or request their own match.
4. **Eligibility with unknown level (OD-3).** §6 says the player sees why and may still request at host discretion. No AC.
5. **Request expiry (OD-2).** No AC, and no value.
6. **Linked booking.** §4 says the host must be the booker, and §6 says a cancelled or expired booking flags the match and notifies participants. AC-194 covers host cancellation only. No AC for linking another person's booking or for the flag and notification.
7. **Privacy rules in §7.** Contact details stay hidden until acceptance, and no exact home location is stored. No AC.
8. **Messaging access.** §8 says only accepted participants read messages. AC-195 covers closing and retention. No AC for access, for block effects, or for spam and rate limits.
9. **Timezone.** §5 says times carry the venue timezone. No AC, and the timezone of an unlinked match is not defined.
10. **Abuse limits.** No cap on matches per host or pending requests per player, and no AC. This matters because moderation staffing is open (OD-5).
11. **Authorization matrix.** `AUTHORIZATION_MATRIX.md` has no rows for host, joining player or moderator on open matches. §8 can only be tested against the matrix once rows exist.
12. **Concurrency.** AC-192 is good. Add the concurrent host-edit case (capacity lowered below the accepted count) when gap 2 is written.

I did not write these ACs. Gaps 1, 2, 3, 6, 9, 10, 12 can be drafted once C1 to C3 are answered; gaps 7 and 8 can be drafted now. Gaps 4, 5 and 11 need DR-43 and DR-40.

## 4. Smaller points
- **Telemetry** says no message content. Keep it that way (REQ-021 AC-115).
- **Cost sharing (OD-4)** is correctly out of scope (DR-10).
- **Priority.** P2; decide DR-43 and DR-40 before building. REQ-008 and REQ-018 are the dependencies.

## 4a. Step 1 applied (2026-12-02)
- Wording: header adds BR-017 and marks ADR-009 and ADR-011 Open. Matrix §10.1: AC-192 is now REQ-only and AC-195 maps to BR-017 and BR-009.
- Gaps 3, 7, 8: added proposed T1-AC-353 to 355 (contact privacy, messaging access and rate limit, duplicate and self requests).
- Not done: gaps 1, 2, 6, 9, 10, 12 (wait for C1 to C3), gaps 4, 5, 11 (DR-43, DR-40) and C1 to C11 decisions.

## 5. Recommendation
Do not approve REQ-009 yet.
1. **Now (wording):** correct the header (ADR-009 and ADR-011 Open) and the BR links in §1.
2. **Decisions:** C1, C2, C3, C4, C6, C7, C10 (Product, DR-43 and DR-40); C5 (Product + Legal, DR-21); C8 (Operations); C9 (owners); C11 (Legal, DR-34).
3. **Draft ACs now:** gaps 7 and 8; the rest after the decisions above.
