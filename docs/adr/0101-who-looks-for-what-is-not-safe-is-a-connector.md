# 0101: Who looks for what is not safe is a connector

- Status: accepted, 2 January 2027. The security checks are the second job that follows [0096](0096-what-agenity-brings-along-is-a-connector-too.md). It takes the place of point 2 of
  [0046](0046-each-change-is-looked-through.md), "Three programs", where that names them; what is looked for, what stops a change and how long it may take stay as 0046 says
- Patterns: ports and adapters (one small interface, a tool is given files and says what it sees); dependency inversion at that seam; strategy for each part; scatter and gather (each part answers alone, one judge puts the
  answers together); bulkhead (a part that is away or breaks takes no other one along); fail safe where a tool is broken, graceful degradation where it is away; an anti-corruption layer for the answer of a tool of somebody else; for the
  programs of a release: pinning (trust on the yes of a person), and least privilege (the program runs only in the box of an accepted step)
- Builds on: each change is looked through ([0046](0046-each-change-is-looked-through.md)), one line for each job ([0095](0095-one-line-for-each-job.md)), a step with a key ([0059](0059-an-agent-asks-for-a-step-and-never-holds-its-key.md))

## The problem

Three programs looked each change through, and their names, the form of what they answer and the rules of one of them stood in `internal/safety`. Nobody could take another program, or switch one off, without a change of
Agenity. 0096 says how a job gets a choice, for a job that **one** tool does. These three do one job **together**: each looks for something else.

## The decision

**1. The job has parts, and each part has a choice of its own.** The parts are `library` (known vulnerabilities), `secret` (passwords and keys) and `code` (insecure code). The kind is one, `safety`. Its service says with
`looks_for` which part it does, so a tool that does two of them has two services. The choice stands in the store of 0096 under `safety/<part>`, for all projects or for one. This is the one addition to the way of 0096: a job
is called by its kind, or by its kind and its part (`Gift.Job`, `PartsOf`, `JobOf` in `internal/connectors/doers.go`). Everything else asks by that name and has no case for this kind.

**2. A tool says what it sees, and nothing else.** `safety.Tool` has two functions: which release it is, and what it finds in these files. Which files of a change are looked at, what is new, what somebody has set aside, what
stops a change, what becomes a ticket, and the sentence that an agent reads are Agenity's and the same for every tool. So another tool cannot let a change through that the one before would have stopped by judging more
mildly; it can only see less.

**3. How three answers become one.** Each part is asked by itself, all at the same time. Their findings go into one list, and one judge goes through it. A part without an answer is a gap with a reason, and never counts as "nothing found":

| The part | The round | Who hears of it |
|---|---|---|
| has answered | goes by what was found | the agent, when it stops |
| nobody does it: "Nobody", switched off, taken away, none connected | goes on | the log of the round, and the page of Security: "not counted, nobody looks for it" |
| is away: no answer, no account, too much asked | goes on | the person once, with what to look at |
| has broken, and has worked in this project before | is broken, and nothing is merged by it | the agent and the person |

A change is merged when no part has found something new and bad and none has broken. So a part that is switched off takes nothing away from the other two.

**4. What a tool has found belongs to that tool and its release.** Files are looked at once and remembered by their sum. What is remembered stands under the ID of the connector and the release of the tool and its rules. A new
choice, a new release and a changed connector have the files looked at again. The IDs of the three that come with Agenity are the names that they had, so what is remembered, the lists and the programs that lie there
already are found again after the update.

**5. What is the tool's lies in its folder:** which program and its sum, its arguments, its rules, its list of known vulnerabilities and where that comes from, how its answer reads, and which files and words it obeys in a project
and must not. That last point is checked by the contract test of each folder, because a file in a project could otherwise switch the search off.

**6. A tool of somebody else gets one call** with the files as JSON, over HTTP or through an adapter, and answers what it sees (`docs/PLUGINS.md`). What lacks a list is no answer. A file in the answer that nobody gave
makes it broken. The page says before the yes what goes there: for secrets that is every text of the project, with the passwords in it.

## The programs of a release go the same way

A step with a key (0059) could call two programs, Helm and crane. Their names, sums and three ready steps were written into `internal/steps`, and a registry of one provider was proposed to everybody. So:

**7. The kind `release` brings a program for steps.** Its service says what the program is called, from where it is fetched, with which sum, and which steps it proposes. Each program is a part of the job, with a
choice of its own under `release/<program>`, by the same lines of code as point 1. It is on from the start: with no choice the first connector that brings it does. What a step is, who accepts it, its box, its keys and its
way back stay as 0059 says. Where the work of a project goes is said by its steps, so the line "Released to" says that, and the choice of the programs stands on its sheet.

**8. A person accepts a step with the program that there is then.** Of a connector that somebody has added, the sum of the program is written into the step. When another connector is chosen, or the one that there was
brings another program, the sum differs, and the step runs again only after somebody has read and accepted it once more. Otherwise a program would get a key that nobody has given it. Programs that come with Agenity
have no such sum, so steps that were accepted before the update go on, and go on after each release, as before.

**9. The Git service of the project says which registry is proposed,** in `service: registry` of its connector, with one sentence on the key that it takes. Where it says none, the field is empty and a person fills it in.

| The program of a step | What happens |
|---|---|
| is brought and on | the step runs |
| "Nobody" was chosen, or its connector is switched off | the step can be accepted; an agent that asks for a run reads why there is none |
| nobody brings it any more | the same, and its choice ends with the last connector that brought it |
| is another one than at the yes | the same, until somebody accepts the step once more |

## What was weighed

- **Three kinds, one for each part.** Nothing would have been added to 0096. But the page would have three lines for what a person calls "security checks", and whoever adds such a tool three kinds to choose from.
- **One choice for the whole job.** It is simpler, and then nobody can take another tool for secrets alone, or switch off the one that is wrong in their project.
- **SARIF as the form of the answer.** Many such programs write it. But it has no list of the libraries that were looked at, no first version without the fault, and ten ways to say how bad something is. An adapter that turns
  SARIF into the answer is a page long; the other way round every reader here would have to know all of it.
- **The choice "used in this project" of 0077 for the programs of a release.** There a new connector is used nowhere until somebody ticks it. Every accepted step would have stopped with the update.
- **The ready steps as a kind of their own.** They are of no use without the program that they call, and with both in one folder no step is proposed that cannot run.

## What this does not do

- No two tools for one part, and none that helps when the first one is away.
- No choice of single rules. Who wants other rules adds a connector, or sets a finding aside as before.
- A tool of somebody else gets no older commits by itself: it gets their files as files, like all others.
- No steps of the release without a program: a command over ssh stays in `internal/steps`, because it needs nothing but what each box has.
- A Git service that an adapter speaks for cannot name its registry.

## Where it lies

| What | Where |
|---|---|
| The port, the parts, what is asked and what is answered | `internal/safety/tool.go` |
| Which files, what is remembered, the judge | `internal/safety/search.go`, `memory.go`, `judge.go` |
| How a program of a tool is fetched and run | `internal/safety/programs.go` |
| The tools of the image | `connectors/osv-scanner/`, `connectors/betterleaks/`, `connectors/opengrep/` |
| The licences of what a tool of the image brings along | its folder `licences/`, which `scripts/third-party-notices` reads |
| One of somebody else | `internal/connectors/searchers.go` |
| Who looks in a project | `internal/runtime/doers.go` |
| The programs of a release: who brings one, its sum, the steps that it proposes | `internal/connectors/releasers.go`, `connectors/crane/`, `connectors/helm/` |
| Which program a step was accepted with, and whether it is still that one | `internal/steps/tools.go` |
| The line and the sheet, a group for each part | `internal/runtimehttp/connector_jobs.go`, `web/src/components/connectors/Job.svelte` |
| The proof for a release | `internal/connectors/releasers_test.go`, `internal/steps/steps_test.go` (another program under the same name gets no key), `internal/runtimehttp/steps_test.go` (a made-up one, off for one project and on for another) |
| The proof | `internal/safety/standin/` (the contract that every tool has to meet, and made-up ones), `internal/connectors/searchers_test.go` (over the address and through an adapter), `cmd/rounds_linux_test.go` (a made-up one chosen for one project, and nobody), `web/tests/places.spec.ts`, `scripts/without-providers.sh` |
