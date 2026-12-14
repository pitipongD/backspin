# Change record: Extend the Phase 1 entry-gate waiver to slice 28 (price rule and cancellation policy routes)

- **Date:** 2026-12-31
- **Decision or change ID:** AUTHORIZATION_MATRIX (function `pricing.manage`, "Create / publish price rules and cancellation policy"); T1-REQ-006 (price rules), cancellation policy versions; extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 26 extension; design `docs/superpowers/specs/2026-12-31-phase1-slice28-price-and-policy-routes-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice28-price-and-policy-routes.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope A, approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ") and the plan ("ดำเนินการ"; inline execution). The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner
- **Numbering:** this record is Extension 29 because slice 27 (pull request 32, not merged when this was written) carries Extension 28. Until slice 27 merges, the pointer lines in the waiver file jump from 27 to 29.

## What changes
- Five routes, all behind `pricing.manage` on the venue: `POST` and `GET /api/v1/venues/{id}/price-rules`, `POST /api/v1/price-rules/{id}/retire`, `POST` and `GET /api/v1/venues/{id}/cancellation-policies`. Writes need an Idempotency-Key and write one audit event in the same transaction, with the signed-in user as actor (earlier publishes by the fixtures were system events). Another organization's ids answer the same 404 as unknown ids.
- New service function `pricing.Retire` and audit action `price_rule.retire` (reason required, at most 200 characters). The database already allowed `published` to `retired`; no Go code used it, so a wrong price could not be corrected. New loader `cancellation.LoadScheduled` (the next version that takes effect later).
- Rules: a published rule is never edited; a correction is retire, then publish. Retiring is never refused, even for the last rule of an active court: new quotes and holds then answer `NO_PRICE_FOR_INTERVAL`; bookings keep their price and policy snapshot. A court-scoped rule must name a court of the same venue (422 on `court_id`, not a 500 from the foreign key). A policy cannot take effect in the past (one minute of grace). A venue with no policy answers `in_force: null`.
- Domain errors in the table and in `x-domain-errors`: `pricing.ErrInvalidRule` 422, `pricing.ErrRuleNotFound` 404, `pricing.ErrRuleRetired` 409 `PRICE_RULE_STATE_CONFLICT`, `cancellation.ErrInvalidPolicy` 422. An overlap at publish answers 409 `PRICE_RULE_OVERLAP` from the publish route itself; the same error found while quoting stays a 500.
- No migration, role, grant, dependency or service.

## Why
A court cannot be activated without a published price rule, and refunds follow the published cancellation policy; both were set by an operator in the database. They are privileged settings that move money and had no audited route.

## Impact and risk
Prices and refund terms are editable by anyone holding `pricing.manage` on the venue, including staff, and any holder may retire a rule (decision of the owner; a stricter rule needs an organization-role check that does not exist). A repeated publish with the same key makes a second rule or version (HTTP key store unbuilt). Between a retire and the next publish a slot has no price. No independent review of this slice or of the stack under it.

## Follow-up
Enter approver name and end date; independent review (slices 9 to 28); venue create, edit and publish with an organization-role check; blackouts; fees; atomic replace of a rule; a key store for HTTP writes.
