# Architecture of Agenity

This is what the code of version 0.20.0 does (December 2026), written for a developer or operator who is new to it. The older
[V0.9.2-ARCHITECTURE.md](V0.9.2-ARCHITECTURE.md) is the design of June 2026, and parts of it were never built. Where the two disagree, this
document describes the code. Its sections 2, 5, 22 and 23 (ideas), 6 (A2A methods) and 19 (hub) still help.

## 1. What it is

Agenity runs a team of AI coding agents and shows them on one screen. Each agent is an ordinary command-line program (Claude Code, Gemini
CLI, opencode and others) in its own terminal. One Go program, the *daemon*, starts the agents, holds their terminals, passes messages
between them and serves the dashboard. Everything one daemon runs is one workspace. An agent runs beside the daemon, or on another
computer, from where it calls home.

```mermaid
flowchart LR
  person([Person]) --> dash[Dashboard in the browser]
  dash -- "HTTP, WebSocket :8080" --> daemon
  subgraph host[One machine or one Pod]
    daemon[Daemon]
    agents[Agents]
    daemon -- "a terminal for each" --> agents
    agents -- "tools (MCP)" --> daemon
    daemon --> files[(SQLite, vault, agent homes)]
  end
  agents --> models[Model vendors]
  daemon --> git[Git hosts]
  far["Agents on other computers (Kubernetes)"] -- "one line for all" --> daemon
  daemon -. "optional" .-> hub[Hub]
  other[Agenity of somebody else] -.-> hub
```

**Words.** *MCP*: the protocol by which an agent's program calls tools. *A2A*: an open protocol for messages between agents; a message is a
*task* there, and a *card* describes an agent. *Knock*: the line that tells an agent that a message waits. *Canon*: the text that all agents
of a team get. *STUN* and *TURN*: they connect two machines behind routers; TURN also carries the traffic.

## 2. The parts

| Part | Where | State |
|---|---|---|
| Daemon | `cmd/run.go` | Built and used: `agenity run` |
| Runtime: agents, teams, secrets | `internal/runtime/` | Built and used |
| Conversations with programs | `internal/drive/` | Built, used for OpenCode ([ADR 0041](adr/0041-agenity-talks-with-a-program-and-does-not-read-its-screen.md)). The daemon talks with the program over ACP: nothing is typed, and no screen is read |
| Terminals | `internal/ptyhost/session/` | Built and used. The daemon holds the terminal of every agent |
| Registers: programs, sources of models, places, voices, Git servers | `internal/register/`, the shipped entries in `internal/register/shipped/` | Built and used ([ADR 0002](adr/0002-registers-instead-of-lists-in-the-code.md)) |
| Connectors: the services that Agenity works with, and the adapters of those with a form of their own | `connectors/` (one folder each), `internal/connectors/`, `internal/delivery/adapters.go`, `web/src/components/connectors/` | Built ([ADR 0077](adr/0077-every-service-is-a-connector.md), [ADR 0088](adr/0088-a-maker-of-models-brings-all-of-its-own.md) for the makers of models, [how to write one](PLUGINS.md)). Models, voices, places, Git servers and agents of others are used; a sign-in, tools, documents and events can be connected and tried |
| The way out: a small program in a Pod of its own that carries the calls of Agenity to what a person has connected, where the network of a cluster is closed | `internal/wayout/`, `connectors/kubernetes/pods/proved.go`, `cmd/wayout.go` | Built, off by default ([ADR 0091](adr/0091-what-a-person-connects-has-a-way-out.md)). Tried with stand-ins; point 16 of `scripts/real-cluster.sh` is for a real cluster |
| The sign-in at a service that a person connects | `internal/connectors/there/` (the protocol), `internal/connectors/there.go` (the calls with such an account), `internal/signedin/` (what is kept, renewed and ended), `internal/runtimehttp/there.go` | Built ([ADR 0090](adr/0090-a-person-signs-in-at-the-service.md)) for tools, documents, agents of others, voices and places |
| The connection of an agent in a container of its own to the maker of its model, where the network is closed | `internal/wayout/maker.go`, `internal/runtime/maker_way.go`, `signers_there.go`; the hosts: `connectors/*/connector.yaml` | Built ([ADR 0092](adr/0092-an-agent-reaches-the-maker-of-its-model.md)). Tried with the real programs and made-up makers; point 17 of `scripts/real-cluster.sh` is for a real cluster |
| Setup: subscriptions, Git accounts, places, voice | `web/src/components/setup/`, `internal/runtimehttp/setup.go`, `internal/runtime/setup.go` | Built and used, before the first agent and in the settings |
| Talking aloud: the choice, the calls to who listens and speaks, and the programs that Agenity starts for itself | `internal/runtime/voice.go`, `internal/speech/`, `internal/runtime/programs.go` | Built ([ADR 0006](adr/0006-voices-to-choose-from.md)). The program of the small voice was tried outside of a container only |
| The way of the agents to their models; the plan of a lead | `internal/mcpserver/model_gate.go`, `internal/runtime/model_gate.go`, `internal/runtime/plan.go` | Built and used ([ADR 0003](adr/0003-a-lead-decides-a-person-approves-once.md)) |
| Claude accounts, and the window in which a person signs in to one | `internal/runtime/claude_accounts.go`, `claude_login.go` | Built and used ([ADR 0005](adr/0005-only-claude-code-signs-in-to-claude.md)) |
| People: who they are, the links that let somebody in, their sessions; the check of a company's sign-in; who may call which route | `internal/people/`, `internal/auth/oidc.go`, `internal/runtimehttp/who_asks.go` | Built, tried with a stand-in for the sign-in of a company, not with a real one ([ADR 0029](adr/0029-people-sign-in-as-themselves.md)) |
| Who is in which project and what they may do there; whose the files and the Git accounts of a project are | `internal/rights/`, `internal/runtimehttp/whose_project.go`, `project_people.go`, `internal/runtime/whose_files.go`, `whose_accounts.go`, `gitea_rights.go` | Built ([ADR 0062](adr/0062-a-project-belongs-to-people.md)) |
| Single sign-on without a gate: the service that the first person has connected, a try before it is used, sessions that go on as long as it says so, and the people and groups that it sends | `internal/signin/`, `internal/auth/client.go`, `internal/people/{service,sent}.go`, `internal/scim/`, `web/src/components/connectors/SignIn.svelte` | Built, tried with a service made for the tests, not with a real one. A list of people is not built yet ([ADR 0084](adr/0084-single-sign-on-is-a-connector.md)) |
| Users, groups and roles: who has which role, where and until when; the page for it | `internal/rights/`, `internal/people/prepared.go`, `internal/runtimehttp/access*.go`, `web/src/components/users/` | Built, groups of a sign-in tried with a stand-in ([ADR 0076](adr/0076-users-groups-and-roles.md)) |
| The address where phones and the Agenities of others come straight to this one | `internal/rooms/front.go`, `cmd/direct.go` | Built, tried on one machine ([ADR 0023](adr/0023-phones-come-straight-to-an-agenity-with-an-address.md), [ADR 0024](adr/0024-others-come-straight-to-a-project.md)) |
| ChatGPT accounts, their window, and Codex as the program of an agent | `internal/runtime/signers.go`, `codex.go` | Built, tried with the real Codex and a stand-in for OpenAI, not with a real subscription ([ADR 0021](adr/0021-codex-signs-in-to-chatgpt-itself.md)) |
| Shifts: the agents of a subscription that is nearly used up hand over to those of the next | `internal/runtime/shifts.go`, `shift_when.go`, `shift_meter.go`, `shift_text.go`, `plans.go`, `internal/quota/`, `internal/mcpserver/shifts.go` | Built, tried with the real Claude Code in containers, two made-up subscriptions and a stand-in for Anthropic's servers, not with real subscriptions. The plans of other makers were tested with made-up answers only ([ADR 0010](adr/0010-a-shift-hands-over-by-ticket-and-note.md)) |
| "Continue with ...": a person gives the work of one agent to another model or program | `internal/runtime/continue_with.go`, `internal/runtimehttp/continue_with.go`, and the shifts | Built, tested with stand-ins for Claude Code and OpenCode, not with a real model ([ADR 0010](adr/0010-a-shift-hands-over-by-ticket-and-note.md), point 8) |
| The agents that run already move into containers of their own in the cluster, by themselves or when a person says so | `internal/runtime/moves.go`, `luggage.go`, `changes.sh` (`save`, `pack`), `lay.sh`, and the shifts | Built, tested with the stand-in for Claude Code of `internal/e2e` and made-up containers on one computer, not in a real cluster ([ADR 0033](adr/0033-the-agents-that-run-move-by-a-hand-over.md)) |
| Tool server (MCP) for the agents. Each has at hand what one of its kind uses in every piece of work, and all others behind `agenity.more_tools` | `internal/mcpserver/`, `internal/mcpserver/at_hand.go` | Built and used ([ADR 0093](adr/0093-an-agent-begins-light.md)) |
| Tickets: the issues of a repository, for the Board and for the agents | `internal/board/`, `internal/mcpserver/tickets.go`, `internal/runtime/tickets.go` | Built and used, with GitHub, GitLab, and Gitea or Forgejo, and with a Git service that a person adds (proven with a made-up one). The issues of Bitbucket are not supported |
| What agents make for a person: pages, pictures, documents, tables and drawings, with their versions | `internal/artifacts/` (the rules and the net), `internal/runtime/library.go` (who made it and for whom), `internal/mcpserver/artifact.go` (the tool), `internal/runtimehttp/artifacts.go`, `web/src/components/library/` | Built, tested on SQLite and PostgreSQL ([ADR 0068](adr/0068-what-agents-make-lies-in-the-library.md)). An agent hands a thing in with `agenity.artifact`, and after each step of an agent Agenity looks for what was made for a person and not handed in. What an agent of others brings over A2A as a file lies there too; a file for which it names only an address is not fetched. It was tested against a stand-in for kagent and not against a real one. Nothing that an agent has made runs a script in the page |
| Memory: what a project knows, for its agents and for the page Library | `internal/memory/`, `internal/board/librarian.go` (the tickets for it), `internal/runtime/mirror.go` (its copy of the repository), `internal/mcpserver/memory.go`, `internal/runtimehttp/memory.go`, `web/src/components/library/` | Built, tested with repositories and stand-ins for Git servers, on SQLite and PostgreSQL ([ADR 0036](adr/0036-what-a-project-knows.md), [ADR 0044](adr/0044-documents-and-their-clauses.md)). It reads texts, code, Word, Excel and PDF files, and web pages in `docs`, with what a person kept for the project; a contract by its clauses, with what amends it. Each file is taken apart in a process of its own with an end for text, memory and time (`internal/memory/apart.go`). Pages that are pictures, in a PDF or as a photo in `docs`, are read one after the other behind everything else. Who opens PDF files and who reads scans are two jobs that one tool at a time does, chosen for all projects or for one ([ADR 0099](adr/0099-who-reads-pdf-files-and-scans-is-a-choice.md)): the ports and what Agenity does with the pages lie in `internal/pdf/` and `internal/ocr/`, the tools of the image in `connectors/pdfium/` (WebAssembly without any right) and `connectors/paddleocr/` (three small models in an engine of Rust, compiled to WebAssembly), one of somebody else in `internal/connectors/pages.go`. What the tool for scans takes is no part of the program: the image of an installation has it, and on a computer it comes once from the release, when a person wants it (`cmd/scans.go`, `scripts/scan-files/`). It finds by words and follows relations over several steps, in memory (`internal/memory/mesh.go`). A store finds what means the same in other words, with a model behind an address or a small one on the processor, and another one gets the relations, for people who ask it with its own tools; Agenity does not ask it. Who does each of these is chosen under Connectors ([ADR 0100](adr/0100-who-searches-by-meaning-is-a-choice.md)): `internal/stores/` is the port, `connectors/pgvector/`, `connectors/neo4j/` and `connectors/blink/` are part of the image, and `internal/connectors/stores.go` calls the one of somebody else. Both hold copies, filled by an outbox (`internal/memory/homes.go`), and nobody does it until an address is there; tested with the real programs, not yet in a real cluster ([ADR 0061](adr/0061-neo4j-and-pgvector-beside-the-own-database.md)). Slides, and pictures that a text shows, it knows by their names only, and says so. While the built-in Git server starts, it waits for the event that it stands. What an agent has learned the hard way (`internal/lessons/`, `internal/memory/lessons.go`, ADR 0036, 12) is a draft in the database until the lead or a person has confirmed it, then a file in `docs/lessons`, and it comes with each ticket that it fits. The page Library does not show the lessons yet |
| Documents that lie elsewhere: each person connects their own account under Connectors, and chooses in the Library the folders for a project | `internal/sources/` (connections, rounds, who may read), `internal/sources/port/` (what a place of documents can do, and who has registered), `connectors/microsoft/` (a service with a sign-in for each person; `standin/` answers for it in tests), `internal/sources/folders/` with `internal/webdav/` (folders over WebDAV or through an adapter, [ADR 0086](adr/0086-what-is-connected-is-used.md)), `internal/persistence/sourcesdb/`, `internal/memory/document.go`, `rights.go` (nobody gets one before the source has said yes), `internal/runtimehttp/sources.go`, `cmd/sources.go`, `web/src/components/library/Elsewhere.svelte`, `web/src/components/connectors/SignInDocuments.svelte` | Built, tested with a stand-in for Microsoft on SQLite and PostgreSQL, and with a made-up place through an adapter, not with a real account ([ADR 0050](adr/0050-documents-that-lie-elsewhere.md), [ADR 0097](adr/0097-a-place-of-documents-is-a-connector.md)). The house writes down its registration at Microsoft at the connector, or a release carries one. `AGENITY_MICROSOFT_CLIENT` and `AGENITY_MICROSOFT_TENANT` set one, `AGENITY_MICROSOFT_LOGIN` and `AGENITY_MICROSOFT_GRAPH` name a national cloud. The renewal token lies in the vault, and no list and no agent gets it. Where agents run beside the daemon without containers, a connection is for one person alone and rests as soon as there are several (`AgentsAreContained`, `internal/runtime/no_agent_reads.go`). An agent that has got such a document has a mark, the persons who may open it, and what it says is read by them alone (`internal/runtime/only.go`, `internal/runtimehttp/whose_words.go`, [ADR 0029](adr/0029-people-sign-in-as-themselves.md), 6d) |
| The guard that keeps passwords and keys out of every memory, and out of what agents hand on | `internal/credential/`, used by `internal/own/`, `internal/memory/`, `internal/runtime/own.go`, `shifts.go`, `shift_text.go` and `internal/runtimehttp/look.go` | Built, with rules and no model, measured in eight languages ([ADR 0042](adr/0042-what-agenity-knows-about-you.md), 4a) |
| Memory: what a person has said for longer than the moment, and what they kept for themselves | `internal/own/` (their place, its key, its search), `internal/keychain/` (where the key lies), `connectors/openbao/` and `internal/connectors/keys.go` (a safe that somebody has connected and chosen), `internal/runtime/own.go` (who gets it), `internal/mcpserver/own.go`, `internal/runtimehttp/mine.go`, `web/src/components/library/Mine.svelte` | Built, tested with two makers of agents and with several people ([ADR 0042](adr/0042-what-agenity-knows-about-you.md)). An installation names the place of the key with `AGENITY_OWN_SECRET_FILE` (`own` in the values of the chart), or somebody chooses a safe for secrets under Connectors ([ADR 0102](adr/0102-small-tools-and-addresses-are-connectors.md)); without it and without a keyring the page says that the key lies beside the things |
| A project that runs already moves in with its notes | `internal/credential/held.go`, `oneword.go` and `logins.go` (what could be a secret is held back), `internal/arrive/` (what is in them, which steps are one task, what could name somebody, where each thing goes, and the mark by which it is found again), `internal/own/same.go` (when two texts are one thing), `internal/runtimehttp/arrive.go` and `arrive_begin.go` (the draft, who sorts, the beginning), `internal/runtime/brought.go` (the page for the lead), `internal/board/propose.go` (files as one pull request, and which file lies in the repository already), `internal/delivery/beside.go` (both sides in the same files), `web/src/components/bring/` | Built, tested with a made-up project on stand-ins for GitHub, GitLab and Gitea, and with the real Codex and OpenCode before a stand-in for their models ([ADR 0056](adr/0056-a-project-that-runs-already-moves-in.md)). A beginning is tested with a fault at each request to the Git server and with the end of the program at each step. How well a real model sorts real notes is not measured |
| The commands of a project, its first ticket, and the check after each push | `internal/delivery/`, `internal/board/rounds.go`, `internal/runtime/pushed.go`, `cmd/project_line.go`, `cmd/rounds.go` | Built, tried with real tools for web, Go and Python and a stand-in for the Git server ([ADR 0030](adr/0030-each-push-is-checked-in-a-round.md)) |
| How a project is built and tested in its language | `internal/kits/` (the port, the open forms of reports, a language that a file describes), `connectors/language-*/`, `connectors/runner-*/` and `connectors/mise/` (those of the image), `internal/connectors/kits.go` (one of somebody else), `internal/runtime/doers.go` (which of them a project has) | Built for web, Go, Python and Rust, for the files of just and task, and for any language that a file describes ([ADR 0103](adr/0103-how-a-project-is-built-and-tested-comes-from-connectors.md)) |
| Steps that need a key: what a person has accepted, who said yes, one at a time for each place, and what a run printed without its keys | `internal/steps/` (`tools.go`: which programs a step may call), `internal/delivery/steps.go` (the box), `internal/connectors/releasers.go` with `connectors/crane/` and `connectors/helm/` (those programs, and the steps that they propose), `internal/steps/approval.go` (what lies in the Inbox before a run, and what follows from the answer), `cmd/steps.go` (the keys), `internal/mcpserver/step.go`, `internal/runtimehttp/steps.go`, `web/src/components/project/Steps.svelte` (on the Board, under Pipeline), `web/src/components/inbox/StepYes.svelte` and `StepProgram.svelte` (in the Inbox) | Built, tried with a stand-in for podman, not yet with a real server ([ADR 0059](adr/0059-an-agent-asks-for-a-step-and-never-holds-its-key.md)) |
| Dashboard and its API | `web/` (page `web/src/pages/app.astro`), `internal/runtimehttp/` | Built and used. Astro with Svelte. The frame is `web/src/components/ws/Dashboardws.svelte` with the menu, the top and the field in `web/src/frame/`; each page is a folder in `web/src/components/` (`home`, `inbox`, `agents`, `team`, `board`, `library`, `people`, `connectors`, `places`, `records`, `me`), the addresses are `web/src/lib/address.js`, see [ADR 0064](adr/0064-a-page-for-each-reason.md). The projects that a person keeps at the top are kept by `internal/runtime/stars.go` and `internal/runtimehttp/me.go`. The look is `web/src/lib/look.js`, the parts of every view are `web/src/parts/` (all of them at `/parts/`), the texts `web/src/words/`, see [ADR 0034](adr/0034-one-look-and-one-frame.md). Without a line it shows what it knew last (`web/src/lib/line.svelte.js`, `kept.svelte.js`), what a person writes stays in their browser until the daemon has it (`written.svelte.js`; the daemon hears a message with the same ID once, `internal/runtimehttp/once.go`), and what the daemon cannot write or read it says with `internal/trouble/`. The pages for visitors (`web/src/pages/`, their texts `web/src/words/visitors.js`) come out of the same build; their pictures are the page itself, taken by `web/tests/pictures.spec.ts`. A released program contains the built files; `--web-dir` takes others |
| What each agent did, called and made, while it works and after its end; the log of who did what | `internal/history/` (the record of each program as one form of steps, their rows, the log), `internal/runtime/records.go`, `steps.go` (which record, and what is new in it), `internal/drive/stored.go`, `internal/persistence/historydb/`, `internal/runtimehttp/history.go`, `deeds.go` (which route is a record), `web/src/components/team/`, `web/src/components/records/` | Built, tested on SQLite and PostgreSQL with 1,000 finished agents, with the records of Claude Code and with stand-ins for the other programs and for kagent ([ADR 0069](adr/0069-what-an-agent-did-stays.md)) |
| A2A messages inside one daemon | `internal/runtime/a2a_deliverer.go`, `internal/a2a/` | Built and used. The daemon's own A2A address `/jsonrpc` answers 410 Gone |
| Projects of several Agenities | `internal/project/`, the line between two `internal/line/`, `internal/webrtcrtc/`, the rooms on a hub `internal/rooms/` | Built ([ADR 0009](adr/0009-projects-of-several-agenities.md)), tried on one machine, not over the internet. To lead one needs an address of its own (`--direct-address`) or a hub (`--hub-url`) |
| Hub over which Agenities find each other | `cmd/chepherd-hub/`, `Dockerfile.hub` | Built, a program of its own. It keeps everything in memory |
| The map of the code for agents | `internal/codemap/` (the port, and when a map is drawn), `connectors/graphify/` (the tool that is part of the image), `internal/connectors/maps.go` (one of somebody else) | Built. Who draws it is chosen under Connectors, for all projects or for one ([ADR 0096](adr/0096-what-agenity-brings-along-is-a-connector-too.md)). It is kept and brought up to date beside the agents ([ADR 0051](adr/0051-the-code-map-is-kept-and-brought-up-to-date.md)), see [GRAPHIFY-PLUGIN.md](GRAPHIFY-PLUGIN.md) |
| Jobs that one tool at a time does | `internal/builtin/` (the tools in the image), `internal/connectors/doers.go` (who can, and who does), `internal/rules/jobs.go` (the choice), `internal/runtimehttp/connector_does.go` | Built for the map of the code, PDF files, scans, the safe for secrets, the search by meaning with its model and the copy of the relations, for the security checks, which have one for each of their three parts, for the programs of a step with a key, one for each program ([ADR 0101](adr/0101-who-looks-for-what-is-not-safe-is-a-connector.md)), for building and testing, one for each language, each runner and the program that runs the commands ([ADR 0103](adr/0103-how-a-project-is-built-and-tested-comes-from-connectors.md)), and for the browser for tests ([ADR 0104](adr/0104-the-browser-for-tests-is-a-connector.md)). None is fixed any more |
| Supervising agent, role `shepherd` | `internal/runtime/bootstrap.go` | Built. The daemon wakes it again and again to look after its team. It starts with `--no-shepherd=false` |
| Supervisor loop, not the same | `internal/scrummaster/` | Runs every minute, but only writes timestamps. The part that asks a model for a verdict is not called |
| Runner: one process per agent with its own A2A address | `cmd/runner/` | Built, not used. No release or image contains it, and the daemon never starts it |
| Relay for remote control | `relay/`, `cmd/rc.go` | Built, a Go module of its own, no image, no chart, no default address: `agenity rc enable` needs `--relay` or `--signaling-self`. The daemon does not connect to a relay yet |
| Phones: who may come in, what they may ask for | `internal/phones/`, `internal/runtimehttp/phones.go` | Built ([ADR 0020](adr/0020-a-phone-comes-in-through-a-room.md)). They come in over a room on the hub |
| Phone app | `mobile/app/` (Expo, React Native), its line `mobile/core/` (Go) | Built, one for iPhone and Android, in no store yet. Its look, its signs and the words of its parts are read from the page (`web/src/lib/look.js`, `web/src/words`), and it has the places of the page, worked out with the page's own code (`web/src/lib`), see [ADR 0089](adr/0089-the-phone-has-the-places-of-the-page.md). What rings, and what a notification says, is worked out in `mobile/core/waiting.go` once for both phones, and an answer is given in the notification. An iPhone without a push service rings at once only while the app lives, see [ADR 0038](adr/0038-the-phone-shows-the-same-agenity.md) |
| PostgreSQL store | `internal/persistence/postgres/` | Built, not used. The daemon always opens SQLite |
| Agents on other computers: the line by which they call home, their start, their git | `internal/line/`, `cmd/elsewhere_linux.go` (in the container), `internal/runtime/elsewhere.go`, `internal/runtime/git_elsewhere.go` | Built ([ADR 0007](adr/0007-agents-call-home.md)) |
| The places where they run | `internal/places/` (the questions to an engine of this computer and to a cluster), `connectors/podman/`, `connectors/docker/`, `connectors/kubernetes/` (who answers them), `internal/runtime/starts_here.go` (which engine, and the choice), `cmd/far_places.go` | Built ([ADR 0008](adr/0008-programs-run-in-places.md), [ADR 0105](adr/0105-where-agents-run-is-a-connector-too.md)) |
| The Git server that runs beside Agenity, for projects that have none of their own | `internal/gitserver/` (the questions), `internal/runtime/built_in_git.go` (which one, its start, the choice), `connectors/gitea/server/` (who answers them) | Built ([ADR 0106](adr/0106-the-git-server-that-comes-along-is-a-connector-too.md)), tested with two made-up servers |
| The program that creates Pods for them | `connectors/kubernetes/pods/`, `connectors/kubernetes/command.go` | Built, off by default. Tried in a real cluster (kind) with a stand-in for the model |
| The clusters somewhere else that call this Agenity, and its own chart for them | `internal/buildings/`, `deploy/` (the chart is in the program), `internal/line/post.go`, `cmd/buildings.go`, `connectors/kubernetes/home.go` (in that cluster), `internal/runtimehttp/clusters.go` | Built for the checks, not yet for agents ([ADR 0045](adr/0045-a-cluster-of-your-own-calls-its-agenity.md)) |

