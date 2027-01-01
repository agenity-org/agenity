-- 052_memory_states.postgres.sql — see 052_memory_states.sqlite.sql.

CREATE TABLE memory_states (
    project     TEXT   PRIMARY KEY,
    nr          BIGINT NOT NULL
);
