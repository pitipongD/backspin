# DR-52 draft: k6 load test

**Status:** Draft written 2026-12-02, following `DR-52-QA-CI-PROPOSAL.md` §2 (k6, "deferred"). Nothing was downloaded, installed or run, and no file outside `docs/` and `CHANGELOG.md` was changed. k6 is a separate binary, not an npm or Go module of this repository, so adding it is a new tool plus a download and needs the owner's approval (`CLAUDE.md`). The script below is a proposal that has not been executed.

## 1. Facts checked (GitHub API, read-only, 2026-12-02)
| Item | Fact |
|---|---|
| Latest release | v2.4.0, published 2026-11-12 |
| macOS assets | `k6-v2.4.0-macos-arm64.zip` (30,571,659 bytes), `k6-v2.4.0-macos-amd64.zip`, and `k6-v2.4.0-checksums.txt` |
| Licence | **AGPL-3.0** (per the repository's licence metadata) |
| Not checked | Whether the release has a signature or attestation (ADR-015 found none for gitleaks); Linux asset names for CI; how k6 behaves with the pinned PostgreSQL 18 and Fiber v3 stack (it only speaks HTTP, so none expected) |

**Licence point.** ADR-015 recorded that an AGPL tool needed a legal view before use in CI (trufflehog). k6 would run only as an external test client and would not be linked into or shipped with the product, but that reading is Legal's to confirm, not Engineering's. Treat the licence as an open question until it is.

**Download rules.** If approved, follow the gitleaks precedent in ADR-015: download into an empty directory, compare the SHA-256 against the checksums file, record that the checksum comes from the same source, inspect the archive contents, and keep the binary under the git-ignored `tools/` directory with the version pinned in a change record.

## 2. What it can prove, and what it cannot yet
- **Can now:** the service stays healthy under HTTP load. The only endpoints that exist are `/healthz` and `/readyz` (`/readyz` runs a database check), so a first run can only measure those.
- **Cannot yet:** anything about search, quote, hold or booking, because those endpoints do not exist. A scenario written against paths that do not exist would be invented and prove nothing.
- **Concurrency correctness is not a k6 job.** The "no overlapping blocking occupancy under parallel hold attempts" exit criterion (ADR-014) belongs in Go integration tests with a real database, where the invariant can be asserted. k6 measures latency and error rates under load.

## 3. Targets (none are approved)
`T1-REQ-024` §5 lists **[PROPOSED]** indicators: booking write p95 500 ms (excluding provider time) and search p95 800 ms. Open decisions DR-22 and REQ-024 OD-2/OD-3 say alert thresholds are set after a baseline load test and that venue count, concurrency and campaign peaks are not yet known. So:
- The first runs **record** p50, p95, p99, error rate and database saturation. They do not gate a merge (`DR-52-QA-CI-PROPOSAL.md` §5).
- Thresholds in the script stay disabled until DR-22 approves numbers; the lines are shown commented out for that reason.
- The load model (`TEST_STRATEGY.md`: realistic venue, court, search and booking distribution, with evening and weekend bursts) cannot be written until OD-3 supplies venue counts and peaks. Do not invent them.

## 4. Draft script (`loadtest/health.js`, not created)
```js
import http from "k6/http";
import { check } from "k6";

const BASE = __ENV.BASE_URL || "http://127.0.0.1:8080"; // local stack only; see §5

export const options = {
  scenarios: {
    baseline: { executor: "constant-arrival-rate", rate: 20, timeUnit: "1s", duration: "1m", preAllocatedVUs: 20 },
  },
  // thresholds: { http_req_failed: ["rate<0.01"], http_req_duration: ["p(95)<500"] }, // enable only after DR-22
};

export default function () {
  const res = http.get(`${BASE}/readyz`);
  check(res, { "status is 200": (r) => r.status === 200 });
}
```
The port is the default `API_ADDR` of `127.0.0.1:8080` in `backend/internal/platform/config/config.go`; the rate is a placeholder to be set from a measured baseline, not from this draft. Scripts live in a new `loadtest/` directory (JavaScript run by k6's own runtime, not by Node; ESLint and Vitest must ignore it).

## 5. Safety rules for any run
- Run only against a local or CI stack with synthetic data. Never against staging with real provider credentials, and never against production.
- Use the mock payment adapter only; a load test must not call a real provider (`TEST_STRATEGY.md`).
- Do not put credentials in scripts; pass them through environment variables and keep them out of reports and logs.
- A load run on a developer laptop measures that laptop. Quote results only with the machine, versions and data size, and do not use them as capacity numbers.

## 6. After approval, in order
1. Legal view on AGPL-3.0 for use as an external test tool; owner approves the download.
2. Download, verify the checksum, pin the version in a change record.
3. Add `loadtest/health.js`, run it against the local stack, and record the numbers with machine and versions in a new dated results note (never inside this draft).
4. Add real scenarios when search and booking endpoints exist; set thresholds only after DR-22 approves numbers.
5. Add a nightly CI job (not in `check.sh`) once a CI platform exists.

## Approval
Approver: ______ Date: ______ Decision: ______ (tool and licence, download, first-run scope)
