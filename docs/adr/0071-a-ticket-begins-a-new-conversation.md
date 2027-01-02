# 0071: An agent begins a new conversation for every ticket

- Status: accepted, 1 January 2027. It adds to [0030](0030-each-push-is-checked-in-a-round.md) (what follows a red round), to
  [0032](0032-one-log-and-the-rules-of-counting.md) (one more kind of event) and to [0069](0069-what-an-agent-did-stays.md) (an agent can have several conversations)
- Patterns: an effectively-once change of conversation (one change of one row, and what follows has a stable ID); an idempotent hand-over of the page; at least
  once with a note where the program itself fetches its messages; the old conversation as the way back until the new one works
- Builds on: the shifts (`internal/runtime/shifts.go`: a page instead of a conversation, a new conversation that has to prove itself),
  [0070](0070-a-ticket-does-not-go-round-in-circles.md) (the count of red rounds)

## The problem

A program gives its model the whole conversation at each step. An agent that does one ticket after the other in one conversation pays for all earlier ones
at each step of the next. Measured with the scripted agent on OpenCode, 4,000 words of work at each ticket, a page as long as one may be:

| Characters in its conversation when it begins | in one conversation | with this record |
|---|---|---|
| with its second ticket | 35,060 | 6,123 |
| with its fifth ticket | 140,240 | 6,123 |

`TestWhatANextTicketReadsAgain` measures it, and says so when it is more than two pages.

## The decision

**1. The giving of a ticket is the reason.** An agent that had a ticket before, or has talked about something else for more than two turns or twelve calls of its
model, begins a new conversation for the next one. One that has done nothing keeps its empty conversation. The same happens when the ticket of its
conversation comes back for the second time: from the lead or the person, or with the second red round in a row. The first repair stays where the work was done.

**2. One ticket after the other.** A second ticket waits until the first is handed in or closed. `agenity.write_ticket` tells whoever gives it, and no message is needed.
An agent that takes up a waiting ticket by itself (`column: in-progress`) has decided that, and stays in its conversation.

**3. Never in the middle of a turn.** It begins when the agent has nothing to do. Who leads others, Agenity itself and the seats never begin anew here. An agent that a person
has started, one on trial, and a lead without agents begin anew only between two tickets. None does while a person talks with it: within five minutes of their last
word, or while it owes them an answer. A ticket that is given then goes into the conversation as it is, and one that waits already waits on.

**4. One page of at most 6,000 characters is its first message:** the ticket with its proof, how it is handed in, what was said when it came back, what it needs and how that ended (from the log), the
files of the project that it names, where the rules stand, and the lessons that fit. What the page cannot hold it names with the tool that has it, and
`agenity.look_back` finds what the agent did before. What others wrote is marked as theirs.

**5. Messages of others follow the page.** What comes from the lead, a colleague or a person while the agent begins anew, and what it was given and had not read, waits
in its row, in its order, and goes out after the page. Only what a person writes to an agent in the middle of a turn goes there at once.

**6. It is the same agent.** Its ID, name, tile, history, container, files and place in the log stay. The tile says "Began anew for ticket 12.", and the log has
`work.anew` with the ticket, both conversations and the tokens of the one before. What it used until its program ended is counted for the ticket before, all after that
for the next one, and nothing twice. When it goes right on with the next ticket before its new conversation begins, that counts for the next one from the moment that the ticket
before is proven, or that the next one is moved to work.

**7. When it cannot begin anew, it goes on as it was.** Its program does not start, it takes no message within ten minutes, its work cannot be kept: the agent goes back to the
conversation before, gets the page there, and the person and the log are told. So there is never an agent without its ticket. A new conversation works when its
model has answered, or its program runs for a minute; in a container that is counted from the time when the program runs there.

## An Agenity that ends in between

The program ends first, then the row changes in one step. Before that step the next Agenity finds the old conversation and a ticket that waits, and begins anew. After it the next one finds
the new conversation and the page, which lies in the row until the conversation works. The page has one ID. A program that is spoken with takes an ID once.
One that fetches its messages reads in front of it that it may have had this page. An agent that was in the middle of something when Agenity ended is
first told to go on with that.

## What an agent has asked

Here nothing has to move: the agent keeps its ID. Where another row takes its place, in a container of its own or on the next subscription, the
list of questions and whoever waits for an answer follow in the same change, and once more at each start (`internal/foryou`, `GoesOn`).

## Where it lies

`internal/runtime/anew.go` holds the rule, the change and what waits; `about` in the row of the agent says which ticket its conversation is about. `internal/mcpserver/page.go`
writes the page. There is no new table. A row from before the update counts as in the middle of its newest ticket, and nothing changes for that one.

## What was not chosen

- **A new agent for each ticket.** It would need a new name, folder and sign-in, and the history and the tile would begin anew with it.
- **A summary that the agent writes.** It costs one more reading of all that is to be left behind. The ticket, the log and the lessons have what the next one needs.
- **A limit on the length of a conversation.** It would cut in the middle of a ticket, where the agent needs what it has read.

## Consequences

- What an agent learned at one ticket and wrote nowhere is not in its next conversation. It finds it with `agenity.look_back`, and a lesson is there for everybody.
- To begin costs the start of a program, and in a container of its own the time in which its files arrive.
- The conversation of a lead grows as before.
