# 0076: Users, groups and roles

- Status: accepted, 1 January 2027. It adds to [0062](0062-a-project-belongs-to-people.md) what that record left room for: sets of one's own, groups, and an end date
- Patterns: role-based access control with scopes (a grant is who, which role, for what, until when; a check asks for a permission, never for a role); one point of enforcement before the handler;
  default deny; no escalation by delegation (nobody gives what they do not have themselves, nor for longer); compare and set under the lock that writes; additive schema change; CP on one
  machine (what cannot be written down does not count, but what is taken away is away at once); progressive disclosure on the page
- Builds on: the book of a project's people ([0062](0062-a-project-belongs-to-people.md)), who somebody is ([0029](0029-people-sign-in-as-themselves.md))

## The problem

Three fixed sets for one project at a time are little. Somebody is asked in for a month, and nobody thinks of the end. A team gets the same right in five projects, one by one. Whoever may change
the settings of the installation is the first person and nobody else. And there is no page on which one sees what somebody may do, and why.

## The decision

**1. A role is data.** It has a name and a set of permissions. The three built-in ones (Viewer, Builder, Owner: `looks`, `orders`, `owns`) stay as they are, and a copy of one can be changed. A role of
one's own holds any permission of a project, and, apart from them, those of the installation. To these comes `users.change`: users, groups, roles, and what is given for everything. `machine.see` is
in no role: what is on the machine is of all projects.

Some permissions make no sense without others, so a role that has one has the others too: ordering work needs reading and commenting, everything needs seeing the project.

**2. A grant** is who (a user, a group, or an address that has not come yet), which role, for what, and until when. For what is a project or everything. Everything is each project that there is
or that begins later, and the installation: a permission of the installation counts only there. What somebody may do is all of their grants together; none takes anything away.

The rows of the projects stay what they are. A built-in role for one user in one project without an end is such a row, and only such a row makes an owner. So what ends, or comes by a group, never
leaves a project without one. All else lies in tables beside them (migration 054), and a version without them reads its projects as before.

**3. Nobody gives a right that they do not have themselves**, in no way: not with a grant, not with a tick in a role that somebody has, not with the role that takes the place of a removed one. They have it
there, and for at least as long as they give it. For everything they have it in every project that there is. Nobody gives themselves anything; making one's own rights less is free. Giving in a
project needs `people.change` there, and for everything `users.change`. Each of these is asked under the lock that writes the change down.

Nor by a group. What somebody has given to a group counts for the others in it and never for themselves, whichever came first: it is decided where it is counted (`access.counts`), and the page says so at
that line. What a group has from somebody else nobody takes for themselves: not by going in, not by more for it, not by a role that grows.

Nor by an address. What somebody has given to an address ends when a sign-in says that it is their own. What others have given to it is theirs.

**4. What ends, ends by itself at its minute.** From then on no check counts it. A clock ends what is open at that moment and writes the end down. What rests on a right ends with it: a look into a project
that one is not in ([0062](0062-a-project-belongs-to-people.md)) counts as long as its person may open projects, and is no right of its own.

**5. Every change is a line in the record of the project or of the installation**, in the same transaction: who, whom, what, from what, to what, when. The records of the installation say it in a sentence too.

Every check answers from memory, so memory and database must not stay apart. After a write that has failed nobody knows what the database has. The next one therefore carries all that holds, in place of
all that is there, with the lines of the history that are still missing. If nothing changes, a clock does it a minute later, until it works. The answer to whoever took something away says so.

**6. Whoever is blocked is out at once and keeps all that they have**: their grants, their groups, their signed-in browsers and their phone. No request of theirs is answered, what they have open
ends, and no check counts what they have. A block has an end or is taken back. When it is over, by itself too, they go on where they were. Whoever is removed is signed out everywhere and loses all that
was given to them, and what they did stays in the history under their name. The name of a deleted project is such a thing too: its last owners can begin a project of that name again, with what was
said there ([0062](0062-a-project-belongs-to-people.md)). When the last one who has the name is removed, it is the first person's, as all that is nobody's.

Both take `users.change`, and nobody does it to themselves or to the first person. A project that they alone own needs a new owner, and the answer says which. Whoever names one must be able to give
that right there; the first person is free of that, or the project would be nobody's. Somebody who is let in again after they were out may still have what an earlier version left with them, so
that takes whoever could give all of it; to end a block takes `users.change` alone. The book asks all of this, and lets them in no more, in one step under its lock, so nobody becomes the last owner of
something in between. People lie in another file than rights: they are out first and the rights go second. After a crash between the two they are out, and their old rows give nobody anything.

**7. A group is several users who are given something together.** It is kept here, or the sign-in names it. A group kept here has a name and members, and both change here. Putting somebody in gives them
all that the group has, so whoever does it must be able to give each of these. Taking somebody out, or removing the group, takes only what the group gave.

