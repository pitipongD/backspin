# Phase 1 review package 5 (slices 44 to 46, pull requests 49 to 51) and the owner's decisions

**Status:** Draft, 2026-12-31, written on branch `phase1-slice47-review-package-5`, cut from `main` at `9681564`. Facts were gathered with the commands in section 8 on that date. It follows package 4 (slices 40 to 42, on the slice 43 branch, pull request 48, not merged), package 3 (slice 40 branch, pull request 45), and package 2 (slice 36 branch, pull request 41).

## 1. Read this first

**The author of this package is the author of the code, and is not the reviewer.** Everything below is one model's account of its own work; no other person or model has read any of it. This is a map for an independent reviewer, **not an assurance**: it gives no verdict, says nothing is "ready" or "safe", and lists what its author could not or did not check. No pull request, branch or file outside this branch was changed. Nothing was merged, closed, retargeted or commented on.

**One thing this package could not do:** the integration trial of earlier packages (the tip of the chain merged with slices 27, 28 and 30 in a throw-away worktree) was attempted and **not completed**. Resolving by keeping both sides left eight Go files and the contract JSON unable to compile or parse, and a hand resolution was not done. So there is **no test result for a merged tree in this package**; only the measured conflicts in section 7.1. The worktree was removed and verified gone.

## 2. Owner decisions, one page

Each is a decision only the owner can take; the source says where it was raised and what it unblocks.

| # | Decision | Source | Unblocks |
|---|---|---|---|
| 1 | **Production owner role of definer functions (ADR-015).** `app.create_organization` (and `app.orgs_with_due_holds`, 0016) write rows that `FORCE ROW LEVEL SECURITY` would hide, so they work only if the function owner bypasses row-level security (superuser or `BYPASSRLS`, as locally). Whether production uses such a role is undecided. | slice 44 handoff and change record | merging slice 44 safely |
| 2 | **How to identify a person to add to an organization** (look-up by email, invitation with a token, or other). Look-up by email lets an owner test which emails have accounts; invitations need a table and probably sending email (a new external service, which needs approval). | package 5 (this), slices 44 and 46 | grant and invite routes |
| 3 | **Does a new organization need platform approval or verification (DR-23, open)?** Slice 44 lets any signed-in user create one, capped at five owned (provisional). | slice 44 | production onboarding rules |
| 4 | **The five-organization cap**, and the 100 (slice 45) and 200 (slice 46) row caps with no pagination. | slices 44 to 46 | final numbers |
| 5 | **Email in the member list (slice 46):** shown to owners and to managers and `staff.manage` staff for their venues; whether managers may see each other and whether email should be masked. | slice 46 | the revoke and grant screens |
| 6 | **Nine unwrapped POST routes of slices 27, 28 and 30**, and slice 28's error exemption that contradicts slice 29's mapping. Together these fail two tests when the slices are merged. | packages 2 to 4 | merging 27, 28, 30 |
| 7 | **The 24-hour replay window**, and the database not enforcing the age rule (only the job does). | slices 33, 38, 41 | final retention |
| 8 | **Notification retention (DR-21).** | slices 32, 37, 38 | retention numbers |
| 9 | **Blackout questions:** a late retry of a blackout create gets 409 rather than the existing closure; existing "ghost" closures from before slice 42 are not cleaned up. | slices 41 and 42 | closing slice 42 |
| 10 | **Approver names and end dates** are blank in the change records of every extension since 37 (including 44, 45, 46). | change records | the records being complete |
| 11 | **Merge order of the stack and retargeting** (35 pull requests are open; none merged). | section 7.3 | everything |
| 12 | **An independent review** of slice 44 in particular. | this package, section 5 | confidence in the privileged path |

## 3. The stack

| PR | Slice | Branch | Base | Size against its parent |
|---|---|---|---|---|
| 49 | 44 | `phase1-slice44-create-organization` | slice 42 branch (PR 47) | 21 files, +1027 -31 (1 commit) |
| 50 | 45 | `phase1-slice45-my-organizations` | slice 44 branch (PR 49) | 13 files, +512 (1 commit) |
| 51 | 46 | `phase1-slice46-list-members` | slice 45 branch (PR 50) | 13 files, +723 (1 commit) |

Production code outside `docs/`:
- **44:** `migrations/0028_create_organization.sql` (the function); `membership/organization.go`; `httpapi/organization_routes.go`; `audit/actions.go` (+`organization.create`); `httpapi/auth.go` (`MaxOwnedOrganizations`); `domain_errors.go` (+1 row); `server.go`; `testdb/testdb.go` (a test-support helper); contract (`createOrganization`, error entry).
- **45:** `membership/my_organizations.go`; `httpapi/my_organizations_routes.go`; contract (`listMyOrganizations`); `server.go`.
- **46:** `membership/members.go`; `httpapi/member_routes.go`; contract (`listMembers`); `server.go`.

**One new migration in the whole package (0028).** Migrations in the stack that `main` (which stops at 0022) lacks: 0023 to 0028. Tests at the slice 46 head: **661 passed, 0 failed, 0 skipped** (`-race`, own run), up from 621 at slice 42.

## 4. What to read first

1. `backend/migrations/0028_create_organization.sql` (the whole function and its comment) and `PHASE_1_SLICE_44_HANDOFF.md`.
2. `backend/tests/sql/create_organization_test.sql`, then `membership/organization.go` (the widening of `app.org_ids` and the two audit events).
3. `httpapi/organization_routes.go` (what the body cannot do).
4. `membership/members.go` for the scope rules; `PHASE_1_SLICE_46_HANDOFF.md`.
5. `membership/my_organizations.go` (short).

## 5. Risk areas and ways to try to break each

