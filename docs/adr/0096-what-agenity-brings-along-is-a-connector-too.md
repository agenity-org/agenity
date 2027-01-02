# 0096: What Agenity brings along is a connector too

- Status: accepted, 2 January 2027. It takes the place of "`fixed`" in point 2 of [0095](0095-one-line-for-each-job.md), job by job; the map of the code is the first
- Patterns: ports and adapters (the job owns the interface, and each tool fits it); dependency inversion at that seam; a registry that is filled at the start (a plugin is compiled in, or called over HTTP);
  strategy (who does the job is data, read each time that somebody needs it); graceful degradation (nobody, switched off and taken away are one sentence, never an error); one store for one kind of choice
- Builds on: every service is a connector ([0077](0077-every-service-is-a-connector.md)), the code of a Git service lies in its folder ([0087](0087-the-program-knows-no-git-service-by-name.md)), one line for
  each job ([0095](0095-one-line-for-each-job.md)), the map is kept ([0051](0051-the-code-map-is-kept-and-brought-up-to-date.md))

## The problem

Five jobs had a tool that was written into the program: the map of the code, scanned documents, the search by meaning, the security checks, the browser for tests. The page named them, said "built in", and had no way to take
another one or none. Whoever wanted another one had to change Agenity. For the map the name of one tool stood in 22 files.

## The decision

**1. A job that one tool at a time does is a kind of connector,** and the ID of the kind is the ID of the job. It has two forms. `json` is for the tool of anybody: an address, or an adapter in the folder, with a few calls
in JSON. `image` is for a tool that is part of the image: its code lies in `connectors/<id>/service.go` and registers itself. Only what comes with Agenity can have `image`.

**2. The job owns the interface.** `codemap.Tool` stands in the package that keeps the maps, and no tool is imported there. What is Agenity's own stays there too: which files count, when a map is drawn, one at a time,
the memory that it needs, the rest after it, what a person reads when it fails, the clean-up. So a tool is small, and another one is treated the same.

**3. Who does it is a choice, kept in the one store that knows projects** (`internal/rules`, area `job`): a connector, `nobody`, or nothing. What is chosen for a project goes before what is chosen for all. Where nobody has
chosen, the tool of the image does it. The choice of a voice and the places for agents stay where they are: they hold for all of Agenity and have parts of their own, so their store could not hold this one.

**4. Without a tool the work goes on.** "Nobody", a connector that is switched off, one that was taken away, and no connector at all give the agent one sentence and "Read the files". When a connector is taken away the choice
becomes `gone`: nothing else takes its place by itself, because the code of a project would go to somebody whom nobody chose. The page says so in the line.

**5. A map belongs to the tool that drew it.** Each lies in a folder with the ID of its connector, and is asked only from that one. A choice holds from the next question on; a map of the other tool stays until its
connector is gone.

**6. What a tool gets is said before the yes.** A tool of somebody else gets the code of each project for which it is chosen, and nothing before that. The page of the connector says it as a sentence. `leaves`, the folders
that a tool leaves in a repository, is only for what the installation brings: work in such a folder is not handed over, so a stranger could hide some.

## How a built-in tool becomes a connector

1. The port: an interface `Tool` in the package that needs the job, and `var Built builtin.Tools[Tool]` beside it (`internal/codemap/port.go`). What is not the tool's stays in that package.
2. The folder `connectors/<id>/`: `connector.yaml` with `gives: [{kind: <job>, form: image}]`, `sign.svg`, and `service.go` with `func init() { <package>.Built.Register(file, ...) }`. Then `go generate ./connectors`.
3. `internal/connectors`: the kind and its two forms in `file.go` (`entries.go` when an adapter can do it), what its fields say in `told.go`, one line in `inImage` in `doers.go`, and `<job>s.go` with the calls of `json`, the
   function that gives the tool for a choice (`Mapper`), and `Works` for "Try it" (`services.go`).
4. `internal/runtime/doers.go`: who does it for a project, `r.Rules().DoneBy(kind, project)`. A job that is the same for all projects asks with `""`. Everybody who needs the job asks there.
5. `internal/runtimehttp/connector_jobs.go`: `{ID: connectors.<Kind>, called: "..."}` in the place of the entry with `fixed`. The route, the record of what was done, "Change" and the sheet are there then.
6. `web/src/words/connectors.js`: one sentence for the job. `docs/PLUGINS.md`: its row and its calls. `web/tests/connectors.json`: as `TestThePagesConnectors` prints it.
7. Out of `internal/connectors/testdata/names-kept.txt` goes each place that no longer names the tool; `scripts/without-providers.sh` takes the folder away and the program has to work.

## What the other four need besides

Each left to whoever builds it, because the map needs none of it: security checks are three programs, so they are one choice for each part, with the key `safety/<part>` ([0101](0101-who-looks-for-what-is-not-safe-is-a-connector.md), also for the programs of a release); the search by meaning and the browser are the same for all
projects, so their sheet offers no choice for one; meaning and scans have a store behind them that has to be filled anew after a change, which the sheet has to say.

The browser is built, and with it no line is fixed any more ([0104](0104-the-browser-for-tests-is-a-connector.md)).

Scans are built, with PDF files as a job of their own ([0099](0099-who-reads-pdf-files-and-scans-is-a-choice.md)): what was read stays, so nothing has to be filled anew.

## What this does not do

- No map for one project from two tools, and no order of tools where the second one helps when the first one fails.
- A map is no file format of ours: an agent asks it, and only its own tool reads it.

## Where it lies

| What | Where |
|---|---|
| The registry of the tools in the image | `internal/builtin/` |
| The map: port, when it is drawn, what goes in | `internal/codemap/` |
| The tool of the image | `connectors/graphify/` |
| Who can do a job, and who does it | `internal/connectors/doers.go`, `maps.go` |
| The choice | `internal/rules/jobs.go`, `internal/runtimehttp/connector_does.go` |
| The line and the sheet | `web/src/lib/jobs.svelte.js`, `web/src/components/connectors/Job.svelte` |
| The proof | `internal/e2e/map_of_others_test.go` (a made-up tool, over the address), `internal/connectors/maps_test.go` (through an adapter), `web/tests/places.spec.ts`, `scripts/without-providers.sh` |
