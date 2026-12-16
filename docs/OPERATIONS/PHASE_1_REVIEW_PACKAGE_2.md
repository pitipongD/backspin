# Phase 1 review package 2 (slices 27 to 35, pull requests 32 to 40)

**Status:** Draft, 2026-12-31, written on branch `phase1-slice36-review-package`, cut from `main` at `9681564`. Facts were gathered with the commands in section 7 on that date. This package follows `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE.md` (slices 9 to 25), which is on `main`.

## 1. Read this first

**The author of this package is the author of the code, and is not the reviewer.** Everything below is one model's account of its own work, over nine slices, in one repository, with no other person or model having read any of it. Each handoff note says so. This package is a map for an independent reviewer and for the owner who decides the merge order. It does not say that anything is correct, safe or finished, and it must not be read as saying so.

What it contains: the real shape of the nine branches, measured conflicts between them, the result of merging all of them into one throw-away tree and running the suite there, where the risk is, how to try to break each risky area with tests that already exist, everything the handoffs list as unverified or unbuilt, and questions for you. What it does not contain: findings. A finding is your output. The one thing that came out of the integration trial (section 8) is a measured result, not a judgement.

Terms: **slice** is one unit of work (one branch, one pull request, one handoff note); **tenant** is an organization whose rows other organizations must never see (ADR-013); **function** is a named permission such as `bookings.manage`; **guard** is the middleware that checks a function; **actor mode** is the database session setting `app.actor = 'customer'` that switches on restrictive policies for player writes; **outbox** is the table of events the worker delivers at least once (ADR-007); **replay** is the stored response returned for a repeated `Idempotency-Key` (slice 33).

## 2. The real stack

The nine branches are **not one stack**. Four hang from `main` on their own; six form a chain.

| Slice | Pull request | Base | Own commits | Own files (insertions / deletions) | Migration | Tests added (top-level) | What it is |
|---|---|---|---|---|---|---|---|
| 27 | 32 | `main` | 1 | 22 (2150 / 11) | none | 27 | court setup routes: create, edit, status, operating hours |
| 28 | 33 | `main` | 1 | 25 (2207 / 7) | none | about 22 (see 5) | price rule and cancellation policy routes |
| 29 | 34 | `main` | 1 | 23 (1565 / 25) | 0023 | 15 | blackout routes (close, list, lift), lift columns and one-way trigger |
| 30 | 35 | `main` | 1 | 23 (2534 / 8) | none | 22 | venue setup routes (create, edit, submit, publish, unpublish) |
| 31 | 36 | slice 29 | 1 | 18 (1004 / 10) | none | 18 | cancel the bookings inside a closure |
| 32 | 37 | slice 31 | 1 | 26 (1310 / 9) | 0024 | 19 | in-app notifications for players (outbox consumers) |
| 33 | 38 | slice 32 | 1 | 22 (884 / 27) | 0025 | 10 | idempotent replay for write routes |
| 34 | 39 | slice 33 | 1 | 14 (958 / 1) | none | 11 | staff work queues (bookings of the day, payment queue), read only |
| 35 | 40 | slice 34 | 1 | 19 (735 / 6) | 0026 | 13 | slip-rejected notice and the player's payment read |

Pull requests 30 and 31 are documentation branches and are out of scope. Source: `gh pr list`, `git diff --shortstat <base>...<branch>`, the handoff of each slice (section 7).

**Pull requests 11 to 26 are open on GitHub but their code is already in `main`.** All sixteen heads (slices 10 to 25) are ancestors of `main` (`git merge-base --is-ancestor`), because pull request 29 merged the review-package branch that sat on top of them. Only pull requests 1 to 10, 27, 28 and 29 show as merged. This is bookkeeping on GitHub, not missing code; nothing here was done about it.

## 3. What to read first

1. Slice 33 (`backend/internal/platform/httpapi/idempotent.go`, `backend/migrations/0025_idempotent_responses.sql`): it wraps fourteen write routes and states a rule (every mutating route is wrapped or exempt) that the later and the parallel slices must follow; section 8 shows what happens when they do not.
2. Migrations 0023 to 0026 and their SQL tests (`rls_court_blackouts_test.sql`, `rls_notifications_test.sql`, `rls_idempotent_responses_test.sql`, `rls_customer_test.sql`, `rls_customer_actor_test.sql`).
3. The routes that open new staff powers: venue routes (slice 30, `venue_routes.go`, `court/venue_setup.go`), court setup (27), price and policy routes (28), blackouts (29, 31).
4. `backend/internal/notification/notification.go` and `payment.RejectSlip`.
5. Each handoff's "Not built, not verified" section (section 5).