## 3. How an agent starts

A start comes from the dashboard, from the tool `agenity.spawn`, or from the daemon after a restart.
`Spawn` in `internal/runtime/runtime.go` checks the names and the folder, picks the Claude account, writes the tool settings (`.mcp.json`),
the secret files and the briefing (roles, place, peers, skills, canon), makes a credential, starts the program in a new terminal and saves the
agent.

**Every service comes from a connector** ([ADR 0077](adr/0077-every-service-is-a-connector.md)): a folder in `connectors/`, one that a person has added (`connectors/` in the state
folder), or one that the installation brings (`/etc/agenity/connectors`). `internal/connectors` reads them and hands their entries to the registers.
A tool that is part of the image is such a folder too ([ADR 0096](adr/0096-what-agenity-brings-along-is-a-connector-too.md)): its `service.go` registers itself at the port of its job, and the program works without it. So are the speech models that run near the person, the STUN servers and the safe for secrets ([ADR 0102](adr/0102-small-tools-and-addresses-are-connectors.md)).

**A Git service is a connector too** ([ADR 0087](adr/0087-a-git-service-is-a-connector.md)). `internal/forge` is the contract: the facts of a service (`service:` in its `connector.yaml`), its server, a repository there. The
code of each lies in `connectors/<name>/service.go`, and `connectors/services.go` is the list of them, written by `go generate ./connectors`, as is `folders.go`, which has the files of all connectors. `internal/connectors/git.go` and `git_calls.go` make the same of an adapter and
check what it says. The Board, the choice of a repository, the login of an agent and the page ask `forge.Of(kind)`, and a test is red where a name stands outside of its folder (`internal/connectors/names_test.go`).

**What can be started comes from registers,** not from the code: which programs there are and how each is started, which sources of models
with which models and prices, which places, which voices, which Git servers the installation brings. A file `*.yaml` in `/etc/agenity/register` (`AGENITY_REGISTER_DIR` names another folder) adds
entries and replaces them by their `id`; it counts without a restart, and an entry that is wrong is refused with the reason. An entry can
start any program and name any address for a key, so nobody but the installation writes there. The fields are described in
`internal/register/register.go`.

**The setup comes first.** `GET /api/v1/setup` says what is there and what is missing: a subscription that can start an agent, a Git
account, a place. It calculates that from the vault, the Git accounts and the registers each time, and stores only what a person chose
(`PUT`: the places, the account that is offered first, that the setup was finished). So an installation that has all three, by an update or
from its own files, is done without a question. The page (`Begin.svelte`) shows the setup while something is missing, and else the page of
the lead. Models at an address of a person's own become an entry of the register, in the state folder. Only sources of models are read from
there: a program names a command, and an agent without a container could write one. Whether the models of an installation answer is what
`agenity try-models` says (`cmd/try_models.go`): it asks each through an agent in an Agenity of its own, beside the one that runs.

**A Git account is a person on a server** (`internal/runtime/git_accounts.go`). The daemon asks the server who a token belongs to before it
keeps it. The same person again gets the new token; another one is one more account beside the first. A project is a repository with the
account that it was opened with. Everything that is done for it goes with that account: clone, fetch and push, the name on the commits, the
Board. A second account opens the same repository in a clone of its own. When an account is removed, its projects take no other one by
themselves. New work always has a project; a new one is a repository that `POST /api/v1/repositories` makes on the account.
A repository has one project: new work for one that a project works on already is a message to its lead (`agentsOn` in `web/src/lib/git.js`
for the page, `leadOf` in `internal/runtimehttp/itself.go` for Agenity itself), and a second project on it begins only when a person has said so.
Where the installation brings its Git server, that one is chosen already, and each person connects their own account there: with a token,
or with a sign-in at the server when the entry names a client (`client_id` or `client_id_file`, `client_secret_file`; Gitea and GitLab) and
Agenity knows its own address (`--public-url`). Such a token ends after an hour or two. `Fresh` in `internal/runtime/git_signin.go` renews
it for everything that uses it, and git in the clone of an agent asks the daemon each time (`agenity git-login`), so the agent has none in
its environment ([ADR 0011](adr/0011-a-person-signs-in-at-the-git-server.md)).
At the built-in Git server each repository has an account for its agents that may write to it and do nothing else, and git asks for that login in the same
way ([ADR 0043](adr/0043-each-project-has-a-login-of-its-own.md)). Whose repository a clone is says `internal/runtime/clone_whose.go`, never the clone. Which server it is says a connector, or that there is none
([ADR 0106](adr/0106-the-git-server-that-comes-along-is-a-connector-too.md)): `internal/gitserver` has the questions, `internal/runtime/built_in_git.go` asks them, and `connectors/gitea/server` answers. There `logins.go` makes the accounts, with the repository
and at each start. The daemon reads a project with that login too, for its rounds, the log, the memory and the pages (`GitAccounts`). What it
writes itself goes with a second account that administers this repository and sees no other one (`GitAccountsToWrite`): much of that are the words of an agent, and the
server does what they say, as "closes owner/name#1", with the rights of who writes them. With the login of the administrator of the server the daemon makes projects and
accounts and writes nothing in a project. That login is a new one after each start. The other tokens and the password of the administrator end then, so whoever wants to go in by hand on that computer makes an account of their own with the commands of Gitea.
Before a login goes to that server it has to show that it is the one that this Agenity runs: `internal/discovery/own.go` asks, on the connection that the login takes, and
`connectors/gitea/server/own.go` lays there what only that server can answer with. Whoever sends a login to a Git server in another way than with `discovery.NewClient` or `discovery.Way` calls `discovery.Shows` first.
At GitHub Agenity is an App of the person or of their organization, made with a few clicks, and each agent gets a login for its own repository, for an hour at most ([ADR 0053](adr/0053-at-github-each-agent-has-a-login-for-its-own-repository.md)).
`internal/forge/gitapp` is what Agenity needs of a Git service that has Apps, and `connectors/github/app` does it there and knows nothing of Agenity. `ShortLogins` in `internal/runtime/git_short.go` is the port, "a login for this repository, for this work", into which a login of another server would fit; `git_app.go` beside it
keeps the Apps (`git-apps.json`, the key encrypted) and says in words what is wrong at GitHub; `internal/runtimehttp/git_apps.go` is the way there and back, and `internal/runtime/git_app_begun.go` keeps what has begun. With which login a project works says `internal/runtime/account_now.go` alone. Whose an App is, and whose name a commit has, says `internal/runtime/git_whose.go`; `internal/runtimehttp/git_whose.go` settles it
when a person is taken out. `internal/delivery/main_branch.go` tells the person what came to the main branch without a green check. What Agenity alone may say, the state at a commit and a merge, goes with `GitAccountsToWrite` here too.

**The first agent** starts with the first message of a person. The daemon itself needs no model. `leadOn` in `web/src/lib/register.js` picks
the program and the model: of the sources that have an account, the model with `leads`, then the one that did best at leading. An account is
one that a person connected, or the `key_file` of a source, which the installation brings: then the first person has nothing to connect. A
stored account goes before it. An agent of OpenCode never sees that key, its calls go through the daemon; another program gets it as it gets
a stored one. Where agents run without containers they share the daemon's user and can read the file.

