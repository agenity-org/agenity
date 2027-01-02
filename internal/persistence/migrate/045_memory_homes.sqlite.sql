-- 045_memory_homes.sqlite.sql — other stores that are filled from the index of what a project knows (docs/adr/0061).
--
-- One for relations and one for the meaning of texts. Both are copies: they can be deleted, and are filled again from here.
-- Without such a store both tables are empty, and nothing is written into them.

CREATE TABLE memory_homes (
    home        TEXT    PRIMARY KEY,        -- which store: relations, meaning
    made        TEXT    NOT NULL,           -- how it is filled; when that is another one than now, it is filled anew
    name        TEXT    NOT NULL,           -- under which it keeps this index; another one each time that it is filled anew
    taken       INTEGER NOT NULL DEFAULT 0, -- the newest change that it has said it has
    held_by     TEXT    NOT NULL DEFAULT '', -- the Agenity that fills it, so that two do not do it at once
    held_until  INTEGER NOT NULL DEFAULT 0  -- milliseconds since 1970
);

-- A source that a store does not have yet as it is now, or that is gone. It stands here from the same step in which the source
-- changed, and goes when the store has it. What it says now is read from the index then, so the order does not matter, a
-- second time does no harm, and no text stands here.
CREATE TABLE memory_outbox (
    nr          INTEGER PRIMARY KEY AUTOINCREMENT, -- none comes twice
    home        TEXT    NOT NULL,
    project     TEXT    NOT NULL,
    address     TEXT    NOT NULL,
    UNIQUE (home, project, address)
);
CREATE INDEX idx_memory_outbox_home ON memory_outbox (home, nr);

-- The page on which the sentence of a relation stands, 0 when its source has no pages.
ALTER TABLE memory_relations ADD COLUMN page INTEGER NOT NULL DEFAULT 0;
