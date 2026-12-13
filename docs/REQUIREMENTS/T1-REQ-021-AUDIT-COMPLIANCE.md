# T1-REQ-021-AUDIT-COMPLIANCE

**Domain:** Audit & Compliance  
**Priority:** P0  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15)  
**Business rules:** BR-017, BR-001 (support access), BR-006, BR-013 (result corrections), BR-016 (these rules are covered by the audit ACs of REQ-001, 007, 014 and 020 and by the coverage list below)  
**Decisions:** ADR-005 (hosting/data region, still Open), ADR-013 (accepted); Thai legal review (PDPA) is a prerequisite and this document is not legal advice

> *Note 2026-12-18: a partial audit store exists on branch `phase1-slice6-audit-events` for the actions built so far, with an unchecked actor (`docs/OPERATIONS/PHASE_1_SLICE_6_HANDOFF.md`); no decision in this document has changed.*

## 1. Purpose
Record who did what to which resource and why for every privileged, financial, access-control and result-changing action; keep that record tamper-resistant; and run privacy rights, consent and retention in a traceable way.

## 2. Actors
Platform operations/support/finance (read audit, process requests); security reviewers; data protection owner (role to be named **[OD-1]**); data subjects (players, staff, organizers); system (writers).

## 3. Scope
**In:** append-only audit events; coverage list; audit search and export; data-subject request (DSR) workflow; consent records; retention schedule by data class and its enforcement; legal hold; log hygiene (no secrets or unnecessary personal data).  
**Out:** SIEM/analytics tooling selection; breach-notification procedure content (security runbook, legal-reviewed); AI prompt logging policy beyond BR-016.

## 4. Preconditions
Data classification and retention schedule exist (Phase 0 artefacts). Audit event schema approved. A named owner for DSR handling.

## 5. Main flows
**Audit write:** a covered action runs in a transaction → audit event inserted in the same transaction → commit. If a covered privileged action cannot write its audit event, the action fails (T1-AC-110).  
**Audit read:** authorized role queries by target, actor, tenant, time, action; reads of audit data are themselves recorded (T1-AC-116 says every read; whether only sensitive categories need it is to be confirmed).  
**DSR:** request received → identity verified → classified (access, correction, deletion, restriction **[OD-2]**) → system locates data across modules → legal basis and retention exceptions evaluated → fulfilled, partly fulfilled with recorded exception, or refused with reason → requester notified → request closed with audit trail (T1-AC-065).  
**Consent:** each consent captured with purpose, text version, timestamp, channel; withdrawal recorded and honoured by downstream modules (REQ-017).  
**Retention:** scheduled job applies the approved period per data class; deletion/anonymisation is logged; legal hold suspends it.

**Minimum audited action classes [PROPOSED]:** role/grant changes, support elevation, venue approval/suspension, price/fee/commission changes, refunds, payouts, settlement adjustments, ledger compensations, published-result corrections, draw changes after publication, user suspension, data exports, DSR handling, feature-flag and system-setting changes, webhook secret rotation, failed cross-tenant access.

## 6. Alternate and failure flows
- Audit store unavailable: covered privileged/financial actions fail closed; non-covered flows continue.
- Erasure requested for data inside audit or financial records: record kept per legal retention, personal fields minimised or pseudonymised per OD-3, exception documented (T1-AC-112).
- DSR identity cannot be verified: request held, requester informed, no data released.
- Duplicate or abusive requests: tracked, policy per legal review.
- Export of audit data: requires permission, filters and requester recorded (also T1-AC-060 pattern).

## 7. Data entities
Existing: `audit_events`.  
**[PROPOSED]** `audit_events` fields: id, occurred_at (UTC), actor (user/service/support-elevation), action, target_type/id, tenant/organization, correlation ID, reason, before/after references (not payloads), source IP class, outcome. Plus `data_subject_requests`, `consent_records`, `retention_policies` (data class, period, basis, action), `legal_holds`. Audit payloads reference records; they do not copy personal data or secrets.  
Integrity: application database role has INSERT/SELECT only on audit tables; protection against privileged tampering at storage/backup level, optionally hash chaining **[OD-4]**.

## 8. Permissions
Audit read: platform security/operations roles; tenant owners may read tenant-scoped events relevant to their organization **[OD-5]**. DSR processing: designated role only. Nobody in the application can update or delete audit rows. Cross-tenant audit access denied.

