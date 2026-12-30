# 0003: A lead decides, a person approves once

- Status: accepted, 27 December 2026. Points 2 and 3 are changed by [0013](0013-a-yes-is-a-word-in-the-conversation.md) and
  [0028](0028-a-lead-decides-and-goes-on.md), which also ends the questions of point 7, and the fixed teams of point 1 are gone with
  [0014](0014-roles-are-not-agents.md)
- Patterns: orchestration by one agent; policy apart from judgement; a reverse proxy that holds the key (gateway);
  reservation under one lock; graceful degradation

## The problem

A person had to choose a team before they knew the work: Solo, Pair, Scrum, each with fixed roles, and for each role a program and a
model. The work decides that better. An agent can read the repository and the issues, but it could not see which programs, models and
accounts are there, it could not say what it wants to do, and nothing held it back if it started too many others.

## The decision

**1. One agent gets a goal, not a task.** It is the lead. It reads what is there (`agenity.choices`: programs, models with price and
measured results, places; never a key), cuts the work into pieces and proposes a plan with `agenity.propose_plan`: how it goes about it,
which kinds of helpers, how many at the same time, how much money. The fixed teams stay for whoever wants them.

**2. A person says yes once, to limits and not to steps.** They can lower or raise both numbers, ask for a change, or say no. Before the
yes, nobody below the lead starts. After it, the lead starts and stops helpers without asking, within the plan. The answer names the plan
that the person read: when the lead proposed another one meanwhile, it does not count, and the page asks to read again.

**3. The daemon holds the limits, not the briefing.** The check runs in `reserve`, under the lock that also makes the place of a new
agent, so that two starts at the same moment cannot both take the last one. It counts everyone below the lead: a helper that starts
helpers of its own uses the same plan. A new proposal leaves the approved one in force until it is answered.

**4. The key of a model stays in the daemon.** An agent of a program that takes any source of models (today OpenCode) calls its model at
the daemon, with its own credential. The daemon lets only model calls through, and only for the model with which the agent was started. It
puts in the key, counts the tokens and the price for the agent and for each one above it, and refuses the next call when one of them has
used its money. So a sum holds for a whole tree of agents, and no agent can lose or leak a key that it does not have.

**5. When the money is used up, the person hears it, not the agent.** The agent cannot even ask, because asking needs its model. The
dashboard says it and offers more. With more money the agent hears that it can go on.

**6. The state stands outside of the agents:** in the issues, the branches and the notes. A lead can be started again and goes on from
there; the daemon keeps the goal, the plan and what was used.

**7. It begins as a conversation, not with a form** (added 28 December 2026). In the first version the goal was one more card beside the fixed
teams, and the person still went through the steps of a form before an agent said a word. Now the first screen asks what they want to get
done, and the message goes to the lead. The lead asks what is open, at most three questions with a suggestion for each, and the plan
names the goal as both see it by then. What the lead runs on has a default: the model that the register names for it (`leads: true`)
among those with an account, else the one that did best at leading. The lead stays when the work is done, and the next goal goes to it
in the same conversation. The fixed teams stay behind a link.

## What follows

- The counted money is the price in the register times the tokens that the provider reports. It is not the provider's bill. A model
  without a price in the register counts as used calls without a sum, and no limit in dollars can stop it.
- Calls that are under way when the limit is reached still end and are counted, so the sum can go over the limit by those, at most 32 for
  each agent. A helper that is stopped during a call is paid for by those above it.
- When a person removes the lead, its limits do not go with it. Its helpers stay, start nobody any more, and ask the person before they use
  more money.
- Programs that know only their maker's own address do not go through the daemon. Their use is not counted, and the limit in dollars does
  not hold for them; the number of helpers does. The plan names them to the person, and shows no sum when nothing in it is counted.
- Rejected: a planner in the daemon (a second, worse agent, with rules in code); a yes for each start (the person becomes the
  bottleneck of the work); limits only in the briefing (a model can forget or misread them); a queue of its own for the pieces (Git
  and issues have it already, and people can read them there).

## How it was tried

- With the real OpenCode and the real Claude Code and a stand-in for the model: goal, plan, yes, a helper with a credential of its own, its
  work, its end, and the report to the person. OpenCode also in containers of podman and Docker, where neither agent could read the key.
- With a real model (DeepSeek V4.1 Flash) in a pretended repository, where no command was really run: three goals. For a typing error and
  for a slow page it proposed to work alone. For two new downloads and a manual it proposed three kinds of helpers and gave them separate
  copies of the repository; when a helper said "done" and had made nothing, it saw that, asked again, and took the piece over.
- Not tried yet: a real model that leads real helpers on real work.
