# Phase 1 slice 43 (Troops): review package 4 for slices 40 to 42 (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice43-review-package-4`, cut from `main`. Documents only. Follows slice 40 (review package 3, pull request 45, not merged), which covered slices 37 to 39 (pull requests 42 to 44).

## Intent and why
Since package 3 three more slices were opened as stacked pull requests: **40** (package 3 itself, documents only, on `main`, PR 45), **41** (tests of a repeated write after its stored answer expired, tests only, PR 46, on the slice 39 branch) and **42** (a blackout that adds no closed time is refused with 409, a contract change, no migration, PR 47, on the slice 41 branch). I told you the package would cover 37 to 42; that was loose: 37 to 39 are already in package 3, so the new facts are 40 to 42, and package 4 refers to package 3 for the rest. The stack is now nine pull requests deep (34, 36, 37, 38, 39, 40, 42 to 44, 46, 47 by base chain), and the owner decisions have collected across handoffs. A reviewer needs one map of what is open, what changed since package 3, and whether the whole set still merges and passes.

## Findings so far (from git, not from running anything)
- 41 is +657 lines in 7 files, all tests and docs, no production file. 42 is +406/-12 in 14 files; production code is `occupancy/blackout.go` (+12/-1) and `domain_errors.go` (+1); contract `openapi-v1.json` (+9/-?); the rest are tests and records.
- Package 3 lives only on the slice 40 branch (PR 45) and is unmerged, as package 2 is on slice 36 (PR 41). Package 4 must stand alone and refer to them by pull request.
- Statements that are now wrong: package 3 says a blackout repeat is not examined (it is, slice 41), that the finding of a second blackout is open (closed by 42), and its question list names the replay expiry tests as missing for money routes. Slice 41's handoff says the blackout-create finding is pinned under `…MakesASecondBlackout`; slice 42 replaced that test. A section listing these is part of the job; nothing is rewritten.

## Goals
- One new file `docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_4.md` and a handoff `PHASE_1_SLICE_43_HANDOFF.md`, nothing else changed.
- **Measured facts:** per-branch size and files; migrations per branch (none new in 41 or 42); pairwise conflicts of the chain's tip (slice 42 head) against `main`, slices 27, 28 and 30 by `git merge-tree`; **one integration trial** as in slice 40 (the slice 42 head plus 27, 28 and 30 in a throw-away worktree); each number with the command that produced it.
- Risk areas with a way to try to break each: slice 42's refusal (concurrent identical requests; a span over bookings; the cancel-conflicting path from slice 31; whether a refusal can lose an expired-hold clearing; a lift then a repeat); slice 41's limits (refusal tests not individually controlled, one body per route, paid cancel by a player not examined); the one existing test changed on purpose; the contract change and its error-table agreement.
- **Open items in one list**, from every handoff since package 3: the 24-hour window; DB-enforced age rule for the worker's delete (the worker grant does not enforce age); notification retention (DR-21); nine unwrapped POST routes of slices 27, 28 and 30; the blackout error-exemption conflict with slice 29; ghost closures made before slice 42; late retry returning the existing closure instead of 409; no independent review of anything; the stack not merged. Questions for the reviewer, and a proposed merge order for the owner (the chain first, then 27, 28 and 30 one at a time, the unwrapped routes decided before they merge).

## Non-goals and anti-goals
- No verdict: the author wrote all of it and the package says so first. It never says "ready" or "safe".
- No edit to packages 2 or 3, the backlog, gate status, changelog, authorization matrix or any waiver; no waiver extension; no code, migration or contract change. Anti-goal: a document that quietly corrects an earlier one; stale statements are listed, not rewritten.
- No GitHub action on any pull request (no retarget, comment, merge, close). Nothing from the trial is pushed.

## Constraints
- Branch from `main`, new files only; its pull request targets `main`. Stdlib and local tools only. Numbers come from commands run in this slice and are checked against logs before the document is finished.
- `bash scripts/check.sh` on this branch is run and its result stated whatever it is. Branches cut from `main` fail its SQL step (exit 3) because the shared local database is ahead of `main`'s migrations (as slices 36 and 40); the trial branch is the one that exercises the checks, and the package says so.
- The trial's throw-away merge commits skip the secret scan hook (as in slice 40) and that is disclosed; the working tree scan is run on the trial tree instead.

## Approaches
- **A. A new standalone package 4 for 40 to 42 plus a trial (recommended).** Same shape as packages 2 and 3, touches nothing unmerged, and the trial answers whether the full set still merges and passes. Trade-off: a throw-away worktree and some time.
- **B. A short "changes since package 3" note, no trial.** Cheapest; but the question a reviewer asks first, whether everything merges and passes, stays open.
- **C. One consolidated package replacing 2 and 3.** One document for the reviewer; but it rewrites two open pull requests' content and mixes measurement dates.

I recommend **A**.

## Left to the builder
Section wording, which commands appear in the reproduce section, the proposed order's details.

## Questions for approval
1. May this slice branch from `main`, add only the package and handoff (no edit to packages 2 or 3 or any shared file, no waiver extension), and target `main`?
2. May I run a throw-away local integration trial (slice 42 head plus 27, 28 and 30, never pushed, removed afterwards, conflicts resolved mechanically, no behaviour fixed) and report whatever it shows?
3. Do you agree the package states facts, risk areas, open items and a proposed order only, with no verdict and no GitHub action on any pull request, and covers slices 40 to 42 (not 37 to 42) because 37 to 39 are in package 3?
