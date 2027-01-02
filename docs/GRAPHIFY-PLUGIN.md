# The map of the code, and Graphify, which draws it (#725)

Agenity ships **Graphify** as the connector that draws the map of the code where nobody has chosen another one
([ADR 0096](adr/0096-what-agenity-brings-along-is-a-connector-too.md)): when an agent is spawned
into a git repo, the daemon builds a **code knowledge graph** of the agent's folder
and exposes it to the agent over MCP. The agent can ask "what calls this?",
"how do these two symbols connect?" — grounded structural answers about the
codebase without burning context re-reading files.

## What it does

- **Only in a repository.** The agent's folder or one above it has to hold `.git`.
  The person's home, a folder that holds it, and one that holds Agenity's own data
  never get a graph, and `.git` in the home does not count for the folders below it.
  The graph shows the agent's folder, also when the repo goes on above it. The rule:
  `GraphFolder` in `internal/runtime/git.go`.
- **It is kept, and a change goes into it.** What graphify has read stays in the daemon's state
  folder. The first build of a folder is a complete one. After a change graphify brings the graph up
  to date (`graphify update`), which reads only what changed. That loses a few links, so a
  complete build from what was read follows when 20 times as long as it takes has passed. Why, and
  what each costs: [ADR 0051](adr/0051-the-code-map-is-kept-and-brought-up-to-date.md).
- **When.** On the start of an agent, and behind the answer to an agent that asks (once a minute
  at most). Agents that start in one folder while its graph is built share that build. A folder in
  which no file of code changed (names, sizes, times) is not built again.
- **Beside the agents.** One build at a time, with at most two processes (`GRAPHIFY_MAX_WORKERS`), the
  lowest priority, and a pause after an update of five times as long as it took. When there is no
  memory for it beside the agents it waits: a build needs about 100 MiB and 0.3 MiB for each file of
  code, for some minutes. The 1 GiB that the chart gives by default is enough for some 2,000 files;
  above that raise `resources.limits.memory`. The kernel ends graphify first when memory runs out.
- **What goes in.** Only the project's code, listed by git (`git ls-files --others --exclude-standard`
  and `git check-attr`, in a git folder of the daemon's own, so nothing that an agent's repository
  names is started). Left out are what git ignores, `linguist-generated` and `linguist-vendored`,
  packages (`vendor/`, `node_modules/` and others), files that say at their top that a program made them,
  texts and data (Markdown, YAML and others), binary files, links, files above 2 MiB, and other repositories in
  a folder of this one unless `.gitmodules` names them. `-linguist-vendored` or `-linguist-generated` in
  `.gitattributes` brings a file back, and a `.graphifyignore` leaves more out. Above 20,000 files of
  code or 512 MiB there is no graph. The list: `internal/codemap/files.go`.
- **How.** The daemon runs `graphify update <copy> --no-cluster` (code-only: tree-sitter parse, **no
  LLM**) on a copy of these files that it removes again. The graph lies in the daemon's state folder,
  in `graphs/`, about 60 KB for each file with what graphify keeps. The graph of a folder that is gone is
  removed at the next start. The tool: `connectors/graphify/service.go`. What decides when it runs: `internal/codemap` (`Drawn.Draw`). Hook: `cmd/run.go`
  registers a spawn hook that fires per session in a goroutine; it never blocks the spawn.
  When the daemon ends, the build ends with it, and the next one goes on from what it had read.
- **When it does not work.** A build ends after 30 minutes. After a failure the next try comes after an
  hour, a day, a week, and from the second failure on only when a file has changed. The person reads
  the reason once, under "Events" (`code_map_missing`), until a graph was made again.
- **Per-agent scoping.** The query tools resolve the graph from the caller's own
  `cwd`, so an agent only ever reads the graph for the
  repo it was assigned (`mapForCaller` in `internal/mcpserver`).
- **Code-only, no database.** Graphify uses NetworkX + a `graph.json` file (no
  Neo4j/service). Nothing is written into the agent's repository. A `graphify-out/`
  there is of an earlier version and can be deleted.

## How an agent queries it (MCP tools)

Both are surfaced through Agenity's existing MCP server (the agent already
reaches it — no separate `.mcp.json` entry, and no loopback `graphify.serve`
that would be unreachable from inside the agent's own container):

- `agenity.graph_explain { node }` — explain a symbol/file and its immediate
  graph neighborhood (`graphify explain <node> --graph <path>`).
- `agenity.graph_path { from, to }` — shortest dependency path between two nodes
  (`graphify path <from> <to> --undirected --graph <path>`).

An answer says in `graph` from which time the graph is, and why it could not be renewed when
that is so. A name that several things have, or none, is an answer too: graphify lists what is
like it. One question is answered after the other, because each reads the whole graph.

An agent without a graph is told why: its folder is no git repository, the map
was turned off for it or for its project, the program is not installed, there is no code, the folder is too large, the
build failed or took too long, or the graph is being made, with how many files are read.
Nobody waits for it.

## Another one, or none

Connectors, "Code map", "Change": another tool, or nobody, for all projects or for the one in the filter. How to add a tool of
your own: [PLUGINS.md](PLUGINS.md#a-tool-of-your-own-for-a-job). Whoever starts an agent over the API leaves the map out for that
one with `no_map: true`. `disable_graphify`, the name of before, still does the same, also in an agent that an earlier version has saved.

## Implementation map

| Concern | Location |
|---|---|
| The tool: how the program is called | `connectors/graphify/service.go` |
| Which files, when, how long, with how much memory | `internal/codemap/{port,files,codemap,questions}.go` |
| Who draws it in a project | `internal/runtime/doers.go` (`MapTool`) |
| Build-on-spawn hook | `cmd/run.go` (spawn hook, `#725` block) |
| MCP tools + per-caller scoping | `internal/mcpserver/server.go` (`graph_explain`, `graph_path`, `mapForCaller`) |
| Opt-out flag plumbing | `internal/runtime/runtime.go`, `internal/runtimehttp/server.go` |
| Opt-out | `no_map` in `POST /api/v1/sessions` |
| Image dependency | `Containerfile` (`python3` + `graphifyy[sql,terraform]==0.9.139`, Apache-2.0) |

## Notes

- Build is **code-only** by design — Graphify's LLM-backed doc/media enrichment
  is intentionally not run on spawn (latency + cost). The structural code graph
  is what agents need for navigation.
- An agent that has just changed much sees that in the graph some minutes later. `graph` in each
  answer says from which time it is.
