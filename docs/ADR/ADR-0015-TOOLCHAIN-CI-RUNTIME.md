# ADR-015: Toolchain, CI and runtime versions

- **Status:** In review. Draft proposal written 2026-11-30 so that Phase 1 items 1–2 can start under the entry-gate waiver (change record `2026-11-30-phase-1-entry-gates-waiver.md`). Nothing here is accepted. Owners: Engineering + DevOps. Register entry: `docs/ADR/ADR-0002-OPEN-DECISIONS.md`, decision DR-03.
- **Related:** ADR-001, ADR-007, ADR-013, ADR-014; `docs/AI_AGENT_QUICKSTART.md` §6; `CLAUDE.md` (ask before installing dependencies or choosing versions).

## Context
Phase 1 needs pinned runtimes before any code is written. The documents require versions to be pinned after checking official compatibility. This machine has no Go, Node, Docker, PostgreSQL or Redis installed, so none of the choices below has been exercised yet; the compatibility facts come from official endpoints queried on 2026-11-30.

## Facts gathered (2026-11-30)
| Item | Fact | Source |
|---|---|---|
| Go | Stable releases listed: 1.27.4 and 1.26.11 | `https://go.dev/dl/?mode=json` |
| Fiber v3 | Latest module version v3.7.0 (published 2026-11-09); its `go.mod` declares `go 1.26.0` | `proxy.golang.org` for `github.com/gofiber/fiber/v3` |
| Fiber v2 | Latest module version v2.52.16 (published 2026-10-23) | `proxy.golang.org` for `github.com/gofiber/fiber/v2` |
| Node.js | v26.13.1 (LTS "Lithium") and v24.22.3 (LTS "Krypton") are the LTS lines in the release index; per the Node.js release working group, Node 26 became Active LTS on 2026-10-28 with end of life 2029-04-30, and Node 24 entered Maintenance on 2026-10-20 with end of life 2028-04-30. Node 27 and later move to one major release a year | `https://nodejs.org/dist/index.json`, Node.js release schedule |
| PostgreSQL | Supported majors on 2026-11-30: 19 (19.0, first release 2026-11-19, EOL 2031-11-19), 18 (18.7, EOL 2030-11-14), 17 (17.12, EOL 2029-11-08), 16 (16.16, EOL 2028-11-09), 15 (15.20, EOL 2027-11-11). 14 reaches EOL on 2026-11-12 | `https://www.postgresql.org/support/versioning/` |
| Redis | Latest GitHub release tag 8.12.0 (2026-11-22); compatibility with the chosen client library not checked | `github.com/redis/redis` releases |
| Local machine (2026-11-30) | Node 26.13.1 and npm 11.20.0 installed; Docker 29.9.3 CLI in `/Applications/Docker.app/Contents/Resources/bin/` (daemon running, CLI not on PATH); Go not installed: a `go1.26.11.darwin-amd64.tar` extracted in `~/Downloads/go` is an Intel build on an Apple-silicon (arm64) Mac, not on PATH, and was not executed | Local inspection |

## Proposal (not decided)
1. **Go:** the 1.26 line, pinned to a patch release (1.26.11 today). 1.26.0 is the minimum Fiber v3.7.0 declares; 1.27.4 is the newest and also acceptable. Commit the Go version in `go.mod` (`go` and `toolchain` directives).
2. **Fiber:** v3 (v3.7.0) for a new codebase, because the architecture already says to review v3 before adoption and v2 is the older line. Alternative: stay on v2.52.16 for maturity. The choice must be confirmed once Go is installed and a minimal handler builds.
3. **Node.js:** Node 26 LTS (Active). Alternative: Node 24 LTS if a frontend tool in the stack does not yet support 26. Record the version in `.nvmrc` and the `engines` field.
4. **Package manager:** npm (shipped with Node) to avoid introducing another tool; revisit if workspace needs justify pnpm.
5. **PostgreSQL:** proposed PostgreSQL 18 (supported until 2030-11-14 and a full year in the field); 19 was released on 2026-11-19 and is newer than the evidence available for managed-host support (ADR-005). Any supported major is acceptable if the hosting choice requires it. Requirements: `btree_gist` extension (ADR-014), row-level security (ADR-013), `tstzrange`. Redis: pick a supported major; Redis holds cache and rate limits only (ADR-007).
6. **Containers:** Linux containers, one image each for API and worker; Docker Compose for local PostgreSQL and Redis with synthetic data only.
7. **CI platform:** open. `infrastructure/README.md` no longer presumes one. Whichever platform is chosen must run: format, lint, type check, unit and integration tests, secret scan, dependency scan, SAST and a migration check (`docs/QA/TEST_STRATEGY.md`).
8. **Migration tool:** a plain-SQL, ordered, forward-only tool or a minimal in-repo runner; destructive migrations need human approval (AGENTS.md). Candidate and its dependency footprint are to be confirmed before adding it.
9. **Tooling named elsewhere without an ADR:** Vite (web build), Prometheus/Grafana and OpenTelemetry, WebSocket/SSE, S3-compatible object storage. These need an explicit decision here or in their own ADRs (DR-03).

