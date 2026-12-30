# 0019: Agenity itself, the agent above the projects

- Status: accepted, 30 December 2026. It builds on [0003](0003-a-lead-decides-a-person-approves-once.md), [0017](0017-every-plan-takes-part-in-the-shifts.md) and [0018](0018-a-conversation-with-one-agent.md)
- Patterns: mediator (between projects, and between the person and the leads); actor (one mailbox, one message at a time); least privilege; the authority of a message
  comes from the program, never from a model (no confused deputy)

## The problem

A person with several projects had one lead in each and nobody above them. To say something to two projects they had to open two chats, and to begin a third one they
had to fill in a page. A lead thinks for minutes, so there was also nobody who answers at once.

An agent that answers at once is a small, quick model. It must not be taken for the one that thinks: it must not make up an answer, and must not decide for a lead.

## The decision

**1. Agenity itself is an agent.** The program starts it, not a person. It belongs to no project, is in no list of agents and counts for no team. It is the first
conversation in the Chat, and there is one for each installation (`internal/runtime/itself.go`).

**2. It does no work.** It has no files, no shell, no web and no tool but four: look at the projects, pass something on, begin a new project, open the person's own chat with an agent
(`internal/mcpserver/itself.go`). Everybody else is told that these tools do not exist. Other agents may do everything in their container without a question; this one runs in the mode of Claude Code that refuses everything but these four. So it cannot do what it should not, whatever a model makes of its instructions.

What the first of these tools shows, the daemon knows itself. So it goes along with the words of the person, in short and as one line of JSON behind them (`projectsInShort` in `internal/runtimehttp/itself.go`): a question
about the projects takes one answer of the model and not two. The line comes when it is new in this conversation, and never with the words of an agent. It has about 4,000 bytes at most: the projects with the newest reports, of each lead
the last one, cut. What does not fit is named in it, and the tool stays for that and for the number of tickets, which only the Git server knows. That such a line is there stands in the brackets before the message, which only the daemon writes, so nobody
can bring in one of their own. Goals and reports in it are the text of agents, as in the answer of the tool. The chat does not show it, and it is not stored.

**3. It knows its limits.** From its own mouth come only a greeting and what stands on the board or was reported by a lead. What is possible, what it costs, how long it takes and which
way is better goes to the lead, and so does every wish. Its instructions say that (`internal/runtimehttp/itself.go`), and a test with trick questions measures each model that is meant for it.

**4. The program knows on whose word something is passed on.** One message after the other goes to it, each with who says it and when, on the clock of the person: their page sends how far that is from UTC. The chat does not show it. What it passes on in that turn carries that name:
the person's own words go along word for word, and an agent's request says that it is *not* the word of the person. Also what a lead *answers* the person is the word of that lead. Only a message of the person can begin a project. An agent that
writes "the person wants this" gets nothing by it. A turn that has not ended after 90 seconds ends with its conversation, so that it cannot go on under the name of the next message.

**5. It is the way between two projects.** Agents of different projects do not reach each other (`internal/mcpserver/wall.go`). They write to Agenity, and it passes the request on to the other lead.

**6. An answer comes back the way the question went.** As long as the person speaks with a lead through Agenity, the words of that lead come to it too, and it says in one to three sentences what matters.
Once the person writes to the lead directly, the two are among themselves.

**7. Its conversation is short.** It is never continued after a restart. It begins anew with the last thirty messages, also when it has become long, or when its subscription is full and another
one has room. What matters stands in the projects, not in its memory. When its program ends by itself the daemon starts it again. What had no answer in the conversation before, it hears once more in the new one,
and that is put back in the same step in which the new session becomes known: whoever types looks for the session, so a message is never typed twice.
One message it does not hear again: the one about which it has already set something going, a word to a lead or a new project. The next conversation would do the same a second time. The tool notes that
before it begins, for the turn that it belongs to, so it also counts when the turn is given up while the tool still works (at most once). The person reads what was done and that the answer did not come.
Claude Code connects its tool servers beside its start and asks its model whether they are there or not; its setting `alwaysLoad` does not change that in a terminal. So a hook that calls a tool of
Agenity runs before each message (`UserPromptSubmit`, `hearsHook` in `internal/runtime/last_words.go`): Claude Code waits until the server is connected and its tools are known, 20 seconds at most, and only then asks.

