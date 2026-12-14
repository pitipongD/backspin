# T1-REQ-023-MOBILE-EXPERIENCE

**Domain:** Mobile Experience  
**Priority:** P1  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15). **Scope change 2026-12-14:** native mobile apps are dropped; this requirement now covers responsive web on mobile viewports only. T1-AC-185, 186, 188, 345 to 348, 350 and 351 are dropped; the rest apply to web.  
**Business rules:** BR-004, BR-006 (server truth for payment), BR-015, BR-001, BR-017  
**Decisions:** ADR-003 (dropped), ADR-004 (sessions, Open)

## 1. Purpose
Deliver a mobile-first player experience for the core booking, payment-recovery, tournament and notification journeys that behaves correctly on poor networks and never trusts client state over server state.

## 2. Actors
Player on a phone (primary); venue staff and officials using tablets or phones for check-in and scoring (secondary).

## 3. Scope
**In:** responsive web on supported mobile viewports (available first); web deep links; resilience to network loss during checkout; minimum supported browser versions; accessibility baseline.  
**Out:** native iOS/Android apps, app-store release, push tokens, device registry, app version gate; offline-first booking (bookings must be created online).

## 4. Preconditions
API contracts and design tokens shared with web (`contracts/openapi`, UX spec).

## 5. Main flows
**Core booking on mobile:** search → venue → availability → quote → hold → payment → server-confirmed result, all operable at supported viewports without horizontal scrolling (T1-AC-070).  
**Network loss at checkout:** the client stores only a reference (booking/payment ID and idempotency key); on reconnect it fetches authoritative state and never resubmits blindly (T1-AC-071).  
**Payment return:** the redirect returns to the web app; it polls server state; the redirect itself proves nothing (T1-AC-024).

## 6. Alternate and failure flows
- App backgrounded or tab killed during payment: state recovered from server on resume.
- Offline: read-only cached content with a clear offline state; write actions disabled with explanation.
- Session expired or revoked: re-authentication flow that preserves intent where safe.
- Deep link to a resource the user cannot access: generic denial, no data leak.

## 7. Data entities
No new tables. `devices` and `app_versions` were dropped with the native app (2026-12-14).

## 8. Permissions
Same server-side authorization as web; mobile adds no privileges. 

## 9. Business rules
BR-004 (booking confirmation requires verified payment); BR-006 (never mark paid from a redirect); BR-015 (notifications derive from committed events). UX spec §5: mobile-first player flows, one-handed key actions, no horizontal scrolling, accessible alternatives for complex views.

## 10. API and events
Uses the public API; no additions. `/me/devices` and `/app/versions` dropped with the native app.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-070
Given a player uses a supported mobile viewport, when core booking flow is completed, then all essential actions are operable without horizontal scrolling.

### T1-AC-071
Given a mobile network disconnects during checkout, when the app reconnects, then it retrieves authoritative booking/payment state without duplicate submission.

New:

### T1-AC-185
**Dropped 2026-12-14: native app is out of scope.** Original text retained for history: ~~Given the app stores authentication material, when it is persisted on the device, then it is held in the OS secure store and never in plain local storage or logs.~~

### T1-AC-186
**Dropped 2026-12-14: native app is out of scope.** Original text retained for history: ~~Given an app version is below the minimum supported version, when it starts, then the user is prompted to upgrade and unsupported calls are rejected safely.~~

### T1-AC-187
Given a deep link opens a protected resource, when the user is unauthenticated or unauthorised, then they are routed to sign-in or denied without exposing resource data.

### T1-AC-188
**Dropped 2026-12-14: native app is out of scope.** Original text retained for history: ~~Given a user revokes a device or signs out everywhere, when the device next calls the API, then its session and push token are invalid and no further pushes are sent.~~

### T1-AC-189
Given key player journeys (search, booking, payment status, notifications) are assessed against WCAG 2.2 AA, when tested at supported sizes with screen reader and keyboard/switch access where applicable, then no blocking accessibility defect remains (closes part of traceability gap G-14).

### T1-AC-190
Given the app is closed or backgrounded during payment, when it resumes, then it displays the server-confirmed booking and payment state before allowing any retry.

### T1-AC-345
**Dropped 2026-12-14: native app is out of scope.** Original text retained for history: ~~Given a user signs out or a device is revoked, when the app next runs, then stored authentication material is wiped and refresh follows the approved session design (ADR-004). **[PROPOSED]**~~

### T1-AC-346
**Dropped 2026-12-14: native app is out of scope.** Original text retained for history: ~~Given a device is registered twice or a push token is used by another user after sign-out, when registration runs, then registration is idempotent and the previous binding of that token is removed. **[PROPOSED]**~~

### T1-AC-347
**Dropped 2026-12-14: native app is out of scope.** Original text retained for history: ~~Given push permission is denied or the provider reports a token invalid, when notifications are sent, then the in-app notification list still works and invalid tokens are removed. **[PROPOSED]**~~

### T1-AC-348
**Dropped 2026-12-14: native app is out of scope.** Original text retained for history: ~~Given a deep link carries a malformed or foreign identifier or an external redirect target, when it is opened, then it is denied generically with no open redirect, and a valid link survives sign-in. **[PROPOSED]**~~

### T1-AC-349
Given the device is offline, when the user tries a write action, then it is disabled with an explanation, cached content is labelled offline, and on reconnect authoritative state is fetched before any action. **[PROPOSED]**

### T1-AC-350
**Dropped 2026-12-14: native app is out of scope.** Original text retained for history: ~~Given a crash or diagnostic report is created, when it is stored, then it contains no personal, authentication or payment data. **[PROPOSED]**~~

### T1-AC-351
**Dropped 2026-12-14: native app is out of scope.** Original text retained for history: ~~Given a device is registered or revoked, when the action commits, then actor, device and time are recorded in an audit event. **[PROPOSED]**~~

### T1-AC-352
Given a mobile API call is made, when it is authorised, then the same server-side checks as web apply and a client-supplied role or tenant is ignored. **[PROPOSED]**

## 12. Test cases
Responsive viewport matrix; network-loss and airplane-mode during hold, payment and confirmation; resume after background kill; deep link authorization; accessibility audit (automated plus manual screen reader); low-end device performance; Thai and English rendering.

## 13. Telemetry
Checkout recovery success, deep-link failures. No personal data in client analytics beyond consented, minimised events.

## 14. Dependencies
REQ-001, REQ-005, REQ-007, REQ-017, UX spec; ADR-004.

## 15. Open decisions
- OD-1 closed 2026-12-14: web-only on mobile.
- OD-2 Minimum supported OS and browser versions.
- OD-3, OD-4 dropped with the native app.
- OD-5 Staff check-in and scoring ship as responsive web.
