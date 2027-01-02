# 0039: Each round of checks has a box of its own

- Status: accepted, 31 December 2026. It carries on [0030](0030-each-push-is-checked-in-a-round.md) and changes its "What the code of a round reaches" wherever a container can be started. Since 2 January 2027 the hosts that a box reaches while it fetches are those of the connectors of the languages ([0103](0103-how-a-project-is-built-and-tested-comes-from-connectors.md))
- Patterns: ports and adapters (a place is an adapter, [0008](0008-programs-run-in-places.md)); a job as an order with a limit and a result; an outward-calling worker over one line
  ([0007](0007-agents-call-home.md)); a trust boundary between the program that watches and the code that is watched; a forward proxy with an allow-list of names; bulkhead; a queue with
  admission by free room; a cache that only the main branch writes

## The problem

A round runs code that an agent wrote. Until now it ran beside Agenity, behind walls that a process puts around itself. It could use all memory and fill the disk, its network was open, two rounds could not
run at the same time, and where agents have containers and the computer has no Landlock, no round ran at all. And a person wants to say where it runs: on this computer, in the cluster of Agenity, or in the
cluster of their own building, whichever Git server they have.

## The decision

**1. A round is a job, and one kind of order carries it.** A place does the same for an agent and for a job: it takes an image and a size, starts one container, says how it stands, and ends it. So `places.Order` gets the
mark `Job` and a limit for the disk, and no second interface. What differs is checked where the order is made: a job always has an end, never a sign-in, a port or a person at a terminal, and its result is an exit code. A
place that does not know jobs refuses one; it never starts it as an agent.

**2. Nothing of the computer is in a box.** No folder and no socket is mounted into it, and it has no network at all. It has one way out, the line of 0007. In podman that line needs no address: it is the
standard input and output of the container. So the same program works where Agenity is on the other side of a router, and nothing has to reach into the place.

**3. The commit is handed in, never an account.** Agenity merges the commit with the main branch itself, as before, and sends the result as a bundle of Git: these two branches with their history, as the workflow file fetches
them too, and no other branch. The box knows no address of the Git server and no account. Its pass opens the line once and is worth nothing when the job is over.

**4. The box reaches a few hosts, by name.** What the programs in it fetch goes through a proxy at their own `127.0.0.1`, over the line, and Agenity opens the connection: only to port 443 of the hosts of 0030 and of those that the person
has added, and never to an address of the computer itself. A name that points into the network at home counts only when the person has added it. A host that was refused stands in the result by its name, with
the button that allows it. The hosts are a setting of the person and stand nowhere in the repository, because an agent could change them there.

The button allows the host for the project that asked for it, and for no other one. What a person adds in the settings holds for all of them.

A filter in the network of the container would need root, and would know addresses and no names. The price: all that is fetched passes through Agenity.

**5. Two witnesses say what came out, and the code of the change is neither.** The *place* knows that the container ended, with which code, and whether a limit ended it. *Our program* is the first process of the container; it starts each step, and the
kernel tells it how the step ended. It says so over the line. What a step prints is a log for people and decides nothing.

Both run as the same user: a second one needs rights that a careful cluster gives to nobody. This keeps them apart:

| The code of the change tries | What stands against it |
|---|---|
| to print "green", or to write a file with a result | There is no such file, and nobody reads the log for an answer |
| to end our program | It is the first process of the container. The kernel hands it no signal from inside that it does not ask for, and it asks for none |
| to end the program that runs one step | That is its parent, and it can. Then nobody knows the code of the step, and the round is red |
| to read the pass, write into the line, or change our program in memory | Our programs take themselves out of reach (`PR_SET_DUMPABLE`): the kernel then refuses `ptrace`, `/proc/1/mem`, `/proc/1/fd` and the environment to a process of the same user |
| to put another `mise`, `git` or shell into place in `setup` | They are in the image, which nobody in the box can write |
| to leave something running after `setup` | Each step ends with all that it has started, before the next one begins. Where the kernel does not let it end one, nobody knows what the next step would find, and the round says so: it is not green |
| to say "no such host" or "the box is broken" and be excused | What our program has to say comes on a way of its own. Where the words of the change can be true, nobody knows, and that closes no ticket ([0030](0030-each-push-is-checked-in-a-round.md), point 6) |
| to take its files away, or shut them, so that nobody can try the check with broken ones | Agenity is the same user and opens them. Where they are gone the round is red |
| to use up memory, disk, processes or time | A limit, and its name in the result |