## 9. Business rules
BR-017 (append-only to application roles; recorded fields; configurable retention by data class and approved policy; export/correction/deletion workflows consistent with law and retention obligations). AGENTS.md: no hard deletion of financial records, published results, audit records or legally retained data.

## 10. API and events
`GET /admin/audit-events` with filters, `POST /admin/audit-exports`, `POST /me/data-requests`, `GET /me/data-requests/{id}`, `GET/PUT /me/consents`, admin DSR queue under `/admin/data-requests/*`.  
Events: `audit.exported`, `dsr.received|completed|refused`, `consent.granted|withdrawn`, `retention.applied`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-064
Given a privileged, financial or result-changing action occurs, when it commits, then an append-only audit event is persisted.

### T1-AC-065
Given a data subject request is received, when processed, then identity, legal basis, retention exceptions and outcome are tracked.

### T1-AC-066
Given logs are emitted, when inspected, then secrets, payment credentials and unnecessary personal data are absent; the test uses canary values (T1-AC-115).

New:

### T1-AC-110
Given a covered privileged action's audit write fails, when the transaction ends, then the action is rolled back and not partially applied.

### T1-AC-111
Given the application database role attempts UPDATE or DELETE on audit events, when executed, then it is denied by database permissions.

### T1-AC-112
Given a deletion request targets data under a retention obligation, when processed, then only non-retained data is erased, retained data is minimised per policy, and the exception and basis are recorded.

### T1-AC-113
Given a consent is granted or withdrawn, when recorded, then purpose, text version, timestamp and channel are stored and downstream notification/marketing decisions honour it.

### T1-AC-114
Given a retention period elapses for a data class, when the retention job runs, then eligible records are deleted or anonymised, records under legal hold are skipped, and the run is logged.

### T1-AC-115
Given synthetic canary values (fake tokens, card-like numbers, personal fields) are passed through representative flows, when logs and error reports are scanned, then none appear.

### T1-AC-116
Given a user reads or exports audit data, when it completes, then the reader, filters and time are themselves audited.

### T1-AC-274
Given the approved list of audited action classes, when each covered operation is exercised, then it emits exactly one audit event, and a test fails if an operation on the list does not. **[PROPOSED]** *Added in the 2026-12-02 review.*

### T1-AC-275
Given an audit event is written, when it is read, then it contains actor, action, target, timestamp, tenant, correlation ID and reason, and a privileged action without a reason is rejected (BR-017). **[PROPOSED]**

### T1-AC-276
Given an organization owner or other tenant user reads audit events, when the query runs, then only events within their tenant and the scope allowed by DR-24 are returned, and another tenant's events are never returned. **[PROPOSED]**

### T1-AC-277
Given a data subject request is received, when the requester's identity is not verified, then no data is released; and an access response never includes another person's personal data. **[PROPOSED]**

### T1-AC-278
Given a legal hold is placed or released, when it commits, then only an authorized role can do it, reason and actor are audited, and the retention job skips held records. **[PROPOSED]**

## 12. Test cases
Audit coverage test per action class (every covered endpoint emits an event); fail-closed behaviour; permission denial on audit mutation; tamper detection if hash chaining is adopted; DSR end-to-end with retention exceptions; consent withdrawal propagation; retention job dry-run and legal-hold skip; log scanning in CI with canaries; tenant-scoped audit visibility.

## 13. Telemetry
Audit write latency and failure count (alert on any), DSR open count and age, consent change rate, retention job outcomes, audit export count. Never audit payloads containing personal data in telemetry.

## 14. Dependencies
All modules emit events here; REQ-001 (identity verification), REQ-017 (consent use), REQ-022 (operators); ADR-005, ADR-013; legal review of PDPA roles, notices, retention and breach handling.

## 15. Open decisions
- OD-1 Data protection owner/DPO role and DSR SLA (legal).
- OD-2 Supported request types and statutory timelines.
- OD-3 Pseudonymisation vs crypto-shredding for personal data inside retained records.
- OD-4 Hash chaining or external immutable storage for audit.
- OD-5 Tenant-visible audit scope.
- OD-6 Retention period per data class (legal; includes tax and financial records, minors' data).
- OD-7 Cross-border transfer constraints for providers (ADR-005).
