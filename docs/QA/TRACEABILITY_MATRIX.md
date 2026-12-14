# Traceability Matrix (Draft v1)

**Status:** Draft. Built by hand from the requirement files as of the Draft v2 P0 rewrite; no tests exist yet because there is no code, so every "Test status" is **Not started**. Re-generate or re-check whenever a requirement, business rule or acceptance criterion changes.  
**Chain:** Master Spec outcome → Business Rule (BR) → Requirement (REQ) → Acceptance Criterion (T1-AC) → Test suite (`TEST_STRATEGY.md`) → automated test (tagged with the AC ID).  
**Re-verified 2026-11-30 (script-assisted):** the AC lists in §3 match the `###  T1-AC-nnn` headings in all 24 requirement files exactly (220 ACs, no gaps, no duplicates, none referenced but undefined). The BR rows in §2 do not yet cover every AC; see §10.  
**Update 2026-12-02:** three proposed ACs (T1-AC-221 to 223) were added to REQ-001 in the review (`OPERATIONS/REQ_REVIEWS/T1-REQ-001-REVIEW.md`), so there are now 223 ACs; five more proposed ACs (T1-AC-224 to 228) were added to REQ-002 in its review (`T1-REQ-002-REVIEW.md`), making 228; six more (T1-AC-229 to 234, REQ-003, `T1-REQ-003-REVIEW.md`) make 234; 58 more (T1-AC-235 to 292, REQ-004 to 007, 017, 021, 022 and 024, mapped in §10.2) make 292; 60 more (T1-AC-293 to 352, REQ-008, 010 to 014, 019 and 023, mapped in §10.2) make 352; 44 more (T1-AC-353 to 396, REQ-009, 015, 016, 018 and 020, mapped in §10.2) make 396. The 220 counts elsewhere in this file describe the 2026-11-30 state.  
**Totals (historical text, superseded by the line above):** 190 acceptance criteria (T1-AC-001 to 190). 107 belong to the eleven rewritten P0 requirements (001–007, 017, 021, 022, 024); 71 belong to the eight rewritten P1 requirements (008, 010–014, 019, 023); 12 pre-existing ACs belong to the P2 requirements (009, 015, 016, 018, 020), now rewritten as Draft v2 with 30 additional ACs (T1-AC-191 to 220). The total after this change is 220; see §3 and §8 for per-requirement lists.  
**Note:** the BR rows in §2 and gap list in §4 were written before the P1 rewrite. The P1 rewrite adds ACs that close or narrow G-09 to G-12, G-14, G-17 and G-19 (see the update table in §8); rows have not yet been re-verified line by line.

## 1. Conventions
- Every automated test is tagged with the AC IDs it verifies (for example `@T1-AC-015` in the test name or metadata). One test may cover several ACs; one AC may need several tests.
- CI should fail when an AC ID in a requirement file has no tagged test once its requirement is `Approved` and implemented, and when a test references an unknown AC ID. (`scripts/check-traceability` exists and checks that each AC ID is defined once and that references are not dangling; the check for tagged tests is not written yet.)
- A BR with no AC, or an AC with no BR in its requirement, is a gap listed in §4.

## 2. Business rule → requirement → acceptance criteria
"Partial" means the rule has ACs but a specific clause is not covered; see §4.

