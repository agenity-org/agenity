# 0061: Neo4j for the relations and pgvector for the meaning, beside the own database

- Status: accepted, 31 December 2026. It amends point 3 of [0036](0036-what-a-project-knows.md)
- Patterns: ports and adapters, one small port for each of the two questions; read models that can be thrown away (CQRS); transactional outbox,
  delivery at least once, taking is idempotent; circuit breaker with a home that is always there (graceful degradation); PA/EC for the stores, CP for
  rights; non-interference; reference monitor (0050); anti-corruption layer (Cypher and SQL of a store end in its adapter)
- Builds on: [0036](0036-what-a-project-knows.md) (sources, passages, relations), [0044](0044-documents-and-their-clauses.md) (clauses),
  [0050](0050-documents-that-lie-elsewhere.md) (who may open what), [0042](0042-what-agenity-knows-about-you.md) (what is a person's own)

## The problem

0036 said "no graph database and no other store", and measured before it did. Two things have changed since. The Library reads contracts, scans and
folders with thousands of documents now, and what people want to know of them goes over several of them: which rules touch this contract, through
which suppliers. No text says that, and the page showed one step at a time. And the search goes by words: "who repairs the roof" does not find "the
landlord keeps the building weathertight", nor a contract in another language.

Houses with that many documents often have a graph database, or want one that their own people can ask. A laptop has none, and must not need one.

## The decision

**1. Two ports, and the own database behind both.** `Ways` follows relations over several steps, `MeaningHome` gives the nearest passages to a row of
numbers. Each has two homes: Agenity's own database is always there, and one store can stand beside it.

| Question | Always | Can be added |
|---|---|---|
| What does this lead to, over up to six steps? | a search in breadth over the table of relations | Neo4j 5.23 or later, for up to five of them |
| What means the same in other words? | not asked: the words find it or nothing does | PostgreSQL with pgvector 0.7 or later |

The daemon keeps its own data in SQLite as before. The PostgreSQL here is another database, beside it.

**2. The truth does not move.** The three tables of 0036 stay as they are, and a relation, its text and its rights are still written in one
transaction. A store holds a copy that can be deleted. It gets as little as it needs: Neo4j the addresses, kinds and numbers of relations, so the
names of files, companies and laws are in it and no sentence is; pgvector the numbers of a passage. *Such numbers are not harmless:* somebody who has
them and the model can guess what a passage was about. Both stores are as private as the documents.

**3. An outbox keeps them in step.** Each change of the index notes the source in a table (step 045) in the same transaction. A filler takes a hundred
at a time, reads what each source is *now*, and gives it to the store in one transaction together with the number of the change. So a change arrives
at least once and in any number of repetitions with the same result, a document that is taken away is gone everywhere, and a store that was away for a
week catches up by itself. A store that is new, that somebody has played back, or that was filled in another way than today's is recognised by that
number and by the name of its index, and is filled again from the start under a new name.

*A store that has lost something* is recognised by how much it has. Beside the number of the change it notes how many passages or relations it was given, and every 15 seconds, when the filler looks whether it is there, both are
compared with what is in it. One that has another number is filled anew. A row that somebody has changed by hand, with none more and none less, is not noticed that way; then the rule of point 4 holds, that each number
that comes back is looked up in the own tables. A number of a passage that is used again replaces what stood under it, in whatever order the changes come.

**4. One that is behind is not asked.** Before each question the own database says whether the store lacks a change of this project. When it does, or
does not answer, or takes longer than five seconds, the own database answers. Of a change that is on its way for two seconds nothing is said, because
the answer is the same; when the store is silent, one sentence says so: "Neo4j does not answer. Agenity's own database is used instead." Under the
ways stands each time who has followed them. After a failure it is not asked again before it has answered the filler. And one that has just started is
not asked before it has its plans (see what we learned below); until then the page says that it is getting ready. Six steps it is never asked for,
because the own database is better at that. In the words of CAP: when the store is cut off, the question is still answered (A); while everything is
well, an answer waits for no store, but only one that has everything is used (PACELC: PA/EC). What comes back are numbers of relations, and each is
looked up in the own tables. When one is not there or does not fit to the next, the own database answers.

**5. Rights come before the question.** The sets of readers of whoever asks (0036), and the documents elsewhere that their source allows them now
(0050), are a part of the question to the store. A way is followed only over what they may see, so a hidden document does not show by a gap, a number
or an order either. Sentences, titles and pages are read from the own tables, through the same door as everything else. What is a person's own (0042)
stays in memory in a place of its own and is given to no store: a project's documents and a person's never meet in one.

**6. What a way is.** The relations of 0036 in both directions, without those that join everything with everything (a term that two contracts explain,
a commit that changed twenty files). A document and its name are one thing, and going from one to the other is no step. A question names what is
looked for and through what the way goes: a kind (rule, decision, ticket), a sort of name (company, law, number) or one thing. The nearest come first.
An answer has at most 200 ways, and says when there are more. **It says that these texts name each other, and not that the rule holds there.** That
stands in the tool of the agents and under the ways on the page, because it is the mistake that everybody makes with a graph.

**7. What the meaning may do.** The model is blink-multilingual-64M (MIT, 75 MB, 256 numbers for each passage), run here, on the processor. A passage
that is near lifts a hit that the words have found. One that only the meaning has found stands in a list of its own, "In other words", and is not
called the answer: its nearness does not say whether it answers (see below). "I find nothing about this" goes by the words as before.

**8. pgvector is asked without an index of nearness.** Each question compares the passages that the reader may see, all of them. An index such as HNSW
is approximate: whether a passage is found depends on others, also on hidden ones. The numbers below say that it is not needed until about a million
passages; from there a part of the table for each set of readers comes first, and then an index in it.

**9. Installed or connected.** In Kubernetes OpenOva's chart of Agenity installs each of them with one value (`knowledge.neo4j.enabled`,
`knowledge.pgvector.enabled`), or connects one by its address and a password by reference. Agenity's own chart connects. Everywhere else the settings
do: `AGENITY_NEO4J_URL`, `AGENITY_PGVECTOR_URL` and the files with their passwords, read anew for each connection. An address with a password in it is
refused. Both are off when nobody names them. The Library says for each: connected, being filled, silent, or not connected and what one can do.

