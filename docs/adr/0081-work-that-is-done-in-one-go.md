# 0081: How much of the work is done in one go, and nothing new where it is done again and again

- Status: accepted, 1 January 2027. It adds to [0032](0032-one-log-and-the-rules-of-counting.md) (two more kinds of event, and what the repair of our own work
  brings), to [0047](0047-scores-are-looked-up-in-the-log.md) (a seventh score) and to [0070](0070-a-ticket-does-not-go-round-in-circles.md) (a second brake)
- Patterns: numbers derived from the one log by a pure fold; SZZ for the ticket whose work a repair changes, without its guesses; a bulkhead (a place is shut off, and
  everything beside it goes on) with an admission check at its door; a message to an agent at most once (noted, then told); a question to a person at least once,
  with a key that makes it one question
- Builds on: [0030](0030-each-push-is-checked-in-a-round.md) (rounds), [0032](0032-one-log-and-the-rules-of-counting.md) (tokens for each ticket),
  [0065](0065-the-inbox-holds-what-needs-a-person.md) (the Inbox), [0066](0066-the-first-plan-stays-and-what-comes-in-is-counted.md) (sprints)

## The problem

A project can use most of its tokens for days and get nothing new for them: what was built comes back, is repaired, and comes back again. Each repair is a ticket, each
ticket brings points, so the velocity looks good and nobody sees it. The breaker of 0070 sees one ticket that goes round in circles. It does not see ten
tickets that repair each other at the same place.

## The decision

**1. Of 100 tokens, how many went into work that was done for the first time.** Each token is in one of three parts:

| Part | What is in it |
|---|---|
| done again | what a ticket uses after its first red round, or after it came back, until the next green round or its proof; and all of a bug that repairs our own work |
| checks | a second reader, and the proof |
| for the first time | the rest |

The number is 100 less what was done again. So the checks never make it worse. It is counted for each ticket, whoever works at it, and no agent says it.

**2. A bug repairs our own work when it changes lines that another ticket had changed in the 14 days before.** When its commit comes to the main branch, git says who
wrote the lines that it changes, or that stand around what it puts in, and the commit of these says for which ticket that was. Where there are several it is the one with the most lines.
Lists of changes, lock files and what a program writes do not count. The log gets the number of that ticket, `work.traced`, and no line, no file and no name. Until that is known a bug counts like any other ticket. A bug of
something older, or of somebody else's code, is new work. A repair of a repair belongs to that repair.

**3. Such a repair brings no points.** Its points stand apart, as "more went into repairs of our own work", at the sprint, at the velocity, and in the burn-down and
the course. What it used stands at the ticket that caused it too, as its price, and is not counted twice. What was shown before does not change silently: this holds from the day on which a project gets the second version
of the scores, and the pages say "Since 1 Jan".

**4. A file that the same agent reads whole more than twice for the same ticket is read again.** Agenity counts it where the program writes its tools into its
conversation. Elsewhere the page says that it is not measured, and never 0. It stands beside the number and is not in it: nobody knows the tokens of one look. A start of Agenity begins this count
anew, so it can be too small and never too large. The log gets how often, and no names of files.

**5. It is a score, "In one go", and it is known from the first ticket on.** With fewer than five finished tickets it stands there with "of 2 tickets" and has no
colour, and nobody is told that it fell.

**6. Over 20 of 100 whoever leads hears it, once in a sprint,** with the three places where it was most. What counts is what the sprint has used or what the one before has
used, whichever is more: the first red round of a morning is no news. A project without sprints has days.

**7. Over 35 of 100 at one place nothing new begins there.** Agenity makes the ticket "Build … anew" first and then shuts the place. No agent gives out or begins
a new ticket that names this file or folder, until that ticket is proven. What has begun goes on. The person finds it in the Inbox and can let new work begin at
once. They can also do that later by putting the ticket aside or dropping it. Then whoever leads hears which tickets have waited. What was used before the place was opened does not shut it
once more.

**8. A place is a folder, or one file when only that one comes back.** The tokens of a ticket are shared out over the files that it has changed, by their lines: what is
in, and the newest push of what is not. One ticket alone shuts nothing.

**9. The breaker and this one never hold the same ticket.** The breaker looks at a ticket that has had red rounds, this one at a ticket before anybody has begun with it.
A ticket with a red round has begun.

**10. Beside the number stands who checks the work, and what that finds.** It is of the last seven days and counted from what each of them writes anyway:

| Who | A look | It found something |
|---|---|---|
| Tests | a round that came to the tests | red there, at the test of the ticket, or at the new tests |
| Browser | a round in which the step `walk` of the project ran | red there. Without that step there is no such row |
| Security | a push that was searched. The daily search of the main branch is none | something that was not there before |
| Second reader | `review.passed` or `review.returned` | returned |
| Proof | `proof.passed` or `proof.failed`, and no ticket that was only closed | failed |

One look counts once, however much it found. An agent uses tokens for it, so there it says how many for one look. A program and a person use none, and there it says nothing. A round writes `walked` into its
event when that step has run. Rounds of before did not, so "Browser" begins with the first one that does. What each of them costs and finds is there to see, and nothing is left out because of it: no check of Agenity
is skipped for having found nothing.

## Three numbers that are not the same

| Number | What it says |
|---|---|
| `tokens.again`, "Only read again" under Tokens | so much of the conversation came out of the memory of the model once more. Good work has that too |
| `tokens.lost`, "Went into dropped tickets" | so much went into tickets that nobody wanted in the end |
| `once`, "In one go" | so much went into no work that was done before |

## Where it lies

The one log is enough, and there is no new table and no step of the database. Two kinds are new: `work.traced` and `files.read`. The fold
(`internal/ledger/again.go`) keeps the parts as rows of the costs of a day, so that they come to the page on the same way as all others. All the numbers of this record (20, 35, 14 days, 5 tickets,
twice, three places) are limits that a person reads and changes under Rules ([ADR 0080](0080-nothing-that-steers-is-hard-coded.md)), for all projects or for one. What the lead hears about it is
a text there.

Who repairs whom is found in `internal/delivery/trace.go`. What the lead hears and which places are shut is in `internal/delivery/shut.go`, with its state in `rounds.json` beside the
breaker, so a start changes nothing. `agenity.write_ticket` asks at the door (`internal/mcpserver/tickets.go`), before anything is made or changed.

## What was not chosen

- **To ask the agent whether it does something again.** It does not know, and it has a reason to say no.
- **To stop a ticket that names no place.** It would stop the whole project for one folder. Whoever gives it out hears which places are shut, and decides.
- **To shut a place without a ticket.** Then nobody would know how it opens again. Where the Git server cannot make one the place stays open until it can.
- **To count the sprints of before anew.** Somebody has planned by these numbers.
- **To hold the person.** A move on the Board is their word, also there.

## Consequences

- A project that repairs itself has a lower velocity and a later end than before this record. That is the truth of it.
- A commit that names no ticket cannot be traced, and a bug that such a one has caused counts as new work. The number can be too good for that reason, and never too bad.
- "Build … anew" brings points, as it is no repair of lines. When its work is sent back after it was in, that is done again like everything else.
- An agent of another Agenity that takes a ticket by itself is asked at the door there.
