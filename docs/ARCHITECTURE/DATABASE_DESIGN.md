# Database Design — Logical Model (Draft v2)

**Status:** Draft v2. This is a logical model, not a physical schema. It incorporates the Draft v2 P0 requirements (T1-REQ-001–007, 017, 021, 022, 024) and the ADRs 007, 013 and 014 (accepted 2026-11-30). **Items marked [ADR-nnn] refer to the ADR register (007, 013, 014 are Accepted; others may still be Open); items marked [DR-nn] depend on an open item in `docs/OPERATIONS/DECISION_REGISTER.md`.** Validate normalisation, indexes, retention and migration order in the ERD review before any migration is written.

P1/P2 domains (player, open match, membership, coaching, reviews, analytics, AI) keep the earlier baseline in §10 until their requirements are rewritten.

## 1. Conventions
- UUID primary keys (consider time-ordered UUIDs for index locality; decide at schema review).
- `created_at`, `updated_at` as `timestamptz` in UTC. `version` integer on editable aggregates for optimistic concurrency.
- Money: `amount_minor bigint` plus `currency char(3)` (ISO 4217), never floating point. Positive-amount and valid-currency checks.
- Status columns use constrained text or enumerations with a documented transition table; invalid transitions are rejected in the domain service and, where practical, by trigger or check.
- Soft deletion only where lifecycle or legal policy supports it. Financial, audit and published-result rows are never deleted by the application role.
- Venue-local times (`local_open`, `local_close`) are `time` columns interpreted in `venues.timezone` (IANA).
- Tenant column: every tenant-owned table carries `organization_id uuid NOT NULL`, kept consistent with its parent by composite foreign keys [ADR-013].

## 2. Scope map (who may access a row)
| Scope | Tables (examples) | Rule |
|---|---|---|
| Platform | `feature_flags`, `system_settings`, `commission_configs`, `notification_templates`, `retention_policies` | Platform roles only |
| Tenant (organization) | `venues`, `courts`, `court_*`, `price_rules`, `cancellation_policies`, `venue_staff`, `court_occupancy`, `settlements` | `organization_id = ANY(app.org_ids)` [ADR-013] |
| Person (user) | `user_profiles`, `sessions`, `notification_preferences`, `consent_records`, `data_subject_requests` | `user_id = app.user_id` |
| Shared (person + tenant) | `bookings`, `payment_intents`, `refunds`, `quotes` | Owning user, or venue's organization, plus audited elevation |
| Event | `tournaments` and children | Event role grants; cross-tenant court use via `tournament_court_grants` |
| Public read model | `venue_search_index` | Published, non-sensitive data only; rebuildable |

## 3. Identity, access and security
**Pending DR-04 / ADR-004:** `credentials`, `verification_challenges`, `sessions` and `refresh_tokens` below assume custom authentication. If a managed identity provider is chosen, most of them are not needed and only a local `users` mapping plus session references remain.

- `users(id, email_normalized, phone_e164, status, locale, created_at, ...)` — unique normalised identifiers per account policy [DR-04].
- `user_profiles(user_id, display_name, avatar_asset_id, privacy_settings, ...)`
- `credentials(id, user_id, type, secret_hash, created_at, rotated_at)` [ADR-004] — only adaptive hashes.
- `verification_challenges(id, user_id/identifier_hash, channel, code_hash, expires_at, attempts, consumed_at)`
- `sessions(id, user_id, family_id, device_meta, created_at, last_seen_at, revoked_at)`
- `refresh_tokens(id, session_id, token_hash, rotated_at, replaced_by)` — reuse of a rotated token revokes the family (T1-AC-005).
- `organizations(id, legal_name, display_name, verification_status, ...)`
- `organization_memberships(id, organization_id, user_id, role, status, ...)`
- `role_grants(id, user_id, scope_type, scope_id, organization_id NULL, role, status, granted_by, reason, expires_at, revoked_at)` — one table for organization, venue, event and platform scopes; supersedes ad hoc role columns [DR-11].
- `venue_staff(id, venue_id, organization_id, user_id, function_set, status)` — may become a view over `role_grants`.
- `staff_invitations(id, organization_id, venue_id, identifier_hash, role, expires_at, status)`
- `security_events(id, user_id, type, outcome, correlation_id, occurred_at)` — lockouts, cross-tenant denials, MFA failures (distinct from audit, which is in §8).

