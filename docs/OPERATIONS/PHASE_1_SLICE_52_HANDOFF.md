# Phase 1 slice 52 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice52-stack-verification`, cut from `main` (`9681564`); documents only. Its pull request targets `main`. No change record: no code, migration, grant or contract change. Design and plan under `docs/superpowers/`.

## What was built
`docs/OPERATIONS/PHASE_1_STACK_VERIFICATION.md`: a table of 20 code branches, each run in a throw-away worktree with `gofmt`, `go vet`, `go build`, `go test -race -p 1` and the SQL tests, with the counts compared to those claimed in each slice's gate line.

## Verified by actual runs
All 20 branches: format, vet and build clean; Go tests 0 failed and 0 skipped; passed counts equal the claimed counts in all 20 cases (for example 744 on slice 51, 738 on slice 50, 736 on slice 49, 661 on slice 46). SQL tests: exit 0 on the ten branches at migration 0027 or 0028; exit 3 on the ten below it, explained in the document as the database being ahead of those branches. Cleanup verified: `git worktree list` has one entry and the scratch worktree directory is gone.

## What was NOT done
No fix, no change to any branch or pull request, no push of anything but this documents branch. No frontend steps, no whole `check.sh` per branch, no database reset, no SQL run against a database at each branch's own level.

## Things you may want to know
- PR 30 is not documents only (it also changes `README.md` and deletes `mobile/README.md`).
- `scripts/check.sh` on this documents-only branch (cut from `main`) ran and **exited 3** at the SQL step ("table idempotent_responses has row-level security but no actor-mode classification"), the same environment mismatch as packages 2 to 5 and slices 47 and 48; the database was not reset. The diff against `main` has no file outside `docs/`.

## Decisions that can force rework
None new. The merge order and the owner decisions of review package 5 remain open.
