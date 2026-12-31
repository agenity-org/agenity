-- 038_memory_readings.sqlite.sql — what the reader of a slow format found in a file (docs/adr/0044, 7).
--
-- To read a PDF of a hundred pages takes seconds, so whoever opens it gets what was found when it was learned. It has
-- passed the same guard as the passages, goes with its source, and can be deleted like all of the index.

CREATE TABLE memory_readings (
    source    INTEGER PRIMARY KEY REFERENCES memory_sources(id) ON DELETE CASCADE,
    reading   BLOB NOT NULL              -- internal/memory packs it
);