## 4. Venue and court inventory
- `venues(id, organization_id, name, address, geo_point, timezone, status, version, ...)` with `UNIQUE (id, organization_id)` as the target of composite foreign keys. Statuses [DR-12]: `draft, pending_review, approved, published, rejected, suspended, unpublished, archived`.
- `venue_review_submissions(id, venue_id, organization_id, submitted_by, status, reviewer_id, reason, decided_at)`
- `organization_documents(id, organization_id, asset_id, type, scan_status)`
- `courts(id, venue_id, organization_id, name, surface, indoor_outdoor, lighting, capacity, status, version, ...)` with `FOREIGN KEY (venue_id, organization_id) REFERENCES venues(id, organization_id)` and `UNIQUE (id, organization_id)`. Statuses per BR-002.
- `court_status_history(id, court_id, from_status, to_status, actor_id, reason, at)`
- `court_operating_hours(id, court_id, organization_id, weekday, local_open, local_close, effective_from, effective_to)` — check open < close (overnight windows [DR-26]); exclusion constraint preventing overlapping windows per court/weekday/effective range.
- `court_blackouts(id, court_id, organization_id, starts_at, ends_at, reason, status, created_by)` — the intent record; its blocking effect is materialised in `court_occupancy` (§5).

## 5. Occupancy and booking [ADR-014, DR-02, DR-05]
- `court_occupancy(id, court_id, organization_id, source_type, source_id, during tstzrange, hold_expires_at NULL, created_at)`
  - `source_type IN ('booking','blackout','tournament_block')`
  - `EXCLUDE USING gist (court_id WITH =, during WITH &&)` (requires `btree_gist`)
  - `during = [start, end + buffer)`, half-open, UTC; check `NOT isempty(during)`.
  - Written only by booking, courts and scheduling services.
- `bookings(id, user_id, venue_id, court_id, organization_id, starts_at, ends_at, status, quote_id, policy_snapshot, quote_snapshot, price_total_minor, currency, version, ...)` — composite FK `(court_id, organization_id)`; check `starts_at < ends_at`. Blocking states (`held, awaiting_payment, confirmed, checked_in`) require exactly one `court_occupancy` row; a consistency job verifies this.
- `booking_events(id, booking_id, from_status, to_status, actor_id, reason, at)` — transition log.
- `booking_holds` is **removed as a status owner**: hold expiry is `court_occupancy.hold_expires_at`. Idempotency of hold creation uses `idempotency_keys`.
- `booking_participants(id, booking_id, user_id, role, payment_share_minor)` — retained but out of launch scope until split payment is decided [DR-10].
- `waitlist_entries(id, court_id, requested_range, user_id, status, priority_at)` — out of launch scope [DR-10].
- `idempotency_keys(id, scope, actor_id, key_hash, request_hash, response_ref, created_at, expires_at)` — unique `(scope, actor_id, key_hash)`; same key with a different `request_hash` is rejected (T1-AC-093).
- `tournament_court_grants(id, organizer_organization_id, venue_id, court_id NULL, period, approved_by_organization_id, status)` — explicit cross-tenant authority for event court use [ADR-013].

## 6. Pricing and policy [DR-07, DR-08, DR-28]
- `price_rules(id, venue_id, court_id NULL, organization_id, rule_version, rule_schema_version, rule_json, effective_from, effective_to, status, published_by)` — immutable once published; edits create a new version; overlap constraint or explicit precedence field [DR-28].
- `cancellation_policies(id, venue_id, organization_id, version, effective_from, effective_to, rule_json, status)` — versioned.
- `promotions(id, organization_id NULL, code, rule_json, effective_range, status)`
- `quotes(id, user_id, court_id, organization_id, starts_at, ends_at, lines_json, total_minor, currency, price_rule_version, policy_version, fee_version, expires_at, status)` — immutable lines; `quote_snapshot` on the booking is a copy.
- `commission_configs(id, version, rates_json, effective_from, approved_by, status)` — platform scope (T1-AC-068).

