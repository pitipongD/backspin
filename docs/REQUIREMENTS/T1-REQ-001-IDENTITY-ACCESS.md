# T1-REQ-001-IDENTITY-ACCESS

**Domain:** Identity & Access  
**Priority:** P0  
**Status:** Draft v2 — rewritten with domain-specific content; items tagged **[PROPOSED]** are drafting suggestions, not approved policy; items tagged **[OD-n]** are open decisions (section 15)  
**Business rules:** BR-001, BR-016 (tool authorization), BR-017  
**Decisions:** ADR-004 (identity/OTP/sessions), ADR-013 (tenant isolation/RLS), ADR-011 (minors)

## 1. Purpose
Give every person one secure platform identity and evaluate every protected operation against that person's active, resource-scoped role grants, so that tenants and events are isolated and privileged actions are traceable.

## 2. Actors
| Actor | Interaction |
|---|---|
| Player | Registers, verifies, signs in, manages sessions |
| Organization owner / venue manager / venue staff | Hold tenant-scoped grants; invite and revoke staff |
| Tournament organizer / director / referee / scorer | Hold event-scoped grants |
| Platform operations / support / finance / moderator / super admin | Hold platform grants; support access is time-bound elevation |
| Guardian | Out of scope until ADR-011 is accepted |

## 3. Scope
**In:** registration and verification; sign-in; session issue, refresh rotation, revocation; MFA (mandatory for platform roles, organization owners and venue managers, DR-11); role-grant lifecycle (grant, change, revoke, expire); membership invitation; account recovery; account status (active, suspended, deactivated); security audit events.  
**Out:** business/KYC verification (REQ-002, REQ-022); player profile content (REQ-008); data-subject requests (REQ-021); junior accounts (ADR-011); social login unless ADR-004 includes it.

## 4. Preconditions
- ADR-004 accepted (or a documented local-development stand-in that cannot reach production).
- Verification channel (SMS/email) configured for the environment.
- Role catalogue and authorization matrix approved (Phase 0 artefact; Master Spec §8 is the role source).

## 5. Main flows
**Registration:** submit identifier(s) and credential → server normalises email/phone → uniqueness check → verification challenge → verification succeeds → one active identity created → audit/security event → session issued.  
**Sign-in:** submit credential → rate-limit and lockout checks → (roles that require MFA, DR-11) MFA challenge → session + refresh credential issued with device metadata.  
**Refresh:** present refresh credential → rotate (old becomes invalid) → reuse of a rotated credential revokes the whole session family and raises a security event (T1-AC-005).  
**Authorization (every request):** resolve identity → load active grants → evaluate (role, action, resource) against the resource's owning tenant or event, derived server-side from the resource, never from a client-supplied tenant ID (BR-001).  
**Grant/revoke:** authorized actor submits target, role, scope, reason → transaction writes grant and audit event → affected sessions' effective permissions update within the bounded propagation time **[OD-5]**.

## 6. Alternate and failure flows
- Invalid/duplicate identifier: field errors; do not reveal whether another account exists where enumeration is a risk (T1-AC-078).
- Verification expired/exhausted: new challenge with rate limit; no identity created.
- Cross-tenant or cross-event access: deny with a generic not-found/forbidden response, write a security audit event (T1-AC-003).
- Verification provider outage: show pending state; no partial identity; safe retry.
- Concurrent registration of the same identifier: exactly one wins (unique constraint), the other receives a safe conflict.
- Revoked/suspended account holding a live session: next request is rejected within the propagation bound.

## 7. Data entities
Existing (DATABASE_DESIGN): `users`, `user_profiles`, `organization_memberships`, `venue_staff`.  
**[PROPOSED] additions** (to be validated in the ERD review): `credentials`, `verification_challenges`, `sessions` (family id, device metadata, revoked_at), `refresh_tokens` (hash, rotated_at), `role_grants` (scope_type, scope_id, role, status, granted_by, reason, expires_at), `security_events`. Event-scoped roles need `role_grants` rather than only organization memberships.  
Identifiers stored normalised (`email_normalized`, E.164 phone). Secrets stored only as adaptive hashes.

## 8. Permissions (summary)
| Operation | Allowed actors |
|---|---|
| Manage own account/sessions | Authenticated self |
| Invite/revoke venue staff | Organization owner; venue manager within own venue |
| Grant/revoke event roles | Tournament organizer for that event |
| Grant/revoke platform roles | Platform super admin (dual control **[OD-6]**) |
| View another tenant's identity data | Nobody, except audited support elevation (REQ-022, T1-AC-069) |

The full role × resource × action matrix is a Phase 0 deliverable and must precede implementation.

## 9. Business rules
BR-001 (one identity, multiple scoped memberships, tenant derived server-side, exceptional audited support access). AGENTS.md: never trust client-supplied role or tenant.

