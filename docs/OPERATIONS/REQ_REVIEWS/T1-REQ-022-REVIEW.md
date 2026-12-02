# Review of T1-REQ-022 Platform Administration (draft, 2026-12-02)

**Status:** Draft review by Claude. It is not an approval. The requirement stays `Draft v2` until the product owner and Security approve it and the names are recorded. No requirement text was changed in this review. Approval thresholds, who approves elevation, and who may suspend an organization are decisions for the owner (DR-16), not for this review.
**Reviewed against:** `T1-REQ-022-PLATFORM-ADMIN.md`, BR-001, BR-006, BR-016, BR-017, BR-018, `AUTHORIZATION_MATRIX.md` §5, §8, §9, §10, `TRACEABILITY_MATRIX.md` (§2, §3, §10.1), `DECISION_REGISTER.md` (DR-11, DR-16, DR-23, DR-24, DR-36), and the earlier reviews of REQ-001, 002, 005, 007, 017 and 021.
**Method:** read every section and AC, then compared the permissions table, the elevation and approval flows and the event names with the authorization matrix and the other P0 requirements. I did not read REQ-018 to REQ-020, so the moderation and AI approval paths are only cross-referenced.

## 1. Mapping check
ACs 067–069 and 117–122 are mapped (BR-001 to 069, 117, 118; BR-016 and BR-018 to 121 and 068). The proposal in §10.1 maps 067 → BR-002, 119 and 120 → BR-001, 122 → BR-001 and BR-017. Link changes to propose:
- **BR-006:** the header cites it, but no AC is mapped. Map AC-121 (refund and payout approvals need another person) to BR-006 as well as BR-016.
- **AC-067 and AC-119:** both notify a party. Add BR-015.
- **AC-067:** add BR-017 (decision and reason recorded).
- **AC-068:** also BR-005 (existing bookings keep their snapshot).
ADR-002 and ADR-004 are cited as decisions in the header; both are `Open`.

## 2. Contradictions and ambiguities
| # | Finding | Sources | Needed from |
|---|---|---|---|
| C1 | **"No platform role implies tenant data access without elevation" versus the matrix.** §8 says so. The matrix lets finance (FIN) view payments, settlement statements and platform reports without elevation, and lets platform operations (OPS) approve venues, which means reading submissions and documents. §5 also lets the reviewer open documents with no elevation. The sentence needs to say which tenant data each platform role may read as part of its function, and that anything else needs elevation. | §8, §5 vs AUTHORIZATION_MATRIX §5, §8 | Security + Product |
| C2 | **Dual control: threshold or always.** §5 says a different person approves commission activation "above the threshold" (OD-2). The matrix shows commission changes as two-person (✔2 M) for draft and activation, with no threshold. §8 repeats "higher amounts need a second approver" for refunds and payouts. | §5, §8 vs AUTHORIZATION_MATRIX §6, §8 | Finance + Security (DR-16) |
| C3 | **Role names.** §2 lists reviewer, support agent, finance approver, moderator, super admin and security reviewer. The matrix has OPS, SUP, FIN and ADM only. Reviewer is presumably OPS, super admin ADM, and "security reviewer" has no matrix row (same finding as REQ-021 C6). | §2 vs AUTHORIZATION_MATRIX §2 | Product + Security |
| C4 | **Event names.** §10 emits `account.suspended|reinstated`. REQ-001 emits `user.suspended` and REQ-002 emits `venue.suspended`; REQ-017's catalogue uses `venue.suspended`. It is not said whether `account.suspended` replaces them or is an additional event for users, organizations and venues. | §10 vs REQ-001, 002, 017 | Owners of the four requirements |
| C5 | **Suspension reinstatement "mirrors".** §5 says reinstatement mirrors suspension. For venues, REQ-002 §5 says `suspended → unpublished` and then the owner republishes; the venue does not return directly to `published`. Reinstating a user or organization has no stated target state. | §5 vs REQ-002 §5 table | Product |
| C6 | **Suspension effects.** AC-119 says "sessions are revoked or new holds blocked per scope". The scope for an organization is not stated (all its venues? existing bookings?). Existing confirmed bookings under a suspended venue or organization are undecided (REQ-002 OD-4, DR-17). | AC-119, REQ-002 OD-4 | Product + Legal (DR-17) |
| C7 | **MFA reading.** AC-122 requires "satisfied MFA". The matrix has a proposed reading (sign-in MFA plus step-up for ✔M actions) that still needs confirmation. This is the open point F3 in the REQ-001 review. | AC-122, AC-076, AUTHORIZATION_MATRIX §10 rule 4 | Security |
| C8 | **AC-121 scope.** AC-121 covers refunds, payouts and AI-proposed actions. The matrix rule 2 also lists commission, elevations and platform role grants, and REQ-001's proposed AC-221 covers role grants. Commission and elevation have no AC for separation of duties. | AC-121 vs AUTHORIZATION_MATRIX §10 rule 2 | Requirement editor |

