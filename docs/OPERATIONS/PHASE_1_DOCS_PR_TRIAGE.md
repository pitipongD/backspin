# Phase 1: the open documents pull requests after the stack merge

**Status:** Draft, 2026-12-31 (the stack merged 2026-12-17), branch `phase1-slice54-docs-pr-triage`, cut from `main` at `8d11cd3`. Documents only. **No pull request was merged, closed, retargeted or commented on, and nothing was pushed, by this slice.** The commands below are written, not run. The merges are the owner's, or mine on the owner's explicit instruction.

## The nine open pull requests

Simulation = `git merge-tree --write-tree` onto `main` at `8d11cd3`, one after another in the order of the table (read-only; a clean simulated merge is not a test run, but these carry documents only).

| PR | Branch | What it carries | Simulated merge | Still true? | What the owner decides |
|---|---|---|---|---|---|
| #57 | `phase1-slice52-stack-verification` | Slice 52: every code branch run, counts, SQL exit 3 explained | clean | Yes (the branch results stand; the merged `main` was then run too: 744 passed, `check.sh` exit 0) | Merge |
| #58 | `phase1-slice53-merge-plan` | Slice 53: merge plan and its Outcome section | clean | Yes; the Outcome section records that option X was executed | Merge |
| #53 | `phase1-slice48-merge-trial` | Slice 48: trial 2 of merging 27, 28, 30 | clean | Yes as a record; its proposal to merge the pieces separately was overtaken by slice 49 and pull request 56 | Merge as history, or close |
| #52 | `phase1-slice47-review-package-5` | Review package 5 and one page of owner decisions | clean | **Partly**: its statements about unmerged branches are history now; the decisions it lists are still open (11 of 12) | Merge, then answer the decisions |
| #48 | `phase1-slice43-review-package-4` | Review package 4 | clean | Partly (same) | Merge as history |
| #45 | `phase1-slice40-review-package-3` | Review package 3 | clean | Partly (same) | Merge as history |
| #41 | `phase1-slice36-review-package` | Review package 2 | clean | Partly (same) | Merge as history |
| #30 | `docs-drop-native-mobile` | Drops the native mobile apps from scope: 14 documents, edits `README.md`, **deletes `mobile/README.md`** | clean | It matches its title; it is a scope decision | **The owner's scope decision**; I do not recommend either way |
| #31 | `docs-status-after-pr29` | Corrects the review package, gate status and backlog after pull request 29 | **conflicts** in `CHANGELOG.md` and `PHASE_1_BACKLOG.md`; and two statements are stale | No: it says #11 to #26 "still show as open" and that closing them is undecided | **Superseded by this branch**; the owner closes it |

## #31 is carried here, corrected
This branch holds #31's two commits (cherry-picked, conflicts resolved by hand: every line `main` already had was kept, #31's lines were added), plus these edits:
- `PHASE_1_REVIEW_PACKAGE.md`: pull requests 11 to 26 are recorded as closed on 2026-12-17 at the owner's instruction, and the merge of pull request 56 (`8d11cd3`) is named; the open decision about them is recorded as done.
- `PHASE_1_BACKLOG.md`: the "Merge state" row says the sixteen were closed and that slices 27 to 51 followed through pull request 56, both without an independent review.
- `PHASE_1_GATE_STATUS.md`: a "Correction after pull request 56" note under the one for pull request 29; the rows themselves are not rewritten.
- The numbers quoted from #31 (22 commits, 207 files, 19,803 lines added, 453 removed; 494 tests on the slice 25 tree) are unchanged and are as of `9681564`; I did not rerun them.

After this merges, #31 adds nothing; closing it with a note that this pull request carries its content is the owner's call.

## Proposed order and commands (a proposal; not run)
All are documents-only pull requests with base `main`. Use merge commits, never squash. If `main` moves in between (another merge), simulate the next one again before merging it.

```bash
# for each N in: 57 58 53 52 48 45 41  (then this branch's PR once opened)
gh pr merge N --merge
git fetch origin && git switch main && git merge --ff-only origin/main
# after the last one: bash scripts/check.sh   (needs the database at migration 0028; expect exit 0)
```

#30 only after the owner's scope decision. Do not use `--delete-branch` (the branches are kept as history, as for the closed ones). Do not enable auto-merge.

## Statements in `main`'s documents that the merge made stale
Found by searching the documents for "stacked on", "not merged" and similar, and by reading the files #31 touches. Not an audit of every document.
- **Corrected here:** the sixteen pull requests "still open" (review package, backlog); the stack described as unmerged; the open decision about closing them.
- **Noted, not rewritten:** about 15 rows each in `PHASE_1_BACKLOG.md` and `PHASE_1_GATE_STATUS.md` say a slice is on a branch "stacked on" another; they record where the work was done and verified and the correction note above says so. 12 change records mention a stacked branch the same way; change records are signed-off artefacts and are not edited.
- **Review packages 2 to 5 and trial 2** speak of unmerged branches in the present tense; they are history once merged and carry their own dates.
- **Not corrected and still open:** the `AUTHORIZATION_MATRIX` row "Invite or revoke venue staff" (a revoke route is ruled out by the owner), the "fees" wording (unverified), blank approver names and end dates in the change records, the 11 owner decisions of package 5, the choice of client generator (DR-03) and CI (DR-52).

## Limits
I read the stale statements by searching, not by reading every document; others may exist. The simulation is not a test run. My review of my own edits is self-review. Nothing here is an independent review of the stack.
