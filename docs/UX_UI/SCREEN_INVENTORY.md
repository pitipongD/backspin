# Screen Inventory

**Status:** Draft v2 (expanded after the UX/UI review). Rows tagged **Spec** come from `UX_UI_SPECIFICATION.md` §2; rows tagged **Req** are screens that an existing requirement or the authorization matrix needs but §2 did not list. State sets are derived from the decided business rules; rows marked *state list open* depend on an open decision and must not be built as shown.

**Standard states (apply to every screen, `UX_UI_SPECIFICATION.md` §7):** loading, empty, error, success, permission-denied. The "Key states" column lists only the domain states that are specific to the screen.

## Player
| Screen | Key states (domain) | Source | Origin |
|---|---|---|---|
| Sign up / sign in / code verification | code sent, invalid code, throttled or locked | REQ-001, T1-AC-075 | Req |
| MFA challenge (roles that require MFA) | challenge, failed, success | REQ-001, DR-11 | Req |
| Account recovery | requested, verified, completed | REQ-001 | Req |
| Sessions and devices | active, revoked | REQ-001, REQ-023 T1-AC-188 | Req |
| Home / Explore | personalized, empty | REQ-004 | Spec |
| Search / Map | no results, location denied | REQ-004, ADR-006 (open) | Spec |
| Venue Detail | published, no bookable court, suspended (T1-AC-081) | REQ-002, REQ-003 | Spec |
| Court Availability | available, held, booked, maintenance (advisory until a hold exists, BR-003) | REQ-005, BR-002, BR-003 | Spec |
| Quote and policy preview | valid, expired, price changed (re-acceptance rule open, DR-08) | REQ-006, BR-005 | Req |
| Booking Checkout | held (countdown), awaiting_payment, payment pending, failed, succeeded, expired | REQ-005, REQ-007, BR-004, BR-006 | Spec |
| My Bookings | filtered by the BR-004 states below | REQ-005 | Spec |
| Booking Detail | held, awaiting_payment, confirmed, checked_in, completed, expired, cancelled, rejected, no_show, disputed | BR-004 | Spec |
| Cancel / reschedule | refund preview from policy snapshot; reschedule rules open (REQ-005 OD-6) | REQ-006, BR-007 | Req |
| Maintenance conflict offer | offered, accepted, declined, expired | AUTHORIZATION_MATRIX §7, T1-AC-087 | Req |
| Receipt | state list open: receipt and tax invoice have no requirement (G-18, DR-14) | TRACEABILITY_MATRIX G-18 | Req |
| Open Matches | discover, request, full, cancelled | REQ-009 | Spec |
| Player Search | results, none, hidden by privacy or block | REQ-008, REQ-009 | Spec |
| Profile / Privacy | public, friends, private | REQ-008 | Spec |
| Block and report | confirm, submitted | REQ-008 T1-AC-029, REQ-009 | Req |
| Tournament List / Detail | state list open (DR-36); earlier draft: draft, private, public, full, closed | REQ-010 | Spec |
| Tournament Registration | eligible, ineligible, waitlist, payment pending (state list open, DR-37) | REQ-011 | Spec |
| Draw / Standings | unpublished, published, revised | REQ-012 | Spec |
| Live Score | live, delayed, disputed, final (delivery mechanism open, DR-39) | REQ-014 | Spec |
| Notifications inbox | in-app inbox scope open (REQ-017 OD-5) | REQ-017 | Spec |
| Notification preferences | per category and channel | REQ-017 | Req |
| Privacy centre (consents, data requests) | open, in progress, closed | REQ-021 | Req |
| Help | no requirement exists | UX spec only | Spec |

## Venue owner
| Screen | Key states (domain) | Source | Origin |
|---|---|---|---|
| Onboarding wizard and verification documents | draft, pending_review, approved, rejected; document scan pending, failed, clean | REQ-002, DR-12 | Req |
| Dashboard | KPIs, no data, permission limited | REQ-019 | Spec |
| Booking Calendar | day, week, conflict, maintenance | REQ-003, REQ-005 | Spec |
| Venues & Courts | venue: draft, pending_review, approved, published, rejected, suspended, unpublished, archived | REQ-002, DR-12 | Spec |
| Courts & Hours | court: draft, active, maintenance, suspended, archived | REQ-003, BR-002 | Spec |
| Blackouts and maintenance | planned, applied, conflicts to resolve | REQ-003, ADR-014 | Req |
| Pricing and cancellation policy | rule/policy versions: draft, published, superseded (status names to be confirmed with the typed schema, DR-28) | REQ-006 | Spec |
| Bookings | BR-004 states; override with reason | REQ-005 | Spec |
| Customers / Members | no requirement before REQ-015 (P2) | UX spec only | Spec |
| Staff | invited, active, suspended; function grants | REQ-001, REQ-002 | Spec |
| Services / Coaches | REQ-016 (P2), state list open | REQ-016 | Spec |
| Events | hosting grants to organizers (`tournament_court_grants`) | ADR-013, REQ-010 | Spec |
| Payments / Settlement | pending, reconciled, exception | REQ-007, REQ-019 | Spec |
| Promotions | draft, active, ended (rules open) | REQ-006 | Spec |
| Reports | per function grant (`reports.view`, `finance.view`) | REQ-019 | Spec |
| Settings | organization details, notification preferences | REQ-002 | Spec |

