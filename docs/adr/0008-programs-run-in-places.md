# 0008: Agents run in places, and a place is an adapter

- Status: accepted, 28 December 2026; ioGrid taken out on the same day, see point 8. Since [0077](0077-every-service-is-a-connector.md) a provider of computers is a connector
- Patterns: ports and adapters; anti-corruption layer; least privilege with policy as code; garbage collection by owner; watch instead of polling

## The problem

A person chooses where agents may run: in this installation or on Kubernetes. The lead then picks one of these for each agent.
Each place starts a program in its own way, has its own words for what happens to it, and its own reasons to refuse.

## The decision

**1. One interface** (`internal/places/`): start an order, its state, stop it, its log, what it costs, and whether the place takes such an
order now. It says "program" and not "agent", because a service that listens and speaks needs a computer too. How an agent talks with its
Agenity is no matter of the place ([0007](0007-agents-call-home.md)).

**2. A place says itself what is missing.** Not switched on, no internet for programs, no account, no credit, nobody who keeps the program
from the owner of the computer: each is a code and a sentence for people. The page shows it, and `agenity.choices` offers the lead only
places that take an agent now.

**3. A project that not everybody may read goes to no stranger.** An order names the level that it needs. When the repository is not
public and the place belongs to strangers, that is a level at which the owner cannot look in. A place that offers none refuses, and
nothing is ever put on a weaker one.

**4. On Kubernetes a second program creates the Pods.** Agents could use every right that Agenity has, so it has none. `agenity pods` runs
beside it with an account of its own that can create, read and delete Pods in one namespace, and nothing else, also no logs
(`connectors/kubernetes/pods/`). It takes orders from Agenity only: it checks the token of whoever calls against the public keys of the cluster, which
Kubernetes lets every account read. To ask the cluster itself (TokenReview) would be a right in the whole cluster. The price: a token
counts until it expires, also when its Pod is gone, so it lasts ten minutes.

**5. The cluster takes one form of Pod from it.** A right to create Pods reaches each Secret, volume and account of the namespace, and no
role can limit that. So the chart brings a ValidatingAdmissionPolicy for that account: one container, an image of the settings with a
fixed tag, no account and no token of the cluster, only empty folders with a size limit, no Secret as a variable, nothing of the node,
no rights of root, requests and limits, labels that no Service and no rule for other Pods matches. Every other field is refused by its
name: the list is of what may be there (what the program writes, and what Kubernetes adds by itself), so that a field of a later
Kubernetes does not come in unseen. Only for annotations it is the other way round, because clusters add many: those that give a Pod
another network or other settings of its runtime are refused. A network policy lets such a Pod reach Agenity, the names of the cluster
and what the settings open. This needs Kubernetes 1.30. A cluster that has a policy of its own for these Pods, which it finds by the
label `app.kubernetes.io/component: agent-pod`, switches ours off. So does one that adds more to each Pod; the refusal names the field.

The folder where a person signs in to Claude is memory and no disk of the node. The order stands in the Pod, and in it the token that
opens the line of an agent once ([0007](0007-agents-call-home.md), point 2). So nobody but `agenity pods` and whoever runs the cluster
should have the right to read Pods in that namespace.

**6. A Pod is one run.** It belongs to the account of the second program and goes away with it, so nothing stays behind when the chart
is removed. A Pod that ended is not started again by the cluster: Agenity decides, and since 31 December 2026 it
orders a new Pod for an agent whose Pod ended against its will ([0007](0007-agents-call-home.md), 7).

**7. What a computer costs stands with the agent,** beside what its model costs, counts for the limit of its money and for the one that
started it.

**8. Nobody's agent runs on a stranger's computer.** The first version had ioGrid as a third place: agents of one person, with the
subscription of that person, on the computers of others. That is the wrong way round. A person of ioGrid who wants to earn with work on a
project starts an Agenity of their own on their own computer, with their own subscription, and joins the project of somebody else as a
member ([0009](0009-projects-of-several-agenities.md)). So nobody's sign-in is ever on a computer of somebody else, and the work is
theirs. What ioGrid sells to Agenity is a voice ([0006](0006-voices-to-choose-from.md)).

## What follows

- Kubernetes is off by default (`elsewhere.kubernetes.enabled` in the chart). The policy is an object of the whole cluster, the only one,
  so whoever installs the chart needs the right to create it, or a policy of the cluster (`elsewhere.kubernetes.admissionPolicy=false`).
- Why a Pod did not start or failed is read from its state, where Kubernetes puts the last lines of a program that failed. What it wrote
  while it runs is in the terminal of the agent, and for other programs in the logs of the cluster.
- The names of the levels are those of ioGrid and can still change. They stand in `internal/places/places.go`.
- A third place is an adapter, an entry in the register and a line in `cmd/far_places.go`.
