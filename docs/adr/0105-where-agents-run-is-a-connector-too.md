# 0105: Where agents run is a connector too

- Status: accepted, 2 January 2027
- Patterns: ports and adapters (`places.Engine` and `places.Cluster` own the questions, each tool answers them); dependency inversion at that seam; a registry that is filled at the start; fail closed (what was chosen
  and cannot is followed by nothing); one owner for each container (the engine that made it removes it)
- Builds on: what Agenity brings along is a connector ([0096](0096-what-agenity-brings-along-is-a-connector-too.md)), programs run in places ([0008](0008-programs-run-in-places.md)), only Agenity runs in its container
  ([0094](0094-only-agenity-runs-in-its-container.md))

## The problem

Podman, Docker and the cluster of an installation were in the program by name: which one starts an agent, how it is entered and stopped, how its container gets no network, what a person does when it is not there. A place of
somebody else was a folder with a file, and these three were not. Nobody could choose between podman and Docker, and nobody could bring a fourth.

## The decision

**1. What starts containers on this computer answers questions** (`places.Engine`): can you start one of this image now, and what helps if not; how is each call of you begun; which user gets the files; where do your containers run,
and which limits can you set there; can you give a check a container without a network. What is the same for all of them is asked once, in `internal/runtime/container.go` (`Containers`): the folders, the name of the container, the
limits of an agent, how it is entered, listed and stopped.

**2. The cluster in which Agenity runs is a connector as well** (`places.Cluster`): the small program that creates Pods and its command, the words for what the chart sets, and how a token of the cluster is proved. Its entry
among the places has the ID that it always had, so what an agent or a choice was kept with still stands.

**3. Whether Agenity itself runs in a cluster depends on no connector** (`places.InCluster`). Without the connector no agent starts there. If the question went away with it, Agenity would take the cluster for a computer, and look
there for the sign-in of a person.

**4. Who starts the agents on this computer is a choice,** kept where 0096 keeps such choices (`internal/rules`, area `job`, key `place`), for all of Agenity and for no single project. Nobody has to choose: then it is the first that
can, as before. It is no job in the sense of `connectors.OneDoes`, because places stand side by side: this computer, a cluster, the computers of others. So it has an answer of its own, `GET /api/v1/connectors/jobs/place`, that
asks each of them, and "nobody" is the tick at the place "This installation" that was there before.

**5. It holds from the next start of Agenity on.** An engine finds only its own containers. To take another one while agents run would leave each of them without somebody who enters or stops it. The page says when another one
comes next. At the start Agenity removes what the one before has left (`removesOfBefore`), so no agent is there twice; the folders of the agents are on the computer, and go on. No call of an engine waits
without an end: one that hangs is given up and asked again at the next start, so it keeps nobody from leaving it. Where nothing says yet who started agents here, each engine of this computer is asked.

**6. What was chosen and cannot is followed by nothing.** No other engine takes its place, and no agent starts. The same holds for a connector that is switched off, and for one that this image does not have any
more. The sentence at the place says what helps. Whether anything may run beside Agenity is decided in `internal/apart` alone, and this record does not touch it: an installation that has allowed it with
`AGENITY_AGENTS_BESIDE=1` has allowed it for every case in which this computer gives no container, this one too.

## What keeps its name outside the folders, and why

- The chart, the images, the scripts that build and try them, and the one-line start of a computer: they are for one of them, and not a part of the program.
- `form: kubernetes` in a connector of a person, and the ID `kubernetes` of a place: both are stored, and the file of somebody must not become wrong.
- The word Pod, where it is the thing that the cluster makes. Whoever offers a cluster offers Pods.
- Where the work of a project goes when it is released (`internal/steps`): that is the person's own target and no place for agents.

`internal/connectors/testdata/names-kept.txt` has each with its reason, and `TestNoProviderHasANameInTheProgram` is red for every other one.

## What this does not do

- No second cluster connector beside the one of the image: one installation runs in one cluster. A cluster somewhere else comes with `form: kubernetes` or calls home ([0045](0045-a-cluster-of-your-own-calls-its-agenity.md)).
- No engine from the folder of a person: it would run as Agenity does, on the same computer. Theirs is `form: places`, over an address.
- The box of a check on this computer is not part of the choice. It comes from the first engine that can close a network and is switched on, whoever starts the agents.

## Where it lies

| What | Where |
|---|---|
| The questions | `internal/places/engine.go`, `cluster.go`, `job.go` |
| The three | `connectors/podman/`, `connectors/docker/`, `connectors/kubernetes/` |
| The choice | `internal/runtime/starts_here.go`, `internal/runtimehttp/connector_does.go`, `web/src/components/connectors/Job.svelte` |
| The proof | `internal/runtime/anyengine/` (two made-up engines), `internal/connectors/names_test.go`, `scripts/without-providers.sh`, `web/tests/places.spec.ts` |