## Open points
- Connection pooler and its mode (affects `SET LOCAL` in ADR-013 and `LISTEN/NOTIFY` in ADR-007; DR-54).
- CI platform and where runners live (depends on hosting, ADR-005).
- Test tooling per layer (DR-52).
- Supported PostgreSQL and Redis majors on the chosen host (ADR-005).

## Consequences
- Version pins are recorded in the repository (`go.mod`, `.nvmrc`, container image tags) and changed only through a change record.
- Until the toolchain is installed and the scaffold builds, every file produced for items 1–2 is unverified and must be reported as such.

## Required verification
- A minimal API builds and answers a health request on the chosen Go and Fiber versions.
- The frontend skeleton installs and builds on the chosen Node version.
- PostgreSQL in the local container supports `btree_gist` and RLS and runs the first migration forward on an empty database.

## Approval
Approver: ______ Date: ______ Decision: ______

## Verification results (2026-11-30, local machine)
Actual commands were run for the parts that could be run. Nothing about Go could be verified.
| Check | Result |
|---|---|
| Docker images | `postgres:18` and `redis:8` pulled; pinned in `infrastructure/docker/docker-compose.yml` by digest (`sha256:64c8b0d3...` and `sha256:56a17377...`) |
| Local services | `scripts/db.sh up` started both containers and both reported healthy |
| Migrations | `scripts/db.sh migrate` applied `0001` and `0002`; a second run skipped both (idempotent); `btree_gist` is available |
| RLS tests | `scripts/db.sh test` exits 0 with all assertions passed; a negative control (RLS disabled) made the test exit 3 with `rows visible without tenant context`; RLS was re-enabled and the test passed again |
| Runtime roles | `tennisone_app` logs in with its own password, has no superuser or BYPASSRLS, and sees 0 organizations without tenant context |
| Frontend | Node 26.13.1 and npm 11.20.0; installed React 19.3.1, react-dom 19.3.1, TypeScript 7.0.2, Vite 8.4.0, @vitejs/plugin-react 6.3.0, @types/react 19.3.3, @types/react-dom 19.3.0 (all pinned exactly); `npm run build` (typecheck then Vite build) succeeded; `npm audit --omit=dev` found 0 vulnerabilities |
| Combined | `scripts/check.sh` (Go checks, frontend build and audit, database migrate and RLS tests) exits 0 |
| Go and Fiber | Go 1.27.4 (darwin/arm64, installed by the owner in `/usr/local/go`) is used, not the 1.26.x proposed above; Fiber v3.7.0 declares `go 1.26.0`, so 1.27.4 satisfies it. `backend/go.mod` pins `go 1.27.4` and `github.com/gofiber/fiber/v3 v3.7.0`; scripts set `GOTOOLCHAIN=local` so no other toolchain is downloaded. `gofmt -l` is empty, `go vet ./...`, `go build ./...` and `go test -count=1 -race ./...` all exit 0 (tests: config, health and readiness endpoints, error envelope, panic handling, correlation ID). A built binary served `/healthz` (200), `/readyz` (200) and an envelope 404 echoing a safe caller `X-Request-ID`, and exited after SIGTERM |
| Not run | Lint, unit tests, secret scan, SAST, CI platform: tooling not decided |

Not covered by these results: the 24 requirement ACs (none implemented), identity, or any feature.

Open from the verification: Go module path `tennisone/backend` is a placeholder for a local, unpublished module and should be confirmed; the PostgreSQL driver is not chosen, so readiness has no database check yet (the driver needs approval before it is added); Go vulnerability scanning, linting and secret scanning are not installed.

## Proposal: PostgreSQL driver for Go (approved by the owner 2026-11-30 and added; see results below)
Facts come from the Go module proxy and the projects' READMEs on 2026-11-30.

