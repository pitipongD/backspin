# Phase 1 slice 30 (Troops): venue setup routes — design

**Status:** Draft for owner approval, 2026-12-31. Branch `phase1-slice30-venue-routes`, cut from `main` at `9681564`. Planned change record: Extension 31. Requirements: T1-REQ-002 (T1-AC-006, 007, 082, 083), AUTHORIZATION_MATRIX rows "Create / edit venue draft", "Submit venue for review", "Publish / unpublish venue". The owner chose this scope ("เลือก A") on 2026-12-31.

## Intent and why
Today a venue can only be created by a seed script or SQL. For the Troops pilot the organization's owner should be able to create the venue, set its slot and hold rules, submit it, and publish it once it is approved, without a developer touching the database. This is the last piece of backlog item 5 that has no HTTP surface; courts (slice 27), hours, prices and policies (slices 27 and 28) and blackouts (slice 29) already have one.

## Goals
- An owner creates a venue (name, IANA timezone, policy values) as a `draft`, and the venue and its policy row are written in one transaction.
- An owner or the manager of that venue lists and reads venues, edits name, timezone and policy values, submits for review, publishes and unpublishes.
- Every status change follows one transition table in code (T1-REQ-002 §5, the pairs unlisted are invalid), tested for all pairs.
- Every write needs an Idempotency-Key, uses optimistic concurrency (`version`), and writes one audit event in the same transaction.

## Non-goals
- **Approve, reject, suspend** (platform reviewer and operations, REQ-022). Platform roles and MFA do not exist yet, and an owner may never approve their own venue (T1-AC-083). A venue stays `pending_review` until a platform operator moves it by database action outside this service; this is a stated gap, not a feature.
- Organization creation and editing; address, geo, contact, facilities, photos (no columns; a migration is not part of this slice); staff invitation; archive; re-review submissions table; any migration, role, grant or dependency.
- Notifications, public venue search, the player-facing published-venue read (already exists).

## Constraints
- Go 1.27.4, Fiber v3, pgx v5, stdlib only. Backend only, no frontend change.
- Tenant isolation as everywhere: foreign and unknown venue ids answer the same 404; a missing role answers 403 with an `authz.denied` security event.
- Policy values stay configurable per venue (DR-25), validated by bounds, never defaults. Clients never send status, version-less updates, organization of an existing venue, or ids of other rows.

## Approaches considered
1. **Owner and manager lifecycle over HTTP, approval stays outside (chosen).** Smallest slice that lets the pilot operate; reuses the existing RLS grants (venues and venue_policies are already insert/update for the app role); no migration. Cost: the approval step is manual for now.
2. **Also add a minimal platform-operator approve/reject route.** Closes the loop end to end, but needs a platform role, MFA and two-person rules that the authorization matrix requires and that are unbuilt; a shortcut would be a security decision made inside a venue slice. Rejected.
3. **Venue create/edit only, no submit or publish.** Even smaller, but leaves the owner with nothing to do after creation; the transition table is the part worth getting right now. Rejected.

## Design
**Authorization.** The function catalogue has no venue-management function, and the matrix gives these actions to owners and managers only (staff never). So the guards are role-based: new `membership.IsOwner(ctx, tx, actor, org, now)` for create, and `membership.CanManageVenue(ctx, tx, actor, org, venue, now)` (owner of the organization, or manager of that venue) for everything else; both read memberships at call time (revocation applies at once, T1-AC-077). A new guard `RequireVenueRole` resolves the venue with the existing `VenueResolver` and denies with the same 403 and `authz.denied` event as `RequireFunction`.

**Routes** (all under `/api/v1`):
| Route | Who | Result |
|---|---|---|
| `POST /organizations/{id}/venues` | owner of that organization | 201, venue `draft`, `version` 1, policy row written together (ruling made during execution: the contract rule T1-AC-066 forbids an `organization_id` in request bodies and responses, so the organization is in the path; the same 403 answers a non-owner, a foreign organization and an unknown one) |
| `GET /staff/venues` | owner or manager | venues the caller may manage, at most 100, by name (the paths `GET /venues` and `GET /venues/{id}` already belong to the player reads of published venues, so the staff reads live under `/staff`; ruling made during execution) |
| `GET /staff/venues/{id}` | owner or manager of it | venue with policy |
| `PATCH /venues/{id}` | owner or manager of it | edits `name`, `timezone`, policy fields; body carries `version`; 200 with the new version |
| `POST /venues/{id}/submit` | owner or manager of it | `draft` to `pending_review` |
| `POST /venues/{id}/publish` | owner or manager of it | `approved` or `unpublished` to `published` |
| `POST /venues/{id}/unpublish` | owner or manager of it | `published` to `unpublished` |

