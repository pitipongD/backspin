# AI Agent Quickstart — Claude Code and Codex

## 1. Prepare the repository
1. Download and extract `TENNIS-ONE-Enterprise-Documentation-v1.0.zip`.
2. Open the extracted `TENNIS-ONE` folder as the project/repository root.
3. Initialize Git and commit the approved documentation baseline.
4. Create a feature branch for Phase 0 work.
5. Copy `.env.example` to `.env` only for local development and replace placeholders. Never commit `.env`.

## 2. Claude Code
From the repository root:
```bash
claude
```
First prompt:
```text
Read CLAUDE.md and AGENTS.md. Do not implement product features yet.
Audit the documentation repository. Check requirement coverage, conflicting
rules, missing decisions, architecture risks and whether Phase 0 exit criteria
are testable. Produce a prioritized readiness report and proposed backlog.
Do not edit files until I approve the plan.
```

## 3. Codex
Open the same repository root in Codex. Ensure the workspace/project root is `TENNIS-ONE`.
First prompt:
```text
Read AGENTS.md and docs/AI_AGENT_DEVELOPMENT_GUIDE.md. Do not implement product
features yet. Independently audit the documentation baseline and report:
(a) contradictions, (b) missing acceptance criteria, (c) security and data
integrity risks, (d) unresolved ADRs, (e) Phase 0 readiness. Cite file paths
and sections. Do not modify files until approved.
```

## 4. Recommended collaboration
- Claude Code: primary documentation/product implementation owner, or primary coding agent.
- Codex: independent reviewer and/or alternate implementation agent.
- Only one agent edits a given feature branch/change set at a time.
- Use separate branches/worktrees for parallel independent work.
- Merge only after acceptance criteria, automated tests and human review pass.

## 5. First implementation milestone
Do not start with every feature. Start with Phase 0 and then Foundation vertical slice:
- repository/toolchain/CI
- identity and scoped authorization
- organization/venue/court setup
- court hours and price rules
- availability and atomic booking hold
- mock payment adapter and webhook simulation
- audit/outbox/notification foundation

Real payment integration must wait until provider and merchant/settlement decisions are approved.

## 6. Toolchain decisions
Pin supported versions after checking official compatibility:
- Node.js LTS and package manager
- Go stable version compatible with selected Fiber release
- PostgreSQL supported major version
- Redis supported version
- Docker/Compose
- GitLab CI runners

Do not install arbitrary latest versions or change project stack without an ADR.
