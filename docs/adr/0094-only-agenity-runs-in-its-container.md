# 0094: Only Agenity runs in its container

- Status: accepted, 2 January 2027. It closes point 7 of [0091](0091-what-a-person-connects-has-a-way-out.md)
- Patterns: a bulkhead (each agent in a container of its own); least privilege per workload; complete mediation (the check stands where a process begins, and the choices
  before it only follow it); fail closed, with the reason in words; the move of an agent as the saga that it is already ([0033](0033-the-agents-that-run-move-by-a-hand-over.md))
- Builds on: programs run in places ([0008](0008-programs-run-in-places.md)); Agenity itself has no file and no shell ([0019](0019-agenity-itself.md)); each
  round of checks has a box of its own ([0039](0039-each-round-has-a-box-of-its-own.md))

## The problem

Where no podman or Docker is there, an agent ran beside Agenity, as the same user: in the container of Agenity, or directly on the computer of a person. It can then use what was given to
Agenity, such as the way out to what a person has connected. That each agent has a container of its own is how Agenity is meant to work, in a cluster and on a computer. So it has to be what everybody
gets who sets nothing, and it has to be so.

## The decision

**1. It is so without any setting** (`internal/apart`). Nobody else's program runs in the container of Agenity, or directly on the computer where Agenity runs. Each agent and each check has a container of its
own: in the cluster of the installation, or from podman or Docker. Agenity itself ([0019](0019-agenity-itself.md)) stays where it is.

`AGENITY_AGENTS_BESIDE=1` (`elsewhere.beside` of the chart) allows the other way, for an installation with little memory for example. It is a permission and no order: where podman or Docker is there, each agent has a container with it too. It is one line in the
log at each start, and a sentence at the place on the page. `AGENITY_AGENTS_APART=1`, with which an installation could ask for this record before it was the default, is understood as before and wins
over the other one.

The page has no switch for it. Who may change something on a page must not be able to open the container of Agenity: an agent there has the user of Agenity, and with it what every person of the
installation has connected and stored. So it takes the right to set up the installation itself. The page only says how it is.

**2. It is refused where the process begins, and nowhere else has to think of it.** For an agent that is `Runtime.Spawn`, and the spawner behind it once more: it starts only
what Agenity has marked as its own (`SpawnRequest.Own`), and that mark is made at one place. For the code of a project it is `runBox` in `internal/delivery/box.go`. So a start, a start again, a helper, a move,
another model, a shift, a request that names the place, and a way that nobody has thought of end at the same sentence. What a person can choose follows from that: this installation
stands among the places as not allowed.

There is no silent way back. Where no agent can get a container at all, none starts, and each says in one sentence why and what to do: on a computer, that podman or Docker is needed with the image of the agents, and that
Agenity finds them at its next start; in a cluster, that whoever runs the installation allows Pods with `elsewhere.kubernetes.enabled` of the chart.

**3. An agent without a repository has a container too.** When that computer breaks, what it wrote is lost. The page says so at the place, as for every other one.

**4. An agent on Claude whose account has not signed in there** begins there all the same, and asks in its terminal.

**5. A program that no other container takes yet does not start.** The agent says it in one sentence, and the choice shows the program grey with the same one. It asks
`runsElsewhere` for each program, so it is open on the day that one says yes.

**6. The way out is used only together with this.** With `AGENITY_WAY_OUT` and with `AGENITY_AGENTS_BESIDE=1` Agenity calls directly. It says that once in its log, and on the page
where a try finds nobody.

**7. Who ran there before goes out at the next start of Agenity, by itself,** as an agent moves today: with what is in no commit, and with its conversation where the program takes one. The agents do not run at
that moment, so nobody waits for a good one. Where the work cannot go along as it is, the agent stays stopped. The person reads which one it is, why, and in which folder its files lie. "Start" tries it again. "Start fresh"
begins without the files, says so before, and leaves them where they are. Where the
installation allows it with `AGENITY_AGENTS_BESIDE=1`, they run here again.

**8. A check that has no container does not run,** and the page of the checks says why. It never falls back to a place beside Agenity. On a computer a check gets its container from podman only,
also where Docker gives the agents theirs.

**9. What was written there before counts for nothing.** This is about a cluster, and about every installation that says `AGENITY_AGENTS_APART=1` (`apart.Anew`). On the computer of a person the home and the settings of git are
theirs and go on to count. Agenity trusts no file that an agent could have written while it ran beside it. A mark on the disk that says "this was done already" is not enough, because
an agent could have written that too. So it is done at each use, or at each start.

A folder of git's is opened only when it is a plain one, and one place says so for all of them (`gitFolders` in `internal/apart/git.go`). It goes by what is allowed: the names that git makes in such a folder, and Gitea in
its own, each of the kind that it has to be, and never a link. Everything else is not plain, and what cannot be read is not plain either: a list of what is bad would always miss one. Then git itself has to name just that
folder. `TestGitMakesNothingThatIsNotOnTheList` is red when a newer git makes a name that the list does not have. One that is not plain is never repaired, and nothing that a person or an agent has is deleted:

