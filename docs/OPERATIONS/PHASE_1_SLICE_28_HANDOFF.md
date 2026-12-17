# Phase 1 slice 28 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice28-price-and-policy-routes`, cut from `main` (slices 9 to 26 are in `main` through pull request 29, unreviewed; slice 27 is in pull request 32, not merged when this was written). Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-28-waiver-extension.md` (Extension 29). Design: `docs/superpowers/specs/2026-12-31-phase1-slice28-price-and-policy-routes-design.md`; plan: `docs/superpowers/plans/2026-12-31-phase1-slice28-price-and-policy-routes.md`.

**This is the author's own account. No one else has reviewed it.** Slices 9 to 27 are also unreviewed (`PHASE_1_REVIEW_PACKAGE.md`). This slice moves money settings: prices and refund terms.

## What was built
- `pricing.Retire(ctx, tx, actorID, ruleID, reason)`: one conditional UPDATE `published` to `retired` (the only change the database allows), venue row lock, one `price_rule.retire` audit event with the reason; errors `ErrRuleNotFound`, `ErrRuleRetired`. `cancellation.LoadScheduled` (earliest version that takes effect later); `LoadPublished` and it share one loader.
- `httpapi/price_rule_routes.go`: `POST` and `GET /api/v1/venues/:id/price-rules`, `POST /api/v1/price-rules/:id/retire`; `PriceRuleResolver`. `httpapi/policy_routes.go`: `POST` and `GET /api/v1/venues/:id/cancellation-policies` (`{in_force, scheduled}`). All under `pricing.manage`; writes need an Idempotency-Key and strict JSON.
- Table rows `pricing.ErrInvalidRule`, `ErrRuleNotFound`, `ErrRuleRetired`, `cancellation.ErrInvalidPolicy`; contract: five operations, schemas, four `x-domain-errors` entries; two entries left the contract test's "internal" map and the reason of `pricing.ErrOverlap` changed.

## Verified by actual runs (2026-12-31)
- `go test -race -p 1 -count=1 -v ./...` on the tree before the last fix: **516 top-level passed, 0 failed, 0 skipped, 21 packages ok** (baseline on the slice 25/26 tree: 494; 22 more, counting new top-level tests). After the last fix (below) the `httpapi` and `contract` packages were rerun green, and `TestPriceRules_` and `TestPolicies_` five times (`-count=5`); the full suite was not rerun after that one-line fix. `-count=5` on `pricing`, `cancellation`, `httpapi`, `contract` before the fix: exit 0. 18 SQL test files (no migration).
- Red first: `Retire` tests failed on a stub; the audit coverage test failed naming `price_rule.retire` before its exerciser existed; the route tests failed with 404/405 before the routes; `LoadScheduled` failed on a stub.
- **Defect found by self-review and fixed with a test first:** a body with `"court_id": ""` published a venue-wide rule (201) instead of answering 422 on `court_id`. The case "empty id" was added to `TestPriceRules_CourtScopeMustBelongToTheVenue`, failed with 201, then passed after the check.
- `bash scripts/check.sh`: exit 0 ("all local checks passed"), run after the last code change and after every document except this line.

## Rulings made while building
1. **The one-minute grace on `effective_from`** (not in the design): a client that stamps "now" slightly before the server clock would otherwise be refused. Cost if wrong: a policy can take effect up to one minute before its publication.
2. **Limits** (design decision 4, mine, not from a requirement): amount 0 to 100,000,000; `per_minutes` 1 to 1,440; at most 10 tiers; `min_hours_before` and notice 0 to 8,760; check-in values 0 to 1,440; `reschedule_limit` 0 to 100; reason 1 to 200 characters.
3. **Field names for pair errors**: when one of a pair is missing the error names the missing one (limit without notice answers on `reschedule_notice_hours`).
4. **The "booking keeps its price" service-level test was written at the HTTP level** (plan Task 1 step 1 named the pricing package): the pricing test package cannot import the booking fixtures without a cycle risk, and the route test reads `price_total_minor` and the policy snapshot through the real hold route.
5. **Contract test red state**: the contract entries and the contract tests were changed together after the routes were green, so I did not watch the contract tests fail before the edit; each entry was then removed in a control and the table and mapping tests failed.
6. **Contract numbering**: this record is Extension 29, because slice 27 carries 28; the pointer line in the waiver file skips 28 until slice 27 merges.

## Controls: what did and did not fail
Failed as expected (each restored, restore checked by `diff` and a green run): status condition removed from `Retire` (twice-retire and parallel tests); audit call removed (audit test, parallel test); guard function swapped on publish and on policy routes; court membership check weakened (court scope test); overlap routed through `serviceFailure` (overlap test); state-conflict row removed and a contract entry removed (table, mapping and retire tests); actor not passed (first route test; the first attempt did not build because of an unused variable and was redone); generic 404 branch disabled (`TestDomainErrors_ServiceFailureBranches`); past-date check removed; `LoadScheduled` returning the latest; in-force query ignoring the date.
**Did not fail:** removing the venue row lock from `Retire` left every test green, because the conditional UPDATE is atomic by itself. The lock is kept so that `Retire` and `Publish` take row locks in the same order; no test pins it. Not claimed as verified.

## Review Focus of the plan, and what pins each
1. Court of another venue, another organization, unknown, not a UUID: `TestPriceRules_CourtScopeMustBelongToTheVenue`.
2. Overlap 409 without other ids or amounts; retire then publish: `TestPriceRules_OverlapIs409AndRetireFreesTheSlot`.
3. Retire twice, 404 identity, reason limits, last rule retired: `TestPriceRules_RetireErrors`, `..._FunctionsAreSeparateAndOtherOrganizationIs404`, `..._RetiringTheLastRuleIsNotRefusedAndABookingKeepsItsPrice`.
4. A booking keeps its price and its policy snapshot: the last test above and `TestPolicies_ABookingKeepsItsSnapshot`.
5. Past `effective_from`, scheduled policy, venue with no policy: `TestPolicies_EffectiveFromInThePastIsRefused`, `..._ScheduledPolicyAppliesOnlyFromItsDate`, `..._NoPolicyAnswersNullNotAnError`.
6. Other functions answer 403: both `FunctionsAreSeparate` tests.

## Not built, not verified
Venue create, edit, policy values, submit, approve and publish; blackouts; fees and commission; atomic replace of a rule; retiring a cancellation policy; drafts; per-court policies; a key store for HTTP writes (a repeated publish with the same key makes a second rule or version; not pinned by a test in this slice). Not run: several processes publishing at once (the services lock the venue row; the parallel test uses goroutines in one process); date-ranged rules in a time zone other than Asia/Bangkok; a real client; timing differences between 403 and 404. Retiring a rule while a hold is being created was not tested. No independent review of this slice or of the stack under it.

## Decisions that can force rework
Who may retire a rule (any `pricing.manage` holder now; owners and managers only would need an organization-role check); whether retiring the last rule of an active court should be refused with 409; whether the gap between retire and publish (slot shows "no price") is acceptable or an atomic replace is needed first.
