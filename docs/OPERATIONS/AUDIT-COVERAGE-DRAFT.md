# Audit events: interim coverage draft (BR-017, REQ-021)

**Status:** Draft written 2026-12-18. Decides nothing; every classification is **[PROPOSED]** (REQ-021 is a draft).

## Event fields
`id`, `organization_id`, `occurred_at`, `actor_type` (`user` or `system`), `actor_id`, `action`, `target_type`, `target_id`, `reason`, `correlation_id`, `detail` (small JSON object of ids, status, versions and amounts in minor units). Never stored: names, contact data, slip files or hashes, bank or transfer references, secrets.

## Covered actions built so far
| Action | Service | Reason recorded | Detail |
|---|---|---|---|
| `slip.verify` | `payment.VerifySlip` (state-changing outcomes) | fixed description | outcome, amounts |
| `slip.reject` | `payment.RejectSlip` | the caller's reason | payment id |
| `booking.cancel` | `payment.CancelBooking` | the caller's reason | previous status, initiator, refund id and amount |
| `refund.request` | `CancelBooking`, `RefundForException` | the requester's reason | refund id, amount, kind |
| `refund.approve` / `refund.reject` | `ApproveRefund`, `RejectRefund` | fixed description / the rejection reason | refund id |
| `refund.complete` | `CompleteRefund` | fixed description | refund id, amount (not the transfer reference) |
| `booking.reschedule` | `booking.Reschedule` | the caller's reason | reschedule number, old and new interval |
| `booking.check_in`, `booking.complete`, `booking.no_show` | `booking.CheckIn`, `Complete`, `MarkNoShow` | fixed / fixed / the caller's reason | status |
| `policy.publish`, `price_rule.publish` | `cancellation.Publish`, `pricing.Publish` | fixed description | version |

## Rules
1. One event per state-changing call, written in the same transaction; a failed write fails the action.
2. A repeat that changes nothing writes nothing.
3. Reading events is itself audited (`audit.read`, filters recorded, results not).
4. The runtime role can insert and select only; nobody, including the owner, can update or delete through SQL.

## Not covered
Failed attempts and cross-tenant probes, venue and court administration, role and grant changes, support elevation, exports, data-subject requests, consents, retention, legal holds, hash chaining or external storage (OD-4), tenant-visible scope (OD-5, DR-24), platform-wide read.
