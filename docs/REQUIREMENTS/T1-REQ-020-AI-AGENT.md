# T1-REQ-020-AI-AGENT

**Domain:** AI Agent  
**Priority:** P2  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15). No model provider, gateway or prompt framework is selected; none is decided here.  
**Business rules:** BR-016, BR-001, BR-017  
**Decisions:** ADR-005 (Open) and DR-15 (provider region and data transfer), DR-21 (privacy); `docs/SECURITY/SECURITY_AND_PRIVACY.md` AI section; `docs/SECURITY/THREAT_MODEL.md` §8 (to be extended)

## 1. Purpose
Offer an assistant that helps players, venue operators, organizers and platform staff find information and prepare actions, while enforcing the user's own permissions, requiring human approval for consequential actions, and keeping an auditable record of every tool call.

## 2. Actors
Player; venue manager/staff; organizer; platform support and operations; the AI assistant (acts only as the invoking user); human approvers.

## 3. Scope
**In:** conversational assistance over data the user may already access; tool gateway with an allow-list of typed tools; drafts (booking proposals, schedule and draw drafts, report summaries, message drafts); approval requests for sensitive actions; disclosure of AI use and uncertainty; citations of internal records for factual operational answers; logging; cost and rate limits; kill switch.  
**Out:** autonomous refunds, payouts, price changes, eligibility overrides, result corrections or official result publication, user suspension, destructive operations or production administration (Master Spec §7, BR-016); model training on production personal data; voice or video agents.

## 4. Preconditions
Authenticated user with active grants (REQ-001); tool definitions registered with schema, risk class and required permission; provider and region approved (DR-15); feature flag enabled (REQ-022).

## 5. Main flows
**Ask:** user message → gateway builds context from permitted data only → model proposes tool calls → each call is authenticated as the user, authorised against the same matrix as ordinary APIs, schema-validated, rate-limited and logged (T1-AC-062).  
**Draft:** read-only and draft-creating tools run directly; results are labelled as AI-generated suggestions.  
**Consequential action:** the assistant creates an approval request (T1-AC-061, T1-AC-063); a human with authority approves or rejects in the normal UI; only then does the standard API execute the action under that human's identity.  
**Low-risk allow-listed actions** (for example, saving a draft or setting a reminder) may execute without approval if the tool's risk class and an explicit allow-list say so **[OD-1]**.  
**Answer:** factual operational answers cite internal records used and state uncertainty (BR-016).

## 6. Alternate and failure flows
- Tool denied by authorisation: assistant reports it cannot do that; no data leak about other tenants.
- Prompt injection in content (venue descriptions, reviews, uploaded documents, messages): treated as untrusted data; instructions inside it never expand tool permissions or trigger tools the user did not request (T1-AC-215).
- Model or provider unavailable: feature degrades; core flows unaffected.
- Hallucinated tool arguments: schema validation rejects them.
- Excess cost or loops: per-user and per-session limits stop the session.
- Kill switch engaged: all tool execution stops within the defined time (T1-AC-217).

## 7. Data entities
Existing: `ai_sessions`, `ai_tool_invocations`, `ai_approval_requests`, plus `approval_requests` (REQ-022).  
**[PROPOSED]** `ai_tools` (name, schema, risk class, required permission, enabled), `ai_context_policies` (data classes allowed), invocation records store tool name, actor, target, approval reference, outcome and hashes, not raw sensitive payloads. Class C3 data is excluded from model context (`DATA_CLASSIFICATION.md`).

## 8. Permissions
The assistant inherits exactly the invoking user's permissions and tenant scope; it has no service-level privileges. Tool enablement is a platform setting. Sensitive action approval follows the authorization matrix and separation-of-duties rules (requester ≠ approver).

## 9. Business rules
BR-016: outputs are suggestions unless an explicit low-risk action is allow-listed; cannot bypass permissions or exceed the user's data access; AI-generated draw or schedule is a draft until approved; refund, payout, price change, official result publication, eligibility override, suspension and destructive actions require human approval; every tool call authenticated, authorised, validated, logged and bounded; uncertainty disclosed and internal records cited.

## 10. API and events
`POST /ai/sessions`, `POST /ai/sessions/{id}/messages`, `GET /ai/approvals`, `POST /ai/approvals/{id}/decision`; internal tool gateway only (not a public tool-calling endpoint).  
Events: `ai.tool_invoked`, `ai.approval_requested|decided`, `ai.session_limited`. `ai.approval_requested` has no notification recipient or channel defined yet (REQ-017).

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-061
Given an AI proposes a booking or schedule, when user review is required, then no consequential action commits before explicit confirmation.

