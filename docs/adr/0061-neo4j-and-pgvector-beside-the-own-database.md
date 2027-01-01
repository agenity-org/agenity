# 0061: Neo4j for the relations and pgvector for the meaning, beside the own database

- Status: accepted, 31 December 2026. It amends point 3 of [0036](0036-what-a-project-knows.md)
- Patterns: ports and adapters, one small port for the meaning, and one that is only filled; read models that can be thrown away (CQRS); transactional outbox,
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

**1. The own database answers, and one port is open for the meaning.** Relations over several steps are followed by Agenity itself. `MeaningHome` gives
the nearest passages to a row of numbers. Beside the own database two stores can stand, and only one of them is asked.

| Question | Always | Can be added |
|---|---|---|
| What does this lead to, over up to six steps? | a search in breadth over the relations, in memory | nothing. A Neo4j 5.23 or later that somebody has gets a copy, for their own tools |
| What means the same in other words? | not asked: the words find it or nothing does | PostgreSQL with pgvector 0.7 or later |

The daemon keeps its own data in SQLite as before. The PostgreSQL here is another database, beside it.

The own search reads all relations of a project once, as numbers, and follows them in memory. The index counts each change of a project (step 052), and
who asks after one reads them again. The rights of whoever asks are looked at for each relation, as before. Until 31 December it asked the database
for the relations of each step, and was fourteen to seventy times slower at ten thousand documents (see below).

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

**4. A Neo4j is filled and not asked.** Agenity's answers do not hang on it: not on whether it is there, nor on what somebody has changed in it. So no page
waits for it, and none says who has followed the ways. The Library says whether it is connected, being filled or silent.

A pgvector is asked, and one that is behind is not. Before each question the own database says whether the store lacks a change of this project. When it
does, or does not answer, or takes longer than five seconds, only the words are compared. Of a change that is on its way for two seconds nothing is said;
when the store is silent, one sentence says so. After a failure it is not asked again before it has answered the filler. In the words of CAP: when the store
is cut off, the question is still answered (A); while everything is well, an answer waits for no store, but only one that has everything is used (PACELC:
PA/EC). What comes back are numbers, and each is looked up in the own tables.

**5. Rights come before the question.** The sets of readers of whoever asks (0036), and the documents elsewhere that their source allows them now
(0050), are a part of the question, also of the one to a store. **A Neo4j cannot do that**: whoever has its password sees the names
of all documents of all projects there, and how they hang together. Who connects one decides that. A way is followed only over what they may see, so a hidden document does not show by a gap, a number
or an order either. Sentences, titles and pages are read from the own tables, through the same door as everything else. What is a person's own (0042)
stays in memory in a place of its own and is given to no store: a project's documents and a person's never meet in one.

**6. What a way is.** The relations of 0036 in both directions, without those that join everything with everything (a term that two contracts explain,
a commit that changed twenty files). A document and its name are one thing, and going from one to the other is no step. A question names what is
looked for and through what the way goes: a kind (rule, decision, ticket), a sort of name (company, law, number) or one thing. The nearest come first.
An answer has at most 200 ways, and says when there are more. **It says that these texts name each other, and not that the rule holds there.** That
stands in the tool of the agents and under the ways on the page, because it is the mistake that everybody makes with a graph.

**7. What the meaning may do.** The numbers come from a model behind an address (`AGENITY_MEANING_URL`, its name there and a file with the token,
which is read for each request): `POST …/embeddings` in the form of OpenAI, as the model gateway of OpenOva has it. An installation there brings no
model of its own. Where nobody names an address, Agenity runs a small one itself: blink-multilingual-64M (MIT, 75 MB, 256 numbers for each passage),
on the processor. When another model answers behind the same name, everything is read again, because the numbers of two cannot be compared. When none
answers, only the words are compared, and the page says so. A passage
that is near lifts a hit that the words have found. One that only the meaning has found stands in a list of its own, "In other words", and is not
called the answer: its nearness does not say whether it answers (see below). "I find nothing about this" goes by the words as before.