*What else could live on, from a step into the next one or from a box into the next box:*

- *A mount.* Nobody in a box may make one. In a user namespace of its own a program can, where the computer allows that, and it is gone with the last program there; those are ended like all others.
- *A program behind a namespace of its own, or one that cuts itself loose.* Our program takes over each one whose parent has gone, and the next step begins only when the kernel says that nobody is left.
- *A timer or a service of the computer (systemd, cron, at), also as root.* A program would have to ask for it over a socket, and none is in a box: no file of the computer, a network of its own with nothing in it, and the user has no rights. Podman makes a timer only for the health check of an image: that of the agents has none, and no change names another image.
- *A socket.* It ends with the programs that hold it. A box has a network of its own, so no other box can call it, nor find one by name.
- *Shared memory, queues, `/dev/shm`.* They belong to the container and go with it. Within one box they are what files are.
- *The keyring of the kernel.* It belongs to the number of the user, which two boxes have in common, so each call for it is refused.
- *The store of tools and packages.* Only a box of the main branch writes it, each other one gets a copy (point 7). Beside Agenity (point 10) the rounds of one project share a cache of packages, as 0030 says, and there one can leave something for the next.
- *The memory of a program that crashed.* The kernel gives it to a program of the computer, which keeps it on the disk. No box ever reads that, but it would fill the disk past its limit, so a step leaves none (`RLIMIT_CORE`).
- *Files.* This is what is left: `setup` writes files that the check reads, because it generates code and installs packages. A `setup` that writes what the check wants to see stands in the commit.

What stays possible is a check that the change itself has made weak. That is a matter of the check and not of the box: 0030 tries one with broken files, and more comes with the tickets for the judge.

**6. Limits.** Half of the processors, a quarter of the memory (2 to 8 GB), 10 GB of disk, 2,048 processes, and the time of 0030; the person can change memory, disk, time and how many run at once. Podman holds memory, processor and processes. Without root nobody can give a
folder a size: our program measures what the box has written and ends the step, as Kubernetes does it for its volumes, and it ends it too when the disk of the computer has less than 2 GB left. What a computer cannot limit without root is named on the page, never left out in silence.

A limit says which it was, how much there was, and where the person can raise it. Whoever raises it has what it ended checked again. Agenity has chosen the size by the size of the computer, so a limit is the fault of a change only where a check of the project has passed
within it before; else nobody knows. The same holds when the whole computer had no memory left: the kernel ends a box first then, and counts it apart from a box that came to its own limit (`oom` and `oom_kill` in `memory.events`). It counts `oom` at the group whose limit it was. Where a second group with the same limit lies around that of the box, the outer one comes to it first, and in the box it looks like the computer. crun makes two such groups for systemd, so Agenity tells it to make one. A box that sees no `oom` of its own but was close to its limit does not know which it was: then the round says both, is not red, and is tried again.

The time of a step does not run while something comes over the network, up to six times the limit: each box begins with nothing, and a slow line is no fault of a change. Before the files of a commit are laid out on the computer their size is read in the repository, and it has the
limit of the disk too, as has the history of the branch.

**7. Only the main branch fills the cache.** Tools and packages are fetched once and kept as one file that Agenity holds. Each box gets a copy and can do with it what it likes. The file is made in a box of its own from the main branch
alone, after a round, when its lock files have changed and nobody waits. That round need not be green: on a slow line none ever is without the file. A round that is tried again waits until it is there. Everybody who has landed something there is in each round anyway, because a round runs on the merge with it. So no branch can leave something for another one, which was
possible until now. Each kind of processor has a file of its own, because the programs of one do not run on the other (0045).

