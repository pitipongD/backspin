# Threat Model — P0 Scope (Draft v1)

**Status:** Draft for security review. Ratings are initial engineering estimates, not measured; mitigations marked *planned* are specified in requirements or ADRs but not implemented (there is no code yet). This is an engineering baseline, not a legal or compliance certification.  
**Scope:** P0 domains (REQ-001–007, 017, 021, 022, 024), the marketplace booking and payment path, and trust boundaries shared with later domains. Tournament, community, coaching and AI-assistant threats are listed briefly (§8) and need their own pass when those requirements are written.  
**Inputs:** `docs/SECURITY/SECURITY_AND_PRIVACY.md` (threat priorities), Draft v2 requirements, `AUTHORIZATION_MATRIX.md`, `DATABASE_DESIGN.md`, ADR-007/013/014 (Accepted 2026-11-30).  
**Method:** trust boundaries and assets, then STRIDE per boundary, rated Likelihood (L) × Impact (I) on a 1–3 scale (score = L×I; 6–9 high, 3–4 medium, 1–2 low).

## 1. Assets
| Asset | Why it matters |
|---|---|
| Tenant data (venues, pricing, bookings, customers) | Cross-tenant exposure destroys marketplace trust |
| Booking inventory integrity | Double booking, hoarding or blocking harms revenue |
| Payment, ledger, settlement, payout data | Direct financial loss and fraud |
| Personal data (identifiers, contact, location, minors' data later) | PDPA exposure and harm to individuals |
| Credentials, sessions, API and webhook secrets | Account and system takeover |
| Audit trail | Evidence and accountability |
| Platform admin and support capabilities | Highest privilege; insider and takeover target |

## 2. Trust boundaries and entry points
```mermaid
flowchart LR
  U[Browser / mobile client - untrusted] -->|TLS| E[Edge: CDN, WAF, rate limits]
  E --> A[API]
  A --> DB[(PostgreSQL + RLS)]
  A --> R[(Redis: cache, limits)]
  A --> S[(Object storage)]
  W[Worker] --> DB
  P[Payment provider] -->|signed webhooks| E
  A -->|API calls| P
  W -->|send| M[SMS / email / push / LINE]
  AD[Admin / support users] -->|MFA| E
```
Entry points: public search and venue pages, auth endpoints, authenticated player and tenant APIs, admin APIs, payment webhooks, notification delivery receipts, file uploads, background jobs, CI/CD and dependencies.

## 3. Threat register
Columns: ID, category, threat, L, I, score, mitigation (and where it is specified), test/verification.

### 3.1 Identity and sessions (REQ-001)
| ID | Cat. | Threat | L | I | Score | Mitigation | Verification |
|---|---|---|---|---|---|---|---|
| T-01 | Spoofing | Account takeover by credential stuffing or password guessing | 3 | 3 | 9 | Adaptive hashing, rate limits and lockout (T1-AC-075), MFA for privileged roles (T1-AC-076), breached-password checks *planned* | Auth abuse tests, lockout tests |
| T-02 | Spoofing / DoS | OTP abuse: SMS pumping (cost fraud), OTP brute force, SIM-swap | 3 | 2 | 6 | Per-identifier and per-source throttles, short OTP validity and attempt limit, provider fraud controls, spend alerts (ADR-004, DR-29) | Throttle tests, cost alert test |
| T-03 | Info disclosure | Account enumeration via responses or timing | 3 | 1 | 3 | Uniform responses (T1-AC-078) | Response/timing parity test |
| T-04 | Tampering | Refresh-token theft and replay | 2 | 3 | 6 | Rotation with reuse detection revoking the family (T1-AC-005), device metadata, secure cookie/storage rules (ADR-004) | Reuse test |
| T-05 | Elevation | Privilege escalation through role grant endpoints or stale grants | 2 | 3 | 6 | No self-escalation, scoped grants, revocation within bound (T1-AC-077), audit (T1-AC-004) | Matrix tests, revocation timing |
| T-06 | Spoofing | CSRF if cookie sessions are used | 2 | 2 | 4 | SameSite, CSRF tokens, strict CORS (SECURITY doc; depends on ADR-004) | CSRF tests |

### 3.2 Tenant isolation and access control (REQ-001, ADR-013)
| ID | Cat. | Threat | L | I | Score | Mitigation | Verification |
|---|---|---|---|---|---|---|---|
| T-07 | Info disclosure | IDOR: manager of Club A reads or edits Club B resources via IDs | 3 | 3 | 9 | Server-derived tenant, authorization matrix, `organization_id` composite keys, RLS second layer (ADR-013), generic denials (T1-AC-003) | Tenant-escape suite on each layer separately |
| T-08 | Tampering | Mass assignment: client sets role, tenant, status, price | 2 | 3 | 6 | Explicit request schemas, never bind client tenant/role/price (AGENTS.md) | Contract and negative tests |
| T-09 | Info disclosure | RLS misconfiguration, app role with bypass, or missing session variable returns wrong rows | 2 | 3 | 6 | Non-owner role without BYPASSRLS, `SET LOCAL` per transaction, tests with each layer disabled (ADR-013) | Role and policy tests in CI |
| T-10 | Elevation | Support or admin abuse of tenant data access | 2 | 3 | 6 | Time-bound read-only elevation, reason, approval, audit, expiry enforced server-side (T1-AC-069, 117, 118) | Elevation expiry and scope tests |
| T-11 | Info disclosure | Cross-tenant leakage through search index, exports, reports or notifications | 2 | 2 | 4 | Public read model holds published data only, tenant-scoped reports (T1-AC-059), no PII in notifications (T1-AC-055) | Export and index content tests |

### 3.3 Booking and inventory (REQ-005, ADR-014)
| ID | Cat. | Threat | L | I | Score | Mitigation | Verification |
|---|---|---|---|---|---|---|---|
| T-12 | Tampering | Race producing double booking | 3 | 3 | 9 | Exclusion constraint on `court_occupancy`, atomic hold transaction (ADR-014, T1-AC-015) | Concurrency tests, load test |
| T-13 | DoS | Hold hoarding: an attacker creates many holds to block popular slots without paying | 3 | 2 | 6 | Short non-extendable hold TTL, per-user/IP/device active-hold caps, required verified identity, rate limits, anomaly alerts *planned* (needs DR-25 values) | Cap and rate tests, abuse simulation |
| T-14 | Tampering | Price tampering or stale quote use | 2 | 3 | 6 | Server-side quotes and snapshots, client totals ignored (T1-AC-021, 100, 103) | Tamper tests |
| T-15 | Repudiation | Disputed staff overrides or cancellations | 2 | 2 | 4 | Reasoned, audited overrides (T1-AC-095) | Audit coverage test |
| T-16 | Tampering | Replay or duplicate submission causing duplicate booking or charge | 2 | 3 | 6 | Idempotency keys with payload hash (T1-AC-017, 093) | Duplicate tests |
| T-17 | Info disclosure | Availability scraping to infer a competitor's utilisation or customers | 3 | 1 | 3 | Rate limits (T1-AC-127), availability shows no customer detail | Scrape test |

### 3.4 Payments and ledger (REQ-007)
| ID | Cat. | Threat | L | I | Score | Mitigation | Verification |
|---|---|---|---|---|---|---|---|
| T-18 | Spoofing | Forged payment webhook marks a booking paid | 2 | 3 | 6 | Signature verification on raw body before parsing, replay window, provider IP/mTLS where offered, amount/reference checks (T1-AC-129, 130) | Spoof and replay tests |
| T-19 | Tampering | Webhook replay or duplicate causing double posting | 3 | 3 | 9 | Event ID uniqueness, idempotent transactional processing (T1-AC-023, 135) | Duplicate and out-of-order tests |
| T-20 | Spoofing | Treating browser redirect as proof of payment | 2 | 3 | 6 | Redirect informational only (T1-AC-024) | Redirect-without-webhook test |
| T-21 | Elevation | Refund or payout fraud by insider or compromised account | 2 | 3 | 6 | Policy-driven refunds, thresholds, requester ≠ approver, MFA, audit, anomaly alerts *planned* (T1-AC-134, 121; DR-16) | Separation-of-duties tests |
| T-22 | Tampering | Ledger manipulation to hide theft | 1 | 3 | 3 | Immutable entries, balanced transactions, DB permissions, compensating entries only (T1-AC-131, 132), reconciliation (T1-AC-026) | Permission and reconciliation tests |
| T-23 | Fraud | Card testing, stolen cards, chargebacks | 2 | 2 | 4 | Provider fraud tools, velocity limits, chargeback handling (DR-13) | Depends on provider |
| T-24 | Tampering | Payout beneficiary change (account takeover of venue owner) | 2 | 3 | 6 | Beneficiary verification, re-verification and cooling-off on change, MFA, notification to all owners *planned* (DR-13) | Beneficiary-change tests |
| T-25 | Info disclosure | Payment data in logs, notifications or support tools | 2 | 3 | 6 | No card data stored, log hygiene and canary tests (T1-AC-066, 115), redaction | Log scans |

### 3.5 Notifications, uploads, platform and operations
| ID | Cat. | Threat | L | I | Score | Mitigation | Verification |
|---|---|---|---|---|---|---|---|
| T-26 | Spoofing | Phishing or abuse via platform messages (injection in venue names, user-supplied text) | 2 | 2 | 4 | Templates with escaped variables, no free-form links from users, sender authentication (SPF/DKIM) *planned* | Template injection tests |
| T-27 | Tampering | Forged delivery receipts altering status | 1 | 1 | 1 | Signed, idempotent receipts (T1-AC-108) | Spoof test |
| T-28 | Tampering | Malicious file upload (malware, oversized, misleading types) and exposure of private documents | 2 | 3 | 6 | Type and size validation, malware scanning, signed short-lived URLs, private by default (T1-AC-085) | Upload tests |
| T-29 | Info disclosure | SSRF through user-supplied URLs (images, callbacks) | 2 | 3 | 6 | No server-side fetch of user URLs; if needed, allow-list and egress controls | SSRF tests |
| T-30 | Tampering | Audit log tampering or deletion | 1 | 3 | 3 | Append-only permissions, fail-closed writes (T1-AC-110, 111), storage-level protection (DR-24) | Permission test |
| T-31 | Tampering | Queue poisoning or event spoofing; malicious payload processed by worker | 1 | 2 | 2 | Only services write outbox, typed payload validation, consumer idempotency (ADR-007) | Schema validation tests |
| T-32 | Elevation | Admin portal compromise | 2 | 3 | 6 | MFA, admin-only network restriction and hostname (DR-24), least privilege, session limits | Config review, pentest |
| T-33 | DoS | Application-layer DoS (search, availability, auth) | 3 | 2 | 6 | Edge rate limits, caching, query bounds (OD range limit), autoscaling, graceful degradation (T1-AC-140) | Load and abuse tests |
| T-34 | Info disclosure | Secrets leakage in repo, CI, images or prompts | 2 | 3 | 6 | Secret manager, secret scanning in CI, `.gitignore`/`.env.example` rules, no secrets in AI prompts (AGENTS.md) | CI secret scan |
| T-35 | Tampering | Supply-chain compromise via dependencies or CI | 2 | 3 | 6 | Pinned versions (ADR-015), lockfiles, dependency and SAST scanning, review before adding dependencies (CLAUDE.md) | CI scans, SBOM *planned* |
| T-36 | Info disclosure | Backup or restore environment exposure | 1 | 3 | 3 | Encrypted backups, restricted access, masked data in lower environments | Restore-drill review |
| T-37 | Repudiation | Missing or incomplete audit coverage | 2 | 2 | 4 | Coverage test per audited action (T1-AC-064, 116) | Coverage test |

### 3.6 Candidate threats added by the security review (unrated)
Likelihood, impact and score are deliberately left blank: they must be rated by the security owner. Mitigations listed are controls already required elsewhere or proposals, not accepted decisions.

| ID | Cat. | Threat | Related controls / source | Verification to add |
|---|---|---|---|---|
| T-38 | Tampering / Info disclosure | XSS and injection (stored XSS in venue descriptions, reviews or messages; SQL injection; header injection) | Parameterised SQL, output encoding, strict CORS, secure headers (SECURITY_AND_PRIVACY); no threat entry or test suite existed | Add an injection/XSS suite and a content-security-policy check to `TEST_STRATEGY.md` |
| T-39 | Info disclosure | Bulk exfiltration of customer data by a tenant's own staff or a compromised staff account | Function grants (`reports.view`, `bookings.view`), export auditing (T1-AC-060, 116) | Export volume alerts and per-function export tests |
| T-40 | Fraud | Fake venue onboarding to collect payments, or takeover of a legitimate venue owner account | Venue review (REQ-002), KYC (DR-23), payout beneficiary controls (T-24), settlement timing and reserves (DR-13) | Onboarding abuse tests, depends on DR-13 and DR-23 |
| T-41 | Tampering / DoS | Organizer abuses `tournament_court_grants` (over-broad or forged grant) to block another organization's courts via `tournament_block` rows | Explicit grant record and check (ADR-013 item 5, ADR-014 item 7); the RLS write path for these rows is an open point | Grant scope and expiry tests; cross-tenant write tests |
| T-42 | Fraud | Promotion or discount code abuse (stacking, enumeration, self-referral) | Explicit stacking rules and non-negative totals (BR-005) | Promotion abuse tests |

## 4. Highest risks (score 9 and the 6s that need early design)
1. **T-07 Cross-tenant access** and **T-12 double booking** and **T-19 webhook replay**: all three are covered by design (ADR-013, ADR-014, REQ-007; ADR-007, 013 and 014 are Accepted as of 2026-11-30) but the mitigations only count once the concurrency and tenant-escape suites exist and pass.
2. **T-01 account takeover** and **T-02 OTP abuse** depend on ADR-004 (identity provider, SMS provider) which is open.
3. **T-13 hold hoarding** has no numeric controls yet (hold TTL, per-user caps); DR-25 must supply them.
4. **T-21 and T-24 refund/payout fraud** depend on DR-13 and DR-16 (merchant model, thresholds).

## 5. Privacy threats (PDPA, engineering view)
| ID | Threat | Mitigation |
|---|---|---|
| P-01 | Collecting more personal data than needed | Data inventory and minimisation per journey (SECURITY doc), data classification artefact *planned* |
| P-02 | Location and profile exposure enabling harassment | Privacy settings, block and report enforcement (T1-AC-027, 029), coarse location in logs |
| P-03 | Minors' data without safeguards | Junior features blocked until ADR-011; guardian workflow first |
| P-04 | Cross-border transfer via providers (SMS, email, maps, AI) | Provider and region review (DR-15, DR-21) before any real data |
| P-05 | Unlawful retention or failed deletion | Retention policies, DSR workflow, legal hold (T1-AC-112, 114) |
| P-06 | Personal data in AI prompts | Allow-list context, no raw PII in prompts (BR-016) |

## 6. Required security controls checklist (feeds Phase 1 gates)
- Authorization matrix converted to automated tests; tenant-escape suite on both layers.
- Concurrency suite for holds, confirmation, blackout and expiry races.
- Webhook spoof, replay, out-of-order and mismatch tests with the mock provider.
- Rate-limit and abuse tests for auth, OTP, search and holds.
- Log/telemetry canary scanning in CI; secret scanning; dependency and SAST scanning.
- MFA and separation-of-duties tests on all admin and finance actions.
- DAST and authorization testing in staging; penetration test before public launch and after material changes (QA strategy).
- OWASP ASVS-aligned review; target level to be chosen **[open: ASVS level]**.

## 7. Residual risk and assumptions
- No threat is fully mitigated until implemented and tested; today the mitigations exist only as requirements.
- The threat model assumes ADR-013, 014 and 007 are accepted as drafted; changing them requires a re-review.
- Provider-specific risks (fraud scoring, settlement behaviour, webhook features) cannot be assessed until a provider is chosen (DR-13).
- Physical, corporate-IT and personnel security are outside this document.

## 8. Not yet modelled (Draft v2 requirements now exist; model these before implementation)
Tournament result and draw manipulation, eligibility fraud, scorer collusion and live-score spoofing (REQ-010–014); open-match harassment and fake profiles (REQ-009, 008); review manipulation (REQ-018); membership and package abuse (REQ-015); coach payment fraud (REQ-016); AI assistant prompt injection, tool misuse and excessive agency (REQ-020, BR-016); mobile-specific threats such as insecure storage, certificate pinning and deep links (REQ-023, ADR-003).

## 9. Open decisions and review
- Target ASVS level and penetration-test cadence.
- Adopt a lightweight review cycle: re-run this model when an ADR is accepted, when a provider is selected, and before each release slice.
- Name a security owner to approve ratings and accept residual risk.

**Review/approval:** Reviewer: ______ Date: ______
