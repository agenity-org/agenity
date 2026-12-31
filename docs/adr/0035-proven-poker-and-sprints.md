# 0035: Proven is the last step

- Status: accepted, 31 December 2026. It builds on [0014](0014-roles-are-not-agents.md), [0026](0026-agenity-holds-the-method.md) and
  [0032](0032-one-log-and-the-rules-of-counting.md). It carries out point 7 of 0032, and replaces "closed is done" of [0015](0015-who-does-what-and-how-far-it-is.md)
- Patterns: separation of duties (who builds does not prove), held by the daemon and not by a prompt; the state of a ticket as a pure function of its events;
  the Git server first and the log last, so that a step that breaks off can be done again; a cache that is read at once and renewed behind (stale-while-revalidate)

## The problem

A ticket was done when somebody closed it, and that was mostly the agent that had built it. So "done" said that an agent believed that it was done. In a big project of
our own 4,047 of 4,988 points were merged and 16 had been seen to work: what is not a step of the way does not happen.

## The decision

**1. A ticket burns when somebody who did not build it has seen it work.** The way of a ticket has one more step, and the board one more column:

| Column | A ticket stands there when |
|---|---|
| Wishes | nobody has written how it is proven, or how big it is |
| Ready | both are there |
| In work | somebody has begun |
| Waits for proof | it is merged or closed, or handed in without a pull request that is still open, and nobody else has seen it work |
| Proven | somebody has |
| Set aside | it is parked. The column is there only while something lies in it |

`ledger.Ticket.Place` says that for each moment, out of the events alone. The board, its sums, the sheet of a ticket and the charts ask it, and nobody else decides it.

**2. The daemon refuses the word of the one who built it.** Who built a ticket stands in the log: who began it, had it, handed it in, or used tokens to build it, by its
lasting ID and by its name, so another name helps nobody. A lead that puts a ticket into work and gives it to somebody within two minutes has placed it and not built it; it can look whether it
works. The log follows who has a ticket: when it is in work and is given to another agent, by whomever and in whatever order, that stands there as "handed over". The ways past the rule are closed:

| Way | What happens |
|---|---|
| `agenity.prove` by the one who built it | refused, with who can do it |
| `agenity.write_ticket` with `closed`, or with the column `completed` | refused as long as the ticket is not proven |
| The label `status/completed` at the Git server, by any tool | the ticket was handed in, and waits for proof |
| Closing it there, or a pull request that says "closes #7" | the same. Agenity does not open it again: it is built, and that is what the server says |
| `agenity.prove` while the change lies on a branch and the main branch does not have it | refused, with the branch. Agenity tells the lead once to take it in. The person reads it in one sentence and can still say that it works: then the ticket counts, and the lead is told again. The rounds know the branches (`internal/delivery/outside.go`); a branch taken over as one new commit is in, and one that is deleted at the server holds nobody up |
| A ticket of which nobody knows who built it | an agent cannot prove it before that is known. The person can |

**3. The proof is written before the work.** "Proven when: ..." is a line in the text of the ticket (`proven_when` of `agenity.write_ticket`). Once the work has begun, the one who builds it does
not change that line any more.

**4. Each type of ticket has its own rule** (`internal/ledger/proof.go`): what has to be true, and what whoever proves it has to show. "It works" alone is refused. What a program can look up is
looked up, and not believed:

| Type | What an agent has to give | What Agenity looks at itself |
|---|---|---|
| Story, task, document, deployment | a picture, an address, or what the program printed | |
| Bug, incident | the same, and the name of the check that holds it from now on | whether something in the code of the main branch is called so, as it is there now. A watch elsewhere has an address instead |
| Security | a picture, an address, or what the program printed | Agenity's own ones say "gone" at the ticket when the main branch does not have it any more ([0046](0046-each-change-is-looked-through.md)) |
| Test | what it printed with a fault planted, and what it prints without | that the two are not the same |
| Debt | the number that was named at the start, and the one of now, as they were counted | that there are numbers, and that they have moved |
| Spike | the answer: where it stands, or its words. A picture is no answer | |
| Review | the list of the findings, with what became of each | whether the tickets exist that it names |
| Pipeline | what was seen | whether another change is in since then, or a push of one had a green round |
| Chore | what was seen | that it is in for one day |

