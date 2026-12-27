-- Runs on every start, so everything here is safe to run again.

CREATE TABLE IF NOT EXISTS users (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    -- Raised when the password changes, which ends the sessions before it.
    session       INT NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Something watched: a URL, a port, or a job that reports in by itself.
CREATE TABLE IF NOT EXISTS monitors (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('http', 'tcp', 'heartbeat')),
    -- A URL for http, host:port for tcp, empty for a heartbeat.
    target     TEXT NOT NULL DEFAULT '',
    -- How often it is checked; for a heartbeat, the longest wait for a signal.
    interval_s INT NOT NULL CHECK (interval_s BETWEEN 20 AND 604800),
    timeout_s  INT NOT NULL DEFAULT 10 CHECK (timeout_s BETWEEN 1 AND 30),
    -- The status an http check wants; any 2xx or 3xx when empty.
    expect     INT CHECK (expect BETWEEN 100 AND 599),
    keyword    TEXT NOT NULL DEFAULT '',
    -- Failures in a row before it counts as down.
    failures   INT NOT NULL DEFAULT 2 CHECK (failures BETWEEN 1 AND 10),
    -- The secret part of a heartbeat's address.
    token      TEXT UNIQUE,
    paused     BOOLEAN NOT NULL DEFAULT false,
    public     BOOLEAN NOT NULL DEFAULT false,

    state      TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'up', 'down')),
    state_since TIMESTAMPTZ NOT NULL DEFAULT now(),
    fail_count INT NOT NULL DEFAULT 0,
    fail_since TIMESTAMPTZ,
    -- When the worker last took it, and what the last result was.
    claimed_at TIMESTAMPTZ,
    checked_at TIMESTAMPTZ,
    last_ms    INT,
    message    TEXT NOT NULL DEFAULT '',
    last_beat  TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS monitors_user ON monitors (user_id);

CREATE TABLE IF NOT EXISTS checks (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    monitor_id BIGINT NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    ok         BOOLEAN NOT NULL,
    ms         INT,
    message    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS checks_monitor ON checks (monitor_id, at DESC);

-- A time it was down, from the first failed check to the first good one.
CREATE TABLE IF NOT EXISTS incidents (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    monitor_id BIGINT NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    started    TIMESTAMPTZ NOT NULL,
    ended      TIMESTAMPTZ,
    reason     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS incidents_monitor ON incidents (monitor_id, started DESC);
