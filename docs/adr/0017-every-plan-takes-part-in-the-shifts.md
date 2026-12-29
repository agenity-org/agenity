# 0017: Every plan takes part in the shifts

Accepted, 29 December 2026. It extends [0010](0010-a-shift-hands-over-by-ticket-and-note.md).

## Context

Agents hand over to another Claude subscription when theirs is nearly used up. Other makers sell
plans of the same kind: a limit for five hours and one for the week. Agents on such a plan ran into
the limit, and nobody went on. An agent on Claude could go on elsewhere only as a helper, and only
where a person had approved that program before.

## Decision

**One list of subscriptions.** A plan of another maker stands beside those of Claude, with a meter,
with what it is for, and with the same rules for when to hand over. What a hand-over needs lies in the
commits, the tickets and the note, so it does not matter which program goes on.

**The register says who has a plan.** A source of models has `plan: {ask, form}`: the address where its
maker says how full the plan is, and the form of the answer. `internal/quota` turns each form into
limits (one strategy for each form, an anti-corruption layer against the makers). A maker with a known
form is a few lines in a file. There are two so far: the GLM Coding Plan and Kimi Code.

**Who goes on, in this order:**

1. another subscription of the same maker: there the same model goes on
2. one of another maker, with the best model there that fits the work
3. nobody: the agents pause until their subscription is fresh again

A lead goes only to a model that is marked for leads, or that reached 90 per cent when it was measured
as one. Else a person can say that a plan is for leads. A helper gets the best measured model, and where
nobody measured one, the first that is not there for leads. Skills come in the size for that model
([0016](0016-skills-are-measured-by-model.md)).

**When a maker is asked.** Every five minutes while agents work on its plan, every minute from 75 per
cent on, before an agent goes there, and when it refuses a call. When it refuses calls and does not say
how full it is, the plan counts as full for a quarter of an hour. A key that is not accepted is said to
the person when they enter it.

**The key** goes to the address in the register and nowhere else. Redirects are not followed, and no
message has the key in it. OpenCode never sees it: its calls go through the daemon
([0003](0003-a-lead-decides-a-person-approves-once.md)).

## Consequences

- A plan that a person also uses elsewhere is seen as full, unlike a Claude subscription on which no
  agent works.
- Programs that sign in at their maker themselves, such as Gemini CLI, have no meter here. For them
  the way of 0010 stays: a helper goes there when a person approved that program.
- The forms were read on the makers' pages and in their own programs, and are tested against these
  examples. Nobody has run them with a real plan yet.