## 3. Gaps in acceptance criteria
1. **Concurrent decisions.** §6 says first commit wins and the second sees a conflict. No AC.
2. **Elevation limits.** AC-069 and AC-117 require expiry. No AC says an elevation has a maximum duration, cannot be extended by its holder, or must name one tenant. §6 says open sensitive views close at expiry; no AC says tenant data is not served from caches after expiry. The maximum duration is `[CONFIGURABLE]` (DR-16) and unset.
3. **Separation of duties.** See C8: no AC for commission activation or support elevation approval by a different person.
4. **Commission effective time.** AC-068 protects existing bookings. A quote issued before activation is honoured until it expires (DR-08, AC-022 in REQ-006). No AC says which fee version applies to such a quote, and none says an activation takes effect only at its effective date.
5. **Suspension lifecycle.** AC-119 covers the suspension. Reinstatement, repeated suspension of the same target, and the reason being mandatory have no AC.
6. **Flags and settings.** AC-122 requires before and after values, actor and reason. §5 and §6 say changes are versioned and reversible by reverting the version. No AC tests rollback, or that only the super admin role may change them (matrix).
7. **Document access by reviewers.** §5 says access is audited. No AC (shares the audit-coverage list in REQ-021 C5).
8. **Operational views.** Delivery failures and reconciliation exceptions are in scope; the matrix limits who sees them. No AC.
9. **Unelevated access.** Once C1 is decided, an AC should state that platform roles are denied tenant data beyond the list the decision gives.

I did not write these ACs. Gaps 1, 3, 5, 6, 7, 8 can be drafted now. Gap 2 needs the DR-16 maximum, gap 4 needs the REQ-006 quote rule confirmed, and gap 9 needs C1.

## 4. Smaller points
- **Admin session policy.** Shorter session lifetimes or step-up for admin sessions are not addressed (REQ-001 OD-5). OD-6 (network restrictions) is open (DR-24).
- **Settings that change money or security.** Flags and settings are changed by one role. A setting that selects the payment provider mode or switches the mock adapter must not be settable in production (see the REQ-007 review). Consider requiring two-person approval for such settings.
- **Organizer verification (OD-5)** is out of scope here and depends on DR-23 and DR-36.
- **Phase 1.** Nothing in this requirement is in the first slice. The identity work (item 3) comes first, then support elevation depends on it.

## 4a. Step 1 applied (2026-12-02)
- Wording: header marks ADR-002 and ADR-004 as Open. BR links: AC-067 and AC-119 add BR-015, AC-067 adds BR-017, AC-121 adds BR-006 (matrix §10.1 and §10.2).
- C8: instead of changing AC-121, added proposed T1-AC-280 for commission and elevation approvals.
- Gaps 1, 3, 5, 6, 7, 8: added proposed T1-AC-279 to 284 (concurrent decisions, separation of duties, suspension lifecycle, settings rollback, document access audit, operational views).
- Not done: C1 to C7 (Security, Product, owners), gaps 2, 4, 9 and OD-2 to OD-4.

## 5. Recommendation
Do not approve REQ-022 yet.
1. **Now (wording):** fix C8 and the BR links in §1, mark ADR-002 and ADR-004 as open in the header, and align the event names after C4.
2. **Draft ACs now:** gaps 1, 3, 5, 6, 7, 8.
3. **Decisions:** C1, C2, C3 (Security and Product), C5, C6 (Product, with DR-17), C7 (Security), C4 (owners).
4. **After DR-16 and DR-17:** gaps 2, 4, 9 and OD-2, OD-3, OD-4.
