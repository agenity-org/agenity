# Graphify code-graph plugin (#725)

Agenity ships **Graphify** as a default-on plugin: when an agent is spawned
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
- **One build at a time.** graphify uses every processor. Agents that start in one
  folder while its graph is built share that build. A folder in which no file changed
  (names, sizes, times) is not built again. When one did, a build takes about as long
  as the first: graphify's cache spares only the parsing. It begins without the graph
  from before, or graphify would add all its links to the new one. The 90 seconds of a
  build do not count the waiting. After a build that took longer there is no other
  one until a file changes.
- **Build-on-spawn.** On a spawn the daemon runs `graphify update <copy>
  --no-cluster` (code-only: tree-sitter parse, **no LLM**, fast) on a copy of the
  repo's files that it removes again. The graph lies in the daemon's state folder,
  in `graphs/`. A link in the repo that leads out of it is left out, and so is a
  file above 2 MiB; above 512 MiB in all, or 20,000 files, there is no graph. Wrapper: `internal/graphify`
  (`Client.BuildCodeOnly`). Hook: `cmd/run.go` registers a spawn hook that fires
  per session in a goroutine; failures log to stderr and never block the spawn.
  When the daemon ends, the build ends with it, and a copy that a killed daemon left
  is removed at the next start.
- **Per-agent scoping.** The query tools resolve the graph from the caller's own
  `cwd`, so an agent only ever reads the graph for the
  repo it was assigned (`graphPathForCaller` in `internal/mcpserver`).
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
  (`graphify path <from> <to> --graph <path>`).

An agent without a graph is told why: its folder is no git repository, the plugin
was turned off for it, graphify is not installed, the folder is too large, the build
failed or took too long, or the graph is being made.

## Opting out

Default is **on**. Operators opt out **per launch** via the spawn wizard's
**Plugins** toggle ("Graphify code-graph plugin"). The flag threads end-to-end:

```
wizard checkbox (graphifyEnabled)
  → POST /api/v1/sessions { disable_graphify: !graphifyEnabled }
  → SpawnSpec.DisableGraphify
  → SessionInfo.GraphifyDisabled
  → spawn-hook gate (skips the build when set)
```

Backend: PR #727. Whoever starts an agent over the API leaves it out with `disable_graphify: true`.

## Implementation map

| Concern | Location |
|---|---|
| CLI wrapper (build / explain / path) | `internal/graphify/{graphify,query,serve}.go` |
| Build-on-spawn hook | `cmd/run.go` (spawn hook, `#725` block) |
| MCP tools + per-caller scoping | `internal/mcpserver/server.go` (`graph_explain`, `graph_path`, `graphPathForCaller`) |
| Opt-out flag plumbing | `internal/runtime/runtime.go`, `internal/runtimehttp/server.go` |
| Opt-out | `disable_graphify` in `POST /api/v1/sessions` |
| Image dependency | `Containerfile` (`python3` + `graphifyy==0.8.35`) |

## Notes

- Build is **code-only** by design — Graphify's LLM-backed doc/media enrichment
  is intentionally not run on spawn (latency + cost). The structural code graph
  is what agents need for navigation.
- The graph is brought up to date on a spawn, so it reflects the repo state the
  agent starts from.
