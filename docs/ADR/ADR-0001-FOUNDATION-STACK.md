# ADR-0001: TENNIS ONE Foundation Stack and Architecture

- **Status:** Accepted as project foundation; provider/runtime sub-decisions remain open.
- **Decision:** React + TypeScript for web; Go + Fiber for backend; PostgreSQL as system of record; Redis for cache/coordination; OpenAPI contracts; modular monolith initially.
- **Reasoning:** Strong typed web ecosystem, efficient Go API, relational consistency for bookings/payments/tournament data, lower initial operational complexity than premature microservices.
- **Consequences:** Strict module boundaries and database constraints are required. Native mobile framework, hosting region, payment provider, identity provider, maps and job queue need separate ADRs.
- **Review trigger:** Measured scaling bottlenecks, organizational split, compliance isolation or availability requirements justify reconsideration.