- *PostgreSQL* comes from CloudNativePG, as the platform does it, with one instance.
- *Neo4j Community* comes unchanged as its maker ships it, pinned by its digest. Agenity lays its own program into the Pod, and `agenity neo4j` starts
  it, reads its password from the file, and copies it once a day. This edition can only be copied while it stands still, so it is away for a moment,
  and the own database answers. A copy is played back by naming it. Because a store that was played back is filled anew (3), a copy saves time only
  when nothing has changed since; what it is good for is a data file that broke.

**10. Licences.** Neo4j Community is under GPL-3.0. Agenity speaks with it over the network by its public protocol, links nothing of it (the driver is
Apache-2.0) and ships it as a program of its own, unmodified, with its name, its licence and where its source lies. That Agenity itself keeps its
licence with that is our reading, not a lawyer's. pgvector and PostgreSQL have licences of the PostgreSQL kind.

## Measured

Made-up contracts, suppliers, inspections, protocols and rules, where it is known what leads where. Neo4j 5.26.35 Community and SQLite on the same
machine, a build machine on which others worked too. The times are the middle one / the one that 95 of 100 questions stay under. Right is what follows
from how the documents were made up; nothing of that was wrong or missed, and what was found of it was the same in both.

| Documents | Question | Steps | Right | Own database | Neo4j |
|---|---|---|---|---|---|
| 1,000 | From a contract through its suppliers to the rules, 100 times | 4 | 2,253 | 121 / 151 ms | 141 / 188 ms |
| | From a rule through suppliers to contracts and other texts, 20 times | 4 | 1,134 | 117 / 138 ms | 70 / 88 ms |
| | From a contract through its suppliers to the laws, 50 times | 5 | 1,110 | 182 / 205 ms | 240 / 428 ms |
| | The same | 6 | 1,110 | 155 / 168 ms | 2.4 / 2.7 s |
| 10,000 | From a contract through its suppliers to the rules, 200 times | 4 | 5,417 | 1.5 / 2.8 s | 0.79 / 0.87 s |
| | From a rule through suppliers to contracts and other texts, 100 times | 4 | 3,422 | 0.75 / 1.05 s | 85 / 128 ms |
| | From a contract through its suppliers to the laws, 50 times | 5 | 1,122 | 1.8 / 2.2 s | 1.6 / 2.3 s |
| | The same | 6 | 1,122 | 2.0 / 2.4 s | none within 5 s |

From a rule so much hangs that every answer was full: it gives 200 ways and says that there are more. Of the contracts that belong there, 1,119 with
1,000 documents and 9,743 with 10,000 had no place. In 9 of 20 such answers with 1,000 documents, and in 3 of 100 with 10,000, some of the inspections
are others in Neo4j than in the own database: when two ways to a supplier are equally short, each takes one of them. Six steps were measured before we
stopped asking Neo4j for them. Reading 10,000 documents takes 10 to 19 seconds, and filling Neo4j with them five more, without its plans.

