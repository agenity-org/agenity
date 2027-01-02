# 0030: Each push is checked in a round

- Status: accepted, 31 December 2026. Where podman is there, [0039](0039-each-round-has-a-box-of-its-own.md) takes the place of "What the code of a round reaches", of one round at a time and of the common cache. Since 2 January 2027 the program that runs the commands and each language are connectors ([0103](0103-how-a-project-is-built-and-tested-comes-from-connectors.md)): what stands here about mise and its hosts is theirs
- Patterns: ports and adapters (`internal/delivery` knows neither the runtime nor the Git servers); one consumer of a queue on the disk; a round at least once,
  the message to an agent at most once; a sandbox at the trust boundary, by an allow-list; the smallest blast radius

## The problem

A project of Agenity had no pipeline. Agents wrote, committed and closed tickets, and nothing but the agent itself said that it works. A workflow file alone does not
change that: it needs a runner that somebody has, and an agent that waits for it uses tokens for nothing.

## The decision

**1. A project has seven commands, in its own repository:** `setup`, `check:fast`, `check`, `walk`, `build`, `deploy`, `undo`, as tasks in `mise.toml` with the
versions and checksums of its tools in `mise.lock`. `agenity commands [web|go|python]` writes them. They call what the project has: just, then make, then the scripts
of npm, then the usual ones of the language. They run without Agenity too. A command that there is not yet says so in one sentence and ends with 78, never with 0.
One workflow file calls the same commands at GitHub, Gitea and Forgejo, and a short one at GitLab. It runs only where the repository has the variable
`AGENITY_RUNNER`, so nobody pays for a runner without knowing.

**2. The first ticket of a new project is "Each change is tried out by itself before it counts"** (until December 2026 "The line stands"), with two points, which count apart from those of the project ([0032](0032-one-log-and-the-rules-of-counting.md), point 8). The person has not asked for it, so its text begins with why it is first. Agenity makes it for each repository that it makes itself, before the lead starts. Its
proof is the green status, not a sentence of an agent. Projects that run already get no such ticket.

**3. A round follows each push of an agent.** At the first look the main branch is as it was found, and what an agent has pushed to another one by then has its round too. Every 20 seconds the daemon asks the Git servers for the newest commits of the branches in whose repositories agents work,
and the folders of the agents for who pushed them. It merges the commit with the main branch in a folder of its own, installs the tools, and runs `setup`, `check`, and
`walk` where there is one: 10 minutes in total or what the person sets, one round at a time for the whole installation. A newer push ends the older round of that branch. A round that a
restart has cut off runs once more, not twice. What a person pushes gets none, and a project without `check` in its `mise.toml` has none at all until it has
had a green round; from then on a push that takes the check away is red. A push that comes while no round can run, or of which nobody can say yet who made it, stays new and has its round
later. A round names both commits that it has checked, that of the push and that of the main branch (`onto`): what came out is true for these two and for no other pair.

**4. The result stands where people look for it:** as the status "Agenity: check" at the commit, under the ticket, on the page of the project. The agent that pushed is told
once, in at most 20 lines: the step, the first error, how to run it again. It neither waits nor asks. After two red rounds in a row the lead hears it, once.

**5. A ticket with a red round is not closed by the word of an agent**, nor while the round runs, nor when nobody knows. A person can always close it.

**6. "Nobody knows" is an answer of its own.** A round is red only for what the change did. What podman, the computer, the network or a server did, or can have done, is neither green nor red.
Such a round closes no ticket and proves nothing, and nobody is told to repair the project. It runs again a minute later, then after 5, 10, 20, 40 and 60 minutes, for three days, as long as
nobody has pushed since. Its agent hears it once. Its lead hears what stands in the way and what helps, and the person reads the same in the talk of the team, each kind of help once a day.

Until now a ticket could be closed then, so that a server that is down holds up nobody. That made it worth something to bring a round to that point, and a file with a name of 300 letters
was enough. Therefore the second time counted as red, which was wrong too: a register that is overloaded for an hour made good work red. Where it closes nothing, nobody wins by it, and the
second time needs no other answer than the first.

## A check that checks nothing