## 7. Commerce and ledger [ADR-002 open; DR-13, DR-14]
- `orders(id, user_id, organization_id, type, subject_ref, amount_minor, currency, status)` — common checkout for bookings, tournament entries, memberships, lessons.
- `payment_intents(id, order_id, provider, provider_ref, amount_minor, currency, status, idempotency_key, expires_at)` — unique `(provider, provider_ref)`.
- `payment_webhook_events(id, provider, event_ref, signature_verified, payload_hash, raw_body_ref NULL, received_at, processed_at)` — unique `(provider, event_ref)`; raw body retained per retention policy [DR-21].
- `ledger_accounts(id, owner_type, owner_id, currency, account_type)`
- `ledger_transactions(id, reference_type, reference_id, posted_at, description)`
- `ledger_entries(id, transaction_id, account_id, direction, amount_minor, currency, posted_at)` — immutable; a deferred constraint trigger verifies debits equal credits per transaction and currency (T1-AC-131); application role has INSERT/SELECT only (T1-AC-132).
- `refunds(id, payment_intent_id, amount_minor, reason, approval_status, requested_by, approved_by, provider_ref, status)`
- `chargebacks(id, payment_intent_id, amount_minor, status, received_at, provider_ref)`
- `fee_postings(id, ledger_transaction_id, commission_version, basis_minor, fee_minor)`
- `provider_settlement_lines(id, provider, settlement_ref, provider_ref, amount_minor, currency, fee_minor, settled_at)`
- `reconciliation_runs(id, provider, period, status, started_at)` and `reconciliation_exceptions(id, run_id, type, payment_intent_id NULL, line_id NULL, status, resolved_by)`
- `settlements(id, organization_id, period_start, period_end, gross_minor, discount_minor, fee_minor, refund_minor, chargeback_minor, net_minor, status)` — net must equal ledger balances (T1-AC-136).
- `payouts(id, settlement_id, beneficiary_ref, amount_minor, status, approved_by)` — beneficiary verification model pending [DR-13].
- `approval_requests(id, type, subject_ref, amount_minor, requester_id, approver_id, decision, reason, decided_at)` — shared by refunds, payouts, commission and AI-proposed actions [DR-16].

## 8. Platform, notifications, audit and compliance
- `outbox_events(id, aggregate_type, aggregate_id, event_type, payload, correlation_id, dedupe_key, available_at, attempts, status, locked_until, last_error_class, created_at)` [ADR-007]; index on `(status, available_at)` and `(aggregate_id, created_at)`.
- `inbox_events(consumer, event_id, processed_at)` — primary key `(consumer, event_id)`.
- `scheduled_jobs(id, name, next_run_at, locked_until, last_run_at, last_status)`
- `notifications(id, user_id, event_type, category, dedupe_key, locale, template_key, template_version, status, created_at)` — unique `dedupe_key` (T1-AC-104).
- `notification_deliveries(id, notification_id, channel, provider, provider_message_id, attempt, status, last_error_class, sent_at, receipt_at)`
- `notification_templates(id, key, locale, channel, version, body, status)` and `notification_preferences(user_id, category, channel, enabled)`
- `audit_events(id, occurred_at, actor_type, actor_id, elevation_id NULL, action, target_type, target_id, organization_id NULL, correlation_id, reason, before_ref, after_ref, outcome)` — INSERT/SELECT only for the application role (T1-AC-111); indexed on `(target_type, target_id, occurred_at)` and `(organization_id, occurred_at)`. No personal-data payloads; references only [DR-21].
- `support_elevations(id, requester_id, approver_id, organization_id, access_level, reason, starts_at, expires_at, revoked_at)` (T1-AC-117/118)
- `suspensions(id, target_type, target_id, reason, actor_id, lifted_at)`
- `data_subject_requests(id, user_id, type, status, identity_verified_at, legal_basis, exception_note, due_at, closed_at)`
- `consent_records(id, user_id, purpose, text_version, channel, granted_at, withdrawn_at)`
- `retention_policies(id, data_class, period, basis, action)` and `legal_holds(id, scope_ref, reason, placed_by, released_at)`
- `feature_flags`, `system_settings`, `setting_versions(id, key, value_ref, changed_by, reason, at)`