| BR | Rule | Requirements | Acceptance criteria | Suite (TEST_STRATEGY) | Coverage |
|---|---|---|---|---|---|
| BR-001 | Identity and tenancy | 001, 002, 004, 005, 006, 007, 008, 009, 010, 011, 012, 013, 014, 015, 016, 017, 018, 019, 020, 021, 022, 023, 024 | 001–005, 008, 059, 062, 069, 075–080, 083–084, 117–120, 122, 147, 151–152, 166, 182, 184–185, 187–188, 191, 209, 215, 220–223, 241, 247, 252, 255, 266, 268, 276, 280–281, 283–284, 288, 293–294, 297, 302, 309, 315, 320, 323, 328, 331, 340–341, 344–346, 348, 352–353, 362, 370, 379, 390 | Security: authorization matrix, tenant escape | Covered |
| BR-002 | Venue and court inventory | 002, 003, 004, 006, 022 | 006–007, 009–011, 013, 067, 081, 086–090, 123, 224–226, 229–234, 236, 242, 251 | Integration; Booking (maintenance conflict) | Partial: published price rule precondition has no AC (G-01) |
| BR-003 | Availability and time | 003, 004, 005, 016, 019 | 012, 015, 018, 082, 091, 094, 097, 124–125, 235, 250, 334, 368 | Booking (adjacent, timezone/DST) | Partial: recurrence and horizon edge cases (G-02) |
| BR-004 | Booking lifecycle | 004, 005, 006, 013, 015, 016, 023 | 015–019, 024, 051, 071, 091–096, 100, 103, 124, 190, 198–199, 202–204, 235, 243–246, 248–249, 257, 321, 349, 357, 359, 365–367 | Booking | Partial: reschedule limits (G-03), pay-later/comped policy has no requirement (G-04) |
| BR-005 | Pricing | 004, 005, 006, 007, 015, 016 | 020–022, 098–103, 125, 201, 237, 249, 251–254, 257, 259, 360, 364, 372 | Unit (price calc), Booking | Covered (quote validity pending DR-08) |
| BR-006 | Payments and refunds | 005, 007, 010, 011, 015, 016, 018, 019, 022, 023, 024 | 023–026, 052, 071, 092, 121, 129–138, 140–141, 153, 159, 180, 190, 200, 202, 205, 211, 245–246, 258–266, 280, 335–336, 356, 363, 365, 372, 382 | Payment | Partial: payout approval/beneficiary and chargebacks have no AC (G-05) |
| BR-007 | Cancellation, reschedule, no-show | 003, 005, 006, 007, 016 | 019, 052, 096, 100, 249, 260 | Booking (policy snapshot) | Partial: venue/weather cancellation path and reschedule have no AC (G-03, G-06) |
| BR-008 | Membership and packages | 015 | 049–050, 098, 197–202, 356–364 | — | Partial → addressed by AC-200 (G-07 narrowed); policy open (DR-44) |
| BR-009 | Player profile and matching | 008, 009, 016 | 027–031, 144–148, 191, 193, 195–196, 207, 293–298, 353–355 | — | Partial: junior/safeguarding (blocked by ADR-011) (G-08) |
| BR-010 | Tournament configuration | 010, 011, 012, 014 | 033–035, 039–041, 149–153, 159, 161–164, 176, 299–304, 306, 311–316 | Tournament | Partial: unsupported formats rejected, rule profile versioning (G-09) |
| BR-011 | Registration and eligibility | 011, 012 | 036–038, 155–160, 163, 307–310 | Tournament | Partial: waitlist promotion, payment independent of eligibility, no silent organizer change (G-10) |
| BR-012 | Scheduling and court allocation | 013 | 042–044, 167–172, 317–324 | Tournament (schedule conflicts) | Partial: weather suspension/resume (G-11) |
| BR-013 | Scoring and results | 014 | 045–048, 173–179, 325–333 | Tournament (property tests) | Partial: scoring variants (no-ad, tie-break types) (G-12) |
| BR-014 | Reviews, moderation, disputes | 008, 009, 018 | 032, 056–057, 208–213, 298, 354, 374–380 | — | Partial: staff cannot edit or suppress reviews (G-13) |
| BR-015 | Notifications | 001, 009, 010, 011, 012, 013, 014, 015, 016, 017, 018, 022, 023, 024 | 041, 044, 047, 053–055, 067, 079, 104–109, 119, 138, 141, 150, 153, 156–157, 163, 169, 171, 188, 194, 200, 210, 267–273, 281, 346–347, 373, 381 | Integration (outbox) | Covered |
| BR-016 | AI actions | 007, 010, 012, 013, 014, 018, 019, 020, 022 | 061–063, 121, 134, 154, 165, 168, 214–220, 305, 333, 344, 383–393, 395–396 | Security (AI) | Covered (AC-214–220 added) |
| BR-017 | Audit and retention | 001, 002, 006, 007, 008, 009, 010, 011, 012, 013, 014, 015, 016, 017, 018, 019, 020, 021, 022, 023, 024 | 003–004, 047, 057, 060–061, 063–067, 075–076, 084, 110–116, 122, 143, 157, 166, 169, 178, 182, 188, 195, 202, 205, 207, 209–212, 216, 220, 256, 265, 272–278, 281–283, 296, 304, 310, 316, 324, 332, 340, 342, 351, 358–359, 371, 378, 380, 387, 392, 395 | Security, Integration | Covered (periods pending DR-21) |
| BR-018 | Marketplace ranking and fees | 004, 006, 007, 010, 016, 019, 022 | 014, 058, 068, 102, 125, 136, 180, 205, 239, 280, 306, 334–336 | Contract, Payment | Covered |