**Talking aloud** is done by the page (`web/src/lib/voice.js`), with the browser or with a voice of the register. A person chooses it in the
setup or in the settings (`web/src/components/setup/SetupVoice.svelte`, `GET` and `PUT /api/v1/voice`), listening and speaking apart from
each other if they want. Until then it is a source of the register that has `speech`, and without one the browser. Such a source is not for
agents, and they do not hear of it. The page finds where a sentence ends and sends it as a WAV of 16 kHz to `POST /api/v1/speech/listen`;
in a live conversation it sends what there is after 0.8 seconds of silence, all of it again when the person goes on, and hands the text on after two;
`POST /api/v1/speech/begin` notes that a conversation aloud begins on some device, and the pages where another one goes on end that.
`POST /api/v1/speech/say` gives the sound of a text while it is made, and the page plays a WAV of one channel while it arrives
(`web/src/lib/arriving.js`). An mp3, and each voice at another speed than its own, is heard when a piece of it is all there.
The app asks the same over its line (`Sound` in `mobile/core`), and its phone speaks and listens where nothing comes (`mobile/app/src/voice/service.ts`).
An iPhone shows the words that it finds itself while somebody speaks, and finds the end of the sentence. Then the recording goes to Agenity, whose text goes out. On Android the phone listens alone.
The daemon adds the key (`internal/runtimehttp/speech.go`) and keeps
neither the sound nor the words. How a person talks stays in their browser (`web/src/components/ws/VoiceRows.svelte`, `web/src/lib/talk.js`
and `devices.js`): microphone, speakers, language, hold to record, style (one of the voices that `GET /api/v1/speech` names) and speed. When the voice does not answer, the browser does it for a minute, and the page says so once.
Listening and reading rest apart from each other. A voice that reads has five seconds until something is heard, one beside Agenity more for a
long piece; then the page hangs up, which frees the voice, and the browser reads what nobody has heard. The same holds in the middle of a
piece, and when its sound breaks off: the browser goes on a few words later rather than read one of them twice.

**The ear in the page** (`web/src/lib/ear/`, the program itself in `connectors/tinyasr/page/`, [ADR 0025](adr/0025-an-ear-in-the-page.md)) listens without any service, with the voice "This
device" of the register. The program is part of the page and runs beside it in a worker. The files of its model come from the daemon,
`GET /api/v1/speech/files/<sha256>`, which fetches each of them once from the address in the register, looks at its sum and keeps it
(`internal/runtime/voice_files.go`). No sound leaves the browser then.

**A voice that Agenity starts itself** (`internal/runtime/voice.go`) is a container beside the agents, `agenity-voice-<id>-<daemon>`, made
by `StartProgram` in `internal/runtime/programs.go` with the image, the arguments and the limits that stand in the register. It has no
rights and no log, it answers only with a key that is new at each start, and its port is open to this machine only. It counts as ready when
it has said a word and written it down. When it ends it is started again, four times in a row at most; then the choice shows the reason.
After another choice it may finish the sentence under way, for a minute at most. Without containers Agenity starts none; an installation
names the address of a service that it runs itself.

**A voice on a rented graphics card** (`internal/runtime/rented.go`) runs at a place that a connector brings: one program for listening
and one for reading out. The adapter of the connector orders them, and says where they answer. Agenity goes only to hosts that the file of the
connector names, and shows the person's account there, never the program. The connector that comes with Agenity for this is `connectors/iogrid`. It costs by the minute, so no program is left
behind: Agenity stops it with the choice and at its own end, before each new start, and at the start of the daemon what an earlier one that
was killed has left. A program is known by its name, `agenity-voice-<id>-<half>-<made up once>`, whose last part
is in `programs/rented-as`. While the daemon stays away, it goes on.

**A lead** (`internal/runtime/plan.go`) is an agent that got a goal. It has the role of an orchestrator, sees what is there with
`agenity.choices`, decides what the person left open, and starts up to three helpers. For more it notes a plan with `agenity.propose_plan`, which holds
at once as far as it stays inside what the person has set: helpers at the same time (Rules, Limits), the money of a day of each source
(`usd_per_day` in the register; for a source without one 20 dollars more than the person knows of), and what they have named for this work. The rest of a plan waits for
their yes, and the lead works on inside the limits ([ADR 0028](adr/0028-a-lead-decides-and-goes-on.md)). `agenity.plan_answered` notes what the person said to it: a no and a
smaller number count at once, a yes only when they have written to the lead since ([ADR 0013](adr/0013-a-yes-is-a-word-in-the-conversation.md)). With
the limit `ask-first` ("You are asked before bigger work begins") every plan waits for a yes. Agenity itself puts a plan that waits before the person, as a question like every other
one (`internal/runtime/plan_asks.go`), and a yes or a no under it counts at once.
`reserve` in `internal/runtime/desired.go` refuses what goes over the plan, or over the number that the person has set for one lead. The lead writes a decision as a line
"Decided: ..." into the ticket that it belongs to. It keeps the state of the work in the tickets of the repository (below), and in the file `.agenity/state.md` of its folder where
there are none.

**How much of a skill a model is told** ([ADR 0016](adr/0016-skills-are-measured-by-model.md)). `internal/fit` has the table (what the connectors of the makers say under
`knows`, and `skill-fit.json` in the state folder for what was measured or chosen here), the exercises with planted faults (`pieces.yaml`) and the rule that decides. `internal/runtime/skill_fit.go` lets
agents do the exercises, and `skillsOf` looks the version up at each start of an agent. The page is the tab Skills of Rules, beside the ticks that say which skill comes with which
role.

**Who does what** ([ADR 0075](adr/0075-a-person-sets-the-rules.md)). `internal/rules` has the table of the kinds of work and the parts that each role has in them, as shipped and as
persons have set it for all projects or for one (table `rules`). `internal/runtime/raci.go` asks it for the agents of a project with the roles that they carry now; the briefings say it, and
`MayDo` and `DoersFirst` decide by it. The page is `web/src/components/rules`, its address `internal/runtimehttp/rules.go`, and `.agenity/rules/who-does-what.md` in the repository the copy to read.

**Nothing that steers the work is hard-coded** ([ADR 0080](adr/0080-nothing-that-steers-is-hard-coded.md)). `internal/limits/register.go` has each number, with its unit, its room, what is shipped and what it
means to loosen it. `internal/texts` has each text that an agent reads before it works (`shipped/*.md`, with marks). What persons have set is in `internal/rules` (`limits.go`, `texts.go`, and `skills.go` for
skills of their own). Who needs a limit asks for it at the moment at which it counts, through a field of the type `limits.Reads` that `cmd/` fills; nil is as shipped. A new number with a name is a line in the register or in
`technical.tsv`: `TestEveryNumberHasItsPlace` is red without one, and `TECHNICAL=write go test ./internal/limits -run EveryNumber` writes the second list anew. The pages are `Limits.svelte`, `Texts.svelte` and `Keys.svelte`.

**How far it is** ([ADR 0015](adr/0015-who-does-what-and-how-far-it-is.md)). The points of a ticket are a label at the Git server (`internal/board/points.go`).

**Agenity holds the method** ([ADR 0026](adr/0026-agenity-holds-the-method.md)). At the end of each step of an agent `internal/runtime/method.go` reads from the folder
and from the notes of git what was done, and at the Git server whether a ticket belongs to it (`internal/board/covers.go`). When a ticket, a commit or the sending is
missing, the agent hears it once: Claude Code, Codex and OpenCode as the answer to their hook or plugin (`agenity.said`), all others in their terminal once their screen is still. What
is missing after that, `GET /api/v1/teams/<name>/progress` names under `undone`.

**Each change is looked through for what is not safe, and counted** ([ADR 0046](adr/0046-each-change-is-looked-through.md)). The step "safe" of a round (`internal/delivery/safe.go`) runs before any code of the change. `internal/safety`
says which files are looked at (`search.go`), asks one tool for each of three parts, and tells what is new from what was there (`judge.go`). Who the tools are is chosen under Connectors, for all projects or for one ([ADR 0101](adr/0101-who-looks-for-what-is-not-safe-is-a-connector.md)). Those of the image lie in `connectors/osv-scanner/`, `connectors/betterleaks/` and `connectors/opengrep/`: each with its program and its sum, the first one with a copy of what osv.dev knows, the last one with the rules. `internal/connectors/searchers.go` asks one of somebody else. New and bad stops the change; what is old is counted.
`watch.go` looks at the main branch when nobody waits, and makes tickets of the type "security". What it has found, each with its file and line and never with a secret, the page of Security asks with `GET /api/v1/teams/{name}/found`. `internal/quality` counts complex functions and doubled lines. Tests, coverage and lint it gets from the languages of the project, which read what the check has written.
All numbers are events of the kind `measured` in the log of the project (`internal/ledger/measure.go`), and a gap says why it is one.

**Each push of an agent is checked** ([ADR 0030](adr/0030-each-push-is-checked-in-a-round.md)). `internal/delivery` asks the Git servers for new commits (`rounds.go`), merges
each with the main branch in a folder of its own and runs the commands `setup`, `check` and `walk` of the project on it (`round.go`). What runs them, and all that is known of a language, comes from connectors ([ADR 0103](adr/0103-how-a-project-is-built-and-tested-comes-from-connectors.md)). Where podman is on the computer, each round has a container of its own
([ADR 0039](adr/0039-each-round-has-a-box-of-its-own.md), `boxes.go`, `connectors/podman/jobs.go`), and as many run at once as have room; where Agenity runs in a cluster and can start Pods there, each has a Pod, which reaches
port 9092 of Agenity and nothing else (`Rounds.Door`, `jobForm` in `connectors/kubernetes/pods/pod.go`); else no check runs and the page says why, or, with `AGENITY_AGENTS_BESIDE=1`, they run beside Agenity,
one at a time. A person can choose a cluster somewhere else that calls this Agenity ([ADR 0045](adr/0045-a-cluster-of-your-own-calls-its-agenity.md), `internal/buildings`): then each round has a Pod there and nowhere else,
and waits while that cluster does not answer. A box has nothing of the computer and no network: its line ([ADR 0007](adr/0007-agents-call-home.md)) is the standard input and output of the container, or in a cluster a WebSocket to that port, the commit comes in over it, and
what its programs fetch goes out over it to the hosts of the languages that are on, and to those that the person has added (`gate.go`). The main branch alone fills the store of tools and packages (`stock.go`). The result
goes to the commit as a status, to the ticket, and once to the agent that pushed (`words.go`). It is green, red, or `broke`: nobody knows, because podman, the cluster, the computer, the network or a server
stood in the way. That one is tried again by itself, and the lead and the person hear what helps. `agenity.write_ticket` asks `MayClose` before an agent closes a
ticket: red, waiting and `broke` hold it. A repository that Agenity makes gets "Each change is tried out by itself before it counts" as its first ticket (`first.go`). Nobody has asked for it, so the log has `ticket.own` for it and it counts apart (`delivery.Line`, `Runtime.PutThere`). And `agenity commands` writes the commands (`line.go`).

**An agent tries a command in the same boxes before it pushes** ([ADR 0052](adr/0052-an-agent-tries-in-a-box.md)). `agenity.try` (`internal/mcpserver/try.go`) asks `Rounds.Try` (`internal/delivery/try.go`): the place of the agent makes one commit of what lies in its folder, in a
repository of its own (`changes.sh`, "try", `Runtime.HandsIn`), and hands in a pack of what the copy of the project here does not have. Agenity never opens it. The row is behind the checks, with a turn for each agent. In the box git lays the files out over those of the last try
(`try_box.go`, `try_lay.sh`), and the command runs as a step of a round does. The box waits for the next try of the same agent, half an hour on a computer and five minutes in a cluster, and nobody else gets it. Only a command that ended by itself has an exit code. What the agent hears stands in
`try_words.go`. The log gets with the tokens how long boxes worked at a ticket (`box.used`, `Runtime.UsedBox`), and `GET /api/v1/crew` says what runs and waits now (`Rounds.Busy`).

**The Board shows the whole way of a ticket** ([ADR 0082](adr/0082-the-whole-way-of-a-ticket.md)). What has happened is read from the log: `internal/ledger/onway.go` says which of the eight steps a ticket has gone, and `internal/ledger/release.go` which tickets a release has. That
is a step with a key that ended well (`cmd/releases.go`) or a new tag (`internal/delivery/releases.go`), and `board.Scribe.Released` writes it as `deploy.done`, once for each run or tag. What goes on now is no event: `internal/runtimehttp/way.go` lays the rounds, tries and runs that wait or run over the
steps of each card, and `Rounds.OnNews` tells the page that it shall ask again.

**What is costly is read a second time** ([ADR 0085](adr/0085-what-is-costly-is-read-a-second-time.md)). Two lists of the project name it: labels of a ticket, and paths of files (`internal/rules/second_reader.go`). When the round of
such a branch is green, `internal/delivery/second_reader.go` opens a reading for that commit, in `rounds.json` beside the rounds. It asks through the interface `Readers` who can read, and `internal/runtime/second_reader.go` answers: whoever does this by the
rules, has nothing to do and has not written at the ticket. `agenity.read_change` gives the difference and takes the answer, a person answers with `POST /api/v1/kanban/read`, and `internal/board/reviews.go` reads the word of a person from the pull request.
Until it is passed the status at the commit waits and `agenity.merge` refuses. What is given back goes to who built it, and counts for the brake.

**No agent weakens its own judge** ([ADR 0049](adr/0049-no-agent-weakens-its-own-judge.md)). A round also compares the files before and after the change (`guard.go`): a test that is gone or switched off (`tests.go` reads Go, TypeScript,
JavaScript and Python), and a file that decides about the check. Those files are one list, `decide` in `judge.go`. Then the new tests run without the change and with a program that is broken on purpose (`red.go`, `broken.go`), and one that is
green in all of it was never red. Any of these makes a green round red until somebody who did not write it says yes: `agenity.change_checks` asks and answers, the page answers with `POST /api/v1/rounds/{id}/allow`, and
`yes.go` keeps the yes for exactly that content. At the built-in Git server `internal/board/judge.go` protects the main branch after its first green round, and `agenity.merge` merges there with the account that Agenity has for this one project. It asks who wrote the
newest "Agenity: check", because there everybody who may write can write one. At other servers nothing is protected and `agenity.merge` says so.

**One log of what happened** ([ADR 0032](adr/0032-one-log-and-the-rules-of-counting.md)). `internal/ledger` has the events of each project, in a table that is only added
to. What happens to a ticket is read from its Git server (`internal/board/history.go` for each kind of server, `reading.go` for what is new, `scribe.go` for when), whoever did it. Who acts
on one ticket waits only until that one is read (`readsOne`), and the rest of the project is read after it. Hand-overs, used up
subscriptions and the tokens of each ticket come from `internal/runtime/ledger.go`. No program and no model writes there itself.

**One place counts, and the page goes back to any moment** ([ADR 0037](adr/0037-every-moment-of-a-project.md)). `ledger.Fold` (`internal/ledger/fold.go`) makes the days of a
project from its log, and each moment at which something happened (`course.go`), and has all rules for that. `GET /api/v1/teams/<name>/course` gives all of them at once, without
waiting for the Git server; the event `course` says that there is news, what is new is counted on from what was counted before (`Counting`), and a page gets only what is behind the mark of what it has (`since.go`). An event counts from when it was learned, so what is over does not change. `when.go` says when it is
done, from what the project proved in its last days and from how good such dates were, or why nobody can say. The page only looks up
(`web/src/lib/course.js`): how far it is, the board, what stands still, what it costs and who worked on what (`components/state/Questions.svelte`), for now or for the moment in its address (`web/src/lib/moment.svelte.js`). At an earlier one
nothing on these pages can act (`components/state/OneMoment.svelte`). `alone.go` in `internal/runtimehttp` finds the tickets in work on which nobody works, and says of each agent why it cannot go on (`rest`: Home, Team, State and the conversation show that one reason, [ADR 0048](adr/0048-an-agent-that-rests-says-so.md)), and `tally.go` in `internal/ledger` counts what moves no line: checks, tokens, how long tickets took. The phone app does the
same (`mobile/app/src/course.ts`, `moment.ts`). Only with an Agenity from before that it counts from the tickets (`web/src/lib/progress.js`).

