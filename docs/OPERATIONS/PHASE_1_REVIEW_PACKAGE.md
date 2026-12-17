# Phase 1 review package (slices 9 to 26, pull requests 10 to 26)

**Status:** Draft. Written 2026-12-31 on branch `phase1-slice26-review-package`; facts were gathered with the commands in section 7 on that date, on a tree that had the slice 25 code and these documents only. **Corrected 2026-12-14 (calendar date of the session, after the merge) for the state of the repository after pull request 29**: sections 2 and 8 and the open items of section 5 now say that the whole stack is already in `main`. The numbers in sections 3, 4 and 7 were not re-gathered after the merge; the code they describe is the same code.

## 1. Read this first

**The author of this package is the author of the code, and is not the reviewer.** Everything below is one model's account of its own work, over seventeen slices, in one repository, with no other person or model having read any of it. Each handoff note says so ("the author reviewed their own work"). This package is a map for an independent reviewer. It does not say that anything is correct, safe or finished, and it may contain mistakes of its own; the commands in section 7 let you check its numbers.

What it contains: the order of the stack, where the risk is, how to try to break each risky area with tests that already exist, everything the handoffs list as unverified or unbuilt, and questions for you to answer. What it does not contain: findings. A finding is your output.

Terms used: **slice** is one unit of work (one branch, one pull request, one handoff note); **tenant** is an organization whose rows other organizations must never see (ADR-013); **function** is a named permission such as `bookings.manage`; **guard** is the middleware that checks a function; **actor mode** is the database session setting `app.actor = 'customer'` that switches on extra, restrictive policies for player requests; **DR-xx** is a numbered product decision in `docs/`.

## 2. The stack

**Where the stack is now.** The whole stack is in `main`. Pull request 29 (`phase1-slice26-review-package` into `main`, titled "Phase 1 slices 9–26 for Troops, with independent review package") was merged by the owner on 2026-12-14 08:23 UTC as one merge commit (`9681564`), after the commits of slices 9 to 26 and a changelog commit. Nobody reviewed it independently first. Pull request #10 shows as merged (GitHub marked it merged at 08:23:13 UTC, one second after #29; I did not look into why); pull requests #11 to #26, sixteen of them, had stayed open on GitHub, each with the base shown in the table below; their code is in `main` through #29, and **the owner had them closed on 2026-12-17** (comment "already contained in main through PR #29", branches kept). The code of slices 27 to 51 reached `main` later in the same way: pull request 56 (slice 51, which contains them) was merged on 2026-12-17 as merge commit `8d11cd3`, also without an independent review; the numbers below are as of `9681564`. Before the merge the stack was a linear chain (each base was the previous branch, #10 on `main`, read from `gh pr list`), 17 commits and 191 files ahead of the then `main` (tip `e6753a7`, the merge of pull request 9): 18,917 lines added and 444 removed, about 3,500 added lines of them documents. A reviewer can still read each slice in isolation with `git diff <previous branch> <branch>`, because every branch still exists on `origin`.

