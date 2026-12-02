# Runbook: dependency and toolchain updates

- **Owner (role):** Engineering lead (proposed); each update is made by the change author and reviewed by someone else; no named people yet
- **Last rehearsed (date, environment, result):** **Never as a documented procedure.** Draft written 2026-12-02. The pieces it relies on exist locally (`scripts/check.sh`, lockfiles, pinned versions, the secret scan), but there is no CI, no remote, no vulnerability scanner for Go, no lint, no frontend unit tests and no automated update tool, so the procedure has not been followed end to end and several steps are **[when built]**.
- **Related alerts, requirements and ADRs:** ADR-015 (toolchain, pinned versions, secret scanning; changes to versions go through a change record), `CLAUDE.md` and AGENTS.md (ask before installing dependencies, changing toolchain versions or adding an external service), `TEST_STRATEGY.md` (security gate: dependency and SAST scans clean of critical or high findings), `DR-52-QA-CI-PROPOSAL.md`, `DR-52-SAST-GOVULNCHECK-DRAFT.md`, `DR-52-FRONTEND-LINT-TEST-DRAFT.md`, `infrastructure/ci/github-actions-ci.yml.draft`, THREAT_MODEL T-34 and supply-chain concerns, `incident-response.md`, `release-rollback.md`, `secret-rotation.md`.

**Status.** What the repository does today: Go modules pinned in `backend/go.mod` with checksums in `go.sum`; frontend packages pinned **exactly** in `frontend/package.json` with `package-lock.json`; Node version in `.nvmrc`; PostgreSQL and Redis images pinned by **digest** in `infrastructure/docker/docker-compose.yml`; `npm audit --omit=dev` and the gitleaks scan run in `scripts/check.sh`. The policy below (update cadence, who approves which kind of update, the severity-to-deadline table, automated update tooling, licence policy) is **not decided** and left as **[PROPOSED]** or blank. Version numbers in this file are never authoritative: always read the current values from the files. This file contains no secrets or personal data.

## When to use this
- **A security advisory** affects a dependency, a base image or the toolchain (from `npm audit`, a Go vulnerability scan **[when built]**, a provider or maintainer notice, or news).
- **Scheduled maintenance:** regular patch and minor updates (cadence to be set; proposed: a fixed review slot, with security updates out of band).
- **End-of-support:** a runtime or database major approaches end of life (ADR-015 lists support dates at the time of writing, which must be rechecked).
- **A feature needs a newer version,** or a tool is deprecated or loses maintenance.
- **After an incident** that involved a dependency or a build artefact.

## Impact and severity
An update can introduce defects, change behaviour (including security behaviour), break the build, change licences or bring in a compromised package. A delayed security update leaves a known hole open. Treat an **actively exploited vulnerability that is reachable in our code** as SEV1/SEV2 (proposed levels, `incident-response.md`) and a **suspected malicious or compromised package** as a security incident. Everything else is planned change.

## Principles
1. **Ask before adding or changing.** New dependencies, new tools, toolchain or database major versions, and new external services need the owner's approval (CLAUDE.md). A patch or minor update of an existing pinned dependency still goes through review; an AI agent proposes, a human approves.
2. **Pin and verify.** Exact versions with lockfiles and checksums, images by digest, third-party CI actions by commit SHA. No floating tags, no `latest`, no install scripts run unreviewed.
3. **Smallest change that fixes the issue.** One logical update per change, so a failure points at one cause and rollback is simple. Group only closely related packages (a framework and its plugins).
4. **Read before you bump.** Read the release notes and changelog of the new version for breaking changes, security fixes, licence changes and new transitive dependencies; check the maintainers and the package's recent history for signs of takeover. Use official sources.
5. **Evidence, not assumption.** The update is accepted only with the full check run and its output inspected; never report tests as passed unless they were run (CLAUDE.md).
6. **Reversible.** Keep the previous pin recoverable (git), and follow `release-rollback.md` for anything that reached an environment.
7. **No secrets in the supply chain.** Update tooling and CI use read-only, minimal credentials; no personal tokens committed.

