# Change record: Tenant isolation with service-layer checks and PostgreSQL RLS

- **Date:** 2026-11-30
- **Decision or change ID:** DR-01, ADR-013 (`docs/ADR/ADR-0013-TENANT-ISOLATION-RLS.md`)
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instruction in chat on 2026-11-30, accepting the recommendation as drafted in the decision register. The name of the approving person is not recorded in the repository and must be entered below before this record is final.
- **Requested by:** Product owner (via the documentation readiness audit)
- **Status of this record:** Draft, written afterwards from the repository. It does not add any decision beyond what the repository already records.

## What changes
Decision: tenant = organization. Service-layer authorization is the primary control; PostgreSQL row-level security is required defense in depth. Every tenant-owned table carries `organization_id` (NOT NULL) kept consistent with its parent by composite foreign keys. Cross-tenant use of another organization's courts requires an explicit grant record (`tournament_court_grants`). The application database role has no `BYPASSRLS`; request context is set with `SET LOCAL`.

Before: service-layer checks only were proposed and `tenant_id` was only to be "considered" (`SYSTEM_ARCHITECTURE.md` §9, then).

## Why
Unblocks the foundation slice (Tier A in `docs/OPERATIONS/DECISION_REGISTER.md`).

## Impact
Schema, every tenant-owned table, authorization middleware, test suites (tenant-escape run on each layer separately). Documents updated: ADR-013, `DECISION_REGISTER.md`, `SYSTEM_ARCHITECTURE.md` §9, `DATABASE_DESIGN.md`, `THREAT_MODEL.md`, `AUTHORIZATION_MATRIX.md`.

## Risks and rollback
RLS misconfiguration can return empty results instead of errors; the cross-tenant write policy for `tournament_block` rows is not defined (ADR-013 open point, DR-55). Reversal means redesigning every tenant table, so treat this as hard to reverse once the schema exists.

## Follow-up
Resolve DR-55 (cross-tenant RLS write path), the player-owned vs tenant-owned table list, and the pooler choice (DR-03, DR-54).
