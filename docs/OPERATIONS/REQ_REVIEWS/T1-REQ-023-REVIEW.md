# Review of T1-REQ-023 Mobile Experience (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner and Engineering approve it and the names are recorded. No requirement text was changed in this review. REQ-023 is P1 and outside the Phase 1 gate. The mobile framework (ADR-003) and identity and session design (ADR-004) are both `Open`; this review does not choose a framework, push provider or store process, and gives no legal advice on device or data rules.
**Reviewed against:** `T1-REQ-023-MOBILE-EXPERIENCE.md`, BR-004, BR-006, BR-015, BR-001, BR-017, `ENTERPRISE_MASTER_SPECIFICATION.md` (client surface, §11), `UX_UI_SPECIFICATION.md`, `AUTHORIZATION_MATRIX.md`, `DATA_CLASSIFICATION.md`, `ADR-0002-OPEN-DECISIONS.md` (ADR-003, ADR-004), `TRACEABILITY_MATRIX.md` (§2, §3, §10.1, G-14, G-15, G-16), `DECISION_REGISTER.md` (DR-18, DR-22, DR-42, DR-48), and the reviews of REQ-001, 005, 007 and 017.
**Method:** read every section and AC and compared them with the Master Specification's client plan, the session rules in REQ-001 and the payment-recovery rules in REQ-005 and REQ-007. I did not read REQ-024 again; those points are cross-references only.

## 1. Mapping check
The matrix maps ACs 070–071 to the UX specification and BR-004. Proposed in §10.1: 70, 186, 189 → REQ-only; 71, 190 → BR-004 and BR-006; 185, 187 → BR-001; 188 → BR-001 and BR-015. Changes to propose:
- **AC-185** (secure storage of auth material): add BR-001 and cite ADR-004 and DATA_CLASSIFICATION (tokens are C3); it is a security rule with no BR of its own.
- **AC-188** (device revoked, no more pushes): add BR-017 (revocation audited). BR-015 is right for the push stop.
- **AC-190** (resume shows server state before retry): BR-004 and BR-006 are right; add REQ-005 AC-092 and REQ-007 AC-137 for the late-payment case.
- **AC-189** (WCAG 2.2 AA): REQ-only; it closes part of G-14 but the matrix notes web journeys still need an AC.
- **AC-186** (version gate): REQ-only; no BR.
- The header cites BR-015 for notifications but not BR-001 (deep link and device authorization) or BR-017.
- §5 cites T1-AC-024 and §8 cites T1-AC-055; check both. AC-055 is the REQ-017 rule on sensitive content in notifications; AC-024 is a REQ-007 payment rule, not a REQ-023 AC.
ADR-003 and ADR-004 are `Open`. The header does not cite ADR-005 (push provider region) although DR-15 covers it.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Native app in scope versus not scheduled.** §3 puts "the native or cross-platform app per ADR-003" in scope and §1 promises a mobile-first player experience. The Master Specification says responsive web is first-class and native "follows once ADR-003 is accepted" and is not scheduled. AC-185, 186, 188 and 190 apply to an app only, so a web-only launch (OD-1) leaves four of the six new ACs without a subject. | §3, OD-1, Master Spec | Product + Engineering (DR-42) |
| C2 | **Web or app for the same ACs.** AC-070 and AC-071 say "supported mobile viewport" and "mobile network". They apply to responsive web too. AC-185 to AC-188 say "the app". The requirement does not say which ACs a mobile browser must meet, for example secure storage (a browser has none), session revocation and version gates. | §3, §11 | Requirement editor |
| C3 | **Device versus session.** `devices` holds a push token and `revoked_at`. REQ-001 and ADR-004 define sessions and refresh tokens. AC-188 says revoking a device invalidates its session and push token. How a device record links to the session or refresh-token family, whether one device can hold several sessions, and what "sign out everywhere" does to devices is not stated; ADR-004 is open. | §7, AC-188, REQ-001, ADR-004 | Security + Architecture |
| C4 | **Who may revoke.** §8 says the user and platform security may revoke a device. The matrix has "view and revoke own sessions" for every role but no platform-security cell for devices, no MFA marker, and no audit class (REQ-021 C5). | §8, AUTHORIZATION_MATRIX | Security |
| C5 | **Push tokens.** The data model stores `push_token_hash`. A push provider needs the real token to send, so a hash alone cannot be used. Where the token is kept, in what class, and how it is rotated are not stated; DATA_CLASSIFICATION treats tokens as C3. | §7, REQ-017 | Security + Architecture |
| C6 | **Version gate and in-flight payments.** AC-186 rejects unsupported calls. A user on an old app midway through a payment may be blocked from resuming; whether payment recovery (AC-190) is exempt from the gate is not stated. | AC-186, AC-190 | Product |
| C7 | **Payment return via deep link.** §5 says the app returns by deep link or redirect and polls server state; "the redirect itself proves nothing". A deep link with a booking identifier opens the booking: AC-187 covers an unauthenticated user, but a link crafted for a payment result can show success text before the server confirms (the "payment pending" UI is not specified). | §5, AC-187, REQ-007 | Product + Security |
| C8 | **Offline.** §6 allows read-only cached content. Cached data may include bookings, profile and tickets, which are C2 or C3 data on a lost device. Whether the cache is encrypted, how long it lives, and whether a revoked device keeps it, is not stated. AC-185 covers authentication material only. | §6, DATA_CLASSIFICATION | Security |
| C9 | **Idempotency key on the client.** §5 stores "the idempotency key" locally. REQ-005 AC-093 defines idempotency of booking creation; whether the key lives long enough for a long outage, and what happens after the key expires, is not stated. | §5, REQ-005 | Architecture |
| C10 | **Staff and officials.** §2 lists staff and officials as secondary actors and OD-5 asks where check-in and scoring ship. Offline scoring (REQ-014 AC-177) and check-in are write actions; §3 says offline-first booking is out but is silent on scoring. | §2, OD-5, REQ-014 | Product |
| C11 | **Accessibility standard versus tested scope.** AC-189 says "no blocking defect remains" but does not define "blocking", which assistive technologies, or which OS versions. OD-2 (minimum versions) is open and decides the test matrix. | AC-189, OD-2 | Product + UX |
| C12 | **Rooted devices and pinning.** OD-4 leaves both open. Certificate pinning affects the ability to rotate provider certificates and the incident process (DR-51). | OD-4 | Security |
| C13 | **Notification content.** §8 says push content is minimal with no sensitive data (AC-055). A lock-screen preview can show a booking time and venue; whether that counts as sensitive is a REQ-017 decision. | §8, REQ-017 | Product + Security |
| C14 | **Event names.** REQ-017's catalogue lists `device.revoked` (REQ-023); `device.registered` is not in it and has no recipient. | §10 vs REQ-017 §5 | Owners (see REQ-017 C1) |
| C15 | **Decisions cited.** ADR-003 and ADR-004 are `Open`. | Header | None (note only) |

