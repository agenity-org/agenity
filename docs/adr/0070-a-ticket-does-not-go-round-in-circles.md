# 0070: A ticket does not go round in circles, and one that uses far more than usual is seen

- Status: accepted, 1 January 2027. The second word of point 3 is the person's only where they want that ([0098](0098-nobody-waits-for-a-yes-by-default.md)). It adds to [0030](0030-each-push-is-checked-in-a-round.md) (what follows a red round) and to
  [0032](0032-one-log-and-the-rules-of-counting.md) (one more kind of event)
- Patterns: a circuit breaker for each ticket (it opens after three red rounds, a word half closes it for two more, a green round closes it); a message to
  an agent at most once (noted, then told); a question to a person at least once, with a key that makes it one question; numbers derived from the one log
- Builds on: [0030](0030-each-push-is-checked-in-a-round.md) (rounds), [0032](0032-one-log-and-the-rules-of-counting.md) (tokens for each ticket),
  [0065](0065-the-inbox-holds-what-needs-a-person.md) (the Inbox)

## The problem

An agent whose push is red repairs it and pushes again, and each of these rounds reads the same code once more. When it does not see the cause, more of
the same does not help, and it costs more each time. That a helper gets its work back at most twice stood in the briefing of the lead. A text is no brake:
the daemon counts the rounds and the tokens anyway, so the daemon holds the rule.

## The decision

**1. After the third red round in a row a ticket stands still.** It is counted for the ticket, whatever the branch: a new branch does not begin at zero.
A push that names several tickets counts for the first one, and one that names none for its branch. A round that nobody could run and one that a newer push
ended say nothing about the work and do not count. A green one ends the count.

**2. Whoever leads decides, and hears what stopped each of the three.** The agent is told to stop. The lead hears it once, with the first error of each
round, and has three ways: cut the ticket smaller, give it to another agent or model (`agenity.write_ticket` with `agent`), or let it go on (the same tool
with `go_on`, which says what is different now). The reason stands in the ticket with the name of who gave it. A yes of the lead to a change of the checks is such a word too
([0049](0049-no-agent-weakens-its-own-judge.md)). Nobody lets their own work go on.

**3. Each word gives two more rounds, and the second word is the person's.** When these are red too, the question lies in the Inbox, with the last errors and
the reason that was given before. The same holds where an agent leads itself, or where no lead is there: there is nobody else to ask. The person can always let
it go on, in the Inbox, with a move on the Board, or by checking a round once more.

**4. What is pushed meanwhile waits.** It keeps its place in the queue, is in nobody's way there, and no agent is told of it. The commit says why, and the ticket
says it once. When the ticket goes on, the newest commit of each branch is checked by itself.

**5. A ticket that uses three times as many tokens as usual is told to the lead, once.** Usual is the middle one of the proven tickets of the same size in the
same project, and at least five of them must be there: before that nobody knows what is usual, and nothing is said. All activities count. A ticket without a
size has nothing to be held against. The lead hears how much it is, what of it was repairing, and what was read again. At five times the same question lies in
the Inbox, once. Nothing is stopped for this reason: a ticket can be worth it, and work that is cut off in the middle is lost.

**6. The Board says it on the card, in one line:** how many red checks, and who decides.

## Where it lies

The count of a ticket lies with the rounds in `rounds.json` (`internal/delivery/circle.go`), so a start of the daemon changes nothing. That the lead or the
person has heard of the tokens is an event of the log, `tokens.costly` (`internal/ledger/costly.go`, `internal/board/costly.go`): it is written before
anybody hears of it. It is looked at when tokens are counted for a ticket, and at no other time. There is no new table.

## What was not chosen

- **To stop the agent.** It may have other work, and what it has in its folder is worth keeping. It is told, and what it pushes has no effect.
- **A limit that somebody sets.** One more number that nobody knows the right value of. Three and two are few enough to matter, and what is usual is measured.
- **To count the rounds from before.** They are in the state, but nobody was told then that they count. The count begins with the first round after the update.

## Consequences

- A ticket has at most three red rounds without a decision, and at most five without the person.
- When the main branch itself is broken, tickets can come to a stand for a reason that is not theirs. The lead reads the same error three times and lets them go
  on, or moves the cause into a ticket of its own.
- Somebody who pushes to a ticket that stands still gets no result until it goes on, also when the push is the repair. The sentence at the commit says so.
