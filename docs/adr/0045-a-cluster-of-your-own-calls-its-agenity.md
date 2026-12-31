# 0045: A cluster in a building of your own calls its Agenity

- Status: accepted, 31 December 2026. Built for the checks. For agents see "What is not built yet"
- Patterns: reverse connection (the side behind the wall opens it); trust on first use with a one-time token, then a key of one's own; end-to-end encryption through a relay that need not be trusted; ports and adapters; one image and one chart
- Builds on: [0007](0007-agents-call-home.md) (the line), [0008](0008-agents-run-in-places.md) (places), [0039](0039-each-round-has-a-box-of-its-own.md) (a box for each round)

## The problem

Agenity runs in one place, and somebody has computers in another: a cluster in the cellar, behind a wall that lets nothing in. Agents and
checks shall run there. Today the small program that starts Pods (`agenity pods`, 0008) works only in the cluster of Agenity itself:

- Agenity calls it. From outside nobody gets through the wall, and nobody shall open a port for that.
- It lets Agenity in by a token of the cluster, checked with the public keys of the same cluster. Agenity elsewhere has no such token, and
  cannot read those keys to know the other side either.
- The Pods call Agenity's own address in the cluster.

## The decision

**1. The small program calls, and Agenity orders over that line.** `agenity pods` gets a setting `--key-secret`, which
says that Agenity is somewhere else, and the door to it in `AGENITY_LINE`. With them it opens the line of 0007 to its Agenity, one connection to the outside, over the same WebSocket or the same hub as an agent. Agenity opens channels of a new kind on
it, `orders@agenity.org`, and speaks on them what it speaks today with the program beside it: the same questions, the same orders, the same
answers. So `places.Kubernetes` stays one adapter; only how its client gets a connection is different. This side of the line offers nothing
else: no terminal and no command, because whoever could run something there would have its rights in the cluster.

**2. It proves itself with a key that it made, and never with one of the cluster.** Agenity makes a token that opens a line once and within an
hour, as for a container. The program makes its key at its first start, shows the token with it, and from then on that key counts. The
private half stays in one Secret in its namespace. The setting `--key-secret` names it. It has the right to read and write that one Secret, by name, and no other. It knows
Agenity by the fingerprint that came with the token, so nobody between the two can be either of them. Agenity gets no token, no address and
no certificate of the cluster, and asks for none.
*The person can take a cluster out at any time:* its key does not count from that moment, and what ran there is stopped or ends by itself.

**3. The Pods call the small program, and it passes the bytes on.** An agent or a box there finds its Agenity at a port of the small program
in the same cluster (`--pass`, and `--here` is its address there). For each call it opens a channel `carry@agenity.org` to Agenity and copies. What it copies is the SSH of 0007 between
the Pod and Agenity: the Pod knows Agenity by its fingerprint, and the small program can neither read it nor take a side. So one connection
leaves the building, to one address, and a box still reaches nothing but one port in its own cluster. What a box fetches comes over
the same way, from the hosts of 0039, point 4.

**4. One chart and one command, and Agenity hands the chart out itself.** It is the chart of Agenity with one value:
`helm upgrade --install agenity-<id> <chart> --reset-then-reuse-values --set-string home.line=...`. With it the chart installs only the small program, its account, its rules for Pods and for the network, and that Secret. They are the same
templates as in 0008 and 0039, so nothing holds in one cluster and not in the other. The page shows the command with everything in it, once.
The token in it is worth nothing after the first line, nothing after an hour, and nothing after Agenity itself has begun again: it is in no
file. The page then says that the cluster needs a new command, and one tap gives it.
- *The chart is in the program* (`deploy`), and lies at the address that the cluster calls anyway: `<address>/building/agenity-<version>.tgz`. So
  chart, images and Agenity always fit together, also where an Agenity is no public release, and no registry and no package of ours has to be
  open. Everybody can read it, because Helm brings no sign-in; there is no secret in it.
- *The images in it are the very ones that Agenity runs with.* Its own chart tells it (`AGENITY_IMAGE`, `AGENITY_AGENT_IMAGE`), or whoever
  runs it; without that a release takes its own by its number, and any other build says that it does not know one, and gives no command.
- *A sign-in in front of Agenity would stop Helm and the cluster alike.* So Agenity first fetches the chart itself, over that address and
  without a sign-in. When something else answers there, there is no command, and the page says what to let through (everything under
  `/building`, where Agenity itself asks for the key of a cluster). The other way is `--direct-listen`, an address with nothing in front, where
  `/building` is answered too; when there is one, clusters call there. When nobody answers Agenity at its own address, the command stands there with
  that sentence, because some networks do not let a computer in at the address of its own.
- *Over a hub* there is no address with files. The page has the chart as a download, and the command names the file.
- *Each connection is an installation of its own* there, `agenity-<id>`. So two Agenities can have one cluster, and what somebody has set for
  one, such as a registry or a limit, stays with the next command (`--reset-then-reuse-values`, Helm 3.14).

