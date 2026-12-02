# Runbook: secret and credential rotation

- **Owner (role):** Security lead with DevOps (proposed; no named owners)
- **Last rehearsed (date, environment, result):** 2026-12-02, **scratch PostgreSQL container only, one narrow check** (database role password semantics, see "Rehearsal log"). Nothing else was rehearsed: there is no secret manager, no production, no staging, no provider credentials and no identity system.
- **Related alerts, requirements and ADRs:** `DATA_CLASSIFICATION.md` (secrets are C3: never in the database, repository, logs or prompts), `SECURITY_AND_PRIVACY.md` (secrets manager, rotation, least privilege), THREAT_MODEL T-34 (secrets leakage), ADR-015 (secret scanning; a secret that was ever committed must be rotated, not just removed), ADR-005 (hosting and secret manager, undecided), ADR-013 (runtime roles), REQ-001 (T1-AC-005 refresh rotation, T1-AC-079 reset revokes sessions), REQ-007 (webhook secrets), DR-04, DR-13, DR-15, `PRODUCTION_READINESS.md` (names this procedure as required), `incident-response.md`, `payments-webhook-backlog.md`, `provider-outage.md`.

**Status.** The secret manager, the production environment and every third-party credential do not exist yet. The inventory below lists what the repository defines today and what the requirements say will exist; each row marked **[when built]** needs its real procedure written once the system exists. Do not paste any secret value, hash or token into this file, tickets, chat, shell history or CI logs; identify secrets by name only. Commands that would put a secret on a command line are avoided on purpose, because process arguments are visible to other users and logs.

## When to use this
- **Scheduled rotation** (proposed: a period per secret class to be set by Security; none is decided).
- **Suspected or confirmed exposure:** a secret in a commit, log, ticket, screenshot, chat, build output or AI prompt; a secret-scan finding; a departed team member or lost device with access; a provider breach notice. For exposure, rotate **first**, investigate second.
- A provider or our own system forces a change (expiry, algorithm change, provider key rollover).

## Impact and severity
Rotation is routine and low-risk when planned, and disruptive when rushed: a wrong order can lock out the application or drop webhooks. A **confirmed exposure of a live credential is SEV1 until the secret is rotated and its use is reviewed** (proposed; severity levels are not approved, DR-22). Suspected exposure of C3 data goes to `incident-response.md` and `tenant-data-exposure.md` in parallel.

## Inventory (what exists and what is planned)
| Secret | Where it lives today | Rotation approach | Status |
|---|---|---|---|
| Database owner password (migrations) | Local `.env` (git-ignored); production: secret manager | `ALTER ROLE ... PASSWORD`; used only by migration runs | Local exists; production **[when built]** |
| Runtime role passwords: `tennisone_app`, `tennisone_worker` | Local `.env` via `scripts/db.sh roles`; connection strings embed them (`DATABASE_URL`, `WORKER_DATABASE_URL`) | See "Database role passwords" below | Local exists; production **[when built]** |
| Redis password | Local `.env`; embedded in `REDIS_URL` | Change in the server config, then every client | Local exists |
| Payment webhook secret and provider API keys | Placeholders only (`PAYMENT_WEBHOOK_SECRET`, `PAYMENT_PROVIDER=mock`) | Provider-specific; usually a grace period with two valid secrets | **[when built]** (DR-13) |
| Notification, SMS and identity provider credentials | Not defined | Provider-specific | **[when built]** (DR-18, DR-04) |
| Session and refresh token signing or hashing keys | Not defined | Key identifier plus overlap period so existing sessions stay valid; reuse detection revokes families (T1-AC-005) | **[when built]** (DR-04) |
| Field-level or envelope encryption keys, backup encryption keys | Not defined | Re-wrap data keys under a new master key; keep old keys until data is re-encrypted | **[when built]** (ADR-005, DR-15) |
| CI credentials, container registry, deploy tokens | None yet (the draft workflow uses no secrets and a read-only token) | Prefer short-lived, federated credentials | **[when built]** |
| Local development `.env` passwords | Local only; random synthetic values | Regenerate with the project helper, never reuse across machines | Exists |

## Diagnosis (before rotating)
1. **Which secret, which environments, since when.** For exposure, record the time it first became exposed and where; assume it was used.
2. **Who and what uses it?** List every consumer (services, workers, CI, people, provider dashboards). A secret copied into several places is rotated in all of them or not at all.
3. **Is there an overlap mechanism?** Some secrets allow two valid values at once (many provider webhooks, key sets with identifiers); a database role has **only one password at a time**.
4. **Look for use after exposure:** provider and access logs, database connection logs, audit events **[when built]**, unusual sources or times. Counts and identifiers only.

## Mitigation steps (the rotation)
Safe-first. **[approval]** needs a named human decision recorded in the timeline. **[destructive]** cannot be undone.
1. **Plan and announce.** Name the secret, consumers, order, rollback and owner. For a planned rotation choose a low-traffic window; for exposure act immediately and accept a brief disruption. **[approval]**
2. **Generate the new value** with a cryptographically secure generator, in the secret manager or on the machine that will use it. Never invent a password, never reuse a previous value, never generate it in a chat or a prompt, and never print it.
3. **Store it in the secret manager first** (new version), without removing the old one. Do not put it in the repository, a ticket or a build log; CI masks values but masking is not a control.
4. **Roll out in an order that never leaves consumers with an invalid secret:**
   - *Secrets with overlap* (webhook secrets, key sets): add the new, switch consumers, confirm traffic on the new, then retire the old.
   - *Database role passwords* (no overlap): see below.
   - *Provider API keys:* create a second key at the provider if allowed, deploy it, verify, then revoke the old.
