# Phase 1 slice 28: staff publish price rules and cancellation policies over HTTP (design)

Status: awaiting approval, 2026-12-31. The owner chose scope A on 2026-12-31. Branch from `main` (slice 27 is in pull request 32, not yet merged; this slice does not depend on it except through the shared files named below, see "Merge order"). Adds routes, one service function, one audit action, contract entries and error rows. No migration, role, grant, dependency or service.

## Intent and why
A court can be created and given hours over HTTP (slice 27), but it cannot be activated without a published price rule, and the venue's refund terms come from a published cancellation policy. Both have services that already write audit events, and no route. Venue staff holding `pricing.manage` (the matrix row "Create / publish price rules and cancellation policy") should set their prices and refund terms themselves; today an operator does it in the database. Money depends on these two settings: what a player pays for a slot and how much is refunded.

## What I found
- `pricing.Publish` and `cancellation.Publish` exist, lock the venue row, validate, store the next version and write one audit event. Both take a `PublishedBy` field for the acting user; empty means a system event. The routes will always set it.
- `price_rules` rows are immutable once published, except that the database allows `published` to `retired` (the trigger lets exactly that change through, and the grants allow the update). **No Go code retires a rule and no audit action exists for it.** Without a retire function a wrong price cannot be corrected: a new rule that overlaps a published rule of the same specificity is refused (`ErrOverlap`).
- Cancellation policies are versions with an `effective_from`; the newest published version at a given time is the one in force, so a new version replaces an old one and nothing needs to be retired. The database also allows `published` to `retired` for policies; this slice does not use it.
- A booking stores its own price (`price_total_minor`, protected by a trigger) and a snapshot of the policy at creation, so retiring a rule or publishing a new policy changes new quotes and new bookings only. I will pin this with a test rather than rely on this reading.
- A court-scoped rule is checked by a database foreign key against the court's venue; a court of another venue would reach the database and come back as a 500. The route has to check it first.
- The contract's `Money` accepts only the currency `THB`.
- The error table already has `pricing.ErrNoRule`, `ErrCurrencyMismatch`, `ErrInvalidInterval`; it has no row for `pricing.ErrInvalidRule`, `pricing.ErrOverlap` or `cancellation.ErrInvalidPolicy`. In slice 25 I decided that an overlap stays a generic 500 because it was a data fault found while quoting; at publish time an overlap is a client mistake and should be a 409 with a code. That changes how `ErrOverlap` is answered on this path only.
- The guard is venue-scoped, so a price rule id needs a new resolver (`PriceRuleResolver`) in the same style as the others.

## Goals
1. `POST /api/v1/venues/{id}/price-rules` (function `pricing.manage`): publish a rule. Body: optional `court_id`, `weekdays` (list of 0 to 6, 0 is Sunday), `from` and `to` (`HH:MM`, `to` may be `24:00`), optional `date_from` and `date_to` (both or neither), `price` (`amount_minor`, `currency` `THB`), `per_minutes`. Answers 201 with the rule, its version and status.
2. `GET /api/v1/venues/{id}/price-rules` (function `pricing.manage`): the venue's published rules.
3. `POST /api/v1/price-rules/{id}/retire` (function `pricing.manage`): body `reason` (required). Answers 200; a rule that is already retired answers 409. Writes one `price_rule.retire` audit event with the reason.
4. `POST /api/v1/venues/{id}/cancellation-policies` (function `pricing.manage`): publish the next version. Body: `customer_tiers` (list of `min_hours_before`, `refund_percent`), `venue_cancel_refund_percent`, optional `reschedule_limit` with `reschedule_notice_hours` (both or neither), optional `check_in_opens_minutes` with `check_in_closes_minutes` (both or neither), optional `effective_from` (default now). Answers 201.
5. `GET /api/v1/venues/{id}/cancellation-policies`: the policy in force now and the next scheduled one, if any (function `pricing.manage`).
6. Every write needs an Idempotency-Key (8 to 128 characters), a strict body, the actor from the session, and writes its audit event in the same transaction. Another organization's ids answer the same generic 404 as unknown ids.
7. Domain errors in the table and in `x-domain-errors`: invalid rule 422 `VALIDATION_FAILED`, overlap 409 `PRICE_RULE_OVERLAP`, invalid policy 422 `VALIDATION_FAILED`, rule not found 404, rule already retired 409 `PRICE_RULE_STATE_CONFLICT`.
8. A court-scoped rule for a court of another venue, or of another organization, answers 422 on `court_id` and never reaches the database constraint.
9. Tests first, watched red; negative controls; `scripts/check.sh` exit 0.