The rule of the type that a ticket had when the work began counts too, unless the person or an agent that does not build it has given it another one. Otherwise whoever builds a bug could
call it a spike and prove less. The tool refuses that to them, and a label that was changed at the Git server helps nobody. Where the code cannot be read the proof counts, and the answer says
that nobody looked. Whether something else broke because of a chore nobody knows: no ticket says today which one has caused it.

**5. What was seen is kept where all words about a ticket are: as a comment at the ticket.** The log has who, when, how, and the number of that comment. So the sheet of a ticket shows the words
of the comment that the log names, and none that only looks like it. A picture stays in Agenity, because not every server takes one.

**6. The log says how it was seen** (`how` of `proof.passed`): `seen` by an agent, `person`, `check` by a program such as the round of [0030](0030-each-push-is-checked-in-a-round.md), or `closed`, "from before".

**7. How a project that runs already turns over.** When this version reads a project for the first time, the log gets one event, `proofs.began`. What was closed before it counts as proven, "from
before", as it did. What is closed after it is built and waits for its proof. No event is changed, so no day of the past changes. Without a log, closing is the proof as before.

**8. What only the person can see they are asked.** `agenity.prove` with `by: "operator"` and a reason. The ticket stands out on the board, and its sheet has two buttons, "It works" and "It does not work". It is also a question as in ADR 0031 that waits for them on Home, in the chat, on the phone and by voice. There the same words are the proof, whichever way they take, and end the question everywhere; "It works, but" and "You decide" are for the one who asked, and prove nothing. Only the one who leads asks them. It is a `question` and not a `look`: only a question counts in the number and rings the phone, once. The moment that the ticket is in work again, whoever took it back, nobody asks any more.
Their word counts also when they have built it themselves. Nothing waits for them but that ticket, and it never burns because time has passed. They can also put the card into another
column: under "Proven" that is their word, and out of it the ticket is open again. A wish does not become ready by that, because what it lacks is still missing.

**9. A proof does not have to be thought of.** At the end of a step of the one who leads, Agenity names the tickets that wait for proof and that nobody has been asked to look at, each of them once.
When a proof fails, the ticket goes back into work with what was seen, and the one who built it hears that.

**10. The board does not wait for the Git server.** The daemon keeps the tickets that it reads for the log, without their texts. A page gets them at once, with the time at which they were read, and once more when
the server has said something new. An answer that is the same as before has the same tag, and the page draws nothing anew.

**11. A ticket is read by the name of its project.** `GET /api/v1/teams/{name}/tickets/{number}` gives the whole sheet, and `.../pictures/{proof}` a picture that was shown. The address of the repository
comes from the agents of that project, and nobody can name another one. So both are open to a phone, for reading only: a lost phone shows the tickets of the projects that are here, and not each
repository that the connected account can reach. The page asks the same way. The ticket has an address of its own on the page too, `/app/?project=shop#/ticket/7`.

**12. The clock of a Git server is not ours.** It counts whole seconds and can be minutes off. So what is done here Agenity says in the log itself, after all that the log has of the ticket, and what
it finds different at the server later stands after that too. Otherwise "it does not work" could sort before the proof that it takes back, and the ticket would stay proven.

## How big a ticket is: poker

The one who wants a ticket and who gives it out says today how big it is. That is one voice, and one that has a reason to see it small. Points are what all charts count, so they need more than
that, and it must not cost what the work costs.

**13. Two say it, and do not see each other.** When a ticket says how it is proven and has no size, Agenity asks two fresh agents, of two makers where two are connected. Each has one question: *how much
changes*, or *which proven ticket is just smaller and which just bigger*. They answer with a card, 1 2 3 5 8 13 or `?`, and one sentence why.

- The two cards are at most one step apart: the higher one is the size.
- They are further apart: that is the only time when there is a talk. A third agent sits down, with the question *what can go wrong*. All three read the two reasons, without who said them and which card
  stood there, and say it once more, again without seeing each other. The middle card is the size. There is no third round.
- `?` is the highest card. When it comes out, or a 13, the ticket has no size and goes back with what is missing: it is not understood, or it is several.

We looked at our own poker of December, 185 tickets with three seats each: the first two were at most one step apart in 183 of them, and what counts here was the card in the middle of three in 165 and one
step above it in 18. So a third voice in each hand costs half as much again, and changes little.

