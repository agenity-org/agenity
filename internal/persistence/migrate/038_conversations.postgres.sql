-- 038_conversations.postgres.sql — what an agent and Agenity said to each other.
-- Mirrors 038_conversations.sqlite.sql. The JSON is text here too: nobody searches in it, and one
-- piece of code serves both.

CREATE TABLE conversations (
    id       TEXT PRIMARY KEY,
    agent    TEXT NOT NULL,
    program  TEXT NOT NULL,
    began    TIMESTAMPTZ NOT NULL,
    changed  TIMESTAMPTZ NOT NULL,
    last     BIGINT NOT NULL DEFAULT 0,
    heard    BIGINT NOT NULL DEFAULT 0,
    state    TEXT NOT NULL DEFAULT '{}'
);

CREATE INDEX idx_conversations_agent ON conversations (agent, began);

CREATE TABLE conversation_events (
    conversation TEXT NOT NULL,
    n            BIGINT NOT NULL,
    id           TEXT NOT NULL,
    at           TIMESTAMPTZ NOT NULL,
    kind         TEXT NOT NULL,
    turn         TEXT NOT NULL DEFAULT '',
    about        TEXT NOT NULL DEFAULT '',
    who          TEXT NOT NULL DEFAULT '{}',
    text         TEXT NOT NULL DEFAULT '',
    size         BIGINT NOT NULL DEFAULT 0,
    data         TEXT NOT NULL DEFAULT '{}',
    PRIMARY KEY (conversation, n)
);

CREATE UNIQUE INDEX idx_conversation_events_id ON conversation_events (conversation, id);
