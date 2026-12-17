-- Slice 38: expiry of stored replay answers. A scheduled worker job deletes idempotent_responses rows older than the
-- window (24 hours, provisional, a constant of the job). The worker gets exactly what that needs and no more: it may
-- read the id and creation time and delete rows; it cannot read a body, insert, or update. Notifications are not
-- touched: their retention waits for the approved schedule (DR-21). Forward-only; earlier migrations are not edited.

CREATE INDEX idempotent_responses_created_idx ON idempotent_responses (created_at);

CREATE POLICY idempotent_responses_worker_select ON idempotent_responses FOR SELECT TO backspin_worker USING (true);
CREATE POLICY idempotent_responses_worker_delete ON idempotent_responses FOR DELETE TO backspin_worker USING (true);
GRANT SELECT (id, created_at), DELETE ON idempotent_responses TO backspin_worker;

-- The job row (jobs are created by migrations, never by a runtime role; see 0016).
INSERT INTO scheduled_jobs (name, interval_seconds, next_run_at) VALUES ('idempotency.expire', 3600, now());
