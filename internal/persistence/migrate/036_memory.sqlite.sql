-- 036_memory.sqlite.sql — the index of what a project knows (docs/adr/0036).
--
-- All of it is made from the sources and can be deleted. readers is on every row: a set of those
-- who may see it. A relation is said by its source and points to an address, which need not be there.

CREATE TABLE memory_readers (
    id        INTEGER PRIMARY KEY,
    project   TEXT NOT NULL,
    who       TEXT NOT NULL,              -- '*' is everybody who may read the project, else IDs of persons
    passages  INTEGER NOT NULL DEFAULT 0, -- that this set can see, and
    size      INTEGER NOT NULL DEFAULT 0, -- their words
    UNIQUE (project, who)
);

CREATE TABLE memory_sources (
    id        INTEGER PRIMARY KEY,
    project   TEXT NOT NULL,
    address   TEXT NOT NULL,              -- without a version
    readers   INTEGER NOT NULL REFERENCES memory_readers(id),
    kind      TEXT NOT NULL,
    title     TEXT NOT NULL,
    link      TEXT NOT NULL DEFAULT '',   -- where a person can open it
    version   TEXT NOT NULL DEFAULT '',
    sum       TEXT NOT NULL DEFAULT '',   -- of what was read, so that the same is not read again
    language  TEXT NOT NULL DEFAULT '',
    changed   TIMESTAMP NOT NULL,         -- at its owner
    learned   TIMESTAMP NOT NULL,         -- when it was read
    UNIQUE (project, address)
);
CREATE INDEX idx_memory_sources_readers ON memory_sources (readers, kind, changed);

CREATE TABLE memory_passages (
    id        INTEGER PRIMARY KEY,
    source    INTEGER NOT NULL REFERENCES memory_sources(id) ON DELETE CASCADE,
    readers   INTEGER NOT NULL,
    nr        INTEGER NOT NULL,           -- counts up in its source
    place     TEXT NOT NULL,
    head      TEXT NOT NULL,              -- the headings above it
    body      TEXT NOT NULL,
    terms     TEXT NOT NULL,              -- its words as the search has them
    size      INTEGER NOT NULL            -- how many
);
CREATE INDEX idx_memory_passages_source ON memory_passages (source, nr);

CREATE VIRTUAL TABLE memory_index USING fts5(terms, content='memory_passages', content_rowid='id', detail='none', tokenize='unicode61 remove_diacritics 0');
INSERT INTO memory_index (memory_index, rank) VALUES ('secure-delete', 1);
CREATE TRIGGER memory_passages_come AFTER INSERT ON memory_passages BEGIN
    INSERT INTO memory_index (rowid, terms) VALUES (new.id, new.terms);
END;
CREATE TRIGGER memory_passages_go AFTER DELETE ON memory_passages BEGIN
    INSERT INTO memory_index (memory_index, rowid, terms) VALUES ('delete', old.id, old.terms);
END;

CREATE TABLE memory_words (               -- in how many passages of a set a word stands
    readers   INTEGER NOT NULL,
    word      TEXT NOT NULL,
    n         INTEGER NOT NULL,
    PRIMARY KEY (readers, word)
) WITHOUT ROWID;

CREATE TABLE memory_relations (
    id           INTEGER PRIMARY KEY,
    source       INTEGER NOT NULL REFERENCES memory_sources(id) ON DELETE CASCADE,
    readers      INTEGER NOT NULL,
    kind         TEXT NOT NULL,
    place        TEXT NOT NULL,           -- in the source, where the words stand
    quote        TEXT NOT NULL,
    target       TEXT NOT NULL,           -- an address without a version
    target_place TEXT NOT NULL DEFAULT '',
    holds_from   TEXT NOT NULL DEFAULT '',-- in the world, a day; '' when nobody says
    holds_until  TEXT NOT NULL DEFAULT '',
    made_by      TEXT NOT NULL,           -- the rule, the model or the person
    state        TEXT NOT NULL
);
CREATE INDEX idx_memory_relations_source ON memory_relations (source, readers);
CREATE INDEX idx_memory_relations_target ON memory_relations (target, readers, kind);

CREATE TABLE memory_origins (             -- where the sources of a project come from, and how far they were read
    project   TEXT NOT NULL,
    origin    TEXT NOT NULL,
    version   TEXT NOT NULL DEFAULT '',
    learned   TIMESTAMP NOT NULL,
    said      TEXT NOT NULL DEFAULT '',   -- why it could not be read, for a person
    PRIMARY KEY (project, origin)
);