**8. pgvector is asked without an index of nearness.** Each question compares the passages that the reader may see, all of them. An index such as HNSW
is approximate: whether a passage is found depends on others, also on hidden ones. The numbers below say that it is not needed until about a million
passages; from there a part of the table for each set of readers comes first, and then an index in it.

**9. Installed or connected.** In Kubernetes OpenOva's chart of Agenity installs the PostgreSQL with one value (`knowledge.pgvector.enabled`), as a
database of CloudNativePG with one instance, or connects one by its address and a password by reference. It installs no Neo4j: what was measured does
not carry one. It connects one that somebody has. Agenity's own chart connects. Everywhere else the settings do: `AGENITY_NEO4J_URL`,
`AGENITY_PGVECTOR_URL` and the files with their passwords, read anew for each connection. An address with a password in it is refused. Both are off
when nobody names them. The Library says for each: connected, being filled, silent, or not connected and what one can do.

**10. Licences.** Agenity ships no Neo4j. It speaks with one over the network by its public protocol, with a driver under Apache-2.0. pgvector and
PostgreSQL have licences of the PostgreSQL kind.

## Measured

Made-up contracts, suppliers, inspections, protocols and rules, where it is known what leads where. A build machine on which others worked too, Neo4j
5.26.35 Community, PostgreSQL 16.16 as it comes but with `fsync` off, SQLite. Each question went to all of them in turn. The times are the middle one /
the one that 95 of 100 questions stay under, for the whole question with its rights and sentences. All found the same right answers, none wrong, and
none missed that had a place.

| Documents | Question | Steps | Right | Own database, before | Own database, now | PostgreSQL, one statement | Neo4j |
|---|---|---|---|---|---|---|---|
| 1,000 | From a contract through its suppliers to the rules, 100 times | 4 | 2,253 | 203 / 336 ms | 14 / 30 ms | 31 / 55 ms | 194 / 279 ms |
| | From a rule through suppliers to contracts and other texts, 20 times | 4 | 1,134 | 219 / 302 ms | 48 / 75 ms | 65 / 93 ms | 81 / 125 ms |
| | From a contract through its suppliers to the laws, 50 times | 5 | 1,110 | 192 / 260 ms | 14 / 27 ms | 34 / 47 ms | 323 / 371 ms |
| | The same | 6 | 1,110 | 291 / 435 ms | 68 / 116 ms | 98 / 157 ms | not asked |
| 10,000 | From a contract through its suppliers to the rules, 200 times | 4 | 5,417 | 1.8 / 2.1 s | 33 / 79 ms | 114 / 170 ms | 1.4 / 1.6 s |
| | From a rule through suppliers to contracts and other texts, 100 times | 4 | 3,422 | 1.1 / 1.4 s | 75 / 100 ms | 86 / 108 ms | 119 / 159 ms |
| | From a contract through its suppliers to the laws, 50 times | 5 | 1,122 | 1.8 / 2.1 s | 26 / 57 ms | 112 / 153 ms | 2.0 / 2.3 s |
| | The same | 6 | 1,122 | 2.2 / 2.5 s | 98 / 148 ms | 222 / 488 ms | not asked: none within 5 s |

"Before" was measured in a run of its own, with 20 questions each at 1,000 documents. In that one, for the first question at 10,000, Neo4j took 1.2 /
1.5 s, and PostgreSQL 85 / 132 ms when it was asked for the full depth at once and not for one step more each time. The first question after a change
of the index took 0.2 s with 10,000 documents, because their 19,524 relations are read again. An earlier table in this record compared Neo4j with
"PostgreSQL". That was SQLite, asked step by step.

**Neo4j asked as somebody who knows it would.** The query above is ours, and the plan (`PROFILE`) shows why it takes more than a second: it looks for
a way to each of the 15,000 things in reach, over a pattern of seven parts, asks only then which of them is a rule, and does so again for each number
of steps. So it was measured once more, with 4 GB of heap and 2 GB of page cache, a graph laid for these questions (a document and its name are one
node, its kind is a label, a unique index where a way begins) and three ways to write the query: `SHORTEST 1`, a pruned search in breadth
(`VarLengthExpand(Pruning,BFS)`) with a shortest way to each end that is given, and one layer after the other. The best of the three stands here, and
all stores gave as many ways over the same distances. "Alone" is the time of the store without rights, names and sentences; the own search is in the
program itself there, and the others are asked over the network of one machine.

