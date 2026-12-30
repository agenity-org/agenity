-- 037_conversations.sqlite.sql — what an agent and Agenity said to each other (docs/adr/0041).
--
-- A conversation has one writer. Its events are only added, and the row of the conversation gives
-- each its number in the same step. id is the identity of an event: what is seen twice is there once.
-- who, data and state are JSON.

CREATE TABLE conversations (
    id       TEXT PRIMARY KEY,
    agent    TEXT NOT NULL,
    program  TEXT NOT NULL,
    began    TIMESTAMP NOT NULL,
    changed  TIMESTAMP NOT NULL,
    last     BIGINT NOT NULL DEFAULT 0, -- the number of its newest event
    heard    BIGINT NOT NULL DEFAULT 0, -- all that follows from the events up to here is done
    state    TEXT NOT NULL DEFAULT '{}' -- where it stands after the newest event
);

CREATE INDEX idx_conversations_agent ON conversations (agent, began);

CREATE TABLE conversation_events (
    conversation TEXT NOT NULL,
    n            BIGINT NOT NULL,
    id           TEXT NOT NULL,
    at           TIMESTAMP NOT NULL,
    kind         TEXT NOT NULL,
    turn         TEXT NOT NULL DEFAULT '',
    about        TEXT NOT NULL DEFAULT '', -- the message, the call or the question that it belongs to
    who          TEXT NOT NULL DEFAULT '{}',
    text         TEXT NOT NULL DEFAULT '',
    size         BIGINT NOT NULL DEFAULT 0, -- of the text, in bytes
    data         TEXT NOT NULL DEFAULT '{}',
    PRIMARY KEY (conversation, n)
);

CREATE UNIQUE INDEX idx_conversation_events_id ON conversation_events (conversation, id);
