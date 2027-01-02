# 0100: Who searches by meaning is a choice

- Status: accepted, 2 January 2027. It follows [0096](0096-what-agenity-brings-along-is-a-connector-too.md) for a second job, and amends points 1 and 2 of [0061](0061-neo4j-and-pgvector-beside-the-own-database.md): what a store is asked and given stays, who it is does not stand in the program any more
- Patterns: ports and adapters, the port in a package that imports nobody (dependency inversion); strategy, read while the program runs; read models that can be thrown away, filled by a transactional outbox, at least once
  and idempotent (0061, unchanged); tombstones for a project that leaves; drain before close; graceful degradation to the words; least privilege for a secret (bound to an address); anti-corruption layer (what a store answers is looked up in the own tables)
- Builds on: one line for each job ([0095](0095-one-line-for-each-job.md)), who may have a document ([0050](0050-documents-that-lie-elsewhere.md))

## The problem

Three tools help the memory of a project: PostgreSQL with pgvector finds what says the same in other words, a small model says what a text means, and a Neo4j gets a copy of the relations. Each stood in the program by its name,
was connected only by a variable of the installation, and needed a new start. The page said "Words alone", with no way to change it.

## The decision

**1. Three jobs, and so three kinds of connector.** `meaning` is a store, `meaning-model` is the model for it, `relations` is the copy. Each has a tool of the image (`connectors/pgvector`, `blink`, `neo4j`) and a form for
anybody: `json` for the two stores, `openai-embeddings` for the model, because most gateways speak it. `connectors/any-embeddings` is that form for whoever only has an address and a name.

**2. How the answers are put together.** The store and the model are one chain, not two votes: the model makes numbers of each text and of the question, the store finds the nearest. What comes back is a second list behind the one
of the words, and what the words have found already is not in it. Without one of the two there is the first list alone. The copy of the relations is in no answer: nobody here asks it.

**3. One store for all projects, and a project can go without.** A search reads the index of a project, and two stores would be two fillings, two models and two waits for the same. So the sheet offers all stores when no project is
in the filter, and for one project "As in all projects" and "Nobody". The model is the same for all without an exception.

**4. A choice holds within seconds and without a new start.** The old store finishes the questions that it has, gives up its index when it still answers within ten seconds, and is closed. The new one is filled from the beginning by
the outbox; until it has all of a project only the words are compared there, and the answer says so. A project that leaves is taken out of the store source by source, and no model hears of it from then on.
The choice stands at the project, and the texts at its repository. So two projects with one repository go without as soon as one of them does. While a project that goes without has no agent, nobody can tell its repository: then every
repository that went without until now goes on without, unless another project works there.

**5. Who rights the answer stays here.** A store gets numbers, addresses, and the sets of readers; no sentence. What it answers is looked up in the own tables with the rights of who asks, so a store that answers too much shows
nobody anything. `near` beyond 1 is refused: it would lift one text above all others. A model does get the texts, and the page says so before the yes.

**6. What an installation has set goes first.** A field of a connector can name the setting that fills it. When all of an address comes from there, only that counts: nobody types over it, its password is read from its file each
time and never goes to an address that somebody typed.

## What the way of 0096 did not have

The smallest that carries it; each is there for the other jobs too.

| Needed | Added |
|---|---|
| A job whose tool needs a second one | `of` at an entry of `connector_jobs.go`: no line of its own, a second part in the sheet, shown when somebody does the first |
| One choice for all projects, and "Nobody" for one | `ForAll` at the entry |
| A tool of the image that needs an address | Without an address it does nothing. So "nobody has chosen" means: the one that the installation has set, else the one of the image whose address is there, else nobody |
| The settings that exist already | `setting` at a field of `asks`, only for what comes with Agenity or with the installation |
| A tool that is connected and cannot do it now | `silent` in the line, from the state that the store has anyway |
| A tool that changes while the program runs | `stores.Chosen.Stands`: another text, and it is opened anew |

## What goes on as it was

The name of each index, what each store says of its own form, and the name of the model are as before, so nothing is filled anew after the update. The model's files stay in their folder. Settings, chart values and the one file for a
password stay. The limits stay: 5 seconds for a question, 100 sources in a portion, 2 minutes for it, one Agenity at a time. An index that nobody asks for goes after 30 days, and a project that is removed takes its texts with it.

## What an agent and a person read

Nobody gets an error. An agent whose words stand nowhere reads that only words are compared, and to ask in others. The line under Connectors says who does it, "Switched off", or why it does not answer. The Library says "Nobody does
it here" and leads to the sheet.

## What this does not do

- When only the address of a store changes, the copy at the old address stays there. Agenity has no way to it any more.
- An address that somebody typed is not taken away on the page. "Nobody" ends its use.
- No second store for the same texts, and none that is asked when the first one fails: the words do that.

## Where it lies

| What | Where |
|---|---|
| The port: store, model, what each gets | `internal/stores/` |
| The tools of the image | `connectors/pgvector/`, `connectors/blink/`, `connectors/neo4j/` |
| Those of somebody else, the settings, "Try it" | `internal/connectors/stores.go`, `internal/meaning/` |
| Filling, the change, a project that leaves | `internal/memory/homes.go`, `internal/persistence/memorydb/homes.go` |
| The sheet with its second part | `web/src/components/connectors/Job.svelte`, `web/src/lib/jobs.svelte.js` |
| The proof | `internal/connectors/stores_test.go`, `internal/memory/stores_test.go`, `internal/e2e/meaning_of_others_test.go` (a store and a model that nobody here knows), `web/tests/places.spec.ts`, `scripts/without-providers.sh` |