| Documents | Question | Steps | Own database | PostgreSQL | Neo4j, best | Neo4j, our query |
|---|---|---|---|---|---|---|
| 10,000 | From a contract through its suppliers to the rules, 100 times | 4 | 33 / 88 ms | 104 / 165 ms | 150 / 240 ms | 1.4 / 1.6 s |
| | From a rule through suppliers to contracts and other texts, 100 times | 4 | 51 / 64 ms | 60 / 82 ms | 70 / 95 ms | 79 / 113 ms |
| | From a contract through its suppliers to the laws, 100 times | 5 | 17 / 46 ms | 64 / 99 ms | 73 / 133 ms | 1.3 / 2.0 s |
| | The same | 6 | 164 / 225 ms | 338 / 404 ms | 532 / 648 ms | none within 5 s |
| | The same, alone, 50 times | 8 | 4.5 / 6.5 ms | 350 / 437 ms | 392 / 499 ms | none within 5 s |
| | Every rule that a contract reaches, alone, 50 times | 8 | 2.2 / 3.7 ms | 122 / 167 ms | 224 / 321 ms | none within 5 s |
| | How two given documents hang together, alone, 200 times | up to 8 | 0.8 / 3.3 ms | 6.7 / 29.5 ms | 2.1 / 9.5 ms | 4.9 s, most none |
| 100,000 | From a contract through its suppliers to the rules, 50 times | 4 | 162 / 280 ms | 552 / 726 ms | 0.78 / 1.16 s | not asked |
| | From a rule through suppliers to contracts and other texts, 50 times | 4 | 145 / 194 ms | 185 / 256 ms | 232 / 428 ms | not asked |
| | From a contract through its suppliers to the laws, 50 times | 5 | 102 / 191 ms | 613 / 833 ms | 628 / 911 ms | not asked |
| | The same | 6 | 304 / 401 ms | 2.1 / 3.1 s | 3.6 / 4.7 s | not asked |
| | The same, alone, 50 times | 8 | 42 / 76 ms | 3.9 / 6.9 s | 3.7 / 5.8 s | not asked |
| | Every rule that a contract reaches, 2,001 of them, alone, 50 times | 8 | 26 / 44 ms | 1.3 / 2.1 s | most none within 10 s | not asked |
| | How two given documents hang together, alone, 200 times | up to 8 | 5.6 / 11.5 ms | 13.3 / 105 ms | **2.9 / 8.7 ms** | not asked |

Neo4j is ahead of PostgreSQL where a graph database should be, with the shortest way between two given documents: not at 1,000 documents (1.1 and 1.2
ms), three times at 10,000. Nobody notices either. With 100,000 it is ahead of the own search too, by three thousandths of a second, because that one
looks from one end only. Of the three ways to write the query, `SHORTEST 1` was not asked at 100,000 documents; for every rule that a contract reaches
it was the best at 10,000 over six steps, and gave no answer within 10 s over eight. 100,000 documents were read in five and a half minutes. There may
be a better query than ours still; we found none.

From a rule so much hangs that every answer was full: it gives 200 ways and says that there are more. Of the contracts that belong there, 1,119 with
1,000 documents and 9,743 with 10,000 had no place. In 9 of 20 such answers with 1,000 documents, and in 3 of 100 with 10,000, some of the inspections
are others in Neo4j than in the others: when two ways to a supplier are equally short, each takes one of them. The new search and the one before it
gave the same ways to 7,200 made-up questions with rights of all sorts. Reading 10,000 documents takes 10 to 20 seconds, and until Neo4j had them and
its plans it took more than a minute.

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

*What we learned about Neo4j*, while Agenity still asked it. Asked in the plain way, four steps took five seconds with 1,000 documents: the planner made one search for each
possible end. Three things bring it to a fifth of a second or less: what the end has to be stands behind the pattern and not in it, `CYPHER
statefulShortestPlanningMode=all_if_possible`, and counting from the side of the name. Making the plan of a question takes longer than answering it:
0.2 to 3.5 seconds against 3 to 40 milliseconds, one for each number of steps, and Neo4j forgets its plans when it starts again. So the first people
after each start ran into the five seconds, with seven documents too, until everything that can be asked was asked once, about nothing: 20 to 30 seconds
after a start, and up to a minute on a machine that is busy. A plan also holds only for lists of about one size, so all lists went to it in one map.

