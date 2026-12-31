-- 044_automations.sqlite.sql — automations and their runs (docs/adr/0060).
--
-- body is JSON, and internal/automations owns what stands in it. One automation takes each cause
-- once: that is what keeps a run from beginning twice, whenever Agenity ends.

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
    at          TIMESTAMP NOT NULL,
    body        TEXT NOT NULL,
    UNIQUE (automation, cause)
);

CREATE INDEX idx_automation_runs_newest ON automation_runs (automation, at);
CREATE INDEX idx_automation_runs_state ON automation_runs (state);
