# Change record: DR-04 identity decided in part (owner's answers of 2026-12-24)

- **Date:** 2026-12-24
- **Decision or change ID:** DR-04 (ADR-004, REQ-001 OD-1, OD-2, OD-5); proposal `DR-04-IDENTITY-PROPOSAL.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**). The register names Security and Engineering as deciders; their sign-off on the values below is still needed.
- **How the approval was given:** the product owner answered the proposal's questions in chat on 2026-12-24 ("1 A, 2 both, 4 opaque session, 5 as proposed"; password hashing PBKDF2 from the standard library). The approving person's name is not recorded in the repository.
- **Requested by:** Product owner

## Decided
- **Q1 (OD-2):** authentication is built into the Go monolith behind one `identity` package; any external subject stays an optional column so a managed service can replace the credential and code parts later.
- **Q2 (OD-1):** both email and phone; at least one verified at registration; one active identity per normalised email and per normalised E.164 number (Thai national numbers `0xxxxxxxxx` become `+66…`).
- **Q4 (OD-5, form only):** opaque session credential plus rotating refresh credential, both stored hashed; grants resolved from the database on every request. The numbers (lifetimes, propagation bound) stay configuration values owned by Security.
- **Q5:** a local stand-in channel that exists only in local development and is refused elsewhere; real SMS and email providers are chosen under DR-18 and DR-15.
- **Password hashing:** PBKDF2-HMAC-SHA256 from the Go standard library, iteration count in configuration and stored with each hash so it can be raised or replaced (argon2 would need `golang.org/x/crypto` as a direct dependency, not approved).

## Assumed, not decided
- **Q3:** a password plus a verified identifier is the primary credential (the proposal's default). MFA for the DR-11 roles, step-up on marked actions and the factor type are **not** decided and **not** built.

## Still open
DR-29 thresholds and the OTP length and expiry (the code uses provisional configuration defaults: code 6 digits, 10 minutes, 5 attempts; 5 sign-in failures per identifier and 20 per source in 15 minutes; password minimum 10; PBKDF2 600000 rounds; access 15 minutes; refresh 30 days); MFA; SMS and email providers, cost quotes and region and legal review (DR-15, DR-18, DR-21); recovery flow; memberships and roles; whether a separate database role should hold identity secrets (approach B of the slice 14 design).

## Impact
Allows Phase 1 item 3 to start with the service-level core (`internal/identity`, migration 0018). No external service, dependency or privilege is added.

## Follow-up
Enter the approver name; obtain Security's sign-off on the configuration values; update `DECISION_REGISTER.md` DR-04 when the open items close.
