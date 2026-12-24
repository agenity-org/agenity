-- 008_teams.postgres.sql — the teams (#769).
-- Mirrors 008_teams.sqlite.sql with Postgres-native types.

CREATE TABLE teams (
    name       TEXT PRIMARY KEY,
    topology   TEXT NOT NULL,
    canon_path TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);
