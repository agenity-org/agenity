# 0091: What a person connects has a way out

- Status: accepted, 2 January 2027
- Patterns: a forward proxy (`CONNECT`) as an egress gateway; zero trust between the two (a projected service-account token with an audience of its own, checked at each
  connection); least privilege per workload (the way out has an account without a right, and a network of its own); look up once, check every answer and connect to the
  checked address, against a name that changes where it leads; fail closed, with the reason in words
- Builds on: a connector has a file that says which hosts it talks with, and a person says yes to them ([0077](0077-every-service-is-a-connector.md)); what is
  connected is used ([0086](0086-what-is-connected-is-used.md)); the token of a service account that the cluster signs, as the program that starts Pods asks for one
  ([0008](0008-programs-run-in-places.md))

## The problem

Anybody can connect a service. An installation in a cluster often closes its network, and opens it for a list of hosts that is written before anybody knows what will be
connected. Then a connector that a person brings is added and never answers: the packets are dropped, and nobody is told why. Opening the network of the workspace for
everything would open it for all that runs there too.

## The decision

**1. One small program in a Pod of its own is the way out** (`agenity way-out`, `internal/wayout`, the same image). Agenity asks it with `CONNECT host:443` and speaks TLS
with the service through it. So the way out sees the name of a host, and no word of a call and no key.

**2. Only Agenity itself gets a connection.** It shows a token of its service account, made for the audience `agenity-way-out` and for nothing else. The cluster signs
it anew within ten minutes, and it opens nothing at the Kubernetes API. Besides, the network lets only the Pod of the workspace come to the way out.

**3. The way out knows the keys of the cluster without a way to the cluster.** Its network leads to the internet and not to the Kubernetes API, and its account has no
right. So Agenity brings the public keys along when it is asked for them, from the program that starts Pods, which has read them. The way out does not believe them: a
key counts when it fits a token of the way out's own account (`pods.Proved`). Nobody else ever sees that token, so nobody can make another key that fits it. A proven key is proved
again after an hour. When the cluster has exchanged its key, a call can hear "not ready yet" for some eight minutes, until both tokens are signed with the new one.

**4. It leads to the open internet and to nothing else.** Port 443, and a name, never an address in numbers. The name is looked up once. Every address that
comes back has to be a public one, of version 4 or 6, also where one is written inside of the other, and the connection goes to an address that was checked. What leads into the cluster, to a
machine, to a private network or to the address at which a cloud tells its machines about themselves is refused. The network rule of the Pod says the same once more. So are the names of
the installation itself (`--not`): their gate has a public address, and whoever came to it from here would look like somebody from the internet.

**5. Agenity asks only for a host that somebody said yes to, or that is being tried.** It is the list that the page shows as "It may talk with", and an address that the
person typed. All calls for connectors go through one place, `wayout.For`, with that list. A host that no connector names is called directly, as before, and the page says so when
nothing answers. A program that Agenity starts for one call, `git` above all, gets a proxy on the same computer with a password for that one call, and never the
token (`wayout.Beside`).

An agent of a connector that is switched off gets no work: the run of an automation that names it fails and says why, also with a key of its owner. An automation keeps only the address of the
card. So when the connector was taken away altogether, that counts as an address which a person has typed, unless it is one of an adapter.

OneDrive and SharePoint get their files from hosts that no file of a connector can name, so these stand in the code of their connector (`connectors/microsoft`): beside that of the sign-in and that of Graph the domains where Microsoft
keeps files. Graph answers the question for a file with an address (`302`), and Agenity fetches the file there without the token of the person. Such an answer may name any host. So the way
out is asked only for one of these domains and what is below it: `sharepoint.com`, `microsoftpersonalcontent.com`, `files.1drv.com`, `onedrive.live.com`, `storage.live.com` and
`livefilestore.com`, and for the clouds of states `sharepoint.us`, `sharepoint-mil.us` and `sharepoint.cn`. Any other host is called directly, as before: one that Microsoft takes tomorrow
goes on working where the network is open, and where it is closed the error names it. This was read on 2 January 2027 in Microsoft's pages "Download driveItem content" and "Required URLs and
ports for OneDrive consumer", and in its lists of the addresses of Microsoft 365. `microsoftpersonalcontent.com` stands in none of them: people name it as the place of personal files, and the
name leads to hosts of SharePoint. Nobody has tried any of it with an account.

**6. An agent never gets the general way out.** Its network is the one that its project has. An agent in a Pod of its own has no such token, and the network does not let it come to the
way out. Agenity does not hand on the address, the token or a connection, and no tool opens one: what an agent asks of a connected tool goes through Agenity, which calls that one
service. An agent elsewhere whose git goes through Agenity reaches only the one repository with which it was started. A person gave that one. Where agents shall reach the maker of their model through the
workspace, that is a way of its own with hosts that stand in the program or in the chart, and never in a field that a person types.

