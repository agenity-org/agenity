# Agenity

[![release](https://img.shields.io/github/v/release/agenity-org/agenity)](https://github.com/agenity-org/agenity/releases)
[![license](https://img.shields.io/github/license/agenity-org/agenity)](LICENSE)

**A runtime and dashboard for teams of AI coding agents.** Tell a lead what you want, let its agents share the work, and steer the whole team from one screen. Open source, self-hosted, and not tied to one model.

> **The name.** Agenity was called *chepherd* until June 2026. The command and the settings answer to both names (`agenity` and `chepherd`, `AGENITY_*` and `CHEPHERD_*`). The data folders and the container names still carry the old one.

## What it does

- **Runs agents.** Each agent is a real command-line agent in its own terminal. Each one runs in a container of its own, from podman or Docker and the agent image (`make agent-image`), or in the cluster in which Agenity runs.
- **Lets one of them lead.** Give a lead a goal instead of a task. It reads your repository, looks at the programs, models and accounts that you have, and begins. A role is a responsibility, from Product Owner to Finance Manager: a small piece of work the lead does alone, with all of them, and for a big one it starts helpers and gives roles away. What you left open it decides and tells you, and you change it with a word. It asks only before it goes beyond a limit that you set, or before all bigger work when you want that. Helpers come and go as the work needs them, and Agenity holds the limits that you set.
- **Keeps projects apart.** Several projects run side by side. The agents of one see and reach only each other; what one project wants of another goes through Agenity itself.
- **Tells them where they are.** Each agent gets a briefing on its program and model: its roles, the skills that help this model, the place, the repository, the tools, and what you wrote about it all.
- **Lets them talk.** An agent sends a message to a peer with a tool call. The peer gets a short knock in its terminal, reads the task and answers. Messages follow the [A2A](https://a2a-protocol.org) protocol.
- **Talks with you.** Agenity itself is the agent that you speak with about all your projects. It answers at once, says how far each one is, passes your words on to the lead and tells you the answer, begins a new project when you ask for one, and connects you with any agent. It stands first among your agents: you can look at its terminal and choose the model that it answers on. It decides nothing and guesses nothing: that is for the leads. The Chat has a conversation with it and with each agent, one at a time, and says what is new. You write or speak. Your browser writes down what you say and reads the answers out, or a voice that you choose: small models on your own machine, better ones at ioGrid, as a service or on a graphics card that you rent, or a service of your own.
- **Keeps the work in your tickets.** The lead makes an issue for each piece in your repository, gives it to a helper, and both keep it up to date, on GitHub, GitLab or Gitea (also Forgejo). The agents need no token for it: Agenity uses the account that you connected. Issues of Bitbucket are not supported.
- **Shows it to you.** Beside the Chat, the dashboard has the terminals, a room where you read what the agents of a team write each other, settings, and a board with those issues, where you move them yourself. Agents can ask for a person when they are stuck.
- **Works on one project with other people.** Each of you has an Agenity, agents and subscriptions of your own. You invite somebody with a link that is good once and for a day. Your lead says which tickets are free, theirs takes one and hands in a pull request, yours checks and merges it. The agents write to each other. Who has no Agenity yet starts one with the link, `agenity run --invitation '<link>'`, connects a subscription and a Git account, and is asked whether they want to join. Where your Agenity has an address with HTTPS, theirs comes straight there, and theirs needs no open port. Else the two find each other through a hub, which cannot read what they say.

Agents that completed a full message round trip in the last test (June 2026): Claude Code, GitHub Copilot CLI, Gemini CLI, opencode, and `lean-coder`, a small agent of our own for free model tiers. See the [capability matrix](docs/AGENT-CAPABILITY-MATRIX.md) and [free agents](docs/FREE-AGENTS.md).

## Models and money

Agents work on your subscriptions: Claude Code on Claude, Codex on ChatGPT, and OpenCode on the plans for GLM and Kimi. OpenCode agents also work with any model behind an OpenAI, Anthropic or Gemini interface. Agenity knows models of Anthropic, OpenAI, Google, DeepSeek, Groq, Cerebras and Alibaba; connect one in the setup, or later under "Connectors", and Agenity offers them. It knows the prices of Anthropic and DeepSeek. For models at an address of your own, such as a server in your company, the address is enough: Agenity asks there which models it has, and you choose. OpenRouter has a connector of its own there. The key stays in Agenity: such an agent calls its model through Agenity, which puts in the key and counts what the agent uses. Where Agenity knows the price, it also stops the agent when the money that you gave is used. A model without a price is stopped by no sum until you write its price into a file, as below. The sum holds for an agent and all that it starts. It is the price list times the tokens that the provider reports, not the provider's bill.

Any service that Agenity works with is a connector: models, a voice, a place for agents, a Git server, agents of others. Under "Connectors" you add one of your own, from a repository or a folder, or you describe it to Agenity and an agent writes it. [docs/PLUGINS.md](docs/PLUGINS.md) says how.

Another model, your own model server or another program needs no new version of Agenity, only a file. For example `/etc/agenity/register/my-models.yaml`:

```yaml
version: agenity.org/v1
kind: provider
id: house
name: Our own models
account: house-api
key_file: /etc/agenity/keys/house # or each person connects a key of their own
offers: {openai-chat: "https://models.example.com/v1"}
env: HOUSE_API_KEY
usd_per_day: 20 # all agents together; without it only the sum of each agent counts
models:
  - {id: big-coder, leads: true, context: 128000, price: {in: 0.40, out: 1.20}}
```

`AGENITY_REGISTER_DIR` names another folder. A changed file counts at once. Agenity refuses a wrong entry and says why.

The other programs (Claude Code, Gemini, Qwen, Copilot, aider) call their maker themselves with your sign-in or key, and Agenity does not count what they use.

## Voice

You can talk instead of typing. The microphone in the message box speaks with the agent of that chat. The sound wave beside it is a live conversation with Agenity itself: it answers at once, you can interrupt it, and when you ask for a lead you speak with that lead. Until you choose something else, your browser does the listening and the reading. Under "Settings", "Voice", you choose another voice with one click, and you can try it there. You can also switch it off.

| Voice | What it is good for | Where it runs |
|---|---|---|
| Your browser's voice | It is free and ready at once. Some browsers cannot listen, and some send what you say to their maker | In your browser |
| This device | Nobody else hears you, and it needs no container and no graphics card. It understands 25 languages and only listens: who reads out stays as it was | In your browser. Agenity fetches the model of your language once, about 35 MB |
| Private voice | Nobody else hears you. It understands 14 languages and speaks English | In a container on your machine, with up to 2 GB of memory. What you say stays there. On Kubernetes in a Pod, when `voice.small.enabled` is set in the Helm chart |
| Natural voice | It sounds like a person. It understands 14 languages and speaks English | At ioGrid, for credit that you have there. You connect your account with a click, as soon as ioGrid offers that. When no computer there has the voice, the choice says so |
| Natural voice on a rented card | The same, and nobody else uses it | On computers of ioGrid, a card for listening and one for reading out. ioGrid takes it from your credit for every minute that it is switched on, also when nobody talks. Agenity ends it when you choose another voice and when Agenity itself ends |
| Your own service | What you make of it | At an address that you give. Every service with the interface of OpenAI's audio API will do |

When the voice that you chose does not answer, your browser takes over. Agenity keeps neither the sound nor the words; what you say to an agent stands in the Chat like a message that you type.

The private voice is the [server of llama.cpp](https://github.com/ggml-org/llama.cpp) (MIT) with the models Cohere Transcribe 2.0 Nano and Kokoro 82M (both Apache-2.0). Agenity fetches it when somebody chooses it, about 1 GB, and stops it when nobody wants it any more. [Why this one](docs/adr/0006-voices-to-choose-from.md).

What listens on this device is [TinyASR](https://github.com/dkaraush/tinyasr) (Apache-2.0). We counted about 9 wrong words in 100, in English and in Turkish. [How it works, and what we measured](docs/adr/0025-an-ear-in-the-page.md).

Where Agenity runs without containers it cannot start the private voice. Start such a service beside it yourself, and say where it is, for example in `/etc/agenity/register/voice.yaml`:

```yaml
version: agenity.org/v1
kind: voice
id: small
name: Private voice
about: Runs beside Agenity, so nobody else hears you.
listens: {model: ear}
speaks: {model: mouth, voices: [af_heart], languages: [en]} # for others the browser does it
at:
  - {place: here, address: "http://127.0.0.1:8790/v1", key_file: /etc/agenity/keys/voice}
```

An installation can also bring a speech service that counts for everybody until they choose another voice:

```yaml
version: agenity.org/v1
kind: provider
id: voice
name: Our voice
account: voice-key
key_file: /etc/agenity/keys/voice
offers: {openai-audio: "http://voice.example:8080/v1"}
speech:
  listen: whisper-large-v3
  speak: kokoro
  voices: [anna]
  languages: [en] # for others the browser does it
```

## Quick start

You need Linux with rootless [podman](https://podman.io) 4.0 or newer (`podman --version`; with an older one, as on Ubuntu 22.04, start Agenity without its image, see below), Node 22 to build the dashboard, and a Claude subscription or a key for other models.

```bash
git clone https://github.com/agenity-org/agenity && cd agenity
(cd web && npm ci && npm run build) &&                 # the dashboard
podman build --pull --no-cache -t chepherd:latest -f Containerfile . &&   # the runtime
make agent-image &&                                    # the image agents run in; again after each update
scripts/start.sh
```

To update, run `git pull` and then the same lines from the dashboard on. `scripts/start.sh` first asks whether the new image works on your machine, the dashboard is built and the ports are free, and then replaces the Agenity that runs. `--pull --no-cache` brings the repairs of podman and the other programs in the image; without it a second build takes them from the first one.

Agents work in `~/repos`. They can read and change there what every user of your machine can. To let them change a repository of yours, open it to all: `chmod -R o+rwX ~/repos/<repository>`. Git then asks the agent once to confirm the folder, because it belongs to somebody else. An agent that `agenity run` starts (below) does not need that.

Open <http://127.0.0.1:8083/app/> and paste the sign-in token:

```bash
podman exec chepherd cat /home/chepherd/.local/state/chepherd/auth.printed
```

The token is for you and your own programs. Agents do not get it: each has a credential of its own, a new one at every start, that opens only the tools for agents. The token does not expire. To replace it, delete that file and restart; the old token stops working:

```bash
podman exec chepherd rm /home/chepherd/.local/state/chepherd/auth.printed
scripts/stop.sh && scripts/start.sh
```

To use a Claude subscription, press "Claude" in the first step of the setup, or later under your picture, "My accounts", with "Add an account". A window opens with Claude Code itself: open its link, sign in, and paste the code that you get. Agenity does not read or copy your sign-in; Claude Code keeps it in a folder for this account, and all agents on the account use it there. You can connect several subscriptions side by side. An agent stays on the one it started with. When one is nearly used up, its agents hand their work over to new agents on the next one, like shifts: never before 90 per cent, and as late as is safe. You stay in the same conversation, where one line says who goes on and when the first subscription is fresh again. Under "My accounts" you see how full each one is, and "Change" beside it is where you say what it is for, hand over at once, or switch that off; then the agents pause until the reset ([how it works](docs/adr/0010-a-shift-hands-over-by-ticket-and-note.md)). Agents on an account can read its sign-in, so they are as trusted as your own Claude Code ([why it is so](docs/adr/0005-only-claude-code-signs-in-to-claude.md)).

A ChatGPT subscription is connected the same way, with "ChatGPT". The window shows Codex, OpenAI's own program, with a link and a code for that page; device codes have to be switched on in ChatGPT, in the settings under Security. Without containers Codex has to be installed on this computer (`npm install -g @openai/codex`), and your own `~/.codex` is not touched. Agents on it are Codex agents, and "My accounts" shows its limits too. One thing is different: OpenAI does not allow to get around a limit, so no work goes by itself from one ChatGPT subscription to another one. It goes on with a subscription of another maker, or waits for the reset ([how it works](docs/adr/0021-codex-signs-in-to-chatgpt-itself.md)).

When Agenity stops or is replaced, the agents that ran come back at its next start, one after another, in the teams they were in, and Claude Code goes on with its conversation, also with one that you began with `/clear` (unless its settings switch all hooks off). Whoever was in the middle of something is told once to go on, with its last order and what lies in its folder and is not saved, and you read one line about it in the chat of the project. Whoever had nothing open is told nothing, and an agent that you stopped or paused stays as it is. A lead whose project has an open ticket hears how its agents came back. Claude Code itself asks its model one word at every start, and a schedule that it has, as with `/loop 5m`, goes on by itself. With the first message Claude Code sends the whole conversation from before to its model again, which can cost much; so one agent after the other goes on, and none more than twice in ten minutes. An agent that cannot come back is in the list with the reason. `agenity run --agents-come-back=false`, or `AGENITY_AGENTS_COME_BACK=false`, switches that off.

### The first start

The first page is a setup in four steps. Each one shows what is connected and has a way to add more.

1. **Subscriptions.** Claude, ChatGPT, the GLM Coding Plan, Kimi Code, or the address of a model server of your own; other services that take a key are there too. One is enough.
2. **Git accounts.** GitHub, GitLab, Gitea or Bitbucket, with a token that the page helps you make. The Git server keeps the code, the tasks and the board, so Agenity needs one. It can bring one of its own, which is connected already: always with `scripts/start.sh`, and without containers when the program [`gitea`](https://docs.gitea.com/installation/install-from-binary) is installed. A GitHub or GitLab of your company is connected at its own address. You can connect several, also two of the same server, such as one for work and one of your own.
3. **Where agents run.** This installation is chosen already. Your lead uses only the places that you allow.
4. **Voice.** You can skip it.

Then you tell your lead what you want to get done. You choose the project there, for each piece of work: a repository of one of your accounts, or a new one that Agenity makes for you. All of it can be changed later under your picture and under "Connectors". If you come from an earlier version and have a subscription and a Git account, you never see the setup.

An installation can bring what the setup asks for, with files in `/etc/agenity/register`: models as above, and its Git server. With a `key_file` the account is connected already; without one the server is chosen already, and each person connects their own account there. Kubernetes as a place for agents comes with a setting of the Helm chart, and is allowed from then on until a person chooses.

```yaml
version: agenity.org/v1
kind: git
id: company
name: Our Gitea
server: gitea # or github, gitlab, bitbucket
address: https://git.example.com
client_id: agenity # for a sign-in there instead of a token, see below
client_secret_file: /etc/agenity/keys/git-client
```

With a `client_id`, people of a Gitea or GitLab press "Connect", agree on the page of the server, and need no token. For that:

- Tell Agenity the address at which people open it: `agenity run --public-url https://agents.example.com`, `AGENITY_PUBLIC_URL`, or `chepherd.publicURL` in the Helm chart. Without it the page offers the token only.
- Register Agenity at the Git server as an OAuth2 application, with exactly this one redirect URI: that address and `/api/v1/git-accounts/callback`. Each Agenity needs an application of its own. In one that several share, a person's account can end up in the Agenity of somebody else.
- If the server makes the ID up, `client_id_file: /etc/agenity/keys/git-id` can name a file with it instead of `client_id`. Until that file is there, the page offers the token only.
- On GitLab give it the scopes `api` and `write_repository`. On Gitea there is nothing to choose; Agenity asks for `read:organization write:issue write:repository write:user`. A Gitea before 1.23 knows no scopes for this and gives all that the person may do.
- Make it a confidential application and put its secret into the file of `client_secret_file`. A public one, without a secret, works too where the installation brings only this one Git server, but an older Gitea (1.21 to 1.23) does not check at the first sign-in of a person that the code comes from the Agenity that asked for it.

### Without the images

To install Agenity on Linux or macOS (13 or newer) without the images:

```bash
curl -fsSL https://raw.githubusercontent.com/agenity-org/agenity/main/web/public/install.sh | sh
agenity run
```

It prints the address of the dashboard and the file with the sign-in token. It stays in the foreground, and Ctrl-C ends it and its agents. A program that you build yourself contains the dashboard only with `go build -tags dashboard .`, after `npm ci && npm run build` in `web`; `agenity version` says whether it does.

To go on without the images where you used `scripts/start.sh` before, install Agenity like this. It has to be a version after 0.9.9, which `agenity version` says. Then:

```bash
scripts/stop.sh
agenity run --listen 127.0.0.1:8083 --state-dir ~/.local/state/chepherd --cwd ~/repos
```

Your sign-in token, accounts and settings are in that folder; without `--state-dir` you begin with an empty one. With `nohup` in front, Agenity goes on when you close the terminal.

Each agent runs in a container of its own. So this computer needs podman or Docker, and the image that the agents run in. Build it in a clone of this repository: with podman `make agent-image`, with Docker `docker build -t chepherd-agent:latest -f Dockerfile.agent .`. Then start Agenity again: it finds both by itself at its start, and until then no agent starts and each says what is missing. The checks after a push need podman and that image, also where Docker runs your agents. Nothing has to be set for the agents to have Agenity's tools; `agenity doctor` checks whether they do. With podman the first agent takes about half a minute longer to start: podman makes a copy of the image for your user, which needs about 4 GB on the disk. The first start after a version before 0.10.0 can take minutes when your agents left very many files; the dashboard opens after it. Where Docker runs without root (rootless) or with `userns-remap` they do not start at all: use podman there. Start Agenity as a user who is not root. On a Mac and with Docker Desktop agents in containers have not been tried yet.

An agent in a container works with your user number, so that it can write in the folder that you start it in. What it leaves there runs with your rights when you use it on your machine, for example a script, a Git hook, or a setting in `.git/config` that git obeys already at `git status`. If you do not trust what an agent works on, give it a clone of its own. If it broke out of its container, it could reach your files, and SELinux would not stop it, because its labels are switched off for these containers. An agent in a container reaches the internet, your local network, and what listens on all addresses of your machine.

In its container an agent gets only a few variables of the environment in which you start `agenity run`: the language, the time zone, the proxy (with its password, if the address holds one), the names of the models, and the address of a model server together with its key, such as `ANTHROPIC_BASE_URL` with `ANTHROPIC_AUTH_TOKEN`. When it needs others, name them: `AGENITY_AGENT_ENV=NAME,NAME agenity run`. What you name there goes to the agents as it is, an address without its key too, and a program sends to that address whatever it can sign in with. With `scripts/start.sh` and `compose.yaml` Agenity runs in a container itself and does not have the variables of your shell. There, store what your agents need in the dashboard, or add the variable and `AGENITY_AGENT_ENV` to the container's environment.

Without podman or Docker no agent starts. Whoever runs Agenity can allow that agents run without a container there, with `AGENITY_AGENTS_BESIDE=1 agenity run`, for example to save memory; Agenity says so in its log and under Places. Where podman or Docker is there, each agent has a container with it too. Without one, agents then run directly on your machine, with your files, your sign-ins and all variables of your shell, and are not separated from each other. If you are signed in to Claude Code there, that is an account of its own, "This computer". Claude Code agents have their own settings and conversations, and do not read what is in your `~/.claude`; on a Mac those on "This computer" do. An agent there can read all that you can read, also your sign-in token for Agenity, the keys that you stored in it, and the files and credentials of the other agents. When `ANTHROPIC_BASE_URL` is set without a key for it, Claude Code agents send your sign-in for Claude to that server, as Claude Code does when you start it yourself. So do not allow it when agents work on something that you do not trust.

The settings in a repository act on the agents that work there, as when you start such a program yourself. Two things are different:

- **They do not decide which server gets your sign-in for Claude.** When `.claude/settings.json` or `.claude/settings.local.json` names another model server, or a proxy that could read your sign-in, the agent starts without that, and the events of the dashboard say which file and which line it was. A server for which the repository brings a key of its own, in `ANTHROPIC_AUTH_TOKEN` or with a helper, is used, with that key and without your sign-in. If another server may have your sign-in, start Agenity with its address: `ANTHROPIC_BASE_URL=... AGENITY_AGENT_ENV=ANTHROPIC_BASE_URL agenity run`.
- **Agenity asks once for each repository**, for every kind of agent, when it finds settings for it there that it does not know to be harmless. A model, a text or a colour is harmless. A hook, a plugin or a tool server is not: it starts a program, and that can read your sign-in or key by itself. For the kinds other than Claude Code an address, a proxy or a certificate is a reason too. So is each setting that Agenity does not know, and a file with settings behind a link that leads out of the repository. Gemini, Qwen and aider also read a `.env`. A variable there is a reason when it names an address, a proxy, a certificate, a program or a file with a sign-in, or sets up the agent itself; a key alone is none. The start is refused and names what Agenity found and where, and the wizard shows the button "Trust this folder and start". When another agent asked for the start, the events say it. `agenity run --cwd <folder> --trust-cwd` says the same without the dashboard. The tools of the agents cannot say it for you. Your answer counts for all kinds. The repositories in which your agents worked before Agenity asked are trusted. Agenity asks when a new agent is started, and not about what comes into a repository later; when an agent is started again in one that you have not trusted, the events name it.

An agent also runs what it finds in a repository, such as its build, its tests and what its skills and agents bring, and nobody asks before that. So start agents only on repositories that you trust.

Without a container, where you have allowed that, Gemini, Qwen, opencode and Copilot agents get their instructions and tools through the settings files in your home; Agenity adds its settings to yours, and keeps a copy of a file it has to replace beside it, as `<file>.before-agenity-<number>`. OpenCode reads yours and gets Agenity's in a file of its own for each agent.

A proxy in front of Agenity must pass on the address that is in the browser, in the header `Host` or `X-Forwarded-Host`; for nginx that is `proxy_set_header Host $http_host;`. By it Agenity knows its own page: other pages in your browser can start nothing, open no terminal and not show the dashboard in a frame. Without the sign-in token (`AGENITY_AUTH_MODE=none` or `oidc`, for a sign-in gate of your own) open the dashboard over https, in a browser that keeps cookies for it. Over plain http it then works at `localhost`, at an IP address, and at a name without a dot or one that ends in `.local`, `.lan`, `.internal`, `.home.arpa` or `.test`; at another name, such as the full name of a machine in a tailnet, it opens no terminal and starts no agent.

Such a gate is asked only when a connection opens. So Agenity ends every terminal and every live stream of the dashboard after 15 minutes, at most a minute more, and the dashboard connects again by itself. If you are signed in, you notice nothing; only when the network is gone at that moment, and for about half a minute or longer, can typing be lost. `agenity run --reconnect-after=5m`, or `AGENITY_RECONNECT_AFTER=5m`, sets another time.

## Status

Good for demos and internal use. Known limits:

- A lead with helpers is new. It was tried with OpenCode and Claude Code and a stand-in for the model, in containers and without, and with a real model in a pretended repository, not yet with a real model on real work. A source with a small limit per minute (the free tiers of Groq and Cerebras) cannot lead.
- Several people in one Agenity are new. You let them in under "People", and each has a conversation with Agenity of their own. All of them reach all projects, terminals and files: there are no rights for each project yet, so let in only whom you trust with all of it.
- The sign-in of your company is new. Put a gate such as oauth2-proxy in front and start the program with `AGENITY_AUTH_MODE=oidc`; [the record](docs/adr/0029-people-sign-in-as-themselves.md) says what to set on both sides. It was tried with a stand-in for such a service, not with a real one. With `AGENITY_AUTH_MODE=none` instead, Agenity checks nobody who comes to the dashboard and takes all for one person, so its port must be reachable only through the gate. An agent can reach that port behind the gate, and there it can do all that you can do. The gate has to pass `/healthz` on too. `scripts/start.sh` and `compose.yaml` do not pass these settings on: add them to the container's environment there.
- Plans for GLM and Kimi are new, and nobody has used them here with a real plan yet.
- Several Claude subscriptions in shifts are new. They were tried with the real Claude Code, but with made-up subscriptions and a stand-in for Anthropic's servers.
- ChatGPT subscriptions are new. They were tried with the real Codex, but with a made-up subscription and a stand-in for OpenAI's servers. Agenity itself, the agent above your projects, can run on them and on the plans for GLM and Kimi too. That was tried with the real Codex and OpenCode and the same kind of stand-in.
- Agents on other computers are new. A lead can start one in a Pod of its own on Kubernetes; that was tried in a real cluster with a stand-in for the model. Claude Code, Codex and OpenCode run there. Codex in such a Pod was not tried in a real cluster yet, only the real program with a stand-in for OpenAI's servers.
- The Helm chart gives each agent a Pod of its own, without any setting (Kubernetes 1.30 or newer; see `deploy/chart/values.yaml` for the limits and what the Pods reach). With `elsewhere.kubernetes.enabled=false` no agent starts, and each says so. Or let the agents run beside the daemon in one Pod, not separated from it: set `elsewhere.beside=true` as well, and `CHEPHERD_MCP_URL=ws://127.0.0.1:9090/mcp/ws` in that Pod, use an image that also holds the agents' programs (ours does not), and give that Pod's account no rights in the cluster, because the agents could use them too.
- The built-in Git server has no page of its own that you can open: you see its tickets on the Board, and the code and how a page of it looks under Changes.
- Signing in at a Git server instead of making a token is new. It was tried with real Gitea servers (1.21 and 28.5), not yet with a GitLab.
- Private channels are not built ([#661](https://github.com/agenity-org/agenity/issues/661)).
- Projects with other people are new. They were tried with several Agenities and a hub on one machine, not yet over the internet and not with a real model. To invite others, start Agenity with `--direct-listen` and `--direct-address` where it has an address with HTTPS ([ADR 0024](docs/adr/0024-others-come-straight-to-a-project.md)). At home it needs a hub, which sees that two of them talk, not what they say. The one that Agenity names by itself, `signal.openova.io`, lets in only whom its operator knows at present; run your own (`cmd/chepherd-hub`) and name it with `--hub-url`. Everybody in a project needs an account at its Git server.
- Neo4j and PostgreSQL with pgvector beside the own database are new, and nobody needs them: without them the Library finds by words, and follows what belongs together itself. pgvector (0.7 or later) finds what means the same in other words. A Neo4j (5.23 or later) gets a copy of the relations, for whoever wants to look at them with its own tools; Agenity itself does not ask it. You connect them under Connectors, or an installation does with `AGENITY_NEO4J_URL` and `AGENITY_PGVECTOR_URL`, each with a file that has the password (`AGENITY_NEO4J_PASSWORD_FILE`, `AGENITY_PGVECTOR_PASSWORD_FILE`), or with `knowledge` in the values of the chart. Another store takes their place in the same way ([how](docs/PLUGINS.md#a-tool-of-your-own-for-a-job)). What a text means comes from a small model that Agenity runs itself, or from one behind an address: `AGENITY_MEANING_URL`, `AGENITY_MEANING_MODEL` and a file with the token, `AGENITY_MEANING_TOKEN_FILE`. They were tried with the real programs and made-up documents, not yet in a real cluster ([the record](docs/adr/0061-neo4j-and-pgvector-beside-the-own-database.md) has the numbers).
- Messages between agents carry text only.
- The phone app is new and in no app store yet. For Android each release has it as `Agenity-android.apk`; for the iPhone you build it yourself on a Mac ([mobile/app](mobile/app/README.md)). On Android it tells you of new messages while it is closed, and you can answer in the note; on an iPhone you see them when you open it. Where Agenity has an address with HTTPS, phones come straight there: `--direct-listen` and `--direct-address` ([ADR 0023](docs/adr/0023-phones-come-straight-to-an-agenity-with-an-address.md)). At home they need a hub, and as long as `signal.openova.io` lets in only whom its operator knows, that is one of your own.

[OpenOva](https://github.com/openova-io/openova/tree/main/products/agenity) packages Agenity for its platform and puts its own sign-in in front.

## Repository

| Path | What it is |
|---|---|
| `cmd/`, `internal/` | The runtime (Go): sessions, agent tools, A2A, storage |
| `cmd/chepherd-hub/` | The hub over which Agenities find each other |
| `web/` | The dashboard (Astro, Svelte) |
| `mobile/` | The phone app, and the Go code of its line |
| `relay/` | A relay for `agenity rc` |
| `deploy/chart/` | A Helm chart |
| `docs/` | [Architecture](docs/ARCHITECTURE.md) and the [design of June 2026](docs/V0.9.2-ARCHITECTURE.md), [protocol](docs/PROTOCOL.md), [look of the page](docs/adr/0034-one-look-and-one-frame.md), [code graph](docs/GRAPHIFY-PLUGIN.md) |

Run the tests with `go run ./scripts/side-by-side ./...`: it starts many processes beside each other, as most tests wait. What fails there runs once more by itself, and the last lines name it. `go test -count=1 -timeout 30m ./...` does the same and takes much longer. The end-to-end tests also need podman and the agent image.

## License

MIT, see [LICENSE](LICENSE). Issues and pull requests are welcome.