| PR | Slice | Branch | What it claims | Risk |
|---|---|---|---|---|
| #10 | 9 | `phase1-slice9-expiry-sweeper` | A scheduled job releases expired holds | Medium: new worker path with the `backspin_worker` role |
| #11 | 10 | `phase1-slice10-availability-grid` | Daily availability grid with prices | Low: read only |
| #12 | 11 | `phase1-slice11-late-payment-reclaim` | A late-verified slip confirms the booking if the slot is still free | High: money and occupancy interact; later patched in #14 and #17 |
| #13 | 12 | `phase1-slice12-daily-report` | Daily money and booking report | Medium: money figures |
| #14 | 13 | `phase1-slice13-hold-lock-order` | One lock order for clearing holds | Medium: concurrency; its description was later found wrong (see slice 16) |
| #15 | 14 | `phase1-slice14-identity-core` | Users, verification, sessions, refresh rotation | **High: security code** |
| #16 | 15 | `phase1-slice15-org-memberships` | Organization memberships, roles, functions, owner lock | **High: authorization and RLS** |
| #17 | 16 | `phase1-slice16-reclaim-court-lock` | Court lock for the late re-claim | Medium: concurrency |
| #18 | 17 | `phase1-slice17-http-auth` | HTTP authentication and authorization | **High** |
| #19 | 18 | `phase1-slice18-staff-routes` | Staff routes behind the function guard | **High** |
| #20 | 19 | `phase1-slice19-player-access` | Player reads through the `backspin_customer` role | **High: new database role** |
| #21 | 20 | `phase1-slice20-player-writes` | Hold, payment intent, slip by players | **High: migration 0021, actor mode** |
| #22 | 21 | `phase1-slice21-player-cancel` | Player cancels a booking | **High: money, migration 0022** |
| #23 | 22 | `phase1-slice22-refund-routes` | Staff list, approve, reject, complete refunds | **High: money, ledger posting** |
| #24 | 23 | `phase1-slice23-staff-cancel-reschedule` | Staff cancel as the venue, staff reschedule | **High: money** |
| #25 | 24 | `phase1-slice24-error-contract` | Error statuses and codes follow the contract | Medium: client-visible change |
| #26 | 25 | `phase1-slice25-pricing-errors` | Unpriced intervals answer 422 instead of 500 | Low to medium |

The bases in the table are those the pull requests had when they were opened, and they have not been changed. Because the code is already in `main`, a change the reviewer asks for is a new commit on top of `main`, not an amendment of a lower slice; section 8 has the proposal.

## 3. What to read first

1. `docs/ADR/ADR-0013-TENANT-ISOLATION-RLS.md`, then `backend/migrations/0019_memberships.sql`, `0020_customer_role.sql`, `0021_player_writes.sql`, `0022_player_cancel.sql` (about 14 KB of SQL in total). They define who can see and write which rows. A mistake here is a data leak between organizations or players.
2. `backend/internal/platform/httpapi/guard.go`, `auth.go`, `resolve.go`, `audience.go`: how a request becomes a tenant context, and when it is refused with 403 or hidden with 404.
3. `backend/internal/payment/` (refund, cancel, ledger posting) and `backend/internal/player/player.go`: where money records are written and who may trigger them.
4. `backend/internal/platform/httpapi/domain_errors.go` and `contracts/openapi/openapi-v1.json` (`x-domain-errors`): what a client is told.

The rest (availability, report, pricing, court, occupancy) is business logic with larger test suites; read it after the four items above.

Size context (lines, non-test / test, from the commands in section 7): `httpapi` 1,879 / 3,945; `payment` 662 / 2,961; `booking` 882 / 1,037; `identity` 806 / 775; `membership` 362 / 631; `player` 187 / 600; `occupancy` 500 / 891. The SQL tests are 18 files under `backend/tests/sql`.

## 4. Risk areas and ways to break them

For each area: the property that should hold, then attempts. "Test" names an existing test that already makes the attempt; "none" means no test does, which is itself something to look at. Run any test with `cd backend && go test -p 1 -run '<name>' ./internal/<package>` after sourcing the environment as in section 7.

### 4.1 Tenant isolation and database roles
*Property:* a request sees only rows of its organizations; a player sees only public venue data and own bookings; the customer role cannot write; the roles have no `BYPASSRLS`.
- A staff member of organization B asks for organization A's booking. Test: `TestStaffCancel_OtherVenueOtherOrganizationAndPlayersAreRefused`, `TestResolve_OtherOrganizationUnknownAndMalformedAreNotFound`, `TestBooking_CrossTenantCourtFailsClosed`, `TestPayment_CrossTenantAndUnknownFailClosed`.
- The customer role writes, or reads another player's booking. Test: `TestWithCustomerTx_CannotWrite`, `TestWithCustomerTx_SeesOnlyOwnBookings`, `TestPlayerCancel_OnlyTheOwnBookingCanBeCancelled`.
- Role leaks into the next transaction on a pooled connection. Test: `TestWithCustomerTx_RoleDoesNotLeakToTheNextTransaction`. Look at whether the same holds for `app.actor` and for tenant settings.
- A production owner role that is itself bound by row-level security. **None:** slices 19 and 20 state this was not tried.
- Read the policies in `0021` and `0022` for any statement a player could use to reach a row of another player (the handoffs list controls that did not fail the tests, slice 21).

