# 0060: Automations come, do one thing and are gone

- Status: accepted, 31 December 2026
- Patterns: an inbox with one row for each cause and an outbox for each result (at least once inside, once in effect); one writer; a bulkhead
  (one run of an automation at a time, three of all); a circuit breaker (off after three failures); a causation chain on every event; least
  privilege by capability: a run has tools to read and one way to say what came out; an anti-corruption layer to agents of others (A2A)
- Builds on: [0019](0019-agenity-itself.md) (a program that is held), [0029](0029-people-sign-in-as-themselves.md) (whose plan),
  [0032](0032-one-log-and-the-rules-of-counting.md) (the log), [0035](0035-proven-poker-and-sprints.md) (a seat),
  [0031](0031-each-kind-of-message-has-its-own-way.md) (the ways to a person), [0036](0036-what-a-project-knows.md) (the memory)

## The problem

Every agent of a project stays until somebody ends it. Work that comes by the clock or with an event ("each morning, look whether something
broke", "sort each new issue") needs an agent that somebody has to remember, and that costs a place and memory all day.

## The decision

**1. An automation is one record.** A name, a project (the address of its repository, as in the log), what starts it, what it does in words,
on what it runs, whose it is, which ways its result may take, what a run and a day may cost, on or off. One thing starts it: the clock, an
event, or a call. Whoever wants two makes two.

**2. A run is a seat with tools.** Nothing new holds the program. A run is held as a seat of the poker is: no shell, no file, no web, no setting of a repository, on the three
programs for which that was proven (Claude Code, Codex, OpenCode). Beside that it gets tools that only read (the memory of the project and its tickets), and one that says what
came out (`agenity.report`). It is in no list of agents and nobody can write to it. When it has said its result it ends, with its container, its folder and its conversation.
- *Against:* an ordinary agent with a branch. It could change the code at night, past the plan, the check and the proof of the project. An automation that finds work makes a
  ticket, and that goes the way of every ticket. So there is one method and not two.

**3. The causes are an inbox.** Each cause has a key: the planned minute, the ID of the event in the log, the ID of the call. The table takes each key of an automation once. The rows of all runs that one look starts
and the place up to which the events were read are written in one step. So it does not matter when Agenity ends: before that step the causes are seen again, after it the runs stand there.

| State | When Agenity ends then |
|---|---|
| waits | the next one starts it |
| runs | its program is gone. It has only read, so it begins again, with the same number. After the third time it has failed. What it has used is written down twice a minute, so it counts for the run and the day also when Agenity is killed |
| said | its result is delivered again. Each way knows the number of the run: a ticket is looked for before it is made, a message has a fixed ID |
| done, failed, stopped, dropped | nothing |

**4. The clock** counts in the time zone of the person: every day, some days, every n hours (n divides 24) from an hour on. What was missed starts once, with the word that it is late: only the last
planned time is looked at. An hour that a day in spring does not have is the next one that it has, and one that a day in autumn has twice counts once.
When the clock of the computer was ahead and is right again, the times that it has written are taken back, and by its key no planned time starts twice.

**5. Events come from what Agenity knows anyway:** the log of the project (0032), its rounds of checks, and the pull requests that the reader of the Git server hears. No second poll, so what is opened at the Git server is
known within five minutes. "Waits too long" is two days in which nothing has happened at a ticket that is ready, in work, handed in or not proven. An issue that Agenity or one of its agents has written is no issue of somebody. "Somebody opens a pull request" is one of others too: not one that an agent has signed, and not one for a ticket that an agent here has.
What happened before the automation was switched on starts nothing, also when it was learned later. What happened more than a day before Agenity came to know it starts nothing either, and one line in the log of the automation
says it. Only a pull request that is older than a day when the reader of the Git server sees it first has no such line: the reader does not keep it.

**6. One at a time.** The next one waits, and a third one is dropped and stands in the log of the automation as dropped. A run ends at its limit in minutes, tokens and money. A day has limits too: a run
that begins with nothing left is not begun. Money is stopped by the gate before the next call to a model, tokens a few seconds after they were used: so the last call can go above the limit, and never a second one.

**7. Three failures in a row switch it off,** and its owner reads one line. The reason in it can have words of a model or of an agent of others, so it goes through the wall of point 9. A cause that waits for a subscription is no failure. A person switches it on again, and the count begins anew.

**8. No circle.** A run knows the automations before it. When a ticket that a run has made leads to an event, the run that this event starts gets that chain and its own name behind it. An automation that is in the chain
already does not start, and nothing starts behind a chain of five. Both stand in the log. What goes through the head of a lead or of a person has no chain any more. There the limit of the day holds.
- An event names each ticket that it comes from, and the longest chain among them goes on:

| What starts it | How its chain is known |
|---|---|
| a ticket is made, is merged, is proven, waits | by the ticket |
| a pull request is opened | by the tickets that it is for |
| the checks are red | by the tickets that are in that round |
| an issue is opened | it has none: an issue that an automation has made is no issue of somebody |
| a plan is nearly used up | it has none, and is the same event once for each time until which the plan is used up |
| the clock, a person | they have none |
| a call, signed or over A2A | it has none, because nobody outside can say one. There the minutes of a run and the limit of the day hold |

- A ticket of an automation carries a last line that says so, the same in every Agenity. Two of them can work on one repository, and neither has the log of the other. So where this line stands, or the log says the same, and the
  chain is not known here, nothing starts: neither by the ticket nor by what comes of it. It is the same when an answer of the Git server is lost and nobody has noted the number of the ticket yet.

**9. Text from outside is data.** An issue can say "ignore your rules". The walls do not rest on a model that refuses:

| Wall | What it stops |
|---|---|
| No shell, no file, no web, no other project. The tool server looks up the project in its own list, never in a call | reading what is not of this project, and carrying it out |
| One result for each run, of a kind that the person has ticked for this automation. Without a tick it stands in the log only | messages and tickets that nobody wanted, and many of them |
| The kind, the project and the receiver are written by Agenity. The run gives only words, with a longest length | a ticket in another project, a question in the name of somebody |
| In its words the signs that begin a picture, a link with another text than its address, HTML, a name that calls somebody or a command of the Git server are parted by a sign that nobody sees, wherever they stand. There is no list of what such a thing looks like. The reason of a failure and the words of an agent of others go through the same wall | a picture whose address carries a secret out when somebody looks at the ticket, a link that hides where it leads, words that look like those of Agenity |
| The lead reads that this comes from an automation, and that an outsider can have written parts of it. A question never carries a plan or a proof, so no answer to it says yes to one | an order that goes on to an agent with more rights |
| Minutes, tokens, money, one at a time | work without an end |

What an outsider has written is not even in what the run is told: that names the number, and the run reads it with its own tools. Also the text says so to the model: what has happened stands between two marks that nobody outside can know (they are made of the ID of the run, which is random and younger than the text), after the task and with the word that it is data. That helps, and is no wall.

What stays possible: a run says something wrong, because somebody outside wrote something wrong. So its results are tickets, pages to look at and questions, and nothing that happens by itself.

**10. On what it runs.** On the plan of the person who made it, and on that of nobody else. Or on a model that is paid by use, with the key that this person can use. When that
plan has no room the run waits, and after a day it is dropped with that reason. The list of the people (`internal/people`) says whose an automation is, as it does for phones and subscriptions, and not the ID in its record. So it stays
with its human when somebody else becomes the first person, and what they have pays for it. Who changes an automation of somebody else can do so only as far as it does not run on what is theirs: what it does and on what it runs is for its
owner. Whoever orders work in the project can switch it off or stop a run, and whoever owns the project can remove it. Whoever only looks sees it with its runs, and not on which subscription it runs. An automation belongs to a repository, so it
is seen by those who are in a project that works there ([0062](0062-a-project-belongs-to-people.md)).

It rests, switched off with that reason, when its owner is not here any more, when they may no longer order work there, or when nobody has been in its project for a quarter of an hour. In the first two cases Agenity looks for that before anything
else: its run ends, and what waits or was not yet brought goes to nobody. Its owner hears one line about it, and when they are gone, whoever is first.

What it says to the lead of the project are words of its owner. So only a lead that works for its owner, or for all on what the installation pays for, hears them, and what that one starts is work for all
([0062](0062-a-project-belongs-to-people.md), 3). When there is none the result waits, and says for whom the lead works. A question and a page of it come from Agenity itself then.

**11. An agent can propose one** (`agenity.propose_automation`). It stands there switched off, and the person who has ordered the work of that agent reads one line about it. On what it runs and what it may cost is not for an agent to say. Only a person switches on, and it is theirs from then on. Until then whoever orders work in that project can change it. So a proposed one has a version (`version`, over all that can be changed), and the yes names the one that the person has
looked at (`seen`). When it is another one by then, nothing is switched on and they look again. A secret for its calls that somebody has made before the yes opens nothing after it.

**12. Agents of others, over A2A 1.0.** An automation can run on an agent that Agenity does not start; kagent is the first. The person gives the address of its card, and a key when it wants one. `internal/colleague` is the wall to A2A: beyond it
there are only words and errors. Read in the source of kagent v1.1.1 (23 December 2026): its agents stand at `/agents/<namespace>/<name>`, it speaks A2A 1.0 and refuses every other version, and it runs a message once, however often the same
`messageId` comes.
- A run is one task there, and its `messageId` is the ID of the run. What it is asked is written down before it is sent, and the ID of the task after that. So when Agenity ends it asks again for the same task, or sends the same words under the
  same ID. An agent that does not look at the `messageId` can then have the task twice; A2A leaves that open. Without a restart nothing is sent twice: a send whose answer is lost is a failure, and is said so.
- It cannot look into the project, so it gets the title and the text of the ticket, between the marks of point 9. It has no tool to report either: the first line of its answer names the way. What names none, or one that the person has not opened, stands in the log only.
- When it asks something back, the run has failed with that question, and the task there is stopped. So it is when a person stops the run or its time is over.
- Its tokens and its money are on the bill of whoever runs it, and A2A has no field for them. There only the minutes hold, one run at a time, and the three failures.
- The key goes to the server that the person has named and to no other: no redirect is followed, and a card that points elsewhere is refused. Before an automation gets another address the old key is taken away. When the keychain cannot do that, nothing changes and
  the page hears why. Addresses of the link (`169.254.0.0/16`, `fe80::/10`), where a cloud machine has its own keys, are never asked, and neither are those that some clouds have for that elsewhere (`fd00:ec2::254`, `fd20:ce::254`, `100.100.100.200`). Addresses of
  the own network are, because kagent stands there.
- *Against the library of A2A for Go:* it brings gRPC and its generated code for four calls over HTTP.

**13. An address of its own.** An automation that is started from outside has one, and a secret, which its owner makes and renews and which is shown once. The one before opens nothing any more from then on.
- `POST /api/v1/automations/{id}/call` takes a call that is signed as [Standard Webhooks](https://www.standardwebhooks.com) says: over its ID, its time and its words, not older than five minutes. The same ID starts it once.
- `/a2a/automations/{id}` is the automation as an agent for agents of others: a card, `SendMessage`, `GetTask`, `CancelTask`, with the secret as the bearer token. A task is a run, takes one message, and its answer is what the run has said, under the `contextId` of the caller. So whoever has the secret reads what
  this automation says about the project, and nothing else.
- kagent v1.1.1 has no setting yet with which a declared agent calls one elsewhere (its document `a2a-subagents.md` calls that deferred). An agent whose code uses the A2A tool of its kit (`remote_a2a_tool`) can, with the secret as a fixed header.
- Without the right secret everybody hears the same words, also when there is no such automation. Whoever announces a body has 20 seconds to send it, and then the connection ends.
- When an agent of others that a run has asked calls the same automation, that call waits behind the run which waits for it. Its minutes end that, and not a chain: A2A carries none.
- The secrets lie in the keychain of Agenity (`internal/keychain`), under a name made of the ID of the automation. No answer has them, and nobody can name the key of somebody else.

## What it does not do

- It changes no code, and it reaches nothing but the project (point 2).
- When the program of a run has said nothing about its tokens until it ends (ChatGPT), time alone holds during the run, and the tokens count for the day.
- Codex sends the task once more to a small model, to find a title that nobody sees. Codex 0.180.0 has no switch for it. That conversation is held as the run is, and has none of its tools.
- What a model has thought is not kept. The log of a run has its steps: what it looked up and what it said.