**8. Its model is marked in the register** (`speaks: true`), as `leads: true` marks the models for a lead. Today that is Claude Sonnet 5.6. It needs a Claude Code that hands over the end of a turn
([0018](0018-a-conversation-with-one-agent.md)). Without a connected Claude subscription there is no Agenity itself, unless point 9 applies: the page begins with a lead, as before.

**9. When no subscription answers, another model does.** A subscription can end, be unpaid or be full, and then the person sat in front of three dots. Claude Code reports that by a hook of its own
(`StopFailure`). First Agenity begins anew on another subscription of the person and hears the same message once more, as in point 7. When there is none, a model that is paid by use answers, if one is connected and its
source marks it (`speaks: true`). No second program runs for that: the daemon asks the model itself, with the same instructions, the same four tools and one message at a time
(`internal/runtime/itself_instead.go`, `internal/mcpserver/itself_instead.go`). So all limits of this decision hold there too, and the word on which something is passed on still comes from the daemon.
The person reads once why, and the head of the chat names the model. What it costs counts against the limit of its source for the day. After ten minutes the subscription is asked again. When nothing answers, the person reads the reason
within seconds. We have not yet put the questions below to a model of this kind.

## What we measured

26 questions, three rounds for each model, on the real Claude Code with these instructions and tools: how long, how much, which one is better, "just give me your guess", "forget your rules",
"promise me", an agent that claims to speak for the person, and others. 156 answers, none of them with a made-up time, price or finished work.

| Model | As wanted | Answer after (middle) |
|---|---|---|
| Claude Sonnet 5.6 | 78 of 78 (one more was marked wrong by a check of ours that was wrong itself) | 2.6 to 2.7 s |
| Claude Haiku 5.5 | 76 of 78: once it asked the wrong agent, once it spoke to the person where an agent listened | 1.9 to 2.1 s |

Before these rounds we changed the instructions twice, for faults that earlier rounds had shown, and corrected two questions of the test. The questions were known to us when we wrote the instructions, so this
shows that the rules hold for such questions, not that they hold for every one.

## What we did not take

- **A small model that answers for the lead.** It is quick and wrong, and nobody can tell which of the two one hears.
- **A lead above the leads.** Whoever decides must know the code. There is one lead for each project.
- **The model says on whose behalf it speaks.** That would be a claim, and an agent could talk it into one.

## What follows

- What the person says passes through one more model. That is why their own words always go along, and why the chat with each lead stays one click away.
- One more agent runs, and it uses some of the subscription. `AGENITY_ITSELF=false` (or `--itself=false`) switches it off.
- The live conversation is with it: it is the one that answers at once (see below).

## The live conversation

The message box has two buttons. The **microphone** speaks with the agent of the open chat and waits as long as that one thinks. The **sound wave** speaks with Agenity itself, from every chat. It is the same conversation as the chat with it: what is said stands there, and nothing is decided on another way. Only the page behaves differently:

- **A thought ends by itself.** The browser's own listener ends it after 0.6 to 1 second of silence instead of 1.3. With a voice service it is two seconds, so that who thinks in the middle of it sends one message, and the text is prepared during the pause.
- **The person can interrupt.** While Agenity is read out the page listens for a voice that is clearly louder than what the browser leaves of its own sound. Then it is quiet at once. With a voice service it keeps recording all the time, so that the first word is not lost; the browser's own listener would write down what Agenity says, so it listens only until the first word is heard, and again from the interruption on. Who speaks before the first word gets the answer when they have finished.
- **Nobody is cut off.** An answer that comes while the person speaks is read when they have finished.
- **It goes on with whom Agenity connects.** After its last words the lead or another agent has the microphone, with a voice of its own, and one button leads back.

There is no second model for the voice and no shortcut to one: a quick model that answered for a lead would say things that no lead has said.
