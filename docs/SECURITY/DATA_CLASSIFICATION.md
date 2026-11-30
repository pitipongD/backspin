# Data Classification and Handling (Draft v1)

**Status:** Draft for security and legal review. Classifications are engineering proposals. Retention periods, lawful basis, and whether any field is "sensitive personal data" under Thai law are **not decided here**; they require qualified Thai legal review (DR-21). This is not legal advice.  
**Inputs:** `SECURITY_AND_PRIVACY.md`, `THREAT_MODEL.md` (P-01 to P-06, T-25), `DATABASE_DESIGN.md` Draft v2, REQ-021, BR-015, BR-017, AGENTS.md data rules.  
**Purpose:** give every data element a class, and every class one set of handling rules, so logging, analytics, notifications, AI prompts, test data and exports are decided by class rather than case by case.

## 1. Classes
| Class | Definition | Examples |
|---|---|---|
| **C0 Public** | Intended for anyone, no harm if disclosed | Published venue name, address, photos, court attributes, public tournament schedule |
| **C1 Internal** | Operational data with low harm if disclosed internally; not public | Feature flags, non-sensitive settings, metrics, aggregate counts, template text |
| **C2 Confidential** | Personal data or commercial data of a tenant or user; harmful if exposed | Name, email, phone, booking history, venue pricing rules, customer lists, review drafts, notification content |
| **C3 Restricted** | Highest harm: credentials, financial, identity documents, minors' data, security-critical records | Password hashes, refresh tokens, webhook secrets, payment references, ledger and payout data, KYC documents, guardian data, audit events, raw provider payloads |

If a data set mixes classes, it takes the highest class. Derived data (aggregates, hashes) may be classified lower only if re-identification is not reasonably possible.

## 2. Handling rules by class
| Control | C0 | C1 | C2 | C3 |
|---|---|---|---|---|
| Transport | TLS | TLS | TLS | TLS, no plaintext internal hops outside trusted network |
| Encryption at rest | Platform default | Platform default | Platform/volume encryption | Volume encryption plus field-level or envelope encryption where listed in §3; keys in KMS/secret manager with rotation |
| Access | Anyone | Staff with need | Role- and tenant-scoped (RLS, matrix) | Named roles only, MFA, access audited |
| Application logs | Allowed | Allowed | **Identifiers only** (IDs, correlation ID); no raw values | **Never** (T1-AC-066, T1-AC-115) |
| Metrics/traces | Allowed | Allowed | Tenant-safe dimensions only; no per-person labels | Never |
| Product analytics | Allowed | Allowed | Pseudonymised or aggregated; consent where required | Never |
| Notification content | Allowed | Allowed | Minimum necessary; no full payment data (T1-AC-055) | Never (OTP is a transient exception, not logged) |
| AI prompts and tool output | Allowed | Allowed | Only the invoking user's authorised data, minimal fields (BR-016) | Never |
| Non-production environments | Allowed | Allowed | Synthetic or masked only | Synthetic only; never copied from production |
| Exports and reports | Allowed | Allowed | Permission, filters and requester recorded (T1-AC-060, 116) | Finance/security roles only, approval where bulk |
| Backups | Encrypted | Encrypted | Encrypted, restricted restore access | Encrypted, restricted restore, restore drills use masked/synthetic data where possible |
| Third-party sharing | Allowed | Case by case | Only to approved processors with agreement and region review (DR-15) | Only to approved processors strictly required (payment provider, KYC provider) |
| Deletion | Per lifecycle | Per lifecycle | Per retention policy and DSR (T1-AC-112/114) | Retained per legal obligation; application role cannot delete ledger or audit |

## 3. Inventory by domain
Retention is shown as **DR-21** when it needs the approved schedule. "App-enforced" means the engineering rule already exists regardless of the legal period.

### 3.1 Identity and access
| Data | Table/field | Class | Notes and handling | Retention |
|---|---|---|---|---|
| Email, phone | `users.email_normalized`, `phone_e164` | C2 | Unique normalised; do not log raw; masked in UI where possible | DR-21; DSR applies |
| Display name, avatar | `user_profiles` | C2 (C0 if the user makes it public) | Visibility settings enforced (T1-AC-027) | DR-21 |
| Password hash | `credentials.secret_hash` | C3 | Adaptive hash only | Until credential change/deletion |
| OTP/verification codes | `verification_challenges.code_hash` | C3 | Hashed, short-lived; never logged | Short, expiry-bound |
| Session, refresh token | `sessions`, `refresh_tokens.token_hash` | C3 | Hashes only; revoke on reuse | Until expiry/revocation + short audit period |
| Device metadata, IP | `sessions.device_meta` | C2 | Coarse where possible; abuse-detection purpose only (`security_events` is C3, see §3.5) | DR-21 |
| Role grants, memberships | `role_grants`, `organization_memberships` | C2 | Needed for authorization and audit | DR-21 |

