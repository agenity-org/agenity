# 0042: What Agenity knows about you

- Status: accepted, 31 December 2026. It builds on [0036](0036-what-a-project-knows.md), [0031](0031-each-kind-of-message-has-its-own-way.md) and 0029 (people sign in as themselves)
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

Why files and not rows: a row that is deleted goes on in the free pages, in the write-ahead log and in the archives of the database, and in PostgreSQL until it is vacuumed. A file that is
deleted is in none of these. It is also the same for both databases. One daemon owns the state folder, so there is no second writer.

**2. The key lies elsewhere.** A key beside what it opens protects only against somebody who copies one without the other. So the secret comes from the first of these places that is there:

| Place | For | "Forget me" |
|---|---|---|
| A file that the installation mounts, `AGENITY_OWN_SECRET_FILE` (on OpenOva out of OpenBao, by the Secrets Store driver) | A server | Copies of the state from before can be opened by whoever has both, until they end |
| OpenBao itself, when Agenity was given one (`internal/keychain`) | A server | Destroys the secret: every copy is unreadable at once |
| The keyring of the system (macOS, the Secret Service of Linux) | One's own computer | The same |
| A file in the folder for settings of the user, which is not in the state folder | A computer without a keyring | The same, but a copy of the whole disk has both |

The key of a person is random. It lies in their folder, locked with one that is made from this secret (HKDF-SHA256). So it can be locked with another secret without anything else being written
again: that happens by itself when nothing protected it until now, or when the installation names a place. **When none of these places is there** (a Pod without the setting, whose only disk is the state), the
secret lies beside the state. It works as before, for what was kept lay open until now, but Agenity does not call it protected: the page says that whoever has a copy of the folder can read it, and
what the installation can set. A secret that is gone or does not fit changes nothing: the place stays closed, the page says why, and no new key is made over the old things.

**What this does not protect against,** and the page says it: the program must open it to use it, so whoever rules the running computer can read it. An agent without a container of its
own runs as the same user. And what goes to a model, its maker reads.

**3. Found by an index that is only in memory.** At the first question the things of a person are opened, and the search of 0036 runs over them in a database that has no file. So there is nothing
to clean up behind something forgotten, and the ranking, "I find nothing about this" and the relations are the same. It is a database apart from the one of the projects: no number, no statistic
and no time there depends on what somebody has for themselves.

**4. An entry is the person's own sentence.** It has the words, the message in which they were said, the day, and where it holds: everywhere, or in one project. No summary takes its
place. An agent proposes one with the tool `agenity.remember`; the daemon, and no model, decides:

- The quote must stand word for word in a message of that person to that agent. Else it is refused. A mail, a web page or another agent says nothing about the person.
- It holds in this project, unless the quote itself says that it holds everywhere ("always", "in all my projects"), or the person says so on the page.
- What looks like a key, a password or the number of a card or an account is refused. A permission is refused too: what an agent may do is decided by its rights, not by what somebody once said.
- The person reads one line in the chat, "Noted: ...", and takes it back with one tap. What they took back is not noted again from the same words (a sum of them stays, not the words).

On the page the person writes, changes, narrows ("only here") and forgets.

**5. Who gets it.** Only an agent that works for this person. The daemon takes the person from who the agent is, never from what it sends. It gets what holds everywhere and what holds in its
project, and nothing of another project. At its start and at every hand-over ([0010](0010-a-shift-hands-over-by-ticket-and-note.md)) it reads a card: at most twelve lines and 1,200 letters, the newest first.
All else it can ask for. Whatever the program and the model, the card is the same, because the daemon writes it and not the agent. For others none of this exists: a question by its address gets
the answer for something that is not there.

**6. Forgetting is one step**: the file, the index in memory, the card. Then a receipt says what went, and what could not be reached: the message in the conversation, what the maker of a model has
received already, what was kept for a project, and copies of the state that somebody made. "Forget all about me" destroys the secret and the locked key first and the files after them.

**7. What was kept before** ("for me" of 0031, in the clear in `<state>/kept-for-me/`) moves in when Agenity starts. The old folder of a thing goes only after the new one was read back and is the same. A version
before does not find it any more; so "Take it along" writes all of it into one file that opens without Agenity.

## What we did not take

- **The state database, encrypted in its columns.** See 1: deleting is not forgetting there. And the search would need the words in the clear in an index.
- **SQLCipher or a second database file.** Another build of SQLite with C in it, for one table.
- **A password of the person.** It would keep even the operator out while the person is away. But then no agent works at night with what the person wants, and who forgets it loses all. It can come as a choice.
- **A summary by a model of how somebody is.** Nobody can check it, and studies found that such notes make models agree with what is false. The sentence of the person can be read, changed and taken back.
- **Guessing from silence or from "OK".** Politeness proves nothing.
- **The memories of the makers** (of Claude Code, Codex and others). Each knows only itself, so they end at the change of the program, which is where this one has to go on.

## What follows

- The chart has to mount a secret and name it. Until it does, the page of that installation says that the key lies beside the things.
- With one person here all agents work for them. When several people sign in (0029), an agent works for whoever ordered its work, and the lead of a project that several of them write to gets the card of
  nobody.
- Who loses the secret loses the things. That is the price of "nobody else can read it", so "Take it along" stands beside it.