## 4. Risk areas and ways to try to break them

Each item says what to try; the tests named exist, and the handoffs list the negative controls that were run on them.

### 4.1 Migrations 0023 to 0026 (policies, grants, triggers)
- 0023 adds lift columns and a one-way trigger on `court_blackouts`: try to lift twice, to un-lift, to change the interval after lifting, to use a column grant the worker should not have (`rls_court_blackouts_test.sql`; the handoff of slice 29 records a control that first passed and was strengthened).
- 0024 creates `notifications` with row level security: the worker may only insert; a player reads their own rows and may update `read_at` only; the application role has no grant; a restrictive actor-mode policy exists for the completeness rule. Try a player updating `kind`, deleting, reading another user's rows (`rls_notifications_test.sql`, `rls_customer_actor_test.sql`). Slice 32 records that the customer UPDATE policy opened to `USING (true)` did **not** fail a test (the select policy still hides other rows).
- 0025 creates `idempotent_responses`. Try reading another user's key, a key with a different request hash, an update or delete (`rls_idempotent_responses_test.sql`).
- 0026 widens the `notifications.kind` check by one value. Try an unknown kind (still refused).

### 4.2 Idempotent replay (slice 33)
Look for a request that gets another user's stored response, a response stored for a failure, two concurrent first requests both running the handler (the advisory lock), and the wrapper running before the guard (it must not). Controls recorded in the handoff: lookup skipped, hash ignored, header not set, store skipped, lock removed, failures stored, wrapper before guard; not pinned: the key lookup without the actor in SQL and a connection pool of one. Four existing tests were adapted in that slice (blackout interval guards keys, lifecycle keys, player cancel repeat, staff reschedule retry).

