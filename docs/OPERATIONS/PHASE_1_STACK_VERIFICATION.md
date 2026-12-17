# Phase 1 stack verification: every code branch run, one at a time

**Status:** Draft, 2026-12-31, written on branch `phase1-slice52-stack-verification`, cut from `main` at `9681564`. Documents only. **Run by the author of the code on one machine on one day: not independent review, not CI.**

## What was run
For each of the 20 code-bearing pull request heads, in a detached throw-away worktree of `origin/<branch>` (removed afterwards; `git worktree list` shows one entry): `gofmt -l`, `go vet ./...`, `go build ./...`, `go test -race -p 1 -count=1 -v ./...` and `bash scripts/db.sh test`, one branch at a time against the shared local database at migrations 0001 to 0028. No migration was run and the database was not reset. The frontend steps of `scripts/check.sh` and `check.sh` as a whole were not run per branch.

## Result
Every one of the 20 branches: `gofmt` clean, `go vet` clean, `go build` clean, **Go tests 0 failed, 0 skipped, exit 0 on the first attempt** (no reruns were needed). The number of passed tests equals the number claimed in each slice's own gate line, in all 20 cases.

| PR | Slice | Base | Latest migration | Go passed / failed / skipped (`-race`) | Claimed in its gate line | SQL tests (`db.sh test`) |
|---|---|---|---|---|---|---|
| 32 | slice 27 | `main` | 0022 | 521 / 0 / 0 | 521 (same) | exit 3: "table idempotent_responses has row-level security but no actor-mode classification" (environment: database ahead of the branch) |
| 33 | slice 28 | `main` | 0022 | 516 / 0 / 0 | 516 (same) | exit 3: "table idempotent_responses has row-level security but no actor-mode classification" (environment: database ahead of the branch) |
| 34 | slice 29 | `main` | 0023 | 509 / 0 / 0 | 509 (same) | exit 3: "table idempotent_responses has row-level security but no actor-mode classification" (environment: database ahead of the branch) |
| 35 | slice 30 | `main` | 0022 | 516 / 0 / 0 | 516 (same) | exit 3: "table idempotent_responses has row-level security but no actor-mode classification" (environment: database ahead of the branch) |
| 36 | slice 31 | `slice29-blackout-routes` | 0023 | 527 / 0 / 0 | 527 (same) | exit 3: "table idempotent_responses has row-level security but no actor-mode classification" (environment: database ahead of the branch) |
| 37 | slice 32 | `slice31-blackout-booking-conflicts` | 0024 | 546 / 0 / 0 | 546 (same) | exit 3: "table idempotent_responses has row-level security but no actor-mode classification" (environment: database ahead of the branch) |
| 38 | slice 33 | `slice32-player-notifications` | 0025 | 556 / 0 / 0 | 556 (same) | exit 3: "the worker read answers" (a SQL test of an older branch asserts the worker cannot read stored answers; the database is at 0027 or later, where slice 38 grants it) (environment) |
| 39 | slice 34 | `slice33-idempotent-replay` | 0025 | 567 / 0 / 0 | 567 (same) | exit 3: "the worker read answers" (a SQL test of an older branch asserts the worker cannot read stored answers; the database is at 0027 or later, where slice 38 grants it) (environment) |
| 40 | slice 35 | `slice34-staff-queues` | 0026 | 580 / 0 / 0 | 580 (same) | exit 3: "the worker read answers" (a SQL test of an older branch asserts the worker cannot read stored answers; the database is at 0027 or later, where slice 38 grants it) (environment) |
| 42 | slice 37 | `slice35-slip-rejected-notice` | 0026 | 587 / 0 / 0 | 587 (same) | exit 3: "the worker read answers" (a SQL test of an older branch asserts the worker cannot read stored answers; the database is at 0027 or later, where slice 38 grants it) (environment) |
| 43 | slice 38 | `slice37-notification-unread` | 0027 | 593 / 0 / 0 | 593 (same) | exit 0 |
| 44 | slice 39 | `slice38-retention` | 0027 | 596 / 0 / 0 | 596 (same) | exit 0 |
| 46 | slice 41 | `slice39-worker-registry` | 0027 | 612 / 0 / 0 | 612 (same) | exit 0 |
| 47 | slice 42 | `slice41-replay-expiry-money-routes` | 0027 | 621 / 0 / 0 | 621 (same) | exit 0 |
| 49 | slice 44 | `slice42-blackout-overlap` | 0028 | 634 / 0 / 0 | 634 (same) | exit 0 |
| 50 | slice 45 | `slice44-create-organization` | 0028 | 646 / 0 / 0 | 646 (same) | exit 0 |
| 51 | slice 46 | `slice45-my-organizations` | 0028 | 661 / 0 / 0 | 661 (same) | exit 0 |
| 54 | slice 49 | `slice46-list-members` | 0028 | 736 / 0 / 0 | 736 (same) | exit 0 |
| 55 | slice 50 | `slice49-integration-idempotent` | 0028 | 738 / 0 / 0 | 738 (same) | exit 0 |
| 56 | slice 51 | `slice50-patch-put-replay` | 0028 | 744 / 0 / 0 | 744 (same) | exit 0 |

## Reading the SQL column
- **Exit 0** on every branch that has migration 0027 or 0028 (slices 38 to 51), the same level as the database.
- **Exit 3 on the ten branches below 0027** (slices 27 to 37, PRs 32 to 40 and 42). Both messages are about the database being **ahead** of the branch, not about the branch's code: branches at 0022 to 0024 stop at the check that every row-level-security table has an actor-mode classification (`idempotent_responses`, created by slice 33, is in the database but not known to those branches); branches at 0025 and 0026 run SQL tests that assert the worker cannot read stored answers, which slice 38 (0027) changed. To see these branches' SQL tests green, they would have to be run against a database built at their own level; that was not done.

## Documents-only pull requests
Checked with `git diff --name-only <base>...<head>`: PRs 31, 41, 45, 48, 52 and 53 change only paths under `docs/` and `CHANGELOG.md`. **PR 30 is not documents only:** besides 14 documents it changes `README.md` and deletes `mobile/README.md` (the removal of the `mobile/` workspace the description says it makes). That is consistent with its title, but "docs" is not the whole of it.

## What this does and does not say
- It confirms, by one fresh run, the test counts I claimed slice by slice, and that none of the 20 branches has a failing Go test, a vet or format problem on its own.
- It says nothing about merge conflicts between branches (slices 48 and 49), about the frontend, or about behaviour the tests do not cover.
- It is not independent of me, ran once (no flaky failure showed, so no reruns), and a CI pipeline would still be the better answer (DR-52).
