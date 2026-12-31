# 0019: Agenity itself, the agent above the projects

- Status: accepted, 30 December 2026. It builds on [0003](0003-a-lead-decides-a-person-approves-once.md), [0017](0017-every-plan-takes-part-in-the-shifts.md) and [0018](0018-a-conversation-with-one-agent.md)
- Patterns: mediator (between projects, and between the person and the leads); actor (one mailbox, one message at a time); least privilege; the authority of a message
  comes from the program, never from a model (no confused deputy)

## The problem

A person with several projects had one lead in each and nobody above them. To say something to two projects they had to open two chats, and to begin a third one they
had to fill in a page. A lead thinks for minutes, so there was also nobody who answers at once.

An agent that answers at once is a small, quick model. It must not be taken for the one that thinks: it must not make up an answer, and must not decide for a lead.

## The decision

**1. Agenity itself is an agent.** The program starts it, not a person. It belongs to no project and counts for no team. No other agent has it in a list: they reach it
only by their tools. A person sees it above their agents (point 10). It is the first conversation in the Chat, and there is one for each installation (`internal/runtime/itself.go`).
Its program is Claude Code, Codex or OpenCode, as the person's subscriptions want it (point 12).

**2. It does no work.** It has no files, no shell, no web and no tool but four: look at the projects, pass something on, begin a new project, open the person's own chat with an agent
(`internal/mcpserver/itself.go`). Everybody else is told that these tools do not exist. Other agents may do everything in their container without a question; this one runs in the mode of Claude Code that refuses everything but these four. So it cannot do what it should not, whatever a model makes of its instructions.

What the first of these tools shows, the daemon knows itself. So it goes along with the words of the person, in short and as one line of JSON behind them (`projectsInShort` in `internal/runtimehttp/itself.go`): a question
about the projects takes one answer of the model and not two. The line comes when it is new in this conversation, and never with the words of an agent. It has about 4,000 bytes at most: the projects with the newest reports, of each lead
the last one, cut, and how many tickets are open, in work and done, with the one that was finished last. Only the Git server knows the tickets, and the person waits for it: so it gets one second, for the eight projects with the newest
reports. What does not fit and which tickets were not read is said in the line, and the tool stays for that. That such a line is there stands in the brackets before the message, which only the daemon writes, so nobody
can bring in one of their own. Goals, reports and the titles of tickets in it are the text of agents, as in the answer of the tool. The chat does not show it, and it is not stored.

The place that the person has in front of them goes along in the same way, as a line PLACE before that of the projects (`internal/runtimehttp/place.go`): the place on the page, its project with the lead, the open ticket, the agent whose page
it is, and the moment when it is an earlier one. "Stop that, please" beside the Board has no meaning without it, and the wrong lead would get it. The page sends only the name of the place and of the project, the number of the ticket and the name of
the agent (`inFront` in `web/src/lib/here.svelte.js`); what they are called is looked up here, and what nobody knows is left out. In a conversation that fills the page, as on a phone, it is the place from which the person came. What they said at two
places is heard in two turns. No lead gets the line, for Agenity writes to it what is meant, with the number and the title. The place is stored with the delivery, not with the message: a question that a restart cut off is heard again with it.

**3. It knows its limits.** From its own mouth come only a greeting and what stands on the board or was reported by a lead. What is possible, what it costs, how long it takes and which
way is better goes to the lead, and so does every wish. Its instructions say that (`internal/runtimehttp/itself.go`), and a test with trick questions measures each model that is meant for it.

**4. The program knows on whose word something is passed on.** One message after the other goes to it, each with who says it and when, on the clock of the person: their page sends how far that is from UTC. The chat does not show it. What it passes on in that turn carries that name:
what the person said about the matter goes along word for word, and an agent's request says that it is *not* the word of the person. Also what a lead *answers* the person is the word of that lead. Only a message of the person can begin a project. An agent that
writes "the person wants this" gets nothing by it. Which sentences of the person belong to the matter says the model with `quote`: they also speak with somebody in the room, or about something else. When
it is not sure of one it leaves it out, and its own short version stays. The program looks each of them up in what was heard (`internal/runtime/itself_quoted.go`) and gives the lead the whole sentence as it was said, never the words of the model. An empty quote is on purpose. When the model forgets the field, the newest message of the person goes along as it is: nobody's mistake takes their words away from the lead. A turn that has not ended after 90 seconds ends with its conversation, so that it cannot go on under the name of the next message.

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
Every agent on Claude Code has the same hook, for a lead reads the message of the person with such a tool. A lead also has Claude Code's search for tools, which Agenity itself has not. With it Claude Code
writes down which servers still connect before the hook runs, so the first request can still say that ours does. The search that it asks for then finds the tools at once.
Since 31 December 2026 a question that a start of the daemon cut off is not lost: when it is at most an hour old, the new conversation
hears it once more. When something was passed on after it, it is not heard again, for nobody may get the same thing twice; the person
reads whom it went to, and says what is still open.

