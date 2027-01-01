# 0067: An epic is a milestone of the Git server, and the Board shows the whole backlog in its order

- Status: accepted, 1 January 2027
- Patterns: one source of truth (the Git server says which ticket is in which epic, the log says how far it is); an anti-corruption layer for each kind of server (`internal/board`); derived state in place of a stored
  order; optimistic update with rollback; an event that is written once, by its content and not by who reads
- Builds on: [0035](0035-proven-poker-and-sprints.md) (proven, points and sprints), [0053](0053-at-github-each-agent-has-a-login-for-its-own-repository.md) (what GitHub counts as a question), [0062](0062-a-project-belongs-to-people.md) (rights
  in a project), [0064](0064-a-page-for-each-reason.md) (a page for each reason). It replaces the page Board with one column for each step as its first sight; the columns are on the tab Sprint now

## The problem

The Board showed five columns. In a project of 250 tickets nobody saw in it what comes next, how much is left, or what belongs together. A lead that planned settings, a reader and a sign-in wrote 60 tickets
side by side, and the person had to know from their titles which of them make one thing.

## The decision

**1. Two levels: an epic holds tickets.** There is no third one. A ticket is in one epic or in none, and a project whose tickets are in none looks as it should.

**2. An epic is the milestone of the Git server.** Agenity keeps nothing about it. What the servers have for this was read on 31 December 2026:

| Way | GitHub | GitLab | Gitea | Why not |
|---|---|---|---|---|
| **Milestone** | yes | yes, in every edition | yes | taken |
| Sub-issues of an issue | yes, up to eight levels | tasks below an issue, one level | no | three levels and more; a Gitea has nothing of the kind, and its dependencies mean something else |
| Issue types | only for organizations | types of its own, not to be added in the free edition | no | a type says what a ticket is, not where it belongs |
| Epics | no | only in Premium and Ultimate | no | most people do not have them |
| A label `epic/…` | yes | yes | yes | several fit on one ticket, it has no text and no progress, and closing it means nothing |

A ticket has at most one milestone at all three, so two levels cannot become three. The server shows its page with a progress of its own, and all of it is there without Agenity. Who may change issues may change
milestones too, so no login needs another right. GitHub, GitLab and Gitea also give a milestone a day on which it is due: Agenity does not read or write it, because it plans in sprints (0035).
A milestone that was there before Agenity came is an epic from the first reading on. Somebody who uses milestones for versions reads their versions here, which is right too: a part of the project with its tickets.

**3. The lead makes epics when it plans.** `agenity.write_ticket` has `epic`, the name. `agenity.epics` lists them, makes one, changes its text or its name, closes it and opens it again; the right is that of
`write_ticket`. An epic that is not there is refused with the names of those that are, so a typing mistake makes no second one. A person does the same on the page: they drag a ticket onto the head of an epic,
take the menu of a row, or choose it in the ticket.

**4. Where a ticket comes in the order is counted, and nobody keeps it by hand.** `internal/ledger/backlog.go` says it from the log: what the sprint has or somebody has begun (`now`), what the next one would take at the
pace of the last ones (`next`), what has points (`later`), what nobody has estimated (`unsized`), proven, set aside. Inside of each part it is the order in which a sprint takes tickets, so the first line of the page is what is
built next. A hand-made order would be a second one beside that of the sprints, and the one that is not followed.

**5. One count.** The sums of the backlog, of each part, of each epic and of each kind are counted there and in no other place, with the same points as the charts, and a test holds the total to the last day of the charts. The
page looks them up. A bar is always beside its whole: "656 of 1,284 points done". What is only guessed is striped, and what is set aside is in no sum.

**6. Five kinds, as a small sign with a colour.** Story, Bug, Test, Text and Research are what a person tells apart; the thirteen types stay as they are and say how a ticket is proven. `ledger.SignOf` is the one table between them:

| Kind | Types |
|---|---|
| Story | story, task, chore, pipeline, deployment, and none |
| Bug | bug, incident, security, debt |
| Test | test |
| Text | document |
| Research | spike, review |

**7. An epic is done when each of its tickets is proven.** The log gets `epic.done` with the numbers of its tickets. It is the same event whoever reads the server, so it is there once; when a ticket is added later and proven
too, there is another one. The news of it goes to the person once. Closing an epic is another thing: it says that nobody plans it any more, and it proves nothing.

**8. The page.** Board has four tabs, each with an address: Backlog (in its order, by epic, by kind, with one field to search in and three lists), Sprint (what it has kept of its promise, what the last ones brought, and the
columns with what it has), Pipeline (each ticket on its way: built, checks, second reader, merged, proven, and only the steps that this project has), Estimate (the tickets without points, one after the other, with the
cards of the agents). Of each part of the list a few rows stand there and the rest when somebody asks for it, so 500 tickets are as quick as 50.

## What was not taken

- **An epic as an issue of its own with a list of its tickets in the text.** It works everywhere, but two people who add a ticket at once write over each other, and a list in a text is wrong as soon as somebody moves a
  ticket at the server.
- **An order that a person drags.** See 4. What shall come earlier a person says to the lead, or promises it to the sprint.
- **A line in the pipeline for the places through which the code goes.** The prototype had it. Which place builds and which one runs a project is said on the page of its connectors, and would stand here a second time.

## What it costs

Reading the epics is one more question to the Git server when Agenity reads a project for the first time. After that GitHub counts it only when a milestone is different from the last answer (0053). A ticket that goes into an
epic is one request. No table of the database was added.

## Undoing it

Without this record the milestones stay at the Git server with their tickets, and the page has its columns again. The event `epic.done` in the log is read by nothing else.
