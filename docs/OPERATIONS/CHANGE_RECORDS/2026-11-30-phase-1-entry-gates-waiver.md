# Change record: Waive Phase 1 entry gates for items 1 and 2

- **Date:** 2026-11-30
- **Decision or change ID:** `docs/OPERATIONS/PHASE_1_BACKLOG.md` entry gates; DR-03 / ADR-015; DR-04
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner answers in chat on 2026-11-30: chose to skip the entry gates and start items 1–2, then chose to install the required tools personally. The name of the approving person is not recorded in the repository.
- **Requested by:** Product owner
- **Status of this record:** Draft, written from the chat instruction.

## What changes
`PHASE_1_BACKLOG.md` lists entry gates: P0 requirements approved, DR-03 / ADR-015 decided, DR-04 / ADR-004 decided, and the product workshop decisions (DR-08, 09, 10, 25) recorded. None of them is met. This record waives those gates **only** for:
- **Item 1:** repository, toolchain pinning, CI and lint/format/test skeleton.
- **Item 2:** migration framework, base schema, RLS scaffolding and `organization_id` conventions.

- **Extension (2026-11-30, owner instruction "ทำต่อ" after being offered it):** the worker and the transactional outbox/inbox foundation from **item 10**, limited to the framework (tables, enqueue, polling worker, retry, dead status, idempotent consumers) with **no real event handlers** and no notification delivery. DR-54 (ordering and `LISTEN/NOTIFY`) stays open: the implementation uses polling only and its ordering approach is a proposal.

Not waived and not started: item 3 onward except the extension above (identity and authorization, audit log, venue/court CRUD, hours and pricing, occupancy and booking, payments, notifications delivery, observability, OpenAPI). In particular nothing may depend on DR-04, DR-13, the workshop decisions or approval of any P0 requirement.

- **Extension 2 (2026-12-13):** slice 1 of items 5 to 7, see `2026-12-13-phase-1-slice-1-waiver-extension.md`.

- **Extension 3 (2026-12-14):** slice 2, items 8 and 9 on the manual slip path, see `2026-12-14-phase-1-slice-2-waiver-extension.md`.
- **Extension 4 (2026-12-15):** slice 3, cancellation policy and manual refund, see `2026-12-15-phase-1-slice-3-waiver-extension.md`.
- **Extension 5 (2026-12-16):** slice 4, reschedule of a confirmed booking, see `2026-12-16-phase-1-slice-4-waiver-extension.md`.
- **Extension 6 (2026-12-17):** slice 5, check-in, completion and no-show, see `2026-12-17-phase-1-slice-5-waiver-extension.md`.
- **Extension 7 (2026-12-18):** slice 6, audit events, see `2026-12-18-phase-1-slice-6-waiver-extension.md`.
- **Extension 8 (2026-12-19):** slice 7, observability baseline, see `2026-12-19-phase-1-slice-7-waiver-extension.md`.
- **Extension 9 (2026-12-20):** slice 8, OpenAPI contract draft, see `2026-12-20-phase-1-slice-8-waiver-extension.md`.
- **Extension 10 (2026-12-21):** slice 9, scheduled expiry sweeper, see `2026-12-21-phase-1-slice-9-waiver-extension.md`.
- **Extension 11 (2026-12-22):** slice 10, daily availability grid with prices, see `2026-12-22-phase-1-slice-10-waiver-extension.md`.

## Conditions that still apply
- Versions are proposals in ADR-015 (status In review) until the approver accepts them; dependencies are added only after they are listed for approval (CLAUDE.md).
- No claim that anything builds or passes until the commands have actually been run on installed tools; unrun files are labelled unverified.
- Tables in item 2 follow `DATABASE_DESIGN.md` and its schema review checklist (§14); open checklist items are resolved or recorded before the affected table is created, and no migration is applied outside a local synthetic-data environment.
- No real personal data, secrets or provider credentials are used.

## Impact
New files under `backend/`, `frontend/`, `infrastructure/`, `scripts/` and `docs/ADR/ADR-0015-TOOLCHAIN-CI-RUNTIME.md`; changes to `.gitignore` and `.env.example` only if needed. Documents updated in the same change: `CHANGELOG.md`, ADR register, this record.

## Risks and rollback
Building on unapproved requirements and unpinned decisions risks rework if the requirements, ADR-015 or the schema review change the design. The scaffold is small and easy to discard; every file is new, so rollback is deleting the scaffold files and reverting the documentation edits. The folder was initialised as a git repository (`git init -b main`) after the scaffold existed and the first commit `43cc12f` was made afterwards, so the scaffold can now be reverted with git.

## Follow-up
- Install Go, Node and Docker, and confirm the installed versions.
- Accept or amend ADR-015 and record the approver.
- Re-check the entry gates before starting item 3.

## What was done under this waiver (2026-11-30)
- Files added: `infrastructure/docker/docker-compose.yml`, `backend/migrations/0001_roles_and_tenant_context.sql`, `0002_organizations.sql`, `backend/tests/sql/rls_organizations_test.sql`, `scripts/db.sh`, `scripts/check.sh`, `frontend/` skeleton (package.json, tsconfig.json, vite.config.ts, index.html, `src/`), `.nvmrc`, and a local `.env` with randomly generated synthetic passwords (not committed; listed in `.gitignore`).
- Dependencies installed with the owner's approval: Docker images `postgres:18` and `redis:8`; npm packages react, react-dom, typescript, vite, @vitejs/plugin-react, @types/react, @types/react-dom, pinned exactly.
- Backend added after Go 1.27.4 was installed: `backend/go.mod`, `go.sum`, `cmd/api/main.go`, `internal/platform/config`, `internal/platform/httpapi` and their tests. The only direct dependency is `github.com/gofiber/fiber/v3 v3.7.0` (with its transitive modules), as approved. The PostgreSQL driver `github.com/jackc/pgx/v5 v5.13.0` was added afterwards with the owner's approval (plus `pgpassfile`, `pgservicefile`, `puddle/v2`, `golang.org/x/sync`), together with `internal/platform/database`.
- Outbox and worker framework added under the extension above: `backend/migrations/0003_outbox_inbox.sql`, `backend/tests/sql/outbox_privileges_test.sql`, `backend/internal/platform/outbox/`, `backend/cmd/worker/`, `WORKER_DATABASE_URL` in the env files. No dependency was added for it.
- Not done: CI platform file, lint and unit-test tooling for the frontend, security scans, any item from 3 onward. Results of the checks are recorded in ADR-015.
- **Extension 12 (2026-12-23):** slice 11, late-slip re-claim and a guarded `expired -> confirmed` (proposal), see `2026-12-23-phase-1-slice-11-waiver-extension.md`.
- **Extension 13 (2026-12-24):** slice 12, daily venue report, see `2026-12-24-phase-1-slice-12-waiver-extension.md`.
