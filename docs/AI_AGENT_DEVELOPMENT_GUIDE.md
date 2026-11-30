# AI Agent Development Guide — Claude Code + Codex

## 1. Objective
Use AI agents as supervised engineering collaborators across analysis, design, implementation, testing, review and documentation. Human product owner remains the authority for product decisions; human approvers remain accountable for production and financial actions.

## 2. Shared context
- `AGENTS.md` is the shared coding-agent contract.
- `CLAUDE.md` is Claude Code entry point.
- Codex must read `AGENTS.md` and relevant docs at task start.
- Requirements and ADRs are source of truth; chat history is not a substitute for committed project decisions. A decision given in chat is recorded in a change record with a named approver (`docs/OPERATIONS/CHANGE_RECORDS/`) and in the affected ADR, rule or requirement.

## 3. Agent roles
| Agent | Responsibility | Must not |
|---|---|---|
| Product/BA | Clarify actors, flows, acceptance criteria | Invent approved policy |
| Architect | Boundaries, ADRs, data/API design | Change stack unilaterally |
| UX/UI | Journeys, prototypes, accessibility | Ignore approved rules |
| Frontend | React implementation | Trust client authorization/price |
| Backend | Go/Fiber domain/API | Bypass domain services |
| Database | Schema, migrations, constraints | Run destructive migration without approval |
| Tournament Specialist | Draw/schedule/scoring logic | Assume one universal format |
| QA | Test plans, automation, regression | Mark untested behavior passed |
| Security | Threat model and review | Claim legal certification |
| DevOps | CI/CD, monitoring, recovery | Deploy production without approval |
| Reviewer | Independent diff and test review | Rewrite scope without authorization |

## 4. Recommended task workflow
1. **Intake:** identify requirement IDs, expected user value and scope.
2. **Context:** read requirement, business rules, architecture, API and relevant ADR.
3. **Gap analysis:** list ambiguity and decisions; stop if material.
4. **Plan:** modules/files, migration, API changes, risks, tests and rollback.
5. **Approval:** human approves scope and high-risk actions.
6. **Implementation:** small vertical slice; no unrelated refactor.
7. **Verification:** format, lint, typecheck, unit, integration, E2E, security and contract tests.
8. **Independent review:** second agent reviews diff and test evidence.
9. **Documentation:** update OpenAPI, requirement status, ADR, changelog and runbook.
10. **Handoff:** actual commands/results, residual risks and next task.

## 5. Claude Code operating prompt
```text
Read AGENTS.md and CLAUDE.md, then inspect the relevant requirement, business rules,
architecture and ADRs. Do not code yet. Return: requirement IDs, current implementation
state, ambiguities, proposed plan, affected files, migrations/API changes, security risks,
test plan and approval points. Wait for approval.
```

## 6. Codex operating prompt
```text
Read AGENTS.md and all referenced project documents relevant to this task. Act as an
independent implementation or review agent. Do not override approved requirements.
For implementation, provide a plan before editing. For review, inspect the actual diff,
trace each change to acceptance criteria, run relevant tests where possible, and report
findings by severity with file/line references. Never claim tests were run unless they were.
```

## 7. Claude/Codex collaboration patterns
### Pattern A — Claude implements, Codex reviews
Claude implements approved task → Codex independently reviews diff and acceptance criteria → Claude fixes findings → QA evidence → human merge approval.

### Pattern B — Codex implements, Claude reviews
Codex implements approved task → Claude checks requirements, architecture and tests → Codex resolves findings → human merge approval.

Do not let both agents edit the same files concurrently. Use separate branches/worktrees for parallel work. One agent owns a change set at a time.

## 8. Agent permissions
- Read code/docs: allowed.
- Draft plan, tests, documentation and code: allowed within approved scope.
- Local test database and synthetic fixtures: allowed.
- Production data access: prohibited unless explicitly authorized through secure process.
- Refund/payout, live price changes, official result publication, account suspension, destructive migration and production deployment: human approval required.
- Secrets must be provided through approved secret manager, never pasted into prompts or source.

## 9. Skills and reusable instructions
Create skills only for repeatable workflows. Suggested skills:
- requirement-analysis
- tennis-business-rules
- tournament-engine
- booking-concurrency
- payment-webhook-reconciliation
- react-accessibility
- go-fiber-domain-development
- postgres-migrations
- security-review
- test-automation
- production-readiness

Each skill should state trigger, required context, steps, constraints, outputs and verification. Avoid duplicating or contradicting AGENTS.md.

## 10. Memory and learning from incidents
Store reusable engineering lessons in `docs/OPERATIONS/INCIDENTS/` and update tests/runbooks. Do not train an agent on raw production personal data. An incident record contains impact, timeline, root cause, contributing factors, fix, prevention, tests and owner.

## 11. Review checklist
- Requirement and acceptance criteria linked.
- No unapproved scope or dependency.
- Authorization and tenant isolation tested.
- Concurrency/idempotency tested where applicable.
- Migrations reversible or documented with recovery plan.
- API contract and clients synchronized.
- Logs contain correlation IDs but no secrets/PII leakage.
- Observability and alerts added.
- Tests actually run; output captured.
- Human approval recorded for high-risk changes.
