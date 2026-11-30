# Claude Code entry point

Read `@AGENTS.md` first. Then read the relevant files in `docs/` before changing code.

## Project identity
TENNIS ONE is a Thailand-first, multi-vendor tennis court marketplace with player, venue-owner, organizer, official/staff and platform-admin experiences. It includes booking, payment, community, coaching and a configurable tournament engine.

## Claude-specific operating procedure
- Begin each task by summarizing the relevant requirement IDs and acceptance criteria.
- Use plan mode for multi-file, database, API, payment, security and tournament changes.
- Delegate only independent, bounded research/review tasks; do not allow parallel agents to edit the same files or migration set.
- Treat Codex as an independent reviewer, not as an authority to override approved requirements.
- Never claim tests passed unless commands were run and outputs inspected.
- Keep changes focused. Do not scaffold unrelated modules.
- Ask before installing dependencies, changing toolchain versions, changing architecture, or introducing a new external service.
- Before finishing, update docs and provide a handoff note suitable for Codex review.

## Initial instruction
Do not implement the product immediately. First perform a documentation and repository readiness audit. Identify missing decisions, contradictions and the recommended Phase 0/Phase 1 backlog. Wait for approval before implementation.
