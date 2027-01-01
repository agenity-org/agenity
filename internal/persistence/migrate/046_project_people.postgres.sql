-- 046_project_people.postgres.sql — who may do what in a project (docs/adr/0062).
-- Mirrors 046_project_people.sqlite.sql, where it is explained.

CREATE TABLE project_people (
    project  TEXT NOT NULL,
    kind     TEXT NOT NULL,
    who      TEXT NOT NULL,
    may      TEXT NOT NULL,
    let_in   TEXT NOT NULL,
    since    TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (project, kind, who)
);

CREATE TABLE project_people_changes (
    id          TEXT PRIMARY KEY,
    project     TEXT NOT NULL,
    kind        TEXT NOT NULL,
    who         TEXT NOT NULL,
    was         TEXT NOT NULL,
    now_may     TEXT NOT NULL,
    changed_by  TEXT NOT NULL,
    why         TEXT NOT NULL,
    at          TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_project_people_changes ON project_people_changes (project, at);

CREATE TABLE project_looks (
    id       TEXT PRIMARY KEY,
    project  TEXT NOT NULL,
    person   TEXT NOT NULL,
    why      TEXT NOT NULL,
    at       TIMESTAMPTZ NOT NULL,
    until    TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_project_looks_until ON project_looks (until);
