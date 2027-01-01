# 0062: A project belongs to people

- Status: accepted, 31 December 2026. Roles of one's own, groups, an end date and what holds for everything came with [0076](0076-users-groups-and-roles.md)
- Replaces: point 5 of [0029](0029-people-sign-in-as-themselves.md) where it says that projects are common to all who may sign in, and what 6a there says about lending and about writing to
  a lead
- Patterns: role-based access control with scopes (a role is a named set of permissions, and code asks for a permission); policy enforcement at one point, before the handler; default deny;
  ownership noted at the resource (files, repositories, accounts, messages); compare and set for each change of the book; the order travels with the work, so no helper acts with rights that
  its orderer does not have; break-glass access with a note; bulkhead per project at the built-in Git server; additive schema change; CP on one machine (what cannot be written down does not
  count)

## The question

People sign in as themselves ([0029](0029-people-sign-in-as-themselves.md)). Each project belongs to some of them. Who sees it, who gives its agents work, on whose subscription that work
runs, and what somebody who is not in it learns: nothing, not even that it is there.

## The decision

**1. A check asks for a permission.** A permission is a verb on a kind of thing (`internal/rights/permissions.go`), and somebody has it in a scope: a project, or the installation.

| Scope | Permissions |
|---|---|
| A project | `project.see`, `history.read`, `project.comment`, `work.order`, `project.change`, `people.change` |
| The installation | `machine.see`, `machine.use`, `installation.change`, `project.open` |

Three sets are built in for a project. No route, tool or view compares sets or asks whether somebody is an owner.

| Set | Holds |
|---|---|
| Looks and comments (`looks`) | see, read, comment |
| Orders work (`orders`) | these and `work.order` |
| Owner (`owns`) | all six |

The permissions of the installation are those of the first person. That is computed today and is no row. Sets of one's own, groups of the sign-in, labels and an end date come as additive steps:
a row has room beside it, and no check has to change for them. `history.read` stands apart from `project.see` so that a set can hold one without the other.

**2. The book** (`internal/rights`, migration 046). A row is: which project, who (a person, or an address that has not come yet), which set, since when, let in by whom. Who begins a project owns
it. The last owner cannot be let go or made less. A change is decided and written in one step: whether somebody may make it is asked under the lock that writes it, so of two changes at the same
time the second is decided on what the first has written. Each is written down in the same transaction, with who, whom, what and when, and those who may change the people read it. Projects from
before belong to the first person, with nothing rewritten: a project without a row is theirs. Agenity does not start when the book cannot be read, and a change that cannot be written does
not count, except that somebody who is let go is out at once in any case.

**3. Work runs on what its orderer has connected** (`internal/runtime/whose_project.go`, `whose_work.go`). That is a subscription of theirs, or a model that the installation pays for by use. Subscriptions of
different people are never pooled, so there is no lending: what a person has connected is for what that person orders.

- When theirs is used up, the work waits and says whose it needs. Or somebody else who may order work there **takes it over**, with one act: the agent and those who work under it are theirs from
  then on, and go on with theirs. Whoever had ordered it reads who took it over.
- An agent that runs on somebody's subscription gets the words of nobody else. Whoever else writes to it hears for whom it works, and can take it over. What the installation pays for, and a shell,
  which spends nobody's plan, work for everybody who may order work in the project.
- What the agents of a project tell each other is part of the work that each of its people has ordered there.
- **Whose order a work is, is written with the work and goes on to all that is started from it.** An agent that works for everybody starts work for everybody: its helpers and theirs run on nobody's
  subscription, but on what the installation pays for, or they wait and say so. When one person takes such a work over, it is that person's.
- What the installation pays for is one sum over all. Work that runs on it waits too when whoever ordered it is let go.

**4. Files stay in the project they are of** (`internal/runtime/whose_files.go`). A clone, a repository and the home of an agent have a note of the projects that had them. They go on in those, or in a
new project of somebody who may change one of them. A name that is used again, another way to write an address, and what an agent writes into the settings of its clone change nothing about
that. So two projects of two people cannot work in the same repository: whoever wants to work there is let into the project. Its tickets are common to all projects in it.

- **An address is checked where it is resolved**, for every way in which a clone comes in. With an account an address leads to a server, by http or https. A path is a folder of this machine, and that
  folder is asked for its project.
- When git works for somebody other than the first person, it knows http and https alone, and uses nothing that whoever runs the computer has set up for themselves: no key, no stored password, no other name
  for an address. A proxy or a certificate that all need is set for the whole computer or in the environment of Agenity, and not in the Git settings of that one user.
- A folder in which an agent works has a note too. What an agent starts by itself begins only in a folder that everybody who reads in its project may have.
- What is left of a project that nobody has any more can be taken, and the list of events says who has taken it.

**5. An account at a Git server is of whoever connected it** (`internal/runtime/whose_accounts.go`). Only they see it, begin with it and remove it. One that comes with the installation is for all.