## 3. Gaps in acceptance criteria
1. **Supported viewports.** AC-070 says "supported mobile viewport" but no AC lists them (OD-2), or states a minimum width and zoom.
2. **Core flows beyond booking.** §1 includes tournament and notification journeys. AC-070 covers booking only; no AC for tournament entry, results or the notification list.
3. **Token lifecycle.** AC-185 covers storage. No AC for refresh, expiry, logout wiping stored material, or a restored backup on a new device.
4. **Device registration.** `POST /me/devices` has no AC (a repeated registration, a token reused by another user after sign-out, a user limit).
5. **Push opt-in and permission.** §5 says opt-in; no AC for denied permission leaving the in-app list working (§6), or for a token that the provider reports invalid.
6. **Deep link.** AC-187 covers protected resources. No AC for a link with a malformed or foreign identifier, for open redirects, or for a link that arrives before sign-in and must survive it.
7. **Session expiry mid-action.** §6 says re-authentication preserves intent where safe. No AC defines "safe" (a payment, a cancel).
8. **Offline.** §6 says write actions are disabled. No AC for it, for the cached-data rules (C8), or for returning online.
9. **Network loss.** AC-071 covers checkout. No AC for loss during hold expiry (the hold is not extended), or for the user shown a countdown that is client-side only.
10. **Version control.** AC-186 has no AC for the endpoint's unavailability (fail open or closed), or for the minimum version raised while a user is mid-checkout (C6).
11. **Performance.** §12 lists low-end device performance. No AC or target (DR-22, DR-52, G-15).
12. **Localization.** §12 lists Thai and English rendering. No AC for Thai text overflow, number and date formats, or Buddhist Era display (DR-48, G-16).
13. **Crash and diagnostics.** Telemetry lists crash-free sessions. No AC that crash reports carry no personal or sensitive data.
14. **Audit.** Device registration and revocation are not on REQ-021's audited list (REQ-021 C5). AC-188 does not require an audit event.
15. **Isolation.** §8 says mobile adds no privileges. No AC says every mobile API call is authorized like a web call and cannot pass a client-supplied role or tenant (REQ-001 AC-003 is general).
16. **AI.** If an assistant (REQ-020) ships in the app, no AC covers its disclosure label or the same tool permissions.

I did not write these ACs. Gaps 1 to 10, 13 to 15 can be drafted after C1 and C2 are answered. Gap 11 waits for DR-22 and DR-52, gap 12 for DR-48, and gap 16 for REQ-020 OD-3.

## 4. Smaller points
- **Phase.** Responsive web is the first-class client. Write mobile ACs so that the web-based ones (AC-070, 071, 187, 189, 190) are tested at launch and the app ACs (185, 186, 188) are marked as depending on ADR-003. No native code before ADR-003 and ADR-004 are accepted.
- **Telemetry.** Fine. Keep device identifiers hashed and out of general telemetry.
- **Stores.** Store accounts, signing and release ownership (OD-3, DR-42) need a named owner before any app is built; this review does not choose one.

## 4a. Step 1 applied (2026-12-02)
- Wording: header marks ADR-003 and ADR-004 Open, adds ADR-005, BR-001 and BR-017, and says which ACs apply to a native app only. The references to T1-AC-024 (REQ-007) and T1-AC-055 (REQ-017) were checked and are correct cross-references.
- Gaps 3, 4, 5, 6, 8, 13, 14, 15: added proposed T1-AC-345 to 352 (token wipe, device registration, push permission, deep link, offline writes, crash reports, audit, isolation).
- Not done: gaps 1, 2, 7, 9, 10, 11, 12, 16 and C1 to C14 decisions.

## 5. Recommendation
Do not approve REQ-023 yet.
1. **Now (wording):** correct the BR links in §1, check the AC-024 and AC-055 references, mark ADR-003 and ADR-004 as Open, add ADR-005, and split §3 and §11 into "web" and "app" ACs (C1, C2).
2. **Decisions:** C1, C6, C10, C11 (Product and Engineering, DR-42), C3, C4, C5, C8, C12, C13 (Security), C7, C9 (Architecture and Security), C14 (owners).
3. **Draft ACs now:** gaps 1 to 10 and 13 to 15; the rest after the decisions.