## 3. Requirement → ACs → test suites
| REQ | Domain | ACs | Primary test suites | Test status |
|---|---|---|---|---|
| 001 | Identity & access | 001–005, 075–080, 221–223 | Security (authz matrix, tenant escape, auth abuse), integration | Not started |
| 002 | Organization & venue | 006–008, 081–085, 224–228 | Integration, authz, E2E owner onboarding | Not started |
| 003 | Court inventory | 009–011, 086–090, 229–234 | Integration (constraints), Booking (maintenance), E2E | In progress (slice 1: AC-009, 010, 087) |
| 004 | Discovery & search | 012–014, 123–128, 235–242 | Integration, performance, contract | Not started |
| 005 | Availability & booking | 015–019, 091–097, 243–250 | Booking suite, concurrency, E2E player booking | In progress (slice 1: AC-015, 016, 018, 091, 094, 244; slice 2: AC-017, 021, 092, 093, 243; slice 3: AC-019, 245; slice 4: reschedule, TJ-AC-9 to 11, no AC yet; slice 5: AC-096 window part only, authorization open) |
| 006 | Pricing & policy | 020–022, 098–103, 251–257 | Unit (property-based money), Booking | In progress (slice 1: AC-098; slice 2: AC-021 server total; slice 3: AC-019, 100, 254; slice 4: AC-100 for reschedule values in the snapshot) |
| 007 | Payments & ledger | 023–026, 129–137, 258–266 | Payment suite, contract (webhooks), reconciliation | In progress (slice 2, manual slip path: AC-017, 092, 131, 132, 137, 258, 259, 261, 262; slice 3: AC-025, 134, 260, 264 at service level) |
| 008 | Player profile | 027–029, 144–148, 293–298 | Authz, privacy | Not started |
| 009 | Open match & community | 030–032, 191–196, 353–355 | Integration, moderation, concurrency | Not started |
| 010 | Tournament setup | 033–035, 149–154, 299–306 | Tournament, authz | Not started |
| 011 | Registration & eligibility | 036–038, 155–160, 307–310 | Concurrency, tournament | Not started |
| 012 | Draw & seeding | 039–041, 161–166, 311–316 | Tournament (draw sizes 2–32, determinism, golden files) | Not started |
| 013 | Scheduling & allocation | 042–044, 167–172, 317–324 | Tournament (conflicts, rest), concurrency | Not started |
| 014 | Scoring & results | 045–048, 173–179, 325–333 | Tournament (property-based scoring), offline sync | Not started |
| 015 | Membership & packages | 049–050, 197–202, 356–364 | Integration (ledger balance, property-based), concurrency | Not started |
| 016 | Coaching & lessons | 051–052, 203–207, 365–373 | Concurrency, payment split | Not started |
| 017 | Notifications | 053–055, 104–109, 267–273 | Integration (outbox, retry, dedupe), security (PII scan) | Not started |
| 018 | Reviews & disputes | 056–057, 208–213, 374–383 | Authz, moderation, evidence access | Not started |
| 019 | Analytics & reporting | 058–060, 180–184, 334–344 | Authz, export audit, reconciliation | Not started |
| 020 | AI agent | 061–063, 214–220, 384–396 | Security (tool authorization, prompt injection corpus) | Not started |
| 021 | Audit & compliance | 064–066, 110–116, 274–278 | Security, integration (retention), log scanning | In progress (slice 6: AC-064, 110, 111, 116, 274, 275 for the actions built so far; actor unchecked; 066, 112–115, 276–278 not started) |
| 022 | Platform administration | 067–069, 117–122, 279–284 | Authz matrix, separation of duties | Not started |
| 023 | Mobile web experience (app ACs 185, 186, 188, 345–348, 350, 351 dropped) | 070–071, 187, 189, 190, 349, 352 | E2E, resilience, accessibility | Not started |
| 024 | Reliability & observability | 072–074, 138–143, 285–292 | Non-functional (restore drill, chaos, load), integration (tracing) | In progress (slice 7: AC-072 for logs only, 138 for the steps built, 142, 143, 286, 289, 291, 292; 073, 074, 139–141, 285, 287, 288, 290 not started) |