`true` as the check is the first thing that a lazy program writes. Two things stand against it. A check that only says yes (`true`, `:`, `exit 0`, `echo ...`) is red without a run.
And after each green round Agenity writes nonsense into all source files of the copy, except those that the commands call by name, and runs the check once more. It opens the folders that the check has shut; where the files are gone by then, the round is red. If it still says
yes, the round is red: "The check says yes also when all source files are broken, so it checks nothing." So `npm test || true` and a script that prints "12 passed" are found.
It costs one more run, which mostly ends at the first file. It does not find a check that only compiles, or tests that somebody has made weaker; and where Agenity knows no source file (a
project of shell scripts alone) the result says that it was not tried.

## mise

[mise](https://mise.jdx.dev) 2026.12.10, MIT licence, one program: 44 MB to fetch and 193 MB on the disk (Linux, x64). `agenity mise ...` runs it, and brings it by its checksum when it is used for the first
time; `AGENITY_MISE` names one that the installation brings. A computer needs neither Docker nor mise nor Node. What a round fetches, measured with a proxy that wrote down each host:

| For | From |
|---|---|
| mise | `github.com`, `release-assets.githubusercontent.com` |
| Node (208 MB on the disk) | `nodejs.org` |
| Go (283 MB) | `dl.google.com` |
| Python and uv (152 MB) | `github.com`, `release-assets.githubusercontent.com` |
| Packages (not measured, from the settings of the programs) | `registry.npmjs.org`; `proxy.golang.org`, `sum.golang.org`; `pypi.org`, `files.pythonhosted.org` |

just, make and npm alone were not enough: none of them brings the tools in a fixed version. A container image for each language needs Docker. Our own format would be
one that nobody else can run.

## What the code of a round reaches

It is code that an agent wrote, it runs beside the daemon, and as the same user: another user needs root, which most installations do not give.
So it runs in a box (`internal/delivery/box_linux.go`): a process that takes the rights away before the first line of that code.

| Closed | By |
|---|---|
| The environment: no token of the daemon or of an agent. Only the way through a proxy goes along | Made from nothing |
| All files but its own folder, its home, its cache, and the programs of the system: the state folder, the sign-ins and folders of the agents, your home | Landlock, Linux 5.13 |
| The memory and the environment of other processes | Landlock |
| Sockets with a name in the file system (podman, the bus, the keyring), io_uring. Those that the round opens itself work, see [0058](0058-a-browser-for-the-checks.md) | seccomp |
| The ports of Agenity on this computer | Landlock, Linux 6.7 |
| Signals to processes outside | Landlock, Linux 6.12 |
| What it leaves running | All of it ends with the round, also when Agenity is killed |
| The processor | nice 19, disk last, and it is the first to go when the memory is used up |

**Open, and known:**

- Before Linux 6.7 the ports of Agenity, before 6.12 signals to other programs of the same user. The page says what is open.
- The network, and other programs that listen on this computer without a password. The Git server that Agenity starts in a container is one of them; it asks for one.
- Memory and disk have no limit. `/dev/shm` and the list of the running programs with their arguments are shared.
- The rounds of one project share a cache of packages, so one can leave something there for the next. The tools they cannot change.
- On a Mac there is no Landlock: a round has a home and an environment of its own, and nothing more. The agents there run as the person anyway, so a round reaches nothing that they do not.

**Where agents have containers of their own a round must not be the way out of them.** If this computer cannot close files and sockets there, no round runs, and the page says why.

## What a round in a container needs

Not built. `internal/places` starts agents, which call home and stay; a round is a job that ends. It needs: a kind of order for a job with a command, a limit and an exit code; an account of the cluster without rights
and no token in the Pod; the commit handed in, not an account of the Git server; limits for processor, memory and disk; a network policy with the hosts above and none
of the cluster; a volume for the cache of each project. `Agents`, `Git` and `Log` in `internal/delivery` stay as they are, only `steps.run` calls something else.

## What was rejected

- Only a workflow file: it needs a runner, and somebody who reads its result.
- A webhook of the Git server: an installation on a laptop has no address that a server could call.
- A round on the branch alone: two branches can both be green and break each other.
- The agent runs the check and tells the result: that is what we had.
- A round without a box where agents have containers: any agent could read the keys of the others by a push.

## What follows

- What the Git server merges by itself, or a person pushes, gets no round. Landing one after another comes next.
- Large files (LFS) and submodules are not fetched, so a project that needs them for its check is red.
- `internal/delivery` writes what happened through one small interface (`Log`); a log of events can take the place of the one that is there.
