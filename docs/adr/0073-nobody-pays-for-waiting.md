# 0073: Nobody pays for waiting

- Status: accepted, 1 January 2027. It adds to [0071](0071-a-ticket-begins-a-new-conversation.md) (what the lead hears of a helper with several tickets)
- Patterns: a one-shot subscription (who waits stands in the row of the agent, and is taken out when it has heard); a transactional outbox (the end and the
  message are one change of the rows) with a stable ID, so at least once on the way and effectively once in the conversation; a long poll for a look; a circuit
  breaker for a turn that goes on looking
- Builds on: the turns that Agenity knows of every program ([0041](0041-agenity-talks-with-a-program-and-does-not-read-its-screen.md)), the brake on small talk between agents
  (`internal/mcpserver/small_talk.go`), and who a person talks with ([0065](0065-the-inbox-holds-what-needs-a-person.md))

## The problem

A program gives its model the whole conversation at each step, and a look at another agent is a step. A lead that waits for a helper and looks whether it is done
pays for its whole conversation each time. Measured on one lead: 106 looks in one turn, six minutes, 9.9 million tokens read, 5 dollars. The helper needed 1.7
million for the work itself. The scripted lead with one helper, one turn and 100 looks (`TestALeadThatLooksAHundredTimes`):

| It looks with | characters of the answers | with what its model reads again | looks with this record | characters | with what is read again |
|---|---|---|---|---|---|
| `agenity.peer_status` | 230,691 | 11,649,835 | 6 | 4,996 | 26,239 |
| `agenity.read_pane` | 280,900 | 14,185,450 | 6 | 6,000 | 31,761 |
| `agenity.get_peer_card` | 22,500 | 1,136,250 | 6 | 832 | 3,337 |
| `agenity.list` | 31,600 | 1,595,800 | 6 | 1,046 | 4,418 |

That counts only the answers. What was in the conversation before comes to each look.

## The decision

**1. Whoever gave work hears how it ends.** That is who wrote to the agent in this turn, and when nobody did, who started it or gave it a ticket. When it ends its turn
and has written them nothing, Agenity writes one message: who, how its ticket stands, its last words (300 characters), and what they can do. Once for each end, and
not when nothing has come to it since the last one. Those who end within a few seconds are one message. A person is never written to by this.

**2. A ticket that is not handed in is said to the one that holds it.** It wrote to its lead and ended its turn with the ticket in its hands: then it hears itself how
it is handed in, in the words of its page, once. When its next turn ends the same way, whoever gave it the work hears that, once. What the Board shows as handed in counts.

**3. What is no end.** It begins anew for its next ticket, it waits for helpers of its own, something that it tries still runs, its account rests, or a person talks with
it. Then nobody is told, or only when that is over.

**4. What ends in another way is told too.** It has not begun within ten minutes, its program does not come back, a person or another agent has stopped it, or it
waits for an answer of the person. Who has stopped it itself hears nothing.

**5. The first looks are free, waiting is not.** Two looks at the same agent in one turn are answered as they are, and the first one with each tool. From the third within ten
minutes on, a look waits up to 25 seconds for something new: a turn of that agent began or ended, its tickets moved, or it wrote to whoever looks. Then the whole answer comes. Else it is two sentences:
"Nothing new. End your turn now: you hear it when ben is done or asks." No lock is held, and the wait ends with the turn of whoever looks.

**6. The sixth such look ends the turn**, as "Interrupt" on the page does, and only when whoever looks hears by itself how the work ends. The next message says why. It never
happens to an agent with which a person talks, nor to Agenity itself. When the program does not stop, nothing else is tried.

**7. The lead is told once how it works:** when all is given out it ends its turn, and before it says that something is finished it looks at the Board.

The log of the daemon says with each held look how many were held and how many turns were ended since it runs.

**After a new start of Agenity a lead hears how its agents came back only where that is news:** one of them goes on with something, did not come back as it was, or has a new
folder, or the lead itself has lost its conversation or its folder (`isOtherLocked` in `goes_on.go`). Where nobody was in the middle of anything nobody has a turn.

## An Agenity that ends in between

The row of the agent says that its turn has ended and nobody was told. One change takes that out and puts the message into the rows of those who wait. From there it goes to
them under one ID, as soon as they can read. A program that is spoken with takes an ID once. One that fetches its messages reads in front of it that it may
have had it. When Agenity ends before the first change and the agent has answered nobody, the next one tells it to go on, and the end of that turn is what is told.

## Where it lies

`internal/runtime/nobody_waits.go` holds who hears what, and `promise` in the row of the agent is its state. `internal/mcpserver/looks.go` holds the looks; they are counted
in memory, and begin at nought with each start. There is no new table, no page and no switch.

## What was not chosen

- **A tool that waits until somebody is done.** It would keep a turn open for hours, and a program ends a tool call long before that.
- **No answer at all from the third look on.** A lead has honest reasons to look twice, and something new has to reach it at once.
- **A limit on all calls of a turn.** It would stop the work of whoever reads much.

## Consequences

- A lead hears a few seconds later than it could see it.
- The looks that are held and the turn that is ended count for an agent over all others at which it looks, so one that looks at two in turn gains nothing by that.
- Agenity itself has none of the tools that start an agent or look at one. It reads of the work as before, and its turn is never ended.