**14. The daemon holds the cards.** A seat is an agent that can do nothing. It is held as Agenity itself is ([0019](0019-agenity-itself.md)), and to no tool at all: it has no file, no shell, no web and nothing of
Agenity. What it is asked is its message, and its cards are the last words of its turn. It runs in an empty folder, stands in no list of agents, nobody can write to it, and it ends when the hand is over. What it reads about a
ticket is the title, the type, the text and when it is proven. A size that stands there already, labels and comments are left out, and nothing says whether somebody else has voted. A card that does not exist is an error, and is not
rounded: it is asked once more. Until all are in or the time is over the cards are in the memory of the daemon alone. If it ends meanwhile, the hand is dealt anew.

**15. The daemon looks into the code, and the model judges.** Agenity keeps a copy of each repository to answer questions from ([0036](0036-what-a-project-knows.md)). There it looks for the words of the ticket, and names up to four files that have
most of them, with their lines. For up to eight tickets that are proven it says what they changed in the end, in files and lines. Those are the measure: one of each size where there is one. A project without proven tickets
goes by a scale in words that Agenity brings. Where the copy cannot be read the packet says so.

**16. Nobody waits for it, and it never takes from the work.** All kinds of tickets are voted on, each the same way. An incident is repaired first, and gets its size from one voice when it works again. Work can begin on a ticket without a
size, and it counts as a middle one until then. Up to ten tickets go into one packet, one minute after the last change of their text. The two have four minutes, then the cards that are there count, and it says who was missing. Only a
subscription is asked that is less than 60 per cent full. When poker has used more than a million tokens in a week, and more than five per cent of all tokens of that week, only one is asked. Where only one subscription is connected there is
one voice, and the page says so.

**17. Whoever has it built does not say how big it is.** Points that an agent gives a ticket are not taken while others can vote, or when they have voted, and it hears why. They are taken with a reason that stands in a comment then: the
person has said so, or something else is asked for now. Where nobody can sit, the points of the one who leads count as before.

**18. The word of the person counts, always.** They choose a card in the ticket, 1 to 8. When they do that before the others, nobody is asked. When they do it afterwards, the cards of the others stay beside it with their reasons. A size that comes from the
person while the others think wins too. A ticket that is proven keeps its size, because its points have been counted. A phone shows all of it and changes nothing (see 11).

**19. What came out is kept, and measured.** The size is the label at the Git server, as before. The cards with question and model are in the log (`ticket.voted`), and the sentences in the comment that it names. The sheet of the ticket shows each
card with its reason. When the ticket is proven, it says what it was like in the end: of the sizes that are proven here, the one whose tickets used about as many tokens to build. That needs three other proven tickets of two sizes. The size itself
does not change by that. After a hundred tickets we look whether the second voice changes anything.

## Four hours by the clock: sprints

A project of agents has no evening on which somebody looks at what came out, and no week at whose end one says what was promised. A sprint gives it both: a promise that is kept or not, and a moment at which one thing
can be done in another way. It must cost the work nothing.

**20. A sprint is a stretch of the clock. It starts nothing, stops nothing, and nothing waits for it.** It lasts four hours, and ends when the clock of the project says 0, 4, 8, 12, 16 or 20. What is not proven by then
goes on whole, and belongs to the next one. On the day on which the clocks change one of them is an hour longer or shorter. A sprint begins when at least eight tickets are open and somebody works at one of them. One that runs is
not broken off when there are fewer. When the work begins between two of those hours, so does the sprint, and one that would last less than half its time goes on until the end after that. While nobody works there is none.

**21. The log has the beginning with the promise, and the end. All else is counted from it.** `sprint.opened` names the tickets that are promised, the goal, and when it ends. `sprint.closed` says that it has ended. Both have the time of
the clock and an ID that comes from the project and that time. An Agenity that was away when a sprint ended writes them when it is back, and they are the same. What was known at the end counts to that sprint, and what is
learned later counts to the one in which it is learned, as in the burn-down of the same hour. So its numbers stay, whoever asks for them and when. For hours in which Agenity was away all the time there is no sprint.

**22. The promise is measured, and not wished.** The first sprint promises nothing: it shows what four hours bring. After that a sprint promises four fifths of what the last three have brought in an hour, for its own hours: the fifth
is for what comes in. First what is in work, then what is ready, by the numbers of the tickets. The one who leads can choose other tickets of the same sum with `agenity.sprint`, in the first quarter of an hour, and none that is proven. Who
promises at the end promises what is there already.