Venue JSON: `id`, `name`, `timezone`, `status`, `version`, `policy {slot_minutes, booking_horizon_days, hold_ttl_seconds, buffer_minutes}`.

**Transition table** in `court` (`VenueCanTransition(from, to)`), exactly §5: `draft`→`pending_review`; `pending_review`→`approved`/`rejected`; `rejected`→`draft`; `approved`→`published`; `published`→`unpublished`; `unpublished`→`published`; `approved`/`published`/`unpublished`→`suspended`; `suspended`→`unpublished`; `approved`/`published`/`unpublished`→`pending_review`. The HTTP routes reach three of them (submit, publish, unpublish); `rejected`→`draft` is not offered because rejection is not reachable here. The table is complete so the later platform slice reuses it.

**Readiness.** Submit needs a policy row (always true for created venues) and at least one non-archived court. Publish needs at least one `active` court (T1-AC-007); a failure answers 422 `VENUE_NOT_READY` listing what is missing (the existing `ActivationError` style).

**Edit rules.** `name` and policy values may change in any status except `archived`. `timezone` may change only while the venue is `draft` or `rejected`: changing it on an approved or published venue would force re-review (T1-AC-085) with an open listing rule (OD-7), and after bookings exist its effect is undecided (OD-5), so both are refused with 409 `VENUE_STATE_CONFLICT`. A stale `version` answers 409 `VERSION_CONFLICT`. Timezone must load as an IANA name (T1-AC-082; empty, `Local`, and names with path tricks are rejected, 422).

**Validation bounds (my calls, easy to change):** name 1–120 characters after trim; `slot_minutes` 15–240; `booking_horizon_days` 1–365; `hold_ttl_seconds` 60–3600; `buffer_minutes` 0–120. Strict JSON, unknown fields 400.

**Audit.** New covered actions `venue.create`, `venue.edit` (detail lists the changed field names, not the values of policy), `venue.submit`, `venue.publish`, `venue.unpublish`, each target type `venue`, each emitted exactly once in the same transaction; added to `audit.Covered` with exercisers.

**Errors.** New rows in the error table and `x-domain-errors`: `court.ErrVenueNotFound` 404 (generic body), `ErrVenueTransition` 409 `VENUE_STATE_CONFLICT`, `ErrVenueVersionConflict` 409 `VERSION_CONFLICT`, `ErrVenueNotReady` 422 `VENUE_NOT_READY`, validation 422 `VALIDATION_FAILED`. Contract gains seven operations and their schemas.

**Tests (summary; the plan lists them).** Full transition table (all 64 pairs); owner/manager/staff/foreign-org/unauthenticated matrix per route with denial-event counts; 404 body identical for foreign and unknown; create writes venue and policy atomically (a bad policy leaves no venue); version conflict with two parallel edits (one wins); timezone rules; readiness failures; submit/publish/unpublish happy path ending with a hold succeeding on a published venue with an active court; audit exactly one event each, with the actor; contract tests both ways.

## Left to the builder
File names (`court/venue_setup.go`, `httpapi/venue_routes.go`), JSON field order, SQL of the list query, how `version` is compared inside the update (a conditional `UPDATE ... WHERE version = $n`).

## Risks and open items
- The approval gap above: until a platform slice exists, `pending_review` to `approved` is a manual database action by whoever runs the pilot; this must be said in the handoff and the change record.
- An owner holding several organizations names the organization in the path on create; a venue's organization can never be changed afterwards.
- No independent review of any slice has happened; this is another self-reviewed slice.

## Questions for the owner (approve or change each)
1. **Approval stays outside this slice** (platform reviewer not built; no shortcut route). The pilot operator moves `pending_review` to `approved` by hand, and the handoff says how. OK?
2. **Timezone is editable only in `draft` or `rejected`;** name and policy values stay editable in any status except `archived`. OK?
3. **Who may do what:** only an organization owner creates a venue; an owner or that venue's manager edits, submits, publishes and unpublishes; venue staff never, whatever functions they hold. OK?
