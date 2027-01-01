# 0015: Who does what, and how far it is

- Status: accepted, 30 December 2026. It builds on [0014](0014-roles-are-not-agents.md). Parts 1 and 2 are replaced by [0075](0075-a-person-sets-the-rules.md)
- Patterns: RACI; derived state instead of a second copy; one source of truth (the tickets at the Git server); progressive disclosure

## The problem

With [0014](0014-roles-are-not-agents.md) the roles of a project are spread over one agent or over twenty, and the lead changes that while the work goes on.
A person could not see who answers for what. An agent did not know whom to ask before it decides something that is not its own.

Neither could a person see how far a project is. The board shows where each ticket stands, not how much is left, how fast it goes or what it costs.

## The decision

**1. The matrix is computed, never written down.** For each role and each agent it says R (does the work), A (has the last word), C (is asked before) or I (hears
about it afterwards). Who carries a role now gives the R. The lead has the A for every role but Product Owner, where the person has it. The C and the I
follow from the role itself: `internal/roles/builtins.go` says for each one whom it asks and whom it tells. When the lead gives a role away, the next look at the
matrix has it. There is nothing to keep in step.

**2. The agents hear the same.** The briefing of a helper names the roles that it asks and those that it tells, from the same table. It names roles, not
agents, because the agents change; `agenity.list` says who has a role now.

**3. The size of a ticket is a label at the Git server:** `points/1` to `points/100`. A label is there at GitHub, GitLab and Gitea, a person sees and changes it
without Agenity, and it moves with the repository. The lead estimates, in 1, 2, 3, 5, 8 or 13, and cuts what is bigger.

**4. The charts come from the tickets alone:** when each was made, when it was closed, how many points it has. Nobody writes down a state each evening, so a
project that began before Agenity has its charts too. The price: when somebody changes the points later, the past changes with them.

**5. Closed means done.** The lead closes a ticket only when its check has passed. A ticket that was closed as not planned leaves the sum; it is not counted as
done. If not a single ticket has points, each counts as one, and the page says "tickets" and not "points". The Board says the same: under Done stands what is closed,
and nothing else. A person who puts a ticket there closes it. One that an agent calls done stands under In review until somebody has closed it.

**6. The cost of a point** is what was paid by use, divided by the points that are done. What work on a subscription would have cost stands beside it and is never
added: nobody pays it.

## What we did not take

- **A matrix that the lead writes.** It would be one more thing to keep right, and wrong the moment a helper stops.
- **Points in a field of a GitHub project.** GitLab and Gitea have no such field, and it needs further rights.
- **A line of the ideal course in the burn-down.** It needs a date for the end that nobody has promised. The page says when the work is done at the present speed.
- **A library for charts.** Two forms, a line and columns, are less code than what such a library brings to each visit.

## What follows

- Points say how big tickets are beside each other in one project. They cannot be compared between projects.
- The forecast is the average of the last full parts of the time. It says nothing about work that nobody has written down yet.
