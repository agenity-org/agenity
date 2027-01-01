-- 054_access.postgres.sql — roles, groups, and what is given to whom for what until when (docs/adr/0076).
-- Mirrors 054_access.sqlite.sql, where it is explained.

CREATE TABLE access_roles (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL,
    can      TEXT NOT NULL,
    made_by  TEXT NOT NULL,
    since    TIMESTAMPTZ NOT NULL
);

CREATE TABLE access_groups (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL,
    source   TEXT NOT NULL,
    made_by  TEXT NOT NULL,
    since    TIMESTAMPTZ NOT NULL,
    UNIQUE (source, name)
);

CREATE TABLE access_members (
    group_id  TEXT NOT NULL,
    person    TEXT NOT NULL,
    added_by  TEXT NOT NULL,
    since     TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (group_id, person)
);

CREATE TABLE access_grants (
    id        TEXT PRIMARY KEY,
    kind      TEXT NOT NULL,
    who       TEXT NOT NULL,
    role      TEXT NOT NULL,
    scope     TEXT NOT NULL,
    what      TEXT NOT NULL,
    until     TIMESTAMPTZ,
    given_by  TEXT NOT NULL,
    since     TIMESTAMPTZ NOT NULL
);

CREATE TABLE access_sign_ins (
    person  TEXT PRIMARY KEY,
    made    TIMESTAMPTZ NOT NULL
);
