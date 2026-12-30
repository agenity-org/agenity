-- 010_who_wrote.postgres.sql — several people use one Agenity (docs/adr/0029).
-- Mirrors 010_who_wrote.sqlite.sql.

ALTER TABLE channel_messages ADD COLUMN person TEXT NOT NULL DEFAULT '';
