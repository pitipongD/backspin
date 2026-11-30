# UX/UI Specification

## 1. Experience strategy
One product ecosystem, role-specific workspaces, consistent design language. Player journeys prioritize speed and confidence; operational portals prioritize visibility, control and traceability.

## 2. User surfaces and navigation
### Player
Home/Explore; Search & Map; Venue Detail; Court Availability; Booking Checkout; My Bookings; Open Matches; Player Search; Tournaments; Event Detail; Registration; Draw/Standings; Live Score; Profile; Notifications; Help.

### Venue owner
Overview; Booking Calendar; Venues & Courts; Hours & Blackouts; Pricing; Bookings; Customers/Members; Staff; Services/Coaches; Events; Payments/Settlements; Promotions; Reports; Settings.

### Organizer
Event Overview; Event Setup; Rule Profile; Categories; Entries; Eligibility Review; Seeding; Draw; Schedule; Court Allocation; Officials; Live Operations; Results; Disputes; Finance; Communications.

### Staff/official
Today's Operations; Check-in; Match Queue; Court Assignment; Score Entry; Incident Report; Escalation.

### Platform admin
Platform KPIs; Organizations; Venue Review; Organizer Review; Users/Roles; Marketplace; Fees; Payments/Reconciliation; Refund Approval; Disputes; Moderation; Audit; Feature Flags; System Health.

## 3. Critical flows
### Booking
Search → filters → venue details → court/date/time → availability refresh → price/policy quote → hold → payment → server-verified confirmation → receipt/QR → check-in.
Show hold expiry countdown, timezone, cancellation summary, full fee breakdown and recovery state if network drops. The countdown is computed from the server's `expires_at` and server time, never from the device clock alone; the server decides whether a hold is still valid (BR-004).

Receipt and QR: no requirement exists yet for receipts or tax invoices (TRACEABILITY_MATRIX G-18, DR-14) or for a QR code at check-in. Under the authorization matrix check-in is performed by venue staff, so the check-in method (QR scanned by staff, or manual lookup) must be decided before it is designed.

### Tournament
Discover → event details → eligibility/category → partner selection if doubles → registration → payment → confirmation → schedule/draw → notifications → check-in → score/result.
Show event timezone, format, scoring, entry deadline, capacity, waitlist rules and organizer contact.

### Owner onboarding
Account → organization details → verification → venue details → court setup → hours → pricing → cancellation policy → preview → submit review → approval → publish.

## 4. Design system
- Use semantic tokens: color, typography, spacing, radius, elevation, motion, breakpoints.
- Define light/dark only if product research validates (DR-49, open); default launch theme must prioritize readability outdoors.
- Suggested visual direction: clean sport-tech, high contrast, calm neutral surfaces, tennis-court green as accent, not excessive decoration.
- Typography must support Thai and Latin consistently.
- Use consistent status colors with text/icon labels; never rely on color alone.
- Components: buttons, inputs, selects, date/time picker, court cards, calendar grid, price breakdown, booking status, player card, tournament bracket, score entry, tables, dialogs, toasts, empty/error/loading states.
- WCAG 2.2 AA target: keyboard access, visible focus, labels, contrast, screen-reader semantics, touch target sizing.

## 5. Responsive behavior
- Player: mobile-first; key booking action reachable with one hand; no horizontal scrolling in core flows.
- Owner/organizer: desktop data-dense layouts with tablet-friendly operation; mobile support for urgent actions. The list of "urgent actions" is not defined and must be agreed (candidates to confirm, not decided: resolving a maintenance conflict, check-in, no-show marking); staff tool placement is DR-42.
- Brackets and calendars: provide accessible list/table alternative to complex visual layouts.
- Score entry: large controls, confirmation for irreversible transitions, offline/connection status and sync reconciliation.

## 6. Content and localization
- Thai default; English-ready resource keys, not hard-coded strings.
- Venue local time is shown with timezone context when user/event differs.
- Display THB with consistent formatting; backend remains integer minor units.
- Date formats and Buddhist Era display are a product decision (DR-48, open); persist Gregorian/UTC and avoid ambiguity in API.
- Thai address and phone formats: Master Specification §4 requires localization-aware address, phone, tax and receipt fields; the field layouts are not designed yet (DR-50, open).
- Explain cancellation/refund policy in plain Thai before payment.
- Avoid legal or official ranking claims unless verified.

## 7. Screen acceptance
- Each screen has loading, empty, error, success and permission-denied states. `SCREEN_INVENTORY.md` lists only the domain states specific to each screen; these five apply to all of them.
- Forms validate inline and preserve safe user input after recoverable failures.
- Destructive/financial actions show impact and require confirmation.
- Booking and payment status always reflect server truth.
- Critical tasks are keyboard accessible and tested at agreed viewport sizes.
- Prototype must be reviewed by representatives of player, venue and organizer roles before implementation sign-off.

## 8. Gaps and proposed acceptance criteria (not yet assigned T1-AC IDs)
Existing coverage: only mobile journeys have an accessibility criterion (T1-AC-189); localization and the five-state rule have none (TRACEABILITY_MATRIX G-14, G-16). Proposals for the requirements review, to be added to a requirement (for example REQ-023 or a new UX requirement) with IDs from T1-AC-221:
- Given a core web journey (search, booking, payment status, registration), when assessed against WCAG 2.2 AA with keyboard and screen reader, then no blocking defect remains.
- Given a bracket or calendar view, when a keyboard or screen-reader user opens it, then an equivalent list or table view is available.
- Given any user-visible string, when the locale is `th-TH` or `en`, then it comes from a resource key and no hard-coded text is shown.
- Given any screen, when its data is loading, empty, failed, successful or not permitted, then the matching state is shown.
- Given a hold countdown is shown, when the device clock differs from the server, then the displayed time follows the server `expires_at`.

Open items: no UX research, prototype or design-token set exists (Phase 0 item 7); copy for cancellation and refund policy in plain Thai needs an owner and legal review; the decisions DR-48 to DR-50 in `docs/OPERATIONS/DECISION_REGISTER.md`.
