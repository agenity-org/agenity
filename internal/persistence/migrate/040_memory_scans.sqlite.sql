-- 040_memory_scans.sqlite.sql — pages of files that are a picture (docs/adr/0044, 8).
--
-- To read one takes about ten seconds, so it is done once for the same file, behind everything else, and each page is put
-- down as soon as it is read: a restart goes on with the next one. What a page says has passed the same guard as the
-- passages. Only the reader of files asks for it; whoever searches gets passages. It can be deleted like all of the index,
-- and is made again then.

CREATE TABLE memory_scans (
    project   TEXT    NOT NULL,
    sum       TEXT    NOT NULL,          -- of the file, as in memory_sources
    page      INTEGER NOT NULL,          -- from 1
    reading   BLOB,                      -- internal/memory packs it; NULL while the page waits
    PRIMARY KEY (project, sum, page)
);
