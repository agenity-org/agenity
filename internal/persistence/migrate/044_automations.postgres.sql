-- 044_automations.postgres.sql — automations and their runs (docs/adr/0060).
-- Mirrors 044_automations.sqlite.sql.

CREATE TABLE automations (
    id       TEXT PRIMARY KEY,
    project  TEXT NOT NULL,
    body     TEXT NOT NULL
);

CREATE TABLE automation_runs (
    id          TEXT PRIMARY KEY,
    automation  TEXT NOT NULL REFERENCES automations (id) ON DELETE CASCADE,
    cause       TEXT NOT NULL,
    state       TEXT NOT NULL,
    at          TIMESTAMPTZ NOT NULL,
    body        TEXT NOT NULL,
    UNIQUE (automation, cause)
);

CREATE INDEX idx_automation_runs_newest ON automation_runs (automation, at);
CREATE INDEX idx_automation_runs_state ON automation_runs (state);
