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
| A ticket of which nobody knows who built it | an agent cannot prove it before that is known. The person can |

**3. The proof is written before the work.** "Proven when: ..." is a line in the text of the ticket (`proven_when` of `agenity.write_ticket`). Once the work has begun, the one who builds it does
not change that line any more.

**4. Each type of ticket has its own rule** (`internal/ledger/proof.go`): what has to be true, and what whoever proves it has to show. A story needs something that others can look at: a
picture, an address or what the program printed. A bug names the check that holds it from now on. A chore is proven one day after it is in, when everything still works. "It works"
alone is refused.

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

## What we did not take

- **A label "proven" as the truth.** Whoever can write at the Git server could give it: all agents write there with the account of the person.
- **To open a ticket again that was closed without a proof.** The server closes tickets by itself when a pull request is merged, and two programs would work against each other.
- **To let the one who built it prove it when nobody else is there.** A small project then has the old "done" again. A helper with one question costs little, and the person can always look.
- **To refuse a helper that the one who built it has started.** In small projects there would be nobody else. The sheet says who was asked by whom.
- **To ask a model whether a proof is good.** It cannot see it either. What Agenity knows is who, when, the words, and what they show.
- **A table for the words.** They would stand in two places, and the ticket at the server is the one that others read.

## What follows

- **Agenity cannot know whether an agent has really looked.** It knows that it is another one, and keeps what that one shows. The walk that the program films itself comes later, and takes the place of the words.
- Each ticket needs a second look, by another agent or by the person. That costs tokens, and they are booked as `proof`.
- An agent that writes past Agenity can change the words of a ticket at the server, also "Proven when". It cannot prove by that.
- A project whose lead forgets the proof shows a growing column "Waits for proof" and no progress. That is the truth.
