# Review of T1-REQ-017 Notifications (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner approves it and the name is recorded. No requirement text was changed in this review. Mandatory versus optional notice categories and consent are legal questions (OD-3); this review does not decide them.
**Reviewed against:** `T1-REQ-017-NOTIFICATIONS.md`, BR-004, BR-015, BR-017, `ADR-0007-JOB-QUEUE-OUTBOX.md`, `ADR-0002-OPEN-DECISIONS.md`, `AUTHORIZATION_MATRIX.md` §9, `TRACEABILITY_MATRIX.md`, `DECISION_REGISTER.md` (DR-18, DR-21), and the event lists in REQ-001, 002, 003, 005, 007 as I read them in earlier reviews.
**Method:** read every section and AC, then compared the event catalogue with the events the other P0 requirements emit. I did not read the requirements outside the P0 set, so the catalogue entries from REQ-009 to REQ-023 are not checked.

## 1. Mapping check
ACs 053–055 and 104–109 map to BR-015. Proposed link changes:
- **AC-053** (booking confirmed): add BR-004. The header lists it and the AC is the only one that uses it.
- **BR-017** is cited in the header ("consent/retention") but no AC covers consent or retention (OD-6 is open). Either remove BR-017 from the header until DR-21 is decided, or add an AC when it is.
- **AC-079** (REQ-001: user notified after credential reset) is already linked to BR-015 in the matrix.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Event names do not match the emitting requirements.** The catalogue uses `payment.refunded`, `staff.invited` and `auth.recovery`. REQ-007 emits `refund.requested\|approved\|completed\|failed` (no `payment.refunded`), REQ-002 emits `staff.assigned\|revoked` (no `staff.invited`), and REQ-001 has no `auth.recovery` event (its events are `user.registered`, `role.granted`, `role.revoked`, `session.family_revoked`, and others). Consumers would subscribe to events nobody emits. | §5 catalogue vs REQ-001 §10, REQ-002 §10, REQ-007 §10 | Requirement editor, after the owners agree the names |
| C2 | **Verification messages versus "unverified contact".** §4 and §6 say a notice to an unverified contact is marked undeliverable with no repeated attempts. A verification or OTP message (in scope, REQ-001) is sent to an identifier that is not yet verified. As written the rule would block it. | §4, §6, §3, AC-109 | Requirement editor (wording: exempt verification messages) |
| C3 | **In-app inbox is both in and open.** §3 lists in-app as a channel and §10 has the inbox endpoints, but OD-5 asks whether the inbox is in launch scope. | §3, §10, OD-5 | Product (DR-18) |
| C4 | **Mandatory categories rely on a legal decision.** AC-105 sends mandatory transactional events regardless of preference and §5 lists "booking confirmation, payment, security, schedule changes". OD-3 says which categories are mandatory is for legal review. The AC is correct only after OD-3. | §5, AC-105, OD-3 | Legal (DR-18, DR-21) |
| C5 | **Webhook path collision.** §10 uses `POST /webhooks/{provider}` for delivery receipts. REQ-007 uses the same path for payment providers. A provider name does not say which kind of webhook it is. | §10 vs REQ-007 §10 | Architecture |
| C6 | **AC-055 is not testable.** "No full payment credentials or unnecessary sensitive data" has no list of what is allowed. `DATA_CLASSIFICATION.md` exists, but the AC does not use it. | AC-055, BR-015 | Requirement editor + Security |
| C7 | **Decisions cited.** ADR-004 is `Open`. Header says channel providers have no ADR, which is accurate. | Header | None (accurate) |

## 3. Gaps in acceptance criteria
1. **Rollback.** §6 says no notification can come from a rolled-back transaction. AC-053 covers the commit case only. A test that a rolled-back transaction produces no outbox row and no notification is missing.
2. **Recipients.** The catalogue says "per-event recipients must be approved". Recipients must be derived server-side from the resource and its tenant, never from the payload. §8 says cross-tenant reads are denied. No AC covers the case of a notice reaching staff of another tenant, which is a data leak.
3. **Undeliverable.** §6 describes the status and no repeated attempts. No AC (after the C2 fix).
4. **Template failure.** §6 says a rendering error blocks the send and never sends a partial message. No AC.
5. **Preference changes.** No AC says a user changes only their own preferences, or that disabling a mandatory category is rejected by the API (AC-105 covers sending only).
6. **Channel isolation.** §6 says other channels are unaffected by a provider outage. AC-054 covers observability only.
7. **Templates.** §8 says templates are versioned and audited. No AC (shared with REQ-022).
8. **Data minimisation in logs and delivery rows.** §7 says delivery rows keep no payloads. AC-109 covers OTP content in logs. Nothing requires that message bodies, recipient addresses and tokens are absent from logs for all notices.
9. **Quiet hours and rate limits (OD-4).** No AC, and no values.
10. **Burst load.** §12 lists a burst after a mass cancellation, but no AC or target exists (DR-52).

I did not write these ACs. Gaps 1, 2, 4, 5, 6, 7, 8 can be drafted now. Gap 3 depends on the C2 wording, gap 9 on DR-18, and gap 10 on DR-52.

## 4. Smaller points
- **Phase 1 impact.** Item 10 builds the outbox and worker with no handlers (`PHASE_1_GATE_STATUS.md`). The notification consumer is the first real handler; gap 1 and gap 2 are the first tests it needs.
- **Non-essential categories.** Which messages are "non-essential" (and whether any is marketing) is not listed. Marketing is out of scope and needs consent (REQ-021).
- **Support role.** The matrix lets support view delivery status read-only; §8 does not list it. Add it or remove it from the matrix.
- **Retention (OD-6, DR-21).** No default is proposed; until it is decided, retain no more than the delivery row.

## 4a. Step 1 applied (2026-12-02)
- Wording: C2 (verification and OTP messages are exempt from the unverified-contact rule), C6 (AC-055 uses `DATA_CLASSIFICATION.md`), BR-017 removed from the header until DR-21, a name check note on the event catalogue (C1) and a note on the `/webhooks` path (C5).
- Gaps 1, 2, 4, 5, 6, 7, 8: added proposed T1-AC-267 to 273 (rollback, recipients, template failure, preferences, channel isolation, template versions, log content).
- Not done: C1 (owners agree names), C3 (DR-18), C4 (Legal), C5 (Architecture), gaps 3, 9, 10 and OD-1 to OD-6.

## 5. Recommendation
Do not approve REQ-017 yet.
1. **Now (wording):** fix C2, C6, the BR links in §1, and add the `/webhooks` namespace note once C5 is decided.
2. **Draft ACs now:** gaps 1, 2, 4, 5, 6, 7, 8.
3. **Decisions:** C1 (owners of REQ-001, 002, 007 agree event names), C3 (DR-18), C4 (Legal), C5 (Architecture).
4. **After DR-18, DR-21, DR-52:** gaps 3, 9, 10, and OD-1 to OD-6.
