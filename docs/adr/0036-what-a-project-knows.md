# 0036: What a project knows, found with its source

- Status: accepted, 31 December 2026. It builds on [0032](0032-one-log-and-the-rules-of-counting.md), [0026](0026-agenity-holds-the-method.md) and
  [0010](0010-a-shift-hands-over-by-ticket-and-note.md)
- Patterns: the truth stays where it is made and the index is a read model that can be thrown away (CQRS); an inverted index per set of readers, so
  that what somebody may not see cannot shape what they see (non-interference); ranking by words (BM25 with two fields), joined with relations;
  a pure function for reading and one for ranking; one door for persons and agents; AP for the index (it can be behind, and says how far), CP for rights

## The problem

Why something was made the way it is stands in a decision, in a ticket, in the message of a commit. An agent that comes new does not know that it is there. It
guesses, or it asks the person, who has said it already. When the model changes, the next one asks again. And a person has no place where they can ask at all.

## The decision

**1. The truth stays where it is.** Texts and commits lie in the repository, tickets at the Git server. `internal/memory` reads them and keeps an index in
the database that is there. The index can be deleted, and is made again from the sources. What only a person can say (this is wrong, this is right) will be
kept apart from it, by the words that it is about, and never by the number of a row.

**2. One address for everything.** `kind:name@version#place`. Without a version it means the thing as it is now; relations point to that. With one it is that
text for ever, and opens also when it has changed since.

| Source | Address |
|---|---|
| A file, and lines in it | `file:docs/adr/0032-one-log.md@a7b7d26b#L24-L40` |
| A commit | `commit:a7b7d26b9c01` |
| A ticket, one of its comments | `ticket:57`, `ticket:57#comment-20261230T141502` (its time: a Git server gives the newest without a number) |
| A pull request | `change:752` |
| A web page in the repository, and paragraphs in it | `file:docs/kept/order.html@a7b7d26b#p_5-p_9` |
| A message in which an agent has shown something | `message:0190a5c2-…` (only its address is here, see 10) |
| Later: a page or a clause of a document | `document:c-2027-04@v1#page_12`, `document:c-2027-04@v1#art_6__para_2` |

**3. Three tables: sources, passages, relations.** They are the same in SQLite and PostgreSQL, and the same code asks both; only the index of the words is
each one's own (FTS5, GIN). No graph database and no other store: a relation, its text and its rights are written in one transaction. That was measured before
it was decided, with up to 53 million relations. *Since [0061](0061-neo4j-and-pgvector-beside-the-own-database.md) a Neo4j and a PostgreSQL with pgvector can stand
beside it and hold a copy; what is written here stays the truth, and stays enough.*

- A **relation** is a sentence that somebody wrote. It has a kind, the words, the place where they stand, and what it points to, by address. What it points to
  need not be there: then it is a gap, and closes by itself when the source arrives.
- Only what a text says becomes a relation here, found by rules: a link, a path, the number of a ticket, "builds on", "Superseded by". No model takes part.
  "Of 0015 it replaces that ..." does not make 0015 a replaced decision. Only a line that says so for the whole of it does.

**4. Rights stand on every row.** Each source has a set of readers: everybody who may read the project, or named persons. Its passages and relations have the
same. The set is a part of the index of the words, and the statistics by which the search ranks are counted for each set. So a question looks only at what the one
who asks may see, and the answer is the same, letter by letter, whether hidden texts exist or not. Filtering at the end would leave
short answers, and hidden texts would show in the order of the others. A way over relations is checked at each step.

An agent asks for the project that it works in. The daemon takes that from who the agent is, never from what it sends. A page and a phone ask by the name of a
team that is here; the daemon looks up its repository, and nobody can name one. A phone only reads, and what is a person's own (later) goes to that person's
phone alone.

A line that gives a password or a key away comes into no table, whoever has written it into a file or a ticket: in its place stands that it was left out, also when the file is opened from here
([0042](0042-what-agenity-knows-about-you.md), 4a). In the repository it still stands, and it is the repository that has to be cleaned.

**5. Asked in words, answered with passages.** Nothing is summed up here. The search takes the words of the question without those that every question has, in
the forms of their language (English, Turkish and Arabic have their own rules, all others only capital letters and accents), and also the pieces
of names in code. A number of a ticket, a path or the number of a decision goes straight there. Then come the relations: what several hits point to moves
up, and a decision that was replaced comes with the one that holds now before it.