### 3.2 Organizations, venues, courts
| Data | Table | Class | Notes | Retention |
|---|---|---|---|---|
| Published venue profile, courts, published hours | `venues`, `courts`, `venue_search_index` | C0 | Public only after approval and publish | Lifecycle |
| Draft venue data, internal notes | `venues`, `venue_review_submissions` | C2 | Tenant-scoped | DR-21 |
| Business legal details, tax IDs | `organizations` | C2 (C3 for tax/registration documents) | Verification documents separate | DR-21 |
| Verification and KYC documents | `organization_documents` | C3 | Malware-scanned, private, signed URLs, access audited | DR-21 |
| Staff list and functions | `venue_staff`, `staff_invitations` | C2 | Tenant-scoped | DR-21 |
| Operating hours (published), blackouts | `court_operating_hours`, `court_blackouts` | C0 (published hours) / C2 (internal maintenance reasons) | | Lifecycle |

### 3.3 Pricing, bookings, availability
| Data | Table | Class | Notes | Retention |
|---|---|---|---|---|
| Published price rules and policy | `price_rules`, `cancellation_policies` | C0 once shown to players | Draft rules C2 | Keep versions for snapshots |
| Commission and fee configuration | `commission_configs` | C1 | Platform business data | App-enforced (versioned) |
| Quotes | `quotes` | C2 | Linked to a user | DR-21 |
| Bookings and booking events | `bookings`, `booking_events` | C2 | Tenant and user scoped; no card data | DR-21; financial link app-enforced |
| Court occupancy | `court_occupancy` | C1 | No personal data; references only | Prune/archive policy |
| Participants, waitlist | `booking_participants`, `waitlist_entries` | C2 | Out of launch scope | DR-21 |
| Idempotency keys | `idempotency_keys` | C2 (key and request hashes are C1, but `response_ref` points to booking or payment data) | Short-lived | Days |
| Court status history | `court_status_history` | C2 | Actor and reason recorded; tenant-scoped | DR-21 |
| Promotions | `promotions` | C0 once published, C2 as draft | | Versioned |
| Sponsored placements | `sponsored_placements` | C0 for the disclosed label, C2 for commercial terms | Disclosure required (BR-018) | Versioned |
| Tournament court grants | `tournament_court_grants` | C2 | Cross-tenant authority; changes audited (ADR-013) | DR-21 |

### 3.4 Payments and finance
| Data | Table | Class | Notes | Retention |
|---|---|---|---|---|
| Orders, payment intents | `orders`, `payment_intents` | C3 | Provider references, amounts; **never store card numbers or CVV** | App-enforced: not hard-deleted; DR-21 for period |
| Webhook events and raw bodies | `payment_webhook_events` | C3 | Raw body encrypted, restricted, retention-limited (DR-21) | DR-21 |
| Ledger | `ledger_*`, `fee_postings` | C3 | Immutable; compensating entries only | App-enforced: never deleted by app role |
| Refunds, chargebacks | `refunds`, `chargebacks` | C3 | Approval trail | As ledger |
| Settlement and payout, beneficiary refs | `settlements`, `payouts` | C3 | Beneficiary bank data tokenised via provider where possible; **no bank account numbers in AI prompts, logs or notifications** | As ledger |
| Reconciliation data | `provider_settlement_lines`, `reconciliation_*` | C3 | | As ledger |
| Receipts and tax invoices | (ADR-010) | C2/C3 | Format per tax decision | DR-14, DR-21 |

