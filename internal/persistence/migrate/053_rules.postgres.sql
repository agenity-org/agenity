-- 053_rules.postgres.sql — what persons have set otherwise than it is shipped (docs/adr/0075).
-- Mirrors 053_rules.sqlite.sql.

CREATE TABLE rules (
    area         TEXT NOT NULL,
    project      TEXT NOT NULL,
    rule         TEXT NOT NULL,
    value        TEXT NOT NULL,
    was          TEXT NOT NULL,
    shipped      TEXT NOT NULL,
    set_by       TEXT NOT NULL,
    set_at       BIGINT NOT NULL,
    PRIMARY KEY (area, project, rule)
);