**6. "I find nothing about this" is an answer.** Each word of the question weighs more the rarer it is here, and most when no text has it. A source is an answer only
when its best three passages together have at least half of that weight. When there is none, the answer says which words stand nowhere, and what was not read. What comes near is
shown only to who wants it, and says that it is no answer.

**7. Age.** Every hit says when its text was last changed and at which commit it was read. A text that quotes lines of another file (`fold.go#L10-L24`) is marked
when these lines are not in that file any more. A replaced decision says by what. An answer names what could not be asked, such as a Git server that is silent.

**8. How it stays new.** The daemon keeps a bare copy of each project's repository that no agent can write to. It asks the Git server every five minutes whether something
has changed and reads only what has. The tickets come from the reader of the log (0032), which asks for them anyway, so the server is not asked twice
(`internal/board/librarian.go`). The log never waits for the memory. GitLab counts tickets and merge requests apart, the others together; the address of each follows its server.

While the built-in Git server starts, nobody asks it: whoever starts it says so (`BuiltInGitStarts` in `internal/runtime/embedded_gitea.go`), and tells
when it stands (`OnBuiltInGit`). Then the tickets and the repositories are read at once, and not at the next turn of the clock. Until that is done the page says that Agenity is
starting, a question asked meanwhile is asked again by the page itself, and an agent reads the same in `not_asked`. The address of this server stands in no sentence and in
no link for a person, because nobody but Agenity and its agents gets there. A project that was never read is read when somebody looks at it for the first time. A server that
fails is named with its reason, and "Try again" asks it now (`POST .../memory/read`, for the page only: a phone reads, and has nothing asked).

The projects at the built-in Git server are private, and no account of a person is for them. So the memory reads
every repository the way the daemon reads it for its rounds and tickets (`withAccount` in `internal/runtime`): with
the account that the project has, with the other connected accounts of that server where it has none, and at the
built-in server with the login of that one project ([0043](0043-each-project-has-a-login-of-its-own.md)). That login goes
to its own server alone. It is in no settings of the copy, and `RepositoryAccess`, whose account goes into a clone, never
gives it. Which repository an agent asks about is what a person started its folder with. What the agent writes into the
settings of its clone counts only for a server whose login its clone has anyway, and at the built-in one only for the
project that the clone is of.

A project that comes while Agenity runs is read when somebody looks at it for the first time, the repository and the
tickets. An answer belongs to what had been read when it was given, and it says when that was. So when a source was
read again, the page asks its open question again by itself. An answer that is the same is not noticed. One that is
another one says so in one quiet line; what one reads stays where it stands, and so does the keyboard
(`web/src/lib/still.js`).

**9. For agents** three tools: `agenity.search`, `agenity.fetch`, `agenity.related`, with the names and fields that others use for the same. The code graph
(`graph_explain`, `graph_path`) stays; it knows calls, and this knows reasons. **For persons** the page Library: one asks, sees the places that say it with
the words marked, and opens a source at its place. The map shows one thing with what it names above it and what speaks of it below it, at most three each, and all others in a list.
The stand-in of its tests answers with a file that the program itself writes, so the page and the program cannot part.

**10. What was kept for the project** ([0031](0031-each-kind-of-message-has-its-own-way.md), 11) is a source like every other one. It lies in `docs/kept/`, and what an agent shows is
often a web page. So web pages are read, up to 4 MB, when they lie in a folder of documents (`docs`, `doc`, `documentation`); elsewhere they are a part of a program.

- A page is read as somebody sees it: headings, paragraphs, lists and tables. Programs, styles, comments and all that is hidden stay out, because a sentence that only a machine
  reads is the way to give an agent orders. What hides a text only through a style sheet is not noticed.
- It has no lines that one could cite, so its paragraphs are counted: `p_5-p_9`.
- The commit that keeps a thing holds what the agent said about it, and `Shown-in:` with the ID of the message. That makes the relation "was shown in", so a picture, whose content
  nobody can read yet, is found by these words, and everything that was kept leads back to its message. No person writes it down, and it survives the index, because it is in Git.
