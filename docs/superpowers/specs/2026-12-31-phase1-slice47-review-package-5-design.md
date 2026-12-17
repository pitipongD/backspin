# Phase 1 slice 47 (Troops): review package 5 and one page of owner decisions (design)

**Status:** Approved in chat 2026-12-31 ("อนุมัติ ทั้งสามข้อตามที่เสนอ", after the product owner chose option C, "pause and tidy"). Branch `phase1-slice47-review-package-5`, cut from `main`, documents only.

## Why
Slices 44 to 46 (pull requests 49 to 51) added the first privilege-sensitive code since slice 15 (a definer function that writes `organizations`, migration 0028) and two read routes. The stack is now deep (pull requests on top of 32 to 51, none merged) and the open decisions are spread across change records and handoffs. The owner asked to stop building and tidy.

## What a person gets
`docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE_5.md`, in the shape of package 4: read-this-first, the stack, what to read first, risk areas with ways to try to break each (slice 44 first), the open items in one list with where each was raised, questions for the reviewer, how to reproduce the facts, merge facts with one integration trial and a proposed merge order (a proposal only), and statements in older documents that have become wrong. It adds one section at the top: **owner decisions, one page**, each decision with its source and what it unblocks.

## Goals and non-goals
- Goals: one honest map of the stack and of what only the owner can decide; measured merge facts (conflicts, trial result); a way to review slice 44 deliberately.
- Non-goals and anti-goals: no code, migration or contract change; no merge, close, retarget or comment on any pull request; no decision taken for the owner; no claim that a check passed without the run.

## Constraints
- Branch from `main`, documents only; the trial runs in a throw-away worktree that is removed and verified afterwards.
- `bash scripts/check.sh` on this branch is expected to exit 3 (the local database is ahead of `main`'s migrations); reported as it is.
- Facts come from commands run in this session, listed in the package's reproduce section.

## Approaches
- **A. A new package with a decision page (chosen).** Same shape as packages 2 to 4 plus the one-page decisions list.
- **B. Update package 4 in place.** Rejected: packages are dated records of what was true then.
- **C. Pause with no document.** Rejected by the owner's approval of A's scope.

## Left to the builder
Wording, the exact merge-trial order (slice 46 head plus 27, 28, 30 as before), the proposed merge order.
