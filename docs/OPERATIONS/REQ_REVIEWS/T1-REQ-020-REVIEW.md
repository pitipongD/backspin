# Review of T1-REQ-020 AI Agent (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner, Security and Legal approve it and the names are recorded. No requirement text was changed in this review. REQ-020 is P2 and outside the Phase 1 gate. The requirement itself names no model provider, gateway or framework and this review does not choose one. Provider region, prompt retention and no-training terms are privacy and legal questions (DR-15, DR-21, DR-47); this review gives no advice on them.
**Reviewed against:** `T1-REQ-020-AI-AGENT.md`, BR-016, BR-001, BR-017, BR-015, `AUTHORIZATION_MATRIX.md`, `DATA_CLASSIFICATION.md`, `THREAT_MODEL.md` (P-04, P-06, T-34 and the AI note), `TRACEABILITY_MATRIX.md` (§2, §3, §10.1), `DECISION_REGISTER.md` (DR-15, DR-21, DR-47, DR-16), and the reviews of REQ-001, 010, 012, 013, 014, 021 and 022 (each of which asks that an AI tool cannot call publish, approve or correct).
**Method:** read every section and AC and compared them with BR-016, the authorization matrix and the AI points raised in the earlier reviews. I did not read REQ-021 to REQ-024 again; those points are cross-references only.

