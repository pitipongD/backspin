# DR-52 draft: end-to-end and accessibility tests (Playwright and axe)

**Status:** Draft written 2026-12-02, following `DR-52-QA-CI-PROPOSAL.md` §2 and `DR-52-FRONTEND-LINT-TEST-DRAFT.md`. Nothing was installed or run, and no file outside `docs/` and `CHANGELOG.md` was changed. Adding these tools means new dev dependencies and a browser download, which need the owner's approval (`CLAUDE.md`). The code below is a proposal that has not been executed.

## 1. Version check (npm registry, 2026-12-02; read-only `npm view`)
| Package | Latest | Notes |
|---|---|---|
| `@playwright/test` | 1.65.2 | Node `>=20` (Node 26.13.1 fits). Bundles the test runner; browsers are downloaded separately |
| `@axe-core/playwright` | 4.14.1 | Peer `playwright-core >= 1.0.0`; depends on `axe-core ~4.14.1` |
| `axe-core` | 4.14.1 | Pulled in by the line above |

Not checked: Playwright's browser build compatibility with this macOS version and with the CI runner image; interaction with Vite 8.4.0 beyond the standard dev server and `vite preview`.

## 2. What these tools can and cannot prove
- **Playwright** can drive real browsers at fixed viewports and check that the booking journey completes, that there is no horizontal scroll (REQ-023 T1-AC-070), and that a disconnect during checkout recovers server state without a duplicate submit (T1-AC-071, with the network set offline in the test).
- **axe-core** finds a subset of WCAG 2.2 A and AA failures automatically (missing names, contrast, ARIA misuse and similar). Automated checks do not replace T1-AC-189, which also mentions screen reader and keyboard or switch access. A passing axe run is evidence for part of it, not for the whole criterion. Record that wording in test names and reports so a green run is not read as "WCAG 2.2 AA met".
- There is no native app (dropped 2026-12-14); push and deep links on devices are out of scope.

## 3. Decisions needed first
1. **Approve the dependencies and the browser download.** `npx playwright install` downloads browser binaries from an external source (several hundred megabytes). The owner should approve the source, the browsers to install (suggest Chromium first, WebKit later for iOS Safari coverage) and the CI cache.
2. **Supported viewports and browsers.** REQ-023 OD-2 (minimum supported OS and browser versions) is open. Until it is decided the draft uses two placeholders only: a 375 x 812 phone and a 1280 x 800 desktop. Do not treat them as approved.
3. **When to start.** `frontend/src/App.tsx` is a skeleton with no real screens. The suite should start with the first real screen (search or venue page), not before; a test of the skeleton would prove nothing about any AC.
4. **Test environment.** Tests must run against a local stack with synthetic data and the mock payment adapter only (`TEST_STRATEGY.md`); no real provider, no production data.

## 4. Draft configuration (not created)
`frontend/playwright.config.ts`:
```ts
import { defineConfig, devices } from "@playwright/test";

export default defineConfig({
  testDir: "./e2e",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0, // a retry hides a flaky test; see TEST_STRATEGY.md on flaky tests
  reporter: [["list"], ["html", { open: "never" }]],
  use: { baseURL: "http://127.0.0.1:5173", trace: "retain-on-failure" },
  projects: [
    { name: "mobile-placeholder", use: { ...devices["Pixel 5"], viewport: { width: 375, height: 812 } } },
    { name: "desktop-placeholder", use: { viewport: { width: 1280, height: 800 } } },
  ],
  webServer: { command: "npm run dev", url: "http://127.0.0.1:5173", reuseExistingServer: !process.env.CI },
});
```
The dev server already binds to 127.0.0.1:5173 (`vite.config.ts`). Draft scripts: `"e2e": "playwright test"`. Unit tests (Vitest) and e2e tests must stay in separate folders (`src/**/*.test.*` versus `e2e/**`) so neither runner picks up the other's files. `playwright-report/` and `test-results/` must be added to `.gitignore`.

## 5. Draft test shapes
Accessibility check helper (`e2e/a11y.ts`):
```ts
import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";

export async function expectNoAxeViolations(page: Page) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"])
    .analyze();
  // Automated rules only; this is part evidence for T1-AC-189, not the whole criterion.
  if (results.violations.length > 0) {
    throw new Error(results.violations.map((v) => `${v.id}: ${v.help} (${v.nodes.length})`).join("\n"));
  }
}
```
Example tests (only once the screens exist; tags follow `scripts/check-traceability`, which currently scans only `*.test.ts(x)`, `*.spec.ts(x)` and SQL files under `tests/`, so `e2e/*.spec.ts` is found):
```ts
test("@T1-AC-070 core booking flow has no horizontal scroll (mobile viewport)", async ({ page }) => {
  await page.goto("/");
  // ...walk the flow...
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
  expect(overflow).toBe(false);
});

test("@T1-AC-189 search page has no automated WCAG 2.2 AA violations", async ({ page }) => {
  await page.goto("/search");
  await expectNoAxeViolations(page);
});
```
Do not tag the tests before the flow they cover exists: a tag on a test that checks nothing would make `check-traceability` pass falsely. The reachable gap is T1-AC-189: tag it only on tests that do part of its work, and keep the screen reader and keyboard portion as a recorded manual check until the owner decides how it is evidenced.

## 6. CI and cost
Run in the nightly stage (`DR-52-QA-CI-PROPOSAL.md` §4), plus a short smoke subset on pull requests that touch `frontend/`. Cache the browser download by Playwright version. Upload the HTML report and traces as CI artefacts only; they must not contain real personal data (synthetic data rule).

## 7. After approval, in order
1. Add the two dev dependencies and install one browser (Chromium).
2. Add `playwright.config.ts`, `e2e/a11y.ts`, ignore rules and the `e2e` script.
3. Write the first test against the first real screen; run it and a negative control (a deliberate violation must fail it).
4. Add the e2e step to CI and a note in `scripts/README.md`. `check.sh` stays fast and does not run e2e.

## Approval
Approver: ______ Date: ______ Decision: ______ (dependencies, browser download, placeholder viewports)