- The message itself is not in the memory of the project. It belongs to the person to whom it was shown ([0029](0029-people-sign-in-as-themselves.md), 6c), so only their page and their phone get
  its words and its chat from the list of 0031, and only when this project kept it. The others read the file, and of the message what stands in the commit: its first 500 letters, which that
  person gave to the project with it. No line leads them to the rest.
  An agent that asks for the address hears that it is not here. After 30 days that list forgets the message, and the sentence in the commit remains.
- What is kept is read at once and not at the next look at the Git server.

**10a. With several people** the Library of a project is one for all of them, and three things of each are not in it. Pattern: what nobody writes down nobody can find, and no filter has to hide it.

- *What somebody asks.* No question is kept: not in the database, not in the list of what happened, not in the log. That holds too for what an agent asks for somebody. Agenity itself has no way
  into the Library: it gives a lead its own short text (0029, 6b), and the lead asks in its own words.
- *What somebody keeps for themselves.* It lies in the state folder and is no source of a project. Its words get everybody, the agent that has shown it too, the answer of a word that nobody ever
  wrote, letter for letter, and its address that of one that there never was.
- *What somebody told an agent or Agenity alone.* The memory reads a repository and its tickets, and no conversation. Nothing that Agenity writes there itself has such words, but for what 0029 gives to
  all: what is kept "for the project", and what somebody saw when they looked whether a ticket works. An agent could write them there, above all when it hands its work over and sums it up in a ticket. So as
  soon as there are several people it reads, at each answer that one of them gives it alone and before it hands over, what everybody here reads and what it leaves out there.
  That is an instruction and no wall: what an agent has read it can write down, and whoever pushes to the repository of a project writes for all.

**11. A model that reads** (scans, and later meaning) is not there yet, and two things about it are settled. In an installation it comes with an image or a volume; a running
Agenity never fetches one. And without it the page says in plain words what it cannot read, by kind and number, so that nobody takes "I find nothing" for "it is not there".

**12. What was learned the hard way.** An agent runs into something that nobody could know, and repairs it. The next one, perhaps of another maker, runs into it again. So agents have two more
tools, `agenity.learn` and `agenity.judge_lesson`. Patterns: one source of truth, in Git; a draft is a state of its own and never served; a second pair of eyes before anything is believed (four eyes); an
append-only list of reports beside it, and what it says is counted at each reading.

- **A lesson is a text in the repository**, `docs/lessons/<its title>.md`: a title that says the whole of it, at most 120 words, and what it rests on. Everybody can read it without Agenity, change it and
  take it away, and it is found and opened like every other source. There is no second place that could say something else.
- **It rests on something that is there**: lines of a file, a commit, a ticket, a clause. The daemon opens each of them before it takes the lesson, and writes down what it has seen, not what the agent
  says about it. Without one it is refused, and so is one that gives a password away, or that says what another lesson says already: then the agent gets that one.
- **At first it is a draft**, in the database, and nobody is served by it. It becomes a lesson when somebody else says that it is right: the lead, who reads the draft with the tickets, or a person, on the page
  Library. Nobody confirms their own. What rests only on a document of somebody else, such as a PDF or a web page, can be confirmed by a person alone, for a stranger's text could be written to become a rule here. Then the daemon puts it into the repository, as it does with what is kept (10). Where the
  main branch takes nothing without a pull request, it says so and gives the text, and the lead brings it in with the ticket; from there on it is the same.
- **It comes to who needs it.** Whoever opens a ticket gets with it the titles of at most five lessons that fit, by the files that the ticket names and by its rare words, and no text. It is the same tool for the
  agents of every maker, so it does not matter who works. A word counts by how few passages of the project have it, and what the shared words must weigh together does not grow with the project.
  An overview at the start stays out (below): these are about this ticket, or there are none.
- **It is checked when somebody reads it**: a lesson that rests on lines that have changed says so (7), and comes after the others.
- **It can be wrong.** An agent says `helped`, `wrong` or `outdated`, and why. One such word marks it as doubted, and it comes with that mark; the second, from another agent, or one from the lead or a person, takes it away: out of
  the repository, by a commit that says who and why, and every agent that had got it hears one line. In Git it can still be read, and brought back.