## Triage (for a security advisory)
1. **Identify the package, version range and fix version** from the advisory; record the advisory ID, not a copy of the exploit.
2. **Are we affected?** Check the exact resolved version in the lockfile (`go.sum` and `go.mod` graph, `package-lock.json`) including transitive dependencies; check whether the vulnerable code path is reachable (for Go, a reachability-based scanner **[when built]**; otherwise reasoning from the advisory) and whether the package is used at build time only or at runtime, in production dependencies or dev tooling only. `npm audit --omit=dev` already limits to production dependencies, so dev-only findings need separate attention.
3. **Severity and exposure:** combine advisory severity with our exposure (internet-facing code, authentication, tenant isolation, payments) to choose urgency. **[PROPOSED]** target times per severity: to be set by Security; none is proposed here because there is no baseline.
4. **If we cannot update quickly:** apply a mitigation (disable the feature, a configuration change, a WAF or input rule, a temporary pin to a safe version) and record its expiry. A suppression of a scanner finding needs a reason, an owner and an expiry date.

## Procedure
**[approval]** needs a named human reviewer; **[destructive]** cannot be undone.
1. **Branch** from the main line; one update per branch.
2. **Prepare:** read the release notes and the diff of the dependency's own manifest (new transitive dependencies, install scripts, licence). For a new dependency or a major version, stop and obtain approval before proceeding. **[approval]**
3. **Update in the right place and let the tool write the lockfile:**
   - Go: change the version with the Go toolchain, then tidy and check; review the `go.mod` and `go.sum` diff and confirm the toolchain directive and `GOTOOLCHAIN=local` stay as ADR-015 requires (the check script already refuses to download another toolchain silently).
   - Frontend: change one package version exactly (the project pins exact versions), install from the lockfile, and review the `package-lock.json` diff for unexpected packages, changed `resolved` hosts or integrity hashes. Do not run install scripts from untrusted packages without review; prefer a mode that does not run them where the project allows.
   - Node, Go or other toolchain: change `.nvmrc`, `go.mod` and any CI configuration together, with a change record (ADR-015).
   - Container images: choose the new tag, resolve its digest from the registry, update the digest in the compose file, and record how it was resolved. Pulls are external downloads; follow the same approval rules as other downloads.
   - CI actions and tools: re-resolve the commit SHA for the new tag from the official repository and verify checksums for downloaded binaries as ADR-015 does for gitleaks.
4. **Run the full local check** (`scripts/check.sh`) with the database and cache services up and inspect the output: formatting, vet, build, tests with the race detector, traceability, frontend typecheck and build, `npm audit`, SQL tests, secret scan. Add the scans that exist later (Go vulnerability scan, lint, unit and end-to-end tests, SAST) as they are adopted **[when built]**. A failing or skipped step blocks the update.
5. **Check behaviour that tests do not cover:** for security-relevant libraries (authentication, session, crypto, HTTP framework, database driver, validation), run the targeted negative tests (tenant escape, authorization, signature verification) and read the changelog for default-behaviour changes. For the database driver or pool, rerun the integration tests including row-level security checks.
6. **Review:** a second person (or the owner for AI-authored changes) reviews the diff of manifests and lockfiles, the release notes summary, and the check output. **[approval]**
7. **Record:** update the version notes where the repository records pins (ADR-015 verification notes or a change record), and `CHANGELOG.md` with what changed and what was verified. Commit with a message that names the package, old and new versions and the reason.
8. **Roll out** through the normal release process (`PRODUCTION_READINESS.md`): staging first, smoke tests, progressive rollout **[when built]**; watch error rate and the invariants after release.