## 4. Gaps and proposed follow-up
Gap items are not new requirements. Each needs a product or architecture decision, or a requirement rewrite, before an AC can be written. IDs are for tracking only.

| Gap | Missing coverage | Suggested home | Related decision |
|---|---|---|---|
| G-01 | A court without a published price rule (or valid hours) cannot be booked (BR-002) | REQ-003 / REQ-005 | — |
| G-02 | Booking horizon edge cases; DST-style tests listed in strategy have no AC. Recurring bookings are out of launch scope (DR-10, 2026-11-30) | REQ-005 | DR-25 (values) |
| G-03 | Reschedule rules and limits (BR-004, BR-007): deferred to a later release (DR-25, 2026-11-30) | REQ-005 | DR-25 |
| G-04 | Pay-later or comped booking policy referenced by BR-004 does not exist; **now in launch scope** (DR-10, 2026-11-30), so it blocks Phase 1 item 8 | REQ-005 / BR-004 | REQ-005 OD-8 |
| G-05 | Payout approval and beneficiary verification; chargeback handling | REQ-007 | DR-13, DR-16 |
| G-06 | Venue-initiated and weather cancellation path with its own refund policy (BR-007) | REQ-003, REQ-006 | DR-17 |
| G-07 | Subscription renewal, cancellation, failed-payment states (BR-008) | REQ-015 rewrite | — |
| G-08 | Junior accounts, guardian consent, safeguarding (BR-009) | REQ-008 | ADR-011 |
| G-09 | Unsupported or ambiguous formats rejected; rule profile versioned and frozen at registration open (BR-010) | REQ-010 | ADR-008 |
| G-10 | Waitlist promotion; entry payment status independent of eligibility; organizer cannot silently alter eligibility (BR-011) | REQ-011 | ADR-008 |
| G-11 | Weather suspension and resume/restart policy (BR-012) | REQ-013 | ADR-008 |
| G-12 | Scoring variants: no-ad, standard and match tie-break, configured set formats (BR-013) | REQ-014 | ADR-008 |
| G-13 | Venue staff cannot buy, suppress or edit reviews outside moderation (BR-014) | REQ-018 | — |
| G-14 | Accessibility: WCAG 2.2 AA target (Master Spec §11, UX §4) has no AC | REQ-023 / UX spec | — |
| G-15 | Performance targets (booking write p95 500 ms, read p95 800 ms, Master Spec §11) have no AC with a test condition | REQ-005, REQ-004, REQ-024 | DR-22 |
| G-16 | Localization: Thai default and English-ready resources have no AC | UX / REQ-023 | — |
| G-17 | Live-score delivery and offline score-entry sync (UX §5) not in REQ-014 | REQ-014 | — |
| G-18 | Receipts and tax invoices have no requirement | New or REQ-007 | DR-14 |
| G-19 | Standings and tie-break calculation (architecture §8, step 7) has no AC | REQ-014 | ADR-008 |

## 5. Master Specification outcomes → requirements
| Outcome (Master Spec) | Requirements | Notes |
|---|---|---|
| §9 Player booking journey | 004, 005, 006, 007, 017 | Covered by P0 ACs; E2E journey test spans all five |
| §9 Venue onboarding | 002, 003, 006, 022 | Covered |
| §9 Tournament lifecycle | 010–014, 007 (entry fees) | Blocked on ADR-008; requirements are Draft v2 but rule-profile-driven |
| §11 No overlapping bookings | 005, 003 | AC-015, 087; ADR-014 |
| §11 Payment idempotent and reconciled | 007 | AC-023, 026, 133, 135 |
| §11 RPO/RTO | 024 | AC-073, 139 |
| §11 Availability 99.9% | 024 | AC-074, 141 (alerting only; SLO values pending DR-22) |
| §11 Latency targets | 004, 005, 024 | Gap G-15 |
| §11 WCAG 2.2 AA | 023, UX | Gap G-14 |
| §11 Traceability of privileged, financial, result changes | 021 | AC-064, 110, 116 |
| §4 Localization (th-TH, en) | UX, 023 | Gap G-16 |

## 6. Requirement files without business-rule links
All 24 requirements now state their BR references in their headers. Their BR mapping above is inferred from names and acceptance criteria and must be confirmed when each is rewritten.

