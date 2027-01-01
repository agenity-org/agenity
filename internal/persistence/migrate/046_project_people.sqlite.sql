-- 046_project_people.sqlite.sql — who may do what in a project (docs/adr/0062).
--
-- One row is who has which set of permissions in which scope, since when and through whom. The scope is a
-- project, by its name as in teams; '' is no project's name and is left for the whole installation. kind says
-- how who is named: 'person' is an ID of internal/people ('' for the first one), 'mail' the address of somebody
-- who has not come yet. may is the name of the set: 'looks', 'orders' or 'owns'.
--
-- A project without a row belongs to the first person: so it is with all that were there before.

CREATE TABLE project_people (
    project  TEXT NOT NULL,
    kind     TEXT NOT NULL,
    who      TEXT NOT NULL,
    may      TEXT NOT NULL,
    let_in   TEXT NOT NULL,                -- the person who let them in, '-' for nobody
    since    TIMESTAMP NOT NULL,
    PRIMARY KEY (project, kind, who)
);

-- Each change of that table, written down with it. was and now_may are '' for nothing.

CREATE TABLE project_people_changes (
    id          TEXT PRIMARY KEY,
    project     TEXT NOT NULL,
    kind        TEXT NOT NULL,
    who         TEXT NOT NULL,
    was         TEXT NOT NULL,
    now_may     TEXT NOT NULL,
    changed_by  TEXT NOT NULL,
    why         TEXT NOT NULL,
    at          TIMESTAMP NOT NULL
);

CREATE INDEX idx_project_people_changes ON project_people_changes (project, at);

-- Whoever runs the installation can look into a project that they are not in. That is written down here for
-- its owner, and is over at a time.

CREATE TABLE project_looks (
    id       TEXT PRIMARY KEY,
    project  TEXT NOT NULL,
    person   TEXT NOT NULL,
    why      TEXT NOT NULL,
    at       TIMESTAMP NOT NULL,
    until    TIMESTAMP NOT NULL
);

CREATE INDEX idx_project_looks_until ON project_looks (until);
