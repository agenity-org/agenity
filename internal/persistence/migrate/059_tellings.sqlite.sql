-- 059_tellings.sqlite.sql — who has yet to hear of an event of the log (docs/adr/0086).
-- hearer is the service of a connector. nr is the order in which the events came: of one hearer and one repository the next one goes when
-- the one before it was heard or is laid aside. state is waits, arrived or aside. ended is when it was tried last. All times are in
-- milliseconds, 0 for none.
-- Mirrors 059_tellings.postgres.sql.

CREATE TABLE tellings (
    nr      INTEGER PRIMARY KEY AUTOINCREMENT,
    hearer  TEXT NOT NULL,
    event   TEXT NOT NULL REFERENCES ledger (id),
    repo    TEXT NOT NULL,
    since   BIGINT NOT NULL,
    tries   INTEGER NOT NULL DEFAULT 0,
    next    BIGINT NOT NULL DEFAULT 0,
    state   TEXT NOT NULL,
    ended   BIGINT NOT NULL DEFAULT 0,
    fault   TEXT NOT NULL DEFAULT '',
    UNIQUE (hearer, event)
);

CREATE INDEX idx_tellings_state ON tellings (state, hearer, repo, nr);