**The first plan stays, and what comes in later is counted** ([ADR 0066](adr/0066-the-first-plan-stays-and-what-comes-in-is-counted.md)). `internal/ledger/plan.go` finds the first plan by going through the log: the evening of
the first day on which most of the tickets had a size. `Scribe.KeepPlans` (`internal/board/plans.go`) writes it once into the table `plans` (step 049), and each later plan with the answer of a person. `cmd/plans.go` puts "A new plan for ..." into the
Inbox when the likely end leaves the plan by more than the usual spread (`pace.go`), one at a time, and takes it back when it fits again. `GET /api/v1/progress` (`internal/runtimehttp/numbers.go`) gives all numbers of Home for the projects that the person may see, for now or
for an earlier moment: what is left of all of it, what moved since the last visit, today and in seven days, the plans, the end, what came in by kind, the sprints, the tokens for a point. The page (`web/src/components/home/HomePage.svelte`, `web/src/lib/numbers.svelte.js`) adds nothing up;
only the picture itself (`components/state/Burn.svelte`) comes from the course.

**Seven scores say how good a project is** ([ADR 0047](adr/0047-scores-are-looked-up-in-the-log.md)). `State.Scores` (`internal/ledger/scores.go`) makes them from the log, for now and for each day of the last eight weeks, by the
rules in `scores.json`: a new version of these is a new entry, and a day keeps the version that held when it ended. What no line has and only the scores need is counted in `marks.go`; what the checks have measured are events
(`measure.go`, [ADR 0046](adr/0046-each-change-is-looked-through.md)). `board.Scribe.Scores` keeps them for an hour or until there is news, and the course of the team brings them, with only the days that the page does not have. `web/src/lib/scores.js` unpacks them;
`components/state/Scores.svelte` shows the shape (`Spider.svelte`) and the list, `ScoreSheet.svelte` the page of one (`#/score/<axis>`), and `Fell.svelte` the line on Home. The phone app does not show them yet.

**How much of the work is done in one go** ([ADR 0081](adr/0081-work-that-is-done-in-one-go.md)). The fold (`internal/ledger/again.go`) puts each token of a ticket into one of three parts: done again, checks, for the first time. What was
done again is what a ticket uses between a red round, or its coming back, and the next green round or its proof, and all of a bug that repairs our own work. `internal/delivery/trace.go` finds that out of git when the bug is in, and the log gets
only the number of the ticket (`work.traced`). Such a bug brings no points. `internal/delivery/shut.go` looks every two minutes at the projects in which something new was done again: over the first number whoever leads hears it once in a sprint, over the
second one a place is shut until the ticket that builds it anew is proven, and `agenity.write_ticket` asks at the door. All the numbers of this are limits, and what the lead hears is a text (ADR 0080). Who looked at the work, and how often that found something, is counted
in `internal/ledger/looks.go` from the events that are there. The page (`components/home/Once.svelte`, `Looks.svelte`, `Repeats.svelte`, `components/board/Again.svelte`) gets
them with `GET /api/v1/progress` and with the sheet of a ticket.

**Roles are not agents** ([ADR 0014](adr/0014-roles-are-not-agents.md)). A role is a responsibility: eleven are built in (`internal/roles/builtins.go`),
and a person changes them, adds others and takes them away on the page Rules ([ADR 0079](adr/0079-a-person-changes-the-roles.md)): what differs from the built-in
ones are rules in `internal/rules` (`roles.go`), for all projects or for one. One agent can have several. The lead has all that none of its helpers has (`internal/runtime/carries.go`): it gives a
role with `agenity.spawn` or `agenity.assign`, and has it back when that helper is gone. The skills of an agent are those that its roles
name, as many as help its model. What an agent thinks with is chosen by the size of its ticket, or a person has chosen it for the role (`internal/runtime/role_model.go`), and the ticket says so.
What an agent may do is another matter, see section 6. A person adds an agent with `POST /api/v1/sessions` and
`roles`, and with `beside`, the name of an agent in whose folder and repository it works.

**What no model can know** stands in the briefing of each agent (`internal/runtime/agent_briefing.go`, `environment.go`): how Agenity works, where
the agent runs, its repository, the tool servers of the installation (`CHEPHERD_EXTRA_MCP_JSON`), what the installation says about itself in
`/etc/agenity/environment.md` (`AGENITY_ENVIRONMENT_FILE` names another file), and what the person wrote in the settings.

**The economy of the work** (`internal/runtime/economy.go`, tool `agenity.economy`, `GET /api/v1/economy`): how full each subscription is, for how
long it lasts at this speed, and what each agent has cost, or would have cost where its work is paid by use. An agent hears it only of its
own project.

The daemon picks the way at its own start (`DetectRuntime` in `internal/runtime/container.go`): the engine that a person chose under Connectors, "Agents run on"
([ADR 0105](adr/0105-where-agents-run-is-a-connector-too.md)), or where nobody has chosen podman when it has the image
`chepherd-agent:latest`, else Docker when it runs, else none, and then no agent starts here and each says what is missing. What was chosen and cannot is followed by none, never by another one. In a cluster Agenity starts a Pod for each
agent where the installation allows it, else none starts either. An agent without a container of its own, beside Agenity, is only for an installation that has allowed it with
`AGENITY_AGENTS_BESIDE=1` ([ADR 0094](adr/0094-only-agenity-runs-in-its-container.md)): the two columns on the right. `CHEPHERD_FORCE_BAREEXEC=1` looks for no podman and no Docker. With Docker but
without the image no agent starts, and the answer says how to build it.

| | A container for each agent | Without containers, only where that is allowed | One Pod on Kubernetes, only where that is allowed |
|---|---|---|---|
| When | podman has the agent image, or Docker runs | Neither, and `AGENITY_AGENTS_BESIDE=1` | Daemon and agents in one container, and `AGENITY_AGENTS_BESIDE=1` |
| Home | Its own, `agents/<place>/home` | The person's real home, shared by all agents. Claude Code has its settings and conversations in a folder of its own, `agents/<place>/home/.claude` | One home, shared by all agents; Claude Code as on the left |
| Files it sees | Its home, its secrets, its work folder, a volume at `/workspace` | Everything the person can read | Everything in the container |
| User | `agenity run` on Linux: your own user number. `scripts/start.sh`: a user of the image | The daemon's | The daemon's |
| Variables of the daemon | A short list, and those named in `AGENITY_AGENT_ENV` | All but Agenity's own secrets and those that describe your terminal | As without containers |
| What separates two agents | Processes, and files except in a work folder that both have | Nothing | Nothing |
| Who starts one there | Whoever gives work in the project. Who is here only because a sign-in service knows them does so as soon as somebody gives them a role ([ADR 0084](adr/0084-single-sign-on-is-a-connector.md), 12) | The same | The same |

- Agenity sets no limits on CPU, memory or outgoing traffic of agents. It starts none without memory for it (below). Without containers and in one Pod
  an agent, with all that it starts, comes 10 steps of `nice` after the daemon, the voice and Agenity itself (`internal/ptyhost/session/after_linux.go`): it has
  the processor when nobody else wants it. The health check waits for no lock (`Runtime.Count`). Against a CPU limit of the container that only helps in part: when the
  agents have used its share up, the kernel holds the daemon too until the next tenth of a second. The [README](../README.md) says what an agent in a container reaches.
- Claude Code, Gemini, Qwen, aider and Copilot (for its tools) are started with their permission questions switched off.
- A person starts an agent in any folder except where Agenity keeps its own data. Over the tools, an agent starts another one only in its
  own folder, in a repository that Agenity cloned, or in a folder that a person allowed: with `--cwd`, or by starting an agent there
  (`internal/runtime/folders.go`). In the clone of another project of the built-in Git server only a shepherd does, because whoever works there has its login.
- An agent for which nobody named a repository or a folder gets a folder of its own, `workspaces/<name>.files` in the state folder. A team gets one for all
  of its agents. No other agent is started in it, and it is no clone: no tickets, no login for git, no code graph. An agent that worked in the home before 0.37 stays
  there, but where the home ends with the container it moves out at its next start (`internal/runtime/own_folder.go`, `leave_home.go`,
  [0040](adr/0040-an-agent-without-a-repository-has-a-folder-of-its-own.md)).
- The settings of a repository do not decide where Claude Code sends a sign-in: Agenity names the server itself, with `--settings`, which
  goes above them for the whole session. Agenity knows the settings that are harmless, such as a model, a text or a colour. With any
  other one, or with settings behind a link that leads out of the repository, a person has to trust the repository once
  (`internal/runtime/repository_settings.go`). For the other kinds of agents an address or a proxy is a reason to ask as well, because
  nothing goes above all of their files. A `.env` belongs to the application, so there Agenity looks only for the variables that count
  (`internal/runtime/repository_settings_kinds.go`).
- Without containers, Agenity adds its settings to the person's own files and keeps a copy of a file it must replace
  (`internal/runtime/shared_home.go`).

**How the tools reach a container** (`internal/runtime/agent_network.go`). Nothing has to be set; `agenity doctor` tries it once.
- `agenity run` on Linux: the agent has the usual network of podman or Docker. The daemon also listens on a socket file,
  `tools/mounted/tools.sock` in its state folder, which is mounted into the container. A small process there (`cmd/with_tools_port.go`)
  opens port 9090 inside the container and hands everything on to the socket. No port of the machine need be open to containers.
- `scripts/start.sh`: the daemon is in a container named `chepherd` and starts the agents beside it through the machine's podman. They share
  its network and find the tools at `127.0.0.1:9090`. On the machine the script opens the same port, on `127.0.0.1` only, for your own
  programs; the agents do not need it.
- On a Mac and with Docker Desktop, containers run in a virtual machine. An agent looks for the tools there under the name that containers
  have for your machine. Not tried with real containers yet.

**On another computer** (`internal/runtime/elsewhere.go`). A lead names a place in `agenity.spawn`; whoever names none gets this
installation, or, when agents may not run here or the program is not here, the first place that takes the agent. Such an agent is an order
to a place (`internal/places/`), and its container runs the image of `Dockerfile.agent` with `agenity elsewhere`.
1. The container calls home over one line (`/line` on port 9090, or the hub) with a token that works once.
2. It fetches its first files. For Claude Code a person then signs in, in the agent's terminal. Only after that comes the repository.
3. The agent starts. Its tools, its model and git are at `127.0.0.1:9090` in the container, and all go over the line. The daemon adds the
   key of the model and the account of the git server. The agent pushes to its own branch, `agenity/<name>`, and to no other.
4. When Agenity ends, the agent goes on, and the next Agenity finds it. When its computer goes away, whoever started it is told, and the next
   agent of that name goes on from the branch.

Agenity can also end in the middle of steps 2 and 3 (`farStart`). What the container asks for then is cut off, and it asks the next Agenity
for all of it once more: nothing is used before it is whole. A clone begins again only when another Agenity is there, which its name says
(`GET /which` over the line). An Agenity that ends answers none of these requests any more, because what it hears could be lost with it. That
nobody is signed in is only what Claude Code itself says (`"loggedIn": false`). When it was ended or did not start, that is no answer, and
nobody is asked to sign in.

In the installation's own cluster nobody has to do that. When the container of an agent ends against its will (its memory is used up, its
node goes, it is evicted, a signal ends its program), Agenity orders a new one by itself (`lost` in `internal/runtime/elsewhere.go`). The agent
reads once what happened and why, its order, its last messages and its branch. What it had not pushed is gone. When the cluster says that the
memory was used up (`OOMKilled`), the person and the agent read that with the size of the container, and the agent reads not to run that step
again as it was. When a computer dies, only that computer could say that its Pods have ended, so the cluster keeps them as `Terminating`. The
program that creates Pods counts one as gone 15 seconds after its time to end is over (`late` in `connectors/kubernetes/pods/pods.go`). A Pod waits for a
silent computer for 60 seconds, and not for the 300 of the cluster (`silent` in `connectors/kubernetes/pods/pod.go`), but not one whose sign-in lies on a
disk of that computer: no other computer could take it, and it goes on when that one is back. That it is silent the program knows from the
Pods of the same account that cannot end there (`waitsLocked`). The scheduler only says that some computers have a taint. At a program that a
signal ended the reason is a guess, and the words say so. In a place that costs money nothing is ordered by itself; when a person starts the
agent there again, it reads the same. An agent whose move into the cluster has not worked for a minute yet gets no new container either: it
goes back to where it was (`onTrial` in `moves.go`, [ADR 0033](adr/0033-the-agents-that-run-move-by-a-hand-over.md)). Only when the Agenity before
this one ended while its container was starting, and its program had not begun, it is started there once more (`cutOff`).

A container that does not find Agenity says so (`internal/line/guest.go`). Until its first line it looks for 90 seconds and then ends, and its
last line is the reason: nobody listens there, the name is not known, no answer, or what Agenity said when it did not let it in. That line is
all that a place tells of a container, and only of one that has ended. One that has begun looks for 12 hours. It ends when Agenity has said
three times in a row that it does not expect it, which takes some seconds: its agent was stopped, or has a new container because the cluster
had given its computer up. What still runs in the old one reaches neither Git nor the tools nor a model, because all three go over the line.
After a restart Agenity comes to one agent after the other. The container of one whose turn has not come hears nothing and asks again
(`Later` in `internal/line/host.go`). So does each one while the agents, or one of them, cannot be read (`knowsAllLocked`): then nobody knows
whose it is, and none is stopped either. When a container runs for two
minutes and nothing of it has arrived, the daemon says that too, on the card and once to whoever started the agent. Where the tools' port
(`--mcp-listen`, `CHEPHERD_MCP_LISTEN`) is open to this computer only and the containers call at another address, the place is not offered.

Claude Code and OpenCode run there. The others need a key of the person beside them. The page shows the place of such an agent and what it
waits for. A conversation does not move between computers, so *Handoff* refuses there.

**On Kubernetes** there are two ways.
- **A Pod for each agent:** what the chart does by itself (`deploy/chart/`, `elsewhere.kubernetes.enabled`, Kubernetes 1.30 or newer). A second
  program creates the Pods, with five rights for Pods in one namespace, two for claims when each account of Claude has a disk, and no other, and an admission policy holds them to one form
  ([ADR 0008](adr/0008-programs-run-in-places.md)). A cluster with a policy of its own switches ours off
  (`elsewhere.kubernetes.admissionPolicy=false`) and finds the Pods by the label `app.kubernetes.io/component: agent-pod`.
  A person signs in to Claude once for each account; with `elsewhere.kubernetes.signIns.enabled=false` in the terminal of each new Pod. See *Claude accounts* below.
  - **Who goes there** when nobody names a place (`PlaceFor` in `internal/runtime/choices.go`): an agent whose model comes through Agenity, so
    OpenCode, and Claude Code and Codex only with the sign-ins there (Codex with a disk for each account). An agent of a lead goes only when the lead has a repository with an account for it and
    names no other folder, and one of a person only with the address of a repository: when the Pod fails, what is not pushed goes with it. Agenity itself stays beside the daemon.
  - **What a Pod keeps** (`connectors/kubernetes/pods/room.go`): a request of 500m and 1024 MiB (`elsewhere.kubernetes.ask`), with a limit of 2 processors and
    4096 MiB. A quota counts both. A node whose Pods all use their limit at once can run out of memory, and the cluster then ends one of them.
    The lead reads both numbers in the answer of `agenity.spawn`.
  - **A full quota** is said in plain words, with its name (`no_room`). A new agent is refused, and its lead reads what to do instead. One that was there
    waits and is tried again; that does not count as a start that failed. A Pod that no node has room for waits in the cluster as long as it takes.
- **One Pod for all,** as in the table: `CHEPHERD_MCP_URL=ws://127.0.0.1:9090/mcp/ws` and an image that also holds the agents' programs. The
  daemon's image (`Containerfile`, AlmaLinux 9) has none; they are in `Dockerfile.agent`.

With its own settings the chart starts no agent. `compose.yaml` gives the daemon neither the machine's podman nor the agents' programs.

**The image of the agents has two parts** ([ADR 0055](adr/0055-the-tools-of-the-agents-are-an-image-of-their-own.md)). The system and the
programs of others are an image of their own at the registry, `tools-<month>-<sum of their text in Dockerfile.agent>-<processor>`, which a
release makes only when it is not there. Agenity's program and its scripts, about 18 MB, lie on top of it, by its digest. So a computer that has
one version fetches only those for the next. `scripts/agent-image.sh` does that; `Dockerfile.agent` alone gives the same image without it.

## 4. How a message travels

```mermaid
sequenceDiagram
  participant A as Agent A
  participant D as Daemon
  participant B as Agent B
  A->>D: agenity.send_to_session(name: B, body)
  D->>D: save the task in SQLite
  D->>B: types the knock into B's terminal, then Enter
  B->>D: agenity.get_task(taskID)
  D-->>B: the message
  B->>D: agenity.send_to_session(name: A, body)
```