- **What is counted is shown**: how often a lesson went with a ticket, and how often it helped. One that nobody has got for 90 days says so on the page. Nothing goes away by itself.

## What we did not take

- **Giving each agent an overview at its start.** It costs every turn, and studies found no gain. An agent asks when it needs something.
- **The full-text ranking of the two databases.** Each has its own, so the answers would differ, and both count texts that the one who asks may not see.
- **A model that writes the summary in the index.** A summary is a second truth, and nobody can check it. The page shows the words that stand there.
- **Conversations in the memory of the project.** What a person says to an agent is theirs. It gets a place of its own, for that person alone, when persons
  sign in as themselves (0029).
- **Reading the work trees of the agents.** They can write there what they like, also into the settings of Git, and it is not agreed yet. What counts is the main branch.
- **A dependency for the forms of words.** Three rules of 20 to 120 lines do it, and both stores get the same words from them.
- **A web page taken apart by rules of our own.** Browsers mend broken pages in a way that a standard describes, and `golang.org/x/net/html` does the same (BSD, by the makers of Go;
  it is in the program already, through others). Whoever reads a page differently than a browser finds texts that nobody sees, or misses some.

## What follows

- The copy of a repository needs its size on the disk again, with its history. The copy of a project in which nobody works any more stays for now.
- What an agent has written and not merged is not found. It is in its folder, and in the pull request when there is one.
- A project without a Git server has no memory yet, and the page says so.
- Words find words. Who asks in other words, or in another language than the text, can get "nothing" although it is there. That needs meaning, see below.

## Measured

On the build host (Xeon Platinum 8488C, 16 processors), 31 December 2026, by tests that anybody can run again.

**Does it find the right place?** 47 questions with one right source each and 16 whose answer stands nowhere, over the 35 decisions of this repository
(`exam_test.go`). Both databases answer the same.

| Questions | The right one first | Among the first five |
|---|---|---|
| 15 in words of the text, used while building | 14 | 15 |
| 16 in other words | 11 | 13 |
| 16 written last, nothing was changed after them | 12 | 16 |
| 16 without an answer | "nothing" for all 16 | |

Since [0044](0044-documents-and-their-clauses.md) the order of the words counts too, and over the 41 decisions of then 14, 12 and 13 are first.

**How long does it take?** 5,000 documents with 51,000 passages, 6.6 million words and 1,000,000 relations (`AGENITY_MEMORY_SIZE=5000`, `size_test.go`). Time in the middle
and at the 95th of 100, in milliseconds:

| | SQLite | PostgreSQL |
|---|---|---|
| A question for a document | 94, 108 | 57, 94 |
| Six words of any kind | 107, 124 | 58, 87 |
| The four most frequent words | 92, 107 | 190, 221 |
| Words that stand nowhere | 0.2, 0.2 | 0.2, 0.3 |
| What is about a file | 15, 19 | 13, 19 |
| How a thing belongs to the rest | 71, 84 | 115, 137 |
| The page Library | 2.2, 3.0 | 1.5, 2.3 |
| A small write of somebody else while four ask without a pause | 22, 103 | 4, 12 |

SQLite has one connection, so filling must not hold it: a step of 40 documents with 8,000 relations takes it for 0.6 s in the middle and 0.7 s at most, and an ordinary change is one or two documents.
The file has 317 MB. How a thing belongs to the rest took 11 ms as long as only the first lines were read; since documents have clauses and names (ADR 0044) all that a document names is read, here 200 each.

**Does the time betray what is hidden?** 1,000 questions each for something that only another person may read, and for something that is not there, by turns: 190 and 195
millionths of a second for words, 1.575 and 1.575 ms for an address, 1.888 and 1.891 ms for relations (SQLite). PostgreSQL differs by at most 1.7 in 100.

**Two causes that only this measurement showed.** The driver of SQLite compares each name of a parameter with each value, so a statement with thousands of them held the database
for up to 8.8 s: long lists go in as one value now. PostgreSQL makes one plan for all uses of a prepared statement, without the words and the limit, and then went through the whole
table: 1 s for each lookup, five for a question. The statements leave it no such choice now, and a test reads the plans (`memorydb/plan_test.go`).

**Meaning** is not measured yet, so nothing is decided about it.
