# 0103: How a project is built and tested comes from connectors

- Status: accepted, 2 January 2027. The language kits are the next job that follows [0096](0096-what-agenity-brings-along-is-a-connector-too.md), in parts as [0101](0101-who-looks-for-what-is-not-safe-is-a-connector.md) has it.
  What a round is, what its seven commands are and who may change them stay as [0030](0030-each-push-is-checked-in-a-round.md), [0039](0039-each-round-has-a-box-of-its-own.md) and [0049](0049-no-agent-weakens-its-own-judge.md) say
- Patterns: ports and adapters (`internal/kits` is the port, a folder in `connectors/` the adapter); dependency inversion at that seam; a registry that each folder enters by itself; strategy for each language; an anti-corruption
  layer for what a test tool writes (every report becomes the same few numbers); a declarative adapter for a language that nobody knew (a file, and no code); graceful degradation where nobody knows a language; a contract test
  for the open forms

## The problem

Agenity knew three languages. Their files, their versions, their tests, the hosts of their libraries and the reports of a dozen tools stood in `internal/delivery` and `internal/quality`, and so did the program that runs the
commands. Whoever had a project in another language could have it checked with its own commands, but Agenity began none, saw none of its tests, and its libraries came from hosts that were closed. Only a change of Agenity helped.

## The decision

**1. One kind, `kit`, and each language is a part of it.** The choice is stored under `kit/<language>`, for all projects or for one. Three kinds of part have the same port, because a project asks all of them the same questions:

| A part | What it brings | In the image |
|---|---|---|
| a language | how one recognises it, its tools with their versions, its hosts, its usual commands, its files with tests, its linters, and who reads its reports | web, Go, Python, Rust |
| a runner | the commands that a project has already in a file of its own | just, task |
| `commands` | the program that runs the commands of every project and fetches their tools | mise |

`make` is no connector: it belongs to the system, as a shell does ([PLUGINS.md](../PLUGINS.md#what-is-not-a-connector)).

**2. The rest of Agenity asks the set of a project.** `kits.Set` is what was chosen for this project, in a fixed order. A round, the judge, the search for tests, the scores and the beginning of a project are given that set. None of
them names a language or a tool. What stays with them is what holds for all: when a round runs, its box, its time and memory, what counts as a changed judge, and how numbers are compared.

**3. Each part is used from the start.** A language counts when a project has its files, and not when somebody ticks it. So nothing stops with the update, and a language that somebody adds works at once. Nobody has to choose
one; a person can switch it off, for all projects or for one. When two connectors know the same language, the one of the image goes first until somebody chooses.

**4. A language that nobody knew is a file.** `form: commands` in `connector.yaml` says all that a language brings, in words and without code: its files, its tools, its hosts, its commands and its reports. A report is read by
its form, and each form is one that many tools write:

| Form | What is read of it |
|---|---|
| `junit`, `tap` | how many tests ran, how many were red or left out, and the first error |
| `sarif` | how much a linter has found, and the first finding |
| `lcov`, `cobertura` | which lines the tests have run |
| `own` | the same, answered by the service of the connector or by its adapter: one call, `POST /read` |

What only code can say, such as how one test is run alone or how a program is broken to see whether a new test notices, a file cannot say. A new test in such a language is then not tried on a broken program, and the round says so.

**5. How several answers become one.** All languages of a project are asked, in the order web, Go, Python, Rust, and after them those that somebody has added. Findings of linters and tests are added up, each with the name of its
tool. Of two reports on the same lines the first counts. The first error that a person reads comes from a report when there is one, because a report knows where it happened, and otherwise from what the check has said.

**6. Hosts belong to a language.** A check may fetch from the hosts of each language that is on for the project, of the program that runs the commands, and of what the person has added. Nine of them were fixed in Agenity before.
Whoever switches Python off for a project closes the hosts of Python there, and a language that somebody adds opens its own, which the page names before the yes. Agenity does not close what a project seems not to need: many a
project in Go fetches a tool that is written for Node, and it would stop with the update.

**7. When nobody does it:**

| What is off | What happens |
|---|---|
| a language | the check still runs the commands that the project has in its own file. Agenity begins no project in it, sees none of its tests, counts nothing of its reports, and its hosts are closed |
| `commands` | no round begins. Tickets can be closed as in a project without a check, and the main branch is not guarded. Agents and people read one sentence: who runs the commands is chosen under Connectors |
| the folder of a connector is gone | the same, and a choice of it ends with it |

## What was weighed

- **Each language a kind of its own.** Then a person who adds one has to add a kind to Agenity first, which is the very thing to avoid.
- **One choice for all languages.** Nobody would be able to take another one for Go alone.
- **The reports as plugins of their own,** apart from the languages. A reader is of no use without the files and the packages that say where its report lies. Together they are added once.
- **Code in an adapter for everything that a language does.** The broken programs and the runs of one test need the files of a project many times in a round. Over an adapter with its limits that is slow, and it gives the whole
  code of a project to somebody else. So a file says it, or code in the image does.
- **The launcher as a file too.** What `commands` does is to write its own file with a lock, and to run in the box of a round. Nobody can describe that in a file. Another one needs a folder with code in the image today.
- **To read a language from the endings of its files.** A repository with three scripts would become a project in that language. The files at its top decide, as before.

## What this does not do

- It does not let a file name a fixed version for a whole team. The project itself says its versions, as before; the file says which one a new project begins with.
- It adds no language to the code map and to the search for secrets. Those are jobs of their own.
- Words that hold for every language stay in Agenity: which endings belong to sources, which folders are no code, and by which words one knows an error.

## Where it lies

| What | Where |
|---|---|
| The port, the set of a project, the open forms, a language that a file describes | `internal/kits/` |
| What is part of the image | `connectors/language-web/`, `language-go/`, `language-python/`, `language-rust/`, `runner-just/`, `runner-task/`, `mise/` |
| One that somebody adds, and its service | `internal/connectors/kits.go` |
| Which kits a project has | `internal/runtime/doers.go` |
| The rounds and the judge, which ask the set | `internal/delivery/` |
| The scores, which ask the set | `internal/quality/` |
| The line and the sheet | `internal/runtimehttp/connector_jobs.go`, `web/src/components/connectors/Job.svelte` |
| The proof | `internal/kits/own_test.go` (the open forms and a described language), `internal/connectors/kits_test.go` (a made-up one over a file, an address and an adapter), `internal/delivery/own_kit_linux_test.go` (a round in a made-up language, on and off, and a round with a made-up program for the commands, each beside Agenity and in a box), `internal/mcpserver/kits_test.go` and `internal/runtimehttp/kits_test.go` (on in one project and off in another), `scripts/without-providers.sh` |
