# 0052: An agent tries a command in a box before it pushes

- Status: accepted, 31 December 2026
- Patterns: a job with a lease on its box; admission by class (the check of a push before a try) without taking anything away from who runs; a fair queue by agent; a content-addressed hand-in;
  a run at least once, a message at most once; single flight for the same try
- Builds on: [0030](0030-each-push-is-checked-in-a-round.md) (the round), [0039](0039-each-round-has-a-box-of-its-own.md) (its box), [0045](0045-a-cluster-of-your-own-calls-its-agenity.md) (boxes in another building)

## The problem

An agent has two processors and 4 GB beside itself. A whole build or all tests of a larger project do not fit there, or take the memory of the agent. The boxes with room are only for what was pushed. So an agent
pushes half of its work only to see whether it compiles, or it runs nothing, or it makes its own computer full. Whoever moves the work of several products into Agenity is used to more: MEASURED for one night,
some 3,900 commands in eleven hours went to hosts with room, one line each: a folder, a command, and the exit code and the output came back.

## The decision

**1. One tool, `agenity.try`.** With a `command` it runs that on the files of the agent as they lie in its folder at that moment, with all that is in no commit. The call answers at once with the name of the try and its place in the row, or
waits up to 50 seconds when the agent has nothing else to do. The agent goes on, and one message tells it the end. With the name of a try the same tool shows how far it is, gives the whole output in pieces, and stops it.

**2. It is the round's box and nothing new.** The same order for the same place, the same first process, line, proxy, limits and walls. What a round has more does not belong to it: no merge with the main branch, no status, no word at a
ticket, no look for what is not safe, no proof. A try says nothing to anybody but its agent, and closes nothing.

**3. The files are handed in by their content, twice.** The place of the agent makes a commit of what lies there, in a repository of its own beside the agent's (`changes.sh`, "try"), so nothing changes there and no setting of the agent's repository is in force.
It hears by name what Agenity has already (the branches in the copy of the project that the rounds use), and sends one pack of what is new against that. When that is more than 4 MB, Agenity fetches the main branch first and asks again: most of what is large lies at the Git server already.
More than 200 MB is refused, with the sizes. Agenity keeps the pack as one file until the try is over and hands the box a second one out of its own copy, with the commits that this box does not have yet. All of it goes at once: to a cluster somewhere else each file takes the time of the way there.
- *What git ignores stays there*, and so does a new file that looks like a key and one of more than 50 MB. The answer names them. Of a repository inside the repository nothing goes.
- *The history is short:* the commits since the branch left the main one, and that one. So a check of "what is new against the main branch" works, and nobody carries the twelve years before it.
- *Agenity itself never opens this pack.* Git unpacks it in the box, inside the walls of a step. So nothing that an agent has put together is read by a program that has keys.

**4. The box stays for its agent for a while.** What a compiler has made is worth more than what was fetched, and it need not be carried when it can stay where it is. When a try is over its box waits for the next one of the same agent in the
same project, for half an hour on this computer and for five minutes in a cluster. The next try lays only the files that are other ones over the old ones, takes away what the last command has left, and keeps what git ignores: `node_modules`, `target`, the caches of
Go and npm. Nothing runs in such a box, and it holds no turn of anybody. On a computer it holds disk and nothing else, so it goes when the disk is short, when more than twelve wait, or when its time is over. A cluster keeps processors and memory for it, so there it goes as soon as somebody waits
for room, a round or another try. In both cases it goes with its agent and with Agenity. An agent that has got another name, or that has taken over from one whose subscription was used up, is the same one. With `fresh` an agent asks for a new box.
- *No other agent ever gets it, and nothing of it goes into the store* of the main branch ([0039](0039-each-round-has-a-box-of-its-own.md), point 7). A fresh box gets a copy of that store as each round does, and runs `setup` of the project once, and again when a file has changed that names tools or packages, or when `setup` itself leaves files that git does not ignore: those go away with the next files.
- *It is the agent that may fool itself.* What its last command left where git does not look is there at the next try. That is why a try proves nothing: the round begins from the store.

