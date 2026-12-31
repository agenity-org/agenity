-- 052_memory_states.sqlite.sql — whether the index of what a project knows is another one than before (docs/adr/0061).
--
-- Counts up each time that a source of the project is put or removed, in the same step. Whoever keeps something of the index in
-- memory sees by it that it is to be read again.

CREATE TABLE memory_states (
    project     TEXT    PRIMARY KEY,
    nr          INTEGER NOT NULL
);