**5. The person chooses where, and gets a proposal.** A cluster that called is a place like the others, with the name that the person
gave it, on the page and for the lead. For the checks there is one choice under More, Checks: *Where Agenity proposes it* (in the cluster in
which Agenity runs, else with podman on its computer, else beside it), or one of the clusters that call, by name. Nothing moves by itself to
a place that the person did not choose, also when the chosen one is full, away or taken out: then the work waits, and the page says for what.
- *It counts for all projects of this Agenity,* so only the person whose Agenity it is chooses. Everybody else reads where the checks run.
- *What waits goes there too.* A round that has no box yet takes the new place at once. One that has a box ends where it is.
- *Its wall is tried in each box,* as in 0039, point 12, before a file of the change is in it. When the network of the cluster holds no
  NetworkPolicy, no check runs there, the page says so, and it is tried again after ten minutes.
- *Each kind of processor has a store of its own* (0039, point 7), because the programs of one do not run on the other.
- *The Git server does not hear the name of the cluster.* A status at a commit is read by everybody who reads the repository, and the name of
  a building is nobody's business there. It stands on the page, in the log of the round and at the lead.

**6. When the line breaks.** The small program calls again, with the pauses of 0007. Agents go on, and find back in through it. A check
that ran is "nobody knows" and runs again. Its Pod does not outlive it: a box goes a minute after its end, and all of them go when there has been
no line for a minute, also when it never comes back. A cluster of somebody else keeps nothing of a round. While there is no line Agenity gives no order there, and says "The cluster <name> has not called
for 12 minutes" instead of a guess. That does not count as a try, so a line that is down for a night turns no commit red. An order that was
sent and not answered is asked for again by its name, as today. What an earlier Agenity has left there is taken away before the first box.

**7. Versions.** The program says its version when Agenity asks what the place has. An older one than Agenity still works as far as the orders
have the same form, and the page says that it is of another version and that a new command brings it up to date. That is the same command as in point 4.
*A new command cuts nothing:* what is there works on until somebody has typed it, so nobody loses a cluster by a tap. From then on only the new one is let in.
The program keeps its key in that cluster, and then SSH asks it for no token; so it says by the sum of its token that it has come with that command,
and the command counts no more, also for whoever has read it.

**8. A company has rules of its own.** Whoever knows only `kubectl` and `helm` meets them at the first try, so the page says beside the command what to add:

| What stands in the way | What holds |
|---|---|
| The way out goes over a proxy, or the company signs certificates itself | `home.proxy`, also with a name and a password, and `home.ca`. Both lie in the Secret with the line. The address of Agenity has to begin with `https` then |
| Restricted Pods only | The program and each box keep to the strictest rules that Kubernetes has, so nothing has to be added |
| No Pod without limits, a quota | Each has them. A box that does not fit into the quota waits, and the page says what the cluster has said |
| Images only from a registry of the company | `image.repository` and `elsewhere.kubernetes.image.repository`; tag or digest stay those of the chart. `image.pullSecrets` for a sign-in there |
| No right to create a namespace | One that is there does it too: nothing in the chart has the name of one |
| No right to install a rule for the whole cluster | `elsewhere.kubernetes.admissionPolicy=false`. Then the right to create Pods in that namespace is held by nothing, so it has to be a namespace with nothing else in it |
| Something that changes each new Pod, such as a mesh that adds a container | Not taken: the rule of the chart knows the form of a box and refuses any other. Such a namespace has to be left out there |

## What shows it

`scripts/real-cluster.sh` runs an Agenity in a network of its own, without a way into a cluster of three computers beside it.

- **Point 13**: the command of the page, a push, the choice, green and red, a line that is cut in the middle of a check, a second command. The
  Git server there is a small stand-in that speaks as the GitHub of a company.
- **Point 14**: the same with the real GitHub and this repository. It makes two branches of one commit each, reads there what Agenity says of
  them, and takes them away again. So it has a job of its own, the only one whose token may write, and runs for no fork. That token belongs to
  no person and is refused where a person connects an account, so Agenity has it from its environment there. Connecting an account is in point 13.

## What is not built yet

- **Agents there.** The line carries them, but no agent can be sent to such a cluster yet.

## What was rejected

- **A kubeconfig or a token of the cluster in Agenity.** It is what the person does not want to give, it needs a way in, and it opens more
  than one namespace needs.
- **A tunnel for the API of the cluster** (Konnectivity, a VPN). Then Agenity speaks with the API itself and needs its rights.
- **The runner of a Git server as the way in.** It runs checks and no agents, and belongs to one Git server. It is point 4 of the tickets, for
  those who have runners already.
- **Letting Pods call Agenity directly.** Each Pod would need a way out of the building, and a box more than one port.
- **Signing Agenity's orders one by one.** The line does that already: only the holder of Agenity's key is at the other end.
- **The chart from a registry.** It has to be public, which only a person can click, and it has only the numbers of releases, so an Agenity
  between two of them has no chart there that fits. The release publishes it all the same, for whoever installs Agenity itself.
- **A chart of its own for the small program.** Two sets of rules for the same Pods drift apart.

## What follows

- Whoever has the key of Agenity can start Pods of one form in one namespace of that cluster, and nothing more: the policy of the chart holds
  the small program to it, and the person who runs the cluster can read and change that policy.
- The small program sees how many bytes go where, and when. It does not see what they are.
- An installation of Agenity on a computer without an address of its own needs the hub for this, as for all that calls it from outside.
- The sign-in of a Claude account stays in that cluster, as in [0027](0027-a-pod-gets-the-folder-of-its-account.md): somebody signs in there once for each account.