**5. The check of a push goes first.** Tries have a number of boxes of their own, which the person sets beside that of the checks. While a check waits for memory, disk or its Pod, no try begins. On a computer that has room for two boxes
a second try waits as long as no check runs: that room stays free for the next push. A try that runs is not ended for a check: its work would be lost, and it has its time.

**6. Each agent gets its turn.** Next is the try of the agent that has the fewest running, then of the one that has waited longest since its last. An agent has at most five in the row. It hears its place there, and what is waited for.
The same command on the same files of the same agent runs once: who asks again gets the one that is there. *Two agents do not share one:* the box of the first one can hold what it has left there, and the second one asked for an answer of its own.

**7. Only a command that ended has an exit code.** The kernel tells it to our program, as in a round. All else has a word of its own:

| `state` | What it says |
|---|---|
| `waits`, `runs` | how many go first and what is waited for; for how long, and at which step |
| `ended` | `exit_code`, and nothing about good or bad |
| `limit` | which one: time, memory or disk, how much there was, and who can raise it |
| `not_run` | the command never began: there is no box, the store or `setup` of the project failed, a host is not allowed |
| `unknown` | it began, and nobody knows how it would have ended: the box broke, the computer had no memory |
| `stopped` | the agent, or somebody who took the agent away |

**8. Agenity starts again in the middle.** What waited waits on, in its place. What ran begins once more, on the same files, because a box changes nothing outside; when that happens twice it is `unknown`. In each case the agent hears it. The message is noted before it is sent, and when
the agent is not there yet it is sent again for ten minutes.

**9. What comes back besides text.** The answer names the files that the command has changed or made, as far as git does not ignore them, and gives the difference as a text for `git apply` when the agent asks for it. Nothing is laid into the folder of the agent: it has gone on
working there, and a formatted file of five minutes ago over a new one would be lost work.

**10. Where there is no box there is no try.** Beside Agenity it would run on the computer on which the agent is anyway, and a second way to run something there would only be a way around its limits. The tool says so, and the agent runs it itself.

**11. What it costs stands at its ticket:** how many tries and for how long a box worked, at the ticket at which the agent works then. One event for each try would fill the log, so they are booked with the tokens, every ten minutes.

## How fast it is

Measured on a host with 16 processors, with the stand-in for podman of the tests: the program, the line, git and the walls are the real ones, and what a real podman needs to start a container comes on top. From the call to the first line of the command:

| | this repository (2,131 files, 28 MB) | a public one with 16,248 files, 715 MB |
|---|---|---|
| the first try of all, Agenity has nothing of the project yet | 2.5 s | 44 to 46 s, of which 27 to 29 s are the main branch from the Git server |
| a new box | 1.1 s | 18 s |
| the same box, one file changed | 0.6 s | 0.6 to 0.9 s |
| the same box, nothing changed | 0.4 s | 0.3 to 0.5 s |

To build one package of this repository with what it needs took 5.7 seconds the first time and 0.3 seconds after a change of one file of it.

## What was rejected

- **A service that keeps computers for builds,** or a runner of a Git server. A second place with its own rules for keys, network and limits, beside the one that is there.
- **The stand-in of a push:** a hidden branch and a round on it. A round merges, looks for secrets, breaks the files and runs again: right for a proof and minutes too long for "does it compile". And a branch at the server is seen by everybody.
- **One cache for all agents of a project,** or that of the main branch open for writing. The fastest, and one agent could leave a changed compiler there for the round that is to judge it.
- **A cache for each agent, packed after each try.** For this repository it is 731 MB after all tests are compiled, 180 MB when it is packed: a second here, and the time of the line twice for each try in a cluster somewhere else, for what the box that waits has anyway. Packed only when such a box goes it would spare an agent that comes back
  after a long time its first full build, 53 seconds here. That is left for later: it lies on the disk of Agenity, for each agent, and needs a rule for when it goes.
- **A box that ends a running try when a check comes.** On a busy day a long try would never come to its end.
- **To write the changed files into the folder of the agent.** See 9.

## What is not built yet

- A picture that a failed page test has made comes back only as a name, or in the difference when git does not ignore it. To show it to the agent and at the ticket needs a way for files out of a box, with a limit of its own.
- Submodules and large files (LFS) are not in the box, as in a round.
