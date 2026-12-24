-- 007_desired_agents.sqlite.sql — the agents that should be running (#769).
--
-- sessions holds what lives now. A row here is an agent that somebody started and
-- nobody stopped; it is written when a person or an agent starts, changes or stops
-- one, and never because the daemon ends. So the next daemon knows what to start.
-- No token is ever written here: see internal/runtime/desired.go.

CREATE TABLE desired_agents (
    agent_id        TEXT PRIMARY KEY,           -- the UUID in agents; it stays when the session changes
    name            TEXT NOT NULL UNIQUE,
    spec_json       TEXT NOT NULL,              -- how it is started
    conversation_id TEXT NOT NULL DEFAULT '',   -- what it goes on with; '' = none is known
    attempts        INTEGER NOT NULL DEFAULT 0, -- starts since it last ran for a while; written before each start
    last_error      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMP NOT NULL,
    updated_at      TIMESTAMP NOT NULL
);