## Special cases
- **Major upgrades and framework changes** (for example the web framework, the language version, the frontend toolchain): treat as a mini project with a plan, a staging rehearsal and a rollback plan; update ADR-015 and obtain approval **[approval]**. Compatibility must be checked from official sources, not assumed; the project already has a documented case where the TypeScript compiler version is outside a linter plugin's declared range (`DR-52-FRONTEND-LINT-TEST-DRAFT.md`).
- **PostgreSQL and Redis majors:** a data-affecting upgrade needs a tested upgrade path, a backup and a restore drill first (`database-restore-drill.md`), compatibility with the hosting provider (ADR-005), and extension checks (for example `btree_gist` for occupancy). Never upgrade the live database in place without a rehearsed plan. **[approval]** **[destructive]**
- **Transitive-only vulnerability:** prefer updating the direct parent; if none exists, use a supported override or replacement mechanism with an expiry and a note, never edit vendored or installed files by hand.
- **Compromised or malicious package:** do not install or update; if already installed, treat as a security incident (`incident-response.md`): isolate build and developer machines that installed it, rotate any secrets those machines or CI could read (`secret-rotation.md`), check lockfiles and build artefacts, and review recent builds. Report to the registry maintainers through their process.
- **Abandoned or unsupported dependency:** record it, plan a replacement, and review its use in security-sensitive paths.
- **Licence changes:** a new or changed licence on a dependency (or a new tool in CI) goes to Legal when it is copyleft or unclear; this repository has already flagged AGPL and GPL tools for review (ADR-015, DR-52 drafts).
- **Dev-only tools:** lower urgency than runtime dependencies, but still reviewed because they run on developer machines and CI with access to source and sometimes secrets.

## Rollback or recovery
If the update fails checks, abandon the branch and keep the previous pin. If it was released and misbehaves, follow `release-rollback.md`: roll back the application to the previous version, which is simple when the update changed no schema or event formats; a database major upgrade is not reversible by redeploying and falls under restore procedures. If a package turns out to be compromised after release, rotate secrets and follow the incident runbook before anything else.

## Verification
- The full check passes with output inspected; no step was skipped, and the traceability and secret scans are clean.
- The lockfile diff contains only the expected packages, hosts and integrity values; the resolved version equals the intended one.
- Advisory-driven updates: the scanner no longer reports the advisory for our resolved version, confirmed by re-running it.
- Staging smoke tests and the post-release watch period show no change in error rate, latency or invariants.
- The record (change record, `CHANGELOG.md`, commit message) states what was updated, why and how it was verified.

## Escalation and communication
Escalate to the engineering lead for failures, major upgrades and anything with a licence question; to Security for advisories with exposure and for suspected compromise; to Legal for licence problems; to the product owner for updates that change behaviour or need downtime. Do not publish details of an unpatched vulnerability outside the team.

## After the event
1. Note recurring friction (flaky tests, slow checks, noisy advisories) and fix the cause.
2. For missed advisories, find out why the signal did not reach us and fix the pipeline.
3. Review the update cadence and the age of dependencies in the regular engineering review; record outdated pins with an owner.
4. Update this runbook and add a row below.

## Update log
| Date | Package or toolchain | From → to | Reason | Verified by (what was run) |
|---|---|---|---|---|
| (none recorded here) | | | | The repository's change history and `ADR-015` verification notes record updates so far; this table starts with the first update made under this runbook |

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| (none) | | | Not rehearsed. First rehearsal: update one small frontend dev dependency and one Go indirect dependency on a branch with approval, run the full check, and measure how long and how reliable the procedure is; add a deliberately vulnerable pin in a scratch branch to confirm the scanner catches it |

## Open points
- Automated update tooling and its permissions (for example a bot that opens pull requests) are not chosen; it needs a CI platform and a remote first (DR-03, DR-52), and its credentials must be minimal.
- Update cadence, advisory response times per severity, ownership of the dependency list and a software bill of materials are undecided.
- The Go vulnerability scan, SAST, ESLint and Vitest are proposals, not adopted tools (DR-52 drafts), so parts of verification are manual today.
- Licence policy (allowed, review-required and forbidden licences) is not defined.
- The compatibility of the linter with TypeScript 7 and similar version-range conflicts need a stated policy on when out-of-range combinations are acceptable.
- Mirroring or caching of packages, registry access control and protection against dependency confusion depend on the CI and hosting decisions.
