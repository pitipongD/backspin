# Phase 1 Slice 33: Idempotent Replay for Write Routes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans (inline, "Native"). Steps use checkbox (`- [ ]`) syntax. **No commit steps**: the user commits, pushes and opens the PR only when told ("commit สไลซ์ 33", "เปิด PR สไลซ์ 33").

**Goal:** A retry of a keyed write with the same key and the same request returns the first 2xx answer byte for byte and changes nothing; the same key with another request is 422 `IDEMPOTENCY_KEY_REUSED`.

**Architecture:** One new table `idempotent_responses` (migration 0025) and one wrapper `idempotent(...)` in `internal/platform/httpapi` applied at route registration, after authentication and the function guard. The wrapper holds a per-key advisory lock in its own short transaction while the handler runs in its own transactions, and stores 2xx answers.

**Tech Stack:** Go 1.27.4, Fiber v3, pgx v5, PostgreSQL 18; stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-31-phase1-slice33-idempotent-replay-design.md` (approved: "อนุมัติ ทั้งสามข้อตามที่เสนอ").

## Global Constraints
- One migration only (0025), `backspin_app` INSERT and SELECT only, no UPDATE or DELETE, no new role, no grant on any other table. Any other schema change, new role or grant: stop and ask.
- No new dependency or external service. No change to what any route does the first time.
- Only 2xx answers are stored. No expiry and no cleanup job in this slice.
- Request bodies and responses must not carry `organization_id` or `user_id` fields that are not already in the contract (T1-AC-066 test); the new table is never exposed by a route.
- Tests first and watched red; negative controls restored from a scratchpad backup and diff-checked; `scripts/check.sh` exit 0 and the full `go test -race -p 1 -count=1 -v ./...` run before wrap-up (base is 546 tests; confirm none skipped). Only one database-using run at a time.
- Reply to the user in Thai; no commit, push or PR until told; no subagents.

## Review Focus
1. Same key sent to a different route or path (another booking id) by the same user: 422, not a second effect (Task 2 test).
2. Two requests with the same key at the same moment: one effect, both get the same answer (Task 4 test).
3. A failed first request (4xx) with a key, then a corrected request with the same key: the corrected one runs (Task 4 test).
4. Another user sending the same key: runs on their own, never sees the first user's answer (Task 4 test).
5. The guard still runs on a retry: a caller whose permission was removed gets 403, not the stored answer (Task 4 test; the wrapper sits after the guard).
6. Key row and stored answer must not make the hold route (which has its own idempotency in `booking.Create`) or mark-read behave differently (Task 3 completeness test lists them as exempt).

## File map
- Create `backend/migrations/0025_idempotent_responses.sql`, `backend/tests/sql/rls_idempotent_responses_test.sql`.
- Modify `backend/tests/sql/rls_customer_test.sql` (denied list), `backend/tests/sql/rls_customer_actor_test.sql` (deny_all list). (Slice 32 showed `check.sh` fails if a new RLS table is missing from these completeness lists.)
- Create `backend/internal/platform/httpapi/idempotent.go`, `idempotent_integration_test.go`.
- Modify `blackout_routes.go`, `player_write_routes.go`, `staff_routes.go` (wrap at registration), `domain_errors.go` only if the 422 row needs the wrapper's error (it reuses `booking.ErrIdempotencyMismatch` mapping: write the 422 directly with the same code, no new row).
- Modify `contracts/openapi/openapi-v1.json` and docs (Task 5).

---

### Task 1: Migration 0025 and its SQL tests

**Files:** Create `migrations/0025_idempotent_responses.sql`, `tests/sql/rls_idempotent_responses_test.sql`; Modify the two completeness SQL tests.

**Interfaces:**
- Produces: table `idempotent_responses(id uuid pk default gen_random_uuid(), actor_id uuid not null references users(id) on delete cascade, key_hash text not null, scope text not null, request_hash text not null, status smallint not null check (status between 200 and 299), body bytea not null, created_at timestamptz not null default now())`, `UNIQUE (actor_id, key_hash)`. RLS enabled and forced; policies `idempotent_responses_select` and `idempotent_responses_insert` TO `backspin_app` with `actor_id = app.current_user_id()`; restrictive policy `idempotent_responses_customer_actor_all` FOR ALL TO `backspin_app` (denied while `app.current_actor() = 'customer'`, as in 0024). Grants: SELECT, INSERT to `backspin_app` only.

- [ ] **Step 1: Write `rls_idempotent_responses_test.sql`** (style of `rls_notifications_test.sql`): as owner, constraints (status 199 and 300 refused; duplicate `(actor_id, key_hash)` refused); as `backspin_app` with `app.user_id` set: insert and select own row; another user's row invisible; insert with another `actor_id` refused (42501); UPDATE and DELETE refused; no `app.user_id`: no rows; the `backspin_worker` and `backspin_customer` roles have no access; in actor mode (`app.actor = 'customer'`) insert and select refused.
- [ ] **Step 2:** Run `bash scripts/db.sh psql < tests/sql/rls_idempotent_responses_test.sql`. Expected: FAIL, relation does not exist.
- [ ] **Step 3: Write the migration** per the Interfaces block; add `idempotent_responses` to the `denied` list of `rls_customer_test.sql` and to the `deny_all` list of `rls_customer_actor_test.sql`.
- [ ] **Step 4:** `bash scripts/db.sh migrate` then `bash scripts/db.sh test`. Expected: all SQL files pass, including the new one.
- [ ] **Step 5: Controls** (apply by hand with `scripts/db.sh psql`, restore, re-verify): `GRANT UPDATE` to app; select policy `USING (true)`; insert `WITH CHECK (true)`; `GRANT SELECT` to worker. Each must fail the new test; record any that do not.

### Task 2: The wrapper, applied to the blackout routes

**Files:** Create `idempotent.go`, `idempotent_integration_test.go`; Modify `blackout_routes.go`.

**Interfaces:**
- Produces: `func idempotent(a *AuthOptions, routes map[string]bool, h fiber.Handler) fiber.Handler`. Behavior: key shape invalid → `idempotencyKey(c)` answer (400); principal from `PrincipalOf`; transaction `a.Pool.WithTenantTx(ctx, database.TenantContext{UserID: p.UserID}, ...)` (no organizations needed); inside it `pg_advisory_xact_lock(hashtextextended(actor || ':' || key_hash, 0))`; `SELECT scope, request_hash, status, body FROM idempotent_responses WHERE actor_id = $1 AND key_hash = $2`; found with same request hash → set status, `Content-Type: application/json`, header `Idempotent-Replay: true`, body bytes, no handler call; found with another request hash → 422 `IDEMPOTENCY_KEY_REUSED` through `writeError` or the same helper the 422 domain error uses; not found → call `h(c)`, and if it returned nil and the status is 2xx insert the row (`key_hash` and `request_hash` are hex SHA-256 of the key and of `method|path|body`; `scope` is `c.Route().Path`), commit, return. A handler error or non-2xx stores nothing. It records `routes["IDEMPOTENT "+method+" "+path]` is NOT possible at wrap time without the path, so the signature takes it: use `idempotent(a, routes, method, path string, h fiber.Handler)` and set `routes["IDEMPOTENT "+method+" "+path] = true`.
- Consumes: `blackoutWorld`, `w.sendBlackout`, `spanBody`, `blackoutsPath`, `wantError` from earlier slices' tests.

- [ ] **Step 1: Write tests** in `idempotent_integration_test.go` (names and assertions):
  - `TestIdempotent_RetryOfABlackoutReturnsTheFirstAnswerAndWritesNothingMore`: same key and body twice; both 201; bodies byte-equal; second has `Idempotent-Replay: true`, first has not; `court_blackouts` count for the court is 1; one `idempotent_responses` row.
  - `TestIdempotent_SameKeyWithAnotherBodyIs422KeyReused`: second body differs; 422 `IDEMPOTENCY_KEY_REUSED`; still one blackout.
  - `TestIdempotent_SameKeyOnAnotherRouteIs422KeyReused`: create a blackout with key K, then lift (or create on another court) with K; 422; nothing changed. (Review Focus 1)
- [ ] **Step 2:** Run `go test -p 1 -count=1 ./internal/platform/httpapi -run TestIdempotent`. Expected: FAIL (second call makes a second blackout, no header).
- [ ] **Step 3: Implement `idempotent` and wrap the two blackout handlers at registration.**
- [ ] **Step 4:** Same command. Expected: PASS.
- [ ] **Step 5: Controls** (backup `idempotent.go` and `blackout_routes.go` to the scratchpad; restore with `diff`): lookup skipped; request hash ignored (compare key only); header not set; store skipped; insert before the handler succeeded (stores failures — pinned by Task 4's failure test, rerun then). Each must fail a named test.

### Task 3: Wrap the player and staff routes; completeness

**Files:** Modify `player_write_routes.go`, `staff_routes.go`; extend `idempotent_integration_test.go`.

**Interfaces:**
- Consumes: `idempotent(a, routes, method, path, h)` from Task 2.
- Produces: every `POST` route registered through `add` in `registerPlayerWriteRoutes` and `writes` is wrapped, except `POST /api/v1/booking-holds` (own idempotency in `booking.Create`) and `POST /api/v1/me/notifications/:id/read` (harmless to repeat) and `/api/v1/auth/*`. The wrapper goes innermost: `Authenticator`, then the guard (`StaffOrPlayer` or `RequireFunctionFor`), then `idempotent(h)`.

- [ ] **Step 1: Write tests:**
  - `TestIdempotent_EveryMutatingRouteIsWrappedOrExempt`: build the server from the staff and player test worlds, iterate `routes` keys beginning `POST `, and require `routes["IDEMPOTENT "+key[5:]]` unless the path is the hold, mark-read or begins `/api/v1/auth/`. A new unwrapped route fails with its name.
  - `TestIdempotent_RetryOfAPlayerCancelReplaysTheFirstAnswer` (player, actor mode): cancel with key K twice; same body bytes; one `booking.cancelled` outbox event and one refund row.
  - `TestIdempotent_RetryOfAStaffRescheduleOrCheckInReplays` (staff, tenant mode): pick check-in on a confirmed booking: second call replays instead of answering the 409 an honest second check-in gives.
- [ ] **Step 2:** Run. Expected: the completeness test FAILS naming the unwrapped routes; the other two fail on the second call.
- [ ] **Step 3: Wrap the routes** at the two `add` helpers (and `blackout` is already done).
- [ ] **Step 4:** Run the `TestIdempotent` tests and then the whole `httpapi` package. Expected: PASS (existing tests that deliberately repeat a key with the same body on a covered route and expected a second effect or an error must be adapted: list each in the handoff).
- [ ] **Step 5: Controls:** remove the wrap from one staff and one player route: the completeness test must name each.

### Task 4: Concurrency, failures, other users, guard

**Files:** extend `idempotent_integration_test.go`.

- [ ] **Step 1: Write tests:**
  - `TestIdempotent_TwoSimultaneousRequestsWithTheSameKeyHaveOneEffect`: 8 goroutines send the same blackout create; all 201 with equal bodies; exactly one blackout; exactly one response without the replay header. Run under `-race -count=5` later.
  - `TestIdempotent_AFailedFirstRequestIsNotStored`: a request that returns 422 (invalid body) with key K, then a valid request with K: 201; no row stored for the first.
  - `TestIdempotent_AnotherUserWithTheSameKeyRunsOnTheirOwn`: two staff or two players, same key, each effect happens once; neither body contains the other's data.
  - `TestIdempotent_APermissionRemovedBetweenTryAndRetryIs403NotAReplay`: success with K, remove the function from the membership, retry: 403 and a denial event, no stored body in the answer.
  - `TestIdempotent_ThePoolNeedsASpareConnection`: only if `testdb` can build the app pool with a small maximum; otherwise record in the handoff as not pinned (the wrapper's transaction holds one connection while the handler uses another).
- [ ] **Step 2:** Run. Expected: the concurrency test FAILS before the lock exists only if the lock is missing; with Task 2's implementation they should PASS. If any pass at once, run the control below before trusting it.
- [ ] **Step 3: Controls:** remove the advisory lock (concurrency test must fail with more than one blackout or a duplicate-key error); store non-2xx too (failure test); lookup by `(actor)` without key hash is not meaningful; move the wrap before the guard (403 test must fail). Record any not pinned.

### Task 5: Contract, records, gate, self-review

- [ ] **Step 1: Contract.** For each covered operation add response header `Idempotent-Replay` (string, "true" on a replay) to the 2xx responses, and 422 where missing, description `IDEMPOTENCY_KEY_REUSED`; keep `x-domain-errors` equal to the table. Run `go test ./internal/contract ./internal/platform/httpapi`.
- [ ] **Step 2: Records.** Change record `docs/OPERATIONS/CHANGE_RECORDS/2026-12-31-phase-1-slice-33-waiver-extension.md` (Extension 34: migration 0025 and its grants named, no new role, crash window stated); pointer line in `2026-11-30-phase-1-entry-gates-waiver.md`; rows in `PHASE_1_BACKLOG.md` (before "3, 4 (identity, authorization)") and `PHASE_1_GATE_STATUS.md` (before "Traceability"); `CHANGELOG.md` bullet (before the slice 32 bullet); status line in `docs/SECURITY/AUTHORIZATION_MATRIX.md` only if a permission rule changed (otherwise none); handoff `docs/OPERATIONS/PHASE_1_SLICE_33_HANDOFF.md`: migration applied to the local database only, stacked on 34/36/37, self-review only, the crash window, the held-connection requirement, no expiry or cleanup, adapted tests, controls incl. unpinned ones, hold and mark-read exempt.
- [ ] **Step 3: Gate.** `gofmt -l backend` empty; `bash scripts/check.sh` exit 0; full `go test -race -p 1 -count=1 -v ./...` (count against 546, none skipped); `-count=5 -race` on `./internal/platform/httpapi ./internal/contract`.
- [ ] **Step 4: Self-review** of the diff against Review Focus; state honestly it is a self-review.
- [ ] **Step 5:** `mcp__ccd_turn__wrap_up` asking "commit สไลซ์ 33"; no commit, push or PR.
