-- 040_memory_scans.postgres.sql — pages of files that are a picture (docs/adr/0044, 8).
-- Mirrors 040_memory_scans.sqlite.sql, where it is explained.

CREATE TABLE memory_scans (
    project   TEXT    NOT NULL,
    sum       TEXT    NOT NULL,
    page      INTEGER NOT NULL,
    reading   BYTEA,
    PRIMARY KEY (project, sum, page)
);
