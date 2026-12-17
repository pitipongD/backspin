# Phase 1: what the definer functions do when their owner is bound by row-level security

**Status:** Draft, 2026-12-31, branch `phase1-slice55-definer-owner-check`, cut from `main` at `9fa5e63`. A SQL test and this document; no migration, function, grant or policy changed. **Owner decision 1 of review package 5 (the production owner role, ADR-015) stays deferred.** This makes the risk reproducible so it can be decided with evidence.

## The two functions
| Function | Migration | Caller | What it needs the owner to do |
|---|---|---|---|
| `app.create_organization(uuid, text, text, integer)` | 0028 | `backspin_app` (the create-organization route) | insert into `organizations` and `memberships`, which `FORCE ROW LEVEL SECURITY` hides from a role without a policy |
| `app.orgs_with_due_holds(timestamptz)` | 0016 | `backspin_worker` (the hold-expiry sweep) | read `court_occupancy` across all tenants |

Both are `SECURITY DEFINER` and run with the privileges and the row-level-security status of the **function's owner**, not the caller's. Locally the owner is a superuser, which bypasses row-level security, so every test is green and says nothing about this.

## What the test shows (`backend/tests/sql/definer_owner_rls_test.sql`, observed)
The test makes a temporary `NOLOGIN NOSUPERUSER NOBYPASSRLS` role with only table privileges, makes copies of both functions from the real definitions at run time (same body, checked), owned by that role, and calls them as the runtime roles. Everything rolls back.
- **`create_organization` fails loudly.** The call is refused with SQLSTATE `42501`, "new row violates row-level security policy for table organizations", and nothing is created. The real function, same data, creates the organization.
- **`orgs_with_due_holds` fails silently.** The same call returns **no rows and no error**, although an expired hold exists; the real function returns the organization.

## What production would show if the owner is bound by row-level security
- Creating an organization would fail for every user with an internal error (the API maps an unexpected database error to a 500). The slice 44 route tests pass only because the test database owner is a superuser.
- **The hold-expiry sweep would find nothing to do, silently.** Unpaid holds would never expire through the sweep. That is the dangerous one, because nothing alerts on it: the job runs and succeeds. (Whether another path releases the hold is not covered here and was not checked.)

## The two ways out of decision 1 (not taken here)
1. **An owner that bypasses row-level security** (a superuser, or a role with `BYPASSRLS`) owning the two functions and nothing else a caller can reach. Small change; it needs the hosting provider to allow such a role, and it should be written into ADR-015 and checked by a migration or a start-up check. The runtime roles stay `NOBYPASSRLS`.
2. **Functions that work under a narrow policy**: write the function so the rows it needs are reachable through a policy limited to the function (for example a policy tied to a setting only the function sets). No privileged owner needed, but it is a design task that touches both functions and needs its own review.

## What to ask a hosting provider before choosing
Can I create or use a role with `BYPASSRLS` (or a superuser)? Can a migration run as that role? Which role runs migrations and which owns objects created by them (the owner of the function is the role that ran the migration)? Does a restore or a failover keep the role attributes?

## Limits
The role is a stand-in made in the test database, not a provider's; a provider's roles may differ. The test records an expected failure; if the provider allows `BYPASSRLS` nothing fails in production. Controls were done for the role check and for the first assertion (giving the role `BYPASSRLS` makes the file fail at those points); the second assertion (silent empty result) was not controlled separately. Self-review only.
