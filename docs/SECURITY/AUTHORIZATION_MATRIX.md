# Authorization Matrix — P0 (Working baseline)

**Status:** Approved as the working baseline on 2026-11-30 (DR-11, product owner via chat; approver name still to be recorded). Cells remain subject to change through a documented change record; rows for moderator, referee/scorer, coach and guardian are still missing, and MFA applies to all platform roles, organization owners and venue managers. Two-person approval applies to platform-role grants. It covers the P0 resources only; tournament, coaching, membership, community and AI resources are added when their requirements are rewritten.  
**Sources:** Master Specification §8 (roles), BR-001, REQ-001/002/003/005/006/007/017/021/022, ADR-013 (tenant isolation).  
**Default rule:** deny. Anything not granted below is forbidden. A role never implies access to another tenant.

## 1. How authorization is evaluated
For every request: authenticated identity → active grants (`role_grants`, ADR-013) → resource's owning organization, venue or event loaded server-side → (role, action, resource scope) evaluated → result audited when the action is privileged, financial or denied for cross-tenant reasons. Client-supplied tenant, role, price, status or eligibility is never used. PostgreSQL RLS repeats the tenant check as defense in depth.

## 2. Roles
| Code | Role | Scope of grant |
|---|---|---|
| ANON | Anonymous visitor | none |
| PLR | Player (any verified user) | own data; public published data |
| STF | Venue staff / front desk | one or more venues, limited to granted **functions** |
| MGR | Venue manager | one or more venues |
| OWN | Organization owner | the organization and all its venues |
| ORG | Tournament organizer / director | one event (and the organizing organization for event setup) |
| OPS | Platform operations / reviewer | platform |
| SUP | Platform support | platform, tenant data only through an elevation |
| FIN | Platform finance | platform |
| ADM | Platform super admin | platform |

Not covered yet: Guardian (ADR-011), Referee/Scorer and Coach (later requirements), Moderator (REQ-018). One person may hold several roles; evaluation uses the grant matching the resource scope.

**Venue staff functions [PROPOSED]:** `bookings.view`, `bookings.manage`, `checkin`, `courts.manage`, `hours.manage`, `blackouts.manage`, `pricing.manage`, `staff.manage`, `finance.view`, `reports.view`. MGR holds all functions for their venue; OWN holds all for the organization; STF holds only those granted.

