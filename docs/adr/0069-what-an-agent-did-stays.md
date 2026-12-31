# 0069: What an agent did is one page while it works and after its end, and who did what is one log

- Status: accepted, 1 January 2027
- Patterns: anti-corruption layer (the record of each program becomes one form of steps); a short copy for the page beside the raw record, which has
  the last word; at-least-once reading with a mark, and one row for each agent (idempotent); server-sent events from memory, no broker; append-only
  records; one table for all routes that says which act is a record
- Builds on: [0010](0010-a-shift-hands-over-by-ticket-and-note.md) (hand-over), [0041](0041-agenity-talks-with-a-program-and-does-not-read-its-screen.md)
  (the conversations of Agenity with a program), [0060](0060-automations-come-do-one-thing-and-are-gone.md) (automations),
  [0062](0062-a-project-belongs-to-people.md) (who may read what), [0064](0064-a-page-for-each-reason.md) (the pages)

## The problem

Who wanted to know what an agent does had to read its terminal. Each program writes there in its own way, several at once do not fit on a screen, and
whoever comes later sees the last page only. When an agent was deleted, or handed over to the next one, all of it was gone from the page, though its
program had written it down. What came by the clock or with an event had no page at all. And who stopped an agent, let somebody in or answered a
question stood nowhere.

## The decision

**1. What an agent did is a row of steps, in one form for every program.** A step is short: when, what kind (it was told, it thought, it read, it
called, it made, it said, it gave to another one, it asked, it was interrupted), of what (a file, a ticket, a command, a tool, ...), a title in a few
words, a second line, how often, and whether it worked where that is known. The page never knows on which program an agent runs. Package
`internal/history` makes the steps:

| Who works | Its steps come from |
|---|---|
| Claude Code | the conversation that it writes as a file |
| OpenCode, Codex and every other program that Agenity talks with | the conversation that Agenity keeps of it (0041) |
| An automation | what its run called |
| An agent in kagent or elsewhere (A2A) | what it sends: what it calls and what came back. What it thinks it does not send, and the page shows nothing for it |
| A program with neither | nothing. The page says so, and leads to its terminal |

What is not in the record is not shown, and nothing is guessed: a program that does not say what it thinks has no thoughts here.

**2. The steps are made while the agent works, and stay.** The daemon reads what is new in each record, each second while somebody looks and each
minute else, and once more before an agent is stopped or goes. It notes how far it has read, so the next Agenity goes on there, and reading something
twice changes nothing. An agent has one row for the lists and one with its steps, packed; 2,000 steps are kept, about 0.1 MB. Of a
longer one the oldest that it read and thought make room first, and the page says how many are only in the raw record. The ID of the agent is the same before and after its end, so its address is too.

**3. The raw record stays where its program wrote it.** It is not copied into the database. The page gives it on a tap, as far as it still lies there,
at most its last 8 MB, and that somebody has read it is a record.

**4. One page for an agent, at work or gone.** Who ordered it, on what it runs and on whose subscription, its tickets, tokens and time; what it did, what
it made and what it called; whom it took over from and who went on. While it works there are also its terminal, "Change" (another model or program goes
on, 0010), "Interrupt", and the field at the bottom speaks to it. Interrupt is what Esc does in its terminal: it stops the present step, and the
agent waits for the next word. Who may give it work may do that.

**5. Team shows who works at this moment in three ways,** as steps, as terminals or as a list, and remembers the one that a person took last. Beside it
stand the agents with their subscriptions, what comes by the clock, what comes with an event, the agents of others, and the finished ones, which are
found by project, person, kind, time and by words of what they did.

**6. Who did what is one log.** People, agents and Agenity itself stand in it, each as a sentence, with a search, three lists and a table to take away.
What happened to the work is read from the ledger, where it stands already, and nothing is written twice. All else a person changes comes over a
route, so it is written down in one place for all routes (`internal/runtimehttp/deeds.go`): a table says the sentence for each route, and a second one
says for every other route why it is no record. A test names each new route that is in neither. A record names what was changed and never the words of a
message, a key or a password.

