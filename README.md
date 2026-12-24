# Agenity

[![release](https://img.shields.io/github/v/release/agenity-org/agenity)](https://github.com/agenity-org/agenity/releases)
[![license](https://img.shields.io/github/license/agenity-org/agenity)](LICENSE)

**A runtime and dashboard for teams of AI coding agents.** Start agents with roles, let them message each other, and steer the whole team from one screen. Open source, self-hosted, and not tied to one model.

> **The name.** Agenity was called *chepherd* until June 2026. The command and the settings answer to both names (`agenity` and `chepherd`, `AGENITY_*` and `CHEPHERD_*`). The data folders and the container names still carry the old one.

## What it does

- **Runs agents.** Each agent is a real command-line agent in its own terminal. With podman and the agent image (`make agent-image`), each one runs in its own container.
- **Gives them a team.** Agents have a team and a role, and get a briefing with their peers, their skills and the team's charter.
- **Lets them talk.** An agent sends a message to a peer with a tool call. The peer gets a short knock in its terminal, reads the task and answers. Messages follow the [A2A](https://a2a-protocol.org) protocol.
- **Shows it to you.** The dashboard has sessions, terminals, the team's transcript, a board and settings. Agents can ask for a person when they are stuck.
- **Connects hosts.** Agenity on different machines can find each other and exchange messages through a hub, with no inbound port open.

Agents that completed a full message round trip in the last test (June 2026): Claude Code, GitHub Copilot CLI, Gemini CLI, opencode, and `lean-coder`, a small agent of our own for free model tiers. See the [capability matrix](docs/AGENT-CAPABILITY-MATRIX.md) and [free agents](docs/FREE-AGENTS.md).

## Quick start

You need Linux with rootless [podman](https://podman.io), Node 22 to build the dashboard, and a signed-in Claude Code (`~/.claude`) or a key for another agent.

```bash
git clone https://github.com/agenity-org/agenity && cd agenity
(cd web && npm ci && npm run build)                    # the dashboard
podman build -t chepherd:latest -f Containerfile .     # the runtime
make agent-image                                       # the image agents run in; again after each update
scripts/start.sh
```

Agents can read and change everything in `~/repos`, the folder they work in.

Open <http://127.0.0.1:8083/app/> and paste the sign-in token:

```bash
podman exec chepherd cat /home/chepherd/.local/state/chepherd/auth.printed
```

The token does not expire. To replace it, delete that file and restart; the old token stops working:

```bash
podman exec chepherd rm /home/chepherd/.local/state/chepherd/auth.printed
scripts/stop.sh && scripts/start.sh
```

When Agenity stops or is replaced, the agents that ran come back at its next start, one after another, and Claude Code goes on with its conversation. Agenity sends them no message before somebody writes to them; Claude Code itself asks its model one word at every start. What an agent was working on stops; write to it to go on. Only a schedule that it has in Claude Code, as with `/loop 5m`, goes on by itself: then the agent works, and sends its whole conversation, without anybody writing to it. With the first message Claude Code sends the whole conversation from before to its model again, which can cost much. An agent that cannot come back is in the list with the reason. `agenity run --agents-come-back=false`, or `AGENITY_AGENTS_COME_BACK=false`, switches that off.

To install Agenity on Linux or macOS (13 or newer) without the images:

```bash
curl -fsSL https://raw.githubusercontent.com/agenity-org/agenity/main/web/public/install.sh | sh
agenity run
```

It prints the address of the dashboard and the file with the sign-in token. It stays in the foreground, and Ctrl-C ends it and its agents. A program that you build yourself contains the dashboard only with `go build -tags dashboard .`, after `npm ci && npm run build` in `web`; `agenity version` says whether it does.

Where Docker is running and podman is not used, build the image with `docker build -t chepherd-agent:latest -f Dockerfile.agent .`; agents do not start without it.

Without either, agents run directly on your machine, with your files and your sign-in, and are not separated from each other. Gemini, Qwen, opencode and Copilot agents then get their instructions and tools through the settings files in your home; Agenity adds its settings to yours, and keeps a copy of a file it has to replace beside it, as `<file>.before-agenity-<number>`.

## Status

Good for demos and internal use. Known limits:

- One shared sign-in token. There are no user accounts, roles or single sign-on. To use your own sign-in, put a gate in front and give the program `AGENITY_AUTH_MODE=none`. The gate has to pass `/healthz` on too. `scripts/start.sh` and `compose.yaml` do not pass that setting on: add it to the container's environment there. Agenity then checks nobody, so its ports must be reachable only through the gate.
- On Kubernetes no agent starts by default: Agenity then looks for an operator that is not built, and agents in pods of their own are not built either ([#653](https://github.com/agenity-org/agenity/issues/653)). What works is one Pod with the agents beside the daemon, not separated from it. Give that Pod's account no rights in the cluster, because the agents could use them too. Set `CHEPHERD_SPAWNER=podman-sidecar` and `CHEPHERD_MCP_URL=ws://127.0.0.1:9090/mcp/ws`, and use an image that also holds the agents' programs; ours does not.
- Private channels are not built ([#661](https://github.com/agenity-org/agenity/issues/661)).
- Messages between agents carry text only.
- The iOS and Android apps are pre-release.

[OpenOva](https://github.com/openova-io/openova/tree/main/products/agenity) packages Agenity for its platform and puts its own sign-in in front.

## Repository

| Path | What it is |
|---|---|
| `cmd/`, `internal/` | The runtime (Go): sessions, agent tools, A2A, storage |
| `cmd/chepherd-hub/` | The hub that connects hosts |
| `web/` | The dashboard (Astro, Svelte) |
| `relay/`, `mobile/` | The relay and the phone apps |
| `deploy/chart/` | A Helm chart |
| `docs/` | [Architecture](docs/V0.9.2-ARCHITECTURE.md), [protocol](docs/PROTOCOL.md), [design system](docs/DESIGN-SYSTEM.md), [code graph](docs/GRAPHIFY-PLUGIN.md) |

Run the tests with `go test -count=1 ./...`. The end-to-end tests also need podman and the agent image.

## License

MIT, see [LICENSE](LICENSE). Issues and pull requests are welcome.