## 1. Mapping check
The matrix maps ACs 061–063 to BR-016 (AC-121 and AC-134 also cite it). Proposed in §10.1: 214, 215, 217, 218, 219 → BR-016; 216 and 220 → BR-016 and BR-017. Changes to propose:
- **AC-215** (prompt injection) and **AC-220** (C3 excluded): add BR-001 (tenant and permission boundary) and, for AC-220, DATA_CLASSIFICATION as the source.
- **AC-062** (same permission and tenant scope): add BR-001.
- **AC-217** (kill switch): REQ-only for the mechanism; the control is a feature flag owned by REQ-022 and should cite it.
- **AC-219** (rate, cost and step limits): REQ-only; related to REQ-024 rate limiting.
- **AC-061 and AC-063**: add BR-017 (the review task and its decision are audited).
- **Wording against BR-016.** §3 lists "result corrections" among what the assistant cannot do autonomously; BR-016 lists "official result publication". Say both. §9 should also include "AI-generated draw or schedule is a draft until approved" (already there) and "eligibility override" (in §3 but not in §5's list of actions).
The header cites ADR-005 (data region); it is `Open`. No ADR covers the AI gateway or prompt retention.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **Who approves.** §5 says a human with authority approves "in the normal UI" and the standard API runs "under that human's identity". §8 says requester ≠ approver. A player asking the assistant to cancel their own booking has no second person; a venue with one staff member also has none. Whether self-approval of a user's own consequential action is allowed, or what counts as consequential for the user's own data, is not stated. | §5, §8, BR-016 | Product + Security |
| C2 | **Two identities on one action.** The assistant "acts only as the invoking user" (§2) and the executing identity is the approver (§5). The audit record (AC-216) stores "actor" and an approval reference. Which of the two is the actor of the final action, and how the invoking user, the model and the approver are linked, is not stated. | §2, §5, AC-216, REQ-021 | Security |
| C3 | **Low-risk actions.** §5 allows low-risk allow-listed actions (saving a draft, setting a reminder) without approval (OD-1). BR-016 permits them but no rule defines "low risk". Saving a draft of a draw or schedule is a "draft"; but a draft can be visible to others (REQ-012 §8 says players read published draws only). Which drafts are visible, and a reminder that sends a notification (BR-015), are not covered. | §5, OD-1, BR-016 | Product + Security (DR-47) |
| C4 | **Class C3 excluded from context versus user rights.** AC-220 excludes C3 fields from the model input even for the user's own record. The user can see their own payment references and (later) minors' data. The assistant therefore cannot answer or act on them, and the requirement does not say what it replies. A user asking "what was my last refund?" may still receive an answer built from C2 fields; whether that is allowed is not stated. | AC-220, DATA_CLASSIFICATION | Security |
| C5 | **Citations versus redaction.** AC-218 requires citing internal records. Records contain data the response may not repeat (another user's name in a booking list, a venue's private note). How a citation is formed without leaking is not stated. | AC-218, BR-016 | Security + Product |
| C6 | **Injection from user-controlled data the user is entitled to.** AC-215 treats content as untrusted. A venue's description or a review is read by the assistant of another tenant's user. The content could try to make the assistant reveal that user's data through a tool call the user is entitled to make (exfiltration through a link or a drafted message). AC-215 forbids tool calls the user did not request but does not cover a drafted message or a rendered link that carries data out. | §6, AC-215, THREAT_MODEL | Security |
| C7 | **Provider outage versus core flows.** §6 says core flows are unaffected. Several approval flows (REQ-022) and drafts are created by the assistant; whether an approval request already created remains actionable when the feature flag is off is said only for the kill switch (AC-217). | §6, AC-217 | Product |
| C8 | **Kill switch interval and scope.** AC-217 says "the defined interval". No value, owner, or scope (one tool, one tenant, all) is defined. REQ-022 owns feature flags; whether engaging the switch needs two people (platform role rule) is not stated. | AC-217, REQ-022 | Security + Operations |
| C9 | **Cost and rate limits versus a user in the middle of an action.** AC-219 stops a session at the limit. A multi-step consequential flow stopped half-way (draft created, approval not requested) has no recovery rule. | AC-219 | Architecture |
| C10 | **Retention of transcripts.** DATA_CLASSIFICATION says sessions and invocations are C2 or C3 "depending on content". §7 says invocation records hold hashes, not raw payloads, but the conversation text is not covered. Retention, deletion and DSR handling (REQ-021) are open. | §7, DATA_CLASSIFICATION, REQ-021 | Legal + Security |
| C11 | **Disclosure and language.** BR-016 and §3 require disclosure of AI use and uncertainty; OD-4 asks about wording and Thai and English quality. Nothing says how uncertainty is measured or what the assistant must say when it cannot answer; AC-218 says "indicates uncertainty where data is incomplete", which is a testable case only for missing data, not for model error. | §3, AC-218, OD-4 | Product |
| C12 | **Minors and sensitive users.** Features for minors are blocked (ADR-011); an assistant could still converse with an underage account. Not addressed. | ADR-011 | Legal ⚖ + Product |
| C13 | **Event names.** `ai.tool_invoked`, `ai.approval_requested|decided` and `ai.session_limited` are not in REQ-017's catalogue. `ai.approval_requested` implies a notification to the approver but no recipient or channel is defined. | §10 vs REQ-017 §5 | Owners (see REQ-017 C1) |
| C14 | **Decisions cited.** ADR-005 is `Open`. | Header | None (note only) |

## 3. Gaps in acceptance criteria
1. **Tool registry.** §4 says tools are registered with schema, risk class and required permission. No AC says an unregistered or disabled tool cannot be called, or that a tool's required permission cannot be lower than the endpoint it wraps.
2. **Forbidden actions.** §3 lists actions the assistant never does. No AC says each of them (refund, payout, price change, eligibility override, result correction or publication, suspension, destructive operations) has no tool at all, and that a request through conversation is refused. AC-063 covers only the refund and the result correction.
3. **Publish, approve, reschedule.** The REQ-010, 012, 013 and 014 reviews each ask that an AI tool cannot call publish, approve, reschedule or correct. No AC in REQ-020 states it as a rule across modules.
4. **Approval request content.** AC-063 creates a review task. No AC says the task shows what will be done, the target, the user and the model's reasoning, and that a changed target invalidates the approval.
5. **Approval validity.** No AC for expiry of an approval request, a replayed approval, or an approval by a user who lost the role in the meantime.
6. **Requester ≠ approver.** §8 and §12 mention it. No AC (C1).
7. **Idempotency.** No AC says an approved action executes once even if the model repeats the request.
8. **Tenant probing.** §12 lists cross-tenant probing through conversation. AC-062 states parity; no AC for a user who asks about another tenant's data in natural language (a refusal that leaks nothing, including whether the record exists).
9. **Context assembly.** AC-220 covers C3. No AC for the minimum-fields rule (DATA_CLASSIFICATION), for the exclusion of other users' personal data, or for secrets and webhook keys never reaching a prompt.
10. **Logs.** AC-216 requires logging without sensitive payloads. No AC says logs, traces and error reports have the same property, and that a stored transcript follows retention.
11. **Disclosure.** No AC says the user sees that an answer or draft is AI-generated, and drafts carry the label to every place they appear.
12. **Kill switch.** AC-217 has no interval or test condition (C8).
13. **Limits.** AC-219 states stopping. No AC for the user message, for a per-tenant limit, or for the limit counters resetting.
14. **Fallback.** §6 says degrade when the provider is down. No AC says normal flows work with the feature disabled.
15. **Language.** No AC for Thai output quality or the bar in OD-4.
16. **Audit.** Approval decisions, tool enablement and kill-switch changes should be on REQ-021's audited list (REQ-021 C5). No AC requires it.
17. **Red team.** §12 says a red-team review before enabling each new tool. No AC makes it a release gate.

I did not write these ACs. Gaps 1 to 5, 7 to 10, 12, 14, 16 and 17 can be drafted now. Gap 6 waits for C1, gap 11 and 15 for OD-4, and gap 13 for OD-5.

## 4. Smaller points
- **Phase.** REQ-020 is P2. Do not build any AI tool before the authorization matrix has the AI row and the Moderator, Referee and Coach rows it still lacks (AUTHORIZATION_MATRIX §"Not covered yet").
- **Telemetry.** Fine. It already says no raw conversation content. Add that tool-argument values stay out too.
- **Provider.** No model, provider or gateway is named in the requirement; the choice stays with DR-15 and DR-47. Any choice must follow the project rule on external services (ask before adding one).

## 4a. Step 1 applied (2026-12-02)
- Wording: §3 now names official result publication as well as result corrections (BR-016), the header marks ADR-005 Open, and §10 notes that `ai.approval_requested` has no recipient yet.
- Gaps 1, 2, 3, 4, 5, 7, 8, 9, 10, 12, 14, 16, 17: added proposed T1-AC-384 to 396.
- Not done: gap 6 (C1), gaps 11, 13, 15 (OD-4, OD-5) and C1 to C13 decisions.

## 5. Recommendation
Do not approve REQ-020 yet.
1. **Now (wording):** correct the BR links in §1, align §3 and §9 with BR-016 (publication as well as correction, eligibility override), mark ADR-005 as Open, and say that `ai.approval_requested` has no recipient yet.
2. **Decisions:** C1, C2, C3, C8 (DR-47 and Security), C4, C5, C6 (Security), C9 (Architecture), C10 (Legal and Security), C11, C7 (Product), C12 (Legal), C13 (owners).
3. **Draft ACs now:** gaps 1 to 5, 7 to 10, 12, 14, 16 and 17; the rest after the decisions.
