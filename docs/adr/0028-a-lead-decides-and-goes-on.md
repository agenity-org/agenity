# 0028: A lead decides and goes on

- Status: accepted, 30 December 2026. It changes point 7 of [0003](0003-a-lead-decides-a-person-approves-once.md) and point 2 of
  [0013](0013-a-yes-is-a-word-in-the-conversation.md)
- Patterns: policy apart from judgement (the lead decides, the daemon holds the limits); optimistic execution with a way back; a guard at
  the trust boundary; the smallest blast radius

## The problem

A person gave two leads a goal and said that the team decides everything itself. One lead asked two questions, proposed a plan and ended its
turn. Nothing happened until the person wrote that it must not wait. The other one asked which of three ways it should take. Both did what
their briefing said: ask at most three questions, then end your turn; bigger work needs the person's yes. A person who gives work away wants to
get an answer, not to give one.

## The decision

**1. A lead begins, and tells.** What the person left open it decides as is usual for such a work, tells them in the same message, and goes on in
the same turn. They change it at any time with a word. It asks only for what nobody but they can give (a right, a sign-in, a payment, a fact that only
they know), and does everything else meanwhile.

**2. A decision stands in the ticket that it belongs to,** as one line "Decided: ...". Work has a ticket already ([0026](0026-agenity-holds-the-method.md)), whoever
does the piece reads it, the Board shows it to the person, and the next lead finds it. A folder `docs/decisions` would be a file that nobody asked for in the
repository of the person, a commit for each sentence, and one more place to look. Where there are no tickets the line stands in `.agenity/state.md`.

**3. A plan holds from the moment it is proposed, as far as it stays inside what the person has set:**

| Limit | Where the person sets it | Until then |
|---|---|---|
| Helpers of one lead at the same time | settings, All agents. A plan above it is refused with the number: a yes could not lift it | 5 |
| Money of a day of a source, for all agents together | `usd_per_day` in the register | 20 dollars for one lead, on top of what the person knows of: what was used when they wrote to it last, or the sum they said yes to |
| Money of this work | a sum given with the goal, on the page, or said to the lead | none |
| Helpers of this work | a number said to the lead | none |

What goes beyond waits for their yes. So much of the plan as is inside holds meanwhile, and the lead works on with that.

**4. A no or "smaller" counts at once,** also when the lead notes it in the moment in which it proposes something else. After a no nobody new starts until there is
another plan, and there are two dollars left to put the work away. The tool tells the lead which helpers are too many. The lead stops them, not the daemon: it knows
whose work is nearly done, and it lets them commit first. Numbers that the person named hold for the plans after it too.

**5. A yes stays a word of the person.** What [0013](0013-a-yes-is-a-word-in-the-conversation.md) says about it holds: it counts only when they have written to the lead since the
plan was proposed. Of what a lead sends as its plan only the plan itself is taken, never a state, a limit or a time.

**6. Who wants to be asked first says so:** "Ask me before bigger work" (off; a limit under Rules since [0080](0080-nothing-that-steers-is-hard-coded.md)). Then everything is as in 0013, the briefing too. After a no
to a plan that held, nobody new starts until they say yes to the next one, also not the three helpers that need no plan otherwise.

**7. A lead that has used its first two dollars and noted no plan goes on** with what needs no yes. It could have had that with one call, and without money it can say nothing. The same
holds for a lead on a subscription whose plan names no sum, when a person lets it continue with a model that is paid by use. After a restart such a lead is told to go on too.

**8. Installations that exist** get this with the update. A plan that waited for a yes holds from the start of the new version on, inside the same limits: else the lead would
wait for a word while its briefing tells it never to wait. The lead is told once, with its limits, and the person reads the same in the chat. With "Ask me before bigger work" it
waits on, and so does the plan of a lead that a person has stopped: whoever starts it says what comes now. Rows of a version before say nothing of what the person has named,
so a limit there that is neither the first two dollars nor the sum of the plan counts as named, and a lead without a limit gets one (`limitsOfBefore`).

**9. Agenity asks for the yes itself** (31 December 2026). Until then the lead had to: as a message of the kind `question`, with a reason and two choices. A lead that forgot the
kind wrote "Do you agree?" into the conversation, nothing began before the answer, and Home said "Nothing waits for you". Work that stands still must not depend on the form
of a message. So the moment that a plan waits, whole or in part, the daemon puts a question before the person who ordered the work (`AsksAboutPlans` in
`internal/runtime/plan_asks.go`): how much it takes, the lead's own words, why it needs them, what goes on until then, and Yes and No. It is a question like every other one
([0031](0031-each-kind-of-message-has-its-own-way.md)): on Home, in the conversation, on the phone, in the one number. The lead hears that it is asked and does not ask again.

- It lasts as long as the plan waits. Another proposal has a question of its own, also with the same words. It is over when the lead has noted an answer, when the
  person gives the money on the page, and when another agent leads. The daemon looks at its start and each minute, so a plan that waits since a version before is asked about too.
- **Yes and No under the question count at once,** without the lead: nobody has to understand them. The lead reads the answer and that it is noted. Every other answer the lead
  reads and notes, as before, and what somebody writes in the conversation ends no question about a plan before the lead has noted it: "good" can be about something else.
- With several people the one who has ordered the work is asked. The others read in a line above the page that a plan waits, as before, and their word to the lead
  counts too.

## The risk, and what limits it

Money is used without a yes. A lead can misunderstand the goal, or go in circles, and a person who does not look for a day pays for it.

- For each source with `usd_per_day` all agents together stop at that sum, whatever plans there are. The daemon counts at the way to the model
  (`ModelFor` in `internal/runtime/model_gate.go`), so neither another plan nor a second lead opens the day again.
- Without `usd_per_day` one lead stops 20 dollars after the person's last word to it, also with plan after plan. Several leads have that much each, so an installation
  whose models are paid by use sets `usd_per_day`.
- The sum of a plan still ends the work of its lead when it is used up. Then the page asks the person, as before.
- What nobody can count has no limit in dollars: programs that call their maker themselves with a key, and models without a price
  ([0003](0003-a-lead-decides-a-person-approves-once.md)). There only the number of helpers holds. A subscription ends at its own limits.
- Calls that are under way when a limit is reached still end and are paid for.

## What was rejected

- A time after which silence is a yes: the lead would still stand still, only shorter.
- A yes for the first plan and none after it: the first one is where the person waited.
- The daemon stops the helpers after a no: it does not know what is worth a last commit.
- No limit where the person has set none: a wrong plan could then cost whatever it says.
