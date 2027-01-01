-- 058_groups_sent.postgres.sql — a group that a connected sign-in service has named or sent (docs/adr/0084).
-- issuer is the service that has named the group, '' for one that is kept here or comes from a gate in front. Two services can have a
-- group with the same name, and they are two groups. sent_as is the ID that the service has for one that it has sent by itself, '' for
-- one that is kept here or comes with each sign-in alone.
-- Mirrors 058_groups_sent.sqlite.sql.

ALTER TABLE access_groups ADD COLUMN issuer TEXT NOT NULL DEFAULT '';
ALTER TABLE access_groups ADD COLUMN sent_as TEXT NOT NULL DEFAULT '';
ALTER TABLE access_groups DROP CONSTRAINT access_groups_source_name_key;
ALTER TABLE access_groups ADD UNIQUE (source, issuer, name);
