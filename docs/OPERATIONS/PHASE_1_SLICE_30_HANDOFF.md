# Phase 1 slice 30 (Troops): handoff note for review

**Status:** Draft, 2026-12-31, branch `phase1-slice30-venue-routes`, cut from `main` at `9681564` (not stacked on slices 27, 28 and 29). Change record: `CHANGE_RECORDS/2026-12-31-phase-1-slice-30-waiver-extension.md` (Extension 31). Design: `docs/superpowers/specs/2026-12-31-phase1-slice30-venue-routes-design.md`. Plan: `docs/superpowers/plans/2026-12-31-phase1-slice30-venue-routes.md`. Nothing committed or pushed when this was written.

## What was built
- `court/venue_setup.go`: transition table (all 64 pairs tested), `CreateVenueDraft`, `EditVenue`, `SubmitVenue`, `PublishVenue`, `UnpublishVenue`, `LoadVenue`, bounds, five audit actions in `audit.Covered`.
- `membership.IsOwner`, `membership.CanManageVenue`; guard `RequireVenueRole` (the guard body is now shared with `RequireFunctionFor`).
- Routes: `POST /api/v1/organizations/{id}/venues`, `GET /api/v1/staff/venues`, `GET /api/v1/staff/venues/{id}`, `PATCH /api/v1/venues/{id}`, `POST /api/v1/venues/{id}/submit|publish|unpublish`; five error rows; OpenAPI operations `createVenue`, `listStaffVenues`, `getStaffVenue`, `updateVenue`, `submitVenue`, `publishVenue`, `unpublishVenue`.
- Tests: 8 in `court`, 2 in `membership`, 12 in `httpapi`, 5 audit exercisers, extra cases in the service failure branch test.

## How a venue gets approved today (read this)
Approval is **not built**. After the owner submits a venue (`pending_review`), the pilot operator must move it to `approved` by hand in the database, for example `UPDATE venues SET status = 'approved', version = version + 1 WHERE id = '<venue id>' AND status = 'pending_review';` run as the database owner. That statement writes **no audit event** and is not reviewed by a second person; the owner can then publish over HTTP. The tests do the same update with the owner connection. A platform reviewer slice (platform roles, MFA, two-person rules) must replace this.

## Verified by actual runs (2026-12-31)
- `bash scripts/check.sh` exit 0 on the finished branch ("all local checks passed"); 18 SQL test files (no migration). One earlier run of it failed in `platform/jobs` (`TestRunOnce_RunsDueJobAndReschedules` and `TestRunOnce_JobErrorStoresClassOnly`: "next run in 44m59s, want about an hour") because the machine's clock jumped about 15 minutes during that run; this slice does not touch that package, it passed three times in a row alone and the full rerun passed. The test compares `time.Until` with a wall clock, so it is sensitive to a paused machine.
- `go test -race -p 1 -count=1 -v ./...` exit 0: **516 top-level passed (494 on `main` plus 22 new), 0 failed, 0 skipped**, 21 packages ok.
- `-count=5` with `-race` on court, membership, httpapi, contract, payment, audit: exit 0 (first run before the self-review fix); court and httpapi again after it, also exit 0.
- Controls, each restored and diff-checked: one transition pair dropped, timezone edits in any status, manager of any venue, audit dropped from submit, publish without the active-court check (all failed); guard on the wrong function, create without the owner check (first build failed on an unused variable, redone, failed), 409 rows removed, not-found row answering 409, manager list returning every venue, version check removed, readiness gate removed, contract entry removed, tenant field back in the request, route marked not implemented (all failed).
- **Did not fail:** removing the row lock (`FOR UPDATE`) alone, three runs in a row. The edit and the status change are conditional updates (`WHERE version = n`, `WHERE status = from`), so one winner is guaranteed without the lock; removing both the lock and the version condition did fail. The lock is kept; its value is not pinned by a test.

## Rulings made while building
1. **Create is `POST /organizations/{id}/venues`, not a body `organization_id`.** The contract test for T1-AC-066 forbids tenant fields in request bodies and responses, and the authorization matrix says a client-supplied tenant is never used. This changes the approved design's wording (not its rule: only an owner of that organization). The venue JSON has no `organization_id`. A non-owner, a foreign organization and an unknown one all answer the same 403.
2. **Staff reads are `/staff/venues` and `/staff/venues/{id}`:** `GET /venues` and `GET /venues/{id}` already serve the player reads of published venues.
3. **A user with no active membership in the venue's organization gets 404 plus a denial event**, not 403 (the venue is invisible to them under row-level security, as on every other staff route); a member without the role gets 403. The plan said 403 for both.
4. **Self-review finding, fixed test first:** a name edit on a venue without a policy row failed validation of the zero policy; the policy is now validated and written only when an edit carries policy values (`TestEditVenue_NameOnlyOnAVenueWithoutPolicyRow`).
5. Changing the timezone to the value it already has is allowed in any status (nothing changes); `venue.edit` detail then still lists the field name.
6. The contract test now also compares PATCH routes and scans the `court` package; three existing court errors are listed as "not in this contract". Slice 27 (PR 32) edits the same lines and the court errors, so whichever merges later rebases.

## Not built, not verified
- **Not built:** approve, reject and suspend (platform reviewer); address, geo, contact, photos (no columns, would need a migration); organization routes; archive; re-review on sensitive edits (instead the timezone is frozen after draft or rejected); notifications; any change to published-venue search.
- **Not verified:** no independent review (a self-review by the author only); no real-client test; the list route loads each venue in a separate query (at most 100); the Idempotency-Key is only checked for shape, as on all other routes.

## Decisions that can force rework
Who may approve venues and how (platform roles, MFA, audit of the manual step); whether a manager may also create venues; whether the timezone freeze should be replaced by re-review (OD-7); slices 27 to 30 touch the same registration, error table, contract and audit files, so rebases are needed in whichever order they merge.
