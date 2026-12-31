-- 051_history.postgres.sql — what agents did, and who did what (docs/adr/0069).
--
-- An agent has one line for its lists and, beside it, its steps, so that no list ever reads them. Both are there while it
-- works, and stay when it is gone. The steps are the short form of its raw record, which stays where its program writes it.
--
-- records has the acts that no other log has: who started, stopped, changed and gave a right. What happened to a ticket
-- stands in the ledger, and is read there.

CREATE TABLE agent_past (
    id        TEXT    NOT NULL PRIMARY KEY, -- of the agent, or of the run of an automation
    project   TEXT    NOT NULL,             -- the address of its repository, '' when it has none
    team      TEXT    NOT NULL,             -- the name of the project
    person    TEXT    NOT NULL,             -- who ordered it, '' for the first person
    kind      TEXT    NOT NULL,             -- agent, scheduled, event, call
    began     BIGINT  NOT NULL,             -- microseconds since 1970, as all times here
    ended     BIGINT  NOT NULL,             -- 0 while it works
    words     TEXT    NOT NULL,             -- by which it is found, in small letters
    body      TEXT    NOT NULL,             -- history.Past as JSON
    mark      TEXT    NOT NULL              -- how far its raw record was read, as JSON
);
CREATE INDEX agent_past_ended ON agent_past (ended, id COLLATE "C");
CREATE INDEX agent_past_team ON agent_past (team, ended, id COLLATE "C");

CREATE TABLE agent_steps (
    agent     TEXT    NOT NULL PRIMARY KEY,
    steps     BYTEA   NOT NULL              -- history.Talk as JSON, packed with gzip
);

CREATE TABLE records (
    id        TEXT    NOT NULL PRIMARY KEY,
    at        BIGINT  NOT NULL,
    project   TEXT    NOT NULL,
    team      TEXT    NOT NULL,             -- '' for what belongs to no project
    kind      TEXT    NOT NULL,             -- agents, people, answers, raw, settings, automations
    who       TEXT    NOT NULL,             -- 'person:<ID>', 'agent:<name>', or '' for Agenity itself
    words     TEXT    NOT NULL,
    body      TEXT    NOT NULL              -- history.Act as JSON
);
CREATE INDEX records_at ON records (at, id COLLATE "C");
CREATE INDEX records_team ON records (team, at, id COLLATE "C");

CREATE INDEX ledger_project_at ON ledger (project, at);
