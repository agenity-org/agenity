-- 057_paused_and_sorted.sqlite.sql — a project that is paused, since when and by whom, and what a person has sorted that lies in no project (docs/adr/0083).
-- paused_at is in milliseconds since 1970, 0 = it goes on. paused_by is the ID of a person, '' = the first one.
-- Mirrors 057_paused_and_sorted.postgres.sql.

ALTER TABLE teams ADD COLUMN paused_by TEXT NOT NULL DEFAULT '';
ALTER TABLE teams ADD COLUMN paused_at INTEGER NOT NULL DEFAULT 0;

-- away is 1 for what was put away: a search still finds it, and nothing else shows it.
ALTER TABLE library_artifacts ADD COLUMN away INTEGER NOT NULL DEFAULT 0;

-- What a person has said yes to, and where each of the things lay before, so that it can be taken back.
CREATE TABLE library_yeses (
    id      TEXT    NOT NULL PRIMARY KEY,
    person  TEXT    NOT NULL,          -- who has said it, '' for the first person
    said_at INTEGER NOT NULL,          -- in nanoseconds
    body    TEXT    NOT NULL           -- JSON, internal/artifacts owns its shape
);

CREATE INDEX library_yeses_person ON library_yeses (person, said_at);