**8. Full means waiting, and the page says for how long.** So many boxes run at once as have room, and one begins only when its memory and its disk are free now. What the boxes that run may write counts as taken. Until then the round stands in the row, with how long it has waited and what it waits for. It is never started
beside an agent instead. With little room a box gets less disk than the settings say, at least 3 GB; when that is not enough, the round waits for one that has all of it, and is not red.

Waiting for another check ends by itself. Waiting for memory, for room on the disk or for podman need not: after ten minutes the lead hears once since when it lasts, for what and what helps, and the person reads it in the talk of the team.

**9. Where a round runs is said in one sentence, with the reason,** at the ticket and in the settings. How long it waited, how long each step took and which limit ended it stand in its log and with the event.

**10. Without podman the way of 0030 stays:** one round at a time, beside Agenity, behind its walls, and the page says what they do not close. The same holds while the image of the agents is older than this. Whether there is a box is decided before a round begins. When podman does not
answer, the round waits; it does not run beside Agenity in secret. That a box has worked here is kept on the disk, so this holds also when Agenity starts before podman does. A container that podman
starts slowly is waited for as long as podman works at it. Only podman's own "no" says that the image is not there (`podman image exists`, code 1); a locked store is no answer.

A podman that answers and has never started a box, because the computer lacks something that it needs, is as good as none: the rounds run beside Agenity, with podman's own words as the reason, and a box is tried again after an hour. Where agents have containers and nothing here
can close such a round in, it stays unchecked and says why.

**11. Other ways to podman.**

| Agenity runs | What holds |
|---|---|
| on Linux, as a person | All of the above |
| on Linux, as root | The same. Podman can limit everything then. In a box runs user 1000 of the image, and that is a number of this computer too, because root's podman gives out no numbers of its own: what keeps the box apart are its own view of files, processes and network, no rights of root (`--cap-drop all`, and each step gives up the way to new ones before it becomes a program of the change) and nothing of the computer inside. An agent gets the same container there. Without root is better. Podman is not told `no-new-privileges`: then crun lays the rules of AppArmor for a container over its own ones, on Ubuntu as root, and no program in the box may end another one. A round was green there with what `setup` had left running |
| in a container, and calls the service of the podman outside (`podman --remote`) | The same. One thing differs: when Agenity is killed, the service goes on with a box. The next Agenity removes it when it starts, and without one it ends by its time |
| on a Mac | Podman keeps a Linux computer of its own there, and the boxes are in it. The sizes are those of that computer, often 2 GB. How much memory it has free nobody sees from outside, so no round waits for it; a box that finds none is "nobody knows". The page says this before the first round. **Nobody has seen it on a Mac yet** |

The first three are tested with a real podman (`scripts/boxes-real-podman.sh`): two boxes at once, the walls, the limits, what a change tries to be believed, and the end of Agenity.

**12. Where Agenity runs in a cluster, the box is a Pod there.** The small program of 0008 that starts the Pods of agents (`agenity pods`) starts it from the same order, with the same image, the same first process and the same line. The files of a project
do not know the difference. What is different is what a cluster can do and what it must not be asked for:

- **The box calls Agenity.** To hold the standard input of a Pod needs the right to attach to every Pod of the namespace, also to those with a sign-in. So the line is a WebSocket to a port of Agenity's own Pod (9092), at its address. Nothing else is on that
  port: a box that knocks there without its pass, or a second time, gets nothing, and the tools of the agents are on another one.
- **Its network is that one port.** A NetworkPolicy lets the Pod of a round reach nothing else: not the internet, not the API of the cluster, not the name server, not an agent. It has no name server in its settings either, because a question for a name is a way out too.
  The hosts of point 4 are reached by the Pod of Agenity, on port 443, and by no box.
- **That wall is tried, not believed.** Some networks take a NetworkPolicy and hold none of it, and the cluster says so to nobody. So before a file of the change is in the box, it knocks at the port of Agenity's tools. When that opens, nothing of the change runs there: from then on the rounds run beside
  Agenity as in point 10, and the page says that this cluster does not keep a box from its network.