**7. The way out is used only where no agent runs in the Pod of Agenity itself.** An agent there would have the user of Agenity. It would read what that user reads, whatever the mode of a file is,
and have the same network address, so the token would be no border between the two. Agenity starts none there unless the installation allows it with
`AGENITY_AGENTS_BESIDE=1` ([0094](0094-only-agenity-runs-in-its-container.md)). With that Agenity does not use the way out, and says so.

**8. One line for each connection,** as JSON on standard output: when, for which connector (its ID), which host, and the verdict. Nothing else of the call stands there, no address in numbers and no
token. The line of a refusal has its reason:

| Verdict | When |
|---|---|
| `admitted` | It is open |
| `stranger` | No token of Agenity, or one that has ended or was made for something else |
| `no-keys` | The key that has signed the token is not proved yet; Agenity brings the keys and asks once more |
| `not-443`, `no-name`, `inside` | The port, an address in numbers, or a name that leads to an address that is not public or is one of the installation itself |
| `unknown`, `silent` | Nobody knows the name, or the host does not answer in time |
| `full` | Too many connections at once |
| `no-connect`, `broken` | It asks for something else than a connection, or the connection cannot be taken over |

**9. What is told when nothing answers.** "Try it" names the host and the reason. A host to which there is no connection is given up after ten seconds. One that is there and slow, such as
a model that is loaded first, has a minute for a call and 90 seconds for the whole try. The head of the answer goes at once and a space every ten seconds, so that a gate which gives up a
silent call after half a minute keeps it open. When the way out itself does not answer, the page says that and not something about the service. Agenity does not call directly then: the installation has said that there is one way.

**10. What lies in the network here is called directly, as ever.** That is a name that the way out refuses as `inside`, such as the Git server of a company, and a host under one of the domains
that the installation names as its own (`AGENITY_WAY_OUT_NOT`), whose gate is in the cluster. Agenity reaches these only where its own network lets it.

**11. It is off until an installation turns it on.** Without `AGENITY_WAY_OUT` every call goes directly, as before, on a computer at home and in a cluster. Directly means also over a proxy
that stands in the environment of Agenity, but never for an agent of others: its address is looked at before it is dialled, and behind a proxy that would be the address of the proxy.

| Variable of Agenity | What it says |
|---|---|
| `AGENITY_WAY_OUT` | The address of the way out, `host:port` |
| `AGENITY_WAY_OUT_TOKEN_FILE` | Where its token lies. By itself `/var/run/agenity/way-out/token` |
| `AGENITY_WAY_OUT_KEYS` | Where it gets the public keys of the cluster: `/keys` of the program that starts Pods |
| `AGENITY_WAY_OUT_NOT` | Domains that are called directly, with commas between them. The way out gets the same ones with `--not`, and refuses them |
| `AGENITY_AGENTS_BESIDE` | `1`: agents may run beside Agenity. With it the way out is not used, unless `AGENITY_AGENTS_APART=1` is there too, which wins |

## Where it lies

`internal/wayout`: `door.go` is the way out, `way.go` and `for.go` how Agenity takes it, `calls.go` the words when nobody answers. `connectors/kubernetes/pods/proved.go` has the proof of the keys, `cmd/wayout.go` the command.
Point 16 of `scripts/real-cluster.sh` shows it in a real cluster with a closed network, and how the Pod is set up. There is no table, no page and no setting for a person.

## What was not chosen

- **Opening the network of the workspace by itself when somebody says yes.** Agenity would need the right to write rules of the network, and a rule for the Pod holds for everything in it.
- **A list of hosts in the way out.** It would be a second list beside the yes of a person, and would have to be told of each change. The way out keeps what never changes, and Agenity asks only for what was allowed.
- **Reading the calls.** It would need the keys of every service in one more place.
- **The keys of the cluster from its API, or from an object that somebody writes for it.** The first opens the network of the way out to the API, the second needs one more right.

## Consequences

- One more Pod, one Service and one account. It keeps nothing, and a new start ends the connections that are open.
- The token goes through the network of the cluster without encryption of its own, as the one for the program that starts Pods does. It counts ten minutes and at the way out alone.
- A connector whose service keeps its tokens or its files at other hosts names them in `reaches`. What it does not name is called directly, so it is not reached where the network is closed.
- Not covered: git that an agent runs itself, phones and the Agenities of others, and a cluster whose DNS makes addresses of version 6 out of those of version 4. Calls of one
  connector to the same host can share a connection, and then there is one line for them.
- The programs of agents that talk with the maker of their model themselves go through Agenity, and from there over this way: [0092](0092-an-agent-reaches-the-maker-of-its-model.md). They never get the way itself.
- Where somebody has set a proxy of their own for git in the environment of Agenity, the way out takes its place for the hosts of connectors.
