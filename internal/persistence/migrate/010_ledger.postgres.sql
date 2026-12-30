-- 010_ledger.postgres.sql — the log of what happened to the work of the projects.
-- Mirrors 010_ledger.sqlite.sql.

CREATE TABLE ledger (
    id       TEXT PRIMARY KEY,
    at       TIMESTAMPTZ NOT NULL,
    learned  TIMESTAMPTZ NOT NULL,
    project  TEXT NOT NULL,
    ticket   INTEGER NOT NULL DEFAULT 0,
    kind     TEXT NOT NULL,
    who      JSONB NOT NULL DEFAULT '{}'::jsonb,
    data     JSONB NOT NULL DEFAULT '{}'::jsonb,
    origin   TEXT NOT NULL
);

CREATE INDEX idx_ledger_project_learned ON ledger (project, learned);