## 10. API and events
Endpoints (ADR-004 may change the set): `POST /auth/register`, `/auth/verify` **[PROPOSED]**, `/auth/login`, `/auth/refresh`, `/auth/logout`, `/auth/mfa/*` **[PROPOSED]**, `GET /me`, `GET/POST/DELETE /organizations/{id}/members`, `/tournaments/{id}/roles`.  
Events (outbox): `user.registered`, `user.suspended`, `role.granted`, `role.revoked`, `session.family_revoked`, `auth.cross_tenant_denied`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-001
Given a new user submits valid registration data, when verification succeeds, then one active identity is created and duplicate normalized email/phone identities are prevented according to account policy.

### T1-AC-002
Given a user has multiple roles, when they access a resource, then authorization is evaluated against the resource scope and active membership.

### T1-AC-003
Given a venue manager from Tenant A requests Tenant B data, when the request is processed, then access is denied and the attempt is security-audited.

### T1-AC-004
Given a privileged role is granted or revoked, when the change commits, then actor, target, scope, reason and timestamp are recorded.

### T1-AC-005
Given refresh credentials are rotated or revoked, when an old credential is reused, then it is rejected, the whole session family is revoked, and a security event is recorded (§5 Refresh).

New:

### T1-AC-075
Given verification or sign-in attempts exceed the configured threshold for an identifier or source, when further attempts arrive, then they are throttled or locked per policy and a security event is recorded. (Thresholds: OD-3.)

### T1-AC-076
Given a user holds a role that requires MFA (platform roles, organization owner, venue manager; DR-11), when they attempt a privileged action without a satisfied MFA step in the current session, then the action is denied.

### T1-AC-077
Given a membership or role grant is revoked or expires, when the holder makes the next request, then access is denied within the configured propagation bound, including on existing sessions.

### T1-AC-078
Given a sign-in or registration fails, when the response is returned, then it does not disclose whether the identifier belongs to an existing account.

### T1-AC-079
Given a credential recovery or reset completes, when it commits, then all existing sessions for that identity are revoked and the user is notified.

### T1-AC-080
Given two concurrent registrations use the same normalised identifier, when both commit, then exactly one identity exists.

### T1-AC-221
Given a platform role is requested for a user, when the request is made, then the role is not active until a second, different person with authority to grant it approves; the requester cannot approve their own request, and both people, the target, scope and reason are recorded (BR-001, DR-11). **[PROPOSED]** *Added in the 2026-12-02 review; needs approval with the requirement.*

### T1-AC-222
Given the verification provider is unavailable or returns an error, when a user submits registration or sign-in verification, then the user sees a pending or retry state, no identity or session is created, and a safe retry does not create a duplicate identity or a second challenge that bypasses throttling. **[PROPOSED]**

### T1-AC-223
Given a role grant has an expiry time, when the time passes, then the grant becomes inactive without manual action, the expiry is recorded as an audit event, and the holder is denied on the next request within the bound in T1-AC-077. **[PROPOSED]**

## 12. Test cases
Authorization matrix tests (every role × sampled resource, positive and negative); tenant-escape tests via every ID parameter and nested resource; refresh rotation reuse; concurrent registration; revoked-grant propagation timing; MFA bypass attempts; enumeration timing/response uniformity; OTP abuse; audit event presence for every grant change.

## 13. Telemetry
Operation, outcome, latency, correlation ID, error class, failed-auth rate, lockout count, MFA challenge success rate, cross-tenant denial count. No raw identifiers, OTPs or tokens in logs.

## 14. Dependencies
ADR-004, ADR-013, REQ-021 (audit), REQ-017 (verification messages), REQ-022 (support elevation).

## 15. Open decisions
- OD-1 Primary identifier(s): email, phone, or both ("account policy" in T1-AC-001 is undefined). **Resolved 2026-12-24 (DR-04, owner's answer):** both; at least one verified at registration; one active identity per normalised email and per normalised E.164 number.
- OD-2 Managed identity vs custom (ADR-004). **Resolved 2026-12-24 (DR-04, owner's answer):** built into the monolith behind one `identity` package.
- OD-3 Rate-limit and lockout thresholds; OTP length/expiry.
- OD-4 ~~Privileged roles for MFA~~ **Resolved 2026-11-30 (DR-11):** MFA mandatory for all platform roles, organization owners and venue managers; other roles per later risk review.
- OD-5 Access-token lifetime and permission propagation bound. **Form decided 2026-12-24:** opaque session credential plus rotating refresh credential, grants resolved per request (propagation bound zero); the numbers are configuration values owned by Security and still unset.
- OD-6 ~~Dual control~~ **Resolved 2026-11-30 (DR-11):** platform-role grants need two-person approval.
- OD-7 ~~Multi-role login~~ **Resolved 2026-11-30 (DR-11):** one login may hold several role contexts (BR-001); the UI context-switching design is still open.
