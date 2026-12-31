# 0032: One log of what happened, and one place that counts

- Status: accepted, 31 December 2026. It builds on [0015](0015-who-does-what-and-how-far-it-is.md) and [0026](0026-agenity-holds-the-method.md). Of 0015 it
  replaces that the charts come from the tickets as they are now; "closed is done" stays until each ticket has a proof, see 7
- Patterns: an append-only event log with two times for each event (when it happened, when it was learned); at-least-once reading, idempotent by ID;
  one adapter for each kind of Git server; counting as a pure function; one door for all programs

## The problem

The charts under Project are counted from the tickets as they are now. When somebody changes the size of a ticket, or opens one again, last week
changes with it, and nobody can say why the line has moved. Nothing says what a ticket has cost, who has done it, or that another agent has gone on
with it. And whatever a program does not say itself, the page does not know.

## The decision

**1. One log.** `internal/ledger` holds for each project what happened to its work, in one table (SQLite or PostgreSQL) that is only added to. A
correction is a new event. An event has the time `at` which it happened and the time when Agenity `learned` it. The door refuses, with a sentence, a kind that
it does not know, an event of a ticket without its number, and any word that is not one of ours: **no money, no account, no name of a person and no text that
somebody wrote gets in.** Of a person it only says that it was one.

**2. Who writes what.** An event is written only where the thing really happens, and never by a model that says that it did something.

| What | From where | The same for each program because |
|---|---|---|
| A ticket was made, sized, typed, begun, handed in, parked, closed, opened again | the history of its Git server, read every 5 minutes and 3 seconds after somebody did something here | all of them end at the Git server, also what a person does there |
| A pull request for a ticket was opened, merged | the Git server; the ticket is the one that its title, text or branch names | as above |
| Another agent goes on, and why (limit, chosen, given) | the hand-over in the daemon | the daemon does it for all |
| A subscription is used up, or fresh again | the daemon | as above |
| A push passed its round of checks, or at which step it failed | the round ([0030](0030-each-push-is-checked-in-a-round.md)) | the daemon checks the push of each |
| Tokens: agent, model, ticket, what for | the way to the model through the daemon, and for Claude Code the use that it writes into its own conversation | both end in the same function, `usesLocked` |

At a Git server all agents write with the account of the person. So the daemon notes who does something at the moment when it does it, and gives that
name to the event of the server. When nobody noted it, the event names nobody, except that work belongs to the agent that has the ticket.

**3. One rule for the ID.** What a server tells has the hash of the project and of the server's own number for it as its ID, so reading it twice adds
nothing. What only this Agenity saw gets a new one.

**4. Where there is no history, the log says so.** GitHub and Gitea have a dated list of what happened to a ticket. Of GitLab we read the present state
only: what is different from the log becomes an event with the time of the last change, marked `estimated`. The same closes a hole in the history of the
other two, for example of tickets that were imported.

**5. One place counts.** `ledger.Fold(events, until)` has all rules. It asks no network and no model. `GET /api/v1/teams/<name>/progress` gives its days
as `series`, beside what it gave before; `zone` says where a day ends. Until the page draws them, `web/src/lib/progress.js` still counts from the tickets.

- What is left is the size of all tickets without those that are proven. A ticket burns all its points when it is proven, and none before. What is merged and not
  proven stands beside it as `built`.
- A size that an agent changes after the work has begun counts only with a reason (`why` of `agenity.write_ticket`): something else is asked for now. That it was more
  work than somebody thought is none. A person needs no reason.
- A ticket without a size counts as the middle one of those that are proven, 2 at the beginning, and `guessed` says how much of the scope that is.
- While nobody has sized any of the tickets that count, a person reads of tickets and not of points: `ledger.Show` counts each as 1.
- A round of checks, green or red, moves no line: green is not proven.
- What is opened again comes back on that day. What is dropped or parked leaves on that day.
- Each day names its movements with their cause, and they add up to the change of the lines. The tests hold every project to that.

**6. The past does not move, and there is still one truth.** An event counts on the day on which it was **learned**, not on the day on which it happened. So
news that come late move today and no day that was drawn, and `happened` beside the movement names the real day. What is known of a ticket is always put into
the order in which it happened, so late news end in the same state as news in time. One exception: what the log learns when it reads a project for the first time
stands on the day on which it happened, because nothing had been drawn before.

**7. Until a ticket has a proof, closing it is the proof.** Such an event says `how: closed`, and `from_before` says how many points count that way. When proofs come,
a project gets the date of its switch. A ticket that is closed after that date is only `built` until its proof is there; one that was closed before stays proven, "from
before". No event is changed for that, so no day of the past changes.

**8. What Agenity itself puts into a project counts apart** (since the end of December 2026). A new project begins with a ticket that nobody has asked for
([0030](0030-each-push-is-checked-in-a-round.md), point 2). With its two points a person whose first wish was done read "2 of 4 points proven", and thought
that half of their wish was missing. Now the log has `ticket.own` for it. Such a ticket has its place on the board and its sheet, and it is in none of the
numbers of the project: not in the scope, what is left, what is proven, the tickets, the hours of the work, the tokens of a point or the date of the end.
`own` and `own_left` say it beside them, and the page says so in a sentence of its own as long as it is not proven. So "All 3 points proven" is what the
person asked for, and nothing that has to be done is hidden. Its tokens count as those of no point. A project of a version before learns of it when Agenity
starts: the days that were drawn stay, and on that day two points leave, with the cause `apart`.

## What we did not take

- **To write "Agenity's own" on the ticket and count it like the others.** Then the first number that a person reads is still not the answer to "how far is what
  I wanted?", and they have to subtract.
- **To begin a project without that ticket.** Then it is not on the board that an agent works on it, and nobody sees why the first hour goes there.
- **To count from the tickets and store a picture of each day.** A picture says that the line moved, not why, and one missed day is lost.
- **To put late news on the day on which they happened.** Then a chart that a person has shown to somebody is another one tomorrow.
- **To ask the agents what they did.** They forget it, each in its own way (0026), and a small model more often.
- **Webhooks of the Git server.** Most Agenities have no address that a server can reach. Reading works everywhere, and what is missed is read the next time.
- **A broker for events.** One daemon writes and reads. The log is behind an interface of two functions, so that can change.
- **The log as a branch in Git, for a second Agenity on the same project.** It comes later. The IDs of 3 are made so that two logs can be put together.

## What follows

- When Agenity was away for three days, what was done meanwhile stands on the day on which it came back. The line is flat for three days and then falls. That is what
  this Agenity knew, and `happened` says the rest.
- Who works past Agenity, with `gh` in a shell for example, is in the log without a name.
- Tokens are not known of a program that tells nobody: Codex and others with a sign-in of their own, and agents on another computer. Then the log has no event,
  and that means "not known", never 0.
- Tokens belong to the ticket at which their agent works then. Whoever works at two at once has them at the one that it moved last.
- A crash loses at most the last ten minutes of the tokens.
- A merge without a ticket in its title, text or branch belongs to no ticket.
