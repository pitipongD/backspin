# Phase 1 slice 26 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice26-review-package`, cut from the tip of `phase1-slice25-pricing-errors`. Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-26-waiver-extension.md` (Extension 27). Design: `docs/superpowers/specs/2026-12-31-phase1-slice26-review-package-design.md`; plan: `docs/superpowers/plans/2026-12-31-phase1-slice26-review-package.md`.

**What this is not:** a review. It is the author's map for one. No code, test, migration, contract or script changed; no pull request was touched.

## What was built
`docs/OPERATIONS/PHASE_1_REVIEW_PACKAGE.md` with eight sections: read-this-first, the stack, what to read first, risk areas with break-it attempts, open items from the handoffs, questions for the reviewer, how to reproduce the facts, a proposed merge plan.

## Verified by actual runs (2026-12-31)
- Facts gathered with the commands in section 7 of the package (pull request list and bases, commits and lines ahead of `main`, lines by area, migration sizes, package sizes, SQL test files, handoff harvest). The stack is a linear chain from #10 (based on `main`) to #26.
- `go test -race -p 1 -count=1 -v ./...` exit 0: **494 top-level passed, 545 with subtests, 0 failed, 0 skipped**, 21 packages ok; 18 SQL test files.
- Every file path and every `Test...` name in the package was checked to exist (a script found none missing). Five cited tests were run and passed: `TestRefresh_ReuseRevokesTheFamily`, `TestWithCustomerTx_CannotWrite`, `TestRefund_T1_AC_134_SelfApprovalRefusedAndApprovalRequired`, `TestContract_ImplementedPathsAreServedAndServedPublicRoutesAreDocumented`, `TestGuard_DeniedEventHoldsNoSecrets`. The other cited tests were not run on their own; they are part of the full run above.
- `bash scripts/check.sh` exit 0 (run at the end, see the ledger line below).

## Process disclosure
Two statements in my first draft were wrong and corrected before the commit: I wrote that the waiver file has "26 extensions" (a grep counts 13 lines in that format; the text now says only that the last is Extension 26), and that a test compares contract flags with routes without having looked (it exists, `TestContract_ImplementedPathsAreServedAndServedPublicRoutesAreDocumented`, now cited by name). My statement on auto-merge ("the repository does not allow it") was true for some pull requests and not for #25 (its status said nothing was outstanding), so I replaced it with the standing instruction. The package was written from the handoffs and from my memory of the code and then checked against the tree for names and paths only: **I did not re-read the code of slices 14 to 25 while writing it**, so the "property that must hold" statements describe intent from the handoffs, not something I re-verified. Self-review only; no subagent.

## Rulings made while building
1. **Audience** is a reviewer who knows Go, PostgreSQL row-level security and HTTP APIs but not this project.
2. **Slices 9 to 13** are in the stack table with a risk note; slices 14 to 24 are the ones marked high.
3. **Break-it attempts with no existing test are marked "none"** (timing of 403 versus 404, a player and a staff cancel racing, a retry after a half-finished request, an owner role bound by row-level security, known versus unknown identifier timing).
4. **The merge plan is a proposal** and says that every GitHub step is the owner's.
5. **Section 3's 14 KB** is the sum of the four migration files 0019 to 0022 (3,217 + 3,800 + 4,413 + 3,197 bytes).

## Not built, not verified
The review itself; whether the break-it attempts catch what they claim (only five of the named tests were run individually); the "property" statements (above); whether the package is understandable to someone who has not seen the repository (no such person has read it).

## Decisions that can force rework
Who reviews (a person, or the Codex path in CLAUDE.md) and whether they want the package split per slice; whether the stack should be merged one pull request at a time or as one.
