# Frontend workspace

React + TypeScript web application. Use feature-based structure, strict TypeScript, accessible design-system components, route-level authorization UX and API types derived from OpenAPI.

Suggested directories:
`src/app`, `src/features`, `src/components`, `src/design-system`, `src/lib`, `src/api`, `src/routes`, `src/i18n`, `src/test`.

Do not implement business authorization solely in the UI. Server APIs remain authoritative.


## Commands (draft skeleton)
`npm install`, `npm run typecheck`, `npm run build`, `npm run dev` (127.0.0.1:5173). Dependencies are pinned exactly in `package.json`; adding one needs approval (CLAUDE.md). Strings go through `src/i18n/th.ts` resource keys. No linter or unit-test framework is installed yet (ADR-015 / DR-52).
