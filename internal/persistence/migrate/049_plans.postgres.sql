-- 049_plans.postgres.sql — the first plan of each project, and those proposed after it (docs/adr/0066).
-- Mirrors 049_plans.sqlite.sql.

CREATE TABLE plans (
    project      TEXT NOT NULL,
    number       BIGINT NOT NULL,
    state        TEXT NOT NULL,
    way          TEXT NOT NULL,
    drawn        BIGINT NOT NULL,
    scope        BIGINT NOT NULL,
    points_left  BIGINT NOT NULL,
    tickets      BIGINT NOT NULL,
    ends         BIGINT NOT NULL,
    spread       BIGINT NOT NULL,
    dated        BIGINT NOT NULL,
    asked        BIGINT NOT NULL,
    said         BIGINT NOT NULL,
    was          BIGINT NOT NULL,
    PRIMARY KEY (project, number)
);
