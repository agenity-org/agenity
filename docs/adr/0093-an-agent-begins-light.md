# 0093: An agent begins light

- Status: accepted, 2 January 2027. It adds to [0071](0071-a-ticket-begins-a-new-conversation.md) (what an agent reads of its ticket), [0075](0075-a-person-sets-the-rules.md) and
  [0079](0079-a-person-changes-the-roles.md) (who may what), and [0086](0086-what-is-connected-is-used.md) (`find_tools` for what is connected)
- Patterns: progressive disclosure (the name first, the long form when it is asked for, then the use); a facade with one door to what is seldom used; a projection by
  role of one source (the long form of a tool stands in one place, the short one names fields of it); least privilege unchanged and asked on both ways; an admission
  limit for text (a test is red when it grows)
- Builds on: the rights of `internal/mcpserver/rights.go`, the texts of `internal/texts`, and the steps that `internal/history` reads out of a conversation

## The problem

A program gives its model everything again at each step: its own instructions and tools, the tools of Agenity, what Agenity tells the agent, and then the conversation.
Six small tickets with a real model: the helper made 127 calls and read 38,000 tokens at each, the lead 90 calls with 53,000 at each. Most of that stood there before the
first word of work. `TestWhatAnAgentReadsAtItsStart` starts the three programs against a stand-in for the makers of their models, and measures the first request of each
by its parts, in characters (a token has about four):

| Before | OpenCode, helper | OpenCode, lead | Codex, helper | Codex, lead | Claude Code, helper | Claude Code, lead |
|---|---|---|---|---|---|---|
| the instructions of the program | 8,025 | 8,025 | 22,264 | 22,264 | 21,837 | 21,837 |
| the tools of the program | 13,655 | 13,655 | 29,900 | 29,900 | 34,178 | 34,178 |
| the tools of Agenity | 55,047 | 55,047 | 51,663 | 51,663 | 1,887 | 1,887 |
| what Agenity tells it | 9,542 | 21,057 | 9,427 | 20,326 | 6,736 | 20,139 |
| files of the repository, and the first message | 313 | 428 | 360 | 358 | 165 | 164 |
| all | 86,582 | 98,212 | 113,614 | 124,511 | 64,803 | 78,205 |

Every agent got all 58 tools with every field of each. A helper used about ten of them, a lead about twenty. What Agenity told a lead said several things three times:
in the text for everybody, in the text for a lead and in the description of the tool.

## The decision

**1. At hand is what one of its kind uses in every piece of work.** `internal/mcpserver/at_hand.go` names for each kind (everybody, who leads, who watches over others) the
tools that it gets from `tools/list`, with what each does in one or two sentences and only the fields that are used. What the answer of a tool says each time its
short form leaves out. The list follows from the roles of the agent and not from its work, so it stays the same within a conversation, and the makers go on charging
little for what they have read before.

**2. All others stand behind one tool, `agenity.more_tools`.** Its description names each with a few words. Called with `tool` alone it answers with the long form, which
is the one that everybody got before. Called with `arguments` too it uses the tool. So whoever needs one finds it in one step, and a field that a short form does not have
is used in the same way. A tool that a kind of agent can never use is not named to it.

**3. At hand is not a right.** A call through the door is the call of the tool that it names, before anything else looks at it: the rights, the wall between projects, the
change of a lead, the brake on looks, the log and the steps on the page see that tool and not the door (`history.Through`). A person, and a program of a person, still get
the whole list. Agenity itself and who only judges the size of a ticket have their own few tools as before.

**4. Agenity says a thing once.** What the description of a tool says stands in no text. The text for everybody has what holds for all, the one for a lead only what is
different for it. A skill within a longer text has its name, what it is for and its text, without the head that a file of its own needs. The names of the roles that nobody
has yet stand in one line, and `agenity.choices` says what each of them answers for. Who is in the project stands there once. What a person has written for a
project, for a role or in place of a text of Agenity is read whole, as before.

**5. An answer does not carry what was not asked.** `agenity.peer_status` has the last 600 letters of the output, and `agenity.read_pane` has more.

**6. What an agent reads at its start has a size.** `TestWhatAnAgentHasAtHand` and `TestTheTextOfAgenityHasASize` run with every change and are red when the tools or the
texts grow over it. `TestWhatAnAgentReadsAtItsStart` holds each part with the real programs, where they are there.

## What it brings

| After | OpenCode, helper | OpenCode, lead | Codex, helper | Codex, lead | Claude Code, helper | Claude Code, lead |
|---|---|---|---|---|---|---|
| the tools of Agenity | 9,902 | 15,647 | 9,009 | 14,118 | 390 | 709 |
| what Agenity tells it | 7,144 | 16,520 | 7,028 | 16,309 | 5,217 | 16,311 |
| all, with the parts of the program as before | 39,039 | 54,275 | 67,951 | 82,506 | 61,787 | 73,199 |
| of what it was | 45 % | 55 % | 60 % | 66 % | 95 % | 94 % |

Claude Code sends only the names of the tools of others until its model looks for one, so there was little to cut. On Codex and on Claude Code most of what is left
is the program's own: 51,600 and 56,000 characters.

## What was left as it is

- **The instructions and the tools of the programs themselves.** They are the largest part now, and the only one that Agenity does not write. A program can
  switch off single tools of its own, and nothing here does that yet: it needs real work that shows which ones are never used.
- **A text that a person has changed.** It stays as it is, also where the shipped one became shorter.

## What a ticket is called, and when all is done

Two things that a lead reads in a short form, or used to find out from the long one, are held by the code as well, so a model of any size gets them right.

**7. A title says what will be there.** The short form of `write_ticket` says so in one line, and that how it is proven has its own field. A title that is the proof
is not taken from an agent, and neither is a second open ticket of a project with the title of another: the answer is one sentence that says what to write, and nothing is
made. Case, spaces and a full stop at the end make no other title. To look and then to make is one step for each project (*check-then-act under a lock per
repository*), because a model asks for several tickets in one breath. What a person writes is taken as it is.

**8. That all is done is measured at the log.** `board.NotDone` says which tickets of a repository are to be done and not proven, each with where it stands. When a lead sends
a person word that its work is finished, or writes its last words while nothing goes on in the project any more, it hears that first, with the number of each ticket. No
words are read for it: a reading of words knows neither every language nor every way to say it. What it has written is kept, its turn goes on, and it writes what is right. It
hears it once for each ticket (*told once*): when it writes the same again, that goes, and when it writes nothing, what was kept goes. So a person always
gets an answer. Nothing is held while an agent works or a ticket is in work, where no ticket is proven yet, and with a question. A wish of a person that nobody has planned does not count.

Left out: to refuse an answer for good (a lead can have a reason that the log does not know), and to add the list to its words for the person (they would read two voices that
say different things).

## Where it lies

`internal/mcpserver/titles.go` (titles, word that it is finished), `internal/board/done.go` (what is not proven), `internal/runtime/all_done.go` (last words that wait),
`internal/mcpserver/at_hand.go` (what is at hand, the door), `internal/history/door.go` (which tool a call means), `internal/texts/shipped` (the texts),
`internal/runtime/agent_briefing.go` and `carries.go` (how they come together), `internal/e2e/light_start_test.go` (the measurement).
