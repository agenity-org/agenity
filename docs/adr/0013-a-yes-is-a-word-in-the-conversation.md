# 0013: A yes is a word in the conversation

- Status: accepted, 29 December 2026. It changes points 2 and 3 of [0003](0003-a-lead-decides-a-person-approves-once.md). Since
  [0028](0028-a-lead-decides-and-goes-on.md) point 2 holds only for whoever wants to be asked first, and for what goes beyond a limit
- Patterns: policy apart from judgement; a guard at the trust boundary; graceful degradation

## The problem

A lead could start nobody before the person had pressed a button under its plan, also for the smallest work. A person who wrote "yes, go" in
the conversation believed that they had agreed. The lead believed it too, and every start was refused. The log of the daemon said "OK" to
each of these calls, because a tool that says no is a good answer of the protocol.

## The decision

**1. Small work needs no yes.** Up to three helpers at the same time a lead starts without asking.

**2. For bigger work the lead asks in the conversation.** It notes its plan with `agenity.propose_plan`, tells the person the same in two or
three sentences and ends its turn. Their answer is a message like every other one, written or spoken. The lead notes it with
`agenity.plan_answered` and the person's own words, which the list of events keeps. The page shows the plan, and nothing is approved there.

**3. What the answer means is the judgement of the lead; that there is one is not.** The daemon notes when the person has written to the lead,
in the conversation or in its terminal. A yes counts only when that was after the plan was proposed, so an agent that has heard nothing
cannot have one, and a yes to one plan is none to the next. It never gives more money than the plan has named.

**4. One number stands above every plan:** how many helpers one lead may have at the same time. The person sets it in the settings, and no
word of an agent changes it. It is 5 until then.

**5. The programs and models of a plan are what the lead has in mind, not a limit.** It may take another one when the work shows that it
fits better. The number of helpers and the money are the limits.

**6. A tool that says no is written into the log with its reason,** and a start that was refused into the list of events.

## What follows

- A lead can take a "maybe" for a yes. The person sees in the conversation what it does and can stop it at any time, and the money of a plan
  still holds in the daemon. Where models are paid by use, a wrong yes can cost up to the sum that the plan names.
- A message of somebody from another Agenity is no word of the person here, and no yes.
- Rejected: a yes that the daemon reads out of the message itself (words in every language, and "yes, but" is none); a button beside the
  conversation (two ways to say one thing, and the one that people use did not count).