**7. Words that were for one person alone are in no step.** When an agent was told something that is for one person ([0029](0029-people-sign-in-as-themselves.md)), the step says that there was
something, and so does its answer: until the agent has given it or its turn is over, also when a message for everybody comes between. A message of which
nobody knows who may read it counts as one for a person alone. Lines that look like a password or a key are taken out before anything is written (`internal/credential`).

**8. Rights.** What was done in a project is read by who may read its history ([0062](0062-a-project-belongs-to-people.md)). Whoever may not see a
project gets the answer of something that is not there, in every list, for every ID and in the stream, and nothing leads to it.

| Route | Project | Needs |
|---|---|---|
| `GET /api/v1/history`, `/records`, `/records/export`, `/steps/stream` | the one asked for, or all in which they read along | `history.read` |
| `GET /api/v1/history/{id}`, `/history/{id}/raw` | that of the agent | `history.read` |
| `GET /api/v1/records/storage` | none: it counts over all of them | whoever runs this Agenity |
| `POST /api/v1/sessions/{name}/interrupt` | that of the agent | `work.order` |

- An agent that works for several projects at once, and an act that is about several, is read by who may read all of them.
- What belongs to no project is seen by the first person. An agent of one's own without a project, and what one did oneself in none, each person
  finds too. What somebody talks about with Agenity itself is theirs alone.
- An agent that has read a document which not everybody may open has a mark with the persons who may
  ([0029](0029-people-sign-in-as-themselves.md), 6d). Its past has the same one. The others see that it is or was there, its
  program, its tickets and its tokens, and who reads the rest. No step goes to them, live or later, nor the raw record, and a
  search does not say that the words were found. That holds for all of it, also for what it did before: no program can tell in
  which sentence the document is.
- **An agent that goes to another project leaves its past where it was.** What it did up to then ends there as "Went to another project" with an ID of
  its own (`<id>.<time>`), and leads to where it went for those who read along there too. Under its own ID it begins anew. The record of its program
  holds both, so where several people use this Agenity nobody takes that out.
- Calls to the interfaces of this Agenity from outside carry no project, so they stand in the log only where one person uses it.

## Measured

With 1,000 finished agents of 302 steps each and 50,000 events in the ledger, on one build machine: the database holds 8.3 KB for each agent; the list
of the finished ones comes in 2 to 6 ms, a search in it in 2 to 5 ms, one agent with its steps in 1 to 6 ms; the log comes in 4 to 10 ms, a search in it
in 21 to 102 ms.
`internal/runtimehttp/history_test.go` measures it again with each run and fails when one of them takes longer than 300 ms.

## What we decided against

- *To keep the raw records in the database.* One agent writes some 15 MB in a day of work, and nobody reads them twice. The steps are what one looks for.
- *To make the steps when somebody opens a finished agent.* Then they are gone with the record of the program, and nothing can be found by its words.
- *A stream of events over a broker.* One process has all agents and all browsers, and a browser that comes back asks for the newest steps again.
- *A page of its own for finished agents.* Then the same agent has two pages, and a link that somebody sent is dead as soon as it ends.
- *To write every request down.* A log with each look into a page hides the acts. What only reads is no record, but for the raw record and the table that
  somebody takes away.
- *To delete or to move raw records by their age.* Agenity did not write them, and cannot say yet for every place that they lie there alone. The page
  says how much lies where. A rule for their age needs a decision of its own.

## What follows

- A new route that changes something needs one line in `deeds.go`, and every new one a line in `whose_project.go` (0062), else a test is red.
- A new program needs nothing here when Agenity talks with it. One that writes a file of its own needs a reader beside that of Claude Code
  (`internal/history/reads.go`).
- What agents did before this version is not here: nobody wrote it down in this form.
