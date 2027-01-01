# 0065: The Inbox holds what needs a person, and one rule says what stands there

- Status: accepted, 1 January 2027. It replaces point 2 of [0031](0031-each-kind-of-message-has-its-own-way.md) (the file `for-you.json`, the number
  counts questions only), the place "For you" on the first page of 0031 and of [0057](0057-somebody-is-asked-whether-it-works.md), and point 5 of
  [0064](0064-a-page-for-each-reason.md) (`forYou()`)
- Patterns: a decision function in the daemon, not in the prompt; single source of truth with one writer, written through to the database; derived
  numbers, never counted along; compare-and-set for the one answer (two devices); a yes bound to the content that was shown; at-least-once callback
  with the ID of the item as the key against doing it twice; presence as a lease that runs out
- Builds on: 0031 (kinds, the rule of a good question), [0018](0018-a-conversation-with-one-agent.md) (the chat), 0062 (who sees which project),
  0064 (the page)

## The problem

Three places said what a person has to do: "For you" at Home, cards inside the chat, and a red number at each conversation. An answer that came
while one was away stood somewhere in a conversation of hundred lines. A question to an agent was gone from sight as soon as the page was left:
nobody could say who works on it and since when. A permission that a program asks for, a plan that waits for a yes and a page to look at had three
different forms, and each part of Agenity that needed a yes would have built a fourth.

## The decision

**1. One list, on the server, in the database.** `internal/foryou` holds it. It has three sides: *open* (needs me), *asked* (what I have asked, and
who works on it) and *done*. The page, the phone, the bell and the number in the tab of the browser read it and count nothing: `counts` comes with
each answer. `internal/foryou` keeps the list in memory under one lock and writes each change through before it answers; step 048 has the table, in
SQLite and in PostgreSQL. What stood in `for-you.json` moves over once, at the first start; the file stays beside it with another ending.

**2. Six kinds, each with the form that its answer needs.**

| Kind | When | Form |
|---|---|---|
| question | only a person knows it | one of several, several, a number, a date, a file, words |
| approval | it reaches people, costs money or deletes; a permission that a program asks for; a plan | what it does, with what, what it reaches, the way back, and a yes |
| task | only a person can do it: a phone, a call, a signature | done, or why not, with a file |
| answer | to something that they have asked | read, and ask back |
| look | a result that somebody has ordered | keep it for the project, for me, or not at all |
| news | an epic is done, a date moves | read. Once: the key of it stays |

What holds the work up stands first, with how many tickets wait for it. Then what runs out of time, then what there is to read, then what one has
put off. Inside a group the newest is first.

**3. Chat or Inbox is one function.** `foryou.Goes` gets what the daemon knows and says where it stands. The rule in one sentence: *if you are
talking with it right now, it stays in the chat; else, if it needs you or you asked for it, it stands in the Inbox; if neither, it is no message.*
Two things stand in the Inbox also while one talks, because a yes that goes by in a conversation is a yes that nobody has read: an approval, and a
task. So do the questions that a person answers somewhere else than in the conversation, because they have to go and look first: whether a ticket
works (0057), and whether a check may change (0049). The test of the function is the table of eleven examples that the page shows under "Chat or Inbox?", in the same words.

**4. An agent names the kind, and a model forgets it.** So the daemon looks at what it knows for certain: somebody waits for an answer from this
agent (then it is one), the words end with a question (then it is one), it is a file. No model is asked. Words without a kind that nobody has asked
for stand in the chat and call nobody. 0031 did not want the kind guessed from the words, because "Shall I go on?" is a habit of models. We take that now:
a question that nobody sees costs more than one too many, and the same one stands there once. What an agent calls finished, solved or decided is an answer when the person had ordered it and has heard
nothing since.

**5. "You are talking with it" is a lease.** The open conversation says so every twenty seconds (`POST /api/v1/here`), and after 45 seconds without
it nobody is there. A page says it only while it can be seen and was touched in the last three minutes, or while one speaks with the voice. A
browser that was closed, a phone that went dark and a computer that was left alone need no goodbye. A question in the chat that has
no answer when the lease ends goes over into the Inbox.

**6. What one asks stays in sight.** Each message of a person that wants an answer is a line under "I asked": to whom, about which ticket, since
when, and what the agent does now. A time until when stands there only where it was measured. The answer comes below the question. When the agent is
gone, the line says so.

**7. A yes counts once, for exactly what was shown, and only a person can say it.** The page sends back the mark of what it has shown (`shown`, a
sum over text, facts, choices and content). When the item has changed since, nothing happens and the person sees the new one. The answer is taken by
compare-and-set: the second device hears what was answered. No tool and no agent can say the yes, and words are none: "yes, but why?" under an
approval asks back, and it stays open.

**8. Whoever needs a yes asks for it with one call.** `rt.Puts(foryou.Item{…})` lays it there and `rt.WhenSaid(name, …)` says what follows. The name
stands in the item, not the function, so an answer after a restart still leads there. The answer is written first and the call comes after it: at
least once, with the ID of the item as the key against doing it twice. An answer that no agent had got when Agenity ended waits again
after the start, and says why: sent from there it could come twice. An error lets the item wait again, with its sentence on it. `Key` makes one
item of the same thing: a new state replaces the open one, and a yes to the old one does not count.

**9. Asking back ends nothing.** "?" in an item goes to whoever asked, with the item beside it, and the answer comes back into the item.

**10. An item is for one person.** Only news belong to everybody in the project. An item of a project that somebody does
not see is not there for them, with the answer that a wrong address gets (0062). To answer and to ask back needs the right to order work. What
Agenity itself lays there for a project goes to an owner of it when the person named is not in it. What an agent asks that has read
documents which not everybody may open goes to somebody who may (0029, 6d). Whoever has asked such an agent something reads in place of
its answer that there is one, and who reads it, as in the chat.

**11. When to tell me** is a small table for each person: six kinds, and for each the first page, the bell and the phone. The Inbox itself always has
everything.

## What we decided against

- *A model that sorts what comes.* It costs tokens for each message, and a rule that sometimes says something else cannot be explained in a sentence.
- *Cards in the chat and the item in the Inbox, both.* Then two things have to agree at each step. The chat shows the choices of the last open question
  above its field, because one is there, and leads to the Inbox for everything else.
- *Presence by an open stream of events.* A tab in the background holds its stream for days.
- *The function itself in the item.* It does not survive a restart, and that is when a yes is lost.
- *The file of before.* It was read and written whole at each change, a phone and a page could cross, and each new part would have needed its own.

## What follows

- `GET /api/v1/inbox` and the routes below it are what a page and a phone use. A phone learns from `approvals` of `/api/v1/home` and `/api/v1/chats` that something waits for a yes, and reads all about it there. `/api/v1/for-you` stays for the app on the phone. It
  has the questions of the same list and what there is to look at. An approval and a task are only in the Inbox of the page until the app has one: its
  buttons do not say what a yes would be for.
- An agent that asks for a permission in the middle of a step stands still until the yes comes. When Agenity ends in between, the item says that the
  program has to ask again.
- Over the protocol between editors and agents (ACP) a program says only that it deletes, not that it costs money or reaches people. For these two
  the agent's own word counts, and what its rules let it do at all.
- What was open at an earlier moment of the project is not shown as an Inbox of that time. Home says how many questions waited then, and they stand
  under Done.