### 4.2 Identity and sessions
*Property:* a refresh credential works once; reuse revokes the family; unknown and known identifiers cost the same work; a disabled user is refused.
- Replay of an old refresh credential. Test: `TestRefresh_ReuseRevokesTheFamily`, `TestRefresh_RotatesAndReuseIs401`, `TestRefresh_ConcurrentUseOfOneCredential`.
- Two completions of one registration. Test: `TestCompleteRegistration_ConcurrentCompletionsMakeOneUser`.
- Timing difference between known and unknown identifiers. **None** (slice 14: "no test measures timing").
- Guessing across many identifiers from one address. The per-source throttle is the only limit (slice 17).
- Read `internal/identity/password.go` and `token.go` as security code (slice 14 asks for an independent review of it).

### 4.3 Memberships and the function guard
*Property:* only the holder of the function on that venue passes; refused requests write one denial event; a booking of another organization answers like an unknown one.
- Wrong function, expired or disabled membership, staff of another venue of the same organization. Test: `TestGuard_WrongFunctionIsDenied`, `TestCan_DisabledUserDenied`, `TestRefundRoutes_NeedsTheFunctionAndAKey`, `TestStaffReschedule_OtherVenueOrganizationAndPlayersAreRefused`.
- The denial event carries no secret. Test: `TestGuard_DeniedEventHoldsNoSecrets`.
- Owner lock and authority rules in `internal/membership/grant.go` (slice 15 says to start there). Test: `TestGrant_DuplicateActiveGrantRefused` and the SQL test `rls_memberships_test.sql`.
- 403 versus 404 timing, and whether a 404 hides existence in every route. Timing: **none** (slices 18, 20, 22).

### 4.4 Money: payments, refunds, ledger, venue cancel
*Property:* the ledger posts once per payment and per refund; the requester of a refund cannot approve it; a refund never exceeds what was paid; a repeat of a request returns the first result.
- Two staff approve or complete one refund at once. Test: `TestRefundRoutes_ParallelCompletesPostOnce`, `TestPayment_T1_AC_262_ParallelVerifyOneConfirmation`.
- Requester approves own refund. Test: `TestRefund_T1_AC_134_SelfApprovalRefusedAndApprovalRequired`, `TestRefundRoutes_TheRequesterCannotDecide`, `TestDomainErrors_SelfApprovalIs403AndTheRefundIsUnchanged`.
- Two cancels of one booking, one by the player and one by staff, at the same moment. Test: parallel cancels of the same kind exist (`TestStaffCancel_ParallelCancelsMakeOneRefund`); **none** mixes a player and a staff cancel (slice 23).
- The transfer reference leaks into a response, an audit event or a log. Test: `TestRefundRoutes_TheTransferReferenceStaysOut`.
- A late slip confirms a booking whose slot was taken. Test: `TestPayment_LateSlipParallelVerifyOneConfirmation`; read slices 11, 13 and 16 together (the lock order was fixed in two steps; slice 16 says other paths touching occupancy without the court lock, for example `booking.Cancel`, were not audited).
- No amount threshold on refunds (DR-16 open): any holder of `bookings.manage` other than the requester decides any amount. This is a decision, not a defect, and needs the owner.

