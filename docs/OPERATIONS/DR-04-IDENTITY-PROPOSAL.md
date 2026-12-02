# DR-04 proposal: identity, sessions and verification (draft)

**Status:** Draft proposal written 2026-12-02 for the decider (Security + Engineering, with the owner for cost and vendor choices). Nothing here is decided. No provider, library or service was evaluated, installed or contacted; no price, feature or region claim about any vendor is made. Adding an external identity or SMS service needs the owner's approval first (`CLAUDE.md`).
**Decision row:** `DECISION_REGISTER.md` DR-04 (ADR-004, REQ-001 OD-1, OD-2, OD-5); related DR-29 (thresholds), DR-11 (MFA roles, decided), DR-15 (provider regions), DR-18 (SMS and email channels), DR-21 (retention).
**What it unblocks:** Phase 1 item 3 (identity, sessions, MFA, authorization middleware); REQ-001 AC-001, 005, 075 to 080; REQ-002 invitation ACs; the `organizations` INSERT path and the derivation of `app.org_ids` (`PHASE_1_GATE_STATUS.md` §6); REQ-023 session and device rules (ADR-004).

## 1. What is already fixed and must not be reopened by this decision
- A person has one identity and may hold several role contexts (BR-001, DR-11). MFA is mandatory for all platform roles, organization owners and venue managers (DR-11). Platform-role grants need two-person approval.
- Authorization is evaluated on every request against grants loaded server-side, and the tenant context is set per transaction from them (ADR-013: `app.user_id`, `app.org_ids`, `app.elevation_id`, `SET LOCAL` only). Client-supplied tenant, role or price is never trusted.
- Refresh credentials rotate; reuse of a rotated credential revokes the whole session family and raises a security event (REQ-001 AC-005). Recovery revokes all sessions (AC-079). Responses never reveal whether an identifier exists (AC-078). Concurrent registration of one identifier yields one identity (AC-080).
- The data design already assumes tables in our own database: `users` with `email_normalized` and `phone_e164` (C2), `verification_challenges.code_hash` (C3), `sessions` and `refresh_tokens.token_hash` (C3) (`DATA_CLASSIFICATION.md` §3). OTP codes are never logged.
- Redis is never the sole correctness mechanism, and authentication and OTP rate limits must not fail open when Redis is down (REQ-024 AC-288; `P0_DECISIONS_BACKLOG.md` 1.10).

## 2. The decisions, as separate questions
DR-04 bundles five questions. They can be decided in order; each later one depends on the earlier ones.

### Q1. Managed identity service or authentication built into the monolith
| | A. Built into the Go monolith | B. Managed (hosted) identity service | C. Self-hosted open-source identity server |
|---|---|---|---|
| Matches current docs | Yes: the tables and rules above assume it | No: `sessions`, `refresh_tokens` and credentials would live at the vendor; REQ-001 §7 and the data classification change | Partly |
| Control of AC-005 (reuse detection revokes the family), AC-077 (revocation bound) and per-request grants | Full, tested with our own integration tests | Depends on what the service exposes; each AC must be proven against it before choosing | Depends on the product and its configuration |
| Security burden | Ours: password hashing, OTP, rate limits, recovery, session store, review of each flow | Shared; vendor holds credential data | Ours for operation and patching, plus a second runtime |
| Data region and transfer (ADR-005, DR-15, PDPA) | In our region choice | A processor of identity data in another party's region: needs Legal review before any real user | Our region |
| Cost and lead time | Engineering time; SMS or email delivery cost either way | Recurring vendor cost per user or per message (unknown, needs quotes); procurement lead time | Engineering and operations time |
| Lock-in and exit | None beyond our own code | Moderate to high: password hashes and sessions are hard to move | Moderate |
| Outage dependence | Our database only (plus the OTP channel) | A sign-in outage if the vendor is down | Ours |
Questions the decider should answer before choosing B or C: can it run in the chosen region; does it support rotation with reuse detection and server-side revocation; can grants stay in our database (ADR-013) with only the identity subject at the vendor; how are we billed per active user; what is the export path.
**Proposal for the decider to confirm or reject:** start with A for the launch scope, keeping a single `identity` module boundary and storing any external subject as an optional column on `users`, so B can replace the credential and OTP parts later without touching authorization. Reason: the existing documents, the RLS design and the AC set already assume A, no vendor quote or region review is needed to begin, and the hardest requirements (AC-005, AC-077) are testable in our own code. The cost is that Security owns more review. This is a proposal, not a recommendation to skip a security review.

### Q2. Primary identifier (REQ-001 OD-1)
| Option | Fits | Risks and costs |
|---|---|---|
| Email only | Receipts, recovery, invitations, owners and managers | Players in Thailand may expect a phone number; weaker for a SMS-first channel mix |
| Phone only (OTP) | Players; matches likely SMS and LINE channels (DR-18) | Recycled numbers and SIM swap take over accounts; each login may cost an OTP; recovery depends on one number |
| Both, at least one verified at registration, the other addable and verified later | Covers players, staff and organizers; recovery can use either | Two uniqueness rules (AC-001, 080), more states, and a rule for what happens when one identifier is lost or taken |
Needs an answer for: which identifier an invitation (REQ-002) targets; which one is used for recovery and for security notices; whether a phone number may be changed and how that is verified; E.164 only or foreign formats too.
**Proposal:** support both, require one verified at registration, require a verified email for roles that need MFA and receipts, and define "account policy" in AC-001 as: one active identity per normalised email and per normalised E.164 number. The decider owns this because it changes who can register.

