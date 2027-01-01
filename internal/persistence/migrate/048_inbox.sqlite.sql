-- 048_inbox.sqlite.sql — what waits for each person, and what was done for them (docs/adr/0065).
--
-- Until now it was one file, for-you.json, that was written anew with each change. What stood in it comes along by itself
-- at the first start. Times are nanoseconds since 1970.

CREATE TABLE inbox_items (
    id       TEXT   NOT NULL PRIMARY KEY,
    person   TEXT   NOT NULL,          -- for whom it is, '' for the first person
    project  TEXT   NOT NULL,
    kind     TEXT   NOT NULL,          -- question, approval, task, answer, look, news, and those that need nothing
    at       INTEGER NOT NULL,          -- when it came before the person last
    ended    INTEGER NOT NULL,          -- 0 while it waits
    body     TEXT   NOT NULL           -- foryou.Item as JSON
);

-- What is known besides: which message answers another one, the first answers, the last step of each agent, the visits.
CREATE TABLE inbox_notes (
    what     TEXT   NOT NULL,
    id       TEXT   NOT NULL,
    at       INTEGER NOT NULL,
    body     TEXT   NOT NULL,          -- JSON
    PRIMARY KEY (what, id)
);