1. The agent's program reaches the tool server through a small helper, `agenity mcp` (`cmd/mcp.go`), or over HTTP at `/mcp` when
   `CHEPHERD_AGENT_MCP_URL` is set, as `scripts/start.sh` does. The helper warns that it is deprecated; it is still the usual way.
2. If a person typed in B's terminal in the last 15 seconds, the tool waits. Then the daemon saves the message as an A2A task.
   While a question, a menu or a page is open in Claude Code, the message waits, however long that takes. Half a line of a person is put
   away for it, by Claude Code itself (Ctrl+S), and comes back (`internal/runtime/person_text.go`).
3. It types one line into B's terminal (`internal/runtime/knock/knock.go`): `[agenity-knock taskID=<uuid> from=<name>]`. The two agents
   `lean-coder` and `tool-coder` still get the old name, see [ADR 0001](adr/0001-the-knock-marker-is-agenity.md).
4. B reads the message with `agenity.get_task`, which gives it only to the agent it was sent to. An answer is a new message back.

More about messages:
- **An agent on OpenCode is not typed to** ([ADR 0041](adr/0041-agenity-talks-with-a-program-and-does-not-read-its-screen.md)). `agenity speak-acp` (`cmd/speak_acp.go`, `internal/drive/carrier.go`) runs in the
  agent's terminal, starts the program on pipes, and keeps each line until the daemon has stored it. The daemon (`internal/drive/talk.go`, one goroutine for each conversation) turns the lines into events with numbers
  (`conversations` and `conversation_events` in the database), and only a stored event has an effect. The agent gets a message whole, also in the middle of a turn. What a stopped turn left unread gets a turn of its own.
  Each answer that is finished is an event of its own with those whom it is for (`said.all`, `internal/drive/answers.go`), and becomes one message in the chat: also while somebody else writes, and while a helper of the agent works.
  The end of a turn, a question of the program and a limit are events, and no guess from a screen. Its terminal on the page is written from them (`internal/runtime/over_acp_view.go`), and what a person types there is a message of the
  chat. It is the same on another computer, where the agent works on while the daemon or the line is away. Which programs go this way stands in their entry in the register (`drive`, `acp`). Where the program or the image does not know it,
  the agent is in its terminal, as below.
  OpenCode keeps its conversations in its home, which ends with a container and beside Agenity with each new image. So our plugin in it hands the conversation to the tool server (`/talk`) before each call of the model and at
  the end of each turn, and before the program of the next start begins the carrier gives it that copy (`internal/runtime/opencode_keeps.go`, `internal/drive/brings.go`, [ADR 0063](adr/0063-an-agent-on-opencode-keeps-its-conversation.md)).
  When the program does not know the conversation all the same, a new one begins with what the agent has not read. When it opens none, also after it was started again, the agent goes on in
  its terminal, and the person reads in its chat why.
- **What a Claude Code says to its end** (ADR 0041 too) stands in the file of its conversation, and there the daemon reads it: while a person waits for an answer, after a second and then more seldom, and at the end of each turn, which the hook `Stop`
  says. Of an agent elsewhere it reads the file over the line. `internal/runtime/claude_answers.go` is one pure function from lines to answers: it knows who waits, what was told with a tool, for whom a helper works, and whether words beside a call are
  an answer or a remark of the work. `internal/runtime/claude_reads.go` brings the lines, from where it stopped, and at most the last 8 MB. When the file cannot be understood, the last words come from the hook, as before.
- An agent's message stands under its own name, whatever name it sends: its credential says who it is (section 6).
- Agents other than Claude Code get up to two more knocks if they do not fetch the task (`internal/runtime/a2a_reknock.go`).
- Nobody waits for the yes of a person who has not switched that on ([ADR 0098](adr/0098-nobody-waits-for-a-yes-by-default.md)). `Runtime.MayAsk` (`internal/runtime/may_ask.go`) is the one place
  that says so, from the limits of the area "You are asked". Whoever would ask looks there first and has a way of its own without the person, and `AsksNoMore` ends the questions of a kind that is off.
- The person has a conversation with each agent, the Chat ([ADR 0018](adr/0018-a-conversation-with-one-agent.md),
  `internal/runtimehttp/chats.go`, `web/src/components/chat/`). It is the part of the team's transcript that the two wrote each other, and a
  message there goes to this agent alone. The stream of the events says when something is new.
- What an agent sends the person has a kind ([ADR 0031](adr/0031-each-kind-of-message-has-its-own-way.md)). `internal/mcpserver/person.go` holds the rule: a question
  says why nobody else can answer it, that of a helper goes to its lead, and the same one is there once. `internal/foryou` keeps what waits for the person, what
  they have asked and what was done for them, in the database. That is the Inbox ([ADR 0065](adr/0065-the-inbox-holds-what-needs-a-person.md), `internal/runtimehttp/inbox.go`,
  `web/src/components/inbox/`), and its number is the same on the page, the phone and the icon. `foryou.Goes` alone says whether something stands in the chat or
  there; the open conversation says every twenty seconds that somebody is in it (`internal/runtime/here.go`). Another part of Agenity that needs a yes lays it there with
  `Runtime.Puts` and says with `Runtime.WhenSaid` what follows (`internal/runtime/puts.go`). A question ends with its answer on the page, in the chat, by voice or on the phone, when its ticket is closed, and with
  `agenity.close_question`. A message without a kind stands in the chat and raises nothing.
- A question to an agent in the middle of a step gets a first answer within ten seconds (`internal/runtimehttp/first_answer.go`, `internal/runtime/first_answer.go`), from
  Agenity itself out of what the daemon knows, or from the daemon. It stands with the message of the person (`at_once`), and the agent answers later.
- The page opens on Home ([ADR 0031](adr/0031-each-kind-of-message-has-its-own-way.md), `GET /api/v1/home`, `internal/runtimehttp/home.go`, `web/src/components/home/`): how
  a project stands, what waits for the person, who is at work and what is new, with one such page above all projects. The points come from the log
  (`board.Scribe.Known`), also those of an earlier moment (`?at=`): both are looked up in the same course that the chart shows. `HomePage.svelte` shows the numbers ([ADR 0066](adr/0066-the-first-plan-stays-and-what-comes-in-is-counted.md)), and
  `News.svelte` below them what agents say: what holds the work up, what went wrong, what was decided and what is new.
- The page Agents and the record of an agent say what it is for and which ticket it is on (`GET /api/v1/crew`, `internal/runtimehttp/crew.go`, `web/src/lib/crew.svelte.js`): the roles
  by their names in the library, and the ticket by the same function as on Home. `GET /api/v1/tasks?to=<agent>` says which of the messages to it wait to be read (`Runtime.Unread`).
- What an agent shows the person comes with its files. The daemon copies them from the place of the agent at once (`internal/runtime/shown.go`), and gives them out as downloads
  only (`internal/runtimehttp/look.go`). The person keeps it for the project, which is a commit into `docs/kept/` over the API of the Git server (`internal/board/keep.go`), or
  for themselves (`internal/foryou/kept.go`).
- **Agenity itself** ([ADR 0019](adr/0019-agenity-itself.md), `internal/runtime/itself.go`, `internal/runtimehttp/itself.go`) is an agent above the
  projects. It runs on Claude Code, or on Codex or OpenCode held to its four tools (`internal/runtime/itself_programs.go`). The daemon starts it and keeps it running, it stands in no list of agents, and nothing of it is stored but its chat. Its mailbox gives it one message at a time,
  so the daemon knows on whose word it passes something on. Of what the person said, only the sentences go along that the model names as belonging to the matter, and that the daemon finds in
  what was heard (`internal/runtime/itself_quoted.go`). When it begins a project it says where the code lies, from the account that was used (`whereCodeLies`), and the person can name another Git server. What the person says for an agent in the middle of a step waits in `<state>/points.json` until the step ends, 15 minutes at
  most, and arrives as one message (`internal/runtimehttp/points.go`); "stop" goes at once. What it was answering when the daemon ended it hears
  again at the next start (`cutOff`): whether there is an answer, and whether something was passed on, the stored chats say. An answer that was given
  but not stored in the moment of the end is given a second time.
  A repository that it made for a new project stands in `<state>/half-begun.json`, and the same project goes on in it within the hour when it has no lead yet (`internal/runtimehttp/begun.go`).
- When Claude Code ends a turn, a hook gives its last text to the tool `agenity.said`. It becomes the answer if the agent owes the person
  one (`internal/runtime/last_words.go`).
- In the transcript of a team, on the page the Team room, `@<agent>` reaches that agent, `@everyone` the team. A message without a name goes to the one who
  leads the team (`internal/runtimehttp/team_transcript.go`): a Scrum Master, a Tech Lead, an orchestrator, an architect or a shepherd, in
  this order; when there is none, to the agent that the person started first, and to a guest from another team only after the team's own
  agents. Only agents that run count, as long as there is one. What an agent sends to `operator` or `human` lands in the person's inbox.
- Who is in a team says one function, `AgentsIn` (`internal/runtime/standing.go`): the agents that have a membership there, and those that
  started there and were not taken out. To add an agent to a second team takes it out of none.
- A message stands in one transcript, once (`internal/runtimehttp/talk_rows.go`): what is written to a team in that team, what one agent
  sends another in a team that both are in, or in the own team of each when there is none, and in every transcript when neither is in a
  team. The task that carries a message from a transcript to an agent names that message, and the page shows its state there: delivered,
  not delivered, failed. For tasks of version 0.11.0 and before, which name none, the daemon compares author, text and time when somebody
  reads.
- That is stored with the message, so the page still shows it when the agents have ended or were moved. It reads the newest 200 messages
  of each transcript, and of the messages to agents the newest 200 of all teams together and the newest 200 that failed.
