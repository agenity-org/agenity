-- 038_memory_readings.postgres.sql — what the reader of a slow format found in a file (docs/adr/0044, 7).
-- Mirrors 038_memory_readings.sqlite.sql, where it is explained.

CREATE TABLE memory_readings (
    source    BIGINT PRIMARY KEY REFERENCES memory_sources(id) ON DELETE CASCADE,
    reading   BYTEA NOT NULL
);
