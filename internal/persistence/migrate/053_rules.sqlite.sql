-- 053_rules.sqlite.sql — what persons have set otherwise than it is shipped (docs/adr/0075).
--
-- project is '' for the organization, and a project wins over it. What has no row is as shipped. set_at is in
-- milliseconds since 1970. Who changed what before that stands in the records.

CREATE TABLE rules (
    area         TEXT NOT NULL,
    project      TEXT NOT NULL,
    rule         TEXT NOT NULL,
    value        TEXT NOT NULL,
    was          TEXT NOT NULL,
    shipped      TEXT NOT NULL,
    set_by       TEXT NOT NULL,
    set_at       INTEGER NOT NULL,
    PRIMARY KEY (area, project, rule)
);