### 4.5 Idempotency
*Property:* a write with the same key and the same request returns the first result and writes once; the same key for a different request is refused.
- Parallel same-key requests. Test: `TestBooking_T1_AC_244_ParallelSameKeyCreatesOne`, `TestReschedule_ParallelSameRequestOneMove`, `TestPlayerWrite_IdempotencyKeyAndRetry`.
- The HTTP layer checks that a key is present (8 to 128 characters) but does not store it; idempotency comes from the state of each service. **None** tests a retry after a half-completed request over HTTP (the handoffs say the key store is unbuilt).

### 4.6 Error table and contract
*Property:* statuses and codes in the table equal `x-domain-errors`; a 404 never carries a domain code, so unknown ids and other people's ids answer identically.
- Test: `TestDomainErrors_TableEqualsContract`, `TestDomainErrors_NotFoundBodiesStayIdentical`, `TestContract_EveryDomainErrorHasAMapping`, `TestContract_ErrorEnvelopeMatchesHttpapi`.
- Slice 25 changed two entries of the contract to match the routes (date checks, 422): the only place where the routes won over the contract.
- The flag `x-implemented` is compared with the registered routes by `TestContract_ImplementedPathsAreServedAndServedPublicRoutesAreDocumented`; read the contract text of each operation against its handler, which no test does.

### 4.7 Time zones and the clock
*Property:* all booking times follow the venue's zone; the clock is injectable.
- Everything was tested with the venue zone Asia/Bangkok only (slices 10 and 23); daylight-saving transitions and overnight windows are untested or rejected (`ValidateWindows`).
- Tests that depend on "tomorrow" and "day +3" use the machine's real clock; read whether any can fail near midnight.

## 5. Open items collected from the handoffs

From the "Not built, not verified" section of each handoff (slices 9 to 25; all 25 handoff files have one). Items later closed are marked.

- **No independent review** of any slice (every handoff). Slices 14 and 15 name `internal/identity`, `grant.go` and `0019_memberships.sql` as the first things to read; slices 17 and 18 name `auth.go`, `guard.go` and `resolve.go`; slices 19 to 21 name migrations 0020 to 0022 and `internal/player`.
- **Not built:** MFA (T1-AC-076 unmet), platform roles and two-person approval, invitations, organization creation and the first owner (tests insert owners through the owner connection), recovery, sign out everywhere, a store for HTTP idempotency keys, domain error codes beyond the table, reschedule by players, notifications, automatic refunds, an amount threshold for refunds (DR-16), CORS and cookies (deliberately absent), slip image upload, anonymous booking, pagination beyond a 100-row limit.
- **Not run:** several processes at once against one database (all concurrency tests use goroutines in one process); production load; a long soak; a very large number of due holds; time zones other than Asia/Bangkok; a real client or a reverse proxy; timing differences between "not found" and "forbidden"; a production owner role bound by row-level security.
- **Weak spots the author found in its own tests:** in slice 15 swallowing the audit error in Go did not make the atomicity test fail (a failed statement aborts the transaction anyway); in slice 21 some negative controls did not fail any test (update policy open, because no grant exists; cancel outside actor mode); in slice 25 `ErrCurrencyMismatch` and `ErrInvalidInterval` are covered only by a direct mapping test, not through a request.
- **Descriptions that are wrong:** the description of pull request 14 still says slice 13 removed the deadlock; slice 16 showed that it did not, and the description was not edited. That pull request is not merged on its own; its code reached `main` through #29.
- **Blank in every change record:** the name of the approving person and the end date of the waiver (`docs/OPERATIONS/CHANGE_RECORDS/2026-11-30-phase-1-entry-gates-waiver.md` and its extensions, the last of which is Extension 26). Every gate decision was given by the product owner in a chat session and is not otherwise recorded.
- **Closed since:** the lock-order hazard in `booking.Create` (slice 13); whether a hold at an unpriced time answers 500 (slice 25: it did; now 422); the contract's date-check status (slice 25).

