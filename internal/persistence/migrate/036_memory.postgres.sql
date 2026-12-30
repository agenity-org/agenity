-- 036_memory.postgres.sql — the index of what a project knows (docs/adr/0036).
-- Mirrors 036_memory.sqlite.sql, where the columns are explained. Only the index of the words is its own.

CREATE TABLE memory_readers (
    id        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project   TEXT NOT NULL,
    who       TEXT NOT NULL,
    passages  BIGINT NOT NULL DEFAULT 0,
    size      BIGINT NOT NULL DEFAULT 0,
    UNIQUE (project, who)
);

CREATE TABLE memory_sources (
    id        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project   TEXT NOT NULL,
    address   TEXT NOT NULL,
    readers   BIGINT NOT NULL REFERENCES memory_readers(id),
    kind      TEXT NOT NULL,
    title     TEXT NOT NULL,
    link      TEXT NOT NULL DEFAULT '',
    version   TEXT NOT NULL DEFAULT '',
    sum       TEXT NOT NULL DEFAULT '',
    language  TEXT NOT NULL DEFAULT '',
    changed   TIMESTAMPTZ NOT NULL,
    learned   TIMESTAMPTZ NOT NULL,
    UNIQUE (project, address)
);
CREATE INDEX idx_memory_sources_readers ON memory_sources (readers, kind, changed);

CREATE TABLE memory_passages (
    id        BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source    BIGINT NOT NULL REFERENCES memory_sources(id) ON DELETE CASCADE,
    readers   BIGINT NOT NULL,
    nr        INTEGER NOT NULL,
    place     TEXT NOT NULL,
    head      TEXT NOT NULL,
    body      TEXT NOT NULL,
    terms     TEXT NOT NULL,
    size      INTEGER NOT NULL
);
CREATE INDEX idx_memory_passages_source ON memory_passages (source, nr);
-- The words come ready, so nothing of PostgreSQL's own takes them apart.
-- The cost says what it is to take the words of a text apart: without it PostgreSQL thinks that this is as cheap as
-- to compare two numbers, and reads all texts instead of the index. It is no SQL function, because of such a one
-- PostgreSQL takes the body and forgets the cost.
CREATE FUNCTION memory_terms(terms TEXT) RETURNS tsvector LANGUAGE plpgsql IMMUTABLE STRICT PARALLEL SAFE COST 200 AS $$
BEGIN
    RETURN array_to_tsvector(string_to_array(terms, ' '));
END $$;
CREATE INDEX idx_memory_index ON memory_passages USING GIN (memory_terms(terms));

CREATE TABLE memory_words (
    readers   BIGINT NOT NULL,
    word      TEXT NOT NULL,
    n         BIGINT NOT NULL,
    PRIMARY KEY (readers, word)
);

CREATE TABLE memory_relations (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source       BIGINT NOT NULL REFERENCES memory_sources(id) ON DELETE CASCADE,
    readers      BIGINT NOT NULL,
    kind         TEXT NOT NULL,
    place        TEXT NOT NULL,
    quote        TEXT NOT NULL,
    target       TEXT NOT NULL,
    target_place TEXT NOT NULL DEFAULT '',
    holds_from   TEXT NOT NULL DEFAULT '',
    holds_until  TEXT NOT NULL DEFAULT '',
    made_by      TEXT NOT NULL,
    state        TEXT NOT NULL
);
CREATE INDEX idx_memory_relations_source ON memory_relations (source, readers);
CREATE INDEX idx_memory_relations_target ON memory_relations (target, readers, kind);

CREATE TABLE memory_origins (
    project   TEXT NOT NULL,
    origin    TEXT NOT NULL,
    version   TEXT NOT NULL DEFAULT '',
    learned   TIMESTAMPTZ NOT NULL,
    said      TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (project, origin)
);
