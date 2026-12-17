# Change record: Extend the Phase 1 entry-gate waiver to slice 30 (venue setup over HTTP)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; requirement T1-REQ-002 (T1-AC-006, 007, 082, 083), AUTHORIZATION_MATRIX venue rows; design `docs/superpowers/specs/2026-12-31-phase1-slice30-venue-routes-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice30-venue-routes.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_30_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope A (venue create, edit and publish over HTTP, "เลือก A เขียนเอกสารออกแบบสไลซ์ 30"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": approval stays outside this slice; timezone editable only in draft or rejected; who may do what) and told me to execute the plan inline ("ดำเนินการ"). One later change to the design, the organization in the create path, is recorded in the handoff as a ruling.
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- **Service** (`court/venue_setup.go`): the venue transition table of T1-REQ-002 §5, `CreateVenueDraft`, `EditVenue` (version check, timezone only in draft or rejected), `SubmitVenue`, `PublishVenue`, `UnpublishVenue`, `LoadVenue`; bounds for name and the four policy values; five audit actions `venue.create`, `venue.edit`, `venue.submit`, `venue.publish`, `venue.unpublish` (all in `audit.Covered`).
- **Roles** (`membership`): `IsOwner` and `CanManageVenue`; guard `RequireVenueRole`. Venue staff are never allowed, whatever functions they hold.
- **Routes:** `POST /api/v1/organizations/{id}/venues` (owner of that organization), `GET /api/v1/staff/venues`, `GET /api/v1/staff/venues/{id}`, `PATCH /api/v1/venues/{id}`, `POST /api/v1/venues/{id}/submit|publish|unpublish` (owner or the venue's manager); five error rows and the OpenAPI operations.
- **No migration, role, grant or dependency.** The contract test now also compares PATCH routes and scans the `court` package for errors.

## Why
A venue could only be created by a seed script or SQL. The pilot operator should be able to create, edit, submit and publish the venue without a developer.

## Impact and risk
Approval, rejection and suspension (a platform reviewer, REQ-022) are **not built**: until they are, a submitted venue stays `pending_review` until an operator moves it to `approved` by a database action outside this service (see the handoff). That action bypasses the audit trail unless the operator records one. An owner can publish only after that step and only with an active court. Timezone cannot be changed once a venue leaves draft or rejected.

## Follow-up
Enter approver name and end date; the platform reviewer slice (platform roles, MFA, approve/reject/suspend with audit); address, contact and photos (need a migration); organization routes; archive; re-review on sensitive edits.