## 6. Questions for the reviewer

Answer each with accept, change (say what) or reject.

1. Do the policies of migrations 0019 to 0022 give each role exactly the access the ADR describes, and nothing more? Is there a statement a player could use to read or write another player's row?
2. Is the actor-mode mechanism (`app.actor`, restrictive policies) sound, and is it reset on every transaction on every path?
3. Is the refresh rotation and reuse detection in `internal/identity/session.go` correct under concurrency across several processes?
4. Does every staff and player route that changes money go through the function guard or the audience check, and is a 404 indistinguishable from an unknown id on each of them?
5. Can the ledger post twice, or a refund exceed the payment, by any interleaving of verify, cancel, approve and complete?
6. Is "any holder of `bookings.manage` can decide any refund amount" acceptable until DR-16 is decided?
7. Are the tests that "prove" a property tests of that property (the handoffs list several controls that did not fail anything)?
8. Is the contract complete and consistent enough for a client to be generated from it?
9. Which of the unbuilt items in section 5 must exist before a real customer uses the system?

## 7. How to reproduce the facts

```bash
# pull requests and their bases
gh pr list --state open --limit 50 --json number,title,headRefName,baseRefName
# distance from main
git rev-list --count main..HEAD
git diff --stat main..HEAD | tail -1
git diff --numstat main..HEAD
# the migrations
ls -l backend/migrations
# the whole test suite (needs Docker and the project's local database; see scripts/db.sh)
bash scripts/check.sh
cd backend && go test -race -p 1 -count=1 -v ./... > /tmp/gotest.log; grep -c '^--- PASS' /tmp/gotest.log   # 494 on the date above
find backend/tests -name '*.sql' | wc -l                                                                  # 18
ls docs/OPERATIONS/PHASE_1_SLICE_*_HANDOFF.md | wc -l                                                      # 25
grep -il 'not verified\|not built' docs/OPERATIONS/PHASE_1_SLICE_*_HANDOFF.md | wc -l                      # 25
```

Results on 2026-12-31: 494 top-level tests passed, 545 including subtests, 0 failed, 0 skipped, in 21 Go packages; 18 SQL test files; `scripts/check.sh` exit 0 on the slice 25 tree.

## 8. What follows the merge (a proposal for the owner; nothing here has been done)

The merge plan this section first held (retarget and merge pull requests one at a time, checking after each) was overtaken: the owner merged the whole stack into `main` through pull request 29. The review it was meant to wait for has not happened. I will not close, retarget, comment on or revert any pull request unless you tell me to, one action at a time. Every GitHub step below is yours.

1. **Treat `main` as unreviewed.** Say so wherever someone could mistake merged for reviewed: the high-risk slices (14 to 24; sections 2 and 4) have been read only by their author.
2. **Get the independent review against `main`.** Give the reviewer this package and the commit range `e6753a7..9681564` (22 commits, 207 files, 19,803 lines added and 453 removed by `git rev-list --count` and `git diff --stat`; it includes the frontend prototype and the changelog commit that came with #27, #28 and #29, so it is a little larger than the stack alone). A finding becomes a new commit on a branch from `main` (with its own test written first), never an edit of an old branch.
3. **Done: the sixteen pull requests (#11 to #26; #10 shows as merged) were closed on 2026-12-17 at the owner's instruction**, with a note that #29 carries their code; the branches are kept as a per-slice reading aid (the diffs still show each slice alone). They could not have been merged meaningfully: their code is in `main`. It changed no code.
4. After a review round, rerun `bash scripts/check.sh` and the Go suite on `main` and compare the count with `docs/OPERATIONS/PHASE_1_GATE_STATUS.md` (494 top-level tests on the slice 25 tree).
5. Do not enable auto-merge; merge by hand after the checks in step 4.
6. When the review is done, record the approver name and the end date in the waiver; both are still blank.
