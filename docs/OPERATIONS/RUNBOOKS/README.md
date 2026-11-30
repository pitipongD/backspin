# Runbooks

One file per operational procedure: `<area>-<short-title>.md`, for example `payments-webhook-backlog.md` or `database-restore.md`. Copy `TEMPLATE.md`. Link the runbook from the alert, release gate or feature it supports (`docs/QA/TEST_STRATEGY.md`, `PRODUCTION_READINESS.md`).

A runbook is only trusted after someone has followed it in staging. Record the date and result of each rehearsal in the file. Never put secrets or personal data in a runbook.