A group of the sign-in comes from the claim `groups` of the ID token that Agenity has checked itself, and from nowhere else: no header, no other claim. The names are bounded in number and length, and
count letter for letter. Nobody changes such a group here; here it only gets a role. The newest token counts, and when it was made is written down even if it changes nothing: one that was made earlier
changes nothing, also after a restart. One that says nothing of groups puts the user in none. What a token takes away is gone with the request that showed it, and what is open ends. Between two sign-ins the last one counts, also for work that goes on by itself: whoever leaves the
company for good is removed here. A group never makes an owner, so a project never hangs on a list that is kept elsewhere.

**8. A new user begins with all that they are to have, or is not made at all.** Roles and groups are given in one step, and each is asked for as if it was given alone.

Without the sign-in of a company they are noted with their name and come in by a link, once. Until somebody has used it nobody is them: they stand in the list as not here yet, no check counts what
they have, and a version without this record reads that they are out. Whoever holds the link is them, so whoever makes one for them must be able to give all that they have been given, the names of
deleted projects too; the first person is free of that, as they are of every link. This is asked when the link is made and once more when it is used, as of then: whoever made it may have less by now, and the user more. A link that lets nobody in
any more ends there, and the page says it before: "The link from before no longer works. Send a new one." The first link that is used ends all others for that user. Whoever may change users has such links only for somebody who has not come in yet, never for one who is
here.

With the sign-in of a company all of it waits for the address, and is theirs when that sign-in says that the address is checked. There is no link then. The name comes from the sign-in, and nobody
changes it here. An address is in no record: they say "somebody who has not signed in yet".

Where the users of a company are kept is behind one interface, `people.Directory`: find some, make one. Nothing stands behind it yet, and it names no service.

## Where it lies

`internal/rights`: `permissions.go` has the permissions, `roles.go`, `grants.go` and `groups.go` how they change, `leaves.go` what goes with somebody, `starts.go` what somebody begins with, `access.go` what
follows from all of it for one person. It answers from memory. `internal/people` knows who is here, blocked or awaited (`prepared.go`). `internal/runtimehttp/access*.go` has the routes under
`/api/v1/access` and for the users. `inWhich` says what a call needs, as for every other route.

## The page

The page is called Users, in the menu and in its title, and has three tabs: Users, Groups and Roles (`#/users`, `#/users/groups`, `#/users/roles`). The address of before, `#/people`, leads to it. What
a role of an agent is stands on the page Rules and is another thing ([0079](0079-a-person-changes-the-roles.md)).

- **Users** is a list: who it is, whether they are here, blocked or awaited, and the role that can the most. Whoever is opened stands beside it with their own address. "What is given" has a line for each
  grant with three choices: role, where, until when. A choice holds at once; what is refused goes back to what it was, with the reason below. "What comes out of it" has a line for each permission and says
  where it holds, as the daemon counts it (`/api/v1/access/of`): the page works nothing out by itself. Role, state and a word are kinds of the one filter ([0074](0074-one-filter-at-the-top.md)).
- **With a project chosen** the page says who is in that one, as before, and now also who is in it by a group or for everything. A name leads to the user.
- **Roles** is a table, a row for each permission and a column for each role, with a switch where they meet. It is one stop of the Tab key, and the arrows go through it. A switch takes along what the
  permission needs, and what needs it.
- Blocking and removing ask once, in a sheet that says what ends, who else owns what they alone own, and, for the first person, what stays of their Git accounts.

The page offers what whoever looks may do, and the daemon asks again for each call. Everybody may open it. Who may not change users sees what they are in together with somebody, and where the page does not
know whether somebody has more, it does not say that they have nothing.

What others change is there after five seconds, as it was: no event goes to the browsers about rights, so none can say too much.

## What was not chosen

- **A rule that takes something away ("everything but this project").** Then nobody could say from one line what somebody may do, and the order of the lines would count. Whoever must not see a project
  is not given everything.
- **Roles that hold other roles, and groups in groups.** A copy of a role does the same and can be read.
- **An owner for a time, or by a group.** A project would be without one on a day that nobody thinks of.
- **A group of the sign-in as a condition for coming in.** Who may sign in is decided there.
- **Changing the built-in roles.** The lines of the projects mean them, also for a version without this record.
- **One role for users and agents.** What an agent may do follows from who ordered its work ([0062](0062-a-project-belongs-to-people.md)); its role says what it is for.

## Consequences

- Whoever holds `users.change` for everything decides who a new user is, because they hold the link. They cannot use that to get more than they have: a link opens no more than what they could give when it
  is used. So when somebody else gives a new user more, that one makes the link that still works. The same holds for a user with a role for everything when a project begins that the maker of the link is
  not in.
- Removing somebody who alone owns a project is refused without a new owner. Until now the project was nobody's then.
- Blocking and removing ask for `users.change` and no longer for the first person. What else only the first person can do stays theirs; `internal/runtimehttp/who_asks.go` has the list.
- Giving for everything reaches into each project that somebody begins later. The page says "All projects", and whoever gives it must have it in all that there are.
- A group of the sign-in is as new as the last sign-in of its members. Somebody who has left the company and does not come again keeps what the group gives their running work until they are removed here.
- Still to come: to make users at the sign-in service and to see its whole list (`people.Directory`), to choose the sign-in on a page, a link for two people.
