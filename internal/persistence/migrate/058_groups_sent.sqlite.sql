-- 058_groups_sent.sqlite.sql — a group that a connected sign-in service has named or sent (docs/adr/0084).
-- issuer is the service that has named the group, '' for one that is kept here or comes from a gate in front. Two services can have a
-- group with the same name, and they are two groups. sent_as is the ID that the service has for one that it has sent by itself, '' for
-- one that is kept here or comes with each sign-in alone.
-- SQLite changes no UNIQUE of a table, so the table is made anew with all that is in it.
-- Mirrors 058_groups_sent.postgres.sql.

CREATE TABLE access_groups_058 (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL,
    source   TEXT NOT NULL,
    made_by  TEXT NOT NULL,
    since    TIMESTAMP NOT NULL,
    issuer   TEXT NOT NULL DEFAULT '',
    sent_as  TEXT NOT NULL DEFAULT '',
    UNIQUE (source, issuer, name)
);

INSERT INTO access_groups_058 (id, name, source, made_by, since) SELECT id, name, source, made_by, since FROM access_groups;

DROP TABLE access_groups;

ALTER TABLE access_groups_058 RENAME TO access_groups;
