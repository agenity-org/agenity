-- 009_talk_answers.sqlite.sql — what an agent tells the person is kept in the Talk.
--
-- author_id is the lasting ID of the agent that wrote the row. It is empty for what a
-- person wrote, and in every row of an earlier version, which goes on without it.

ALTER TABLE channel_messages ADD COLUMN author_id TEXT NOT NULL DEFAULT '';