- A project goes on with the account with which its repository was opened, for all who may order work there. So **what that account reaches, those who order work in the project reach too**, and "People"
  says so.
- One that has none gets that of somebody who has had work begun there, and no other.
- When its person leaves the project, or this Agenity, the account leaves with them, and somebody else in the project connects theirs. Where the account is a sign-in, that holds at once; a token that was typed is known to agents that run until their next start.
- At the built-in Git server each repository has a login of its own, which reaches that one alone ([0043](0043-each-project-has-a-login-of-its-own.md)). At GitHub an App gives each agent
  one for its own repository ([0053](0053-at-github-each-agent-has-a-login-for-its-own-repository.md)). There what the account reaches stays with Agenity, and the project reaches its own repository.

**6. One place checks, before the handler** (`internal/runtimehttp/whose_project.go`). Each route says there which project the call is about and which permission it needs, or why it names none. A test
reads all routes out of the router and is red for one without a line. It is the same for the rest:

| Way | How |
|---|---|
| Streams, terminals, voice | Checked when they open, and closed when the permission ends |
| Lists, search, counts, scores, the Library | What the person may not see is left out before it is counted |
| The tools of agents (MCP) | A tool declares its permission too. An agent has at most what whoever ordered its work has, and in its own project only |
| Agenity itself | Knows for each conversation only the projects of the person it talks to. An agent that asks it hears of its own project, and of another one only what each of those who read in its own may read there; the same holds for what it passes on, and for an agent that looks after all teams |
| Messages between agents | Each keeps in which project it was said, and is read by whoever reads there. A name says something only from when its agent has it, and has it in its project: a new agent of an old name opens nothing old |
| Notices to phones | Asked for each person at the moment of sending |
| A link that was passed on | Opens what the one who opens it may see |
| Automations ([0060](0060-automations-come-do-one-thing-and-are-gone.md)) | Those of a repository are for whoever is in a project that works there. The call from outside and the card for other agents ask for the secret of that one automation, and say nothing before |
| Asks between projects ([0054](0054-projects-ask-each-other.md)) | Each side sees what was asked and what came of it, and of the other one no more |

For what somebody may not see the answer is that of something that is not there, in the same words.

**7. The first person runs the installation, and is in no project by that.** They see the names of all projects and who owns them. To read one that is not theirs they say why, and then they can read it for an
hour, and change nothing. It is noted, and its owners read it at once and later in the project. When no owner of a project uses this Agenity any more, they make somebody its owner.
What counts for all projects (rules, the settings of the checks, roles, skills) they alone change.

**8. Letting in and letting go.** An owner names an address, and it counts from the first sign-in at which the company says that the address is theirs. An address is of the person of whom the company
has said it last. On a PC the owner chooses somebody who is here. Letting go counts at once: streams and terminals close, what the person had ordered there waits until somebody takes it over, whoever pays for it,
their questions end, and the agents that wait for them hear it. When somebody else becomes the first person ([0029](0029-people-sign-in-as-themselves.md), 4), whoever was it keeps their projects, files and
accounts, and what they had opened to look at is closed.

**With one person nothing of this is seen.** `AGENITY_AUTH_MODE=none` is one person, who owns everything.

## Who could do what (STRIDE)

| | |
|---|---|
| Spoofing | A right hangs on the ID of a person, never on a name. An address counts only when the issuer says that it has checked it, and only for whom it has said it last. An agent speaks with its own token, and has no permission of its own |
| Tampering | The book is in the database, and no agent has a tool for it. Whose a clone is stands outside of the clone, where its agent cannot write |
| Repudiation | Each change of the book and each look of the first person is noted, and shown to those whom it concerns |
| Information | What is not yours looks as if it were not there. Tests ask every route, tool, search and stream as somebody who is not in the project. What still tells something: names of projects and agents are unique in the installation, so whoever chooses one hears that it is taken; and everybody who is signed in sees who else uses this Agenity |
| Denial of service | Nobody spends what somebody else has connected. The machine is shared, and has one limit for all |
| Elevation | A set is given only by who may change the people at the moment when it is written. The first person cannot give themselves a project that has an owner here. Outside its own project an agent reaches only what each of those who read in it may reach |

## What stays open

- **Between the people stands the program, not the machine.** Agents that run beside Agenity without containers share its disk and its user (0029, "What follows"). Who runs the computer can read what is on it.
- An agent that was taken out of its team is in no project: whoever ordered its work and the first person see it.
- A project that is shared with another Agenity is seen there by whom that one lets in.
- A stream that stays silent sends a sign of life, which says that Agenity runs and nothing else.

## What follows

- Going back to the version before: it reads everything, and there projects are common to all who sign in. So take the others out first.
- A new route or tool without a permission is red in the tests. A new permission is a bit and a word, and says to which sets it belongs.