*What the look every 15 seconds costs*, with the count of point 3: 15 ms with 100,000 passages in pgvector, and 39 ms with 100,000 relations in Neo4j (191 ms the first time).

## So, when is it worth it

- **Neo4j for its speed: no**, with no number of documents that was measured, also when it is asked as well as we can. The own
  database is quicker with whatever one document reaches: a whole question takes Neo4j 1.4 to 12 times as long. Only for how two given documents hang
  together is Neo4j ahead, 3 against 6 ms, and that from somewhere between 10,000 and 100,000 documents on.
- **When a house wants to ask its graph itself**, with Neo4j's own tools: that the own database cannot give. It is why one can still be connected, and is
  the only thing that it is for.
- pgvector is worth it as soon as people ask in other words than the documents have, or in several languages.

## Threats (STRIDE)

| | Threat | What stands against it |
|---|---|---|
| S, T | Somebody writes into the store and invents a way | The ways do not come from a store. Of a passage only the number does, and what is shown is read from the own tables |
| I | A hidden document shows by a gap or a number | Rights are a part of the question (5); no approximate index (8) |
| I | A store is read by itself, past Agenity | No public address; only Agenity's Pod gets to it, by a network rule; a password of its own from the platform's vault, as a file. An agent that runs beside the daemon in one container can read that file, as it can read the own database: agents in Pods of their own cannot |
| D | A question takes everything | Six steps and 200 ways at most, five seconds, limits for memory and processor on the store |
| I | The text of a document goes to the model behind the address | It goes only where whoever runs this Agenity has named an address; in OpenOva that is the platform's own gateway. The token goes to no other address, also not by a redirect. An error is noted with its code, never with the text |
| E | The daemon can do more in the store than it needs | In PostgreSQL its login owns one database. Community Edition knows no roles, so whoever has the password has all of that Neo4j: one for each Agenity |

## What was decided against

- **Only the graph, and the tables no more.** Then a laptop needs a Java program of a gigabyte, and a relation, its text and its rights could be
  apart.
- **Asking the store first and taking out afterwards what one may not see.** A gap or a short answer tells what was there (0036, 0050).
- **Neo4j installed with Agenity.** It was built, with its password, its fence and a daily copy, and measured against the best that PostgreSQL can do.
  It was slower with these questions.
- **A connected Neo4j that answers first**, and the own database when it cannot. It was built and taken out: it was slower with all that was measured but
  one question, by milliseconds and only with 100,000 documents, and every answer hung on a second program, its plans and its state.
- **Better queries for a connected Neo4j.** They need another graph there, and the own search would be quicker still.
- **Recursive SQL in PostgreSQL.** It is quicker than Neo4j with all but the way between two documents. But the daemon keeps its data in SQLite, so this would be a second store too, and the
  search in memory is quicker still. **A table of all pairs that reach each other** was not built: within four steps nearly everything reaches
  everything, and each reader may see something else of it.
- **Apache AGE.** An image of PostgreSQL of our own, for the same questions.
- **Neo4j's own index for vectors.** It is approximate, and both questions would hang on one store.
- **Sentences and titles in Neo4j**, so that it is nicer to look at with its own tools. It would be a second copy of the documents with rights that
  Neo4j cannot hold.

## The way back

Take the address away or set `enabled: false`: from the next start only the words are compared, and changes are no longer noted.
Nothing has to be moved, because nothing lies only there. The disk of an installed PostgreSQL stays until somebody deletes it.

## Not tried yet

A real cluster, and a Neo4j or PostgreSQL of somebody else over the internet. The numbers are from made-up documents. The model behind OpenOva's
gateway was not asked: a stand-in that speaks its protocol was. How far a near passage lifts a hit was chosen with the small model of our own, so it
has to be measured again with that one.
