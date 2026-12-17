# Phase 1 slice 54: triage of the open documents pull requests after the stack merge (design)

**Status:** Draft for approval, 2026-12-31. Branch `phase1-slice54-docs-pr-triage`, cut from `main` at `8d11cd3` (the merge of pull request 56). Documents only. **Nothing is merged, closed, retargeted, commented on or pushed by this slice other than its own documents branch.**

## Intent
After the stack merge, nine pull requests are open and all carry documents. The owner needs to know, per pull request, what it is, whether it still merges, whether what it says is still true, and what the owner has to decide. One of them (#31) no longer merges and is partly stale.

## Facts checked (read-only)
- Open: #30, #31, #41, #45, #48, #52, #53, #57, #58; all with base `main`.
- `git merge-tree` simulation onto the new `main`, one after another (#30, #41, #45, #48, #52, #53, #57, #58): **8 of 8 clean**, in that order. #31 conflicts in `CHANGELOG.md` and `PHASE_1_BACKLOG.md`.
- #31 (two commits, four documents) corrects the review package, gate status and backlog after pull request 29. It says sixteen pull requests (#11 to #26) "still show as open" and offers "close or leave them open" as an open decision. Both are overtaken: the owner had them closed on 2026-12-17 and the stack has since been merged by pull request 56. Merging #31 as it is would put a now-false statement into `main`.
- #30 changes 16 files: 14 documents, `README.md` (edited) and `mobile/README.md` (deleted). That is its stated purpose (drop the native mobile apps from scope); it is the owner's scope decision.

## Goals
1. A document `docs/OPERATIONS/PHASE_1_DOCS_PR_TRIAGE.md`: one table (pull request, what it carries, simulated merge result, still true?, what the owner decides) and a proposed order with the exact `gh` commands, written and not run.
2. The content of #31 carried onto this branch as a new commit, with its two conflicts resolved and its two stale statements updated to what happened (pull requests 11 to 26 closed on 2026-12-17; the stack merged through pull request 56 at `8d11cd3`). Then #31 is superseded; closing it is the owner's call.
3. A short list of statements in `main`'s documents that the stack merge made stale, found by reading the documents named in #31 and the gate status, and whether this slice corrected them.

## Non-goals
No merge, close, retarget, comment or push on any pull request or branch except this documents branch; no change to code, migrations or contracts; no new decision made for the owner (the native-mobile scope in #30, the 11 open owner decisions, CI); no rewriting of the review packages' own findings.

## Approaches
- **A (chosen): carry #31's corrected content onto a new branch from `main` and leave #31 for the owner to close.** No push to someone's existing branch, one clean documents pull request, and the history of #31 stays untouched.
- **B: merge `main` into #31's branch, resolve and push.** Keeps one pull request, but pushes to an existing pull request's branch and leaves its two-commit history with an edit on top.
- **C: only list the pull requests, fix nothing.** Cheapest, but leaves a known-false statement waiting in #31.

## Honest limits
Simulated clean merges are not test runs (documents only, so the risk is wording, not behaviour). Which statements are stale is judged by my reading of a few documents, not a full audit of the 160-odd documents; unread ones may still contain stale text. Self-review only.

## Approval points
1. Documents only: the triage document, #31's content carried onto this branch with its conflicts resolved and its two stale statements updated, and the stale-statements list; nothing merged, closed, retargeted, commented on or pushed except this documents branch.
2. #31 is superseded, not edited: I do not push to its branch or close it; the owner decides, and #30 stays the owner's scope decision.
3. Delivery: documents branch from `main`, pull request base `main`; one commit only when you ask; the proposed merge order and commands are a proposal and the merges are yours or by your explicit instruction.