**Implementation status (2026-12-24, slice 15; slice 37, 2026-12-31: `GET /me/notifications/unread-count` and `POST /me/notifications/read-all` act only on the caller's own rows through the customer role; slice 35, 2026-12-31: `GET /bookings/{id}/payments` is answered only to the booking's own player through the customer role (anyone else the plain 404); slice 34, 2026-12-31: `GET /venues/{id}/bookings` needs `bookings.view` and `GET /venues/{id}/payments` needs `bookings.manage` for the venue, both read-only; slice 32, 2026-12-31: `/me/notifications` routes are player-only (customer database role, own rows by row level security), no staff function; slice 31, 2026-12-31: closing a court with `cancel_conflicting_bookings` needs `bookings.manage` as well as `blackouts.manage`; slice 29, 2026-12-31: `blackouts.manage` is enforced on the blackout create, list and lift routes, with audit naming the user):** the organization roles OWN, MGR and STF and the ten functions above are implemented at service level in `internal/membership` (`Can`, grant and revoke with audit). Platform roles, MFA and elevation are not. **Update (slice 17):** the functions are enforceable per HTTP route through `httpapi.RequireFunction`; since slice 18 the staff routes use it: availability and booking reads `bookings.view`, daily report `reports.view`, slip verify and reject and no-show `bookings.manage`, check-in and complete `checkin`. Slip verification has no function of its own in the proposed catalogue. **Update (slice 19, 2026-12-25):** players read through the database role `backspin_customer` (published venue data and their own booking rows) over `GET /api/v1/venues`, `/venues/:id`, `/venues/:id/courts`, `/me/bookings`, `/bookings/:id` and `/courts/:id/availability`; player writes are not built. **Update (slice 20, 2026-12-26):** players hold a slot, create a payment intent and submit a slip through `internal/player` with the database confining their writes to their own booking rows (actor mode); cancellation, refund and reschedule by players are not built. **Update (slice 21, 2026-12-27):** a player cancels their own booking through `internal/player` (refund request under the booking's policy); the database confines the writes to the caller's own booking and refund rows; staff cancellation, reschedule and refund decisions by HTTP are not built. **Update (slice 22, 2026-12-28):** venue staff with `bookings.manage` list, approve, reject and complete refunds of their venue; the requester cannot decide their own request; the DR-16 amount threshold and the platform FIN and ADM roles are not built, so any amount can be decided at venue level. **Update (slice 23, 2026-12-29):** venue staff with `bookings.manage` cancel a booking of their venue as the venue and reschedule a confirmed booking within the booking's own policy limits; the refund request of a venue cancel needs a second person to approve; the DR-16 threshold is still not enforced; reschedule by players is not built.
**Implementation status (2026-12-24, slice 15; slice 30, 2026-12-31: create venue (owner), edit, submit, publish and unpublish (owner or that venue's manager) are enforced by role checks, venue staff never; approve, reject and suspend are not built):** the organization roles OWN, MGR and STF and the ten functions above are implemented at service level in `internal/membership` (`Can`, grant and revoke with audit). Platform roles, MFA and elevation are not. **Update (slice 17):** the functions are enforceable per HTTP route through `httpapi.RequireFunction`; since slice 18 the staff routes use it: availability and booking reads `bookings.view`, daily report `reports.view`, slip verify and reject and no-show `bookings.manage`, check-in and complete `checkin`. Slip verification has no function of its own in the proposed catalogue. **Update (slice 19, 2026-12-25):** players read through the database role `backspin_customer` (published venue data and their own booking rows) over `GET /api/v1/venues`, `/venues/:id`, `/venues/:id/courts`, `/me/bookings`, `/bookings/:id` and `/courts/:id/availability`; player writes are not built. **Update (slice 20, 2026-12-26):** players hold a slot, create a payment intent and submit a slip through `internal/player` with the database confining their writes to their own booking rows (actor mode); cancellation, refund and reschedule by players are not built. **Update (slice 21, 2026-12-27):** a player cancels their own booking through `internal/player` (refund request under the booking's policy); the database confines the writes to the caller's own booking and refund rows; staff cancellation, reschedule and refund decisions by HTTP are not built. **Update (slice 22, 2026-12-28):** venue staff with `bookings.manage` list, approve, reject and complete refunds of their venue; the requester cannot decide their own request; the DR-16 amount threshold and the platform FIN and ADM roles are not built, so any amount can be decided at venue level. **Update (slice 23, 2026-12-29):** venue staff with `bookings.manage` cancel a booking of their venue as the venue and reschedule a confirmed booking within the booking's own policy limits; the refund request of a venue cancel needs a second person to approve; the DR-16 threshold is still not enforced; reschedule by players is not built. **Update (slice 28):** `pricing.manage` is enforced per HTTP route for publishing, listing and retiring price rules and for publishing and reading cancellation policies; every holder of the function may retire a rule (the matrix does not say otherwise; a stricter rule needs an organization-role check that does not exist). Corrected in slice 50: routes exist for venue create, edit, submit, publish and unpublish (slice 30), blackouts (slice 29), price rules and cancellation policies (slice 28) and court setup (slice 27); venue approve, reject and suspend (platform steps) and fees still have no route.

## 3. Legend
| Symbol | Meaning |
|---|---|
| ✔ | Allowed within the actor's own scope |
| ✔F | Allowed only with the named function grant on that venue |
| ✔S | Allowed on the actor's own record only |
| ✔R | Read-only, and only through an active, scoped, unexpired support elevation |
| ✔2 | Allowed only after a second authorised person (not the requester) approves |
| ✔M | Allowed with satisfied MFA in the current session |
| — | Denied |

## 4. Identity and access
| Action | ANON | PLR | STF | MGR | OWN | ORG | OPS | SUP | FIN | ADM |
|---|---|---|---|---|---|---|---|---|---|---|
| Register / verify / sign in | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| View and revoke own sessions | — | ✔S | ✔S | ✔S | ✔S | ✔S | ✔S | ✔S | ✔S | ✔S |
| Invite or revoke venue staff | — | — | ✔F `staff.manage` | ✔ (own venues) | ✔ | — | — | — | — | — |
| Grant or revoke event roles | — | — | — | — | — | ✔ (own event) | — | — | — | — |
| Grant or revoke platform roles | — | — | — | — | — | — | — | — | — | ✔2 M |
| Read another user's identity data | — | — | — | — | — | — | — | ✔R | — | — |
| Suspend a user | — | — | — | — | — | — | ✔M | — | — | ✔M |
| MFA required for | — | — | per DR-11 | ✔M | ✔M | ✔M | ✔M | ✔M | ✔M | ✔M |

> Implemented so far (slice 56): **invite** only, by email, `POST /organizations/{id}/invitations`: owner any role; manager staff on own venues; staff with `staff.manage` staff on their venue with functions they hold and never `staff.manage`. The invitee accepts with `POST /me/invitations/{id}/accept` (slice 57): the invitation must be addressed to their verified email. Revoking a membership has no route (owner decision).

## 5. Organizations, venues and courts
| Action | ANON | PLR | STF | MGR | OWN | ORG | OPS | SUP | FIN | ADM |
|---|---|---|---|---|---|---|---|---|---|---|
| Create organization | — | ✔ (becomes OWN) | — | — | — | — | — | — | — | — |
| Edit organization details | — | — | — | — | ✔ | — | — | — | — | — |
| Create / edit venue draft | — | — | — | ✔ (own venues) | ✔ | — | — | — | — | — |
| Submit venue for review | — | — | — | ✔ | ✔ | — | — | — | — | — |
| Approve or reject venue | — | — | — | — (even own) | — (even own) | — | ✔M | — | — | ✔M |
| Publish / unpublish venue | — | — | — | ✔ | ✔ | — | — | — | — | — |
| Suspend venue | — | — | — | — | — | — | ✔M | — | — | ✔M |
| Suspend organization | — | — | — | — | — | — | — | — | — | ✔M (per DR-16) |
| View published venue and courts | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| View unpublished / draft venue | — | — | ✔ (assigned venues) | ✔ | ✔ | — | ✔ | ✔R | — | ✔ |
| Create / edit court, change status | — | — | ✔F `courts.manage` | ✔ | ✔ | — | — | — | — | — |
| Edit operating hours | — | — | ✔F `hours.manage` | ✔ | ✔ | — | — | — | — | — |
| Create blackout / maintenance | — | — | ✔F `blackouts.manage` | ✔ | ✔ | — | — | — | — | — |
| Lift a blackout | — | — | ✔F `blackouts.manage` | ✔ | ✔ | — | — | — | — | — |
| Archive court | — | — | — | ✔ | ✔ | — | — | — | — | — |
| Grant event access to venue courts | — | — | — | ✔ (own venue) | ✔ | — | — | — | — | — |
| Use another organization's courts for an event | — | — | — | — | — | ✔ only with a `tournament_court_grants` record | — | — | — | — |

## 6. Pricing, policy, quotes and search
| Action | ANON | PLR | STF | MGR | OWN | ORG | OPS | SUP | FIN | ADM |
|---|---|---|---|---|---|---|---|---|---|---|
| Search venues, view availability | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| Request a quote | — | ✔ | ✔ | ✔ | ✔ | ✔ | — | — | — | — |
| View own quote | — | ✔S | — | — | — | — | — | — | — | — |
| Create / publish price rules and cancellation policy | — | — | ✔F `pricing.manage` | ✔ | ✔ | — | — | — | — | — |
| Change commission / fee configuration | — | — | — | — | — | — | — | — | ✔2 M (draft) | ✔2 M (activate) |
| Manage sponsored placement | — | — | — | — | — | — | ✔M | — | — | ✔M |

## 7. Bookings
| Action | ANON | PLR | STF | MGR | OWN | ORG | OPS | SUP | FIN | ADM |
|---|---|---|---|---|---|---|---|---|---|---|
| Create hold / booking | — | ✔ | ✔ (on behalf: walk-in, cash, pay-later and comped are in launch scope, DR-10; the confirming policy is not yet written) | ✔ | ✔ | ✔ | — | — | — | — |
| View booking | — | ✔S | ✔F `bookings.view` (own venues) | ✔ | ✔ | — | — | ✔R | — | — |
| Cancel booking | — | ✔S (policy) | ✔F `bookings.manage` | ✔ | ✔ | — | — | — | — | — |
| Check in / mark completed | — | — | ✔F `checkin` | ✔ | ✔ | — | — | — | — | — |
| Mark no-show | — | — | ✔F `bookings.manage` (after window) | ✔ | ✔ | — | — | — | — | — |
| Staff override (status/correction) | — | — | — (unless granted, with reason) | ✔ with reason | ✔ with reason | — | — | — | — | — |
| Resolve maintenance conflict (reschedule / cancel) | — | ✔S (accept offer) | ✔F `bookings.manage` | ✔ | ✔ | — | — | — | — | — |

Every override and cancellation by staff requires a reason and writes an audit event (BR-004).

## 8. Payments, refunds and settlement
| Action | ANON | PLR | STF | MGR | OWN | ORG | OPS | SUP | FIN | ADM |
|---|---|---|---|---|---|---|---|---|---|---|
| Create payment intent | — | ✔ (own order) | — | — | — | ✔ (own order) | — | — | — | — |
| View payment / receipt | — | ✔S | ✔F `finance.view` | ✔ | ✔ | — | — | ✔R | ✔ | — |
| Request refund (policy-calculated) | — | ✔S | ✔F `bookings.manage` | ✔ | ✔ | — | ✔ | ✔ (request only) | ✔ | — |
| Approve refund over threshold | — | — | — | — | — | — | — | — (cannot approve) | ✔2 M | ✔2 M |
| View organization settlement statements | — | — | ✔F `finance.view` | ✔ | ✔ | — | — | ✔R | ✔ | — |
| Approve / create payout | — | — | — | — | — | — | — | — | ✔2 M | ✔2 M |
| Run / review reconciliation | — | — | — | — | — | — | — | — | ✔M | ✔M |
| Provider webhook endpoint | signature-verified provider only (no user role) | | | | | | | | | |
| Edit or delete ledger entries | — | — | — | — | — | — | — | — | — (compensating entry only) | — |

AI may recommend refunds or payouts but cannot approve or execute them (BR-016, T1-AC-134).

Who executes a refund at or below the approval threshold (automatically by policy, or by a named role) is not defined here; it depends on the thresholds and approval model in DR-16.

## 9. Notifications, audit, compliance and admin
| Action | ANON | PLR | STF | MGR | OWN | ORG | OPS | SUP | FIN | ADM |
|---|---|---|---|---|---|---|---|---|---|---|
| View reports (own organization or event) **[PROPOSED from REQ-019]** | — | — | ✔F `reports.view` / `finance.view` | ✔ | ✔ | ✔ (own event) | ✔M (platform reports) | — | ✔M (platform reports) | — |
| Manage own notification preferences | — | ✔S | ✔S | ✔S | ✔S | ✔S | ✔S | ✔S | ✔S | ✔S |
| Manage notification templates | — | — | — | — | — | — | ✔M | — | — | ✔M |
| View notification delivery status | — | ✔S | ✔ (own tenant) | ✔ | ✔ | ✔ (own event) | ✔M | ✔R | — | ✔M |
| Read audit events | — | — | — | — | ✔ (own tenant, scope per DR-24) | — | ✔M | ✔M (security) | — | ✔M |
| Export audit data | — | — | — | — | — | — | — | ✔M | — | ✔M |
| Submit / track own data-subject request | — | ✔S | ✔S | ✔S | ✔S | ✔S | ✔S | ✔S | ✔S | ✔S |
| Process data-subject requests | — | — | — | — | — | — | ✔M (designated role) | — | — | ✔M |
| Request support elevation | — | — | — | — | — | — | — | ✔M | — | — |
| Approve support elevation | — | — | — | — | — | — | per DR-16 | — (cannot self-approve) | — | ✔M |
| Change feature flags / system settings | — | — | — | — | — | — | — | — | — | ✔M |

## 10. Cross-cutting rules
1. **Tenant boundary:** MGR, OWN, STF and ORG never access another organization's data; denial returns a generic not-found/forbidden and logs a security event (T1-AC-003).
2. **Separation of duties:** requester ≠ approver for refunds, payouts, commission, elevations and platform role grants; an owner or admin linked to an organization cannot review that organization's venue (T1-AC-083, T1-AC-120, T1-AC-121).
3. **Elevation:** SUP reads tenant data only through an active, scoped elevation; read-only unless the grant states otherwise; expiry is enforced server-side (T1-AC-069, 117, 118).
4. **MFA:** DR-11 makes MFA mandatory for all platform roles, OWN and MGR. **[PROPOSED reading, needs confirmation]** MFA is enforced at sign-in for those roles, and ✔M additionally marks actions that need MFA satisfied in the current session. STF and other roles follow a later risk review.
5. **Revocation:** revoked or expired grants lose access within the propagation bound (T1-AC-077).
6. **Public data:** only published, non-sensitive fields appear in anonymous responses.
7. **No self-escalation:** nobody may grant a role they could not themselves be granted, or one broader than their own scope.

## 11. How this matrix becomes tests
- Convert this document into a machine-readable table (for example `contracts/authz/matrix.yaml`) as the single input to the authorization middleware tests and to the tenant-escape suite.
- For each endpoint, a generated test calls it as every role with (a) an in-scope resource, (b) a resource in another tenant, (c) an expired or revoked grant, and asserts the matrix result.
- Any new endpoint without a matrix entry fails CI.
- RLS tests repeat the tenant cases with the service layer bypassed (ADR-013).

## 12. Open items
- DR-11 (decided 2026-11-30: baseline matrix, MFA scope, two-person platform-role grants, multi-role login): still open are the UI design for switching role contexts and the missing role rows listed below. Tenant-level report access by platform roles is only through elevation (REQ-019).
- DR-10 (decided 2026-11-30): staff may enter bookings on behalf of players at launch. Which functions may enter or comp, and the approval limits, are not defined; add a function (for example `bookings.create`) and approval rules when REQ-005 OD-8 is written.
- DR-16: thresholds, who approves elevation, who may suspend organizations.
- DR-24: tenant-visible audit scope.
- Guardian, Referee/Scorer, Coach, Moderator and AI rows when those requirements are written.
- Whether OPS and FIN are separate people in practice at launch (small team); the separation rules still apply.
