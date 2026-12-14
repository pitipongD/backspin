# Change record: Extend the Phase 1 entry-gate waiver to slice 17 (HTTP authentication and authorization)

- **Date:** 2026-12-24
- **Decision or change ID:** DR-04 answers (`2026-12-24-dr-04-identity-decision.md`), DR-11 (authorization matrix); REQ-001 T1-AC-002, 003, 077; extends `2026-11-30-phase-1-entry-gates-waiver.md`; design `docs/superpowers/specs/2026-12-24-phase1-slice17-http-auth-design.md`; plan `docs/superpowers/plans/2026-12-24-phase1-slice17-http-auth.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-24: asked for the next slice, chose Bearer header only, approved the written design and chose inline execution. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
`internal/platform/httpapi`: Bearer authenticator, `GET /api/v1/me`, routes `POST /api/v1/auth/register`, `register/verify`, `sign-in`, `refresh`, `sign-out`, the guard `RequireFunction` and `authz.denied` security events; wiring in `cmd/api` (register routes only where a local or test channel exists). Three error codes join the envelope (401, 403, 429). No migration, dependency, database role or external service.

Not waived and not started: MFA, platform roles, invitations, organization creation, IP-level throttling, a real verification channel, moving booking routes behind the guard, OpenAPI paths for auth, cookies and CORS.

## Why
Slices 14 and 15 had no caller; the services were unreachable and refused attempts were unrecorded.

## Impact and risk
First network-reachable authentication. A flaw here exposes accounts. Authenticated users can write many denial events (residual risk). No independent review, no test with a real client or behind a proxy.

## Follow-up
Enter approver name and end date; independent review of slices 14, 15 and 17; throttling by address; sign out everywhere; OpenAPI; MFA.
- **Extension 18 (2026-12-24):** this record.
