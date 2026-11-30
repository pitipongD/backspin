# OpenAPI contract workspace

Place versioned OpenAPI documents here, initially:
- `openapi-v1.yaml` — public and authenticated platform API.
- `webhooks-v1.yaml` — inbound provider webhook contracts (document provider-specific signature requirements separately).
- `admin-v1.yaml` — restricted platform administration endpoints if separated.

Contract changes require API review, compatibility assessment, generated-client update, contract tests and changelog entry. Do not hand-maintain divergent frontend API types where generation is practical.
