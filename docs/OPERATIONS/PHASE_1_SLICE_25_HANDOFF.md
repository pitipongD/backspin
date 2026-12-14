# Phase 1 slice 25 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice25-pricing-errors`, cut from the tip of `phase1-slice24-error-contract` (stacked; pull requests 10 to 25 are open). Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-25-waiver-extension.md` (Extension 26). Design: `docs/superpowers/specs/2026-12-31-phase1-slice25-pricing-errors-and-date-checks-design.md`; plan: `docs/superpowers/plans/2026-12-31-phase1-slice25-pricing-errors-and-date-checks.md`.

**What this is not:** a new route or feature; price administration; reschedule by players. No migration. No independent review.

## What was built
| Area | Files |
|---|---|
| Rows for `pricing.ErrNoRule` (422 `NO_PRICE_FOR_INTERVAL`), `ErrCurrencyMismatch` (422), `ErrInvalidInterval` (400), and documentation rows for the two date errors (422 `VALIDATION_FAILED`) | `internal/platform/httpapi/domain_errors.go` |
| Fixture `NewPartiallyPriced` (open until 22:00, prices until 18:00) | `internal/testfixture/testfixture.go` |
| Tests | `pricing_errors_integration_test.go` (5), direct cases added to `domain_errors_integration_test.go`; `publishReschedulePolicy` extracted in `staff_reschedule_integration_test.go` |
| Contract | `availability.ErrInvalidDate` and `report.ErrInvalidDate`: 422 `VALIDATION_FAILED` (were 400 `INVALID_REQUEST`) |

## Verified by actual runs (2026-12-31)
- **Reproduction before the fix:** with the unchanged code, `TestPricingErrors_HoldOnAnUnpricedHourIs422` and `TestPricingErrors_RescheduleOntoAnUnpricedHourIs422AndChangesNothing` failed with status 500 and body `INTERNAL_ERROR` (`An unexpected error occurred.`). The grid and overlap tests passed on the unchanged code, as expected.
- `bash scripts/check.sh` exit 0. `go test -race -p 1 -count=1 -v ./...` exit 0: **494 passed (top-level), 0 failed, 0 skipped** (489 before; 5 new). 18 SQL test files (unchanged). httpapi and contract packages `-race -count=5` passed.
- Controls that failed the intended tests and were restored: `ErrNoRule` row removed; `ErrNoRule` mapped to 409; `ErrInvalidInterval` mapped to 422; an overlap row added; date row with 400 (table only); contract only changed; the report route answering 400.

## Process disclosure
The 500 was shown first, as approved. I did not reproduce `ErrCurrencyMismatch` and `ErrInvalidInterval` through a route (no fixture reaches them; the currency rule needs two rules of different currencies in one quote, which price publishing refuses); they are covered only by the direct `serviceFailure` test. A leftover identity helper from my first draft of the new fixture world was removed before the first run. Self-review only; no subagent.

## Rulings made while building
1. **Rows exactly as the contract** for the pricing errors.
2. **Overlap stays a 500** and has no row; a test pins the generic body.
3. **Date checks stay 422** and the contract changed (the only exception to "the contract is the authority"); the two date rows document the routes' own answers, which are not produced by `serviceFailure`, and a test compares the routes with the rows.
4. **No-price answer is public information:** the grid already says `no_price`, so the 422 reveals nothing new.

## Not built, not verified
`ErrCurrencyMismatch` and `ErrInvalidInterval` through a real request; other routes that might quote prices (none known); no independent review of slices 14 to 25.

## Decisions that can force rework
Whether a price overlap should block publishing earlier (it is checked when publishing through the service, but a direct database insert can still create it).