### 3.5 Platform, security and compliance
| Data | Table | Class | Notes | Retention |
|---|---|---|---|---|
| Audit events | `audit_events` | C3 | References only; append-only; integrity-protected | App-enforced; period DR-21 |
| Security events | `security_events` | C3 | | DR-21 |
| Support elevations | `support_elevations` | C3 | | Aligned with audit |
| Data-subject requests, consent records | `data_subject_requests`, `consent_records` | C3 | Evidence of lawful processing | DR-21 |
| Retention policies, legal holds | `retention_policies`, `legal_holds` | C3 | | Lifecycle |
| Feature flags, settings | `feature_flags`, `system_settings` | C1 | Secrets must not live here | Versioned |
| Secrets, API and webhook keys | secret manager | C3 | Never in database, repo, logs or prompts (AGENTS.md) | Rotated |
| Notifications and deliveries | `notifications`, `notification_deliveries` | C2 | Metadata, not bodies, kept; bodies minimal | DR-21 (REQ-017 OD-6) |
| Outbox / inbox | `outbox_events`, `inbox_events` | C2 | Payload IDs and non-sensitive fields only | Short after processing |
| Templates | `notification_templates` | C1 | | Versioned |
| Approval requests | `approval_requests` | C3 | Refund, payout, commission and AI-proposed action approvals; amounts and decisions | As audit |
| Suspensions | `suspensions` | C3 | Reasons may identify individuals | DR-21 |
| Scheduled jobs | `scheduled_jobs` | C1 | No personal data | Lifecycle |

### 3.6 Later domains (classify now to avoid rework)
| Data | Class | Notes |
|---|---|---|
| Player level, handedness, preferences | C2 | Rating provenance labelled (BR-009) |
| Precise location, location-derived profile data | C3 | Higher risk for harassment; coarse only in logs and analytics |
| Messages and open-match content | C2 | Moderation access audited |
| Reviews | C2 until published; C0 after | |
| **Any data about minors, guardian relationships, safeguarding records** | **C3** | Blocked until ADR-011; extra access limits |
| Tournament entries, results | C2; published results C0 | Published results immutable (BR-013) |
| Dispute evidence | C3 | Restricted access (BR-014) |
| Health or injury information (if ever collected, for example weather/medical withdrawal) | C3 and possible special-category data | Counsel must confirm before collecting |
| AI session transcripts and tool invocations | C2/C3 depending on content | No raw sensitive payloads (SECURITY doc) |

## 4. Field-level protection (proposed)
| Field | Protection |
|---|---|
| Password/OTP/refresh secrets | One-way hashes |
| Webhook raw bodies, verification documents | Envelope encryption, private object storage |
| Beneficiary and identity document references | Tokenised or encrypted; masked display (last digits only) |
| Phone/email | Encrypted at volume; consider application-level encryption with blind index if threat review requires (open) |
| Audit and ledger | Integrity controls rather than encryption (DR-24) |

## 5. Rules that apply to everyone
1. New columns, events and API fields must declare a class in the PR; unclassified data is treated as C3 until classified.
2. Logs and traces carry identifiers and correlation IDs, never C2 values or C3 data. Internal record IDs (UUIDs) of C2 and C3 rows are identifiers and may be logged; secrets, raw payloads, document contents and personal values may not. Whether an opaque provider reference (for example a payment provider reference) may be logged for debugging is open (see §7). CI runs canary-based scans (T1-AC-115).
3. Analytics, search read models and exports use the lowest class that satisfies the use case; per-person tracking needs a stated purpose and consent where required.
4. Production data is not copied to non-production. Test data is synthetic (AGENTS.md).
5. AI context is limited to what the invoking user may already access, with C3 excluded.
6. Sharing with any processor requires an approved agreement and region review before real data flows (DR-15, DR-21).
7. Classification is reviewed when a table is added, a provider is chosen, or a new feature collects personal data.

## 6. How this becomes controls
- Add a `data_class` annotation to the logical model and to API schemas, validated in CI.
- Log-redaction library and canary tests keyed to C2/C3 field names.
- Export, report and analytics paths check class before returning data.
- Test-data generators produce only synthetic C2/C3 values.
- Retention job reads `retention_policies` by data class (REQ-021).

## 7. Open items
- DR-21: retention per class, lawful basis, consent text, which data counts as sensitive personal data, DPO/owner and DSR timelines (legal).
- DR-15: processors and regions for SMS, email, maps, payment, KYC and AI providers.
- Whether application-level encryption with blind indexes is required for phone/email.
- Classification of AI transcripts after REQ-020 is written.
- Owner for the classification register.
- Whether opaque provider references may appear in logs and traces (needed to debug webhooks; the C3 "never in logs" rule needs an explicit exception or a ruling).

**Review/approval:** Security: ______ Legal: ______ Date: ______
