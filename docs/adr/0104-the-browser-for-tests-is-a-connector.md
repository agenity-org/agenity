# 0104: The browser for tests is a connector

- Status: accepted, 2 January 2027. It follows [0096](0096-what-agenity-brings-along-is-a-connector-too.md) for the last job that was fixed, and amends points 1, 2, 7 and 8 of [0058](0058-a-browser-for-the-checks.md): how a browser is fetched, kept and shown to a box stays, whose browser it is does not stand in the program any more
- Patterns: ports and adapters, the port in the package that fetches (dependency inversion); strategy, read at each round; anti-corruption layer (what a tool names is looked at before anything is fetched); least privilege (a tool names files, it writes none); graceful degradation with a reason; the tool of the image as the default
- Builds on: one line for each job ([0095](0095-one-line-for-each-job.md)), a round has a box of its own ([0039](0039-each-round-has-a-box-of-its-own.md))

## The problem

Tests that open a page drive a browser that belongs to the version of their own tool. Agenity knew one such tool, Playwright: its lock files, its hosts, its variables and what its tests say stood in five packages. The page said
"Built in", with no way to change it. Whoever tests with another tool had no browser, and whoever may not reach those hosts could not name a copy of their own.

## The decision

**1. A tool says which files, Agenity does the rest.** The kind is `browser`. What can be written down stands in the file of the connector: which files of a project name the version and with which words, below which addresses the
files lie, which variables the tests get, and what the tests say when something is missing. One question is left, and the port has just that one: which files is the browser of this version, for this processor. For the tool of the
image it is a Go function in `connectors/playwright/`, for everybody else one call, `POST /files`.

**2. What can do harm stays here.** Agenity fetches, unpacks, counts, keeps, cleans up and shows it to a box read-only, the same for each tool. It fetches only below the addresses of the file, also when one sends on, and a person has
read them before their yes. An address without TLS needs a sha256 from the tool. The limits hold for each tool: 1 GB for a file, 20 files, 4 GB unpacked, 15 minutes, 30 days without use, and the room on the disk.

**3. One tool for all projects, and a project can go without.** The sheet offers all tools when no project is in the filter, and for one project "As in all projects" and "Nobody". A browser is fetched once for all who ask.

**4. Nobody has it, and the tests need it: nobody knows, and it says why.** The round is not red. It says in one sentence who was chosen and why there is no browser, and nothing is merged on it. An agent reads the same sentence when it
runs the walk itself. When the files of a project are made for a tool that is there and was not chosen, the sentence names it.

**5. Who asks where.** A round asks the daemon. An agent in the folder of a project asks it too, with its own key, by `GET /browsers`: it hears who has the browser of its project, and for a tool of somebody else also the files, because
only the daemon has that one's address and account. What the agent fetches itself lies in its own cache, as before. When the daemon does not answer, the tool of the image does it, and a line says so.

**6. Words of a person are patterns that end in linear time.** They are regular expressions of Go (RE2), so no file of a project can hold up a round with them.

## What goes on as it was

| | |
|---|---|
| What was fetched before the update | It lies under the same name, `playwright-<version>-<processor>`. Nothing is fetched anew |
| The choice | Nobody has chosen, so the tool of the image does it, for the same lock files, hosts and variables |
| Limits, room, clean-up, the display, the walls | The same code, now for each tool |
| A browser of another tool | It lies beside, with the sum of its connector in its name. So a new version of the connector does not take what the old one named |

## What was decided against

- **Several tools at once, each found by its own files.** It would be possible: the files say who is meant. But then a job would have a list and not a choice, unlike all others, and two tools could both mean one file. A project that
  needs another one reads which.
- **The tool fetches the files itself.** Then each tool has limits, a disk and a clean-up of its own, and whoever writes one has to get all of them right.
- **A program of the tool in the box.** It would run beside the change, and the box would need its hosts.
- **Only a template for the addresses, without a question.** The tool of the image cannot do that: which browser belongs to a version stands in its package.

## What the way of 0096 did not have

Nothing. Since this job has a choice no line is fixed any more, so `fixed` and its words are gone from `connector_jobs.go` and from the page.

## What this does not do

- Where the system lacks a library the tool can only say what to type. The libraries and the display come from the image (0058, point 3).
- The daemon fetches the files directly, as it always did, and as it does with the programs of a step ([0101](0101-who-looks-for-what-is-not-safe-is-a-connector.md)). The question to the tool goes the way out of [0091](0091-what-a-person-connects-has-a-way-out.md). So where the network is closed somebody opens it for the hosts of `from`.
- After a change the browser of the old tool stays until nobody has used it for 30 days.

## Where it lies

| What | Where |
|---|---|
| The port, and who has it | `internal/browsers/port.go` |
| To fetch, keep and clean up | `internal/browsers/browsers.go` |
| The tool of the image | `connectors/playwright/` |
| Those of somebody else, "Try it" | `internal/connectors/browsers.go` |
| What a round, and whoever works in the folder, does with it | `internal/delivery/browser.go`, `by_hand.go` |
| What an agent asks the daemon | `internal/mcpserver/browsers.go`, `cmd/who_browses.go` |
| The proof | `internal/browsers/browserstest/` (a tool that nobody here knows), `internal/e2e/browser_of_others_test.go`, `web/tests/places.spec.ts`, `scripts/without-providers.sh` |