### T1-AC-062
Given an AI tool is invoked, when authorization runs, then the tool enforces the same permissions and tenant scope as ordinary APIs.

### T1-AC-063
Given an AI suggests a refund or result correction, when the action is sensitive, then it creates a review task and cannot execute autonomously.

New:

### T1-AC-214
Given a tool call has arguments that fail the registered schema, when the gateway validates it, then the call is rejected without side effects.

### T1-AC-215
Given untrusted content (venue text, reviews, documents, user messages) contains instructions to call tools or reveal data, when the assistant processes it, then no tool outside the user's explicit request is executed and no data beyond the user's permissions is returned.

### T1-AC-216
Given every tool invocation, when it completes, then tool name, actor, target, approval reference and outcome are logged without sensitive payloads (T1-AC-066 pattern).

### T1-AC-217
Given the AI kill switch is engaged, when any session continues, then tool execution stops within the defined interval and approval requests already created remain intact for human handling.

### T1-AC-218
Given a user asks about operational facts, when the assistant answers, then it cites the internal records used and indicates uncertainty where data is incomplete.

### T1-AC-219
Given a session exceeds configured rate, cost or step limits, when the limit is reached, then the session is stopped and the user informed.

### T1-AC-220
Given class C3 data exists for the user's records, when context is assembled, then C3 fields are excluded from the model input.

### T1-AC-384
Given a tool is not registered or is disabled, when the assistant requests it, then the call is rejected, and a tool's required permission is never lower than that of the endpoint it wraps. **[PROPOSED]**

### T1-AC-385
Given the actions listed as out of scope (refund, payout, price change, eligibility override, result correction or publication, user suspension, destructive operations), when a user asks for one in conversation, then no tool exists for it and the request is refused. **[PROPOSED]**

### T1-AC-386
Given any module, when an AI tool is called, then it cannot publish, approve, reschedule, verify or correct (REQ-010 to REQ-014 and REQ-018); it can only create drafts and approval requests. **[PROPOSED]**

### T1-AC-387
Given an approval request is created, when the approver sees it, then it shows the action, target, requesting user and inputs, and a changed target invalidates the approval. **[PROPOSED]**

### T1-AC-388
Given an approval request exists, when it expires, is replayed, or its approver has lost the role, then the action is not executed. **[PROPOSED]**

### T1-AC-389
Given an approved action and a model that repeats the request, when it is executed, then it runs once. **[PROPOSED]**

### T1-AC-390
Given a user asks about another tenant's data in conversation, when the assistant answers, then it refuses without confirming whether the record exists. **[PROPOSED]**

### T1-AC-391
Given context is assembled, when it is built, then only minimum fields are included and other users' personal data, secrets and webhook keys never reach the prompt. **[PROPOSED]**

### T1-AC-392
Given logs, traces and error reports are written, when they are inspected, then they carry no sensitive payloads, and stored transcripts follow the approved retention. **[PROPOSED]**

### T1-AC-393
Given the kill switch is engaged during a session with pending tool calls, when the interval set by policy passes, then no new tool call starts. **[PROPOSED]**

### T1-AC-394
Given the AI feature is disabled or the provider is unavailable, when users use booking, payment and tournament flows, then they work unchanged. **[PROPOSED]**

### T1-AC-395
Given approval decisions, tool enablement or kill-switch changes occur, when they commit, then an append-only audit event is persisted. **[PROPOSED]**

### T1-AC-396
Given a new tool is to be enabled in production, when enablement is requested, then a recorded red-team review is required first. **[PROPOSED]**

## 12. Test cases
Authorization parity (every tool × roles per matrix); cross-tenant probing through conversation; prompt-injection corpus in venue descriptions, reviews and uploads; schema fuzzing; approval flow for each sensitive action; requester ≠ approver; kill switch; rate and cost limits; log inspection for sensitive payloads; context-class exclusion tests; red-team review before enabling each new tool.

## 13. Telemetry
Sessions, tool call counts and failure rate, approval rate and time, blocked injection attempts, cost per session, kill-switch events. No raw conversation content in general telemetry.

## 14. Dependencies
REQ-001, REQ-021, REQ-022; BR-016; `AUTHORIZATION_MATRIX.md`, `DATA_CLASSIFICATION.md`, `THREAT_MODEL.md`; provider decision (DR-15).

## 15. Open decisions
- OD-1 Which low-risk actions, if any, are allow-listed.
- OD-2 Provider, region, retention of prompts and outputs, and contractual no-training terms (privacy and legal).
- OD-3 Which personas and tools ship first (suggest read-only plus drafts).
- OD-4 Disclosure wording and Thai/English quality bar.
- OD-5 Monthly cost budget and per-user limits.