## Non-goals
Venue create, edit, policy values and publish; blackouts; changing a published rule in place (a change is a new rule, optionally after retiring the old one); retiring a cancellation policy; deleting anything; drafts of rules (the service publishes straight away); currencies other than THB; per-court cancellation policies; any change to how quotes are computed; commission or fee configuration (matrix section 6, platform only).

## Anti-goals
A route that changes the price of an existing booking or the refund of an existing refund request; a retired rule that changes what an existing booking paid or what the player was shown at checkout; a published price below zero; an error body that lists other rules or amounts; two rules of the same specificity covering one minute; a venue left with an active court and no rule by accident without any trace (the audit event is the trace).

## Constraints
No migration, no new role or grant, no dependency. Go stdlib plus what the repository uses. Tests first; Go tests with `-p 1`; `scripts/check.sh` exit 0. The money shape follows the contract (`amount_minor` integer, `currency` `THB`).

## Approaches
**A1 (chosen): routes over the existing publish services plus one new `pricing.Retire`.** Small, no migration; the retire function is the only new money-adjacent logic (one UPDATE the database already allows, plus audit). Cost: no in-place edit, so a correction is retire then publish, two calls with a gap between them in which the venue has no rule for that slot (decision 3 below).
**A2: a single "replace" call that retires and publishes in one transaction.** Avoids the gap, but it is a new rule with its own semantics (which rules does it replace?) and a bigger surface for a first slice. Rejected for now.
**A3: only the cancellation policy routes now.** Smallest and has no retire problem, but leaves the price, which is what blocks court activation. Rejected.

## Decisions I made (you can change any of them)
1. **Who may retire a rule:** any holder of `pricing.manage` on that venue (owner, the venue's manager, or staff with the function). A stricter rule (owners and managers only) needs an organization-role check that `membership.Can` cannot make, as with archiving courts in slice 27.
2. **Retiring a rule never refuses**, even when it was the last rule covering an active court: the grid already shows "no price" and holds answer 422 `NO_PRICE_FOR_INTERVAL` (slice 25), and the audit event with the reason is the trace. Alternative: refuse with 409 while an active court would lose its only rule. I recommend not refusing, because it would stop an owner from withdrawing a wrong price quickly.
3. **A correction is retire, then publish.** No atomic replace in this slice. The gap is visible to players as "no price" for that slot.
4. **Limits I chose:** `amount_minor` 0 to 100,000,000 (that is up to 1,000,000.00 THB per unit); `per_minutes` 1 to 1,440; the weekday list has 1 to 7 items without repeats; at most 10 refund tiers; percentages 0 to 100; `min_hours_before` 0 to 8,760; check-in and reschedule-notice values 0 to 1,440 and 0 to 8,760. These are guards against typos, not business rules.
5. **Publishing a policy with `effective_from` in the past is refused** (422 on `effective_from`; only now or later), so a route cannot rewrite which policy applied to bookings already made; a missing value means now.
6. **`ErrOverlap` on publish is 409 `PRICE_RULE_OVERLAP`** (it stays a 500 when found while quoting, as in slice 25: a different path, the same error value, so the table row is answered by the route that publishes, not by `serviceFailure`, which keeps answering 500 for the quote path). The body carries no other rule's id.
7. **Audit reasons are fixed phrases** (`price rule version published`, `price rule retired: <reason from the request>`, `cancellation policy version published`); the retire reason is the staff member's text, limited to 200 characters, as for refunds.

## What is left to the builder
File and test names; JSON field names (snake case, as in the contract); how `pricing.Retire` locks (venue row, as `Publish` does); how the overlap row is kept apart from the quote path; the response shape of the GET lists (the rule and policy fields as stored, plus version and status).

## Open and unverified after this slice (stated now)
Whether a booking keeps its price and policy after a retire or publish is read from the code and a trigger, and pinned by a test in this slice. Not run: several processes publishing at once (the services lock the venue row; one parallel test in one process); time zones other than Asia/Bangkok for date-ranged rules; a real client. No independent review of this slice, of money paths in earlier slices, or of the stack in `main`.

## Merge order
This slice and slice 27 both edit `staff_routes.go`, `domain_errors.go`, the contract JSON and the docs index files. They are independent in behavior. Whichever merges second needs a rebase over those files; I will branch from `main` and say so in the pull request.

## Three questions for the owner
1. Is the scope in the goals and non-goals the whole slice: price-rule publish, list and retire, cancellation-policy publish and read, all under `pricing.manage`, nothing for venues, blackouts, fees or drafts?
2. Do you accept decisions 1 to 3 (any `pricing.manage` holder may retire a rule; a retire is never refused even when it removes the last price of an active court; a correction is retire then publish, with a visible "no price" gap in between)?
3. Do you accept decisions 5 and 6 (a policy cannot take effect in the past; an overlap at publish time answers 409 `PRICE_RULE_OVERLAP`)?
