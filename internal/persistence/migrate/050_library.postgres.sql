-- 050_library.postgres.sql — what agents have made for people (docs/adr/0068).
--
-- One row for each artifact and one for each of its versions. Their files lie beside the database, in the folder library.
-- What a person has for themselves alone lies in their own part (internal/own): here is only its ID, so that a new version
-- finds the way there. The table artifacts of step 003 is another thing: what a task over A2A has answered.

CREATE TABLE library_artifacts (
    id        TEXT    NOT NULL PRIMARY KEY,
    team      TEXT    NOT NULL,          -- what its project is called
    level     TEXT    NOT NULL,          -- me, project, org
    person    TEXT    NOT NULL,          -- whose it is or who had it made, '' for the first person
    waits     INTEGER NOT NULL,          -- 1: that person has not said yet where it shall stay
    wants     TEXT    NOT NULL,          -- the level to which somebody wants it to go
    left_at   BIGINT  NOT NULL,          -- when it left the library, 0 while it is there
    ticket    INTEGER NOT NULL,
    agent     TEXT    NOT NULL,          -- the lasting ID of who made its last version
    program   TEXT    NOT NULL,
    kind      TEXT    NOT NULL,          -- page, picture, document, table, drawing
    title     TEXT    NOT NULL,
    found     TEXT    NOT NULL,          -- the title as it is searched, in small letters
    path      TEXT    NOT NULL,          -- of its first file at the agent
    changed   BIGINT  NOT NULL,
    bytes     BIGINT  NOT NULL,          -- of all its versions
    body      TEXT    NOT NULL           -- JSON, internal/artifacts owns its shape
);

CREATE INDEX library_artifacts_changed ON library_artifacts (left_at, changed);
CREATE INDEX library_artifacts_team ON library_artifacts (team, left_at, changed);
CREATE INDEX library_artifacts_agent ON library_artifacts (agent);

CREATE TABLE library_versions (
    artifact  TEXT    NOT NULL,
    n         INTEGER NOT NULL,
    sum       TEXT    NOT NULL,          -- of its files and their names: the same thing comes in once
    body      TEXT    NOT NULL,
    PRIMARY KEY (artifact, n)
);

CREATE INDEX library_versions_sum ON library_versions (sum);
