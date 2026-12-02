# DR-52 draft: SAST and Go vulnerability scanning (govulncheck)

**Status:** Draft written 2026-12-02, following `DR-52-QA-CI-PROPOSAL.md` §2 and §3. Nothing was installed or run, no file outside `docs/` and `CHANGELOG.md` was changed, and **no scan of this repository's code or dependencies has been made**, so this draft says nothing about whether the codebase has findings. New tools need the owner's approval (`CLAUDE.md`).

## 1. Facts checked (Go module proxy and GitHub API, read-only, 2026-12-02)
| Tool | Latest | Licence | Notes |
|---|---|---|---|
| `govulncheck` (`golang.org/x/vuln`) | v1.10.0 (2026-11-17) | BSD-3-Clause | Its `go.mod` declares `go 1.26.0`; the repo uses Go 1.27.4 |
| `golangci-lint` (v2) | v2.15.0 (2026-10-16) | **GPL-3.0** (repository metadata) | Correction to the earlier proposal, which listed it without a licence note |
| `gosec` | v2.30.0 (2026-10-23) | Apache-2.0 | Go security rules only; also available inside golangci-lint |
| Semgrep | v1.187.0 (2026-11-24) | LGPL-2.1 for the engine | Rule packs have their own licences, not checked |
| CodeQL (`github/codeql-action`) | action repo MIT | Action is MIT | Availability for a private repository depends on the GitHub plan, which was not checked |

**Licence point.** ADR-015 requires a legal view before an AGPL tool is used in CI (trufflehog), and `DR-52-K6-LOAD-TEST-DRAFT.md` raises the same for k6 (AGPL-3.0). `golangci-lint` is GPL-3.0. All of these would run only as external developer or CI tools and would not be linked into or shipped with the product, but whether that is acceptable is for Legal to confirm. BSD and Apache tools (`govulncheck`, `gosec`) avoid the question.

## 2. What each tool does and does not cover
| Concern | Tool | Coverage and limits |
|---|---|---|
| Known vulnerabilities in Go dependencies | `govulncheck` | Reports only vulnerabilities in code the program can actually reach, using the Go vulnerability database. It does not find new bugs in our code. It needs network access to that database at run time, and what it sends was not verified here: check its documentation before approving use on a private codebase |
| Known vulnerabilities in npm packages | `npm audit --omit=dev` (already in `check.sh`) | Advisory database only; no reachability analysis |
| Insecure patterns in our Go code (SQL built from strings, weak crypto, unchecked errors on security paths, file permissions) | `gosec` (standalone or via golangci-lint) | Pattern based; false positives are expected and need a documented suppression policy |
| Multi-language and dataflow rules (Go, TypeScript, React) | Semgrep or CodeQL | Broader, heavier, rule-pack and licence questions; CodeQL ties to the GitHub plan |
| Tenant isolation and authorization defects | **None of these** | Covered by the authorization-matrix and tenant-escape tests in `TEST_STRATEGY.md`, not by SAST. A clean scan must not be quoted as evidence of isolation |
| Secrets | gitleaks (already in place) | Working tree, staged and history scans exist |

## 3. Proposal (nothing is decided)
1. **Phase 1:** add `govulncheck` (BSD) and `gosec` (Apache) as the first Go-specific gates. They have the smallest licence and dependency footprint. Decide separately whether `golangci-lint` is still wanted for style and bug rules, given its GPL-3.0 licence.
2. **Later:** choose one broader SAST tool (Semgrep or CodeQL) together with the CI platform decision, after the licence and plan questions are answered. Frontend rules matter more once real screens exist.
3. **Gating:** critical or high findings fail the build (`TEST_STRATEGY.md` release gates). Severity mapping differs per tool, so define it per tool when adopting it. Medium and low findings are reported, not gating.
4. **Suppressions:** allowed only inline or in a reviewed config file with a reason, an owner and an expiry date; never a blanket ignore of a rule. Each suppression is a change that needs review.
5. **Install method for Go tools:** `go install <module>@<exact version>` into a repository-local directory (for example `tools/bin`, git-ignored like `tools/gitleaks`), so nothing is added to `backend/go.mod` or `go.sum`, with `GOTOOLCHAIN=local` as `check.sh` already sets. The module download is checked against the Go checksum database. Record each pinned version in a change record. Untested here.

## 4. Draft wiring (not applied)
In `scripts/check.sh`, backend section, after `go vet`:
```bash
  # tools are installed once into tools/bin by scripts/install-tools (not written); versions pinned there
  "$ROOT/tools/bin/govulncheck" ./...
  "$ROOT/tools/bin/gosec" -quiet ./...
```
Suggested behaviour:
- a missing tool fails with exit 2 and an install hint, like `scripts/secret-scan.sh` does for gitleaks, so a skipped scan is never mistaken for a clean one;
- `govulncheck` needs network access, so a CI run offline must fail rather than pass silently; local runs may offer an explicit opt-out flag that is printed in the output;
- results are printed in full in CI logs and must not include secrets (they contain file paths and module names only).

A matching CI step would call `check.sh` unchanged (`infrastructure/ci/github-actions-ci.yml.draft`), so no separate CI wiring is needed for these two tools.

## 5. Open points for the decider
- Approve each tool, its exact version and the install location.
- Legal view on GPL-3.0 and AGPL-3.0 tools used as external CI tooling (golangci-lint, k6, any trufflehog).
- Confirm what `govulncheck` sends to the vulnerability database before using it on this private codebase.
- Choose the broader SAST tool with the CI platform decision.
- Agree severity thresholds and the suppression policy.
- First run: do it on a branch, record the findings honestly (including existing ones) in a dated results note, and triage before turning the gate on, so the gate does not start red or get disabled.

## Approval
Approver: ______ Date: ______ Decision: ______ (tools and versions, licences, gating threshold)
