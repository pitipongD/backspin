# DR-24 proposal: audit integrity, write path and visibility (draft)

**Status:** Draft proposal written 2026-12-02 for the decider (Security, with Architecture, Product and Operations where marked). Nothing here is decided. No service, tool or dependency was evaluated or installed; adding an external storage or timestamping service needs the owner's approval first (`CLAUDE.md`). Retention, erasure and the legal basis for keeping audit data are DR-21 (⚖) and are not decided here.
**Decision row:** `DECISION_REGISTER.md` DR-24 (REQ-021 OD-4, OD-5; REQ-022 OD-6). The register's default is "database permissions plus backup-level protection first; add hash chaining if security review requires". Related: DR-21, DR-16, DR-52, DR-54.
**What it unblocks:** Phase 1 item 4 beyond the first slice (T1-AC-110 and 111 can start without it), REQ-021 AC-116 and the audit ACs of every other requirement, REQ-022 elevation visibility, the `audit_events` and `security_events` schemas.

## 1. What is already fixed
- `audit_events` is append-only for application roles: INSERT and SELECT only (REQ-021 §7, AC-111, `DATABASE_DESIGN.md` §8). Nobody in the application can update or delete audit rows.
- A covered privileged or financial action writes its audit event in the same transaction and fails if it cannot (REQ-021 §5, AC-110).
- Audit payloads reference records; they do not copy personal data or secrets (REQ-021 §7). Actor and target are identifiers.
- Runtime roles are not owners and have no `BYPASSRLS` (migration 0001, ADR-013). Migrations run as a separate owner role.
- `AGENTS.md` and `DATABASE_DESIGN.md`: audit, financial and published-result rows are never deleted by the application role.
- Redis is never the sole correctness mechanism, and audit must not depend on it.

## 2. The decisions, as separate questions

### Q1. Integrity mechanism (REQ-021 OD-4)
The threat is not the application role (it cannot update rows) but a person or process with the owner role, a database administrator, or a restored backup that has been edited.
| Option | What it gives | What it costs or leaves open |
|---|---|---|
| A. Permissions plus backup-level protection (the register default) | Simplest. Same-transaction write is preserved. Backup access is restricted and logged | A privileged database user can alter rows without detection. Detection depends on process, not on data |
| B. A plus hash chaining inside the database | Tampering by editing or deleting a row breaks a verifiable chain; a scheduled verification job reports the break | Inserts must be ordered per chain. One global chain serialises all audit writes; one chain per organization or per partition reduces that but leaves cross-tenant events to place. The cost is not measured and must be tested against the booking write target (DR-52, DR-22). Retention by partition needs the chain to be anchored at partition boundaries |
| C. A or B plus periodic anchoring of the chain head outside the database | Detects a full rewrite of the database, including chain recomputation | Needs a storage location the database administrator cannot write (a separate account or service). That is a new external dependency and needs approval |
| D. External immutable storage as the primary store | Strongest separation | Cannot join the business transaction, so AC-110 "same transaction, fail closed" no longer holds as written; needs a local record plus asynchronous copy, which is C with extra steps |
**Proposal:** start with A, and design `audit_events` so that B can be added without changing the callers: a nullable `chain_hash` and a `chain_id` column, and a single write function used by all services. Revisit B and C when Security rates the owner-role threat (DR-51) and when the volume and write latency are measured. Reason: A meets AC-110 and AC-111 as written, and B's cost depends on numbers that do not exist yet. The decider may prefer B from the start if Security rates the owner-role threat as likely; that changes the schema only by the two columns and a verification job.

### Q2. Write path and what happens on failure (REQ-021 review C2, C3)
| Case | Proposed rule | Why |
|---|---|---|
| Covered privileged or financial action | Audit insert in the same transaction; if it fails the action rolls back (AC-110) | Already required |
| Denied request (cross-tenant attempt, permission denial) | After the denial, write the audit event in a separate short transaction. If that write fails, the request is still denied, the failure is logged with the correlation ID to the structured log, and an alert fires | The denial already protects the data. Failing the request twice adds nothing; losing the evidence silently is the risk, so it is made visible |
| "Audit store unavailable" (REQ-021 §6) | With the audit table in the same PostgreSQL database, this is the same as the database being unavailable. The sentence only matters for an external store (Q1 option D) and should say so | Removes an unreachable branch from the requirement |
| Worker and system actions | Same function and same rule, with the worker role and the organization set explicitly per job (ADR-013) | One path to test |
Needs a decider answer on the failed denial audit write: log and alert only (proposed), or reject the request with a server error. The second is safer for evidence and worse for availability under attack.

### Q3. Security events and audit events (REQ-021 review C4)
`DATABASE_DESIGN.md` already defines two tables: `security_events` (lockouts, cross-tenant denials, MFA failures; high volume) and `audit_events` (privileged and financial actions).
| Option | Consequence |
|---|---|
| One table with a category | Single query surface and one retention rule; high-volume failed logins dilute the audit table and share its stricter permissions and retention |
| Two tables (current design) | Different volume, retention and read permissions; needs a rule for which events go where, and a link for events that belong to both |
**Proposal:** keep two tables. A failed cross-tenant access is on REQ-021's audited list, so it goes to `audit_events`; failed sign-ins, lockouts, MFA failures and refresh-credential reuse go to `security_events`. An event may carry the other's identifier when it belongs to both (for example reuse of a refresh credential that also revokes sessions). The rule is part of the master list in section 4.