## 7. Maintenance
- Update this file in the same change as any requirement, BR or AC edit.
- Before a requirement is set to `Approved`, its row here must show no unresolved gap.
- When code exists, replace "Not started" with the test IDs and last run status taken from CI output, never from memory.
- Planned automation: a script that lists AC IDs from `docs/REQUIREMENTS/*.md`, scans tests for tags, and reports missing or unknown IDs.

## 8. Update after the P1 rewrite
Gaps from §4 that the P1 requirements now address. "Narrowed" means an AC exists but the underlying decision is still open, so the AC cannot yet be fully tested.

| Gap | Status | New ACs | Remaining dependency |
|---|---|---|---|
| G-09 Unsupported formats rejected; rule profile versioned/frozen | Narrowed | 149, 150 | ADR-008 |
| G-10 Waitlist promotion; payment independent of eligibility; no silent eligibility change | Narrowed | 155, 156, 157 | ADR-008, DR-37 |
| G-11 Weather suspension and resume | Narrowed | 171 | Rule-profile parameters (DR-38) |
| G-12 Scoring variants | Narrowed | 175 (profile required); variant list still in rule profile | ADR-008, DR-35 |
| G-14 Accessibility WCAG 2.2 AA | Narrowed | 189 (mobile-viewport journeys only) | Web journeys still need an AC (UX spec) |
| G-17 Live score and offline sync | Narrowed | 177, 179 | DR-39 |
| G-19 Standings and tie-break calculation | Not closed | 176 only drives updates from published results | Rule profile and DR-39 |
| G-13, G-15, G-16, G-18 | Unchanged | none | G-13 needs REQ-018 rewrite; others need decisions or a new requirement |

BR rows in §2 for BR-009 to BR-013 should be re-checked against the new ACs when ADR-008 is accepted.

## 10. ACs not yet mapped to a BR row (checked 2026-11-30)
Of the 220 ACs, 116 appear in the §2 BR table and 104 do not. The unmapped ACs were added by the P1/P2 rewrites or cover non-functional and platform concerns with no single BR. Mapping them is a requirements-review task: it must be done from each requirement's `Business rules` header and its text, not guessed here. Where an AC has no BR, either link a BR or record that it is a requirement-level rule only.

| REQ | Unmapped | AC IDs |
|---|---|---|
| 002 | 3 of 8 | 83–85 |
| 004 | 5 of 9 | 123–124, 126–128 |
| 008 | 5 of 8 | 144–148 |
| 009 | 8 of 9 | 30–31, 191–196 |
| 010 | 6 of 9 | 149–154 |
| 011 | 6 of 9 | 155–160 |
| 012 | 6 of 9 | 161–166 |
| 013 | 6 of 9 | 167–172 |
| 014 | 7 of 11 | 173–179 |
| 015 | 6 of 8 | 197–202 |
| 016 | 7 of 7 | 51–52, 203–207 |
| 018 | 6 of 8 | 208–213 |
| 019 | 6 of 8 | 58, 180–184 |
| 020 | 7 of 10 | 214–220 |
| 022 | 4 of 9 | 67, 119–120, 122 |
| 023 | 8 of 8 | 70–71, 185–190 |
| 024 | 8 of 9 | 72–74, 138–139, 141–143 |

### 10.1 Proposed mapping of the 104 unmapped ACs (draft, 2026-12-02, merged into §2 on 2026-12-02; awaiting requirement approval)
Merged into §2 with these adjustments from the requirement reviews: AC-041, 044, 047, 150, 153, 156, 157, 163, 169, 171, 200, 210 add BR-015; AC-047, 057, 061, 063, 157, 166, 169, 178, 202, 205, 207, 209, 211, 188 add BR-017; AC-169 and 178 no longer cite BR-007 and BR-014 (BR-007 is booking cancellation policy; BR-014 does not define the tournament dispute workflow, so AC-178 maps to BR-013 and BR-017); AC-159, 163, 176 add BR-010; AC-199, 202 add BR-004; AC-205 adds BR-018; AC-062, 182, 209, 215, 220 add BR-001; AC-180 adds BR-006. The table below is kept as first drafted.
Method: each AC was read in its requirement file and linked to a BR taken from that requirement's `Business rules` header, checked against the BR title in `BUSINESS_RULES.md`. "REQ-only" means no BR covers the AC's subject (platform, non-functional or UX rule) and it is recorded as a requirement-level rule. This is a proposal, not an approval; BR-008 to BR-014 text is itself unapproved (ADR-008 and other open decisions), so those links may move.

