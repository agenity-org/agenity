# 0042: What Agenity knows about you

- Status: accepted, 31 December 2026. It builds on [0036](0036-what-a-project-knows.md), [0031](0031-each-kind-of-message-has-its-own-way.md) and [0029](0029-people-sign-in-as-themselves.md)
- Patterns: envelope of a key (what opens it lies at another place); crypto-shredding (a destroyed key makes every copy unreadable); an index in memory only; default deny
  (nobody but the person is asked for); a quote as proof; expand and contract for what was kept before

## The problem

What a project knows is in its repository, and every agent finds it there. What a *person* wants is nowhere: they say "amounts without cents, please" to one agent, and the next one,
or the same one on another model, asks again or does it wrong. What they kept "for me" lies in a folder that anybody with a copy of the disk can read, and no search finds it.
It must not go into the repository: Git cannot forget, and others read it.

## The decision

**1. A place for each person, in no database and in no Git** (`internal/own`, `<state>/own/<person>/`). It holds two kinds of things: what the person has said for longer than the moment
("entries"), and what they kept for themselves, with its files. Each is one file, encrypted with AES-256-GCM (as the vault file is) under the key of that person; its name and its owner are
bound to it, so no file can be put into the place of another. A person is an ID (0029); no ID is the first person.

Somebody else can become the first person (0029, 4). Then each thing and each time off the record goes to the ID that its person has now, asked of the one list that knows who had an ID at a time.
That runs at the change and at each start, and a second time changes nothing, so it cannot break off half. The old place goes with its key.

Why files and not rows: a row that is deleted goes on in the free pages, in the write-ahead log and in the archives of the database, and in PostgreSQL until it is vacuumed. A file that is
deleted is in none of these. It is also the same for both databases. One daemon owns the state folder, so there is no second writer.

**2. The key lies elsewhere.** A key beside what it opens protects only against somebody who copies one without the other. So the secret comes from the first of these places that is there:

| Place | For | "Forget me" |
|---|---|---|
| A file that the installation mounts, `AGENITY_OWN_SECRET_FILE` (on OpenOva out of OpenBao, by the Secrets Store driver) | A server | Copies of the state from before can be opened by whoever has both, until they end |
| A safe for secrets that somebody has connected and chosen ([0102](0102-small-tools-and-addresses-are-connectors.md)) | A server | Destroys the secret: every copy is unreadable at once |
| The keyring of the system (macOS, the Secret Service of Linux) | One's own computer | The same |
| A file in the folder for settings of the user, which is not in the state folder and stays when the program is updated | A computer without a keyring | The same, but a copy of the whole disk has both |

The key of a person is random. It lies in their folder, locked with one that is made from this secret (HKDF-SHA256). So it can be locked with another secret without anything else being written
again: that happens by itself when nothing protected it until now, or when the installation names a place. **When none of these places is there** (a Pod without the setting, whose only disk is the state), the
secret lies beside the state. It works as before, for what was kept lay open until now, but Agenity does not call it protected: the page says that whoever has a copy of the folder can read it, and
what the installation can set. A secret that is gone or does not fit changes nothing: the place stays closed, the page says why, and no new key is made over the old things.

**The folder for settings does not count in a container whose home is new with each one** while the state is kept: a key there would be gone at the next update, and with it all that it opens. Agenity
sees that in the file systems it runs on, by the same rule as in [0040](0040-an-agent-without-a-repository-has-a-folder-of-its-own.md). A key that a version before had put there moves beside the state as long as it is there.
When it went with its container, nothing can bring it back, and only then a new folder begins: the old one is put aside as it is, the page says since when, and "Forget all" deletes it too.

**What this does not protect against,** and the page says it: the program must open it to use it, so whoever rules the running computer can read it. An agent without a container of its
own runs as the same user. What goes to a model, its maker reads. And where several people use one Agenity, each of them can open the terminal of an agent, which shows what its program prints (open in 0029).

**3. Found by an index that is only in memory.** At the first question the things of a person are opened, and the search of 0036 runs over them in a database that has no file. So there is nothing
to clean up behind something forgotten, and the ranking, "I find nothing about this" and the relations are the same. It is a database apart from the one of the projects: no number, no statistic
and no time there depends on what somebody has for themselves.

**4. An entry is the person's own sentence.** It has the words, the message in which they were said, the day, and where it holds: everywhere, or in one project. No summary takes its
place. An agent proposes one with the tool `agenity.remember`; the daemon, and no model, decides:

- The words must stand in a message of that person to that agent. What is noted is cut out of the message, the whole sentence of it: an agent that quotes half a sentence can turn it into its
  opposite. (Of one that is longer than 400 letters only the quoted words, and "…" shows that something is missing.) A mail, a web page or another agent says nothing about the person, and neither
  do the words that Agenity adds when it passes something on.
