-- 009_talk_answers.postgres.sql — what an agent tells the person is kept in the Talk.
-- Mirrors 009_talk_answers.sqlite.sql.

ALTER TABLE channel_messages ADD COLUMN author_id TEXT NOT NULL DEFAULT '';
