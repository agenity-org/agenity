-- 007_desired_agents.postgres.sql — the agents that should be running (#769).
-- Mirrors 007_desired_agents.sqlite.sql with Postgres-native types.

CREATE TABLE desired_agents (
    agent_id        TEXT PRIMARY KEY,
    name            TEXT NOT NULL UNIQUE,
    spec_json       JSONB NOT NULL,
    conversation_id TEXT NOT NULL DEFAULT '',
    attempts        INTEGER NOT NULL DEFAULT 0,
    last_error      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL,
    updated_at      TIMESTAMPTZ NOT NULL
);
