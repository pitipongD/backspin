# Phase 1 slice 49: integration branch with replay wrapping of the nine routes (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice49-integration-idempotent`, cut from the slice 46 head (`b497c93`).

## Intent
The merged stack fails one test, `TestIdempotent_EveryMutatingRouteIsWrappedOrExempt`, because nine POST routes of slices 27, 28 and 30 are not wrapped for replay (owner decision 6 in review package 5; the owner chose to wrap all nine). Merge trial 2 (PR 53) showed everything else green.

## Finding that shapes the design
The `idempotent(a, method, path, h)` wrapper and its tables exist only in the slice 31 to 46 chain, not on `main` or on the branches of slices 27, 28 and 30 (cut from `main`). The nine routes and the wrapper therefore exist together only in a merged tree. The wrapping cannot be done on those three branches; it needs a branch that contains all of it.

## Approaches
- **A (chosen by the shape of the problem): integration branch.** From the slice 46 head, merge slices 27, 28, 30 in that order (resolved again by hand, using the log in `PHASE_1_MERGE_TRIAL_2.md` as the guide), then wrap the nine routes. Result: one branch where the whole suite is green. Cost: the diff is large (three slices plus the change) and it makes one merge order concrete.
- **B: wrapping patch described in a document only.** No code. Cheap, but nothing proves it and the owner would still have to redo it.
- **C: backport the replay infrastructure onto each of the three branches.** Pulls slices 31 to 33 and two migrations into three branches that were meant to stand alone.

## What is built
- The three merges, with the resolutions of trial 2 (including dropping the three stale `court.*` internal exemptions).
- Each of the nine routes registered through `idempotent(...)`, the same way `registerBlackoutRoutes` does: `/venues/:id/courts`, `/courts/:id/status`, `/venues/:id/price-rules`, `/price-rules/:id/retire`, `/venues/:id/cancellation-policies`, `/organizations/:id/venues`, `/venues/:id/submit`, `/venues/:id/publish`, `/venues/:id/unpublish`.
- Tests first: the existing walk test is the red test (nine failures named). Plus a replay test per route family: the same key and body twice gives the same response and one effect; the same key on another route is `IDEMPOTENCY_KEY_REUSED`.
- Contract: the nine operations declare the `Idempotency-Key` header and the replay error code as the other wrapped writes do; the contract test stays green.
- Docs: changelog, change record, handoff, backlog and gate rows; the review package gets a note that decision 6 is applied here.

## Non-goals
No migration. No change to the 24-hour replay window (decision 8). No other owner decision resolved. No merge, retarget or comment on any pull request. Nothing is merged into `main`.

## Honest limits
The resolutions are by the code's author, with no independent review, on one merge order. The branch is an integration candidate: the owner still decides the real merge order and whether to use it.

## Approval points
1. Approach A: a new integration branch from the slice 46 head with the three merges re-done and the nine routes wrapped (not B or C).
2. Pull request: base is the slice 46 branch (so the diff is the three merges plus the wrapping); `main` is not touched; no auto-merge.
3. Tests: the existing walk test as the red test, plus replay and key-reuse tests for each of the nine routes (a table-driven test), and the full suite plus `check.sh` reported as they are.
