# Phase 1 merge trial 2: the slice 46 head with slices 27, 28 and 30

**Status:** Draft, 2026-12-31, written on branch `phase1-slice48-merge-trial`, cut from `main` at `9681564`. Documents only. This completes the integration trial that review package 5 (`PHASE_1_REVIEW_PACKAGE_5.md`, slice 47, pull request 52) reported as not completed. Author of the resolutions and reader of the results is the same model: **not an independent review, not an assurance**.

## 1. What was done
In a throw-away worktree: the head of `phase1-slice46-list-members` (`b497c93`), then `git merge` of `phase1-slice27-court-setup`, `phase1-slice28-price-and-policy-routes` and `phase1-slice30-venue-routes`, in that order. Every conflict was resolved by hand or by a recorded rule (section 3), the result was committed inside the worktree (with the repository's secret-scan commit hook running; the scanner binary was copied into the worktree because the hook looks for it there), then checked. The worktree was removed and verified gone; nothing from it was kept, pushed or turned into a branch.

## 2. Result
| Check on the merged tree | Result |
|---|---|
| Conflicts | merge 1 (slice 27): 10 files; merge 2 (slice 28): 13; merge 3 (slice 30): 12 |
| `gofmt -l`, `go build ./...`, `go vet ./...` | clean after the resolutions |
| Go suite, first run (`go test -p 1 -count=1 -v ./...`) | **730 passed, 2 failed, 0 skipped** |
| Go suite after removing three stale exemption lines | **731 passed, 1 failed, 0 skipped**, 23 packages ok |
| SQL tests (`bash scripts/db.sh test`, local database at migrations 0001 to 0028) | **22 files, exit 0** |
| `bash scripts/check.sh` on the merged tree | **exit 1**, stopped at the one failing Go test |

The migrations of slices 27, 28 and 30 add none, so the merged tree has 0001 to 0028 and `db.sh migrate` skipped all 28.

### The failures
1. **`TestContract_EveryDomainErrorHasAMapping`** (first run only). `court.ErrInvalidTransition`, `court.ErrInvalidWindows` and `court.ErrNotFound` were "listed as internal and also mapped": slice 30's branch lists them as internal exemptions because it does not contain slice 27, and slice 27 maps them. **A semantic conflict the text merge cannot see.** I removed the three exemption lines in the trial tree (one extra commit there); the test then passes. This is a new finding relative to packages 2 to 4.
2. **`TestIdempotent_EveryMutatingRouteIsWrappedOrExempt`** (both runs; not touched). Nine POST routes are not wrapped for replay: `/venues/:id/courts` and `/courts/:id/status` (slice 27); `/venues/:id/price-rules`, `/price-rules/:id/retire` and `/venues/:id/cancellation-policies` (slice 28); `/organizations/:id/venues`, `/venues/:id/submit`, `/venues/:id/publish` and `/venues/:id/unpublish` (slice 30). These are the same nine as in packages 2 to 4 and are the owner's decision 6.
3. **The other known failure** (slice 28's error exemption against slice 29's mapping) **did not appear** in this merge order: the exemption hunk resolved cleanly by keeping the lines each side removed out (section 3, merge 2). I would not read that as the matter being settled: it depends on this resolution, and a different order or resolution could bring it back.

## 3. Resolution log
Rule used for text hunks by a small script (`zdiff3` markers): where the base side of a hunk is empty, keep ours then theirs; where both sides changed a block, keep ours plus the lines theirs added that are in neither base nor ours. Everything else is listed as a hand resolution.

### Merge 1: slice 27 (phase1-slice27-court-setup) onto slice 46 head — 10 conflicted files
Resolution rule used by a small script (zdiff3 markers): where the base side of a hunk is empty, keep ours then theirs; where both sides changed a block, keep ours plus the lines theirs added that are in neither base nor ours.
- CHANGELOG.md: ours added bullets for slices 29–46, theirs added the slice 27 bullet. Kept both.
- audit/actions.go (2 hunks): the action constants (ours: OrganizationCreate, CourtBlackout; theirs: CourtCreate, CourtUpdate, CourtStatus, HoursReplace) and the Covered list. Kept both; gofmt realigned the const block.
- contract_test.go: both sides edited the package list of the error scan (ours added "membership", theirs added "court"). Hand-merged: both added.
- payment/audit_integration_test.go (2 hunks): exerciser map (ours organization.create, theirs four court.*) and helper functions (ours blackoutFlow, tenantCondition, organizationFlow; theirs courtFlow). Kept both; the diff against ours deletes nothing.
- httpapi/domain_errors.go: import lines (membership, court). Kept both.
- httpapi/staff_routes.go: route registrations (ours registerStaffQueueRoutes and registerBlackoutRoutes, theirs registerCourtSetupRoutes). Kept both.
- openapi-v1.json (3 hunks): paths, schemas and x-domain-errors added by each side. The text hunks cut across objects, so the file was merged structurally (three-way by key, python json; the file round-trips byte for byte): union of both sides' keys, no key changed on both sides.
- docs (CHANGE_RECORDS waiver, PHASE_1_GATE_STATUS, AUTHORIZATION_MATRIX): rows and bullets added by both sides kept; the matrix hunk had only ours changed, kept ours.

### Merge 2: slice 28 (phase1-slice28-price-and-policy-routes) — 13 conflicted files
- CHANGELOG.md, waiver record, PHASE_1_BACKLOG.md, PHASE_1_GATE_STATUS.md: added rows/bullets of both sides kept.
- audit/actions.go: kept ours plus theirs' added `PriceRuleRetire`.
- contract_test.go (internal-error exemption map): ours removed the three blackout lines (slice 29 maps them); theirs reworded `pricing.ErrOverlap` and removed `pricing.ErrInvalidRule` and `cancellation.ErrInvalidPolicy` (slice 28 maps them in its routes). Result: only `pricing.ErrOverlap` with theirs' wording remains. **This is where slice 28's exemption and slice 29's mapping meet; see the test results.**
- domain_errors.go: imports from both sides (`cancellation`, `court`, `membership`).
- domain_errors_integration_test.go: one long map line changed on both sides (ours added `notfound-blackout` and `toomany`, theirs added `notfound-pricerule`). Hand-merged: ours plus `"notfound-pricerule": pricing.ErrRuleNotFound`.
- resolve.go: both sides added a resolver function; the hunks cut across the function, so the closing brace was supplied by hand between them (`BlackoutResolver`, `PriceRuleResolver`).
- staff_routes.go: registrations of both sides kept (`registerPriceRuleRoutes`, `registerPolicyRoutes` added).
- payment/audit_integration_test.go (2 hunks): the exerciser map and helpers of both sides kept; the closing `},` of the `court.blackout_lift` entry supplied by hand.
- openapi-v1.json: structural three-way merge again (paths 47, schemas 55, domain errors 55 after this merge); no key changed on both sides.
- AUTHORIZATION_MATRIX.md: both sides rewrote the same "Implementation status" paragraph. Kept ours' new first paragraph (slice 37) and theirs' rewritten slice 15 paragraph. **Flagged:** theirs' paragraph says blackouts and fees "still have no route", which is stale in the merged tree (slice 29 adds blackout routes). Not edited.

### Merge 3: slice 30 (phase1-slice30-venue-routes) — 12 conflicted files
- CHANGELOG.md, waiver record, PHASE_1_BACKLOG.md, PHASE_1_GATE_STATUS.md: rows/bullets of both sides kept.
- audit/actions.go (2 hunks): venue actions (`VenueCreate`, `VenueEdit`, `VenueSubmit`, `VenuePublish`, `VenueUnpublish`) added to the const block and the Covered list next to ours.
- contract_test.go (3 hunks): HTTP-method list (ours already had PATCH and PUT, theirs PATCH) kept ours; the exemption map kept ours plus theirs' three added `court.*` lines; the package list kept ours (already has membership and court).
- domain_errors.go (2 hunks): imports kept ours (already has court); the venue error rows (`court.ErrVenue*`) added after ours.
- domain_errors_integration_test.go (2 hunks): the map line and the name list hand-merged to carry both `notfound-court` and `notfound-venue`, plus theirs' `venue-notready` and `venue-version` line.
- staff_routes.go (2 hunks): `registerVenueRoutes` registered; in `serviceFailure` both the court activation block (ours, COURT_NOT_ACTIVATABLE) and the venue readiness block (theirs, VENUE_NOT_READY) kept, with the missing closing brace of the first supplied by hand.
- payment/audit_integration_test.go (2 hunks): venue exerciser rows and `venueAuditFlow` kept; the closing brace and blank line of the preceding function supplied by hand.
- openapi-v1.json: structural three-way merge (paths 53, schemas 59, domain errors 60 after this merge); no key changed on both sides.
- AUTHORIZATION_MATRIX.md: both sides edited the slice 15 paragraph; ours' two paragraphs kept and theirs' inserted sentence ("slice 30, ... create venue (owner), edit, submit, publish and unpublish ...") inserted at the position it had in the base paragraph. The paragraph still contains the stale "blackouts and fees still have no route" (flagged in merge 2).

### First full run of the merged tree (after the three merges): 730 passed, 2 failed
1. `TestContract_EveryDomainErrorHasAMapping`: `court.ErrInvalidTransition`, `court.ErrInvalidWindows` and `court.ErrNotFound` were "listed as internal and also mapped". Cause: slice 30's branch lists them as internal exemptions (it does not contain slice 27), while slice 27 maps them in the error table. My merge-3 resolution of the exemption map kept theirs' three added lines. **A merge-induced semantic conflict, not a structural one.**
2. `TestIdempotent_EveryMutatingRouteIsWrappedOrExempt`: nine POST routes not wrapped: `/venues/:id/courts`, `/courts/:id/status` (slice 27); `/venues/:id/price-rules`, `/price-rules/:id/retire`, `/venues/:id/cancellation-policies` (slice 28); `/organizations/:id/venues`, `/venues/:id/submit`, `/venues/:id/publish`, `/venues/:id/unpublish` (slice 30). Same nine as in packages 2 to 4 (owner decision 6).

### Fix applied to the trial tree only
Removed the three stale `court.*` exemption lines from `contract_test.go` (slice 27 maps them). Contract package then passes. The nine unwrapped routes were **not** touched (owner decision).

## 4. What this says about the real merge
- **Effort observed:** about 35 conflicted file-instances over three merges; most are additive (rows, bullets, constants, registrations). The code files that need thought are the same in every merge: `audit/actions.go`, `contract_test.go`, `domain_errors.go`, `staff_routes.go`, `payment/audit_integration_test.go`, `openapi-v1.json`. In the Go files the text hunks repeatedly cut across a function, so a keep-both rule leaves unclosed braces; five such places needed a hand-supplied `}` (listed above). The contract JSON was merged structurally by key and needed no choices.
- **Order matters little for text and a lot for meaning:** the one new failure (section 2.1) came from slice 30 not knowing slice 27. Any order that merges 27 and 30 will meet it.
- **After the real merges, the owner decisions** (nine unwrapped routes) still decide whether the suite is green.
- **Not examined:** a different merge order; merging the chain's other branches first (the chain tip contains them already); what the real pull request retargeting would do to the conflict lists.

## 5. Limits
One order, one set of hand resolutions by the code's author, no reviewer. Results are from commands run on 2026-12-31 in this session; the logs live only in the scratchpad and are summarised here. The resolved tree no longer exists; this log is what is needed to repeat it. `PHASE_1_REVIEW_PACKAGE_5.md` (on the slice 47 branch) says no merged-tree result exists; this document is that result, and that statement is now out of date.

## 6. How to reproduce
```bash
git worktree add --detach /tmp/trial phase1-slice46-list-members
cd /tmp/trial && git merge phase1-slice27-court-setup   # resolve per section 3, repeat for slice 28 and slice 30
cd backend && gofmt -l . && go build ./... && go vet ./... && go test -p 1 -count=1 ./...
cd .. && bash scripts/db.sh test
```
(The commit hook needs `tools/gitleaks` inside the worktree; `scripts/db.sh` needs the repository's `.env` copied in.)
