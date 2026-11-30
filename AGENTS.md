# TENNIS ONE — Instructions for all coding agents

## Authority and precedence
1. Accepted decisions in `docs/ADR/` (status `Accepted`; IDs per `docs/ADR/ADR-0002-OPEN-DECISIONS.md`) and approved change records (`docs/OPERATIONS/CHANGE_RECORDS/`).
2. `docs/BUSINESS_RULES.md`.
3. Approved requirement documents under `docs/REQUIREMENTS/` (status `Approved`; `Draft` requirements are context, not authority).
4. `docs/SECURITY/`, then `docs/ARCHITECTURE/` and `docs/API/`.
5. `docs/ENTERPRISE_MASTER_SPECIFICATION.md` (scope and product intent) and `docs/UX_UI/`.
6. `docs/QA/` and `docs/OPERATIONS/`.
7. This file and `docs/AI_AGENT_DEVELOPMENT_GUIDE.md`.
8. Existing code, only where it does not conflict with the above.

Document status vocabulary: `Draft` → `In review` → `Approved` → `Superseded`. ADRs use `Open` / `In review` / `Accepted` / `Superseded`. Unmarked documents are treated as `Draft`. An `Open` ADR is not a decision: do not implement as if it were decided.

If sources conflict, STOP, report the conflict with file/section references, and request a human decision. Never silently choose.

## Mandatory workflow
1. Inspect repository and read relevant docs before editing.
2. Identify requirement IDs and acceptance criteria for the task.
3. Produce a concise implementation plan, impacted modules, migrations, API changes, risks and tests.
4. Wait for approval for scope changes, destructive migrations, financial flows, access-control changes, production operations or any action marked human approval.
5. Implement the smallest coherent change.
6. Run formatting, lint, type checks, unit, integration and relevant E2E tests.
7. Update OpenAPI, migrations, docs, changelog and tests together.
8. Report files changed, commands run, results, known limitations and follow-up risks.

## Non-negotiable engineering rules
- Do not invent product requirements, legal conclusions, payment capabilities or tournament rules.
- Do not expose secrets, tokens, personal data or production data in logs, prompts, fixtures or commits.
- Do not trust client-supplied price, role, tenant, payment status, score outcome or eligibility.
- Enforce authorization server-side for every protected operation and every tenant-owned resource.
- Use database transactions and concurrency-safe constraints for booking, payment ledger, registration capacity and draw publication.
- External payment callbacks must be signature-verified, idempotent and replay-safe.
- Use UTC in persistence; convert using the venue/event timezone for presentation and scheduling.
- Money uses integer minor units (satang) plus ISO currency; never floating-point arithmetic.
- Do not hard-delete financial records, published match results, audit records or legally retained data.
- Use migrations; never mutate production schema manually.
- No hidden fallback that weakens security or business validation.
- AI may draft and recommend. Financial refunds, payout changes, official result publication, destructive operations and production deployment require explicit human approval.

## Code conventions
- Frontend: strict TypeScript; feature-oriented modules; accessible components; API client generated or validated against OpenAPI.
- Backend: Go idioms, context propagation, explicit interfaces at boundaries, domain services independent of Fiber handlers, structured errors.
- PostgreSQL is the source of truth. Redis is cache/ephemeral coordination, not the only record of a booking or payment.
- Prefer modular monolith boundaries. Cross-module writes go through application services/domain events, not ad hoc table mutation.
- Add tests for every bug fix and every business invariant.
- Use feature flags for risky rollouts.

## Required response format for coding tasks
- Requirement IDs
- Plan and assumptions
- Files/modules affected
- Security and data implications
- Tests to run
- Implementation summary
- Test results (actual, not claimed)
- Open questions/blockers

## Stop conditions
Stop and ask for a human decision if:
- Requirement is ambiguous or contradictory.
- Scope expands beyond approved requirement.
- A payment provider contract or credentials are missing.
- A change affects money, eligibility, tournament draw/results, tenant isolation or personal-data retention.
- Migration may lose data or require downtime.
- Tests cannot verify a critical invariant.