### 5.1 Slice 44: the definer function
- **Spoofed user id:** the function takes the user id as a parameter. Try calling it as `backspin_app` with another user's id: it succeeds (the SQL test says so in its header). Check that the route is the only caller and that no body field reaches it.
- **Owner role:** run the migration against a database whose owner role is bound by RLS and see the function fail. Not done by the author.
- **The INSERT grant:** try `INSERT INTO organizations` as `backspin_app`: refused (SQL test). Not tried on a scratch database with the grant added.
- **Limit race:** the advisory lock on the user; remove it and the simultaneous-creation route test fails (control done). Try other concurrency, such as two users at once (no shared state expected).
- **Context widening:** the transaction's `app.org_ids` is widened to the new organization only so the audit rows pass RLS; check it cannot widen to anything else.
- **Replay:** a retry with the same key returns the first answer and creates no second organization (tested); after the 24-hour expiry a retry creates a second (the same limit as every replay route).
- `membership.ErrInvalid` has no domain mapping: a disabled user holding a live token would get a 500.

### 5.2 Slice 45
Read-only. Try an expired role next to a live one (the test added after the first control failed no test); the route tests alone do not pin the user filter.

### 5.3 Slice 46
- Try to see an owner or another venue as a manager; try a `staff.manage` holder on venue 1 asking about venue 2.
- Try asking as a non-member and compare with an unknown organization: both 404 and the same body (tested).
- Emails are personal data; the log test covers the success path only.
- A `staff.manage` holder sees other managers of the same venue (decision 5).

## 6. Open items beyond the decisions
- **Records:** approver names and end dates blank (decision 10).
- **Unpinned:** the route tests for slice 45 do not pin the user filter by themselves; three slice 46 route tests were guards that passed before the route existed.
- **Not examined by any slice:** replay after expiry on slices 27, 28, 30 (not merged); the revoke and grant paths over HTTP (no route exists); the production role question.
- **No independent review of any slice in this stack.**
- The gate status and backlog on `main` still stop at slice 26 (they live on the branches); pull requests 11 to 26 look open though their commits are in `main`.

## 7. Merge facts and a proposed order

### 7.1 Conflicts of the slice 46 head with the standalone slices (`git merge-tree`, 2026-12-31)
- vs slice 27 (PR 32): exit 1, **10** files: `CHANGELOG.md`, `audit/actions.go`, `contract/contract_test.go`, `payment/audit_integration_test.go`, `httpapi/domain_errors.go`, `httpapi/staff_routes.go`, `openapi-v1.json`, the entry-gates waiver record, `PHASE_1_GATE_STATUS.md`, `AUTHORIZATION_MATRIX.md`.
- vs slice 28 (PR 33): exit 1, **13** files: the same kinds, plus `domain_errors_integration_test.go`, `resolve.go`, `PHASE_1_BACKLOG.md`.
- vs slice 30 (PR 35): exit 1, **11** files: as for 27 plus `PHASE_1_BACKLOG.md` and `domain_errors_integration_test.go` is absent.
Package 4 measured 8, 12 and 10 for the slice 42 head; slices 44 to 46 add `contract_test.go`, `payment/audit_integration_test.go` and `server.go`-adjacent registration to the shared hot spots.

### 7.2 The integration trial
Attempted in a throw-away worktree (slice 46 head, then slices 27, 28 and 30 in that order). A strategy-option merge is not supported, an attribute-based union did not apply, and keeping both sides of every conflict left `audit/actions.go`, `domain_errors.go`, `contract_test.go`, `payment/audit_integration_test.go`, `domain_errors_integration_test.go`, `resolve.go` and `staff_routes.go` not compiling and the contract JSON invalid. A hand resolution was not done. **No merged-tree result exists in this package.** Worktree removed; `git worktree list` shows only this checkout.

### 7.3 A proposed merge order (for the owner; nothing here has been done)
1. Documents-only pull requests (41, 45, 48 and this one), base `main`.
2. The chain in order, retargeting each to `main` after its base merges (the owner's action): 34 (slice 29, migration 0023), 36, 37 (0024), 38 (0025), 39, 40 (0026), 42, 43 (0027), 44, 46, 47, **49 (0028)**, **50**, **51**.
3. Slices 27, 28 and 30 (32, 33, 35) one at a time, after decision 6.
Reasons: migrations apply in order; slices 44 to 46 touch the same shared files as 27, 28 and 30, so whichever merges second resolves those conflicts by hand.

## 8. How to reproduce the facts
```bash
gh pr list --state open --limit 100 --json number,baseRefName,headRefName
git diff --shortstat phase1-slice42-blackout-overlap phase1-slice44-create-organization
git merge-tree --write-tree --name-only phase1-slice46-list-members phase1-slice27-court-setup
git ls-tree --name-only main backend/migrations/ | tail -1
bash scripts/db.sh migrate && bash scripts/db.sh test
cd backend && go test -race -p 1 -count=1 ./...    # on the slice 46 head
```

## 9. Statements that have become wrong
- Package 4 (slice 43 branch): it lists the stack as ending at slice 42; 621 tests are now 661 at the slice 46 head; its list of migrations "0023 to 0027" is now 0023 to 0028; its merge order stops before 44 to 46.
- `PHASE_1_SLICE_44_HANDOFF.md` says "stacked on slice 42 (pull request 47)"; correct. Its test count (634) was the count at slice 44; 661 now.
- `PHASE_1_SLICE_45_HANDOFF.md` and `_46_` give their own counts (646, 661) correctly at their heads.
- Carried from earlier packages and not changed here: the gate status and backlog on `main` stop at slice 26; pull requests 11 to 26 still appear open.
