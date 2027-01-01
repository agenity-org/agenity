# 0075: A person sets the rules by which the agents work

- Status: accepted, 1 January 2027. It takes the place of parts 1 and 2 of [0015](0015-who-does-what-and-how-far-it-is.md) (the matrix that was computed from the roles)
- Patterns: RACI; layered configuration (project over all projects over shipped) where only a deviation is stored; policy decision in one place, asked by all
  that enforce it; a read model in Git, with the database as the one source of truth; transactional write with its history; optimistic page with the answer of the daemon
- Builds on: roles are no agents ([0014](0014-roles-are-not-agents.md)), what a person may do in a project ([0062](0062-a-project-belongs-to-people.md)), the log of who did
  what ([0069](0069-what-an-agent-did-stays.md)), and that nothing goes live without a person ([0059](0059-an-agent-asks-for-a-step-and-never-holds-its-key.md))

## The problem

Who merges, who reads a second time, who counts the points and whom an agent asks before it decides stood in the code. The page showed a table that was derived from it. A
person could read it and change nothing, and what they read was not everywhere what Agenity went by.

## The decision

**1. One table of thirteen kinds of work**, from "Write the stories" to "Tell you what happened". Its columns are the person and the roles. A cell says R (does it), A (has the
last word), C (is asked before), I (hears of it after), R with A, or nothing. In a project the columns are its agents, and one that carries several roles has the strongest part
of them.

**2. Exactly one has the last word.** Whoever gets it takes it from whoever had it. Whoever gives it away says who has it then, or nothing changes. Where the layers below
change, the same rule settles the row again, so no combination of them leaves a work with two or with none.

**3. Three layers.** What was set for a project wins over what was set for all projects, and that over what is shipped. Only what is other than below is stored. A cell, or the
whole table of one layer, goes back in one step.

**4. The table decides.** What an agent is told and what Agenity lets it do come from the same rows (`internal/rules`, asked through `Runtime.Rules`):

| Work | Where Agenity asks |
|---|---|
| Write the stories, Put them in order | who may write a ticket, and move one in the order |
| Count the points | whose points count; never for a ticket that one has in one's own hands |
| Write the test first, Use it as a user would, Read it a second time | whom Agenity asks first, and whose word counts |
| Merge it | who may merge |
| Put it live | who may ask for the step. The yes stays with a person, so this row gives the last word to nobody else |
| the others | what the agents are told: whom to ask, whom to tell, who decides |

A change holds from the next call on, and the briefings are written anew at once. Nobody has to start again.

**5. Only a person changes a rule.** There is no tool for it, and the address refuses the token of an agent. For all projects that needs `installation.change`, for
one project `project.change`.

**6. Each change stays:** who, when, what it was and what is shipped stand in the row of the rule, and the log of records has a line with from and to.

**7. What holds in a project also lies in its repository**, as the table `.agenity/rules/who-does-what.md`. It is written a minute after the last change, and is there as
long as something is other than shipped. It is the copy that one reads; what somebody writes into it changes nothing. It names roles and agents, and no person. When the Git server
refuses it, the page says so.

## Where it lies

`internal/rules` has the table, the layers and the file; table `rules` (step 053) has area, key, value, shipped value, project, who, when and the value before. The next
areas, limits and texts, use the same store. `internal/runtimehttp/rules.go` is the address `/api/v1/rules/who-does-what`, and `web/src/components/rules` the page.

## What is other than before

- As shipped the Tech Lead merges. Before, each agent of the project could. A project with one agent is as it was: a lead carries every role that nobody else carries.
- A Product Owner or a Scrum Master no longer sets points by that role alone: the row "Count the points" says who does.
- Where nobody carries a role that does a work and nobody leads, everybody may do it, as before.

## What was not chosen

- **A rule for each tool.** A person thinks of work, not of calls; the table would have a hundred rows.
- **The file in the repository as the source.** An agent with the right to push could then change what it may do.
- **Keeping the computed matrix beside it.** Two tables that say who does what contradict each other.

## Consequences

- At GitHub and GitLab an agent merges with its own account and not through Agenity. There the row is what the agents are told, and the rules of the branch at the Git server are what
  holds.
- Two projects with one repository write the same file, and the last one wins. The database has both.
