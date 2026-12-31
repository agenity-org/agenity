-- 037_who_reads_it.postgres.sql — what is between one person and an agent (docs/adr/0029, 6d).
-- Mirrors 037_who_reads_it.sqlite.sql.

ALTER TABLE channel_messages ADD COLUMN private TEXT NOT NULL DEFAULT '';