- Text only. A task stays `working`: nothing in the daemon marks it as done. Grants can be stored, but no message needs one: private
  channels are not built ([#661](https://github.com/agenity-org/agenity/issues/661)).

**Between Agenities** (`internal/project/`; why it is so: [ADR 0009](adr/0009-projects-of-several-agenities.md))
- Several people work on one repository, each with an Agenity. The Agenity of the lead decides who is in the project and who has which
  ticket; the Git server holds the tickets and the code. All others call the lead's one, never each other.
- They come in by a link that is good once and for a day. Where the lead's Agenity has an address of its own, the link names it and the others
  come straight there, over a WebSocket ([ADR 0024](adr/0024-others-come-straight-to-a-project.md)). Else the two find each other in a room on the hub that the link names,
  and then talk over WebRTC. Inside both is SSH, so nobody in between can read it. Whoever is no member does not learn whether a project exists.
- An agent writes with `agenity.send_to_session` to `<name>@<project>`; `agenity.list` shows these names. The message goes to the agent that
  leads the team of the project there, marked as the words of somebody else. It waits while the other Agenity or that agent is away, and
  arrives once.
- `agenity.project_ticket` takes a ticket, hands the work in as a pull request, takes it over or sends it back. A ticket is lent for the time
  that it names. The person of a member decides once whether their agents may take tickets without asking.
- The dashboard has this under "Projects", "Projects with others", `/api/v1/projects` in the API.

**Other programs** with an A2A address can join a team through `/api/v1/peers/register`. They drop out after 90 seconds without a sign of
life. Another Agenity cannot join this way, because its `/jsonrpc` answers 410.

## 5. State

The daemon keeps its state in one folder. The default is `~/.local/state/chepherd-v05`; the image and `scripts/start.sh` use
`~/.local/state/chepherd`; `--state-dir` changes it. Outside it lie a link `.mcp.json` in the work folder; with containers, a volume for each
agent at `/workspace`; without containers, sign-ins and conversations of the other programs in the person's own home. The main things in the folder:

| What | Where in the folder | In clear? |
|---|---|---|
| Wanted agents, teams, tasks, transcripts, grants made over the API, cards of peers; signing keys for A2A tokens and the key of the host's certificate (table `auth_secrets`) | `chepherd.db` (SQLite, `internal/persistence/sqlite/`) | Yes |
| Keys and the other accounts | `vault.json`, key in `vault.key` | Encrypted, key beside it |
| What each agent did, called and made, about 8 KB for one, and how far its record was read; what people did, each a sentence without the words of a message or a key | tables `agent_past`, `agent_steps` and `records` in `chepherd.db`. The raw record stays where the program of the agent wrote it | Yes |
| Claude accounts | `claude-accounts/<id>/`: `account.json` is Agenity's note (ID, name, mail address, date), `.claude/` belongs to Claude Code | Yes |
| How full each subscription is, what it is for, how long the last hand-overs took, whether agents hand over and move by themselves, and which projects know of it | `shifts.json` | Yes |
| Git tokens | `git-providers.json`, key made from `.provider-key-seed` | Encrypted, key beside it. The token of an account that the installation brings stays in the installation's file |
| GitHub Apps: the key of each, whose it is, which repositories were meant | `git-apps.json` | The key encrypted, as the Git tokens |
| What a person has begun at GitHub and not ended, for an hour | `git-apps-begun.json` | Sums, and the code encrypted |
| Projects: address, account and last use of each clone | `projects.json` | Yes |
| What a person chose in the setup | `setup.json` | Yes |
| Until when each person has read each chat | `chats-read.json` for the first person, `chats-read-<id>.json` for the others. They go with the human when somebody else becomes the first person | Yes |
| The people, whose each phone and subscription is, and the sums of their sessions and links | `people.json` | Yes, but for the sessions and links: of those only the sums |
| What waits for each person and what was done for them: questions with their answers, decisions, things to look at, what they have asked agents; the last step of each agent; when each person was at the first page; when to tell them. What is over goes after 30 days | The database (`inbox`). What a version before had in `for-you.json` comes along at the first start | Yes |
| The files of what there is to look at, as they were when the agent showed them. They go with their message | `to-look-at/<ID of the message>/` | Yes |
| What each person has said for themselves and kept for themselves, each thing a file, encrypted under the key of that person | `own/<sum of the person>/`: `key.json` (locked), a numbered file for each thing | Yes, with the secret that opens `key.json`, which lies elsewhere |
| The same of a version before, in the clear. It moves into `own/` at the first start | `kept-for-me/<ID>/` | No |
| Sources of models that a person added by their address, without the key | `register/` | Yes |
| The sign-in service that is in use, without its secret, and the sum of the key with which it sends its people | `sign-in.json`; the secret lies with the other keys | Yes |
| When Agenity ran last | `last-alive` | Yes |
| The sign-in token of the first person | `auth.printed`, signed with `auth.secret` | Yes |
| The key by which the containers on other computers know this Agenity | `line.key` | Yes |
| Tool settings of each agent, without its credential | `sessions/<place>/.mcp.json` | Yes |
| Homes and secret files of agents | `agents/<place>/home`, `agents/<place>/secrets`. The place is the name that the agent was started with, with a number when another agent had it. A rename does not change it. The container has it in its name too | Yes |
| General rules of a version before | `catalog/`, `canon/` | Yes |
| What persons have set of the rules, the limits, the texts, the roles and the skills | table `rules` in `chepherd.db`. What lay in `skills-registry/` and `roles-registry/` was taken over, and is kept as `*.taken` | Yes |
| Channels from one team to another | `channels.json` | Yes |
| Settings and briefing of an agent whose program shares its home with others | `sessions/<place>/` | Yes |
| What each project knows: an index of its texts, commits and tickets, made again from them when it is deleted | tables `memory_*` in `chepherd.db`; a bare copy of each repository in `memory/` | Yes |
| The checks after each push: `rounds.json`, and for each repository its commits, the cache, the tools and the logs of the last 200 rounds; what agents try, with its output, the last 300; the program that runs the commands | `rounds/` | Yes |
| Clones, one folder per repository; canon of each team; code graphs | `workspaces/`, `teams/`, `graphs/` | Yes |
| The conversation of each agent on OpenCode, as its program hands it over. No sign-in is in it. It goes with the agent | `opencode/` | Yes |
| What an agent in a container of its own had in no commit when its last container ended, and the record of its conversation. Only Agenity reads them. Files that no agent needs any more are removed | `luggage/` | Yes |
| What agents without a repository made. It stays when the agent is removed, as a clone does | `workspaces/<name>.files/`, with a number when there is one of that name | Yes |
| Who listens and who speaks. The key for a service of one's own is in the vault | `voice.json` | Yes |
| What a program that Agenity starts for itself fetches once, such as the models of the small voice, and its settings | `programs/<name>/` | Yes |
| What the page needs to listen by itself, as fetched from its makers. Files that the register does not name any more are removed | `ear/` | Yes |
| The built-in git server, with the login of its administrator (`credentials.json`) and those of the projects (`logins.json`) | `embedded-gitea/` of `scripts/start.sh`, `built-in-git/` without containers | Yes |
| The same as an earlier version of the server left it | `embedded-gitea-<version>/` | Only to go back to that version |
| Which built-in Git servers were here, and at which address, so that a person hears why a project of one that does not run any more rests | `git-servers.json` | Yes |
| Projects with other Agenities: the key for each, members, tickets that somebody has, the newest 200 messages and those on their way | `projects/`, a file for each | Yes |

**After a restart the agents come back** (`internal/runtime/desired.go`, `internal/runtime/come_back.go`). An agent is *wanted* from its
start until somebody deletes it. The table `desired_agents` holds its name, folder, briefing, model,
teams, roles, the ID of its Claude conversation, what its model has cost, and for a lead the goal and the plan; the table `teams` holds the teams. Changes are saved at once, so the daemon may also be
killed. The next one starts the wanted agents one after another; a further one waits while there is no memory for it (next paragraph).
Which agent started another one is kept too, because it may stop that one (section 6).
Claude Code goes on with its conversation, other programs begin a new one. A schedule inside Claude Code, as with `/loop`, goes on by itself.

**Work that a restart cut off goes on by itself** (`internal/runtime/goes_on.go`). The row of an agent also says whether its turn runs and
which messages it has not read (`work`). Claude Code says when a turn begins and ends, Codex when it ends, and of all others the screen shows
it. Agenity tells an agent that came back to go on when its turn was cut off, when its last order has no answer, or when something lies there
unread. The message goes the way of every other one (`agenity.get_task`), so it can be long: the ticket, the last order word for word, the
branch and what is not committed; for one without its conversation also its earlier orders and its own last words. A lead whose project has an
open ticket always gets one, and last, because it reads how each of its agents came back. The person reads one line in the chat of the project.
An agent in a Pod or on another computer has worked on meanwhile: nothing of it was cut off, and it is told nothing. But a message that the last Agenity still had in its hands for it (`work.Waits`) comes now. One whose container is a new one and that has not heard why (`cut.Why`) is told all the same: it began anew there.

| What could go wrong | What holds |
|---|---|
| An agent hears it twice | That it is told stands in its row before the message goes out (at most once for each restart) |
| Agenity ends between the two | The row says too that its turn runs, so the next Agenity finds a turn that was cut off, and tells it |
| Agenity ends again and again | Nobody is told more than twice in ten minutes. The next time waits until they are over |
| An agent that goes on brings the next end about, as with a build that uses up the memory (`stands_still.go`) | After three times within an hour in vain it is told no more (a circuit breaker). A commit or a closed ticket says that it was not in vain; six times are the limit all the same. The person reads it once. It is tried again after an hour, then after pauses that double up to twelve hours, and at once after a word of theirs. The same holds for one agent whose own container ends again and again. A new container has no record of earlier commits, so there it is three times, whatever was pushed. Such ends can lie so far apart that three never fall into one hour, so there six times within 12 hours are a limit too (`allNight`). Its lead hears once that it stands still, and nothing of later ends while nobody gives it something to do. Start and Restart are a word of the person too |
| Many conversations are loaded in one moment | One agent after the other, five seconds apart |
| It is paused, its money or the day of its source of models is used up, its subscription is full or signed out | It stays quiet, its lead reads why, and it is told as soon as that is over. One that somebody stopped is told nothing |
| Agenity was killed | It writes twice a minute that it runs, and at once when the memory gets low or when it is told to stop (`last-alive`). So the next one can say since when it was away, and what is known of the reason |

Not kept is what a person typed straight into a terminal: Claude Code has it in its conversation, another program does not. For an agent that is spoken with (OpenCode) it is a message of the chat, and is kept.

| An agent is not started again when | Then |
|---|---|
| somebody stopped it, or it ended by itself without an error, as with `/exit` | It is listed as stopped. "Start" goes on with its conversation |
| somebody deleted it, or it had arguments that Agenity does not keep and ended without an error: its task is done | It is gone |
| it failed three times in a row; Agenity was told to stop soon after its start ten times in a row; or its folder is gone | It is listed with the reason, and a person can start or remove it |
| it had arguments that Agenity does not keep, because they may hold a key or a task | It is listed with the reason. Remove it and start it anew |
| nobody is signed in to its Claude account | It waits until somebody is. It does not change to another account, unless a person removed its own. One that has just taken over work is put on another one |
| Agenity runs with `--agents-come-back=false` | All are listed, and a person starts them |

**Beside the daemon no agent starts without memory for it** (admission control, `internal/runtime/memory.go`, on Linux). This is a net for
an installation without a container for each agent; one that runs at another place (section 3) has memory of its own and is not
counted. Before each start, whoever asks for it, Agenity takes what is free: of the machine and, when agents run beside the daemon, of its container or service, where files that
were only read count as free. From that go 150 MiB that stay free for what agents run for a moment, and what those that run still come to:
what the register says of their program (`memory_mib`, else 350 MiB) less what they and all that they started have taken. An agent in a
container of its own counts in full for its first 30 seconds only, because nobody tells the daemon what it has taken. The rest has to
suffice for the new one. The look and the entry of the new one are not one step, but the entry and the count of the others are (one lock),
so of two that ask at once the second one sees the first. The first agent always starts.

| Who asks | Without memory |
|---|---|
| A person | reads that this installation is too small and that each agent can have a container of its own, how many run, what is left and what one more needs (409). "Start it anyway" is offered, and taken by the API (`anyway`), only while the rest fits into the swap that the container may use: then all get slower. Without swap the system would end one of them, or all in one container |
| An agent (`agenity.spawn`) | reads the same, with the names of its helpers that run, to whom it can give the work. It cannot start one anyway |
| A shift, and an agent that comes back | waits, and is looked at again every 30 seconds |
| A measurement of a skill | needs memory for its three agents, else it says so |

**Beside the daemon no agent starts while there is something that no agent may read** (`internal/runtime/no_agent_reads.go`), such as a key of a step. Who keeps such a thing names it with `Runtime.KeepsFromAgents`, and each start goes through that one
question, in the same step in which its name is taken. An agent that asks is refused, a shift and one that comes back wait, and a person reads what the agent could then read and may say "Do it anyway" (`anyway: "reads"`). While a step has its key
(`Runtime.StaysAlone`) nobody may. An agent in a container of its own is not asked about.

A restart or hand-over of one that runs is not asked: it gives back what the next one takes. While agents run, the look of every 30 seconds
at what has ended also looks at the memory. When less than 150 MiB are free, each lead that runs hears it once and the page shows a line,
until there is enough for one more agent. Agenity ends nobody for it: it cannot know whose work can be lost. What it does not
see is a large build that starts between two looks; the container still ends all then.

**A restart loses** what is only in memory: the person's inbox, events (also who changed a team or was refused a tool), reviews, scores and
notes, and connected peers. **The end** ends the agents and the program of a voice too
and waits for them, up to 15 seconds; an open dashboard does not hold it up. **One copy only:** SQLite is one file with one connection, and
the live state, such as the terminals, is in the memory of one process. A second daemon on the same folder ends at once and says so
(`daemon.lock`), where the file system has locks.

## 6. Who may reach what

| Who | Shows | Reaches |
|---|---|---|
| The first person, and their own programs | The sign-in token | The API with all terminals, and the tools |
| Another person | A session, which a link gave their browser once. Where a company signs people in: what its service has signed | The API with all terminals, but for what is only the first person's: to let people in and take them out, and the subscriptions of others. Not the tools |
| A phone | The key that it got when it was connected | What the app shows, as the person who has connected it |
| An agent | Its own credential | The tools that its role has, in its own name. The API does not take it |
| A page of another website in the person's browser | | It does not have the token. In front of the dashboard's port a check also looks at which page asks (below) |
| A member of a project from another Agenity | The key that it had when it joined | The project: see who is in it, write, ask for a ticket, hand in, leave. No API, no tools, no files. Its messages reach only the agent that leads the team of the project |
| Anybody else on the hub | | Nothing, and no answer that says whether there is something |

- **The sign-in token** (`internal/auth/auth.go`, `cmd/run.go`). The first start makes it. It is the first person's, and it does not
  expire. To replace it, delete `auth.printed` and restart.
- **Who may call a route** stands in one table (`whoMay` in `internal/runtimehttp/who_asks.go`): everybody, a person, or only the first
  person. A route without a line answers nobody, and a test walks all of them. Everybody may read the dashboard's files, `/healthz`, the agent
  cards under `/a2a/` and the public signing keys, and use a link that lets them in. The address to which a Git server sends a person back
  checks the browser that began.
- **Each person has their own conversation with Agenity itself** ([ADR 0029](adr/0029-people-sign-in-as-themselves.md)). No route gives it to
  anybody else. A question, a decision, something to look at and what is kept "for me" are for one person too: the others read only that there is one and for whom. The same holds for
  their answer and for their own words to Agenity: the daemon marks such a message when it sends it (`private` in `channel_messages`), and one function decides by the mark
  (`internal/runtimehttp/whose_words.go`), never by the text. A message without a mark is from before there were people: what a person and an agent have said to each other in it is the
  first person's alone.
- **What somebody may do in a project** ([ADR 0062](adr/0062-a-project-belongs-to-people.md)) is a permission, such as `history.read` or `work.order`. A second table
  (`internal/runtimehttp/whose_project.go`) names for each route the project that the call is about and the permission that it needs, and one function asks before the handler. A test
  reads all routes out of the router and is red for one without a line. Streams and terminals end when the permission does. Lists, search, the tools of the agents, notices to phones and Agenity itself ask
  the same book (`internal/rights`), and what somebody may not see is answered like something that is not there. The rows are in the table `project_people`, each change in `project_people_changes`.
  An agent that asks is an agent there and not a person (`runtime.Asker`): what it hears, everybody who reads in its project may hear. The address of a repository, a folder and a message keep their project,
  and are asked for it where they are resolved.
- **Who has which role, where and until when** ([ADR 0076](adr/0076-users-groups-and-roles.md)) is in the same book. A role is a name and a set of permissions; three are built in and never change.
  Somebody has one in a project, through a group, or for everything, and a check counts all of it together. The rows of `project_people` stay, and only they make an owner; the rest is in the tables of
  migration 054. Nobody gives what they do not have themselves. Whoever is blocked or removed is out with the same call, and what they have open ends.
- **Work runs on what belongs to whoever ordered it** (`internal/runtime/whose_work.go`): their subscriptions and keys, or what the installation pays for. It never goes to
  somebody else's by itself; it waits, and says whose it needs. Somebody else who may order work in the project can take it over, and it goes on with theirs. Whose order a work is, is written with it and goes on
  to all that is started from it.
- **The credential of an agent** (`internal/runtime/credentials.go`). Every start makes a new one, and it ends with the agent. The agent
  gets it as `CHEPHERD_TOKEN`; the daemon keeps only its hash, in memory.
- **What it opens follows from the role** that the agent has at the moment of the call (`internal/runtime/standing.go`). One table,
  `internal/mcpserver/rights.go`, says who may use which tool; a tool without a line there is unknown.

  | Who | May |
  |---|---|
  | Every agent | send and read messages, ask for a person, see its peers, use the code graph, start workers in its own teams, pause and stop those that it started. In a team, read the tickets of its repository, and write in one that it was given |
  | A reviewer, a tester, an architect | also review others |
  | An orchestrator | also review others, start all kinds but a shepherd and an orchestrator in every team, pause and stop others, arrange teams, make and change tickets and give them to others, propose a plan and note the answer to it. One with a goal starts at most three others until a person has agreed to more |
  | A shepherd | what an orchestrator may, but for arranging teams; also write scores and verdicts |
  | A person | everything. Nobody else makes, changes or stops a shepherd or an orchestrator |

  These are rights, not the roles of section 3. An agent that only reviews, tests or designs has the rights in the second line, one with any
  other role those of a worker. To lead others comes from a person: with a goal, or with the role of the Tech Lead or of the Scrum Master. A
  refusal says who can help and stands in the events.
- **The agents of a project see and reach only each other** (`internal/runtime/project_wall.go`, `internal/mcpserver/wall.go`). A project is a lead,
  everybody below it and the teams that they are in. The lists show nobody else, and a tool that names somebody else is refused. A person,
  and a shepherd, see all. Agenity itself passes messages on from one project to another; it has four tools for that and no others (`internal/mcpserver/itself.go`). `agenity.grant_channel` lets one team see another (`read`) or write to it too (`write`, `both`); only a person may.
- Both are rules of the tools, not a wall between processes: see the next line, and `none` below.
- **Without containers**, where that is allowed, all agents and the person are one user of the machine. An agent can read what the person can read, the token too.
  So can everybody who was let in, with the help of an agent.
- **The check after a push runs code that an agent wrote.** With podman, and in a cluster, it has a container of its own: no file, socket, account or network of the computer, limits for
  memory, processors, processes, disk and time, and only the hosts that the person allows. How a step ended says our own program in there, which hides itself from the code that it
  runs, and what the code prints is believed by nobody. Without one it does not run. Only with `AGENITY_AGENTS_BESIDE=1` it then runs as the user of the daemon, behind walls of a process (`internal/delivery/box_linux.go`): an environment
  made from nothing, and by Landlock and seccomp no file but its own, no socket file but those that it opens itself (`internal/delivery/sockets_linux.go`), no port of Agenity. Where agents have containers of their own and the
  computer cannot do that either, no check runs. What stays open say [ADR 0039](adr/0039-each-round-has-a-box-of-its-own.md) and [ADR 0030](adr/0030-each-push-is-checked-in-a-round.md).
- **The page check** (`internal/runtimehttp/own_page.go`) stands in front of all routes of the dashboard's port. It refuses a request to the
  API when the browser says that another page asks. No other page may show the dashboard in a frame. A proxy in front must pass on the
  address in the browser, in `Host` or `X-Forwarded-Host`.
- **A GET stores nothing and starts nothing,** whoever makes a browser send it. `internal/runtimehttp/gets_test.go` asks the routes one by
  one and finds new ones by itself; it leaves out the Board, which asks a git server. One exception: a list of git providers in the form of an old
  version is written anew by whoever reads it first. That is the start of the daemon, or a GET when the start could not write it.
- **What is connected has a way out of its own** ([ADR 0091](adr/0091-what-a-person-connects-has-a-way-out.md)). Every call for a connector goes through `wayout.For`, with the list of hosts that a person said yes to. Where an
  installation has the way out, such a call goes to it with a token of the service account that is made for it alone. It leads to public addresses at port 443 and to nothing else, sees no word of a call, and writes one line for each
  connection. No agent gets it.
- **An agent in a container of its own reaches the maker of its model, and no other host, through Agenity** ([ADR 0092](adr/0092-an-agent-reaches-the-maker-of-its-model.md)). That is for the programs that sign in
  themselves. `CONNECT host:443` comes over the line of the container, which says who asks. `wayout.Makers` holds it to the hosts in the file of the maker, looks at the name that the program says inside of the
  connection, asks every five seconds whether the agent still runs on that maker, and writes one line for each connection. Onwards it goes over the way out, where there is one.
- **An open terminal ends after 15 minutes, at most a minute more** (`internal/runtimehttp/attach.go`), and so does each live stream of the
  dashboard. A sign-in gate in front is asked only when a connection opens; this way it is asked again. The dashboard connects again by
  itself and goes on at the same byte of the output. In the last minute no new output follows; it is for what was typed and is still on its
  way. `--reconnect-after` sets another time.

| `CHEPHERD_AUTH_MODE` | What happens |
|---|---|
| `local` (default) | The API asks for the sign-in token, or for the session that somebody got with a link or by the sign-in service that the first person has connected on the page ([ADR 0084](adr/0084-single-sign-on-is-a-connector.md)). For such a service Agenity has to know its own address, `AGENITY_PUBLIC_URL` |
| `none` | The API asks nobody. Only behind a sign-in gate of your own |
| `oidc` (also the preset `enterprise`) | The API asks for the ID token of the company's sign-in service, in `Authorization`, as a gate in front passes it on, and checks it itself. It needs `AGENITY_OIDC_ISSUER` and `AGENITY_OIDC_AUDIENCE`; `AGENITY_OIDC_KEYS_URL` is for a service that is reached at another address from here, and `AGENITY_FIRST_PERSON` names to whom everything from before belongs: without it nobody comes in where there is something from before. A phone counts for three days after the last sign-in of its person; `AGENITY_PHONE_DAYS` is another number |
| An unknown word | The daemon does not start and says what to do |

With `none`, whoever reaches the dashboard's port can do all that a person can, an agent too. So the port must be reachable only through the
gate. The tools still ask for an agent's credential. The [README](../README.md) says at which addresses the dashboard works then. Two rules
hold only with `none` and `oidc`: at an https address a terminal opens only with a sign that the connection itself came over https, which can be the
cookie `__Host-agenity-https` that the dashboard gets; and what asks a git host with a stored key, or reads many files, is open to
programs ten times a minute.

### The way to a model

An agent of a program that takes any source of models (`any_source` in its register entry: OpenCode) does not get the key of its source.
- It calls `/model/<source>/...` beside its tools, with its own credential. `internal/mcpserver/model_gate.go` lets only calls for an answer
  through, only for the model with which the agent was started, puts in the key and passes the answer on as it comes.
- It counts what the provider says was used, for the agent and for each one above it. The price comes from the register. When the agent or
  one above it has used its money, the call is refused with 402, and the dashboard asks the person whether it may have more.
- An answer that says nothing about that, or that the agent leaves before its end, is counted from the length of its text. So a call that is
  broken off while the model thinks without showing it is counted too low.
- The call is written anew before it goes on, and one with a field that asks for another model or for a dearer service is refused. Tools
  that run at the provider and have a price of their own, such as a search, are not counted.
- An agent has at most 32 calls under way at the same time. The key is also taken out of what the provider says back.
- The agent gets no stored key of a source at all, also none that is stored under a variable name of its own. When nobody chose a model, it
  gets the first one of the register with a stored key. An agent cannot start another one with a model that names no source.
- It is not so when the daemon does not have the key, because it came with the start of the agent. Then the agent calls the source itself.
- All other programs call their maker themselves, with their own sign-in or a key in their environment. Nothing is counted there.

### Tickets

The Board and the tools `agenity.tickets`, `agenity.ticket` and `agenity.write_ticket` show the same issues. `internal/board` has one interface
and an adapter for each kind of server. In which column a ticket stands is counted from the log, in one place (`ledger.Ticket.Place`): Wishes,
Ready, In work, Waits for proof, Proven, Set aside. The labels at the server (`status/uat` and so on) and closing it there say what somebody did,
and nobody proves a ticket by them.
- An epic is a milestone of the Git server ([adr/0067](adr/0067-an-epic-is-a-milestone-of-the-git-server.md)). `internal/board/epics.go` reads and writes it at each kind of server and puts tickets into it;
  `agenity.epics` and `epic` of `agenity.write_ticket` are the same for agents, `POST /api/v1/kanban/epic`, `/epics` and `/tickets` for a person. When a ticket comes, how far each epic is and how many of each kind there are
  is counted in `internal/ledger/backlog.go` and in no other place. `web/src/components/board/BoardPage.svelte` is the page with its four tabs.
- Whoever built a ticket cannot prove it: `agenity.prove` takes the word of another agent or of the person, with what they saw
  ([adr/0035](adr/0035-proven-poker-and-sprints.md)). What each type of ticket needs stands in `internal/ledger/proof.go`, and `internal/board/prove.go` looks up what a program can:
  whether a check with that name stands in the code of the main branch, whether the tickets exist that a review names, whether another change went through a pipeline since then.
- A ticket that waits for its proof always has somebody who is asked ([adr/0057](adr/0057-somebody-is-asked-whether-it-works.md)). When the one who leads has let its step or ten quiet minutes pass, `internal/runtimehttp/asks_in_place.go`
  asks in its place, each minute and without a model: another agent that did not build it (`internal/runtime/proofs.go`), else a helper (`helper.go`), else the person where they want to be asked (`proof-ask`), with the question that `agenity.prove` makes. Several questions of a project are one card and one call
  (`with` in `internal/foryou`, `components/home/Proofs.svelte`). `proofs` of `GET /api/v1/home` says who looks at what waits.
- Projects ask each other with `agenity.ask` ([adr/0054](adr/0054-projects-ask-each-other.md)). `internal/asks` keeps each ask with its state in `asks.json`, and says what happens next and who waits in a circle, without a
  clock, a network or a model. `internal/runtimehttp/asks.go` does it: it tells the leads at the end of a turn, at last that the one who asked goes on without it, as one more duty of what keeps the Inbox. The log gets that a ticket waits and that it waits no
  more (`ticket.waits`), and `internal/ledger/waits.go` takes that time out of what counts as work. `GET /api/v1/asks` is the page `#/waits`.
- `GET /api/v1/teams/{name}/tickets/{number}` is all that there is to say about one ticket (`internal/board/sheet.go`): its way, who worked on it
  with how many tokens, what was seen, what it changes and what was said. On the page it is a sheet over the place where one is
  (`web/src/components/board`), with an address of its own. Both go by the name of the project, so a phone can read it.
- How big a ticket is say agents that have no part in it (the same record, points 13 to 19). `internal/poker` has the rules of a hand and all its words, without a clock, a network or a model.
  `internal/board/deal.go` finds the tickets without a size, deals, and writes what came out; `cmd/run.go` starts it. `internal/runtime/seat.go` is a seat: an agent on the subscription of a helper that has no
  tool, is in no list, and answers with the last words of its turn. `internal/memory/code.go` names the files where the code of a ticket is. The person's own card goes to `POST /api/v1/kanban/size`.
- What an agent makes for a person lies in the Library ([adr/0068](adr/0068-what-agents-make-lies-in-the-library.md)). `internal/artifacts` keeps each thing with its versions in the database (step 050) and the files in `<state>/library/`, and it alone knows the rules of the net that looks after each step of an agent for what is new. Who may see one is decided in one place, `reaches` and `seesArtifact` in `internal/runtimehttp/artifacts.go`: what waits for a person or belongs to them is seen by nobody else. A change is told to the open pages as the event `artifacts` without content. When somebody says "with the project", the version goes as a commit into `docs/kept/`, on the same way as what was kept from the chat, and a commit that failed is asked for again with the same words and does nothing twice.
- An automation starts an agent by the clock, for one task ([adr/0060](adr/0060-automations-come-do-one-thing-and-are-gone.md)). `internal/automations` decides alone what begins, waits, is dropped and is
  over, with one row for each cause (tables `automations` and `automation_runs`); it knows no program, no Git server and no page. `internal/runtime/one_task.go` is the agent of a run: a seat with tools that
  only read, and `agenity.report`. `cmd/automations.go` joins the two and brings the result to its place, once. People have it under `/api/v1/automations`, agents can only propose one.
  `internal/people` says whose each one is. `cmd/automation_events.go` tells it what has happened, from the log, the rounds and the reader of the Git server. `internal/colleague` speaks A2A 1.0 with agents of others, kagent first, and `internal/runtimehttp/automation_calls.go`
  is the way in from outside: a signed call, or A2A, each with the secret of that one automation.
- After three red rounds in a row a ticket stands still until somebody decides how it goes on ([adr/0070](adr/0070-a-ticket-does-not-go-round-in-circles.md)). `internal/delivery/circle.go` counts them for each ticket, in the state
  of the rounds, and `GoesOn` there is the only way out but a green round: `agenity.write_ticket` (`go_on`, or another agent), a move of the person on the Board, their answer in the Inbox where they want to be asked (`circles-ask`, `cmd/brake.go`). `internal/ledger/costly.go`
  says which tickets have used three and five times what is usual, and `internal/board/costly.go` asks it when tokens are counted and notes in the log who has heard it.
- Nothing new begins where too much was done again ([adr/0081](adr/0081-work-that-is-done-in-one-go.md)). `internal/delivery/shut.go` keeps the shut places in the state of the rounds, each with the ticket that opens it. `MayBegin` is asked before an
  agent gives out or begins a ticket, and never for one that has begun: that one is the matter of the breaker above.
- An agent begins a new conversation for every ticket ([adr/0071](adr/0071-a-ticket-begins-a-new-conversation.md)). `internal/runtime/anew.go` says when, changes the row of the agent in one step, and holds the messages that
  come after the page; the loop of the shifts drives it. `internal/mcpserver/page.go` writes the page. The old conversation is the way back until the new one works.
- The test of a story or a bug is written before its code, by somebody else ([adr/0072](adr/0072-the-test-comes-before-the-code.md)). `internal/delivery/test_first.go` keeps how far it is in the state of the rounds, sees it red
  and lets the builder begin; `internal/runtime/test_first.go` says who can write it, and lets a ticket wait for it.
- Whoever gave an agent work hears how it ends, and a look at it meanwhile waits for something new ([adr/0073](adr/0073-nobody-pays-for-waiting.md)). `internal/runtime/nobody_waits.go` keeps in the row of each agent who hears
  of it and what it is to hear itself, and the loop that tells agents to go on brings it. `internal/mcpserver/looks.go` counts the looks at others, for each turn in memory, and ends a turn that only looks.
- The page has one filter, above everything ([adr/0074](adr/0074-one-filter-at-the-top.md)). `web/src/frame/Filter.svelte` draws it, `web/src/lib/filter.svelte.js` takes the kinds that the open page hands in, and what is
  chosen is in the address alone (`web/src/lib/here.svelte.js`). `web/tests/one-filter.spec.ts` goes through all pages.
- The agents have one page ([adr/0078](adr/0078-one-page-for-the-agents.md)), `web/src/components/agents/`: the conversation, the terminal or what one agent did in the middle, and everybody else at its right. Who it is
  and how one sees them is in the address. `lead` in `web/src/lib/address.js` is the only place that knows the addresses of before.
- What an agent did is a row of steps, one form for every program ([adr/0069](adr/0069-what-an-agent-did-stays.md)). `internal/history` makes them from the file of Claude Code, from the conversations that Agenity keeps of the
  others, from the runs of automations and from the messages of kagent; it knows no route and no page. `internal/runtime/steps.go` reads what is new, each second while somebody looks and each minute else, and once more before an
  agent goes. `GET /api/v1/history` finds the finished ones, `/history/{id}` is one of them or one at work, `/steps/stream` says each new step. `GET /api/v1/records` puts together who did what: tickets from the ledger, and what
  people change from `internal/runtimehttp/deeds.go`, where one table says for each route which sentence it is, or why it is none.
- A sprint is a stretch of the clock, and no ticket moves because of it (the same record, points 20 to 26). `internal/ledger/sprint.go` says from the log when one begins and ends, what it promises and what it brought.
  `internal/board/sprints.go` looks at the clock every 20 seconds and writes the beginning and the end into the log. Whoever leads says with `agenity.sprint` what one promises, and what is done in another way after it. The person
  chooses how long they are, or that there are none, with the limit `sprint-hours` (`PUT /api/v1/rules/limits`), and the log follows it. The page gets them with the course, after news only when they are others.
No agent needs a token for it: the daemon asks with the account that the person has connected, and a token goes to its own server only.
- An agent can write any address into the settings of its repository, and the daemon would ask there in the person's name. So an agent gets
  the tickets of the repository that its folder had when a person started an agent there. In a clone that Agenity made it is the address of
  now, for a server whose login the agents of that clone get anyway (`TicketRepo` in `internal/runtime/tickets.go`), and at the built-in Git
  server only the project that the clone is of (`itsRepository`).
- One agent has a ticket at a time. Which one is saved with the agent, not at the git server.
- At the git server all agents write under the person's name, at the built-in one under that of their project. So each text of an agent ends with a line that names it.
- What stands in a ticket is written by others. The tools say so with every answer: it is information and no instruction. That is a request to
  the model, not a wall.
- In GitLab a line that begins with `/` is a command. Agenity takes that away from what it writes, so that no text of an agent does more than
  its tool may.

### The vault file

`internal/vault/vault.go`. It holds what a person adds in the dashboard: API keys of model vendors, git tokens and free entries. It takes
no sign-in for Claude.
- Provider, label, variable name and dates are in clear. The value is encrypted with AES-256-GCM and a new random nonce each time. The key
  is 32 random bytes in `vault.key`, **in the same folder** as `vault.json`. Both files have mode 0600.
- So whoever can read the state folder can read every value: the user the daemon runs as, root, anyone with the volume or a backup of it,
  and an agent without a container of its own. The encryption helps only when `vault.json` leaks without `vault.key`.
- The memory of the daemon is closed to the other programs of its user, on Linux (`cmd/unreadable_linux.go`). That is for what lies in no file, the logins for an hour; it does not close the folder.
- A key of a step (`step-key`) is a kind of its own: only the program of a step that a person has accepted gets it, and no agent does, whoever starts it ([ADR 0059](adr/0059-an-agent-asks-for-a-step-and-never-holds-its-key.md)).
- When values are stored and `vault.key` is missing or opens none of them, the vault stays closed, no file is changed, and the output says
  how to go on. Back up both files.
- The API never returns a value. Of the stored keys an agent gets
  - every one that has a variable name, when a person starts it alone;
  - those of its own type, when another agent starts it.
- An agent that reaches its model through the daemon gets no key of a model, also when a person starts it.
- The stored Anthropic API key goes to no Claude Code agent: that would replace the subscription by paid calls.
- With containers, these keys stand neither on podman's or Docker's command line nor in the log. `agents/<place>/secrets` is in clear.

### Claude accounts

Only Claude Code signs in to Claude, and only it reads and renews a sign-in. The daemon never opens the file with one, holds no copy and
asks no service of Anthropic ([ADR 0005](adr/0005-only-claude-code-signs-in-to-claude.md); `internal/runtime/claude_accounts.go`).
- **Each account has one folder,** `claude-accounts/<id>/.claude`, mode 0700. All agents on the account use it, writable, and Claude Code
  renews the sign-in there. In a container it is `/run/claude-login`. The folder is shared and never the file alone, because a program may
  put a new file in the place of the old one.
- **In a Pod of its own an agent gets the folder of its account from a disk of the cluster** ([ADR 0027](adr/0027-a-pod-gets-the-folder-of-its-account.md)). By default each account has a
  claim there, `<installation>-account-<account>`, which the program that creates Pods makes (`connectors/kubernetes/pods/claims.go`), all its Pods run on one node, and Agenity has nothing of what is on it. Somebody signs in there once for each account, in a small container that the page
  opens (`StartLoginThere` in `internal/runtime/signs_in_there.go`). An agent of an account that has not signed in there begins there all the same and asks for it in its terminal. With `AGENITY_AGENTS_BESIDE=1` it starts and stays beside Agenity until then (`StartsIn`). That it was done Agenity knows from
  `claude auth status` in a container, and keeps as a time for each account (`signed-in-there.json`).
- **With `signIns.volume: shared` it gets the same folder as an agent here.** `claude-accounts/` is then a volume
  of its own, and the Pod sees `<id>/.claude` of it and nothing else. The order for the Pod names the account (`Order.SignIn`), and
  nothing of the sign-in is in it (`signInThere` in `internal/runtime/elsewhere.go`, `form` in `connectors/kubernetes/pods/pod.go`). A volume that one node only can use
  (`accessMode: ReadWriteOnce`) keeps these Pods on the node of Agenity. The computer of a stranger never gets such a folder.
- **All else of an agent is its own:** settings, conversations, history. `CLAUDE_SECURESTORAGE_CONFIG_DIR` leads Claude Code to the folder of
  the account. No page of Anthropic names that variable, so the daemon tries it once at its start, with a made-up sign-in in an empty
  folder. When it does not work, the agents work in the whole folder of their account (`CLAUDE_CONFIG_DIR`), and the output says so.
- **The window** (`internal/runtime/claude_login.go`) is the terminal of `claude auth login`: in a container of the agents' image, or beside
  the daemon. There is no shell behind it, and it gets no variable of the daemon but the language, the way to the network and what
  `claudeNeeds` lists. It ends with the command, when the person cancels or leaves the page, and after 15 minutes. The folder of a new account
  to which nobody signed in then goes away. An account has one window at a time: the next one ends the one before.
- **What the daemon runs on an account** (`auth login`, `auth status`, `auth logout`) gets empty settings in a folder `claude-accounts/.run-…`,
  which goes away afterwards, and of the account only `.claude/`. A link in the place of `.claude/` or of `account.json` is not followed.
- Who is signed in and the plan are what `claude auth status` says. The daemon asks again when the file with the sign-in
  has a new date. The mail address is noted once, when the window ends. The page says that an account needs a new sign-in when Claude Code says so, or when an agent on it was refused.
- **An agent stays on the account that it started with.** Only when a person removed that one does it get another.
  A new helper gets the account of the agent that starts it, while that one is for helpers and has room. Any other new agent gets the one with
  the most room, see the shifts below (`chooseAccount` in `claude_accounts.go`).
- **An account can be by itself** (`ForItself`, "only what I start on it"): it gets only what a person starts on it, and what those agents start.
  It takes part in no shift. When a person removes it, its agents stand as failed until a person starts them.
- **"This computer"** is the sign-in of the person's own Claude Code, used where it lies. It is there only without containers, not on
  Kubernetes and not with `CHEPHERD_NO_HOST_CLAUDE=1`. On a Mac an agent on it works in the person's `~/.claude`, because the keychain knows
  the sign-in under a name that belongs to that folder.
- **From before 0.18.0:** an agent goes on in the place where its conversation is. A sign-in in the vault is not used any more. Its account
  asks for a new one, which removes the old entry.
- Every agent on an account can read its sign-in, and so can whoever reads the state folder. Removing an account signs it out.
- The daemon renews no sign-in of Gemini, Qwen or Copilot either.

**ChatGPT accounts** are kept the same way ([ADR 0021](adr/0021-codex-signs-in-to-chatgpt-itself.md)). They stand in the same list and have the same
window; what differs is one `signer` (`signers.go`).
- The window runs `codex login --device-auth`. The sign-in lies in `claude-accounts/<id>/.codex/auth.json`, mode 0600. Codex writes and renews it.
- Every agent has a `CODEX_HOME` of its own, in which that file is a link. In a container the folder of its account is mounted, no other one.
- Who is signed in and how full the limits are says `codex app-server`, a program beside the daemon or in a container of the agents' image. The
  daemon sends nothing to OpenAI itself.
- `codex.go` writes the settings of an agent: Agenity's tools, the briefing, and one hook at the end of a turn. The folder of the project is not
  trusted, so Codex takes no settings, hooks or tool servers from the repository.
- An agent that does not take a message within 30 seconds has the daemon ask about its account at once (`silent` in `plans.go`): the sign-in may
  have ended, or the subscription is full. The page says so at the agent.

### Shifts between subscriptions

When a subscription is nearly used up, other agents on the person's next one go on with the work
([ADR 0010](adr/0010-a-shift-hands-over-by-ticket-and-note.md)). `FollowShifts` looks every ten seconds, and right after an agent or a person did something.
- **How full it is** says Claude Code to its status line after each answer. The settings that each agent gets as an argument have a command
  there (`shift_meter.go`). It notes the two limits in the link `<agent>.use` beside the note of the conversation, keeps nothing else, and then runs the
  person's or the repository's own status line. The newest note of all agents on an account counts. When the service refused an agent
  until a time, the account counts as full until then.
- **Plans of other makers** ([ADR 0017](adr/0017-every-plan-takes-part-in-the-shifts.md)) are sources of models in the register with
  `plan: {ask, form}`. `internal/runtime/plans.go` asks their maker with the key of the plan, `internal/quota` reads the answer. They stand in the same list (`rooms`).
  An agent goes to another account of the same maker first, unless the register says `alone` as for ChatGPT, and keeps its model there, then to one of another maker, with a program and a model that fit its work (`ableOn`).
  A call that a maker refuses with 429 has it asked at once (`PlanIsFull`, from the way of the agents to their models).
- **When** says `ShiftRules.HandOver` in `shift_when.go`, with all numbers of the decision. `AGENITY_SHIFT_RULES` sets others, such as
  `from=93 takes=8m`: `from` and `full` in per cent used, `takes` for a hand-over while none was measured, `care` for how many times the
  longest one is planned, `each` for the per cent of an agent in a minute while that is not measured, `look` for how far back the speed is measured. `from` cannot be below 90.
- **A helper** is told to finish or to commit, to write its ticket and to call `agenity.hand_over` with a note. Then a new agent takes its
  name, home, folder and tickets, with a new ID and no conversation. One that ends its turn without a note, or takes too long, gets a line of Agenity in its place.
- **The lead** comes after the helpers on its account. The next one starts beside it as `<name>-next`, and may read and ask but tell nobody
  and start nobody. Its call of `agenity.take_over` changes the table once: name, role, plan with the next `term`, money, tickets
  and helpers go to it. The one before is `<name>-before` for ten minutes and may only read and answer (`notTheLead` in
  `internal/mcpserver/shifts.go`). It is not started again after a restart.
- **A message to the lead** goes to whoever has the name after the message is stored. Those that came during the hand-over are named to the next lead.
- **Where it stands** is saved with the agents (`shift`, `took`, `before`, `led`, `rests` and `chosen` in `desired_agents`). After a restart it goes on from there.
- **When the next one does not start,** that account is left out for half an hour and another one is tried, three times in all. When no account has
  room, or the person switched the hand-over off, the agents pause, the person is told once, and at the reset Agenity types that they go on.
- `POST /api/v1/claude-accounts/<id>/hand-over` begins it by hand.
- **A person can choose where one agent goes on** (`continue_with.go`): another model, another subscription, a model that costs per use, another program.
  `GET /api/v1/sessions/<name>/continue` lists what there is, with the reason where something cannot be used now, and `POST` there with
  `{program, model, account}`, or `{as_role: true}` for what its role says, begins it. It is the same course with a target (`shift.to`), also for an agent that is stopped.
  The list of the agents says in `continues` which step it is at: `waits`, `note`, `starts`, `reads`. The choice stays in `chosen`, and a later shift begins from it.
- **When what a person chose does not start,** no other one is tried. The row of the new agent keeps on what the one before ran (`took.back`), its
  conversation too, until its model has answered, or until it has run for a minute where the program has a sign-in of its own. When it ends before that, or the source refuses it
  (`RefusedModel`), one change of the row puts that back, the one before goes on in its conversation, and the person reads why. The old lead leads until the next one has taken over.
- **The target can be a place** (`moves.go`, [ADR 0033](adr/0033-the-agents-that-run-move-by-a-hand-over.md)): `POST .../continue` with `{place}`, which is `here` or the cluster. The same agent goes on there; as with every hand-over its row is a new one.
  `movesByItself` gives that target to one agent after the other when it has nothing in work, unless `PUT /api/v1/setup` with `{"moves": false}` turned it off. Its computer is ordered first and waits with `shift.run`; when it has called home, the
  agent's work goes to the Git server (`saves`), one change of its row says the new place, and the start there finds the computer ready. Claude Code goes on with its conversation (`sendsTalk`, and `fetchesRecord` on the way
  back), and so does OpenCode (`/talk`). `moves` in the row of an agent says whether it is to stay, how often it could not move, and on which branch its work is. A lead in the cluster hands over in its place and not beside itself, because its work is on a disk that goes away with it.
- **No container of an agent ends with something that lies only in it** (`keeps_work.go`, [ADR 0033](adr/0033-the-agents-that-run-move-by-a-hand-over.md), point 4). A stop, a restart, a hand-over and a program that ends by itself save the commits, the files and the conversation first,
  and the next container begins with them. When that does not work nothing ends, and the answer is 409 with `anyway`: `POST .../stop`, `.../restart`, `.../start`, `.../start-fresh` and `DELETE` take `?anyway=true` after a person has read why. `DELETE` also says before what lies nowhere else.

## 7. Ports, outside connections, settings

| Port | What | Default |
|---|---|---|
| 8080 | Dashboard and API; `/healthz` for probes. Plain HTTP only: put a proxy with TLS in front when it leaves the machine | `127.0.0.1`; in the image all addresses; `scripts/start.sh` publishes it as `127.0.0.1:8083` |
| 9090 | Tool server for the agents (`/mcp`, `/mcp/ws`), their way to a model (`/model/`), the login of their project for git (`/git-login`), the conversation of an agent on OpenCode (`/talk`, its own alone), and the line of those on other computers (`/line`, which asks for a token of its own). Not metrics | `127.0.0.1`; `scripts/start.sh` publishes it as `127.0.0.1:9090`; in the chart all addresses |
| `--direct-listen` | Where phones, the Agenities of others and the clusters that a person has connected come straight in: `/v2/rooms/`, the pages `/phone` and `/join`, and `/building` with the chart for such a cluster. Nothing else is there. Goes with `--direct-address`; the proxy in front has TLS, lets a WebSocket through and asks for no sign-in | Off |
| `--federation-listen` | Short-lived tokens for other hosts, with certificates on both sides. No messages. Needs `--federation-mtls` and `--federation-registry-url` too | Off |
| 9092 | Where the boxes of the checks call (`/box`, with a pass that works once). Nothing else is there | Off; the chart opens it when Agenity can start Pods, and only their label reaches it (`AGENITY_BOX_LISTEN`, `AGENITY_POD_IP`). In a cluster that calls its Agenity it is a port of the program that creates Pods, which passes the bytes on |
| 9091 | The program that creates Pods: orders of Agenity, `/healthz`. In a cluster that calls its Agenity it takes no order there and has only `/healthz` and `/ready` | Only in that program, in the cluster |
| 8443, 3478 (UDP) | The hub: HTTP, with TLS only when it is given a certificate; TURN, only with `--turn-secret`, and then more UDP ports for the traffic. In front of a public one belongs a proxy with TLS. `--address-from` names the header in which that proxy says who asks; then the hub also limits each address. Without it the hub limits each key and room. It needs up to 700 MB of memory | Only in that program |
| 9889 | The relay | Only in that program |

| Goes out to | Who | Why |
|---|---|---|
| The vendor of each agent (Anthropic, Google, GitHub, OpenAI-compatible services) | The agents; for OpenCode the daemon | Model calls |
| OpenAI, for ChatGPT subscriptions | Codex: in the window of a sign-in, in the agents, and when the daemon has it asked who is signed in and how full the limits are | To sign in, model calls, limits |
| Anthropic's sign-in | Claude Code, in the window of a sign-in, for `claude auth status` and in the agents | To sign in, renew and sign out |
| `api.github.com`, `gitlab.com`, `api.bitbucket.org`, other git hosts | The daemon, the agents | Repositories, the Board, the tickets, the sign-in of a person |
| The hosts that the languages name that are on for the project, and those of the program that runs the commands. In the image these are `github.com` with its store of releases, `nodejs.org` and the register of npm for web, `dl.google.com` and the proxy of Go, and the registers of Python and Rust | The checks after each push; for one in a box the daemon, which opens the connection for it, also to the hosts that the person has added | mise, the tools of the project in the versions of its `mise.lock`, and its packages |
| `github.com` with its store of releases | The daemon | Once for each version: the three programs that look for what is not safe, each only while it is chosen somewhere. `AGENITY_SAFE_PROGRAMS` names a folder that has them |
| `registry.npmjs.org`, `storage.googleapis.com`, `playwright.download.prss.microsoft.com` | The daemon, never a check | Once for each version of Playwright that the lock file of a project names: its Chromium, about 360 MB (`internal/browsers`, `connectors/playwright`, [ADR 0058](adr/0058-a-browser-for-the-checks.md)). `cdn.playwright.dev` where one of them does not answer. With another tool for the browser these are the addresses of its file, and with nobody there are none ([ADR 0104](adr/0104-the-browser-for-tests-is-a-connector.md)) |
| `get.helm.sh`, `github.com` | The daemon | Once for each version of a program that a connector brings for steps, when a step needs it. These are the addresses of the two that come with Agenity, Helm and crane |
| The hosts that a step with a key names | The daemon, which opens the connection for the box of the step | While it runs, once a person has accepted the step |
| `osv-vulnerabilities.storage.googleapis.com` | The daemon | Once a day: what is known of all libraries of npm, Go, Python and the other kinds that its projects have. It names none of them, and is not asked where another tool looks for known vulnerabilities, or none. `AGENITY_SAFE_DATA` is another address with the same lists |
| `docker.io` | podman | The built-in git server, when chosen with `scripts/start.sh` |
| The hub (`--hub-url`, else `signal.openova.io`) or that of an invitation, and the STUN servers that are switched on under Connectors, "Between devices" | The daemon | Once a person has invited somebody or was invited, and no address of its own is there |
| The address of its Agenity, or a hub | The program that creates Pods, in a cluster somewhere else | Once a person has connected that cluster. It is the only connection out of it, apart from the registry with the images |
| The address of an Agenity that has invited this one | The daemon | Once a person has opened the invitation |
| The addresses that a connector names | The daemon; for a connector with an adapter of somebody else the box of that adapter | When a person has connected it, or tries it. For a voice: what they say and what is read out. Somebody who opens the choice of voices asks a public one whether it is there |
| The repository that a person names under "Your own" | The daemon | Once, to read the folder of a connector |
| `huggingface.co` and the store that it sends on to | The daemon | When a person chose that this device listens: the model of their language, once. No sound and no word |
| The API server of the cluster | The program that creates Pods | With `elsewhere.kubernetes.enabled` |
| A registry of hosts | The daemon | With `--federation-registry-url`: announces itself, reads the cards of others |

`agenity run --help` lists the flags. Settings without a flag that operators use: `CHEPHERD_CONTAINER_NETWORK` (another network for the
agents' containers), `CHEPHERD_MCP_URL` (another address of the tools), `CHEPHERD_DEFAULT_MODEL` (for agents without a model of their own),
`CHEPHERD_EXTRA_MCP_JSON` (more tool servers for every agent), `CHEPHERD_NO_HOST_CLAUDE` (no account "This computer"),
`AGENITY_AGENTS_BESIDE=1` (agents, and the code of a project, may run in the container of Agenity itself, or directly on the computer; without it each has a container of its own, and `AGENITY_AGENTS_APART=1` says so against it, [ADR 0094](adr/0094-only-agenity-runs-in-its-container.md)), `AGENITY_SHIFT_RULES` (when agents hand over to the next subscription), `AGENITY_ROUNDS=off` (no checks after a push), `AGENITY_MISE` (the program mise that is there already), `AGENITY_SAFE_PROGRAMS` (a folder with the programs that look for what is not safe, and those of the steps), `AGENITY_STEP_KEYS` (a folder with keys that only steps get, one file for each, as a vault outside or a cluster lays them there)
and `AGENITY_SAFE_DATA` (another address for what is known of libraries).

## 8. Departures from the engineering standards

Agenity is measured against the standards of the [OpenOva platform](https://github.com/openova-io/openova/tree/main/docs).

| Departure | Why it is so | What limits it |
|---|---|---|
| SQLite, not PostgreSQL | It needs no server on a laptop | One replica, no failover |
| Accounts of connectors lie in a file of Agenity, not in the safe for secrets | It works without a platform | Whoever reads the state folder reads the secrets |
| Model calls go straight to the vendor | Claude Code signs in with a person's own plan | Every agent holds a sign-in or a key; nobody counts the use |
| Agents in one Pod are not separated, where an installation allows that | It needs nothing of the cluster | It is off unless whoever runs the installation sets `AGENITY_AGENTS_BESIDE=1`. Then **all agents of a workspace share one trust level**, also with the daemon |
| With a company, the daemon does not sign people in itself | A gate in front does it, and nobody has to sign in twice ([ADR 0029](adr/0029-people-sign-in-as-themselves.md)) | It checks the token of the sign-in service itself, on each request |
| Python: `graphify`, `scripts/lean-coder.py`, `scripts/tool-coder.py` | They are older than the rule | The rule is about new code |
| Logs are plain text; no metrics, no traces | Not done yet. `internal/ptyhost/server/metrics.go` exists and is not called | A prefix in brackets in the logs. `/healthz`: the version, the number of sessions, how the daemon is set up |

## 9. Names

| Still called chepherd, the name until June 2026 | Why it still works |
|---|---|
| Command `chepherd` | `agenity` is a link to the same program |
| Settings `CHEPHERD_*` | `AGENITY_*` is copied to the old name when a program starts (`internal/envalias/envalias.go`). When both are set, the old one wins. `scripts/start.sh` itself reads only the old names, except `AGENITY_AGENTS_COME_BACK` and `AGENITY_RECONNECT_AFTER` |
| Tools `chepherd.<tool>` | The tools are `agenity.<tool>`; the old name is still accepted (`internal/mcpserver/tool_name.go`) |
| State folder, containers `chepherd-agent-...`, image `chepherd-agent:latest`, header `X-Chepherd-Token` | Not renamed: these are the only names that work |

The protocol of `agenity rc` is in [PROTOCOL.md](PROTOCOL.md). Decisions from December 2026 on are in `docs/adr/`.
