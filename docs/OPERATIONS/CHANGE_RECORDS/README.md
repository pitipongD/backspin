# Change records

A change record is the durable, named record of a decision or a change to a frozen item. It is the "approved change record" in the precedence list of `AGENTS.md`, and it is what `BUSINESS_RULES.md` (for example BR-004) and the authorization matrix mean by a "documented change record".

Use one when: a frozen or accepted item changes (a business rule, a booking state, an ADR, the authorization matrix); a decision-register row (`DR-nn`) is decided; or a human approves a high-risk action that the project rules require approval for.

File name: `YYYY-MM-DD-<short-title>.md`. Copy `TEMPLATE.md`. The approver must be a named person, not "via chat". A decision given in chat is recorded here with the date, the person and a short quote or summary so that it can be traced.

Do not include secrets or unnecessary personal data. Decisions recorded before this folder existed (2026-11-30) are in `CHANGELOG.md` and `DECISION_REGISTER.md` with the approver's name still to be added; add a change record that names them.


## Index
| Date | Record | Decision |
|---|---|---|
| 2026-11-30 | `2026-11-30-DR-01-tenant-isolation-rls.md` | DR-01, ADR-013 |
| 2026-11-30 | `2026-11-30-DR-02-court-occupancy-model.md` | DR-02, ADR-014 |
| 2026-11-30 | `2026-11-30-DR-05-booking-state-machine.md` | DR-05, BR-004 |
| 2026-11-30 | `2026-11-30-DR-06-job-queue-and-outbox.md` | DR-06, ADR-007 |
| 2026-11-30 | `2026-11-30-DR-11-authorization-baseline.md` | DR-11 |
| 2026-11-30 | `2026-11-30-DR-12-venue-status-set.md` | DR-12 |
| 2026-11-30 | `2026-11-30-DR-28-price-rule-precedence-and-schema.md` | DR-28 |
| 2026-11-30 | `2026-11-30-DR-25-operating-parameters.md` | DR-25 (approach only) |
| 2026-11-30 | `2026-11-30-DR-08-quote-validity.md` | DR-08 |
| 2026-11-30 | `2026-11-30-DR-07-money-rounding.md` | DR-07 (partly) |
| 2026-11-30 | `2026-11-30-DR-09-late-payment-after-hold-expiry.md` | DR-09 |
| 2026-11-30 | `2026-11-30-DR-10-booking-variants-launch-scope.md` | DR-10 |
| 2026-11-30 | `2026-11-30-phase-1-entry-gates-waiver.md` | Waiver of Phase 1 entry gates for items 1–2 |

These seven records were drafted afterwards from the repository; each needs its approver's name before it counts as final.
