# 0054: Projects ask each other, and everybody sees who waits for whom

- Status: accepted, 31 December 2026. Step 4 of point 3 is replaced by [0098](0098-nobody-waits-for-a-yes-by-default.md): the lead that asked goes on without it, and no person is asked
- Patterns: a contract between two bounded contexts (each project keeps its own tickets, agents and memory, and an ask is all that goes between them); a state machine that the daemon keeps, and never a model;
  choreography: each side acts on the state of the ask and nobody orders the other; a transactional outbox (the list is the truth, the log gets its events from it at least once, idempotent by their ID); idempotent by
  meaning; the watchdog of 0057 with one more duty; detection of a deadlock in a graph of who waits for whom
- Builds on: [0014](0014-roles-are-not-agents.md) (the wall between projects), [0029](0029-people-sign-in-as-themselves.md) (projects are common to all who may sign in), [0031](0031-each-kind-of-message-has-its-own-way.md)
  (what calls the person), [0032](0032-one-log-and-the-rules-of-counting.md) (the log), [0036](0036-what-a-project-knows.md) (the memory and its rights), [0048](0048-an-agent-that-rests-says-so.md) (who cannot go on),
  [0057](0057-somebody-is-asked-whether-it-works.md) (somebody is always asked)

## The problem

Several products are built inside one Agenity, and they need each other: "merge this", "how does your interface answer", "I wait for your release". Until now a lead reached another one only through Agenity itself, in
words. A message has no state: whoever sent it did not know whether it was read, forgotten or at work, and wrote again. Two projects could each believe that the other one was at work, for hours, and no page said so.

## The decision

**1. An ask is a thing with a state.** A project asks another one for something: what, why, by when it matters, what goes on meanwhile, and which ticket of its own waits. Only these steps are possible, and only this side can
make each of them:

| From | To | Who |
|---|---|---|
| | asked | the lead of the project that asks |
| asked | taken, with a ticket and a time where they have one | the lead of the project that is asked |
| asked, taken | answered (words), delivered (with something to show), declined (with the reason) | the same |
| taken with a ticket | delivered, when that ticket is proven in the log | the daemon |
| asked, taken | taken back | the lead that asked; the person; the daemon, when the ticket that waited is proven or dropped |
| asked, taken | gone | the daemon, when one of the two projects has had no agent for 15 minutes: until then another lead can begin there |

What is over does not open again: "that is not what I needed" is another ask. An ask belongs to a project and not to an agent, so a new lead, a move or another subscription changes nothing about it.

**2. It is kept in one small file** (`asks.json`, `internal/asks`), as what waits for the person is (0031). The log of 0032 cannot be its place: no text that somebody wrote gets in there, and a project without a repository has
no log. It is no second truth beside it either: the log gets from the list the two facts that count there, that a ticket waits for another project and that it waits no more (`ticket.waits`), with an ID made of the ID of the ask. So
the list can tell them again after a crash, and nothing counts twice.

**3. The daemon brings it, at the end of a turn.** What a lead has to hear about asks comes in one message when its turn is over, and at once when it does nothing: that also wakes one that is idle. Nothing is typed into
work under way. The look is that of 0057, with one more thing to look for, and it also happens when a turn ends and when an ask changes. For each ask there is one ladder, a pure function of what is written down (`Ask.Next`):

1. The lead that is asked hears it.
2. When 15 minutes later nothing has come of it, it hears it once more, at the end of a turn.
3. When 15 minutes later still nothing has come of it, or 30 minutes have passed in which it could hear nothing (it is stopped, has no money, or is in one long turn), the lead that asked hears that, and why.
4. 15 minutes later the person is asked, once, in the name of the lead that waits: ask them again, or go on without it? While such a question about a project is open, others who wait for the same one ring no second time.
   When the lead that asked can hear nothing either, the person is asked after an hour.

One that was taken is left alone until the time that they gave, or for a day when they gave none, and then the ladder begins again. Each step is written down before it is taken. So a restart repeats nothing, and what a
crash swallows the next step brings. Time in which Agenity did not run counts for nobody.

**4. First what is there already.** For a question (its words have a question mark) the daemon looks before it asks anybody:

- The same question of the same project that is still open is that one. When it is over, and that project has not heard so yet or was told within the last hour, it gets what came of it: a lead that was cut off
  can begin anew and ask again.
- When another project has had the answer within the last 7 days, the asker gets it, with its age.
- Else the memory of the asked project is searched for decisions, rules and texts, with the rights of everybody who may read that project (0036). What it finds goes to the asker with where it stands.

Nobody was asked then. When that is not the answer, the lead asks once more in the same words, and the ask goes out. Two projects that ask the same at the same time are one message to the lead that is asked, and one answer to both.
Two are the same when all words that carry weight are the same, as in 0031.

**5. An answer ends it.** The asker hears it once, and the message says that nobody waits for a word. There is no way to write back to an ask that is over, and the two leads cannot write to each other, so there is no thanks for a
thank you. That it was taken wakes nobody: it stands in the list. When somebody takes an ask back that the other project
has taken, its lead hears that, once, so that nobody goes on for nothing.

**6. The ticket waits, and the work goes on.** The ticket that an ask names says for whom it waits. The tool names tickets that can be begun instead. When the ask is over the ticket waits no more, by itself, and the message says so.

**7. Two that wait for each other are found by the daemon.** Each open ask with a ticket is an arrow from one project to another. A circle in that graph, of any length, stands on the page at once, before all else, and whoever closed it
hears it in the answer of the tool.

**8. Walls.** Whoever leads a project may ask each other project of the same Agenity in which each of those may comment who read in its own: they all read what it asks and hears ([0062](0062-a-project-belongs-to-people.md)). Of the others it hears nothing, not even that they are
there. A helper asks its lead. Of an ask between projects of different people each side sees what was asked, whether it was taken, until when, and what came of it. Which ticket waits for it, and what goes on meanwhile, only those
see who are in the project that asked; who took it and with which ticket, only those who are in the other one. A circle that leads through a project in which somebody is not says "and others between them". The question of point 3 goes
to the person of the lead that waits, and "once" counts for each person. Nothing else of the wall of 0014 opens: no agent of the other project is named, seen or written to, and no file, secret or login comes with an ask. What was asked stands behind `>` in each line, under a sentence of the
daemon that it is the word of another agent and no order of the person. A yes to a plan counts only when the person has written (0013), and an ask never is that. Keys and passwords are taken out of the words, as everywhere.

**9. A project says in one line what it offers and how one asks for it.** So an ask can name what it needs in place of a project. The daemon compares the words with those lines and the names of the projects. One that fits is asked; when several
do, or none, the asker reads the lines and chooses. No model guesses.

**10. Time in which a ticket waited is no work.** How long a ticket took, and all that is made of it (the usual time, the pace), is counted without the time in which it waited for another project. How long it waited stands beside it.

**11. One page, `#/waits`:** for one project or above all of them, a list with the longest first: who waits for whom, for what, since when, and which ticket stands still. Home has one line that leads there, and so has the list of projects. A card on the Board says
for whom its ticket waits, and its sheet how long it has waited.

## What was decided against

- **A drawing of the graph.** With ten projects and forty asks it was lines over lines. The question of a person is what stands still the longest, and a list says that. A circle is drawn as a sentence: A waits for B, and B for A.
- **To let the leads write to each other.** Where that was done by hand it was some four hundred messages in half a day, and each costs a turn with the whole context of the one who reads it.
- **A step "received" that the lead has to confirm.** The daemon knows whether a message was read; the confirmation was one more turn.
- **To make a ticket in the project that is asked.** That is an order. Its lead may think otherwise, and what it does with its own board is its own.
- **To park the ticket that waits.** Parked is a decision about the plan and takes its points out of the scope.
- **A broker, or a table in the database.** One process writes some hundred lines (as in 0031).
- **To let a model decide whether two asks are the same, or whether an answer is good enough.** It costs for each one, and then nobody knows why an ask did not go out.

## What it does not do

An ask stays within one Agenity. With the people of another one the tickets of a common project are the way (0009). That what was delivered is what the asker needed, the asker finds out. A lead can take an ask and do nothing: after the time that it gave
the ladder begins again, and that is all that can be done about it without a person.