- **A copy** is thrown away and made anew.
- **A project of the built-in Git server** is laid aside, it alone. The log names it, and who opens the project reads where it lies. All others go on.
- **The folder of an agent** goes along as files, and no git of Agenity's runs in it. The person and the agent read that commits which were sent nowhere stay where they are.

Below `refs` and `logs`, where a branch can have any name, a file also has to begin as git begins one there. Each project of the built-in Git server, and each copy, has all of its objects itself: a list of further
folders of objects (`objects/info/alternates`) goes as a whole. Gitea makes none, also not for a fork or a pull request (`TestTheRealProgramKeepsTheObjectsOfEachProject`, with Gitea 28.5.0). In the folder of an agent
a line of that list stays when it leads to a folder inside that has all of its objects itself.

People and agents lay files of their own beside those of git in the folder of an agent: the text of a commit, what an open editor keeps. Such a plain file at the top of it gets `.before` at the end of its name, as the
settings do, and the folder is a plain one. No name for which git looks by itself is among them, also not one that differs only in large and small letters, nor the name of a state (`*_HEAD`, `MERGE_*` and the like),
because a newer git can have one more: with such a one the folder is not plain. In a project of the built-in Git server nobody has files of their own, so nothing is moved there.

What is done at each use, or at each start:

- **git in the folder of an agent** works with settings that Agenity writes first (`internal/apart/git.go`): the format, the branches, the remotes with an address of the kinds that we take, and who commits. Everything else
  in them goes, and hooks, filters, other programs and objects from outside the folder are off. `TestEachGitOfAgenityIsKnown` names every call of git there is, and is red with a new one. A further work tree of a repository that lies in
  the folder of an agent is opened too, once that repository has its settings from Agenity.
- **A copy** of a repository, for the memory and for the checks, is thrown away at the first start and made anew. At every later start its settings are written anew.
- **Files of an agent's folder** are read without following a link out of it: notes, and everything that goes along in a move.
- **Agenity itself, and the window of a sign-in,** start with a settings folder and a home that hold the sign-in and what Agenity writes into them. A Claude Code that cannot keep the two apart signs nobody in there, and says that it needs an update.
- **The built-in Git server** gets its settings, its hooks, its pages and its home anew before each start (`runtime/from_before_gitea.go`). Its projects, its accounts, its port and the key of its tables stay. If it
  cannot write the hooks of its projects it does not start, because without them a push goes past the rules of a project.
- **The map of the code** is made by a program in Python, which loads modules of the image only.
- **Every other program** that Agenity starts there comes from the image, by its name, or is Agenity itself. None has its path in the folder of the state.

An image from before this point keeps out only who is new, and one from before the default keeps out nobody unless it is asked to. So the chart tells the way out on which step it counts (`agenity way-out --apart=3`,
`apart.Holds`: 2 is this point, 3 is the default): an older image does not know that step, and the way out does not start with it. Agenity itself runs on without one.

## Who runs in the container of Agenity

Every process that Agenity starts there, read from `exec.Command`, `exec.Cmd{`, `ForkExec` and `syscall.Exec` in `internal` and `cmd` on 2 January 2027. "Outside" is what others write: an agent, a repository, a service.

