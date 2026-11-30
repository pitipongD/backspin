# T1-REQ-023-MOBILE-EXPERIENCE

**Domain:** Mobile Experience  
**Priority:** P1  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15). Native mobile implementation is blocked by ADR-003 (framework) and ADR-004 (identity).  
**Business rules:** BR-004, BR-006 (server truth for payment), BR-015  
**Decisions:** ADR-003 (mobile framework), ADR-004 (sessions)

## 1. Purpose
Deliver a mobile-first player experience for the core booking, payment-recovery, tournament and notification journeys that behaves correctly on poor networks and never trusts client state over server state.

## 2. Actors
Player on a phone (primary); venue staff and officials using tablets or phones for check-in and scoring (secondary); the mobile app; push providers.

## 3. Scope
**In:** responsive web on supported mobile viewports (available first); the native or cross-platform app per ADR-003 for core player flows; push notifications; deep links; secure local storage; resilience to network loss during checkout; minimum supported OS and app versions; accessibility baseline.  
**Out until decided:** the choice of framework (ADR-003); owner and organizer portals as native apps; offline-first booking (bookings must be created online).

## 4. Preconditions
ADR-003 accepted before any native code. API contracts and design tokens shared with web (`contracts/openapi`, UX spec). Push provider selected (REQ-017, DR-18).

## 5. Main flows
**Core booking on mobile:** search → venue → availability → quote → hold → payment → server-confirmed result, all operable at supported viewports without horizontal scrolling (T1-AC-070).  
**Network loss at checkout:** the client stores only a reference (booking/payment ID and idempotency key); on reconnect it fetches authoritative state and never resubmits blindly (T1-AC-071).  
**Payment return:** deep link or redirect returns to the app; the app polls server state; the redirect itself proves nothing (T1-AC-024).  
**Push:** user opts in; token registered per device; notifications follow REQ-017 preferences; tapping opens the target through an authenticated deep link.  
**Version control:** app calls a version endpoint at start; below the minimum supported version it prompts an upgrade **[PROPOSED]**.

## 6. Alternate and failure flows
- Offline: read-only cached content with a clear offline state; write actions disabled with explanation.
- Session expired or revoked: re-authentication flow that preserves intent where safe.
- Deep link to a resource the user cannot access: generic denial, no data leak.
- Push permission denied: in-app notification list remains available (if in scope, REQ-017 OD-5).
- App backgrounded during payment: state recovered from server on resume.
- Device rooted or jailbroken: policy **[OD-4]**.

## 7. Data entities
No new core tables. **[PROPOSED]** `devices` (user, platform, push_token_hash, app_version, last_seen_at, revoked_at) and `app_versions` (platform, minimum_supported, latest). Client stores only non-sensitive state; tokens live in the OS secure store (Keychain/Keystore).

## 8. Permissions
Same server-side authorization as web; mobile adds no privileges. Device revocation is available to the user and to platform security. Push content is minimal and contains no sensitive personal or payment data (T1-AC-055).

## 9. Business rules
BR-004 (booking confirmation requires verified payment); BR-006 (never mark paid from a redirect); BR-015 (notifications derive from committed events). UX spec §5: mobile-first player flows, one-handed key actions, no horizontal scrolling, accessible alternatives for complex views.

## 10. API and events
Uses the public API; additions: `POST /me/devices`, `DELETE /me/devices/{id}`, `GET /app/versions`.  
Events: `device.registered`, `device.revoked`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-070
Given a player uses a supported mobile viewport, when core booking flow is completed, then all essential actions are operable without horizontal scrolling.

### T1-AC-071
Given a mobile network disconnects during checkout, when the app reconnects, then it retrieves authoritative booking/payment state without duplicate submission.

New:

### T1-AC-185
Given the app stores authentication material, when it is persisted on the device, then it is held in the OS secure store and never in plain local storage or logs.

### T1-AC-186
Given an app version is below the minimum supported version, when it starts, then the user is prompted to upgrade and unsupported calls are rejected safely.

### T1-AC-187
Given a deep link opens a protected resource, when the user is unauthenticated or unauthorised, then they are routed to sign-in or denied without exposing resource data.

### T1-AC-188
Given a user revokes a device or signs out everywhere, when the device next calls the API, then its session and push token are invalid and no further pushes are sent.

### T1-AC-189
Given key player journeys (search, booking, payment status, notifications) are assessed against WCAG 2.2 AA, when tested at supported sizes with screen reader and keyboard/switch access where applicable, then no blocking accessibility defect remains (closes part of traceability gap G-14).

### T1-AC-190
Given the app is closed or backgrounded during payment, when it resumes, then it displays the server-confirmed booking and payment state before allowing any retry.

## 12. Test cases
Responsive viewport matrix; network-loss and airplane-mode during hold, payment and confirmation; resume after background kill; deep link authorization; secure-storage inspection on test devices; push token lifecycle; version gate; accessibility audit (automated plus manual screen reader); low-end device performance; Thai and English rendering.

## 13. Telemetry
App version distribution, crash-free sessions, checkout recovery success, push opt-in and delivery rate, deep-link failures. No personal data in client analytics beyond consented, minimised events.

## 14. Dependencies
REQ-001, REQ-005, REQ-007, REQ-017, UX spec; ADR-003, ADR-004; push provider (DR-18).

## 15. Open decisions
- OD-1 Framework (React Native/Expo vs native) and whether launch is web-only on mobile (ADR-003).
- OD-2 Minimum supported OS and browser versions.
- OD-3 Store accounts, signing and release process ownership.
- OD-4 Rooted/jailbroken device policy and certificate pinning.
- OD-5 Whether staff check-in and scoring ship in the player app, a separate app, or responsive web.