- **There is no key in it.** No token of a service account, no Secret, no volume but empty folders, and no order names a project, a commit or a person. The policy of the chart holds the program that starts Pods to exactly this form for a round: this command, these arguments, an end, no name server.
- **It takes nothing from an agent.** The cluster keeps for a box all the memory and the disk that it may use, and a quarter of its processors. So a box never makes a computer so full that the cluster ends somebody else.
  What an order for a Pod cannot say is how many processes it may start. That is a setting of each computer of the cluster (`podPidsLimit`), and the page names it.
- **How it ended comes from the state of the Pod.** Here a limit can end the whole container, and with it our program. The cluster then says that it was the memory or the disk, and the round says that. A box whose computer goes away begins once more. When that happens a second time nobody
  knows how the change is: it is not red, because computers of a cluster do go away, and its ticket stays open until a round has come to its end, because a change can fill the disk of a computer to have that said. It is tried again later, as everything that nobody knows.
- **No room means waiting there too.** The Pod stands in the row of the cluster for up to 15 minutes, because a cluster that adds computers does it only for a Pod that waits. After that the round steps back and lets others try. A full quota shows as its own sentence.
- **What the cluster does before the box calls is nobody's fault.** Nothing of the change has run by then. So a slow image is waited for as long as it is on its way, because whoever ends the Pod begins it anew. An image that cannot be fetched, a computer that goes away and a Pod that somebody
  deletes put the round back into the row with that reason. None of it uses up a try, and the ticket stays open.

The image is that of the agents, called by its content and not by its name, so one that is built meanwhile changes no round. It has mise in it now (44 MB more to fetch, 193 MB on the disk), so agents do not fetch it either.

## What was rejected

- **A container for each step.** The place alone would know each code. But then the files lie in a volume that outlives a container and has to be shared, which a cluster does only on one node; and a start for each of five steps.
- **A folder of this computer in the box.** It needs numbers of users that fit, labels of SELinux, a path that podman sees when Agenity itself is in a container, and does not work in a cluster. It would be a second way.
- **Podman's network with a list of addresses.** Without root there is no filter, and `registry.npmjs.org` has other addresses tomorrow.
- **One cache that every round writes,** as in 0030: a commit can leave a changed `node` there, and each later round believes it.
- **`--userns=auto`,** numbers of users of its own for each box: podman copies the image for each, about 4 GB. A box has no number of the person or of an agent as it is.
- **A `Job` of Kubernetes for step 2.** It repeats what has failed and keeps a second state beside ours; its Pods are made by another account, so the policy that holds ours to one form would not see them.
- **`pods/exec` and `pods/log` for the result.** Both rights count for each Pod of the namespace, and an agent's Pod has its sign-in.
- **The internet for the Pod of a round, with a list of addresses.** The same as with podman: a NetworkPolicy knows no names.
- **OpenShell, gVisor, libkrun.** Stronger walls, each with a service or a kernel that few computers have. They fit behind the same order later.

## What follows

- A box that may fetch from `github.com` can also send there. Nothing in it is secret but the project's own files, and those of a private project can leave that way. Fewer hosts are better, so none is on the list that a round did not need.
- A project that needs another host for its check is red after this change, with the name of the host and one tap to allow it. Beside Agenity, without podman, the network stays open as it was.
- What a Git server gives out is fetched whole into the repository that Agenity keeps of it, before anybody can read a size. That has only the time limit of a fetch.
- The folders with tools and packages of rounds beside Agenity go away once a box has worked.
- Docker is not used for boxes yet: the way of 0030 stays there.
- In a cluster all that a round fetches passes through the Pod of Agenity, and the tools and packages of the main branch go from there into each new box. That costs its network a few hundred MB for each round, and no volume that several computers share.
- A cluster of its own that adds its rules for Pods has to allow the form of point 12: `command` and `dnsConfig` for the label `agenity.org/runs: job`, and the way to port 9092.
- A cluster in another building is step 3, the runner of a Git server step 4. They are written here when they are built.
