-- 047_memory_lessons.postgres.sql — what agents have learned (docs/adr/0036, 12).
--
-- A lesson that holds is a file in the repository of its project, and its text is there alone. Here is what the repository
-- does not have: lessons that nobody has confirmed yet, who learned and who confirmed one, who got it with a ticket, and
-- what they said about it. Unlike the index this cannot be made again.

CREATE TABLE memory_lessons (
    project   TEXT    NOT NULL,
    id        TEXT    NOT NULL,
    made      BIGINT   NOT NULL,
    lesson    TEXT    NOT NULL,          -- persistence.MemoryLesson as JSON
    PRIMARY KEY (project, id)
);

CREATE TABLE memory_lesson_words (
    project   TEXT    NOT NULL,
    lesson    TEXT    NOT NULL,          -- its file
    who       TEXT    NOT NULL,          -- the name of an agent, '' for a person
    word      TEXT    NOT NULL,          -- given, helped, wrong, outdated
    ticket    INTEGER NOT NULL,
    why       TEXT    NOT NULL,
    at        BIGINT   NOT NULL,
    PRIMARY KEY (project, lesson, who, word, ticket)
);
