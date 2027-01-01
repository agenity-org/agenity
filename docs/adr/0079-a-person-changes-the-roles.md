# 0079: A person changes the roles, and the skills that come with them

- Status: accepted, 1 January 2027. It extends [0075](0075-a-person-sets-the-rules.md) (the store of the rules) and [0014](0014-roles-are-not-agents.md) (what a
  role is), and replaces the file in which the roles of a person lay
- Patterns: layered configuration (the project over all projects over what is shipped, and only what differs is kept); a tombstone for a role that was taken away, worked
  out when it is read; one transaction for changes in several areas; a strangler for the old file, which is taken over once
- Builds on: the log of who changed what ([0064](0064-a-page-for-each-reason.md)), and what an agent is told ([0016](0016-skills-are-measured-by-model.md))

## The problem

Eleven roles were written into the program. A person could say which skills come with one, and add one only through the API. What a role answers for and what its agents
are told could neither be seen nor changed, and the page that had the skills stood with the people, far from the table that says who does what.

## The decision

**1. A role is a set of rules.** The areas `roles` and `skills` of `internal/rules` hold `name`, `what` (what it answers for), `text` (what its agents are told) and a yes or no
for each skill. What is shipped is not copied: a better text in a new version of Agenity reaches everyone who has not changed that one field. Each field has its own way back,
and so have the role and the whole tab.

**2. All projects, or one.** What a role answers for, its text and its skills can be another one in a project. Its name cannot, and roles are made and taken away for all projects:
a name means the same everywhere, in the table, in a message and in the files.

**3. A new role begins empty or as a copy.** It has no part in "Who does what" until a person gives it one. An agent with a role of a person has the rights of one that builds, also
when the role was copied from the reviewer, as it was before this record.

**4. Nobody is left without an answer.** A role that an agent was given, or that has the last word in a kind of work, is only taken away when the person names who takes over.
Then the heir has its agents and its parts, as far as it has no stronger one. Nothing of the role is deleted: it stands below the list, and comes back with all it had.
The lead stays, because each project has one.

**5. Only a person changes a role.** Who may set up Agenity does so for all projects, who owns a project does so there. No tool of an agent reaches these addresses, and a
test asks each of them as an agent. Every change stands in the records: who, what, from what, to what.

**6. The agents hear it.** Whoever runs is told at its next turn what has changed for it, as with the table. In the repository of a project `.agenity/rules/roles.md` shows
what differs there, next to `who-does-what.md`. It is a copy to read; what counts is the database.

## The page

Rules has a second tab, `#/rules/roles`, and an open role has an address. In a project the names of its agents stand below each role. A tick of a skill holds at once; the texts are
saved together, and what is written and not yet saved stays while the page is open. The tab "Roles of agents" in People is gone, and its addresses lead here.

A third tab, `#/rules/skills`, shows the same rules from the other side: a row for each skill, a column for each role, and a tick where the skill comes with the role. It reads and
writes the same address as the tab Roles, so neither can say something else, and it counts and takes back only what is about skills. How much of a skill a model is told is
measured ([0016](0016-skills-are-measured-by-model.md)) and holds in all projects: the line below the name of a skill says it for one model, which the filter chooses, and an open
skill has its texts, what was measured, and the choice of a person. The tab "Skills" in Places is gone, and its addresses lead here.

## The life of a skill

On a model a skill is in one of these states, and a number that a person can change moves it:

| State | When | What an agent is told |
|---|---|---|
| Tried | nobody has measured it on this model yet, or more than **90 days** ago | the whole text, or what the last measurement said |
| In use | a text helps in more than **5 more of 100**, and in more than one of the pieces | the light text or the whole one |
| Rests | the model does as well without | what good work has, in one sentence |
| Retired | no role has it | nothing |

A third number says for how many **cents** at most a skill is measured by itself. All three are those of record 0016, which were fixed in the program before; no number is new. They are
rules like the others (`internal/rules`, area `skill-life`), for all projects, because what was measured holds in all. What was counted in a measurement is kept, so another number moves the
skills at once, and an agent has it from its next start. A level that a person has chosen stays. A skill is retired by taking it from the last role, and a tick brings it back: there is no
second switch for the same thing, and no time after which Agenity retires one by itself, because nothing is measured that could decide it. What every agent has, whatever its roles are, is in use.

## What was not chosen

- **A model for each role**, because a second place that says another one than the size of the ticket would hide why. It came with [0080](0080-nothing-that-steers-is-hard-coded.md),
  where the ticket says that it is because of the role.
- **Another name in one project.** Two names for one thing make the table and the records unreadable.
- **Deleting for good.** It would take the words out of what was done under that role.

## Consequences

- `POST`, `PUT` and `DELETE /api/v1/roles` are gone. `GET /api/v1/roles` stays for who adds an agent, and answers with what holds.
- The file `roles-registry` in the folder of the daemon is read once, at the first start, and called `roles-registry.taken` after that.
- There is no new table.