## 9. Search read model [DR-19, ADR-012]
- `venue_search_index(venue_id, organization_id, geo_point, searchable_attrs, published, min_price_minor, max_price_minor, updated_at)` — derived, rebuildable (T1-AC-126), updated from outbox events. Not a source of truth for booking.
- `sponsored_placements(id, venue_id, period, label, terms_ref, approved_by)` [DR-20]

## 10. P1/P2 baseline (unchanged; to be revised with their requirements)
### Player and engagement
- `player_profiles(user_id, handedness, self_reported_level, visibility, ...)`
- `player_rating_records(id, user_id, rating_type, value, source, effective_at)`
- `player_relationships(id, source_user_id, target_user_id, relation_type, status)`
- `open_matches(id, host_user_id, venue_id, court_id, starts_at, level_criteria, capacity, status)`
- `open_match_participants(id, open_match_id, user_id, status)`
- `reviews(id, author_user_id, venue_id, booking_id, rating, content, moderation_status)`
- `reports(id, reporter_user_id, target_type, target_id, reason, status)`
- Memberships, packages and coaching have no tables yet; add with REQ-015/016.
### Tournament and scoring
- `tournaments(id, organizer_org_id, venue_id, title, status, timezone, starts_at, ends_at, published_at)` — single `venue_id` does not support multi-venue events; review with REQ-013.
- `tournament_rule_profiles(id, tournament_id, version, rules_json, approved_by)`
- `tournament_categories(id, tournament_id, event_type, gender/category, age_band, skill_band, capacity)`
- `tournament_entries(id, category_id, entry_status, eligibility_status, seed, payment_status)` — payment link should go through `orders`.
- `tournament_entry_players(id, entry_id, user_id, partner_order)`
- `draws(id, category_id, version, algorithm, seed_value, status, input_hash)` — record the PRNG algorithm and version explicitly for reproducibility.
- `draw_nodes(id, draw_id, round_no, position, entry_id, source_node_id, result_id)`
- `matches(id, tournament_id, category_id, draw_node_id, status, scheduled_start, court_id)` — court use materialises as `court_occupancy` rows of type `tournament_block`.
- `match_participants(id, match_id, entry_id, side)`
- `match_score_events(id, match_id, sequence_no, scoring_state, actor_id, created_at)`
- `match_results(id, match_id, result_type, winner_entry_id, score_json, verified_by, published_at)`
- `match_schedule_revisions(id, match_id, old_schedule_json, new_schedule_json, reason, actor_id)`
- `ai_sessions`, `ai_tool_invocations`, `ai_approval_requests`

## 10a. Proposed additions from the Draft v2 P1/P2 requirements (not yet modelled in detail)
Each is a proposal from the named requirement and needs the same tenant column, class and constraint review as §3–9.
- **REQ-008:** `profile_visibility`, `blocks` (hard blocks), rating record `source_ref`.
- **REQ-009:** `open_match_requests`, `open_match_messages`, `moderation_cases` (shared with REQ-018).
- **REQ-010:** `tournament_amendments`, `tournament_fees`, `tournament_venues` (multi-venue events), `tournament_court_grants` (see §5).
- **REQ-011:** `tournament_waitlist`, `entry_invitations`, `eligibility_decisions`, `entry_withdrawals`; entry payments via `orders`.
- **REQ-012:** `draw_inputs`, `draw_revisions`, `draw_approvals`, RNG algorithm identifier on `draws`.
- **REQ-013:** `schedule_proposals`, `schedule_conflicts`, `official_assignments`, `delay_events`.
- **REQ-014:** `score_event.client_event_id`, `scorer_assignments`, `result_versions`, `result_disputes`, `scoring_profiles`.
- **REQ-015:** `membership_plans`, `memberships`, `entitlement_accounts`, `entitlement_entries`, `membership_events`.
- **REQ-016:** `coach_profiles`, `coach_availability`, `coach_occupancy`, `lesson_types`, `lesson_bookings`, `lesson_enrolments`, `payment_split_terms`.
- **REQ-018:** `review_responses`, `disputes`, `dispute_evidence`, `dispute_decisions`.
- **REQ-019:** `report_definitions`, `report_runs`, `report_exports`, `daily_venue_metrics`, `daily_platform_metrics`.
- **REQ-020:** `ai_tools`, `ai_context_policies`.
- **REQ-023:** `devices`, `app_versions`.