### Q3. Primary credential and second factor
- Password plus verification code at registration, or passwordless (code every sign-in)? Passwordless removes password storage but raises SMS or email volume and makes every sign-in depend on the channel. The security document already assumes password hashing with an adaptive algorithm.
- Second factor for the DR-11 roles: authenticator app codes, SMS codes (weaker and costly), or a stronger factor later. Which one is required is a Security decision; the requirement says only "MFA".
- MFA at sign-in versus step-up per action (REQ-001 review F3; `P0_DECISIONS_BACKLOG.md` 1.3): the authorization matrix already marks actions with ✔M, which is step-up. Both can coexist: MFA at sign-in for the listed roles plus a recent-MFA check on ✔M actions.
**Proposal:** password plus verified identifier for players; MFA for the DR-11 roles with an authenticator-app factor as the default and SMS only as a fallback Security accepts; step-up on ✔M actions. Needs Security's confirmation.

### Q4. Session model and permission propagation (REQ-001 OD-5)
| Option | How it works | Effect on AC-005, 077 and ADR-013 |
|---|---|---|
| Opaque session credential plus rotating refresh credential, both stored hashed server-side | Every request looks up the session; grants are loaded from the database (or a very short cache) | Revocation takes effect at the next request; propagation bound equals the cache lifetime, which can be zero. Costs one session lookup per request |
| Short-lived signed access token plus rotating refresh credential | The token proves the session; grants are still loaded from the database per request | Revocation of grants is immediate; revocation of the session lasts until token expiry unless a deny list is checked |
| Signed token with grants embedded | No lookup | Grants stale until expiry; conflicts with AC-077 unless the lifetime is very short; not compatible with how ADR-013 derives `app.org_ids` |
The third option is not proposed. Between the first two, the difference is where session revocation is checked. Whatever is chosen, the numbers (access lifetime, refresh lifetime, absolute session limit, propagation bound, idle timeout) are configuration values owned by Security (REQ-001 OD-5) and must not be hard-coded; `check` tests assert "per configured value" until they are set.
Transport: cookie-based sessions for web (needs CSRF protection and strict CORS, `SECURITY_AND_PRIVACY.md`) and a secure OS store on mobile (REQ-023 AC-185). One session model should serve both.
**Proposal:** option one or two with grants always resolved per request from the database; Security picks the values.

### Q5. Verification channel and the local stand-in (REQ-001 §4, review F6)
- OTP delivery uses the notification foundation (outbox, REQ-017) and the SMS and email providers chosen under DR-18 and DR-15. No provider is chosen here.
- Define the local-development stand-in: a verification channel that records codes only in a local test sink, enabled only by a development configuration, and refused at startup in any non-local environment (the same guard proposed for the mock payment adapter, REQ-007 §4). Without this, AC-001 and AC-075 cannot be tested locally and nothing stops a stand-in from reaching staging.
- Thresholds, OTP length and expiry, resend limits: DR-29. They must fail closed if Redis is down; the fallback mechanism (database counters or in-process limits) is `P0_DECISIONS_BACKLOG.md` 1.10.

## 3. What each answer changes in the repository
| Answer | Documents and code that change |
|---|---|
| Q1 | ADR-004 (accepted text), REQ-001 §4 and §7, `DATABASE_DESIGN.md`, `DATA_CLASSIFICATION.md` §3 rows for sessions and credentials, ADR-005/DR-15 processor list if B or C |
| Q2 | REQ-001 AC-001 and AC-080, REQ-002 invitation flow, REQ-017 recipient rules, `users` constraints |
| Q3 | REQ-001 AC-076, `AUTHORIZATION_MATRIX.md` MFA wording (the matrix's proposed reading), security document |
| Q4 | REQ-001 AC-005 and AC-077, OD-5, configuration register, REQ-023 session rules |
| Q5 | REQ-001 §4, REQ-017 OTP path, REQ-024 AC-288, a change record in `CHANGE_RECORDS/` |
After the decision: record it in a change record, update the register row and the requirement open decisions in the same change, then remove the item from `P0_DECISIONS_BACKLOG.md` 1.1.

## 4. What is needed from outside this repository
- Cost and delivery quality of SMS OTP and email for the expected volume (quotes, not guesses).
- Legal review of any identity or SMS processor and its region (DR-15, DR-21 ⚖).
- Security sign-off on the values in DR-29 and the session numbers.
- If Q1 is B or C: a written check of each REQ-001 AC against the candidate before it is chosen.

## 5. Suggested order
1. Q1 (owner and Security): decides whether the rest is about our own tables or a vendor.
2. Q2 and Q3 (owner, Security, Product): decide how people register and sign in.
3. Q4 and Q5 (Security with Engineering): numbers, session model, local stand-in.
4. Then DR-29 values, so AC-075, 077 and 005 can be written as concrete tests.

## 6. Not covered
Social sign-in (REQ-001 §3 excludes it unless ADR-004 includes it), guardian and minor accounts (ADR-011), KYC of organizations (REQ-002, DR-23), and support elevation (REQ-022, DR-16).
