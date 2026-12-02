# DR-52 draft: frontend lint (ESLint) and unit tests (Vitest)

**Status:** Draft written 2026-12-02 as a follow-up to `DR-52-QA-CI-PROPOSAL.md` §2. Nothing was installed and no repository file under `frontend/` was changed. Adding these tools means new dev dependencies, which need the owner's approval (`CLAUDE.md`). The configuration below is a proposal to be applied only after approval and checked by actually running it.

## 1. Version and compatibility check (npm registry, 2026-12-02; read-only `npm view`)
| Package | Latest | Compatibility with this repo (TypeScript 7.0.2, Vite 8.4.0, React 19.3.1, Node 26.13.1) |
|---|---|---|
| `eslint` | 10.16.0 | Node range not checked beyond the registry; a Node 26 install is expected to be fine |
| `@eslint/js` | 10.0.1 | Matches ESLint 10 |
| `typescript-eslint` | 8.74.0 | **Conflict:** peer `typescript` is `>=4.8.4 <6.1.0`; the repo pins TypeScript 7.0.2. Its parser uses the TypeScript JavaScript API, whose availability and behaviour in TypeScript 7 was not verified |
| `eslint-plugin-react-hooks` | 7.1.1 | Peer `eslint` includes ^10 |
| `eslint-plugin-jsx-a11y` | 6.10.2 | **Conflict:** peer `eslint` stops at ^9; ESLint 10 is not listed |
| `globals` | 17.15.0 | No peer constraints checked |
| `vitest` | 5.1.2 | Peer `vite` ^6.4 \|\| ^7 \|\| ^8 (repo has 8.4.0); engines `^22.12 \|\| ^24 \|\| >=26` (Node 26 fits) |
| `@vitest/coverage-v8` | 5.1.2 | Must match the Vitest version exactly |
| `jsdom` | 31.0.1 | Not checked against Vitest 5 beyond the registry |
| `@testing-library/react` | 16.3.3 | Peers react and react-dom ^18 \|\| ^19 (fits); also needs `@testing-library/dom` ^10 |
| `@testing-library/jest-dom` | 8.0.0 | Not checked |
| `@testing-library/user-event` | 14.6.14 | Not checked |

## 2. Decisions needed before anything is added
1. **ESLint and TypeScript 7.** The official TypeScript parser plugin does not declare support for TypeScript 7.0.2. Options:
   - **A (recommended to try first):** install ESLint and `typescript-eslint` anyway, use the non-type-aware rule set, and run it. If it works, record that it is outside the declared peer range and add a CI step that fails loudly when it breaks. Needs `npm install --legacy-peer-deps` or an `overrides` entry, both of which hide a real warning, so the owner should accept that explicitly.
   - **B:** add a second, older `typescript` (below 6.1) used only by ESLint, while the build keeps 7.0.2. Two compilers in one project is confusing and costs maintenance.
   - **C:** wait for a `typescript-eslint` release that supports TypeScript 7 and rely on `tsc --noEmit` (already in the build) meanwhile. No new dependency, and no lint rules for React hooks or accessibility yet.
2. **Accessibility lint.** `eslint-plugin-jsx-a11y` does not list ESLint 10. Either pin ESLint to 9 (which `typescript-eslint` and the jsx-a11y plugin both list) or skip the plugin and rely on Playwright with axe (REQ-023 T1-AC-189) later.
3. **Approve the dev dependency list** in §3 and §4.

If option A or B is chosen with ESLint 9 instead of 10, the packages in §3 are the same except `eslint` and `@eslint/js`, which must be the 9.x line (version to be looked up at install time).

## 3. Draft ESLint configuration (`frontend/eslint.config.js`, not created)
```js
import js from "@eslint/js";
import globals from "globals";
import reactHooks from "eslint-plugin-react-hooks";
import tseslint from "typescript-eslint";

export default tseslint.config(
  { ignores: ["dist", "node_modules", "coverage"] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    files: ["src/**/*.{ts,tsx}"],
    languageOptions: { globals: globals.browser },
    plugins: { "react-hooks": reactHooks },
    rules: {
      ...reactHooks.configs.recommended.rules,
      "no-console": "error",
      "@typescript-eslint/no-explicit-any": "error",
      "@typescript-eslint/consistent-type-imports": "error",
    },
  },
  {
    // Thai text must come from resource keys (src/i18n), not literals in components.
    files: ["src/**/*.tsx"],
    ignores: ["src/**/*.test.tsx"],
    rules: { "no-restricted-syntax": ["warn", { selector: "JSXText[value=/[\\u0E00-\\u0E7F]/]", message: "Use a resource key from src/i18n." }] },
  },
);
```
Draft `package.json` additions: script `"lint": "eslint ."`; dev dependencies `eslint`, `@eslint/js`, `typescript-eslint`, `eslint-plugin-react-hooks`, `globals`. Versions must be pinned exactly, as the existing dependencies are.

## 4. Draft Vitest configuration
`frontend/vitest.config.ts` (not created); separate from `vite.config.ts` so the build config stays unchanged:
```ts
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  test: {
    environment: "jsdom",
    include: ["src/**/*.test.{ts,tsx}"],
    setupFiles: ["./src/test/setup.ts"],
    restoreMocks: true,
    coverage: { provider: "v8", reporter: ["text", "lcov"], include: ["src/**"] },
  },
});
```
`src/test/setup.ts` would import `@testing-library/jest-dom/vitest` and nothing else. Draft scripts: `"test": "vitest run"`, `"test:coverage": "vitest run --coverage"`. Dev dependencies: `vitest`, `@vitest/coverage-v8`, `jsdom`, `@testing-library/react`, `@testing-library/dom`, `@testing-library/jest-dom`, `@testing-library/user-event`. `tsconfig.json` would need `"types": ["vite/client", "vitest/globals"]` only if globals are enabled; the draft avoids that by importing `describe`, `it` and `expect` explicitly, and adds `src/test` to `include` through the existing `src` entry.

Conventions for tests, from `TEST_STRATEGY.md`:
- Name or comment each test with the AC IDs it verifies, for example `it("@T1-AC-189 booking flow is operable by keyboard", ...)`, so `scripts/check-traceability` finds it. The script already scans `*.test.ts` and `*.test.tsx` under `frontend/`.
- Synthetic data only; inject the clock (`vi.useFakeTimers()`); no dependence on test order.
- Thai text is asserted through the resource key table, not by hard-coding strings, so a copy change does not break tests.

## 5. First tests to write after approval (small, real)
1. The i18n table has no duplicate or empty keys and every key used by `App.tsx` exists (no AC tag; a hygiene test).
2. `App` renders the Thai title from the resource table.
Anything tagged with an AC waits for the feature that the AC describes; the draft does not tag these two tests, because no existing AC covers them.

## 6. Wiring into `scripts/check.sh` after approval
Add `npm run --silent lint` and `npm test --silent` to the frontend section, before the audit step, and make CI call `check.sh` so local and CI runs cannot diverge. This was not done and the commands above have not been run.

## Approval
Approver: ______ Date: ______ Decision: ______ (including the choice among options A, B and C)
