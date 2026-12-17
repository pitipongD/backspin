# Change record: Extend the Phase 1 entry-gate waiver to slice 44 (create an organization and its first owner)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; T1-REQ-002, AUTHORIZATION_MATRIX section 5 (any verified user creates an organization and becomes OWN), ADR-013, DR-23 (open); T1-AC-066, T1-AC-274; design `docs/superpowers/specs/2026-12-31-phase1-slice44-create-organization-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice44-create-organization.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_44_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: chose scope A ("เลือก A เขียนเอกสารออกแบบสไลซ์ 44"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": migration 0028 with a `SECURITY DEFINER` function and no INSERT grant on `organizations`; any signed-in user may create an organization and becomes its owner, at most five owned, no platform approval; privilege-sensitive code stopping at creation), and asked to proceed ("ดำเนินการ").
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- **Migration 0028** adds `app.create_organization(user, legal_name, display_name, max_owned)`, `SECURITY DEFINER`, pinned `search_path`. It trims the names, refuses blank names, an unknown or disabled user and a limit below 1 (SQLSTATE 22023), counts the user's active owner memberships under an advisory lock on the user, refuses past the limit (`organization_limit_reached`), and inserts the organization and one active owner membership. `EXECUTE` goes to `backspin_app` only; `PUBLIC` is revoked. **No INSERT grant or policy is added to `organizations`.** No new role, no dependency.
- `membership.CreateOrganization` calls it, widens this transaction's organization context to the new organization only (so the audit inserts pass row-level security), and writes two audit events: new `organization.create` (added to `audit.Covered`) and `membership.grant`.
- HTTP: `POST /api/v1/organizations` (any signed-in user, `Idempotency-Key` required, replay-wrapped, body exactly `legal_name` and `display_name`, 1 to 200 characters after trimming). 201 `{id, legal_name, display_name, role: "owner"}`; 400 for an unknown field; 409 `ORGANIZATION_LIMIT_REACHED`; 422 for bad names. Limit from `AuthOptions.MaxOwnedOrganizations`, default 5 (provisional). Error table, contract `x-domain-errors` and operation `createOrganization` agree.
- Test support: `testdb.Env.ForgetOrganization`; the contract test's error scan now includes the `membership` package, with its four existing errors listed as not returned by any route yet.

## Why
Nothing could create an organization: `backspin_app` had no INSERT and no policy on `organizations`, and `GrantMembership` needs an existing owner. Without this, a new club cannot onboard without hand-written SQL.

## Impact and risk (privilege-sensitive; no independent review)
- The function takes the user id as a parameter; SQL cannot stop the runtime role calling it with another user's id. The guarantee is that the route passes only the authenticated user and the body cannot name one.
- Like `app.orgs_with_due_holds` (0016), it relies on the function owner bypassing row-level security (a superuser or `BYPASSRLS` owner, as locally). If the production owner role is bound by RLS (ADR-015, undecided), the function must be revisited before use.
- No platform approval or verification of the new organization (DR-23 open); the limit of five is a provisional guard against abuse.
- Created organizations cannot be edited, suspended or deleted through the API, and there is no invitation flow.

## Follow-up
Enter approver name and end date. Decide: the production owner role of definer functions (ADR-015); the limit; approval or verification of new organizations (DR-23); invitations; independent review of this slice.
