# T1-REQ-017-NOTIFICATIONS

**Domain:** Notifications  
**Priority:** P0  
**Status:** Draft v2 — **[PROPOSED]** = drafting suggestion; **[OD-n]** = open decision (section 15)  
**Business rules:** BR-015, BR-004 (booking confirmation events); consent and retention (BR-017) wait for DR-21  
**Decisions:** ADR-007 (job queue/outbox), ADR-004 (SMS/OTP providers); channel providers (email, push, LINE) have no ADR yet **[OD-1]**

## 1. Purpose
Reliably tell users about committed domain events (booking, payment, venue, security) through their allowed channels, without ever repeating a business action or leaking sensitive data.

## 2. Actors
Player; venue staff and owners; organizers and officials (event notices, REQ-013); platform operations (templates, delivery monitoring); system (event consumer, delivery worker); external delivery providers.

## 3. Scope
**In:** event-to-notification mapping; templates with Thai default and English; channels (email, SMS, push, LINE, in-app); per-user preferences; durable queueing from the transactional outbox; retries, dead-letter handling; delivery status tracking; verification/OTP messages for REQ-001.  
**Out:** marketing campaigns (consent framework in REQ-021 is a prerequisite); free-form user messaging and chat (separate requirement); AI-generated messages (REQ-020).

## 4. Preconditions
Domain events are committed to the outbox in the same transaction as the state change (BR-015). Provider credentials are in the secret manager. A user has at least one verified channel; otherwise the notice is recorded as undeliverable. Verification and OTP messages (REQ-001) are the exception: they are sent to the identifier being verified.

## 5. Main flows
**Transactional:** domain transaction commits + outbox row → worker consumes → resolves recipient(s), locale, channel preference and template → creates `notification` with dedupe key → enqueues delivery attempts → provider call → status recorded → provider receipt updates status.  
**Retry:** temporary provider failure → exponential backoff with cap → after the configured limit, mark `failed` and move to dead-letter view with alert; the originating business action is never re-run.  
**Preferences:** users toggle non-essential categories per channel; mandatory transactional notices (booking confirmation, payment, security, schedule changes) cannot be disabled but follow the user's verified channels **[OD-3]**.  
**OTP:** high-priority path, short validity, no retry past expiry, no OTP in logs.

**[PROPOSED] initial event catalogue:** `booking.confirmed|cancelled|expired|conflict_detected`, `payment.succeeded|failed|refunded`, `venue.approved|rejected|suspended`, `staff.invited`, `auth.recovery`. Events required by other Draft v2 requirements and not yet in this catalogue: `tournament.amended|cancelled` (REQ-010), `entry.confirmed|waitlisted|promoted` (REQ-011), `draw.published|revised` (REQ-012), `schedule.published`, `match.rescheduled`, `delay.declared` (REQ-013), `result.published|corrected|disputed` (REQ-014), `open_match.request_decided` (REQ-009), `membership.past_due` (REQ-015), `lesson.cancelled` (REQ-016), `review.removed`, `dispute.decided` (REQ-018), `device.revoked` (REQ-023). Final catalogue and per-event recipients must be approved. **Name check (2026-12-02 review):** `payment.refunded`, `staff.invited` and `auth.recovery` are not emitted by REQ-007 (it emits `refund.completed`), REQ-002 (`staff.assigned`) or REQ-001; the owners must agree the names before approval.

## 6. Alternate and failure flows
- Duplicate event delivery: dedupe key (event ID + recipient + channel) yields at most one notification (T1-AC-104).
- Provider outage: attempts retry; other channels unaffected; status observable (T1-AC-054).
- Recipient opted out of a non-essential category: suppressed with a recorded reason, not silently dropped.
- Template missing for locale: fall back to Thai, log a warning.
- Template rendering error: delivery blocked, alert raised, never sends a partially rendered message.
- Invalid or unverified contact (other than the identifier an OTP or verification message is verifying): marked undeliverable; no repeated attempts.
- Notification for an event later rolled back: not possible, because only committed events are published.

## 7. Data entities
Existing: `notifications`, `notification_deliveries`, `outbox_events`, `inbox_events`.  
**[PROPOSED]** `notification_templates` (key, locale, channel, version, body), `notification_preferences` (user, category, channel, enabled), `notification_dead_letters` (or a status on deliveries). Delivery rows keep provider message ID, attempt count, last error class (no payloads), timestamps.

