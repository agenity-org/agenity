# 0014: Roles are not agents

- Status: accepted, 29 December 2026. It changes point 1 of [0003](0003-a-lead-decides-a-person-approves-once.md) and adds to [0004](0004-skills-by-the-model-and-the-piece-of-work.md)
- Patterns: a role as a responsibility (RACI); least privilege apart from responsibility; bulkhead between projects; one source of truth for what is there

## The problem

A person chose a team from templates: "Solo", "Pair", "Scrum team". Each template said how many agents there are and gave each of them one
role. But how much work there is shows only on the way, and it can be one story point or ten thousand. The roles are the same in both cases.
What differs is how many share them.

Besides, all agents of an installation were in one list. An agent of one project could write to one of another, and a person with three
projects had one crowd.

## The decision

**1. A role is a responsibility.** There are eleven, and every work has all of them: Product Owner, Architect, Tech Lead, Scrum Master, Finance
Manager, Frontend and Backend Developer, DevOps and Reliability, QA Engineer, Security Engineer, Code Reviewer. The text of a role says what
somebody answers for, decides and never does. It fits beside the texts of other roles, because one agent can have several.

**2. The lead carries what nobody else carries.** At the start that is everything. With `agenity.spawn` or `agenity.assign` it gives roles away,
and when that helper is gone it has them back. "Tech Lead" it never gives away. So no responsibility is without somebody, however many agents
there are. There are no templates; a person who wants one more agent says what it answers for.

**3. What an agent may do is another question.** It follows from its rights (`internal/runtime/standing.go`): who only looks at the work of
others has the rights of a reviewer, and whoever has other roles too those of a worker.

Whoever wrote a change does not check it, and who checks it runs on a model of another maker when there is one: the same model overlooks its
own mistakes. The lead sees to that.

**4. The skills follow from the roles and the model.** Each role names the skills that help with it. The register says how many a model gets: the
newest Claude models none, because they do this well without, others up to three
([0004](0004-skills-by-the-model-and-the-piece-of-work.md)).

**5. What no model can know, every agent hears,** on every model: how Agenity works, where the agent runs, which repository it has, which tool
servers there are, what the installation says about itself (`/etc/agenity/environment.md`), and what the person wrote about the place.

**6. A Finance Manager is a role and not a rule in the code.** `agenity.economy` says how full each subscription is, for how long it still
lasts, and what the work of each agent costs or would cost. The role weighs that against the work. It never lowers what the check of a
ticket asks for.

**7. The agents of a project see and reach only each other.** A project is what hangs together: a lead, everybody below it, and the teams that
they are in. A tool that names somebody else says that they work on another project. What one project has to know of another goes over the
person, who can also open a channel from one team to another. `internal/mcpserver/wall.go` has a line for each tool that names an agent or a
team, and a test fails when a new one has none.

## What follows

- A lead reads the whole text of four roles (Tech Lead, Product Owner, Scrum Master, Finance Manager) and one line for each other one that
  nobody has. A role that it gives away costs it nothing more.
- The wall is one for the tools. Agents that share a user of the computer can read each other's files, as before
  ([ARCHITECTURE.md, section 6](../ARCHITECTURE.md#6-who-may-reach-what)). Who needs more gives each agent a container or a Pod.
- A supervising agent (`shepherd`) sees all projects, because a person made it for that.
- An agent that was started before this version keeps its rights. It carries no role until somebody gives it one, and its lead has them.
- Rejected: a table "from so many story points, so many agents" (the lead sees the work, a table does not); templates for reference in the
  background (nobody would read them); one role for each agent (a team of two would leave nine roles to nobody).
