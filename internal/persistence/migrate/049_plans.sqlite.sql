-- 049_plans.sqlite.sql — the first plan of each project, and those proposed after it (docs/adr/0066).
--
-- number 1 is the first plan. All times are milliseconds since 1970, and 0 is none. What happened to
-- the work stands in the log; here is only what cannot be found there: what somebody said yes to.

CREATE TABLE plans (
    project      TEXT NOT NULL,
    number       INTEGER NOT NULL,
    state        TEXT NOT NULL,
    way          TEXT NOT NULL,
    drawn        INTEGER NOT NULL,
    scope        INTEGER NOT NULL,
    points_left  INTEGER NOT NULL,
    tickets      INTEGER NOT NULL,
    ends         INTEGER NOT NULL,
    spread       INTEGER NOT NULL,
    dated        INTEGER NOT NULL,
    asked        INTEGER NOT NULL,
    said         INTEGER NOT NULL,
    was          INTEGER NOT NULL,
    PRIMARY KEY (project, number)
);
