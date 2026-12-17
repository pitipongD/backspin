# Phase 1 slice 37 (Troops): unread count and read-all for notifications — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A player can read how many notifications are unread and mark all of them read in one call.

**Architecture:** Two routes in `notification_routes.go`, both in the customer database role (row policy gives the owner filter; `UPDATE (read_at)` is already granted). The POST goes through the slice 33 replay wrapper. No migration.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18, stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice37-notification-unread-design.md` (approved: stacked on the slice 35 branch, no migration, routes and boundary as written there).

## Global Constraints
- No migration, role, grant or dependency; stop and ask if anything needs a schema or grant change.
- T1-AC-066: no `user_id`, `organization_id` in any response. A mutating contract operation declares 409 or 422.
- Tests first and watched red; negative controls restored and diff-checked; `bash scripts/check.sh` exit 0; nothing committed or pushed until the user says so.

## Review Focus
- Another player's unread rows are neither counted nor marked (two players with unread rows in the same test): Task 1.
- A retry of read-all with the same key returns the first answer (`marked: 2`), while a new key marks nothing (`marked: 0`): Task 1.
- Rows already read keep their first read time through read-all: Task 1.
- A staff token acts only on that user's own notifications as a player: Task 1.
- The completeness test of slice 33 passes (the new POST is wrapped) and the contract test accepts the new operations: Task 2.

---

### Task 1: the two routes

**Files:**
- Modify: `backend/internal/platform/httpapi/notification_routes.go` (two routes; the POST wrapped with `idempotent(a, "POST", path, h)` the way the player write routes wrap theirs)
- Test: `backend/internal/platform/httpapi/notification_integration_test.go` (add tests; reuse `playerWorld.notify(t, user, key, ago)` and the existing list helper)

**Interfaces:**
- Produces: `GET /api/v1/me/notifications/unread-count` answering `{"unread": <int>}`; `POST /api/v1/me/notifications/read-all` answering `{"marked": <int>}`; the POST registered in `routes` as `"POST /api/v1/me/notifications/read-all"` and recorded by `idempotent` as wrapped.

- [ ] **Step 1: Write failing tests** `TestNotifications_UnreadCountIsExactAndOwnRowsOnly` (a player with 3 unread and 1 read gets 3; a second player with 2 unread gets 2; a player with none gets 0; 60 unread rows give 60, past the list limit of 50), `TestNotifications_ReadAllMarksOnlyTheCallersUnread` (answer `marked` equals the caller's unread count; the other player's rows still unread; count afterwards 0), `TestNotifications_ReadAllKeepsTheFirstReadTime` (read one row first, read-all, that row's `read_at` unchanged, compared at second precision), `TestNotifications_ReadAllSecondCallMarksZero` (new key, `marked: 0`), `TestNotifications_ReadAllRetryWithTheSameKeyReplaysTheFirstAnswer` (`marked: 2` twice with one key, a third call with a new key `marked: 0`), `TestNotifications_NewRoutesNeedASignedInUserAndReadAllAKey` (no token 401 on both; missing or malformed key 400 on read-all), `TestNotifications_NewRoutesHoldNoUserOrOrganizationFields` (bodies contain none of `user_id`, `organization_id`, `email`).
- [ ] **Step 2: Run** `cd backend && go test -p 1 -count=1 ./internal/platform/httpapi -run 'TestNotifications_(UnreadCount|ReadAll|NewRoutes)'`. Expected: FAIL (404 route).
- [ ] **Step 3: Implement** both routes in `registerNotificationRoutes`. Count: `SELECT count(*) FROM notifications WHERE read_at IS NULL`. Read all: `UPDATE notifications SET read_at = $1 WHERE read_at IS NULL` with `a.now()`, answer the row count. Both under `Authenticator` and `WithCustomerTx`; the POST wrapped and keyed like the other POST routes (the wrapper checks the key).
- [ ] **Step 4: Run** the new tests, then `go test -p 1 -count=1 ./internal/platform/httpapi ./internal/contract`. Expected: the new tests PASS; `TestIdempotent_EveryMutatingRouteIsWrappedOrExempt` stays green; the contract test may fail for the new undocumented routes, which Task 2 fixes (record it).
- [ ] **Step 5: Controls**, each restored and diff-checked: count without the `read_at IS NULL` filter; update without the `read_at IS NULL` filter (fails the first-read-time test); the POST not wrapped (the retry test and the slice 33 completeness test fail); `COALESCE` replaced by a fresh time on read rows; the count capped at 50.

### Task 2: contract, records, gate

**Files:**
- Modify: `contracts/openapi/openapi-v1.json`, `CHANGELOG.md`, `docs/SECURITY/AUTHORIZATION_MATRIX.md`, `docs/OPERATIONS/PHASE_1_BACKLOG.md`, `docs/OPERATIONS/PHASE_1_GATE_STATUS.md`, `docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md`
- Create: `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-37-waiver-extension.md` (Extension 37; no migration, role or grant), `docs/OPERATIONS/PHASE_1_SLICE_37_HANDOFF.md`

**Interfaces:**
- Consumes: Task 1 routes. Produces: operations `getUnreadNotificationCount` (200, 401, default) and `markAllNotificationsRead` (200, 400 if the other POST operations declare it, 401, 422, default), both `x-implemented: true`, response schemas `{unread: integer}` and `{marked: integer}`.

- [ ] **Step 1: Contract** operations as above, modelled on `/me/notifications/{id}/read` for the key header and the 422 note. Run `go test -p 1 -count=1 ./internal/contract ./internal/platform/httpapi`. Expected: PASS.
- [ ] **Step 2: Records:** change record (what, why, impact: a count over a player's own rows, no cap, grows until a cleanup exists; follow-up: cleanup and retention), pointer line after the "Extension 36" line, backlog and gate rows, changelog bullet before the slice 35 bullet, status line in the authorization matrix, handoff (stacked on 35 and the chain; self-review; controls with any not pinned; limits).
- [ ] **Step 3: Gate:** `gofmt -l backend` empty; full `go test -race -p 1 -count=1 -v ./...` (base 580, none skipped); `-count=5 -race` on httpapi and contract; `bash scripts/check.sh` exit 0; self-review; `wrap_up` asking to commit slice 37.