**23. The goal of a sprint is one of its tickets.** Its title is the sentence, and its "proven when" says whether the goal is reached. A goal in words of its own would be one more text that nobody can check, and a program would call it reached.

**24. A sprint counts five things**, all in the points of the board: *promised*, and *kept* of it; *added*, that is a ticket on which somebody worked or that was proven, and that nobody had promised; *returned*, what was
proven before and does not work; and what it brought, by the four kinds of the lines (new, keep, repair, learn), with and without what came back. Half a ticket counts nothing. An urgent ticket needs nobody's yes: it is
worked on at once and stands there as added. What comes back counts in the sprint in which it comes back, and the one before keeps what it had.

**25. The end asks six questions, and Agenity answers five of them.** Is the goal reached? What was promised, and what was kept? What came in between? What came back? What held up most? That is where its tickets lay for the most hours without
anybody working at them: not begun, in review, or waiting for their proof. The sixth is for the one who leads: what do we do in another way? They are asked only when less was kept than promised or something came back, once, at the end of a step that they
end anyway. The answer is one ticket at most, best for a check that a program can run, else for a skill, last for a sentence in `AGENTS.md`. Agenity does not take a second one for the same sprint.

**26. The length can be chosen, and each project can do without.** Two hours, four, or a day; or no sprints. That is the word of the person, and stands in the log as `flow.chosen` with the time zone of their page. Until
they have said something, the clock is that of whoever looks at the project when its first sprint begins, and it stays so. It holds from then on: a sprint that runs ends at once when they are switched off, and by its own
clock when the length changes. Burn-down, points and the date of the end know nothing of sprints. After three sprints and twenty proven tickets of which it is known how long they took, the page says which length fits
what was measured here: the shortest one in which 85 of 100 tickets come from their beginning to their proof. A shorter one could not keep its promises. We do not compare what an hour brings with one length or the other:
that would need weeks of each, and the work is never the same.

## What we did not take

- **A label "proven" as the truth.** Whoever can write at the Git server could give it: all agents write there with the account of the person.
- **To open a ticket again that was closed without a proof.** The server closes tickets by itself when a pull request is merged, and two programs would work against each other.
- **To let the one who built it prove it when nobody else is there.** A small project then has the old "done" again. A helper with one question costs little, and the person can always look.
- **To refuse a helper that the one who built it has started.** In small projects there would be nobody else. The sheet says who was asked by whom.
- **To ask a model whether a proof is good.** It cannot see it either. What Agenity knows is who, when, the words, and what they show.
- **Three seats in each hand**, as our own design had it. See 13.
- **Seats that read the code themselves.** They would need a shell, and they read texts of strangers; Codex cannot be held to reading alone. And each of them would read the same files again. As it is, ten tickets with one talk among them send
  119,000 characters to the two makers, that is about 3,000 tokens for a ticket, and one ticket alone 36,000, about 9,000 tokens, most of which are Codex's own words. We counted that with the real programs of Codex and OpenCode and a
  stand-in for their models (`TestTwoMakersPlayPoker`), at four characters to a token. What a real model thinks before it answers is not in it.
- **To ask the one who will build it.** It has the reason to be careful that the one who leads has to be quick.
- **To let the talk go on until all agree.** Models agree when they are asked often enough, and that says nothing.
- **A table for the words.** They would stand in two places, and the ticket at the server is the one that others read.

## What follows

- **Agenity cannot know whether an agent has really looked.** It knows that it is another one, and keeps what that one shows. The walk that the program films itself comes later, and takes the place of the words.
- Two models of one maker can make the same mistake. That is why two makers come first, and why the page names the models.
- Agenity cannot keep a model from knowing a public repository. In what it is given there is no size and no card.
- Each ticket needs a second look, by another agent or by the person. That costs tokens, and they are booked as `proof`.
- An agent that writes past Agenity can change the words of a ticket at the server, also "Proven when". It cannot prove by that.
- A project whose lead forgets the proof shows a growing column "Waits for proof" and no progress. That is the truth, and since [0057](0057-somebody-is-asked-whether-it-works.md) not the end of it: Agenity asks in the place of the lead.
