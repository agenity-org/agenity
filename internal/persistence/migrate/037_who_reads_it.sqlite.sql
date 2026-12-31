-- 037_who_reads_it.sqlite.sql — what is between one person and an agent (docs/adr/0029, 6d).
--
-- private is what the daemon knows about a message when it keeps it: whether everybody reads it, whether it is an answer to
-- what somebody was asked alone, or whether what they have told Agenity itself stands in it. It is empty in every row of an
-- earlier version, and that version goes on without it: what a person and an agent have said to each other there stays with
-- whoever was the first person then.

ALTER TABLE channel_messages ADD COLUMN private TEXT NOT NULL DEFAULT '';
