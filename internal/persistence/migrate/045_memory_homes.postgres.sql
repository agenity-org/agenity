-- 045_memory_homes.postgres.sql — other stores that are filled from the index of what a project knows (docs/adr/0061).
-- Mirrors 045_memory_homes.sqlite.sql, where it is explained.

CREATE TABLE memory_homes (
    home        TEXT   PRIMARY KEY,
    made        TEXT   NOT NULL,
    name        TEXT   NOT NULL,
    taken       BIGINT NOT NULL DEFAULT 0,
    held_by     TEXT   NOT NULL DEFAULT '',
    held_until  BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE memory_outbox (
    nr          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    home        TEXT   NOT NULL,
    project     TEXT   NOT NULL,
    address     TEXT   NOT NULL,
    UNIQUE (home, project, address)
);
CREATE INDEX idx_memory_outbox_home ON memory_outbox (home, nr);

ALTER TABLE memory_relations ADD COLUMN page BIGINT NOT NULL DEFAULT 0;
