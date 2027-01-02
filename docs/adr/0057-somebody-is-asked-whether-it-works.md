# 0057: A ticket that waits for its proof always has somebody who is asked

- Status: accepted, 31 December 2026. Since [0098](0098-nobody-waits-for-a-yes-by-default.md) a helper looks where no agent is there, and the person is asked only where somebody has switched that on
- Patterns: a watchdog that takes over an overdue duty, in the daemon and without a model; derived state in place of a stored flag; an idempotent request (the same ticket is never asked about
  twice); a digest in place of single notifications
- Builds on: [0026](0026-agenity-holds-the-method.md) (the end of a step), [0031](0031-each-kind-of-message-has-its-own-way.md) (questions to the person), [0035](0035-proven-is-the-last-step.md)
  (proven is the last step), [0048](0048-an-agent-that-rests-says-so.md) (who rests). It replaces the last line of 0035, that a project whose lead forgets the proof stands still, and that this is the truth

## The problem

A lead built the only ticket of its project, handed it in and said that it was done. The ticket stood under "Waits for proof". Home said "0 of 1 ticket proven, 1 waits for its proof", and beside that "Nothing waits
for you". Both were true, and it would have stayed so for ever: nobody was asked.

Agenity tells a lead once which tickets wait for a proof. In that project it did not even come to that. The lead was told at the end of its first step that its work had no ticket. It made one and handed it in, and the
end of that step is only an answer: what is new then is not said any more, so that no agent is told something for ever. And a lead that is told can still do nothing, as some models do.

## The decision

**1. The one who has to ask has one chance, then Agenity asks.** The duty is that of the one who leads. It is over without a question when

- a step of it has ended that was its answer to what Agenity had told it, whatever that was, and the ticket still waits; or
- the ticket has waited for ten minutes, and the one who leads has done nothing for ten minutes: also because it is stopped, rests or has a question open.

The first is noted where the end of the step is noted (`let` in the method of an agent). The second is worked out each minute. An agent often hands in and ends its step in one breath, before Agenity has read the Git server again: then it reads it
before it looks what waits.

**2. An agent first, else the person.** Another agent of the team is asked that did not build the ticket, that runs and does not rest, and the ones without a ticket of their own before the others. The one who had to ask is not asked: it has let the
matter pass already. An agent can judge only where the ticket says when it is proven, and where somebody knows who built it. Everywhere else, and when the agent that was asked is gone or lets ten quiet minutes pass
too, the person is asked. So it is three steps at most, and the last is always a person.

**3. It is the question that `agenity.prove` asks**, made by the same function: the ticket, "does it work?", "It works" and "It does not work", and the answer is the proof. What the person reads there: what to open and when it is proven. What to open is what the
ticket or its lead has named, an address or a file that is there in the folder of the lead. When nobody has named anything, that is what it says.

**4. Agenity asks in the name of the one who leads**, as it does for a plan (0028): the question stands in their conversation, and the lead gets the answer. The log and the ticket say that Agenity has asked.

**5. Several tickets of a project are one card, one message and one call.** Each ticket stays a question of its own, with its own answer, so all that ends a question goes on as before. A question about a proof that
joins one that is still open carries the ID of that one (`with`). It stands on the same card and does not ring. Home draws all open ones of a project as one card with a line for each.

**6. When nobody is asked.** The ticket is Agenity's own. A round of its checks is red or still runs: that is with the agent that pushed. A chore is in for less than a day, or no other change has gone through a
pipeline yet: nobody could say it. The person has answered in other words, such as "You decide", or somebody has closed the ticket while they were asked: then only an agent is asked, and the person not again.

**7. Home says who looks.** While nothing waits for the person, and a ticket waits for its proof, the sentence under "For you" (now the Inbox, 0065) says with whom that is. So it does not contradict the number above it.

**8. A question about a proof ends when the ticket is proven or goes back**, and not because the ticket was closed before anybody was asked. A merge closes a ticket and proves nothing (0035), and a question about it was gone after a minute.
For the same reason a lead cannot end it with `agenity.close_question`: it says itself what it saw, or somebody else looks.

## What was decided against

- **To tell the lead again and again.** Each time costs a turn with all of its context, and whoever has let it pass once does so again.
- **To ask the person at once.** The lead knows best who can look, and what is worth a look. It gets its one step.
- **One question with a list of tickets in it.** Each answer, each end and each way that shows a question would have to know about parts of it, also phones with an older app. The card is only how several of them are shown.
- **A model that reads the messages for what is to be opened.** A name in the text that is really a file in the folder needs none, and is never made up.
- **To end the wait after some days and count the ticket as proven.** Nothing burns because time has passed (0035).

## What it does not do

A project without any agent is on no page, and nobody is asked there. An agent that judges says what it did and saw, and Agenity cannot know whether it has really looked (0035).
