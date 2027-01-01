-- 041_document_sources.postgres.sql — documents that lie elsewhere (docs/adr/0050).
--
-- No key to a source is in these tables. Times are milliseconds since 1970. Without them Agenity is as before; what was read
-- of the documents stands in the tables of the memory and goes with the connection.

CREATE TABLE source_registrations (
    kind      TEXT PRIMARY KEY,
    body      TEXT NOT NULL              -- internal/sources.Registration as JSON
);

CREATE TABLE source_connections (
    id        TEXT PRIMARY KEY,
    since     BIGINT NOT NULL,
    body      TEXT NOT NULL              -- internal/sources.Connection as JSON: whose, the places, the marks
);

CREATE TABLE source_items (
    place     TEXT NOT NULL,             -- a folder that a person chose for a project
    item      TEXT COLLATE "C" NOT NULL,
    drive     TEXT NOT NULL,
    parent    TEXT NOT NULL,
    name      TEXT NOT NULL,
    url       TEXT NOT NULL,
    sum       TEXT NOT NULL,             -- of the content at the source
    learned   TEXT NOT NULL,             -- the sum with which it is in the memory, '' when it has to be read
    size      BIGINT NOT NULL,
    changed   BIGINT NOT NULL,
    folder    INTEGER NOT NULL,
    PRIMARY KEY (place, item)
);
CREATE INDEX source_items_item ON source_items (item, drive);
