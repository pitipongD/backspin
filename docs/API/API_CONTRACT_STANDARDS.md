# API Contract Standards

## Standards
- REST JSON API, `/api/v1`.
- OpenAPI 3.x is the contract source.
- Authenticated endpoints use bearer/session credentials; refresh/session strategy is an ADR.
- Tenant and event authorization are enforced server-side.
- Error response:
```json
{
  "error": {
    "code": "BOOKING_SLOT_UNAVAILABLE",
    "message": "The selected time is no longer available.",
    "field_errors": [],
    "correlation_id": "uuid"
  }
}
```
- Use ISO-8601 timestamps with offset in API; return venue timezone identifier separately.
- Money: `{ "amount_minor": 120000, "currency": "THB" }`.
- Pagination: `items`, `next_cursor`; never rely on unstable offset pagination for high-churn feeds.
- Mutating high-risk endpoints accept `Idempotency-Key`.
- Use ETag/version for conflict-sensitive edits.
- Never expose internal IDs unnecessarily, provider secrets or stack traces.

> *Note 2026-12-20: a draft OpenAPI contract for the booking lifecycle exists at `contracts/openapi/openapi-v1.json` (`docs/OPERATIONS/PHASE_1_SLICE_8_HANDOFF.md`). It differs from the map below: no `/bookings/{id}/confirm`, refund decisions under `/refunds/{id}`, added `reschedule`, `complete` and `no-show`. Nothing in this standard has changed.*

## Endpoint map (initial proposal)
| Domain | Method | Path |
|---|---|---|
| Auth | POST | `/auth/register`, `/auth/login`, `/auth/refresh`, `/auth/logout` |
| Organizations | POST/GET | `/organizations`, `/organizations/{id}` |
| Venues | GET/POST/PATCH | `/venues`, `/venues/{id}` |
| Courts | GET/POST/PATCH | `/venues/{id}/courts`, `/courts/{id}` |
| Search | GET | `/marketplace/venues` |
| Availability | GET | `/courts/{id}/availability` |
| Booking | POST/GET | `/booking-holds`, `/bookings`, `/bookings/{id}` |
| Booking actions | POST | `/bookings/{id}/confirm`, `/cancel`, `/check-in` |
| Checkout | POST | `/payment-intents` |
| Payments | GET/POST | `/payments/{id}`, `/payments/{id}/refunds` |
| Tournament | POST/GET/PATCH | `/tournaments`, `/tournaments/{id}` |
| Registration | POST/GET | `/tournaments/{id}/entries` |
| Draw | POST/GET | `/tournaments/{id}/draws` |
| Schedule | POST/GET | `/tournaments/{id}/schedule` |
| Matches | GET/PATCH | `/matches/{id}` |
| Scoring | POST | `/matches/{id}/score-events` |
| Results | POST | `/matches/{id}/result/verify`, `/publish` |
| Admin | GET/PATCH | `/admin/...` |

## Endpoint additions proposed by Draft v2 requirements
Authoritative lists are in each requirement's section 10; this table is a summary and is not final until the OpenAPI draft exists.

| Domain | Proposed paths | Requirement |
|---|---|---|
| Auth/identity | `/auth/verify`, `/auth/mfa/*`, `/me`, `/me/sessions`, `/organizations/{id}/members` | REQ-001 |
| Venues | `/venues/{id}/submit`, `/publish`, `/unpublish`, `/venues/{id}/staff` | REQ-002 |
| Courts | `/courts/{id}/operating-hours`, `/courts/{id}/blackouts`, `/courts/{id}/status` | REQ-003 |
| Quotes and pricing | `/quotes`, `/venues/{id}/price-rules`, `/venues/{id}/cancellation-policies`, `/bookings/{id}/cancellation-preview` | REQ-006 |
| Notifications | `/me/notification-preferences`, `/me/notifications` | REQ-017 |
| Compliance | `/me/data-requests`, `/me/consents`, `/admin/audit-events` | REQ-021 |
| Admin | `/admin/venue-reviews`, `/admin/commission-configs`, `/admin/support-elevations`, `/admin/suspensions`, `/admin/approvals`, `/admin/feature-flags` | REQ-022 |
| Health | `/healthz`, `/readyz` | REQ-024 |
| Profile and community | `/me/profile`, `/me/blocks`, `/open-matches` | REQ-008, 009 |
| Tournament | `/tournaments/{id}/publish`, `/amendments`, `/entries/{id}/withdraw`, `/draws/{id}/approve|publish|revise`, `/matches/{id}/schedule`, `/matches/{id}/live` | REQ-010–014 |
| Reports | `/organizations/{id}/reports/{key}`, `/exports/{id}` | REQ-019 |
| Mobile | `/me/devices`, `/app/versions` | REQ-023 |
| P2 | `/membership-plans`, `/memberships`, `/lesson-bookings`, `/bookings/{id}/review`, `/bookings/{id}/disputes`, `/ai/sessions` | REQ-015, 016, 018, 020 |

## Webhooks
- `POST /webhooks/{provider}` is unauthenticated at user-session level but authenticated by provider signature/mTLS/secret as supported.
- Verify raw body signature before parsing/processing.
- Persist event ID and payload hash; reject duplicate event IDs safely.
- Acknowledge only after durable inbox persistence.
- Process asynchronously with retries and dead-letter handling.
- Never trust a redirect URL as proof of payment.

## API acceptance checklist
- OpenAPI schema validates.
- Auth and authorization tests exist.
- Tenant isolation tests exist.
- Request validation and safe errors exist.
- Idempotency and concurrency tests exist for critical writes.
- Rate limits and audit rules are documented.
- Contract tests cover frontend/client compatibility.
