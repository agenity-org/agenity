-- 060_memory_left.sqlite.sql — the projects that an other store is not used for (docs/adr/0100).
-- Mirrors 060_memory_left.postgres.sql.

CREATE TABLE memory_left (
    home        TEXT NOT NULL, -- as in memory_homes
    project     TEXT NOT NULL,
    PRIMARY KEY (home, project)
);
