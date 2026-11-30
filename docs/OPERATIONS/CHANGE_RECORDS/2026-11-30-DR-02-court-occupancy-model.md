# Change record: Single court occupancy table with an exclusion constraint

- **Date:** 2026-11-30
- **Decision or change ID:** DR-02, ADR-014 (`docs/ADR/ADR-0014-COURT-OCCUPANCY-CONCURRENCY.md`)
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instruction in chat on 2026-11-30, accepting the recommendation as drafted in the decision register. The name of the approving person is not recorded in the repository and must be entered below before this record is final.
- **Requested by:** Product owner (via the documentation readiness audit)
- **Status of this record:** Draft, written afterwards from the repository. It does not add any decision beyond what the repository already records.

## What changes
Decision: one `court_occupancy` table is the single blocking mechanism for bookings, holds, blackouts, buffers and tournament court use, with `EXCLUDE USING gist (court_id WITH =, during WITH &&)` (needs `btree_gist`). Hold expiry is `hold_expires_at` on the occupancy row; expired holds are cleared in the same transaction as any new hold insert. Buffers widen the stored range. Redis is never the correctness mechanism.

Before: an exclusion constraint on `bookings` alone was proposed.

## Why
Unblocks the foundation slice (Tier A in `docs/OPERATIONS/DECISION_REGISTER.md`).

## Impact
Booking schema, REQ-003, REQ-005, REQ-013 scheduler, availability queries. Documents updated: ADR-014, `DECISION_REGISTER.md`, `SYSTEM_ARCHITECTURE.md` §6, `DATABASE_DESIGN.md` §5, REQ-005.

## Risks and rollback
Requires `btree_gist` on the chosen PostgreSQL host (ADR-005, ADR-015). Open points: whether `completed` bookings keep occupancy rows, `disputed` semantics, late-payment re-claim (DR-53, DR-55). Fallback if the extension is unavailable: trigger-based checks under SERIALIZABLE.

## Follow-up
Resolve DR-53 and DR-55; write concurrency tests before other booking features are built on this table.