| What runs | Whose code | What it gets from outside | Can it read a file, or open a connection, that somebody else chose? |
|---|---|---|---|
| Agenity (`agenity run`) | Agenity | Everything | It is the one that this is about |
| Agenity itself, the one that a person talks with, and its seats for the poker and the skills (`runtime/itself_programs.go`, `seat.go`) | The program of a maker, Claude Code, Codex or OpenCode, from the files of the installation | Words of people, of tickets and of agents | No. It starts only with settings that leave it the tools of Agenity and no shell, no file, no web, no tool server and no settings of a folder, and these are read again before each start. In a cluster its folders are made anew at each start too (point 9). A program or a version that cannot be held is not offered |
| The same program, asked for its version (`--version`) | The same | Nothing | No |
| The window in which a person signs in to Claude or Codex, and the questions who is signed in and how full the limits are (`runtime/claude_accounts.go`, `claude_login.go`, `codex.go`) | Claude Code or Codex | The keys that this person types. The questions come from Agenity alone | No. Each is one command of that program for its sign-in, not the program that works, and it ends with it. In a cluster its home and its settings are ours, and it opens no browser (point 9) |
| `git` for the copies of repositories, the folders, what has changed, work that goes along, and the code of a connector (`runtime/git*.go`, `mirror.go`, `luggage.go`, `changes.go`, `connectors/fetch.go`, `memory/repository.go`, `codemap/files.go`, `delivery/round.go`, `runtimehttp/server.go`, `local_sandbox.go`) | git | The address and the content of a repository | It reads the repository, and goes to the address that a person or their Git account gave. It works on copies of its own, and where it looks into the folder of an agent no hook and no program of that folder is in force (`changes.sh`, and point 9) |
| The Git server of the installation (`runtime/gitea_own.go`, `gitea_program.go`, `embedded_gitea.go`) | Gitea | What is pushed to it, and what people do on its pages | Its own folder. A person with an account there can let it copy a repository from a public address, or call one. It has no token of Agenity. The account of an agent makes no repository, no hook and no copy of a folder. Its settings and hooks are made anew (point 9) |
| The map of the code (`internal/codemap`, `connectors/graphify`) | The program `graphify` of Agenity's image | A copy of the code of a project, without links | It reads that copy. It runs nothing of it |
| Agenity once more, for one document after the other (`memory/apart.go`) | Agenity, with PDFium as WebAssembly that has no right at all | The bytes of a document from a repository, a page or a service | No. It gets these bytes and gives back text, without the environment of Agenity, and with an end for text, memory and time ([0044](0044-documents-and-their-clauses.md)) |
| The adapters that come with Agenity (`connectors/adapter.go`) | Agenity | What a service answers | Only its own hosts. It gets nothing of the environment. An adapter of somebody else has a container |
| `podman`, `docker`, `ip` and the like (`runtime/container.go`, `agent_network.go`, `places/podman.go`), the keychain, `doctor` | The system | Nothing | No. In a container without podman these find nothing |
| `gh` and `tmux` for the sessions of the first versions (`scrummaster/signals.go`, `typing.go`, `daemon/rc`) | The system | The name of a session | No. They are there only when somebody calls these commands |

What runs the code of others, and what becomes of it, unless the installation allows it beside Agenity:

| What | Where it would begin | What becomes of it |
|---|---|---|
| An agent | `runtime.Spawn`, the spawner | In a container of its own, or not at all |
| A check of what was pushed, with the display that a browser in it needs, the looks for what is not safe, and a program that an agent tries | `delivery.runBox` | In a container from podman or in a Pod, else it does not run, with the reason on the page |
| Steps with a key, and adapters of somebody else | `delivery/steps.go`, `adapters.go` | Only in a container, as before |
| The commands of a project in its own line, its tool servers and its hooks (`internal/line`, `drive/brings.go`, `delivery/by_hand.go`, `cmd/project_line.go`) | The agent, or a person in the folder | Where the agent runs, so never here |
| The judge of sessions (`scrummaster/judge.go`) | `CallJudge`, which nobody calls | Refused: it could do everything |
| The lead of the first versions (`agenity run` without `--no-shepherd`) | `runtime.Spawn` | Refused, with a line in the log. Agenity goes on |

## What was not chosen

- **A check at each way to start an agent.** There are more than ten of them, and the next one would forget it.
- **A switch on the page.** See point 1.
- **Running beside Agenity where nothing else is there, with a word about it.** Nobody reads the word before something has happened.
- **Another user for agents in the same container.** It needs a right that the container does not have, and the network would still take both for one.
- **One cleaning at the switch, and no more.** It would need a mark that it was done, and an agent could have written that.
- **Making a repository for an agent that has none.** It would keep its work when a computer breaks. It is more than this record is about.

## Consequences

- An installation needs room for as many containers as it has agents, and its cluster has to answer before one begins.
- A computer needs podman or Docker, and the image of the agents, before the first agent starts there. A computer with Docker alone runs agents and no checks;
  until now they could run beside Agenity there, behind the walls of [0030](0030-each-push-is-checked-in-a-round.md).
- After the update an account of Claude signs in once in the cluster, if it has not done that yet, before its agents go on.
- Who is here only because a sign-in service knows them only reads, with that setting and without it ([0084](0084-single-sign-on-is-a-connector.md), 12): a container keeps an agent from the files of Agenity, and says
  nothing about who may have one.
- A new program of an agent needs its way into a container of its own before it can be used.
- A new `exec.Command` in the daemon belongs into the table above. The tests `TestNoAgentBeginsBesideAgenity`, `TestTheSpawnerBeginsNoneBesideAgenity` and `TestNothingOfAProjectRunsBesideAgenity` hold
  the two places where the code of others would begin, without any setting; `TestNothingRunsBesideAgenityUntilSomebodySaysSo` holds what the two settings mean together,
  and `TestWhereNobodyGetsAContainerNoAgentStarts` the sentence of an agent that gets none. A new call of git belongs into the list of `TestEachGitOfAgenityIsKnown`.
- The first start after the update takes longer in a cluster: each copy of a repository is fetched once more, and the built-in Git server writes the hooks of each project.
- Point 16 of `scripts/real-cluster.sh` shows it in a real cluster: who ran beside Agenity without a repository waits for the word of a person and then has a Pod, and no process of an agent
  is left there.
