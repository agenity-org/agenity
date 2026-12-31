-- 010_ledger.sqlite.sql — the log of what happened to the work of the projects (docs/adr/0032).
--
-- Rows are only added. What was wrong is put right by a new row. at is when something happened,
-- and learned is when this Agenity came to know it. who and data are JSON.

CREATE TABLE ledger (
    id       TEXT PRIMARY KEY,
    at       TIMESTAMP NOT NULL,
    learned  TIMESTAMP NOT NULL,
    project  TEXT NOT NULL,
    ticket   INTEGER NOT NULL DEFAULT 0,
    kind     TEXT NOT NULL,
    who      TEXT NOT NULL DEFAULT '{}',
    data     TEXT NOT NULL DEFAULT '{}',
    origin   TEXT NOT NULL
);

CREATE INDEX idx_ledger_project_learned ON ledger (project, learned);