- It holds in this project, unless the sentence itself says "in all my projects", or the person says so on the page. "Always" widens nothing: it speaks of time and not of place. These words
  are known in English, German, Turkish and Arabic; in any other language the sentence stays in its project until the person widens it with one tap.
- A project without a repository has no address that lasts. Nothing can hold there alone, so the agent is told that nothing was noted.
- What gives a password, a key or the number of a card away is refused, see 4a. An agent also notes no number of an account or a telephone; the person can write theirs on the page. That health, faith
  and politics are nobody's business stands in the description of the tool only: no rule about words can see it, and the person sees each sentence that was noted.
- A permission is not recognised either. So the card says of itself that nothing in it is one, and what an agent may do is decided by its rights alone.
- Under their message the person reads one line, "Noted for shop", and takes it back with one tap. What they took back is not noted again from the same words (a sum of them stays, not the words).
- **Off the record**: while it is on, nothing that the person says is noted, also not later. The times are kept, encrypted as the rest; the words are not. It holds for all agents of the person, so each of their
  conversations says it above the box in which they write, with the button that ends it: who forgets that it is on would wonder why nothing is noted, and who believes that it is on must see when it is not.

On the page the person writes, changes, widens, narrows ("only here") and forgets.

**4a. No secret goes into a memory, on no way** (`internal/credential`). First this was a pattern in the tool that notes: the word "password", at most one short word, and a value with a digit or a sign in it. "The
password for the test account is sunflower" passed, was noted, and went to every agent of the person. Now there is one guard, and it stands wherever words come into a memory or are handed on:

| Way | Measure | What happens |
|---|---|---|
| An agent notes a sentence, the person writes or changes one on the page | strict | Nothing is noted. The agent hears why, that it may write it nowhere else, and where it belongs |
| "Keep for me", "Keep for the project": the message, texts and web pages in it | wide | Nothing is kept, for nobody. The person reads in which file it stands, and whom to ask to take it out. A repository would never forget it |
| The Library reads a text, a web page, a commit, a ticket, a comment; a file is opened out of it | wide | That line is left out, in its place stands that it was. All other lines keep their numbers |
| The note for the next agent | wide | It is refused, and the agent writes another one |
| The goal of the work, a plan and what others have said, when they are handed on; a look back into the conversation of the one before | wide | That line is left out |

*It is a rule about sentences.* It looks for the name of a secret (password, passphrase, PIN, code of a door, key, token, recovery words, number of a card, and what they are called in German, French, Spanish, Turkish, Arabic, Hindi and
Urdu), and then for what is said to be its value, before it or behind it and however plain. In the **strict** measure a sentence with "password" in it is refused also when no value is seen, unless it is plainly a rule, a wish
or a complaint: "Never write a password into a repository" is noted. The value can stand in the next sentence ("The password of the till? Sunflower."), or be the answer to an agent that asked for it. In the
**wide** measure only a value counts that stands where values stand and looks like one. A page about passwords has to stay a page: of 741 public documents about running a platform, with 78,642 lines, it leaves something out in 22 places, eleven of them rightly.

*In a table* the name stands at the top of a column and the values below it, with no name beside them: a list of logins. So each cell of a column that is called "Password" or "PIN", and nothing else, counts as a value, and the
row "Password | sunflower" too. In a table without a line below its top only what looks like a code counts.

*A name of a secret that means many things* (key, token, code) counts only with a value. Keys of known makers, a private key, an address with a password in it and the number of a card (by its check digit) need no name.

*What it does not see:* a secret that nobody calls one ("The safe opens with 22-14-08"), one in a picture, and in the wide measure a pass phrase of several plain words. So the message is never the only wall: the agent is told to write it nowhere.
The message itself stays in the conversation, and the maker of the model has read it.

*How well it sees* was measured with four sets of sentences in eight languages. Each was written before the rules had been tried on it, and the rules were made better by it only after that:

| At the first try | Sentences with a secret that were seen | Rules and wishes that were let through |
|---|---|---|
| First set | 91 of 99 | 50 of 57 |
| Second set | 55 of 56 | 30 of 33 |
| Third set | 43 of 49 | 37 of 41 |
| Fourth set | 46 of 46 | 55 of 57 |

So a sentence that nobody had in mind can still pass, and now and then an ordinary one is held back: "Le code PIN a quatre chiffres" was, the first time. The person reads it under their message then, and can write it on the page in
other words. All of these sentences but the one about the safe are tests now, with 197 others.

*What it costs:* it looks at 800 letters on each side of a name, 200 in the wide measure, so that a file of one line cannot hold it up: a megabyte full of these names takes less than ten seconds.

*Under their message* the person reads that it was not noted, and where such a thing belongs: under "Keys of this installation" in the settings of an agent, where it is encrypted (`internal/vault`) and agents get it as a variable.
For that the number of the message is kept, encrypted as the rest, and not the words.