5. **Verify** (see Verification) before revoking anything.
6. **Revoke or disable the old secret** at its source. For an exposure, do this as soon as the new one works, and consider revoking immediately if disruption is acceptable. **[destructive]**
7. **Invalidate dependants:** after rotating signing keys or credentials that protect sessions, revoke affected sessions and refresh families and notify users where the rules require it (T1-AC-005, T1-AC-079). Rotating a password does not by itself end sessions that already exist.
8. **Clean up:** remove the old value from every place it was copied (local files, shell history, notes, CI variables); confirm with a secret scan of the working tree and history (`scripts/secret-scan.sh`). A secret that was ever committed stays in history, so removing it from the latest commit is **not** a fix; rewriting history is a separate, approved decision and does not replace rotation. **[approval]**

### Database role passwords
- A role has one password. `ALTER ROLE ... PASSWORD` takes effect for **new** connections immediately; the old password is rejected at once; **existing connections stay open** (checked in a scratch container, see Rehearsal log).
- Consequence: a plain change breaks every connection pool that reconnects before it receives the new password. For a short disruption window, rotate in this order: put the new value in the secret manager, change the role, restart or reload consumers promptly, watch readiness and error rate.
- For no downtime, use two login roles with identical privileges (for example an `_a` and `_b` of each runtime role) and alternate them, or a managed provider feature that supports it. This is **not designed or built**; decide it with DR-15 and the pooler choice (DR-54).
- Never send the new password on a command line. The project helper `scripts/db.sh roles` reads the passwords from `.env` and passes them over standard input; production needs the equivalent through the secret manager.
- Runtime roles must remain non-owner, non-superuser, without `BYPASSRLS` (ADR-013); rotation must not change that.

## Rollback or recovery
Keep the previous secret version available until the new one is verified, so a failed rollout can be reverted by restoring the old value in the secret manager and the consumers. **For an exposure the old value is burned: do not roll back to it; fix forward.** If the application is locked out of the database, use the owner role from the secret manager to reset the runtime role password, then redeploy consumers. If the secret manager itself is unavailable, escalate to the incident process; do not move secrets into chat or files as a workaround.

## Verification
- Consumers authenticate with the new secret: readiness passes, a synthetic request succeeds, a provider test call or webhook test event succeeds **[when built]**.
- The old secret is rejected where it should be (a controlled negative check, never against production data).
- No traffic on the old secret after the cut-over in provider and access logs.
- Secret scan of the working tree and history is clean (ADR-015 tooling).
- Dependent sessions were revoked where required, and the audit trail records who rotated what and when, without values **[when built]**.

## Escalation and communication
Security lead owns exposure cases; DevOps executes. Inform Finance and Legal when payment credentials or personal data may be involved, and the provider when their credential was exposed. Users are told only what Product and Legal approve. Notification duties are not stated here (DR-21, Legal).

## After the event
1. For exposures, an incident record in `docs/OPERATIONS/INCIDENTS/` with how the secret was exposed, the exposure window, review of use and rotation time; no values.
2. Fix the cause: remove the secret from the place it leaked, add or tighten a scanner rule (the gitleaks config must stay as narrow as possible), and add a test or CI check where one is feasible.
3. Update the inventory table and this runbook; add a row to the rehearsal log.
4. Decide the rotation period and the next scheduled date for the secret class.

## Rehearsal log
| Date | Environment | What was done | Result and findings |
|---|---|---|---|
| 2026-12-02 | Scratch PostgreSQL 18 container (project's digest-pinned image), synthetic role and values, deleted afterwards | Created a login role, opened a long-running session, changed its password, then tried new connections with the old and the new password | Old password rejected at once for new connections; new password accepted; the existing session finished normally. **Finding:** the official image trusts connections from `127.0.0.1` inside the container, so a test over loopback accepts any password and proves nothing; the first attempt was invalid for that reason and the result above comes from a non-loopback address, with a wrong-password control that failed as expected. Not rehearsed: the project's own roles, `scripts/db.sh roles`, any consumer reconnect behaviour, pooling, a secret manager, provider secrets, signing keys |

## Open points
- Secret manager and hosting (ADR-005, DR-15): where secrets live, who can read them, audit of access, rotation tooling.
- DR-04: session and token signing keys, key identifiers and the overlap period; password hashing parameters.
- DR-13 and DR-18: provider credential models and their rotation and grace-period rules.
- Zero-downtime database rotation (two roles or a managed feature) and the pooler's behaviour (DR-54).
- Rotation periods per secret class, and who may approve an emergency rotation (DR-16).
- Whether `DATABASE_URL`-style connection strings that embed passwords stay the configuration form, or are replaced by separate secret fields so secrets are not logged by accident (`config.go` reads `DATABASE_URL` only today).
