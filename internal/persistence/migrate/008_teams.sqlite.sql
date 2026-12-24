-- 008_teams.sqlite.sql — the teams (#769).
--
-- A row holds what belongs to the team itself. Who is in it, and as what, is part
-- of the agent: see spec_json in 007_desired_agents.sqlite.sql.

CREATE TABLE teams (
    name       TEXT PRIMARY KEY,
    topology   TEXT NOT NULL,
    canon_path TEXT NOT NULL,      -- where its text lies; not absolute = in the state folder
    created_at TIMESTAMP NOT NULL,
    updated_at TIMESTAMP NOT NULL
);