*What was noted before* and is seen now goes when Agenity starts. The log says how many, and nothing of them. What the person has kept with its files stays: it is their own document, and a rule can be wrong. But the line in it
is left out of the search and of what an agent reads. When the rules change, everything that the Library has read is read again.

**5. Who gets it.** Only an agent that works for this person. The daemon takes the person from who the agent is, never from what it sends: whoever ordered its work (0029), and for Agenity itself the one
with whom it speaks. It gets what holds everywhere and what holds in its project, and nothing of another project: a card of at most twelve lines and 1,200 letters, the newest first. All else it can ask for (`agenity.search` with `where: "person"`). For others none of
this exists: a question by its address gets the answer for something that is not there.

The card comes **beside the answer of the first tool** that a session of an agent calls, and again when something in it has changed, then with the sentence that it takes the place of the one
before. It does not stand in the briefing. That is a file in the clear in the folder of the agent, or the line of a command that every program on the computer can read, so it would lie beside the
lock. An agent hears what it is to do through a tool of Agenity, so it has the card before it begins, whatever its program and model: the daemon writes it, and no program has to be able to do anything
for it. An agent that Agenity talks with (0041, point 12) hears the message without a tool, and is told in it to fetch the card first. What this costs: Agenity itself can answer without any tool, and a program that shortens its own conversation can lose the card until something changes. Both are open.

**5a. With several people.** What a sentence says belongs to whoever wrote the message in which it stands, also when the agent works for somebody else. A page, a phone, a search, a count and an address give
each one what is theirs, and answer to everybody else as if it were not there.

A project in which others take part gets nothing of this. Others take part when an agent there works for somebody else, or when somebody else has written to one of its agents. Everybody reads the
tickets, the commits and the conversations of such a project, and an agent that knows what one person wants for themselves writes by it for all of them. A lead who answers three people cannot
hold one card for each apart either: all three stand in the same conversation of the model. So:

- Its agents get no card and find nothing with `where: "person"`. The answer says why, so that they ask the person instead.
- An agent that had a card is told that somebody else takes part now, and that what it has read belongs to nobody else. What it has read cannot be taken out of its conversation; the next one after a
  change of the program or the model does not have it. It is told so after a restart too, for its conversation goes on then.
- Who was the first person until somebody else became it (0029, 4) takes part in each project that was theirs: its agents have worked for them, and can know what they said for themselves.
- "In all my projects" is noted there for the one who said it. What would hold only in that project is not noted: it holds for all of them, so the agent is told to put it into the rules of the repository, where
  everybody reads it.
- The page names these projects.

Once others have taken part it stays so until they are taken out of this Agenity: what they have read cannot be made unread, but nobody is left who could read more. For a person who was taken out no agent works any more
with what they had. It lies there, locked, and is there when they come back.

**6. Forgetting is one step**: the file, the index in memory, the card, and the copy of what was shown that waits under "To look at". Then a receipt says what went, and what could not be reached: the
message in the conversation, what the maker of a model has received and the program of an agent has written into its log, and copies of the state that somebody made. "Forget all about me" destroys
the secret and the locked key first and the files after them. Who spoke off the record goes on doing so.
A phone reads, notes, changes and forgets one thing at a time. "Forget all about me" and "Take it along" are on the page only: whoever finds an open phone can neither destroy all of it nor carry it away.

**7. What was kept before** ("for me" of 0031, in the clear in `<state>/kept-for-me/`) moves in when Agenity starts. The old folder of a thing goes only after the new one was read back and is the same. A version
before does not find it any more; so "Take it along" writes all of it into one file that opens without Agenity.

## What we did not take

- **The state database, encrypted in its columns.** See 1: deleting is not forgetting there. And the search would need the words in the clear in an index.
- **SQLCipher or a second database file.** Another build of SQLite with C in it, for one table.
- **A password of the person.** It would keep even the operator out while the person is away. But then no agent works at night with what the person wants, and who forgets it loses all. It can come as a choice.
- **A summary by a model of how somebody is.** Nobody can check it, and studies found that such notes make models agree with what is false. The sentence of the person can be read, changed and taken back.
- **Guessing from silence or from "OK".** Politeness proves nothing.
- **A model that says whether a sentence holds a password.** It would see more. But the sentence would go to one more reader, the answer would not be the same each time, and without a model nothing would be noted at all.
- **Hiding the value and noting the rest.** "The password of the shop is ****" helps nobody, and whoever is wrong about where the value begins notes a part of it.
- **The memories of the makers** (of Claude Code, Codex and others). Each knows only itself, so they end at the change of the program, which is where this one has to go on.
- **The card in the briefing.** See 5: it would stand in the clear beside what is locked.

## What follows

- The chart has to mount a secret and name it. Until it does, the page of that installation says that the key lies beside the things.
- Two people who share all their projects have a page of their own and no agent that goes by it. That is the price of 5a, and the rules of the repository are the place for what both want.
- Who loses the secret loses the things. That is the price of "nobody else can read it", so "Take it along" stands beside it.
