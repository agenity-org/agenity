# 0082: The Board shows the whole way of a ticket

- Status: accepted, 1 January 2027. It adds to [0064](0064-a-page-for-each-reason.md) (what Pipeline, Estimate and Places show)
- Patterns: event sourcing (a release is an event of the project, and "released" is read from it); an idempotent append (the ID of a release comes from its run or its
  tag, so it can be told again); an overlay of what goes on now beside a log of what has happened; an optional interface at the seam to the Git server (`tagged`);
  progressive disclosure (a sign in the row, the whole in the sheet); planning poker with cards face down against anchoring
- Builds on: the log of a project ([0032](0032-one-log-and-the-rules-of-counting.md)), what makes a change safe ([0046](0046-each-change-is-looked-through.md)), trying in a box
  ([0052](0052-an-agent-tries-in-a-box.md)) and steps with a key ([0059](0059-an-agent-asks-for-a-step-and-never-holds-its-key.md))

## The problem

The Pipeline had five steps and ended at "proven". Whether a change is safe, whether its work ran anywhere before the push, and whether anybody outside has it, stood at three
other places or nowhere. The numbers of the agents stood open before the person had thought. And where each part of the work runs was spread over three parts of a page.

## The decision

**1. Eight steps, the same for every ticket:** built, checks, security, second reader, merged, test place, proven, released. The row has a sign for each, and a tap opens the
sheet of the ticket at that step: its times, its round, what was found, its tries, its release. A step has an address (`#/ticket/8/safe`).

**2. Nothing is shown that is not measured.** A step has one of these: done, goes on, waits, asks for a yes, stopped, or nothing yet. When the project has no such step it says so in two
words, as "no release yet". So a project whose first push was never checked says "no checks yet" although it has a command for it, and turns with its first round. The same holds for
its first pull request.

| Step | What says it |
|---|---|
| Security | the step "safe" of the round of that commit: passwords and keys, libraries, unsafe code. Red stops the merge, as before |
| Test place | a try of an agent (`box.used`, with how the last one ended), and the box that runs one now |
| Released | a step with a key that ended well, or a new tag of the repository |

**3. What goes out is counted, and nobody guesses it.** A release is a commit. Its tickets are those that the commits since the last release of the same way name, by their number or by
that of their pull request, and that are in the main branch. Somebody who asks for a step for a ticket has that one in it too. The log has `deploy.done` with the run or the tag, the commit
and the tickets. Who takes the step back takes its tickets back with it (`deploy.restored`). A tag on a commit that is older than the last release by tag releases nothing. The first look at a repository writes
its newest 20 tags with the time that they have. When Agenity ended in between, the next release has what was missed. With several steps to several places the first one that has the ticket counts.

**4. What goes on is no event.** A round, a try and a run that wait or run stand in their own queues already. `internal/runtimehttp/way.go` lays them over the steps of each
card, and `Rounds.OnNews` tells the page when one begins, goes on or ends. So each step turns by itself, and the log holds only what has happened.

**5. One row above the Pipeline** says where code, checks, test place and release are now. Each leads to its job in Connectors.

**6. The cards of the agents lie face down** until the person has chosen a card or has turned them over. Then all numbers and reasons stand there, with the person's beside them, and one tap takes the number of
the agents, takes the own one, or puts the cards face down again. Agents who agree go on sizing a ticket without a person ([0015](0015-who-does-what-and-how-far-it-is.md)), so nobody waits for the game: a
second list has the tickets that only agents have sized. Where no agent has said anything a tap on a number counts at once.

**7. Places is one table** (since [0095](0095-one-line-for-each-job.md) it is one with Connectors). Each part of the work has a line: where it is now, and what else can be chosen. A choice leads to the one place where it is set and sets nothing itself. All names come from what is connected, and the
program knows none. What is set on this page opens in its line.

## What this does not do

- "Second reader" turns for the tickets that the rules name. Since [0085](0085-what-is-costly-is-read-a-second-time.md) somebody reads those, and the others have a dash there.
- Security has no line for an image, because no round looks into one.
- Agents do not play again by "Once more". They do when the text of the ticket has changed.

## Where it lies

| What | Where |
|---|---|
| The steps and what a card is at | `internal/ledger/onway.go`, `web/src/lib/backlog.js` (`standsAt`) |
| A release and its tickets | `internal/ledger/release.go`, `internal/board/release.go`, `cmd/releases.go`, `internal/delivery/releases.go` (tags, and the numbers in commits) |
| What goes on now | `internal/runtimehttp/way.go`, `Rounds.OnNews` |
| The page | `web/src/components/board/` (`Pipeline`, `Way`, `StepSign`, `WhereRuns`, `Play`, `Said`), `web/src/components/connectors/` ([0095](0095-one-line-for-each-job.md)) |
| The proof | `web/tests/way-program.spec.ts`: one ticket goes the whole way with the real program, its page loaded once. `web/tests/pipeline.spec.ts`, `places.spec.ts` |