| REQ | AC → BR |
|---|---|
| 002 | 83 → BR-001; 84 → BR-001, BR-017; 85 → REQ-only (document scanning); 224, 225, 226 → BR-002; 227, 228 → REQ-only (added 2026-12-02 review) |
| 004 | 123 → BR-002; 124 → BR-003, BR-004; 126, 127, 128 → REQ-only (read model, rate limit, pagination) |
| 008 | 144, 145, 146, 148 → BR-009; 147 → BR-009, BR-001 |
| 009 | 30, 31, 193, 196 → BR-009; 191 → BR-009, BR-001; 192 → REQ-only (capacity under concurrency); 194 → BR-015; 195 → BR-017, BR-009 |
| 010 | 149, 150 → BR-010; 151, 152 → BR-010, BR-001; 153 → BR-010, BR-006; 154 → BR-016 |
| 011 | 155, 156, 158, 160 → BR-011; 157 → BR-011, BR-017; 159 → BR-011, BR-006 |
| 012 | 161, 162, 164 → BR-010; 163 → BR-011; 165 → BR-016; 166 → BR-001 |
| 013 | 167, 170, 171, 172 → BR-012; 168 → BR-012, BR-016; 169 → BR-012, BR-007 |
| 014 | 173, 174, 175, 176, 177, 179 → BR-013; 178 → BR-014 |
| 015 | 197, 199 → BR-008; 198 → BR-008, BR-004; 200, 202 → BR-008, BR-006; 201 → BR-008, BR-005 |
| 016 | 51, 203, 204 → BR-004; 52 → BR-006, BR-007; 205 → BR-006; 206 → REQ-only (verification label); 207 → BR-009 (minors) |
| 018 | 208, 209, 213 → BR-014; 210 → BR-014, BR-017; 211 → BR-014, BR-006; 212 → BR-014, BR-017 |
| 019 | 58, 180 → BR-018; 181, 183 → REQ-only; 182 → BR-017; 184 → BR-001 |
| 020 | 214, 215, 217, 218, 219 → BR-016; 216, 220 → BR-016, BR-017 |
| 022 | 67 → BR-002, BR-015, BR-017; 119 → BR-001, BR-015; 120 → BR-001; 122 → BR-001, BR-017 |
| 023 | 70, 186, 189 → REQ-only; 71, 190 → BR-004, BR-006; 185, 187 → BR-001; 188 → BR-001, BR-015 |
| 024 | 138 → BR-006, BR-015; 141 → BR-006, BR-015; 143 → BR-017; 72, 73, 74, 139, 142 → REQ-only |

Result of the merge (2026-12-02): of the 396 ACs, 361 appear in a §2 row and 35 are REQ-only (70, 72–74, 85, 126–128, 139, 142, 181, 183, 186, 189, 192, 206, 227, 228, 238, 240, 279, 285–287, 289–292, 337–339, 343, 350, 369, 394). The count below is the original 2026-12-02 draft for the 104 ACs.

Count: 15 ACs are REQ-only (70, 72–74, 85, 126–128, 139, 142, 181, 183, 186, 189, 206) and 89 link to a BR. Reviewers should confirm in particular: 124 (BR-003 vs BR-004), 192 (concurrency), 67 (BR-002 vs BR-001) and 206 (a BR for coach verification is missing).

REQ-001, 003, 005, 006, 007, 017 and 021 are fully mapped. BR-008 to BR-014 rows remain stale until ADR-008 and the other open decisions are made.

### 10.2 BR mapping of the ACs added in the 2026-12-02 reviews (proposed)
These mappings were merged into the §2 rows on 2026-12-02 together with the review adjustments listed under §10.1. They stay proposals until the requirements are approved. "REQ-only" means no BR covers the subject.

