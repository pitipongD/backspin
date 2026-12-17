# Change record: Extend the Phase 1 entry-gate waiver to slice 39 (worker job registry test)

- **Date:** 2026-12-31
- **Decision or change ID:** extends `2026-11-30-phase-1-entry-gates-waiver.md`; ADR-007 item 6 (scheduled jobs); T1-AC-016; design `docs/superpowers/specs/2026-12-31-phase1-slice39-worker-registry-design.md`; plan `docs/superpowers/plans/2026-12-31-phase1-slice39-worker-registry.md`; handoff `docs/OPERATIONS/PHASE_1_SLICE_39_HANDOFF.md`
- **Approver (name and role):** ______ (role: product owner; **name to be entered**)
- **How the approval was given:** Product owner instructions in chat on 2026-12-31: asked for the next slice, chose scope B ("เลือก B เขียนเอกสารออกแบบสไลซ์ 39"), approved the three design points ("อนุมัติ ทั้งสามข้อตามที่เสนอ": extract the registry builder and add `Names()` with no migration and no runtime change; seeded names must equal registered names in both directions; no startup warning and no outbox-handler question) and told me to execute the plan ("ดำเนินการ").
- **Requested by:** Product owner
- **End date of this extension:** ______ (to be entered)

## What changes
- `cmd/worker/jobs.go`: `buildJobRegistry` holds the job registrations that were inline in `run` (the hold expiry sweep and the replay answer expiry); `run` calls it. Same jobs, same intervals, same logging.
- `jobs.Registry.Names()` (sorted copy) replaces the unexported `names()`.
- A database test compares the names in `scheduled_jobs` with the names registered, both ways, and names each job that is missing on one side; a table test pins the comparison itself.
- **No migration, role, grant, route or contract change.**

## Why
The runner claims only registered names. A seeded job with no body, or a body with no row, never runs and nothing says so; the hold expiry sweep and the replay cache expiry depend on this wiring.

## Impact and risk
No runtime behaviour change. The test covers the repository's wiring, not a deployed worker. Nothing tests that `run` calls `buildJobRegistry` instead of building its own list (see the handoff).

## Follow-up
Enter approver name and end date. Possible later decisions, **not made here**: a startup warning or refusal when a seeded job has no body (a refusal would break a rollout where the migration lands before the new binary); whether every outbox event type should have a handler.
