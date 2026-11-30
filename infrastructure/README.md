# Infrastructure workspace

Expected assets:
- `docker/` local development containers (`docker-compose.yml`: PostgreSQL 18 and Redis 8 pinned by digest; start with `scripts/db.sh up`).
- `ci/` pipeline definitions for the CI platform chosen in ADR-015 (not yet decided).
- `deployment/` environment manifests and release scripts.
- `monitoring/` dashboards, alert rules and OpenTelemetry configuration.
- `security/` scanning and policy configuration.

Do not commit secrets, production dumps or real personal data. Keep local `.env` out of version control; provide `.env.example` with placeholders only.