pgvector 0.7.4, every passage compared:

| Documents, passages | Filled in | Whoever may see all | Whoever may see one of five |
|---|---|---|---|
| 1,000, 18,000 | 1.1 s | 7 / 12 ms | 4 ms |
| 10,000, 180,000 | 13 s | 36 / 45 ms | 21 ms |
| 50,000, 900,000 | 64 s | 163 / 265 ms | 153 ms |

*What the meaning brings*, on two sets of questions with known answers: the right contract stands first for 45 of 50 instead of 44, the right decision
for 39 of 47 instead of 36, and two that were lost are found. Asked in another language than the text it finds 10 of 16 instead of 1. **Its limit:**
of 22 questions that no text answers, 14 to 17 get something under "In other words", because the nearness of a wrong passage and of a right one
overlap. How much a near one lifts was chosen on these same questions.

*What we learned about Neo4j.* Asked in the plain way, four steps took five seconds with 1,000 documents: the planner made one search for each
possible end. Three things bring it to a fifth of a second or less: what the end has to be stands behind the pattern and not in it, `CYPHER
statefulShortestPlanningMode=all_if_possible`, and counting from the side of the name. Making the plan of a question takes longer than answering it:
0.2 to 3.5 seconds against 3 to 40 milliseconds, one for each number of steps, and Neo4j forgets its plans when it starts again. So the first people
after each start ran into the five seconds, with seven documents too. Now the filler asks everything that can be asked once, about nothing, before the
store counts as connected: 20 to 30 seconds after a start of Neo4j, and up to a minute on a machine that is busy. A plan also holds only for lists of
about one size, so all lists go to it in one map.

*What the look every 15 seconds costs*, with the count of point 3: 15 ms with 100,000 passages in pgvector, and 39 ms with 100,000 relations in Neo4j (191 ms the first time).

## So, when is it worth it

- **On a laptop, and for some thousand documents: no.** The own database gives the same right answers in about the same time.
- **For ten thousand documents: yes for the usual questions**, over four steps: up to twice as quick from a contract to its rules, and about nine
  times from a rule to everything that hangs on it. With five steps from a contract there is little between them. More documents than that were not
  measured.
- **When a house wants to ask its graph itself**, with Neo4j's own tools: that the own database cannot give.
- pgvector is worth it as soon as people ask in other words than the documents have, or in several languages.

## Threats (STRIDE)

| | Threat | What stands against it |
|---|---|---|
| S, T | Somebody writes into the store and invents a way | A way is shown only when each step is in the own tables; the sentences come from there |
| I | A hidden document shows by a gap or a number | Rights are a part of the question (5); no approximate index (8) |
| I | A store is read by itself, past Agenity | No public address; only Agenity's Pod gets to it, by a network rule; a password of its own from the platform's vault, as a file. An agent that runs beside the daemon in one container can read that file, as it can read the own database: agents in Pods of their own cannot |
| D | A question takes everything | Six steps and 200 ways at most, five seconds, limits for memory and processor on the store |
| E | The daemon can do more in the store than it needs | In PostgreSQL its login owns one database. Community Edition knows no roles, so whoever has the password has all of that Neo4j: one for each Agenity |

## What was decided against

- **Only the graph, and the tables no more.** Then a laptop needs a Java program of a gigabyte, and a relation, its text and its rights could be
  apart.
- **Asking the store first and taking out afterwards what one may not see.** A gap or a short answer tells what was there (0036, 0050).
- **Apache AGE or recursive SQL in PostgreSQL.** The daemon keeps its data in SQLite, so this would be a second store too, and brings nobody the tools
  of a graph database.
- **Neo4j's own index for vectors.** It is approximate, and both questions would hang on one store.
- **Sentences and titles in Neo4j**, so that it is nicer to look at with its own tools. It would be a second copy of the documents with rights that
  Neo4j cannot hold.

## The way back

Take the address away or set `enabled: false`: from the next start the own database answers everything, as before, and changes are no longer noted.
Nothing has to be moved, because nothing lies only there. The disk of an installed store stays until somebody deletes it.

## Not tried yet

A real cluster, and a Neo4j or PostgreSQL of somebody else over the internet. The numbers are from made-up documents. In OpenOva's catalogue a graph
database is no item, and that stays so: this one is a part of Agenity's chart and serves nobody else.
