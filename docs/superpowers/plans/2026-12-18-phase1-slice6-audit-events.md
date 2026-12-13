# Phase 1 Slice 6 (Troops): Audit Events for Privileged and Financial Actions — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Every privileged and financial action built in slices 1 to 5 writes exactly one append-only audit event in the same transaction, and fails (rolls back) if that event cannot be written.

**Architecture:** Migration 0015 adds `audit_events` (insert and select only for the runtime role, tenant isolated by RLS, immutable by trigger). `internal/audit` offers `Record(ctx, tx, Event)`, a correlation ID carried in the context, and a tenant-scoped `List` whose own read is audited. The services built so far call `audit.Record` as their last step inside their own transaction. A coverage test walks a single list of covered actions, exercises each one and asserts exactly one event. No HTTP, no identity, no export, no hash chaining.

**Tech Stack:** Go 1.27.4, pgx v5.13.0, PostgreSQL 18. **No new dependencies.**

**Spec:** `docs/REQUIREMENTS/T1-REQ-021-AUDIT-COMPLIANCE.md` (sections 5, 7, 11: T1-AC-064, 110, 111, 116, 274, 275, 276), `docs/BUSINESS_RULES.md` (BR-017, BR-004 overrides), `docs/SECURITY/DATA_CLASSIFICATION.md` (audit events: references only, append-only), `docs/SECURITY/THREAT_MODEL.md` (T-15, T-21, T-30, T-37), `docs/OPERATIONS/PHASE_1_SLICE_5_HANDOFF.md` (what slices 3 to 5 left open).

## Global Constraints

- Waiver: a sixth extension record (Task 1). Nothing may depend on DR-04, DR-24 or OD-4/OD-5 being decided; REQ-021's own status is Draft and its action list is `[PROPOSED]`, so the covered-action list built here is a proposal.
- Forward-only migration 0015; local synthetic data only; `.env` never printed or committed; no new dependencies, no toolchain change.
- Audit payloads hold references and small non-personal facts only (ids, status, amounts in minor units, versions), never names, contact data, slip files, bank references or secrets (T1-AC-066, DATA_CLASSIFICATION). A transfer reference is NOT copied into the event.
- The actor is the unchecked identifier the services already take (DR-04): the event records it but proves nothing about who the person was. Say so in the handoff.
- A covered action whose audit write fails must fail as a whole (T1-AC-110): `Record` returns the error and every caller returns it; no caller may ignore it.
- A reason is required by `Record` (T1-AC-275). Where an action already takes a human reason, that reason is stored. Where it has none (approve refund, complete refund, verify slip, check-in, complete), the service passes a fixed description of the action and the handoff says that these events carry no human reason. Changing those signatures to take a reason is a follow-up decision, not part of this slice.
- Idempotent repeats (a repeated cancel, complete, approve that changes nothing) write no second event.
- Not covered here and said so: failed attempts and cross-tenant probes (a rolled-back transaction loses its own audit row), venue/court/price-rule/policy administration other than policy and price-rule publication, role and grant changes, support elevation, exports, data-subject requests, consents, retention, legal holds, hash chaining or external storage (OD-4), tenant-visible scope rules (OD-5/DR-24), platform-wide read.
- Tests proving an AC carry `// @T1-AC-nnn`. Results reported only from real runs of `scripts/check.sh`. Commit only when the user asks.

## Review Focus

- A covered action run twice (retry, ten parallel calls) leaves exactly one event, not none and not two.
- A forced audit-write failure rolls back the action completely (booking status, refund row, ledger posting, occupancy), for at least a cancellation with refund, a refund completion and a reschedule.
- The runtime role cannot UPDATE or DELETE audit rows, and cannot read or insert another tenant's rows; the owner connection used by test cleanup is the only deleter.
- Events never contain the transfer reference, slip hash, slip reference or any free text beyond the reason.
- Reading audit events through `List` writes one `audit.read` event per call with the filters recorded, and does not recurse.
- An event written without a correlation ID in the context still carries one (generated), and the same ID is shared by all events of one request.
- Late-receipt and amount-mismatch exceptions created during slip verification are audited as part of the verification event, not silently dropped.