**8. Its model is marked in the register** (`speaks: true`), as `leads: true` marks the models for a lead. Today that is Claude Sonnet 5.6. It answers as long as the person has chosen no other one (point 11). It needs a Claude Code that hands over the end of a turn
([0018](0018-a-conversation-with-one-agent.md)). Without a Claude subscription and without a marked model, the first model of another subscription answers. Where nothing is connected there is no Agenity itself, and the page begins with a lead, as before.

**9. When no subscription answers, another model does.** A subscription can end, be unpaid or be full, and then the person sat in front of three dots. Claude Code reports that by a hook of its own
(`StopFailure`). First Agenity begins anew on another subscription of the person and hears the same message once more, as in point 7. What was refused stays closed for half an hour, also over a restart of the daemon. When Claude does not let
Agenity use it at all (its organisation, a hold, a bill), it goes back there only when no other one works, and the page says it at that account until somebody signs in to it again or it has answered there. When there is none, a model that is paid by use answers, if one is connected and its
source marks it (`speaks: true`). No second program runs for that: the daemon asks the model itself, with the same instructions, the same four tools and one message at a time
(`internal/runtime/itself_instead.go`, `internal/mcpserver/itself_instead.go`). So all limits of this decision hold there too, and the word on which something is passed on still comes from the daemon.
The person reads once why, and the head of the chat names the model. What it costs counts against the limit of its source for the day. After ten minutes the subscription is asked again. When nothing answers, the person reads the reason
within seconds. Where no subscription is connected at all and no source marks a model, the first model that can be asked answers, for else the person would have nobody to speak with. The person reads that nobody has tried it for this.
Some models cannot use tools, and the register does not know which: when a source refuses the call, the next model of the list hears the same. Beside a subscription, also a full one, a model that nobody has marked or chosen
is never asked. An installation can bring such a model with its key. Then Agenity itself is there from the first look on, also while the setup still asks for something else, such as a Git account. We have not yet put the questions below to a model of this kind.

**10. A person sees its work, and types nothing into its terminal.** It stands first among the agents, with what it runs on, what it does and how much of its subscription is used, and with a menu like theirs:
terminal, chat, another model, start again (`internal/runtimehttp/itself_seen.go`). It cannot be stopped or deleted there, for the page would have nobody left to speak with and no way back.
Its terminal is the real one, and only its size goes the other way. The program types there, and says each time who speaks (point 4). A key says nothing of that: what a person typed while a request of an agent is
answered would be done on the word of that agent, and Escape would end a turn that the program still waits for. So what the person types goes into a line below the terminal and comes to it as a message of the chat, in its turn and as the word
of the person. The program holds to that itself, whatever a page sends (`typeInto` in `internal/runtimehttp/attach.go`). Agents have no way to it: they cannot read its screen, write into it, stop it or pause it.

**11. The person chooses its model.** The choice is what is connected, as the register names it: the models of each subscription, with the program that its maker names for it, and those that are paid by use, each with what an answer costs, about
(9,000 tokens in and 300 out, `internal/runtime/itself_choice.go`). The choice is stored with the setup, the last one counts. An answer that is on its way ends
on the model on which it began. The next message begins a new conversation on the new one, with the last messages, as in point 7. A model that is paid by use answers as in point 9, without a program. So there is no terminal, and what it hears,
uses and says stands in that pane as text: the last 200 steps, stored nowhere. When a chosen one gives no answer, the subscription, or else another model as in point 9, answers for ten minutes, and the person reads which one and why.
When the chosen one runs on the plan of another maker and that is full or lets nobody in, the usual model of another subscription answers until there is room again. From one ChatGPT account it goes to no other one ([0021](0021-codex-signs-in-to-chatgpt-itself.md)).
We have put the questions below to two models only (`tried: true` in the register). No other one is forbidden, but the page says "not tried yet for this" beside each of them.

**12. A program is offered only when it is held to the four tools.** A program for work on code brings a shell, files and the web, and the instructions of a model are no limit. So the limit is in the program (`internal/runtime/itself_programs.go`):

| Program | What holds it | What is left beside the four tools |
|---|---|---|
| Claude Code | Its arguments: no tools of its own, no settings of the person, and a mode that refuses the rest | nothing |
| Codex 0.180 | Its settings: the shell, the web, pictures, other agents and the rest are switched off, its sandbox only reads, and `--strict-config` refuses a switch that it does not know | The time, the lists of what our tool server has, and words that it shows on its own screen. It still knows a tool that writes patches, and its sandbox refuses each |
| OpenCode 2.6.7 and later ones of version 2 | A rule that refuses every tool but the four, for an agent of our own. Its other agents are switched off | nothing |

