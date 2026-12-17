# Change record: Extend the Phase 1 entry-gate waiver to slice 27 (court setup routes)

- **Date:** 2026-12-31
- **Decision or change ID:** AUTHORIZATION_MATRIX (functions `courts.manage` and `hours.manage`); T1-REQ-003 (court inventory, operating hours); extends `2026-11-30-phase-1-entry-gates-waiver.md` and the slice 26 extension; design `docs/superpowers/specs/2026-12-31-phase1-slice27-court-setup-routes-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice27-court-setup-routes.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope A (court and hours routes), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ") and the plan with inline (Native) execution. The approving person's name is not recorded in the repository. End date of the waiver: **to be entered**.
- **Requested by:** Product owner

## What changes
- Four routes: `POST /api/v1/venues/{id}/courts`, `PATCH /api/v1/courts/{id}`, `POST /api/v1/courts/{id}/status` (function `courts.manage`) and `PUT /api/v1/courts/{id}/operating-hours` (function `hours.manage`). All need an Idempotency-Key, answer 404 for another organization's ids exactly as for unknown ids, and write one audit event in the same transaction (`court.create`, `court.update`, `court.status`, `court.hours_replace`).
- Service functions `court.Create`, `Edit`, `Load`, `ChangeStatus`, `ChangeHours` (new file `internal/court/setup.go`); the older functions are unchanged.
- Rules: archiving is refused over this route (the matrix leaves it to owners and managers, and a function guard cannot tell them from staff); a court in `maintenance` or `suspended` keeps its bookings and only new holds are refused (maintenance conflicts are DR-17, undecided); hours changes never rewrite the past: with windows on record the date must be later than the venue-local today (default tomorrow), a date on or before an existing window's start answers 409 `HOURS_CHANGE_CONFLICT`; a court with no windows yet may start today.
- Domain errors in the table and in `x-domain-errors`: `court.ErrNotFound` (404), `ErrInvalidTransition` (409 `COURT_STATE_CONFLICT`), `ErrArchived` (409 `COURT_ARCHIVED`), `ErrNotActivatable` (422 `COURT_NOT_ACTIVATABLE`, one field error per missing item), `ErrInvalidWindows` (422 `VALIDATION_FAILED`), `ErrHoursConflict` (409 `HOURS_CHANGE_CONFLICT`). The contract test now compares PATCH and PUT routes and scans the `court` package.
- No migration, role, grant, dependency or service.

## Why
Venue staff could read courts over HTTP but not set them up; an operator had to work in the database. Court setup is a privileged action and had no audit events.

## Impact and risk
A court can reach `active` over HTTP only after an operator publishes the venue and a published price rule exists (no route for either). A repeated create with the same key creates a second court (the HTTP key store is unbuilt). A future-dated hours change cannot be removed or corrected except by a later date (no delete grant). No independent review of this slice or of the stack under it.

## Follow-up
Enter approver name and end date; independent review (slices 9 to 27 are all in or heading to `main` unreviewed); venue create, edit, policy and publish with an organization-role check; blackouts; price rules; court archive; a key store for HTTP writes.
