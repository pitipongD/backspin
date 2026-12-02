# DR-52 proposal: QA governance, test tooling and CI (draft)

**Status:** Draft proposal written 2026-12-02 for the decider (Engineering + Product). Nothing here is decided, no dependency was installed, and no tool version was checked. Versions must be verified against official sources and pinned in a change record before adoption (`CLAUDE.md`: ask before adding dependencies or a new external service). Related: DR-03 / ADR-015 (toolchain and CI platform), DR-22 (reliability targets), DR-54 (outbox), `docs/QA/TEST_STRATEGY.md` (open QA decisions), `TRACEABILITY_MATRIX.md` G-15.

## 1. What exists today
`scripts/check.sh` (local only) runs: gitleaks working-tree scan, migrations and roles, `gofmt`, `go vet`, `go build`, `go test -race`, frontend typecheck and build, `npm audit --omit=dev`, SQL RLS tests. There is no remote, no CI file, no frontend lint or unit tests, no Go vulnerability scan, no SAST, no AC-tag check (`scripts/check-traceability` does not exist). Source: `PHASE_1_GATE_STATUS.md` §2 and §4.

## 2. Proposed tooling per layer (candidates, versions not checked)
| Layer | Candidate | Reason | Cost of adding |
|---|---|---|---|
| Go unit and integration | Standard `testing` with the existing real-PostgreSQL integration tests; `-race` | Already in use; avoids a mock-heavy style that would hide RLS and constraint behaviour | None |
| Go lint | `golangci-lint` with a small config (vet, staticcheck, errcheck, gosec) | One binary, also gives a first SAST pass | New dev tool |
| Go vulnerability scan | `govulncheck` | Official Go tool, reports only reachable vulnerabilities | New dev tool |
| Frontend lint | ESLint with typescript-eslint | Standard for React and TypeScript | New dev dependencies |
| Frontend unit and component | Vitest (Vite-native) with Testing Library | Matches the Vite build; no second bundler | New dev dependencies |
| E2E and accessibility | Playwright, with axe-core for WCAG 2.2 AA checks | Covers REQ-023 T1-AC-189 and the booking journeys | New dev dependencies; browsers downloaded in CI |
| Contract | OpenAPI validation of responses in Go tests; provider webhook fixtures | Needs `docs/API` contract to be approved first | Depends on the API contract decision |
| SAST (broader) | Semgrep or CodeQL, chosen with the CI platform | CodeQL is free only for some repository types; decide with the platform | New service or CI action |
| Dependency and secret scan | `npm audit`, `govulncheck`, existing gitleaks (pre-commit and CI) | Secret scan already exists | None |
| Load and concurrency | k6 for HTTP load; Go parallel tests for occupancy (ADR-014) | Targets are not assertable until DR-22 sets them | Deferred |
| Traceability | `scripts/check-traceability` (to be written): AC IDs in requirement files versus `@T1-AC-nnn` tags in tests | Required by `TEST_STRATEGY.md` DoD | In-repo script, no dependency |

## 3. CI platform (needs decision; depends on hosting, ADR-005)
| Option | Pros | Cons |
|---|---|---|
| GitHub Actions | Common default; PR checks and branch protection in one place; service containers for PostgreSQL and Redis | Needs a GitHub remote (none exists); third-party actions must be pinned by commit SHA |
| GitLab CI | Built-in registry and scanners | Needs a GitLab remote |
| Self-hosted runner only | Data stays local | Operational burden for a team of this size |

Recommendation: GitHub Actions if the owner agrees to a private GitHub repository, with every action pinned by commit SHA and read-only default token permissions. This is a recommendation for the decider, not an approval.

## 4. Pipeline stages (platform independent)
1. **Fast (every push):** secret scan, `gofmt`, `go vet`, lint, typecheck, frontend lint, unit tests, AC-tag check.
2. **Integration (every PR):** ephemeral PostgreSQL 18 and Redis 8 with synthetic data, migrations forward on an empty database, RLS SQL tests, Go integration tests with `-race`, migration idempotency check.
3. **Security (every PR):** `govulncheck`, `npm audit`, SAST, dependency review. Critical or high findings fail the build.
4. **Build:** API and worker images, frontend build. No deploy stage until DR-15 (hosting) is decided.
5. **Nightly:** Playwright journeys and accessibility, longer concurrency and soak tests, backup and restore drill once staging exists.

Rules from `TEST_STRATEGY.md` that the pipeline must enforce: tests use synthetic data only, inject a clock, do not depend on order, and flaky tests are quarantined only with an owner and a ticket.

## 5. Coverage and gating (proposed starting position)
| Item | Proposal | Status |
|---|---|---|
| Line coverage threshold | No global percentage at first; report it. Gate instead on AC-tag completeness for approved requirements and on the mandatory suites in `TEST_STRATEGY.md` | Needs owner agreement |
| Money, occupancy, tenant isolation, webhook and ledger packages | Branch coverage reported per package, with a threshold set once the first real tests exist | Value not set here |
| Performance targets | Not assertable until DR-22 sets SLOs; until then record p50/p95/p99 without gating | Blocked on DR-22 |
| Merge rule | Required checks: stages 1 to 3; at least one human review; no direct push to `main` | Needs branch protection on the chosen platform |
| Acceptance owner per release slice | Named person per slice 1 to 7 (`TEST_STRATEGY.md` slice table) | **No name proposed; owner must assign** |

## 6. Open points for the decider
- Approve or amend the CI platform and the GitHub-remote question.
- Approve adding each dev tool in §2 (each is a new dependency); choose which are Phase 1 and which wait.
- Pin versions after checking official release notes and compatibility with Go 1.27.4 and Node 26.13.1.
- Name acceptance owners per slice and the merge-gating rule.
- Decide whether `check.sh` and CI share one entry point (recommended, so local and CI cannot diverge).

## 7. Suggested Phase 1 order if approved
1. Write `scripts/check-traceability` (no dependency) and start tagging tests.
2. Add `govulncheck` and `golangci-lint` to `check.sh`.
3. Add ESLint and Vitest.
4. Add the CI file for stages 1 to 3 on the approved platform.
5. Add Playwright and axe when the first booking screen exists.

## Approval
Approver: ______ Date: ______ Decision: ______
