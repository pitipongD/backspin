# Security, Privacy and Compliance Baseline

## Security controls
- TLS for all external traffic; secure headers and WAF/rate limiting.
- MFA mandatory for all platform roles, organization owners and venue managers (DR-11, decided 2026-11-30); other roles per later risk review. Secure session rotation/revocation.
- Password hashing with a modern adaptive algorithm; never reversible encryption for passwords.
- RBAC plus resource-level authorization and tenant isolation.
- Validate input server-side; parameterized SQL; output encoding.
- CSRF protection where cookie-based sessions are used; strict CORS.
- Secrets manager; rotation and least privilege.
- Encrypt backups and sensitive data; key management and access audit.
- Signed upload/download URLs, file type/size validation and malware scanning.
- Webhook signature verification, timestamp/replay controls and idempotency.
- Security event alerting and incident response plan.

## Privacy
- Inventory personal data and processing purposes.
- Collect minimum data needed for each journey.
- Provide clear privacy notice and consent where required.
- Define lawful basis, retention schedule, processor agreements and cross-border transfer review with counsel.
- Support access/correction/deletion requests while respecting lawful retention and financial/audit obligations.
- Restrict access to junior/minor data; implement guardian and safeguarding controls before enabling junior features.
- Avoid sensitive personal data in logs, analytics and AI prompts.

## Thailand-specific legal work
Obtain qualified Thai legal/privacy review for PDPA roles, notices, consent, data subject rights, breach notification, processor contracts, cross-border transfers and retention. Confirm consumer protection, e-commerce, tax invoice, payment services and tournament/prize rules as applicable. This document is an engineering baseline, not legal advice or certification.

## Related security documents
`AUTHORIZATION_MATRIX.md` (roles and permissions), `THREAT_MODEL.md` (threats and controls), `DATA_CLASSIFICATION.md` (data classes and handling), `docs/QA/TEST_STRATEGY.md` (security testing).

## Open governance items (need a named person or decision; none drafted here)
- Security owner who approves threat ratings and accepts residual risk.
- Target OWASP ASVS level and penetration-test cadence.
- Incident response plan (roles, severity, communication) and breach-notification process, the latter with qualified Thai counsel. `docs/OPERATIONS/INCIDENTS/` currently holds only the record format.
- Vulnerability and dependency patching policy (timeframes by severity).

## Threat model priorities
- Cross-tenant data exposure.
- Booking race and inventory manipulation.
- Payment webhook spoofing/replay.
- Refund/payout fraud and insider abuse.
- Account takeover and OTP abuse.
- Tournament result manipulation.
- Draw tampering and eligibility fraud.
- Location/profile harassment and minor safety.
- File upload malware and exposed private documents.
- Prompt injection/AI tool misuse and excessive agent permissions.

## AI-specific security
- Treat user text, uploaded documents, venue descriptions and external content as untrusted.
- Tool calls use authenticated user context and server-side authorization.
- Never pass secrets to model context.
- Allowlist tools and validate typed arguments.
- Require approval for consequential operations.
- Log tool name, actor, target, approval and outcome without logging sensitive payloads.
