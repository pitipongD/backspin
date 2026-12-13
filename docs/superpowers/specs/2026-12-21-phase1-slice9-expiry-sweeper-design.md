# Design: Phase 1 slice 9 (Troops) — scheduled expiry sweeper

Status: **Draft for approval** (2026-12-21). Design only; nothing is built. Follows the slice 1–8 pattern: a waiver-extension change record, a plan under `docs/superpowers/plans/`, a handoff note.

## Intent and why
A hold or an unpaid booking that passes its deadline must give the slot back without waiting for someone else to book it. Today `booking.ExpireDue` exists and is tested, and `Create` / slip verification expire what is in their way, but nothing calls `ExpireDue` on a schedule. Result: a court stays "not free" in any availability view until a new booking hits the same slot, and no expiry is ever observed. Troops replaces a Google Sheet where a freed slot must simply look free.

ADR-007 (accepted) says scheduled jobs live in a `scheduled_jobs` table claimed with `SKIP LOCKED`. The product owner chose that approach on 2026-12-21 over a plain in-process ticker.

## Goals
- A `scheduled_jobs` table and a small runner in the worker: claim a due job, run it, record the outcome, schedule the next run. Any number of worker instances may run; one runs a given job at a time.
- One job, `booking.expire_due`, that expires due holds in every organization, each in its own tenant transaction.
- Correctness stays independent of the sweeper (ADR-014 item 8): it is an optimisation of freshness, never the only safety net.

## Non-goals
- Other jobs (retention, reconciliation, outbox pruning), cron expressions, per-job retry/backoff, an admin view of jobs.
- Notifying the customer about an expired booking (needs an outbox event and a notification handler; a later slice).
- Late-payment re-claim (DR-55 part B), slip-deadline policy beyond what `hold_expires_at` already encodes.
- Metrics, alerts, dashboards beyond one log line per run.
- Batch limits per organization (Troops volume is small; noted in the handoff).

## Anti-goals
- Widening what the worker role can read across tenants beyond organization IDs. A sweeper that works by giving the worker blanket SELECT on tenant tables is a failure even if it passes tests (ADR-013).
- Hard-coding Troops values: the interval is a row value, not a constant.

## Constraints and facts found in the code
- `occupancy.ExpireDue` / `booking.ExpireDue` run inside one tenant context (RLS), so a cross-tenant sweep must enter each organization separately.
- The worker role has no way to list organizations: `organizations_select` allows only `app.current_org_ids()`. Something must supply org IDs.
- The worker role can already `UPDATE bookings(status)` and `DELETE court_occupancy`, but **cannot `INSERT` into `booking_events`**, which `booking.apply` writes. The sweep would fail on its first expired booking without a new grant.
- Expiry has no actor (`actor = nil`), already supported by `booking_events`.
- `audit_events` is insert-only for the API role; the worker cannot write it.

## Approaches

### A. How the job is driven
1. **`scheduled_jobs` table (chosen, as ADR-007).** Durable, safe with several workers, reusable for later jobs. Costs a migration and ~150 lines of runner; DR-54 around outbox ordering stays open but does not touch this table.
2. In-process ticker in the worker. Smallest, but duplicates work with several workers and has to be replaced once jobs exist. Not chosen.
3. Rely on `Create` to expire what is in its way. Already true; leaves slots looking taken and gives no expiry event. Not chosen.

### B. How the sweeper learns which organizations to enter
1. **Narrow `SECURITY DEFINER` function (proposed).** `app.orgs_with_due_holds(now)` returns only organization UUIDs that have an expired hold; owned by the migration owner, fixed `search_path`, `EXECUTE` granted to the worker role only. Exposes nothing but IDs of tenants that have work to do.
2. Open `organizations` SELECT for the worker (`USING (true)`). Simple, but it removes the tenant guard on a tenant table for a whole role. Rejected under the anti-goal.
3. One job row per organization. No organization creation path exists yet, so rows would need a trigger or manual maintenance. Rejected for now.

**This choice touches ADR-013 and the DR-55 area (cross-tenant access), so it needs the product owner's explicit yes.**

## Design (as proposed)

**Migration `0016_scheduled_jobs`**
- `scheduled_jobs(name text PK, interval_seconds int CHECK > 0, next_run_at timestamptz, locked_until timestamptz, lock_token bigint DEFAULT 0, last_started_at, last_finished_at, last_error_class text)`. Not tenant data: no `organization_id`, no RLS, no grant to the API role. Worker role: `SELECT, UPDATE` only, no insert or delete.
- Seed row `booking.expire_due`, interval 30 s (a provisional, configurable value), `next_run_at = now()`.
- `app.orgs_with_due_holds(now timestamptz) RETURNS SETOF uuid` as described in B1.
- `GRANT INSERT ON booking_events TO backspin_worker` with an insert policy scoped to `app.current_org_ids()` (same shape as the API role's).

**Runner (`internal/platform/jobs`)**
- Registry `name → func(ctx) error`. Loop: claim one due job (`UPDATE ... WHERE name = (SELECT ... WHERE next_run_at <= now() AND (locked_until IS NULL OR locked_until < now()) ORDER BY next_run_at LIMIT 1 FOR UPDATE SKIP LOCKED) SET locked_until = now() + lease, lock_token = lock_token + 1 RETURNING`), run it, then finish with `UPDATE ... WHERE name = $1 AND lock_token = $2` (fencing, as in the outbox worker): set `next_run_at = now() + interval`, clear the lock, store only an error class on failure. A failed run waits for the normal interval; jobs must be idempotent. A panic is contained and recorded as a class.
- Wired in `cmd/worker/main.go` next to the outbox worker; both stop on the same signal.

**Job `booking.expire_due` (`internal/booking/sweep.go`)**
- Ask `app.orgs_with_due_holds(now)`; for each org, `WithTenantTx({OrgIDs:[org]})` → `booking.ExpireDue`. One organization failing does not stop the others; the job returns an error class if any failed. One log line per run: organizations touched, bookings expired, error class. No booking or customer data in logs.
- No audit event: expiry is a system action with no privileged or financial effect; `booking_events` records it (reason "hold expired", no actor). **My call**, flagged for REQ-021 review.
- No outbox event in this slice (non-goal).

## Tests (written first; each new check gets a negative control)
- SQL: API role cannot read or write `scheduled_jobs`; worker cannot insert or delete there; `orgs_with_due_holds` returns only IDs, only for organizations with an expired hold, and is not executable by the API role; worker can insert `booking_events` only inside its tenant context.
- Go integration: sweep expires due bookings of two organizations and leaves undue ones and other source types alone; frees the slot (a new hold succeeds without any `Create` side effect); an organization that fails does not block the other; two runners race for one due job and exactly one runs it; an expired lease lets another runner take over and the stale runner's finish is rejected (fencing); a failing job records only an error class and is rescheduled; running the sweep twice is harmless.
- Negative controls: remove the `SKIP LOCKED`, remove the fencing condition, widen the function to return a non-ID column, drop the insert policy; each must fail a named test, then be restored.
- `scripts/check.sh` exit 0; test counts reported from the run.

## Left to the builder (my calls, changeable)
Lease length (60 s), runner poll interval (5 s), exact column names, log field names, whether `jobs` shares `WorkerConfig` with the outbox worker (proposed: its own small config).

## Open points to record in the handoff
Sweep has no per-organization batch limit; failed runs are not retried before the next interval; no queue-lag or job metrics; the definer function pattern is new and needs an ADR-013 note; DR-04 will later define who the system actor is.