### Q4. Who reads audit data, and what a tenant sees (REQ-021 OD-5, review C6, C7)
| Question | Options | Notes |
|---|---|---|
| Platform readers | Map to existing roles (platform operations, support, super admin) as in the authorization matrix; or add finance read for financial events; or add a dedicated security reviewer role | The matrix has no security reviewer role and no finance read. A new role needs DR-11's catalogue change record. Export stays with support and admin in the matrix |
| What a tenant owner sees | (1) nothing; (2) a limited view of events about their own organization: role grants, staff changes, price and policy changes, support elevations that touched their data; (3) everything scoped to the organization | Option 2 shows the tenant when platform staff accessed their data, which is a trust feature, and exposes nothing about other tenants. It needs tenant-scoped RLS on audit reads, and a decision on whether an event may reveal the actor's identity (a named support agent) or only their role |
| Audit of audit reads | Every read and export (AC-116) or only sensitive categories (§5) | Audit reads are low volume. Proposed: every read and export, and fix §5 to say so |
**Proposal:** platform readers stay on the existing roles plus a finance read limited to financial event classes; tenants get option 2 for their own organization with actors shown by role and, for support elevation, by role and elevation ID; every read and export is audited. Product and Security confirm the tenant scope.

### Q5. Admin access restrictions (REQ-022 OD-6)
Options for the admin surface: MFA and the existing role checks only; or additionally a network restriction (allow-list or private access) on admin routes; or a separate admin hostname with its own session policy. The network option depends on hosting (ADR-005) and on whether support staff work from fixed locations. It is a DevOps and Security decision; this proposal only records that MFA with step-up on ✔M actions applies in every case (DR-11) and that a network restriction would add to it, not replace it.

## 3. Interaction with retention and erasure (DR-21, `P0_DECISIONS_BACKLOG.md` 1.4)
- Because audit rows hold identifiers and references rather than personal data, the audit table may not need any UPDATE or DELETE for erasure. Personal data lives in `users` and related tables, where pseudonymisation or deletion can run; audit rows then point at a pseudonymised subject. This is an argument the decider can test against Legal, not a legal conclusion.
- Retention at the end of a period would then be partition-level (`DATABASE_DESIGN.md` partitions only after measured volume) and run by the owner role, not by the application role; with hash chaining the chain must be anchored before a partition is dropped.
- If DR-21 requires editing audit rows, Q1 options B to D change. Decide DR-21 and Q1 together.

## 4. Proposed master list of audited action classes (for approval)
REQ-021 §5 lists the minimum classes. The reviews found these further classes in other requirements; each needs the owner's agreement before the list is final (REQ-021 review C5). Sources are the review items in `REQ_REVIEWS/` and `P1_P2_DECISIONS_BACKLOG.md` 4.3.
| Class | Source |
|---|---|
| Staff invitation, assignment and revocation; role and grant changes | REQ-001, REQ-002 AC-084 |
| Venue approval, rejection, suspension, re-review submission | REQ-002, REQ-022 |
| Court status and blackout changes | REQ-003 AC-090, 232 |
| Booking staff overrides and manual transitions | REQ-005 AC-095 |
| Price, fee, commission and settlement-term changes; refunds and approvals; payouts; reconciliation resolution; ledger compensations | REQ-006, REQ-007, REQ-022 |
| Tournament publish, amend, cancel; organizer verification; draw generation, approval, publication and revision; schedule publication, reschedule, delay; result verification, publication, correction and dispute decisions; entry eligibility decisions, exceptions and withdrawals | REQ-010 to REQ-014 |
| Membership adjustments, plan publication; coach approval, verification and split-term changes | REQ-015, REQ-016 |
| Review moderation, dispute decisions, evidence access, venue penalties | REQ-018 |
| Report runs of class C3 data, elevated report runs, exports | REQ-019 |
| AI approval decisions, tool enablement, kill-switch changes | REQ-020 |
| Device registration and revocation | REQ-023 |
| Support elevation, feature-flag and system-setting changes, webhook secret rotation, failed cross-tenant access, data exports, DSR handling | REQ-021, REQ-022 |
Security events (to `security_events`, Q3): failed sign-in, lockout, MFA failure, refresh-credential reuse, rate-limit blocks.

## 5. What each answer changes
| Answer | Documents and code that change |
|---|---|
| Q1 | REQ-021 §7 and OD-4, `DATABASE_DESIGN.md` §8, a verification job and runbook if B or C, backup access rules |
| Q2 | REQ-021 §5, §6 and AC-110, REQ-024 alert list, a shared audit write function |
| Q3 | REQ-001 §7 (`security_events`), REQ-021 §7, `DATABASE_DESIGN.md` |
| Q4 | REQ-021 §2, §8, OD-5, AC-116, AUTHORIZATION_MATRIX §9 (audit read and export rows), RLS policy for tenant audit reads |
| Q5 | REQ-022 OD-6, hosting and network setup (ADR-005) |
| Section 4 | REQ-021 §5 (minimum classes) and an ACs-to-classes coverage test (REQ-021 gap 1) |
After the decision: change record in `CHANGE_RECORDS/`, update the register row and the requirement open decisions in the same change, and remove `P0_DECISIONS_BACKLOG.md` 1.5 and 1.6.

## 6. What this does not decide
Retention periods, erasure method and legal basis (DR-21 ⚖); refund and payout thresholds (DR-16); the DSR export format; incident response and breach notification (DR-51 ⚖); the choice of any external storage or timestamping service.

## 7. Suggested order
1. Q2 and Q3 first: they fix the write function and the two table schemas Phase 1 item 4 needs.
2. Q1 with DR-21, because both decide whether audit rows are ever edited.
3. Q4 and the section 4 list with the owner of REQ-021 and REQ-022.
4. Q5 with DevOps when hosting is chosen.