## Task 1: Change record and audit draft (docs)

**Files:**
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-18-phase-1-slice-6-waiver-extension.md`, `docs/OPERATIONS/AUDIT-COVERAGE-DRAFT.md`
- Modify: `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` (pointer "Extension 7")

- [ ] **Step 1:** Write the change record from `TEMPLATE.md`: scope is the audit store and the audit of the slice 1 to 5 services; approver name and end date **to be entered**; state what is not covered (see Global Constraints) and that DR-04, DR-24, OD-4 and OD-5 stay open; rollback is reverting the slice branch and rebuilding the local database.
- [ ] **Step 2:** Write the draft: the covered-action table (action name, service function, who is recorded, what the event stores, which reason is used), the event fields, what is deliberately not stored, and the open decisions. Every classification **[PROPOSED]**.
- [ ] **Step 3: Verify:** `bash scripts/check-traceability` prints `traceability check passed`.

## Task 2: Audit store and package (migration 0015)

**Files:**
- Create: `backend/migrations/0015_audit_events.sql`, `backend/internal/audit/audit.go`, `backend/internal/audit/audit_test.go`, `backend/internal/audit/integration_test.go`, `backend/tests/sql/rls_audit_events_test.sql`
- Modify: `backend/internal/platform/testdb/testdb.go` (cleanup list)

**Interfaces:**
- Produces (SQL): `audit_events(id uuid pk, organization_id uuid NOT NULL FK organizations, occurred_at timestamptz NOT NULL, actor_type text CHECK in ('user','system'), actor_id uuid NULL (required when actor_type = 'user'), action text NOT NULL (non-blank), target_type text NOT NULL, target_id uuid NOT NULL, reason text NOT NULL (non-blank), correlation_id text NOT NULL (non-blank), detail jsonb NOT NULL DEFAULT '{}' CHECK object)`; RLS select and insert for `backspin_app` (select for `backspin_worker`), `GRANT SELECT, INSERT` only; a `BEFORE UPDATE OR DELETE` trigger raising for every role including the owner.
- Produces (Go): `type Event struct{ OrganizationID, ActorID, Action, TargetType, TargetID, Reason string; System bool; At time.Time; Detail map[string]any }`; `func Record(ctx, tx pgx.Tx, e Event) error` (`ErrInvalidEvent` for blank action, target, reason, a non-UUID id, or a user event without an actor; correlation ID taken from the context or generated); `func WithCorrelation(ctx context.Context, id string) context.Context`; `func CorrelationFrom(ctx) string`; `type Filter struct{ TargetType, TargetID, Action, ActorID string; From, To time.Time; Limit int }`; `type Record struct{...}` as read model; `func List(ctx, tx pgx.Tx, readerID string, f Filter, now time.Time) ([]Record, error)` which writes one `audit.read` event (target type `audit_events`, detail = the filters, never the result) before returning.

- [ ] **Step 1: Write failing tests:** Go unit (validation table for `Event`; a generated correlation ID is non-empty and stable per context); SQL (insert accepted; owner UPDATE and DELETE refused by the trigger; runtime role has no UPDATE or DELETE privilege; tenant isolation of select and insert; non-object detail refused; user event without actor refused); integration (`Record` then `List` round trip under the right tenant, not visible to another tenant; `List` writes exactly one `audit.read` event and the second call sees the first call's read event but writes only its own; limit bounds). Run; Expected: FAIL.
- [ ] **Step 2:** Write migration 0015 and apply it; run SQL tests; Expected: PASS.
- [ ] **Step 3:** Implement `internal/audit`; run `go test ./internal/audit/`; Expected: PASS.

## Task 3: Wire the services (one event per covered action)

**Files:**
- Modify: `backend/internal/payment/payment.go` (`VerifySlip`, `RejectSlip`), `backend/internal/payment/refund.go` (`CancelBooking`, `RefundForException`, `ApproveRefund`, `RejectRefund`, `CompleteRefund`), `backend/internal/booking/reschedule.go`, `backend/internal/booking/lifecycle.go`, `backend/internal/cancellation/cancellation.go` (`Publish`), `backend/internal/pricing/pricing.go` (`Publish`)
- Create: `backend/internal/audit/actions.go` (the action name constants and the covered list), `backend/internal/payment/audit_integration_test.go`

**Interfaces:**
- Consumes: `audit.Record`, `audit.Event`.
- Produces: `audit.Covered []audit.Action` where `Action{Name, TargetType string}`; the names are `slip.verify`, `slip.reject`, `booking.cancel`, `refund.request`, `refund.approve`, `refund.reject`, `refund.complete`, `booking.reschedule`, `booking.check_in`, `booking.complete`, `booking.no_show`, `policy.publish`, `price_rule.publish`.
- Behaviour: each service writes its event after its own state change, in the same transaction, only when it changed something. `slip.verify` is written for every outcome that changed state (confirmed, late_receipt, amount_mismatch) with the outcome in `detail`; an `already_verified` repeat writes nothing. `booking.cancel` is written for held, awaiting_payment and confirmed cancellations (detail: previous status, refund amount and id when any, initiator); a repeated cancel writes nothing. `refund.complete` detail holds the refund id and amount, not the transfer reference. `policy.publish` and `price_rule.publish` store version numbers. Actors: the id each function already receives; `system = true` only where no actor exists (none in this slice).

- [ ] **Step 1: Write failing tests:** per action, one test that runs the real flow and asserts one event with the right action, target, actor, tenant and a non-blank reason; `TestAudit_T1_AC_274_EveryCoveredActionEmitsExactlyOne` walking `audit.Covered` against a map of exercising functions (the test fails if a name in `Covered` has no exerciser, and if an exerciser leaves a count other than one); repeat and ten-parallel variants for cancel, approve and complete asserting still one; `TestAudit_T1_AC_110_FailedWriteRollsBackAction` for cancellation with refund, refund completion and reschedule (owner adds `CHECK (false) NOT VALID` on `audit_events`, the action fails, booking status, refund rows, ledger transactions and occupancy are unchanged, the constraint is dropped in `t.Cleanup`); `TestAudit_NoSensitiveValuesInDetail` (transfer reference, slip reference and slip hash strings absent from every stored event of a full flow). Run; Expected: FAIL.
- [ ] **Step 2:** Add the `audit.Record` calls and the action constants; run the new tests; Expected: PASS.
- [ ] **Step 3: Negative control:** temporarily remove the `audit.Record` call from `CompleteRefund` and confirm the coverage test fails; separately make a caller ignore the returned error and confirm the fail-closed test fails; restore from backup copies; Expected: both fail then pass.
- [ ] **Step 4:** `bash scripts/check.sh`; Expected: exit 0.

## Task 4: End-to-end scenario, documentation and handoff

**Files:**
- Create: `backend/internal/payment/e2e_audit_test.go`, `docs/OPERATIONS/PHASE_1_SLICE_6_HANDOFF.md`
- Modify: `PHASE_1_BACKLOG.md` (exit criterion "Audit entries exist for privileged and financial actions": state exactly what is met and not), `PHASE_1_GATE_STATUS.md`, `docs/QA/TRACEABILITY_MATRIX.md`, `CHANGELOG.md`, `docs/OPERATIONS/PHASE_1_SLICE_5_HANDOFF.md` and earlier handoffs (one line each: "audit events added in slice 6" under Not built), `T1-REQ-021-AUDIT-COMPLIANCE.md` (a one-line note that a partial store exists without changing any decision)

- [ ] **Step 1:** `TestE2E_TroopsAuditTrail`: book, pay by slip, verify, reschedule, cancel, request and approve (by another person) and complete the refund; read the trail with `List`; assert the ordered actions, one correlation ID per request when set, no duplicates, and that the trail answers "who approved this refund and when" for the refund id. Run; Expected: PASS.
- [ ] **Step 2:** Write the handoff note in the format of `PHASE_1_SLICE_5_HANDOFF.md`; update the other documents using only results from actual runs.
- [ ] **Step 3:** Final `bash scripts/check.sh`; Expected: exit 0; report the test counts truthfully.
