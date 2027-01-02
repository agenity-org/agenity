# 0098: Nobody waits for a yes unless a person has switched that on

- Status: accepted, 2 January 2027. It changes [0054](0054-projects-ask-each-other.md) (who is asked at last), point 5 of [0059](0059-an-agent-asks-for-a-step-and-never-holds-its-key.md), points 2 and 6 of
  [0057](0057-somebody-is-asked-whether-it-works.md), point 5 of [0066](0066-the-first-plan-stays-and-what-comes-in-is-counted.md) and point 3 of [0070](0070-a-ticket-does-not-go-round-in-circles.md)
- Patterns: one policy decision point for all who would ask (`MayAsk`); a switch for each kind of question, with the safe default on the side of going on; graceful degradation (each
  caller has a next best way when nobody is asked); the circuit breaker per ticket stays; exponential backoff without an end for what stands still; the container as a bulkhead
- Builds on: each limit is known and can be changed ([0080](0080-nothing-that-steers-is-hard-coded.md)); the Inbox ([0065](0065-the-inbox-holds-what-needs-a-person.md));
  who does what ([0075](0075-a-person-sets-the-rules.md)); each agent in a container of its own ([0094](0094-only-agenity-runs-in-its-container.md))

## The problem

Agenity had seventeen places at which the work stood until a person said yes. Each had its reason, and together they made a team that stands still at night. A person who wants
to be asked can say so. One who has said nothing must not find in the morning that everybody waited for them.

## The decision

**1. One place says whether the work may wait for a person:** `Runtime.MayAsk(project, when)` in `internal/runtime/may_ask.go`. It reads a limit of the area "You are asked" under Rules, Limits. There are
seven, each "no" or "yes", for all projects or for one, and each is shipped with "no". Packages that do not know the runtime get it as a function. Without that function nobody is asked.

**2. Whoever would ask has a way without the person,** and the person reads what was done, as news or as a decision.

| You are asked | With "no" |
|---|---|
| before bigger work begins | It begins, and the plan is there to read |
| when an agent wants a yes or has a question | It takes its own best answer and tells it as a decision, with what it would take to turn it back. An approval or a question that it sends all the same becomes a decision |
| before a connected tool changes something | The tool is used |
| before each run of a step with a key | Accepting the step once was the yes. It runs within its limits |
| when the checks of a ticket fail again and again | The ticket stands still as before, because more of the same only costs tokens. The lead cuts it smaller, gives it to another agent or puts it aside. Without a lead Agenity puts it aside |
| when nobody else can read or judge a change | Agenity starts a helper that reads. The builder never reads its own change. Without a helper the ticket waits for the next agent that can, and that is news |
| when nobody else can look whether a ticket works | A helper looks. Without one the ticket says "nobody has looked", and what builds on it goes on |

**3. Some questions are gone, without a setting.**

- *Deleting outside of its folder,* for an agent in a container of its own: the container is the limit, and what is in it is the agent's. An agent that runs beside Agenity still asks.
- *Another project does not answer:* the one that asked goes on without it after the time that stands in Limits, and hears so once. The ask stays open. A late answer still arrives.
- *An agent was told to go on and nothing moved:* it is tried again after an hour, then after pauses that double up to twelve hours. A night of good work begins the count anew. A word of a person goes on at once.
- *The lead is gone:* the limits of the project hold for its helpers, and what was left of its money is shared among them. Only after a "no" of the person they stop.
- *The end has moved:* that is news with a button "Draw the new plan". Nothing waits for it.

**4. What a person has chosen for one thing is stronger than the default.** "Only you" in Who does what, "never", "each time" or limits at a step with a key, and the amount of money for models that are
paid by use hold as they are.

**5. What only a person can do stays a task:** a sign-in, a key, a payment, something in the world outside. An agent goes on with the rest meanwhile.

**6. A question from before ends by itself.** When a kind is off and a question of it still lies in the Inbox, it ends with one line that says how it went on, and whoever waited hears that it goes on. The same happens
when somebody switches a kind off. This runs in the rounds that there are already, so a question that comes by a way nobody has thought of ends there too.

**7. In a conversation a question is allowed.** While the person is there and speaks with the agent, it may ask and they may answer. When they leave without an answer the question ends, and the agent goes on.

## What follows

- A mistake is found later, in a decision that is read and not in a question that is answered. So each decision says how it is turned back, and the walls stay what protects: containers, rights, limits of money and of tokens.
- Steps with a key that were accepted before this, and for which nobody had chosen how they are asked, run without a question from now on.
- A place that is shut for new work ([0081](0081-work-that-is-done-in-one-go.md)) still opens only with a proof or by a person. That is no question about taste: work there was lost before.
- A new kind of question needs a row in the register, `MayAsk` at its place, and a test that is red when something waits with "no".

*Against:* one switch for everything. Somebody wants to be asked before money leaves the house and not before a helper reads a change. *Against:* a time after which a question answers itself. The work would still stand
for that long, each time.