### 4.3 Outbox consumers and the notification allow-list (slices 32, 35)
Try an event with extra fields (only the allow-list is stored; `TestNotify_RejectedEventWithExtraFieldsStoresOnlyTheAllowList`), a redelivery (`TestNotify_RedeliveryMakesOneRow`, `TestNotify_RejectedSlipRedeliveryMakesOneRow`), an event for a deleted user (a stale event once went dead and failed an unrelated test; see slice 35's handoff), the staff's free-text reason reaching the stored payload (it must not). Not pinned: the per-payment dedupe key of `payment.rejected`.

### 4.4 Staff queues and the venue filter (slice 34)
Row level security is per organization, so the `venue_id` filter in the SQL is the only thing between two venues of one organization on `GET /venues/{id}/bookings` and `/payments`. Try to remove it (the controls in slice 34's handoff failed the tests), and try a caller of one venue on another (`TestStaffQueue_BookingsGuards`, `TestStaffQueue_PaymentsFieldsAndGuards`). The payment queue deliberately omits `slip_ref` (T1-AC-066); the design had asked for it and the handoff records the deviation.

### 4.5 Player reads through the customer role (slices 32, 35)
`GET /bookings/{id}/payments` and the notification routes use `WithCustomerTx` and the column grants of migration 0020. Try another player's booking, a staff caller, an unknown id and a malformed id (they answer the same bytes; `TestPlayerPayments_OtherPlayersUnknownAndMalformedIdsAnswerAlike`). The staff's reason is shown to the booking's player as typed.

### 4.6 Venue, court, price and policy setup routes (slices 27, 28, 30)
These give staff the power to change what players are quoted and whether a venue is published. Try each route as a caller with a different function, on another venue of the same organization, and on another organization (the handoffs list the guards). Slice 28's handoff says its full suite was not rerun after its last fix (a court-scope check) and that a repeated publish with the same key makes a second rule (replay was not wired then). Slice 30 freezes the venue time zone after draft and has no platform reviewer step: a database update stands in for approval in tests.

### 4.7 The audit table
Each slice adds audit actions to `internal/audit/actions.go`, and `internal/payment/audit_integration_test.go` must have an exerciser for every one (T1-AC-274). Try adding an action without an exerciser (the test fails). Four branches edit the same lines there (section 8).

## 5. Open items collected from the handoffs

From the "Not built, not verified" sections of the handoffs of slices 27 to 35. Items later closed are marked.

- **No independent review** of any slice (every handoff).
- **Not built:** platform reviewer approve, reject and suspend of venues (30); address, geo, contact, photos (30, would need a migration); organization routes (30); archive of a court (27, needs an organization role check); correcting a future-dated hours change (27, needs a delete grant); fees, commission, atomic replace of a rule, per-court policies (28); notifying players of a closure beyond the in-app notice (31, now partly in 32); DR-17 compensation, notice and platform limits (31); email, LINE, push (32, 35); unread count and delete of notifications (32); cleanup of old replay rows and notifications (33); paging and search of the staff lists (34); slip image access (34).
- **Closed since:** a key store for HTTP writes (slice 33 for the routes it wraps; routes of slices 27, 28 and 30 are **not** wrapped, section 8); notifying players of a cancel by the venue (32).
- **Not run:** several processes at once against one database (all concurrency tests use goroutines in one process); production load; time zones other than Asia/Bangkok for date-ranged rules; a real client or a reverse proxy.
- **Controls that did not fail any test (not pinned):** slice 28: repeated publish with one key; slice 29: a check that was first at the wrong privilege level and then strengthened; slice 30: one control (see its handoff); slice 31: the lock ordering against a parallel player cancel (the parallel test passed, the control did not fail); slice 32: customer UPDATE policy opened to true, removing the cancel dedupe key; slice 33: key lookup without the actor in SQL, a small connection pool; slice 34: the failed-only condition on `rejection_reason`, the slip hash added to the select (failed by a scan error, not the field test); slice 35: the per-payment dedupe key, the same failed-only condition.
- **Blank in every change record:** the name of the approving person and the end date of the waiver (`docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` and its extensions, the latest being Extension 36 on the slice 35 branch).

## 6. Questions for the reviewer

Answer each with accept, change (say what) or reject.

1. Do the policies and grants of migrations 0023 to 0026 give each role exactly the access intended, and nothing more? Can the worker, the application role or a player do anything to `notifications` or `idempotent_responses` that section 4.1 does not list?
2. Is the replay wrapper (slice 33) correct under concurrency across processes, and is it safe that a response is replayed per user and key only after the guard has passed?
3. Is it acceptable that the venue filter alone separates two venues of one organization on the staff queues (4.4)?
4. Does every new staff route (27, 28, 29, 30, 31, 34) go through the function guard, and is a 404 indistinguishable from an unknown id on each?
5. Should the staff's free-text rejection reason be visible to the player at all (4.5)?
6. Are the tests that "prove" a property tests of that property (section 5 lists the controls that did not fail anything)?
7. Is the contract complete and consistent enough for a client to be generated from it, given that three branches edit the same file?
8. Which of the unbuilt items in section 5 must exist before a real customer uses the system?

## 7. How to reproduce the facts

```bash
# pull requests and their bases
gh pr list --state all --limit 60 --json number,state,title,baseRefName,headRefName,mergedAt
# per branch against its base
git rev-list --count <base>..<branch>
git diff --shortstat <base>...<branch>
git diff --name-only --diff-filter=A <base>...<branch> -- backend/migrations
# pairwise conflicts (all 36 pairs of the nine heads; exit 1 means conflicts)
git merge-tree --write-tree --name-only <branch-a> <branch-b>
# old pull requests whose heads are already in main
git merge-base --is-ancestor origin/<head> main
# handoffs of the standalone slices live only on their branches
git show <branch>:docs/OPERATIONS/PHASE_1_SLICE_<n>_HANDOFF.md
# the suite, on any tree (needs Docker and the project's local database; see scripts/db.sh)
bash scripts/check.sh
cd backend && go test -race -p 1 -count=1 -v ./... > /tmp/gotest.log; grep -c '^--- PASS' /tmp/gotest.log
```

On `main` at `9681564`: 26 handoff files, 18 SQL test files, last waiver extension 27. On the slice 35 branch: 580 top-level tests passed (the handoff of slice 35), 21 SQL test files, 32 handoff files.

## 8. Merge facts, the integration trial and a proposed order

### 8.1 Conflicts (measured with `git merge-tree`, all pairs)
- Every branch merges into `main` cleanly on its own.
- **The chain (29, 31, 32, 33, 34, 35) merges cleanly with itself in every pair (0 conflicted files).**
- **Slices 27, 28 and 30 each conflict with every other branch of the range**, in these shared files (counts per pair in `git merge-tree`): `CHANGELOG.md`, `backend/internal/audit/actions.go`, `backend/internal/payment/audit_integration_test.go`, `backend/internal/platform/httpapi/staff_routes.go`, `contracts/openapi/openapi-v1.json`, the waiver, the gate status and backlog and authorization-matrix documents, and for some pairs `domain_errors.go`, `domain_errors_integration_test.go`, `resolve.go` and `contract_test.go`. Pair counts: 27 with 28: 7 files; 27 with 30: 10; 28 with 30: 10; 27 with any chain branch: 8; 28 with any chain branch: 12; 30 with any chain branch: 10; 28 with 29: 12.
- Migrations: only 0023 to 0026, all in the chain; slices 27, 28 and 30 add none, so there is no numbering clash.

### 8.2 The integration trial (done once, in one order)
A throw-away worktree from `main` merged, in this order: the slice 35 head (the whole chain, 0 conflicts), then slice 27 (8 conflicted files), slice 28 (13 files), slice 30 (12 files). Conflicts were resolved by keeping the additions of both sides (union of routes, actions, contract entries, document lines; the contract was merged as three-way JSON with no leaf conflicts; where two edits rewrote the same status line in the authorization matrix, the chain's line was kept and the other's wording dropped). The trial branch and worktree were deleted afterwards; nothing was pushed.

Result on that combined tree:
- `gofmt -l backend` empty; `go build ./...` and `go vet ./...` clean.
- `go test -race -p 1 -count=1 -v ./...`: **649 top-level tests passed, 2 failed, 0 skipped** (651 ran; the handoffs' additions sum to about 651), 20 of 22 packages ok. SQL tests: 21 files, exit 0. `bash scripts/check.sh`: **exit 1** (the same two failures).
- **Failure 1, `TestIdempotent_EveryMutatingRouteIsWrappedOrExempt` (slice 33's rule):** nine POST routes added by slices 27, 28 and 30 are not wrapped for replay: `POST /venues/:id/courts`, `/courts/:id/status`, `/venues/:id/price-rules`, `/price-rules/:id/retire`, `/venues/:id/cancellation-policies`, `/organizations/:id/venues`, `/venues/:id/submit`, `/venues/:id/publish`, `/venues/:id/unpublish`. Whichever of these branches merges after slice 33 will fail that test until its routes are wrapped or exempted; that is a decision about behaviour (a repeated create with one key makes a second record today), not a merge resolution, so it was not made.
- **Failure 2, `TestContract_EveryDomainErrorHasAMapping`:** slice 28's exemption list names three `occupancy` errors as "not in this contract" while slice 29 maps them; one of the two statements has to give way. My resolution kept slice 28's list, and the test shows it is wrong in the combined tree.
- A log line in `court` setup tests ("second replace for one date fails with...") is an expected failure the test prints; it is not a failing test.

Not measured: another merge order (only the order above was run), and the trial ran against the local test database with migrations 0001 to 0026, not a fresh one.

### 8.3 A proposed merge order (for the owner; nothing here has been done)
I will not retarget, merge, push, comment on or close any pull request or branch unless you tell me to, one action at a time.

1. Merge the chain in order: pull request 34 (slice 29), then 36, 37, 38, 39, 40, each time changing the base of the next to `main` first and rerunning `bash scripts/check.sh`.
2. Then the standalone slices one at a time (32, 33, 35 in any order; every one will conflict in the files of 8.1): rebase the branch on `main`, resolve as in 8.2, wrap or exempt its new POST routes for replay (failure 1), remove the contradicted exemption lines in `contract_test.go` (failure 2), and rerun the Go suite and `scripts/check.sh` on it before merging.
3. This order was chosen because the chain is conflict-free and the standalone branches conflict with everything anyway; it was **not** compared with the opposite order by running it.
4. Do not enable auto-merge on any of them (the standing instruction); merge by hand after the checks.
5. After the last merge, record the approver name and the end date in the waiver, which are still blank.

## 9. Statements that have become wrong

- The first package (`PHASE_1_REVIEW_PACKAGE.md`, on `main`) says 494 tests, 18 SQL files and 25 handoffs; the slice 35 tree has 580, 21 and 32. Its section 8 proposes merging pull requests 10 to 26 in order; their code is already in `main` (section 2), so that plan no longer describes a state that exists.
- The gate status and backlog files on `main` do not mention slices 27 to 35 (they live on the branches), so a reader of `main` sees the project as it was at slice 26.
- Pull requests 11 to 26 appear open although `main` contains their commits.
