-- 010_who_wrote.sqlite.sql — several people use one Agenity (docs/adr/0029).
--
-- person is the ID of the person who wrote the row. It is empty for the first person, so every row of
-- an earlier version is theirs, and that version goes on without it.

ALTER TABLE channel_messages ADD COLUMN person TEXT NOT NULL DEFAULT '';