**Inbox naming:** `payment_webhook_events` is the durable inbox for provider webhooks (REQ-007); `inbox_events` is the idempotency table for internal outbox consumers (ADR-007). They are different tables with different purposes.

## 11. Key constraints and indexes
- Unique normalised email/phone per account policy; unique `(provider, provider_ref)` and `(provider, event_ref)`; unique idempotency scope keys.
- Composite foreign keys carrying `organization_id` for every tenant-owned child (`courts`, `court_*`, `bookings`, `price_rules`, `court_occupancy`).
- `court_occupancy` GiST exclusion on `(court_id, during)`; the only overlap guard for court time.
- `ledger_entries` immutable and balanced per transaction; `audit_events` append-only; role permissions enforce both.
- Check constraints: `starts_at < ends_at`, positive money, valid currency, valid hours windows.
- Indexes: `court_occupancy(court_id, during)` (gist), `bookings(court_id, starts_at)`, `bookings(user_id, created_at)`, `bookings(organization_id, status, starts_at)`, `outbox_events(status, available_at)`, `payment_intents(provider, provider_ref)`, `audit_events(target_type, target_id, occurred_at)`, geo index on `venue_search_index`.
- RLS policies on tenant, person and shared tables per §2 [ADR-013]; policy performance verified at schema review.
- Partition high-volume audit/outbox tables only after measured volume.

## 12. ERD (P0 core)
```mermaid
erDiagram
  ORGANIZATIONS ||--o{ VENUES : owns
  ORGANIZATIONS ||--o{ ROLE_GRANTS : scopes
  USERS ||--o{ ROLE_GRANTS : holds
  USERS ||--o{ SESSIONS : has
  VENUES ||--o{ COURTS : contains
  COURTS ||--o{ COURT_OPERATING_HOURS : defines
  COURTS ||--o{ COURT_BLACKOUTS : has
  COURTS ||--o{ COURT_OCCUPANCY : blocked_by
  VENUES ||--o{ PRICE_RULES : prices
  VENUES ||--o{ CANCELLATION_POLICIES : sets
  USERS ||--o{ QUOTES : requests
  QUOTES ||--o| BOOKINGS : snapshotted_into
  USERS ||--o{ BOOKINGS : makes
  COURTS ||--o{ BOOKINGS : reserved
  BOOKINGS ||--o| COURT_OCCUPANCY : blocks_while_active
  COURT_BLACKOUTS ||--o{ COURT_OCCUPANCY : materialises
  BOOKINGS ||--o{ BOOKING_EVENTS : logs
  BOOKINGS }o--o| ORDERS : paid_by
  ORDERS ||--o{ PAYMENT_INTENTS : charged_by
  PAYMENT_INTENTS ||--o{ REFUNDS : refunded_by
  PAYMENT_INTENTS ||--o{ CHARGEBACKS : disputed_by
  LEDGER_TRANSACTIONS ||--|{ LEDGER_ENTRIES : balances
  LEDGER_ACCOUNTS ||--o{ LEDGER_ENTRIES : posts_to
  ORGANIZATIONS ||--o{ SETTLEMENTS : receives
  SETTLEMENTS ||--o{ PAYOUTS : pays
  OUTBOX_EVENTS ||--o{ NOTIFICATIONS : triggers
  NOTIFICATIONS ||--o{ NOTIFICATION_DELIVERIES : attempts
  USERS ||--o{ AUDIT_EVENTS : acts
```

