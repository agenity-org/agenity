# 0010: A shift hands over by ticket and note

- Status: accepted, 28 December 2026
- Patterns: saga driven by a loop that looks at the saved state again and again; lease with a number that only grows, checked by the ID of the agent; single writer; idempotent steps

## The problem

A person can connect several subscriptions, and an agent stays on its own ([0005](0005-only-claude-code-signs-in-to-claude.md), point 5). When
the limit of one was reached, all its agents stood still for hours while the next subscription was empty. To move the conversation to it would
cost most of what is to be saved: a new subscription has none of it in its cache, so the first answer reads all of it again.

## The decision

**1. Another agent goes on, and reads what is written down.** After each step an agent makes a commit and brings its ticket up to date: what is
done, what comes next, what was decided and why, what did not work, how to check it. For the hand-over it adds a note of at most one page. No
sign-in moves, and no conversation is moved, resumed or shortened. The old one stays where it is, and the next agent can look for a few words
in it (`agenity.look_back`).

**2. How full a subscription is says Claude Code itself.** It gives those numbers to its status line after each answer. Agenity puts a
command there which notes the four numbers in a link that leads nowhere, and then runs the person's own status line. The daemon asks nobody.
Without a note there is the refusal at the limit, with its time.

**3. When: never below 90 per cent, and then at the last safe moment.** One function decides (`internal/runtime/shift_when.go`): how fast the last
ten minutes were, against one and a half times the longest of the last five hand-overs. When the subscription is fresh again before it is used up, or before
a hand-over is done, nothing happens. The limit of five hours and that of the week both count.

**4. The helpers first, the lead last.** A helper finishes its piece, or commits and writes its note. Then a new agent has its place: name, folder,
branch, ticket. The next lead starts beside the old one, reads, asks it, and calls `agenity.take_over`.

**5. That call is one change of the table of the agents.** Before it the old one leads, after it the new one, with the next number (`Plan.Term`).
So a daemon that is killed at any moment finds one lead. The new one gets the name too, and with it the chat, the messages and
the teams. What the old one still wants to do as the lead is refused, because its right belongs to its ID. It answers the new one for ten minutes.

**6. Only the person's own subscriptions,** the one with the most room first. The person can say that one is for leads or for helpers. A helper
can also go to the subscription of another maker, when the plan that the person approved names its program. When nothing has room, the agents pause and go on at
the reset, and the person hears it once.

**7. All subscriptions are one pool, unless the person says that one is by itself** ("only what I start on it"). In the pool a new helper gets the
subscription of the agent that starts it, as long as that one is for helpers and has room, and otherwise the one with the most room. An agent of
another program has none, so the nearest one above it that has one counts. On one that is by itself only the agents run that the person starts there,
and those that they start. It takes part in no shift, on neither side: its agents pause until it is fresh again. When the person removes it,
they wait for the person and get no other one by themselves. An agent that the person starts without picking a subscription gets it last.

**8. A person can begin it for one agent, and name the target** (added on 30 December 2026, "Continue with ..."). The target is a model of one
subscription, or one that costs per use, with the program that it needs. The course is the same: note, new agent in the same place, or a next lead beside the old
one. Three things differ. The choice stays with the agent, until the person takes it away ("As its role says"). Nothing is tried instead of it: a person is there, who can choose again. And there is a
way back, because the person did not ask for an agent that is gone: until the new one works, its row keeps what the one before it ran, with
its conversation, and one change of that row lets it go on where it stopped.

## What follows

- With the stand-in for Claude Code the next lead reads 4,936 characters for a hand-over, with the rules for a lead, and at most 7,789 with the longest
  note. The conversation of the one before had 837,153. The tickets that it reads come on top.
- What is in no ticket, no commit and no note is lost for the next agent, unless it looks for it. The briefings say so.
- An agent can write a wrong number into its note. Then a hand-over comes too early or too late, and nothing worse.
- An agent that has been still for half an hour is left alone: to ask it for a note would send its whole conversation once more.
- Claude Code gives these numbers only for the plans Pro and Max, and not while the settings switch all hooks off.
- Not chosen: the hand-over between two agents that is there already (`Handoff`) copies the conversation, which is what costs.

The whole course was tried with the real Claude Code in containers (podman and docker), two made-up subscriptions and a stand-in for Anthropic's
servers: Claude Code itself says how full a subscription is, the helper changes after 7 seconds and the lead after 14, the person writes on in
the same conversation, and no piece is done twice. Not tried with real subscriptions. Source: [Claude Code, status line](https://code.claude.com/docs/en/statusline).
