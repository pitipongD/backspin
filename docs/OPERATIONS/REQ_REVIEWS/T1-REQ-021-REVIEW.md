# Review of T1-REQ-021 Audit & Compliance (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner, Security and Legal approve it and the names are recorded. This is not legal advice: PDPA roles, request timelines, retention periods and cross-border rules are for qualified Thai legal review (DR-21, DR-15).
**Reviewed against:** `T1-REQ-021-AUDIT-COMPLIANCE.md`, BR-001, BR-016, BR-017, AGENTS.md (non-negotiable rules), `AUTHORIZATION_MATRIX.md` §9, `TRACEABILITY_MATRIX.md`, `DECISION_REGISTER.md` (DR-15, DR-21, DR-24), the migrations in `backend/migrations` (0001 to 0003), and the earlier reviews of REQ-001, 002, 003, 005, 007 and 017.
**Method:** read every section and AC, compared the audited action list with the audit ACs of other requirements, and compared the retention ACs with the append-only and no-hard-delete rules. I did not read `DATA_CLASSIFICATION.md` or `DATABASE_DESIGN.md` in full.

## 1. Mapping check
ACs 064–066 and 110–116 map to BR-017. The header also lists BR-001, BR-006, BR-013 and BR-016, but the matrix maps no REQ-021 AC to them. That is acceptable: those rules are covered by the audit ACs of REQ-001, 007, 014 and 020 and by this requirement's coverage list. Say so in the header, or the traceability check will keep showing them as links without tests. No audit table exists yet in the migrations (0001 roles, 0002 organizations, 0003 outbox); item 4 of Phase 1 is not started.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Retention and erasure versus append-only and no hard delete.** AC-111 denies UPDATE and DELETE on audit events to the application role, and REQ-007 AC-132 does the same for ledger entries. AC-112 minimises personal fields in retained records, and AC-114 deletes or anonymises records when a period ends. Minimising or deleting a row needs UPDATE or DELETE. AGENTS.md also says never hard-delete audit, financial or legally retained records. The requirement does not say which role or mechanism does the retention work, or whether retention applies to audit and ledger rows at all. OD-3 (pseudonymisation or crypto-shredding) is the open decision behind this. | AC-111, 112, 114, REQ-007 AC-132, AGENTS.md, OD-3 | Security + Legal (DR-21, DR-24) |
| C2 | **Same-transaction audit versus external storage.** §5 and AC-110 write the audit event in the same transaction as the action. OD-4 allows external immutable storage, which cannot join that transaction. §6 also says "audit store unavailable" fails closed, which only makes sense if the store can be down on its own. | §5, §6, AC-110, OD-4 | Security (DR-24) |
| C3 | **Denied requests.** A failed cross-tenant access is in the audited list, but a denied request has no business transaction to hold the audit write. The requirement does not say what happens if that audit write fails (fail the request, or drop the event). | §5, minimum audited action classes | Security |
| C4 | **Two stores for security events.** REQ-001 proposes a `security_events` table. REQ-021 has one `audit_events` table. It is not said whether security events (failed logins, reuse of a refresh credential) live in the audit table. | REQ-001 §7 vs §7 here | Architecture |
| C5 | **Audited action list is incomplete.** Other requirements audit actions that §5 does not list: staff invitation, assignment and revocation (REQ-002 AC-084), role grants (listed), blackout and court status changes (REQ-003 AC-090 and proposed 232), booking overrides (REQ-005 AC-095), reconciliation resolution and refund approval (REQ-007, gap 10 in its review), re-review submissions (REQ-002 proposed AC-224). Without a master list, the coverage test in §12 passes while those are not audited. | §5 vs the cited ACs | Requirement editor + owners of each requirement |
| C6 | **Who reads the audit log.** §2 says platform operations, support and finance read audit. §8 says platform security and operations roles. The matrix gives read to OPS, SUP (marked "security"), OWN and ADM, gives export to SUP and ADM only, and gives nothing to FIN. There is no "security reviewer" role in the matrix. | §2, §8 vs AUTHORIZATION_MATRIX §9 | Product + Security (DR-24, DR-16) |
| C7 | **AC-116 versus §5.** AC-116 audits every read or export of audit data. §5 says only reads of "sensitive categories" are recorded. | AC-116, §5 | Requirement editor |
| C8 | **Untestable log rules.** AC-066 says "unnecessary personal data" is absent from logs. AC-115 (canary values) is testable and is the better form. AC-066 has no list of what is necessary. | AC-066, AC-115 | Requirement editor + Security |
| C9 | **Decisions cited.** ADR-005 is `Open`. ADR-013 is accepted. | Header | None (note only) |