| Option | Facts | Fit |
|---|---|---|
| **`github.com/jackc/pgx/v5` v5.13.0** (published 2026-11-11, MIT, `go 1.25.0`) | Declared dependencies: `pgpassfile`, `pgservicefile`, `puddle/v2` (pool), `golang.org/x/sync`, `golang.org/x/text` (already in the module graph); `testify` and similar appear only as test dependencies. Provides `pgxpool`, native PostgreSQL types (uuid arrays, ranges), `LISTEN/NOTIFY`, `COPY`, and per-transaction control | Fits ADR-013 (per-transaction tenant context), ADR-014 (`tstzrange` columns) and ADR-007 (`SKIP LOCKED` polling, optional `LISTEN`). Recommended |
| `github.com/lib/pq` v1.12.3 (published 2026-04-03, `go 1.21`) | A `database/sql` driver with no further declared dependencies | Works, but the standard `database/sql` interface hides PostgreSQL-specific types and pool control; less direct for range types and arrays |
| pgx through `database/sql` (`pgx/v5/stdlib`) | Same module as the recommended option | Only useful if a library requires `database/sql`; none is planned |

**Recommendation:** add `github.com/jackc/pgx/v5` v5.13.0 and use `pgxpool` directly (not an ORM or query builder). The only new transitive modules expected are `pgpassfile`, `pgservicefile`, `puddle/v2` and `golang.org/x/sync`; the exact list is confirmed by `go mod tidy` after approval.

**Planned use if approved**
- `internal/platform/database`: pool built from `DATABASE_URL` (runtime role `tennisone_app`; the worker uses `tennisone_worker`), a readiness check that pings the pool, and a transaction helper that sets tenant context with `SELECT set_config('app.org_ids', $1, true)` and `set_config('app.user_id', $2, true)`: parameterised and transaction-local, equivalent to `SET LOCAL` (ADR-013). No tenant value is ever taken from the request body.
- A Go integration test that runs against the local container and repeats the SQL RLS assertions through the pool (cross-tenant isolation, no rows without context), run by `scripts/check.sh` when the database is up.
- `/readyz` registers the database check. `DATABASE_URL` becomes required outside `APP_ENV=test`.

**Open point tied to DR-54 / pooler:** pgx caches prepared statements by default, which does not work through a transaction-mode connection pooler. If such a pooler is chosen (ADR-005, ADR-015), configure pgx's simple protocol or describe-only cache mode; decide together with the pooler and with `LISTEN/NOTIFY` (ADR-007).

### Driver verification results (2026-11-30)
- `go.mod` now requires `github.com/jackc/pgx/v5 v5.13.0`; indirect additions are `pgpassfile`, `pgservicefile`, `puddle/v2 v2.2.3` and `golang.org/x/sync v0.24.0` (matches the proposal; `x/sync` resolved to a newer version than pgx declares).
- Added `internal/platform/database` (pool, ping, `WithTenantTx` using `set_config(..., true)`), `DATABASE_URL` in config (required unless `APP_ENV=test`, redacted from `Config` output), and a database readiness check in `cmd/api`.
- Unit tests pass (UUID validation rejects injection-like input, the URL does not appear in `Open` errors, config never prints the URL). Six integration tests run through the pool as `tennisone_app` and pass: runtime role is not superuser/BYPASSRLS, no rows without context, org A sees only org A, the context does not leak after the transaction, a cross-tenant update changes nothing, rollback on error, invalid context sends nothing.
- Negative control: with RLS disabled the Go integration tests fail (rows visible without tenant context); with RLS restored they pass.
- API run against the local database: `/readyz` 200 with the database up, 503 `NOT_READY` envelope (no internal detail) with the database container stopped, 200 again after restart; the application password does not appear in the API log; without `DATABASE_URL` in `APP_ENV=local` the process refuses to start.
- `scripts/check.sh` exits 0 (migrate, roles, gofmt, vet, build, `go test -race`, frontend build and audit, SQL RLS tests).
- Still open: pooler mode and pgx statement-cache setting (DR-54); connection-pool sizing; Go vulnerability and secret scanning; the `LISTEN/NOTIFY` decision.

## Proposal: secret scanning (pending approval, nothing installed)
`git init -b main` was run on 2026-11-30 (no commit made, no git user configured). `.env`, `frontend/node_modules` and `frontend/dist` are ignored; the 115 untracked files contain no secret-looking file names. Facts below come from the GitHub API and the Go module proxy on 2026-11-30.

| Tool | Facts | Fit |
|---|---|---|
| **gitleaks v8.30.1** (recommended) | MIT, written in Go, repository last pushed 2026-11-25; latest release published 2026-03-21 (about eight months old); darwin arm64 binary available (7,897,593 bytes); scans the working tree and git history; supports a TOML config with allowlists and a pre-commit hook | Fits the stack, a single static binary, no runtime to install |
| trufflehog v3.100.1 | **AGPL-3.0**, Go, very active (released 2026-11-23); verifies some findings against live services | Licence needs a legal view before use in CI; "verification" makes network calls with found credentials, which is undesirable for this project's data rules |
| detect-secrets v1.5.0 | Apache-2.0, Python (needs a Python tool install), latest release 2024-05-06 | Baseline-file workflow is good for adopting on old code, but the tool is less recently released and adds a Python dependency |
| git-secrets | Apache-2.0, shell, no tagged release, last push 2025-09-17 | Few default patterns; mainly AWS-oriented |

