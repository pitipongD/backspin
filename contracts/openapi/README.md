# OpenAPI contract workspace

Place versioned OpenAPI documents here, initially:
- `openapi-v1.yaml` — public and authenticated platform API.
- `webhooks-v1.yaml` — inbound provider webhook contracts (document provider-specific signature requirements separately).
- `admin-v1.yaml` — restricted platform administration endpoints if separated.

Contract changes require API review, compatibility assessment, generated-client update, contract tests and changelog entry. Do not hand-maintain divergent frontend API types where generation is practical.

**Current state (2026-12-20):** the first draft is `openapi-v1.json`, not YAML, because the Go tests that guard it use only the standard library and parsing YAML would need a new dependency, which needs approval. It is a proposal (see `docs/OPERATIONS/PHASE_1_SLICE_8_HANDOFF.md`); only `/healthz` and `/readyz` are implemented. Converting to YAML and adding a generated client are open decisions.

**Added 2026-12-22 (slice 10):** `GET /courts/{id}/availability?date=YYYY-MM-DD` (`getCourtAvailability`, not implemented), the daily grid of slots with prices; see `docs/OPERATIONS/PHASE_1_SLICE_10_HANDOFF.md`.

**Added 2026-12-24 (slice 12):** `GET /venues/{id}/reports/daily?date=YYYY-MM-DD` (`getVenueDailyReport`, not implemented), the daily report of money (by ledger posting day) and bookings (by play day) with what is open now; see `docs/OPERATIONS/PHASE_1_SLICE_12_HANDOFF.md`.