Nothing that the person, a repository or a variable says about Codex or OpenCode counts there, and what was said before is only words, also when it looks like a place in the settings of OpenCode (`{file:…}`). It does not start when the settings are not in their place. On a computer of a person the version has to be one that we have tried, and a
computer on which a company has settings for everybody (`/etc/codex`, `/etc/opencode`) gets no offer. Other programs of the register are not offered: they cannot run on a subscription, or nobody has tried to hold them.
`TestTheRealProgramsAreHeld` (`internal/e2e/itself_programs_test.go`) runs the real programs with a stand-in for the model that calls everything they have, offered or not: 39 calls in Codex, 16 of them from a script, and 25 in OpenCode. Nothing was
read, written, run or fetched. With the settings of other agents the same test reads the file, writes and opens the page. Whoever takes a new version into the image runs it first (`AGENITY_REAL_PROGRAMS`).
Codex and OpenCode have no hook for a turn that fails. Agenity reads the end of Codex's own file of the conversation, and OpenCode gets a small plugin that says how each turn has ended.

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

- What the person says passes through one more model. That is why what they said about the matter goes along in their own words, and why the chat with each lead stays one click away.
- Codex and OpenCode were tried with made-up subscriptions and a stand-in for their models, not yet with real ones, and not in a container.
- One more agent runs, and it uses some of the subscription. `AGENITY_ITSELF=false` (or `--itself=false`) switches it off.
- The live conversation is with it: it is the one that answers at once (see below).

## The live conversation

The message box has two buttons. The **microphone** speaks with the agent of the open chat and waits as long as that one thinks. The **sound wave** speaks with Agenity itself, from every chat. It is the same conversation as the chat with it: what is said stands there, and nothing is decided on another way. Only the page behaves differently:

- **The message box is the only place for it.** The wave begins and ends the live conversation, the microphone turns itself off and on during it, and while Agenity is heard the button that sends makes it silent, as Escape does. The empty box says in few words what happens. What a person has to know, for example that the microphone may not be used, stands in a line above the box until it is over. In a view without a message box the two buttons stand alone at the lower right. Who writes the words down is said in Settings.
- **What the person says stands in the chat while they say it.** A paler bubble grows with the words that were understood so far, and it becomes the message at the same place. A voice service is asked again as soon as its last answer is there and 0.8 seconds of sound have come, one call after the other, each time with all that was said in this sentence, or with what came after its last ten seconds or more. Nobody waits longer for the end of a sentence because of that: a call that lacks the last word is given up. A sentence that was not sent says so in its bubble, and can be sent there.
- **A thought ends by itself.** The browser's own listener ends it after 0.6 to 1 second of silence instead of 1.3. With a voice service it is two seconds, so that who thinks in the middle of it sends one message, and the text is prepared during the pause. In some rooms it is never quiet. So the words end a thought too: when about two seconds of sound have brought no new word, the person has said all, and the message goes out. Another comma or capital letter is no new word. The sound after that belongs to the next sentence, and nothing between is lost. With "hold to record" only letting go ends it.
- **A second voice is no part of the message.** A television or people who talk bring new words without an end. When somebody else was heard for a second before the person began, what is not nearly as loud as the person (about 9 dB less) becomes silence before the sound goes to the voice service, and does not begin a sentence, until that other voice has been silent for four seconds. Where nobody else is heard, nothing is left out, so who becomes quieter is still written down. The price: beside a television, words that the person says much more quietly than the rest are left out too. A voice that is about as loud as the person cannot be told from them.
- **The person can interrupt.** While Agenity is read out the page listens for a voice that is clearly louder than what the browser leaves of its own sound. Then it is quiet at once. With a voice service it keeps recording all the time, so that the first word is not lost; the browser's own listener would write down what Agenity says, so it listens only until the first word is heard, and again from the interruption on. Who speaks before the first word gets the answer when they have finished. Who interrupts with single short words is never loud for long: their words within about a second add up, if they are at least half as loud as the person usually is. Where the page hears its own sound, a word after a pause is the person's when the page made no such pause itself. Where the two fall together nobody can tell them apart, so a single word there can still be missed.
- **Its own words are never a message.** A loudspeaker that is turned up in the middle of a sentence is louder than all that came back before, as a person is. So a recording that was made while the page read out is compared with the sound that the page played: when it is the same one, only a moment later, nothing is sent, whatever the listener wrote down, and the page goes on with the sentence in which it stopped. Where a person speaks into it as well, the page's own words are taken out of the text, but only as many as the page had time for. What was heard while the page was silent is the person's, also when they answer with the words of the question, and fewer than four words are never dropped because of the text alone. Nothing of this leaves the browser.
- **Nobody is cut off.** An answer that comes while the person speaks is read when they have finished.
- **It goes on with whom Agenity connects.** After its last words the lead or another agent has the microphone, with a voice of its own, and their chat opens. Who opens the chat with Agenity speaks with it again.

There is no second model for the voice and no shortcut to one: a quick model that answered for a lead would say things that no lead has said.