## 13. Suggested migration order
1. Extensions and roles (`btree_gist`; owner, application, worker roles) [ADR-013, ADR-015].
2. Identity and access (§3), audit and outbox/inbox skeletons (§8).
3. Organizations, venues, courts, hours (§4).
4. Occupancy, bookings, idempotency (§5) with concurrency tests before anything else is built on them.
5. Pricing and policy (§6).
6. Commerce with mock-provider adapter and ledger (§7).
7. Notifications, compliance tables, admin tables (§8).
8. Search read model (§9). Tournament and P1/P2 tables only after their requirements are approved.

Every migration is reversible or documents its recovery plan; destructive migrations need human approval (AGENTS.md).

## 14. Open items that change this model
- Still open: DR-04 identifier policy and managed vs custom auth; DR-10 booking variants in scope; DR-13 merchant and payout model; DR-14 tax lines; DR-16 approval model; DR-21 retention and raw-payload storage; DR-26 overnight hours.
- Decided 2026-11-30 and already reflected here: DR-05 booking states and single status source; DR-11 role catalogue baseline; DR-12 venue statuses; DR-28 price-rule precedence (the typed schema itself is still to be written).

### Schema review checklist (found in the architecture review; not yet resolved)
- **Tenant column (ADR-013 rule 2):** these tables are tenant or shared scope but have no `organization_id` in this draft: `court_status_history`, `booking_events`, `booking_participants`, `waitlist_entries`, `refunds`, `chargebacks`, `fee_postings`, `payouts` (and `payment_intents`, which is reachable only through `orders`). Add it with composite foreign keys, or record why a table is exempt.
- **`bookings.venue_id` consistency:** `bookings` carries both `venue_id` and `court_id`; add a composite key from `courts(id, venue_id, organization_id)` or drop `venue_id` so they cannot disagree.
- **Timezone snapshot (BR-003):** `bookings` stores UTC instants only. Decide whether to snapshot the venue IANA timezone on the booking, because a venue timezone change (REQ-002 OD-5) would otherwise change displayed local times.
- **Order link:** the ERD shows a booking belonging to an order, but `bookings` has no `order_id`; decide the link (column on `bookings`, or `orders.subject_ref` only).
- **Occupancy for `disputed` and `completed`:** BR-004 says every state outside the four blocking states releases the court, while ADR-014 allows completed rows to remain; resolve before the consistency job is specified (ADR-014 open points).
- **RLS for cross-tenant `tournament_block` writes** and per-aggregate ordering of `outbox_events`: see ADR-013 and ADR-007 open points.
- Tournament, player, review and open-match tables in §10 have no `organization_id` yet (`tournaments` uses `organizer_org_id`); revise when their requirements are approved.
- Whether `venue_staff` is a view over `role_grants` or a separate table.
- Time-ordered UUIDs and partition strategy (at schema review).
- Multi-venue tournaments (REQ-013).

## 15. Data integrity principles (unchanged)
Use database constraints for invariants that can be expressed in SQL. Use transactions for multi-entity state changes. Never use cache as the authoritative booking or payment ledger.

## Note on the outbox scaffold (2026-11-30)
`backend/migrations/0003_outbox_inbox.sql` differs from the §8 sketch: `outbox_events` has an identity `seq` as primary key (used for per-aggregate ordering), `id` is a unique UUID, `status` is one of `pending`, `processing`, `processed`, `dead`, `payload` must be a JSON object, and there is no free-text error column (only `last_error_class`). `scheduled_jobs` is not created yet. Neither outbox table has `organization_id` (they hold no tenant business data, only identifiers); revisit if payloads ever carry tenant data.

## Note: staff-entered bookings (DR-10, 2026-11-30)
Walk-in, cash, pay-later and comped bookings are in launch scope. The logical model does not yet say how a booking records its channel (player or staff-entered), its payment mode (provider, cash, pay-later, comped), who entered or approved it, or how cash and comped amounts appear in the ledger and settlement statements. These need to be decided with REQ-005 OD-8, DR-13 and DR-14 before the `bookings`, `orders` and ledger tables are finalised. `booking_participants` and `waitlist_entries` stay out of scope.
