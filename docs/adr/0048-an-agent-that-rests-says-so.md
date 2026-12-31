# 0048: An agent that cannot go on says why, everywhere the same

- Status: accepted, 31 December 2026
- Patterns: a derived state in place of a stored flag; one source of truth, read by every view; a held delivery with a wake-up (an agent is told at least once, and only when its model would answer)
- Builds on: [0010](0010-a-shift-hands-over-by-ticket-and-note.md) (agents that pause until their subscription is fresh), [0028](0028-a-lead-decides-and-goes-on.md) (money for a day, money of a plan), [0031](0031-each-kind-of-message-has-its-own-way.md) (Home)

## The problem

A source of models had a limit for the day, and it was used up. The daemon refused each call of the lead, and its terminal said so. Home said
"Nothing waits for you. The team goes on." and "At work 1", and the conversation showed "Working on it" for 20 minutes. Two causes:

- `Halt`, the reason why an agent does not answer, came only from its subscription. That the daemon itself refuses the calls, because the
  money is used up, stood in the text of an error and nowhere else.
- Who is at work was read from the screen alone. A refused agent prints the refusal, and each message that is typed again prints it once
  more. So it looked busy just because it could not work.

## The decision

**1. One reason, worked out when somebody asks.** `Halt` gets two kinds: `day` (all that a source may cost in a day is used up, with its name and
the time when the next day begins) and `money` (the money of this agent, or of the one above it, is used up). `usedUpLocked` works it out with the
same sums with which the gate refuses the call. It is not stored: when the day turns, when a person gives money or chooses another model, the
reason is gone with the next look, in every view at once.

**2. A refused agent is not at work.** Whoever has a `Halt` counts as resting, whatever its screen does. Home, the list of conversations, State
and Agenity itself ask the same function. An agent that pauses because its subscription is nearly used up still finishes its step, and
counts as at work until that is over.

**3. The daemon gives the reason and the time, the page writes the sentence** (`why` in `web/src/words/state.js`), because only the page
knows the clock of the person. The reason comes with each agent (`rest`) and with Home (`rest`, `all_rest`), from `whyNot` in `alone.go` each
time. Home, Team, State and the conversation show this one sentence and one thing to do. Agents with the same reason share a sentence.

**4. A message to such an agent is kept and not typed.** Its program would send it to a model that refuses. The message stands in the
row of the agent as unread. When the reason is over, the agent gets one message that says so and names what it has not read, within ten seconds and by
the way of every other message. That it is owed this word (`owed`: it was refused, or somebody wrote to it meanwhile) stands in its row, so a restart
does not lose it. It says only who has to be told, never why somebody rests. When a person has the agent go on with another model, the new one hears of what was said since the last answer, as at every such change.

## What was decided against

- **To read the refusal from the screen of the program.** Each program writes it in its own way, and in the next version in another one.
- **A flag that the gate sets and a timer clears.** It would be wrong after a restart, after new money and after another model, each time until something happens to clear it.
- **To type the message anyway and repeat it later.** The program shows an error for each, and some of them repeat it on their own. This is what made the agent look busy.
- **A message or a call to the phone.** What ends by itself needs nobody. It stands on the page once, where one looks for it, and goes by itself.

## What it does not do

The limit of a day belongs to whoever set up this Agenity (`usd_per_day` in the register), so the page offers another model and not a higher
limit. The money of an agent can be raised on the page, as before.