**Recommendation:** gitleaks v8.30.1. Two ways to obtain it, either needs the owner's approval:
1. **Release binary:** download `gitleaks_8.30.1_darwin_arm64.tar.gz` (7,897,593 bytes) and `gitleaks_8.30.1_checksums.txt` (999 bytes) from `github.com/gitleaks/gitleaks/releases/tag/v8.30.1` into an empty directory, verify the SHA-256 against the checksum file (no signature or attestation assets are published, so the checksum comes from the same place as the file), then place the binary in a project-local `tools/` directory that is ignored by git. No other software is installed.
2. **Build from source with Go:** `go install github.com/zricethezav/gitleaks/v8@v8.30.1` (the module declares that path, not `gitleaks/gitleaks`; it requires `go 1.24.11`, satisfied by Go 1.27.4). The Go checksum database verifies the module contents; it downloads gitleaks' dependencies into the module cache and installs the binary to `~/go/bin`. It does not touch this project's `go.mod`.

**If approved:** add `scripts/secret-scan.sh` (working tree scan and, once commits exist, a history scan), a `.gitleaks.toml` that allowlists only the documented `CHANGE_ME` placeholders in `.env.example` and nothing else, a `.githooks/pre-commit` hook (enabled with `git config core.hooksPath .githooks`), and a step in `scripts/check.sh`. Prove it works with a negative control: a synthetic fake credential in a scratch file must fail the scan and be removed afterwards. Known limit: a scanner reduces, and does not eliminate, the chance of committing a secret; the local `.env` stays ignored and uncommitted.

### Secret scanning: installed and verified (2026-11-30, owner approved the release binary)
- Downloaded `gitleaks_8.30.1_darwin_arm64.tar.gz` (7,897,593 bytes, size matched) and `gitleaks_8.30.1_checksums.txt` from the v8.30.1 release into an empty directory; the SHA-256 `b40ab0ae...a6a5` computed locally equals the checksum file's entry (no signature or attestation exists, so the checksum comes from the same source). The archive held only `LICENSE`, `README.md` and `gitleaks` (Mach-O arm64). The binary is in `tools/gitleaks`, ignored by git; `gitleaks version` prints 8.30.1.
- Added `.gitleaks.toml` (default rules plus an allowlist for generated paths and the git-ignored `.env`), `scripts/secret-scan.sh` (`tree`, `staged`, `history`; findings redacted; refuses to run if `.env` exists and is not git-ignored; always scans with relative paths), `.githooks/pre-commit` (enabled locally with `git config --local core.hooksPath .githooks`), and a secret-scan step in `scripts/check.sh`.
- **Two defects were found by testing, not by inspection:** (1) the `.env` allowlist did not match when the scan used an absolute path, so the scan flagged the local `.env`; the script now scans relative paths from the repository root. (2) A placeholder allowlist for `.env.example` hid a fake token placed in that file; the default rules do not flag the `CHANGE_ME` placeholders at all, so the allowlist was removed and a comment forbids re-adding it without a negative control.
- Negative controls (synthetic fake GitHub token, removed afterwards): an untracked file fails the tree scan (exit 1); a fake token in `.env.example` fails the scan; a staged fake token makes `git hook run pre-commit` exit 1 and print "commit blocked"; a clean staged file passes (exit 0). No commit exists, so the history mode only reports that it was skipped and has not been exercised against history.
- Limits: detection depends on gitleaks' rules; the local `.env` is deliberately not scanned (git ignores it), so it must never be committed; only the working tree and staged changes are covered until commits exist.

### First commit and history scan (2026-11-30)
- Repo-local git identity set (`git config --local`; the global git configuration was not touched). First commit `43cc12f` on `main` contains 118 files. Before committing: `scripts/secret-scan.sh staged` found no leaks, `.env` and `tools/` were confirmed not staged, and the pre-commit hook ran on the commit itself.
- History scan: `scripts/secret-scan.sh history` scanned 1 commit, no leaks; a second scan with gitleaks' default rules and none of this project's allowlists also found none.
- Negative control for history mode in a separate scratch repository (the real repository was not touched): a fake token committed and then removed from the working tree is still found in the old commit (exit 1, 1 leak, 2 commits scanned), so the history scan sees what a working-tree scan cannot.
- Limits: one commit exists, so the history scan covers very little yet; run it whenever history is pushed, merged or rewritten. A secret that was ever committed must be rotated, not just deleted.
