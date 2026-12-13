-- 0018: identity core (DR-04 answers of 2026-12-24: authentication built into the monolith, email and phone both,
-- opaque session credential plus rotating refresh credential). Platform scope: these tables belong to a person, not
-- to a tenant, so they have no organization_id and no row-level security (a sign-in lookup has no tenant or user
-- context to filter by). Access is limited instead by privileges: the API role gets only the columns it must change,
-- the worker role gets nothing. Every secret is stored as a hash (REQ-001, DATA_CLASSIFICATION C2/C3). Residual
-- risk, recorded in the slice 14 handoff: other code running as backspin_app could read the hash columns.

CREATE TABLE users (
  id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email_normalized    text UNIQUE CHECK (email_normalized IS NULL OR (email_normalized = lower(btrim(email_normalized)) AND email_normalized ~ '^[^@\s]+@[^@\s]+\.[^@\s]+$')),
  phone_e164          text UNIQUE CHECK (phone_e164 IS NULL OR phone_e164 ~ '^\+[0-9]{8,15}$'),
  email_verified_at   timestamptz,
  phone_verified_at   timestamptz,
  password_hash       text        NOT NULL CHECK (password_hash LIKE 'pbkdf2-sha256$%'),
  status              text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  -- at least one identifier, and every identifier that is present at registration time is verified, so a user
  -- never exists without a verified way to reach them
  CONSTRAINT users_has_verified_identifier CHECK (
    (email_normalized IS NOT NULL AND email_verified_at IS NOT NULL)
    OR (phone_e164 IS NOT NULL AND phone_verified_at IS NOT NULL))
);

CREATE TABLE verification_challenges (
  id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  kind                  text        NOT NULL CHECK (kind IN ('email', 'phone')),
  identifier_normalized text        NOT NULL,
  purpose               text        NOT NULL CHECK (purpose IN ('register')),
  code_hash             bytea       NOT NULL,
  password_hash         text        NOT NULL,
  attempts              integer     NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  expires_at            timestamptz NOT NULL,
  consumed_at           timestamptz,
  created_at            timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX verification_challenges_identifier_idx ON verification_challenges (kind, identifier_normalized);

CREATE TABLE sessions (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id            uuid        NOT NULL REFERENCES users (id),
  access_hash        bytea       NOT NULL UNIQUE,
  access_expires_at  timestamptz NOT NULL,
  device_meta        text        NOT NULL DEFAULT '' CHECK (length(device_meta) <= 200),
  created_at         timestamptz NOT NULL DEFAULT now(),
  revoked_at         timestamptz
);
CREATE INDEX sessions_user_idx ON sessions (user_id);

CREATE TABLE refresh_tokens (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  session_id  uuid        NOT NULL REFERENCES sessions (id),
  token_hash  bytea       NOT NULL UNIQUE,
  expires_at  timestamptz NOT NULL,
  used_at     timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_session_idx ON refresh_tokens (session_id);

-- Failed sign-ins and failed code checks, counted in the database so a throttle never depends on Redis and
-- survives a restart (REQ-024 AC-288). key_hash is a hash of the identifier or of the caller's source label.
CREATE TABLE auth_failures (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  scope       text        NOT NULL CHECK (scope IN ('identifier', 'source')),
  key_hash    bytea       NOT NULL,
  occurred_at timestamptz NOT NULL
);
CREATE INDEX auth_failures_lookup_idx ON auth_failures (scope, key_hash, occurred_at);

-- Security events have no organization. detail never holds a secret or a raw identifier.
CREATE TABLE security_events (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  kind        text        NOT NULL CHECK (length(kind) BETWEEN 1 AND 60),
  user_id     uuid,
  session_id  uuid,
  source      text        NOT NULL DEFAULT '' CHECK (length(source) <= 200),
  detail      jsonb       NOT NULL DEFAULT '{}',
  occurred_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX security_events_kind_idx ON security_events (kind, occurred_at);

GRANT SELECT, INSERT ON users TO backspin_app;
GRANT UPDATE (password_hash, updated_at) ON users TO backspin_app;
GRANT SELECT, INSERT, DELETE ON verification_challenges TO backspin_app;
GRANT UPDATE (attempts, consumed_at) ON verification_challenges TO backspin_app;
GRANT SELECT, INSERT ON sessions TO backspin_app;
GRANT UPDATE (access_hash, access_expires_at, revoked_at) ON sessions TO backspin_app;
GRANT SELECT, INSERT ON refresh_tokens TO backspin_app;
GRANT UPDATE (used_at) ON refresh_tokens TO backspin_app;
GRANT SELECT, INSERT, DELETE ON auth_failures TO backspin_app;
GRANT SELECT, INSERT ON security_events TO backspin_app;
