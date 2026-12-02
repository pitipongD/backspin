# Scripts

Developer and CI helper scripts (bootstrap, lint, migration checks). Add scripts only for approved workflows; pin tool versions per ADR-015. Scripts must never contain secrets or production data.


## Scripts
- `db.sh up|down|migrate|roles|test|psql`: local PostgreSQL and Redis in Docker, migrations and SQL tests.
- `check.sh`: frontend typecheck, build and audit, then database migrate and RLS tests. Does not yet run Go checks, lint, unit tests or security scans.
- `secret-scan.sh [tree|staged|history]`: gitleaks secret scan (needs `tools/gitleaks`, see ADR-015). `.githooks/pre-commit` runs the `staged` mode; enable it with `git config core.hooksPath .githooks`; `history` is for after commits exist.
- `check-traceability [--strict]`: checks that AC IDs (`### T1-AC-nnn` headings) are unique and defined, that `@T1-AC-nnn` test tags reference known ACs, and that Approved requirements have a tagged test for every AC. Reports untagged ACs for Draft requirements without failing; `--strict` fails on them too. Bash only, no dependencies. Runs as a step of `check.sh`; no test carries an AC tag yet.