## Organizer
| Screen | Key states (domain) | Source | Origin |
|---|---|---|---|
| Event Overview | event state list open (DR-36) | REQ-010 | Spec |
| Event Setup | draft, validation errors, published | REQ-010 | Spec |
| Rule Profile | versioned; frozen at registration opening (BR-010); profiles available open (DR-35) | REQ-010, ADR-008 (open) | Spec |
| Categories | configured, capacity | REQ-010, REQ-011 | Spec |
| Entries | pending, eligible, ineligible, waitlist | REQ-011 | Spec |
| Eligibility Review | pending, decided with reason | REQ-011 | Spec |
| Seeding | proposed, approved | REQ-012 | Spec |
| Draw | preview, approved, published, revised | REQ-012 | Spec |
| Schedule | feasible, conflict, unassigned; proposal vs published | REQ-013 | Spec |
| Court Allocation | grants, conflicts | REQ-013, ADR-013 | Spec |
| Officials | assigned, unassigned | REQ-013 | Spec |
| Live Operations | delayed, suspended, resumed | REQ-013, BR-012 | Spec |
| Results | verified, published, corrected (with reason) | REQ-014, BR-013 | Spec |
| Disputes | open, decided | REQ-014 | Spec |
| Finance | entry fees, refunds | REQ-007, REQ-011 | Spec |
| Communications | drafted, sent | REQ-017 | Spec |

## Staff / official
| Screen | Key states (domain) | Source | Origin |
|---|---|---|---|
| Today's Operations | expected, checked_in, late | REQ-005 | Spec |
| Check-in / Match Queue | expected, checked_in, late; QR scan or manual check-in not specified (no requirement) | REQ-005, REQ-013 | Spec |
| Court Assignment | assigned, conflict | REQ-013 | Spec |
| Score Entry | in progress, paused, final, disputed; offline and sync status | REQ-014 T1-AC-177, 179 | Spec |
| Incident Report | no requirement exists (Master §5.4 only) | UX spec only | Spec |
| Escalation | no requirement exists | UX spec only | Spec |

## Platform admin
| Screen | Key states (domain) | Source | Origin |
|---|---|---|---|
| Platform KPIs | KPIs, no data | REQ-019, REQ-022 | Spec |
| Organizations | verification status, suspended | REQ-002, REQ-022 | Spec |
| Venue Review | pending, approved, rejected | REQ-022, REQ-002 | Spec |
| Organizer Review | criteria open (DR-23, REQ-022 OD-5) | REQ-022 | Spec |
| Users / Roles | grants with two-person approval (DR-11) | REQ-001, REQ-022 | Spec |
| Marketplace | ranking disclosure, sponsored placement (DR-20) | REQ-004, BR-018 | Spec |
| Fees | commission versions, two-person approval | REQ-022, BR-018 | Spec |
| Payments / Reconciliation | runs, exceptions | REQ-007, REQ-022 | Spec |
| Refund and payout approval | pending, approved, rejected; requester is not approver | REQ-007, REQ-022, matrix §8 | Spec |
| Disputes | open, evidence, approval, closed (policy open, DR-46) | REQ-018 | Spec |
| Moderation | open case, decided with reason | REQ-018, BR-014 | Spec |
| Support elevation | requested, approved, active, expired, revoked | REQ-022, T1-AC-117 | Req |
| Data-subject requests | received, verified, in progress, closed | REQ-021 | Req |
| Audit | filtered, empty | REQ-021 | Spec |
| Feature Flags | before and after recorded | REQ-022 | Spec |
| System Health | alerting, healthy | REQ-024 | Spec |

All screens must link to a role-specific navigation map and a Figma or prototype artifact before production UI implementation. No such artifact or design-token set exists yet (UX research is Phase 0 item 7, not started).