## 3. Gaps in acceptance criteria
1. **Coverage.** No AC says that every covered action class emits an event. AC-064 says "privileged, financial or result-changing", which is not defined, and §12 only lists the test. This needs the master list from C5.
2. **Required fields.** BR-017 lists actor, action, target, timestamp, tenant, correlation ID, reason and before/after references. No AC checks that these are present or that a reason is mandatory for privileged actions. Each other requirement tests its own fields.
3. **Tenant isolation of audit data.** §8 says cross-tenant audit access is denied and an owner reads only their tenant's events (scope open, OD-5). No AC.
4. **DSR safeguards.** §6 says an unverified requester receives no data. No AC. Also missing: an access response must not expose other people's personal data.
5. **Legal hold.** AC-114 skips records under legal hold. No AC covers placing, releasing or auditing a legal hold, or who may do it.
6. **Retention safety.** Retention is destructive. §12 lists a dry run, but no AC requires that the job only runs for a class with an approved period, supports a dry run, and never touches the classes in C1 unless the policy says so.
7. **Audit export.** AC-116 audits it. No AC states who may export, that filters are required, or that an export is limited to the exporter's scope. The DSR export of a person's own data is a different flow with no format or security AC.
8. **Retention and backups.** Deleted data can persist in backups. Neither requirement nor runbook states the rule.

I did not write these ACs. Gaps 1 to 5 can be drafted now once C5 is agreed. Gaps 6 to 8 need DR-21 and C1.

## 4. Smaller points
- **What can start now.** AC-110 and AC-111 do not depend on DR-21. They need an `audit_events` table and a runtime role with INSERT and SELECT only, the same pattern as the outbox privilege tests. They are the first testable slice of item 4.
- **OD-5 (tenant-visible scope)** and OD-1 (the named DSR owner) block gap 3 and the DSR flow end to end.
- **Breach notification** is out of scope (security runbook); an incident runbook draft exists. Keep the link in the dependencies section.
- **Telemetry** says never audit payloads containing personal data. Matches §7 ("references, not payloads").

## 4a. Step 1 applied (2026-12-02)
- Wording: C7 (§5 now says the question is to be confirmed), C8 (AC-066 points to AC-115), header marks ADR-005 as Open, BR note in the header (§1).
- Gaps 1, 2, 3, 4, 5: added proposed T1-AC-274 to 278 (coverage, required fields, tenant isolation of audit reads, DSR safeguards, legal hold). AC-274 needs the approved action list from C5.
- Not done: C1 to C6 and C9 (Security, Legal, Architecture), gaps 6, 7, 8, OD-1 to OD-7.

## 5. Recommendation
Do not approve REQ-021 yet.
1. **Now (wording):** fix C7, C8 (point AC-066 to AC-115), the BR note in §1, and note C9 in the header.
2. **Draft ACs now (after agreeing the list in C5):** gaps 1, 2, 3, 4, 5.
3. **Decisions:** C1 (the main one), C2, C3 and C4 (Security and Architecture), C6 (DR-24, DR-16), OD-5.
4. **After DR-21 and Legal:** gaps 6, 7, 8 and OD-1 to OD-3, OD-6, OD-7.