| REQ | AC → BR |
|---|---|
| 004 | 235 → BR-003, BR-004; 236 → BR-002; 237 → BR-005; 238 → REQ-only; 239 → BR-018; 240 → REQ-only; 241 → BR-001; 242 → BR-002 |
| 005 | 243, 244, 248 → BR-004; 245, 246 → BR-004, BR-006; 247 → BR-001; 249 → BR-004, BR-005, BR-007; 250 → BR-003 |
| 006 | 251 → BR-002, BR-005; 252 → BR-005, BR-001; 253, 254 → BR-005; 255 → BR-001; 256 → BR-017; 257 → BR-005, BR-004 |
| 007 | 258, 261, 262, 263, 264 → BR-006; 259 → BR-005, BR-006; 260 → BR-006, BR-007; 265 → BR-006, BR-017; 266 → BR-001, BR-006 |
| 017 | 267, 269, 270, 271 → BR-015; 268 → BR-015, BR-001; 272, 273 → BR-015, BR-017 |
| 021 | 274, 275, 277, 278 → BR-017; 276 → BR-017, BR-001 |
| 022 | 279 → REQ-only; 280 → BR-001, BR-006, BR-018; 281 → BR-001, BR-015, BR-017; 282 → BR-017; 283 → BR-001, BR-017; 284 → BR-001. Also AC-121 → BR-006 (in addition to BR-016) |
| 024 | 285, 286, 287, 289, 290, 291, 292 → REQ-only; 288 → BR-001 |
| 008 | 293, 297 → BR-001, BR-009; 294 → BR-009, BR-001; 295 → BR-009; 296 → BR-009, BR-017; 298 → BR-009, BR-014 |
| 010 | 299, 300, 301, 303 → BR-010; 302 → BR-001, BR-010; 304 → BR-010, BR-017; 305 → BR-016; 306 → BR-010, BR-018 |
| 011 | 307, 308 → BR-011; 309 → BR-001, BR-011; 310 → BR-011, BR-017 |
| 012 | 311, 312, 313, 314 → BR-010; 315 → BR-001, BR-010; 316 → BR-010, BR-017 |
| 013 | 317, 318, 319, 322 → BR-012; 320, 323 → BR-012, BR-001; 321 → BR-012, BR-004; 324 → BR-012, BR-017 |
| 014 | 325, 326, 327, 329, 330 → BR-013; 328 → BR-013, BR-001; 331 → BR-001, BR-013; 332 → BR-013, BR-017; 333 → BR-016, BR-013 |
| 019 | 334 → BR-003, BR-018; 335, 336 → BR-018, BR-006; 337, 338, 339, 343 → REQ-only; 340 → BR-017, BR-001; 341 → BR-001; 342 → BR-017; 344 → BR-016, BR-001 |
| 009 | 353 → BR-009, BR-001; 354 → BR-009, BR-014; 355 → BR-009 |
| 015 | 356, 363 → BR-008, BR-006; 357 → BR-008, BR-004; 358 → BR-008, BR-017; 359 → BR-008, BR-004, BR-017; 360, 364 → BR-008, BR-005; 361 → BR-008; 362 → BR-001, BR-008 |
| 016 | 365 → BR-004, BR-006; 366, 367 → BR-004; 368 → BR-003; 369 → REQ-only; 370 → BR-001; 371 → BR-017; 372 → BR-005, BR-006; 373 → BR-015 |
| 018 | 374, 375, 376, 377 → BR-014; 378, 380 → BR-014, BR-017; 379 → BR-001, BR-014; 381 → BR-015; 382 → BR-006; 383 → BR-016 |
| 020 | 384, 385, 386, 388, 389, 391, 393, 396 → BR-016; 387, 392, 395 → BR-016, BR-017; 390 → BR-016, BR-001; 394 → REQ-only |
| 023 | 345, 348, 352 → BR-001; 346 → BR-001, BR-015; 347 → BR-015; 349 → BR-004; 350 → REQ-only; 351 → BR-017 |

## 9. Update after the P2 rewrite
| Gap | Status | New ACs | Remaining dependency |
|---|---|---|---|
| G-07 Membership renewal and failed-payment states | Narrowed | 200 | DR-44 (grace rules, provider recurring billing) |
| G-08 Junior accounts and safeguarding | Narrowed (gated, not designed) | 148, 196, 207 | ADR-011 |
| G-13 Venue staff cannot edit or suppress reviews | Closed at AC level | 209, 210 | Moderation policy (DR-46) |
| New: AI prompt-injection and tool-authorization coverage | Added | 215, 216, 217, 220 | Provider and policy (DR-47) |
