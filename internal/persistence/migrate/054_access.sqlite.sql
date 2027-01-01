-- 054_access.sqlite.sql — roles, groups, and what is given to whom for what until when (docs/adr/0076).
--
-- project_people stays what it is: who is in one project with one of the three built-in sets, without an end. A version
-- before this one reads it as before. Everything else that is given stands here. Each change of it is a row in
-- project_people_changes, with project '' for the whole installation.

-- can is the names of the permissions with a space between them, see internal/rights/permissions.go.
CREATE TABLE access_roles (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL,
    can      TEXT NOT NULL,
    made_by  TEXT NOT NULL,
    since    TIMESTAMP NOT NULL
);

-- source is 'here' for a group that persons keep, 'sign-in' for one that the sign-in service sends.
CREATE TABLE access_groups (
    id       TEXT PRIMARY KEY,
    name     TEXT NOT NULL,
    source   TEXT NOT NULL,
    made_by  TEXT NOT NULL,
    since    TIMESTAMP NOT NULL,
    UNIQUE (source, name)
);

CREATE TABLE access_members (
    group_id  TEXT NOT NULL,
    person    TEXT NOT NULL,
    added_by  TEXT NOT NULL,
    since     TIMESTAMP NOT NULL,
    PRIMARY KEY (group_id, person)
);

-- kind is 'person', 'mail' or 'group'. scope is 'all', or 'project' with its name in what: another kind of scope needs no
-- other table. until is NULL for what has no end.
CREATE TABLE access_grants (
    id        TEXT PRIMARY KEY,
    kind      TEXT NOT NULL,
    who       TEXT NOT NULL,
    role      TEXT NOT NULL,
    scope     TEXT NOT NULL,
    what      TEXT NOT NULL,
    until     TIMESTAMP,
    given_by  TEXT NOT NULL,
    since     TIMESTAMP NOT NULL
);

-- When the newest sign-in of a person was made that has said in which groups they are: an older one changes nothing.
CREATE TABLE access_sign_ins (
    person  TEXT PRIMARY KEY,
    made    TIMESTAMP NOT NULL
);