## 8. Permissions
Users manage only their own preferences. Operations roles manage templates (versioned, audited) and view delivery status without message bodies containing personal data. Venue staff see delivery outcome only for their tenant's bookings. Cross-tenant reads are denied.

## 9. Business rules
BR-015: critical notifications derive from committed events; retries never duplicate business actions; users manage non-essential preferences; no sensitive personal or payment data in content.

## 10. API and events
`GET/PUT /me/notification-preferences`, `GET /me/notifications`, `POST /me/notifications/{id}/read`, `GET /admin/notification-deliveries` (REQ-022), webhook receivers `POST /webhooks/{provider}` for delivery receipts (signature-verified; the path must be separated from the payment webhooks of REQ-007).  
Emits: `notification.sent`, `notification.failed`, `notification.undeliverable`.

## 11. Acceptance criteria
Existing (unchanged):

### T1-AC-053
Given a booking is confirmed, when the transaction commits, then a notification event is durably queued.

### T1-AC-054
Given a delivery provider fails temporarily, when retry occurs, then business action is not repeated and delivery status is observable.

### T1-AC-055
Given a notification is sent, when rendered, then it contains no payment credentials and only the personal fields allowed for that template under `DATA_CLASSIFICATION.md`.

New:

### T1-AC-104
Given the same domain event is delivered to the notification consumer more than once, when processed, then at most one notification per recipient and channel results.

### T1-AC-105
Given a user disabled a non-essential category, when such an event occurs, then no message is sent and the suppression is recorded; given a mandatory transactional event, then it is sent regardless of that preference.

### T1-AC-106
Given a notification exhausts its retry limit, when it is marked failed, then it appears in the dead-letter view, an alert condition is evaluated, and no business state changes.

### T1-AC-107
Given a user's locale is Thai or English, when a message is rendered, then the matching template is used, falling back to Thai if absent.

### T1-AC-108
Given a provider delivery receipt arrives, when it is processed, then its signature is verified, it is idempotent, and the delivery status updates; an unverified receipt is rejected.

### T1-AC-109
Given an OTP or verification message is queued, when its validity period has passed, then it is not sent or retried, and its content never appears in logs.

### T1-AC-267
Given a domain transaction rolls back, when the outbox is read, then no outbox row and no notification exists for it. **[PROPOSED]** *Added in the 2026-12-02 review.*

### T1-AC-268
Given a notification is created, when recipients are resolved, then they are derived server-side from the resource and its tenant or event, never from the event payload, and no notice is delivered to a user of another tenant. **[PROPOSED]**

### T1-AC-269
Given a template fails to render, when a notification is prepared, then nothing is sent, an alert is raised and no partially rendered message leaves the system. **[PROPOSED]**

### T1-AC-270
Given a user changes notification preferences, when the request is processed, then only their own preferences change and an attempt to disable a mandatory category is rejected. **[PROPOSED]**

### T1-AC-271
Given one channel's provider is down, when notifications are sent, then deliveries on other channels are not delayed or failed by it. **[PROPOSED]**

### T1-AC-272
Given a template is changed, when it commits, then a new version is created, actor and time are audited, and earlier versions remain for past deliveries. **[PROPOSED]**

### T1-AC-273
Given notifications are sent or fail, when logs and delivery rows are inspected, then they contain no message bodies, recipient addresses, OTPs or tokens, only identifiers, status and error class. **[PROPOSED]**

## 12. Test cases
Outbox-to-delivery integration with duplicate events; crash between commit and publish; provider timeout/5xx/4xx handling; backoff and dead-letter; preference matrix (mandatory vs optional); template missing/rendering failure; receipt replay and spoofing; PII scan of rendered samples and logs; per-tenant visibility checks; load of burst notifications after a mass cancellation.

## 13. Telemetry
Queue lag, send success/failure rate per channel and provider, retry counts, dead-letter depth, time from commit to first delivery attempt, suppression counts, receipt lag.

## 14. Dependencies
ADR-007, ADR-004, REQ-001, REQ-005, REQ-007, REQ-013, REQ-021 (consent), REQ-022; provider contracts and costs.

## 15. Open decisions
- OD-1 Providers and ADR for email, push, LINE (and SMS under ADR-004); costs and sender registration.
- OD-2 Retry limits, backoff and dead-letter retention.
- OD-3 Which categories are mandatory vs optional under PDPA and consumer rules (legal review).
- OD-4 Quiet hours and rate limits per user.
- OD-5 Whether an in-app inbox is launch scope.
- OD-6 Notification retention period.
