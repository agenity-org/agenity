# 0026: Agenity holds the method

- Status: accepted, 31 December 2026. It builds on [0014](0014-roles-are-not-agents.md) and [0015](0015-who-does-what-and-how-far-it-is.md)
- Patterns: a decision function in the daemon, not in the prompt; idempotent by step; derived state (git and the tickets are asked, no model);
  one policy, two adapters (a hook, or the still screen)

## The problem

Work has a ticket, and at its end it is committed and sent. The briefing of each agent says so, and that was all: a model that forgot it was
corrected by nobody. In a walk on 30 December a lead on OpenCode with a small model made the page that the person had wished for, and said that it
was done. There was no ticket, and the page was in no commit. The next model would do it right, and the one after that would not. The way of working
may not depend on that.

## The decision

**1. At the end of a step Agenity looks for itself.** It reads three things without a model: which files changed since the last look and which
commits were made here (the folder, and the notes that git keeps of each branch), what is in no commit or not sent, and whether a ticket belongs to
the work: one that was made or closed since, one that an agent of this work has, or one in work that nobody has. `internal/runtime/method.go`
decides from that, the same way for every program.

**2. Without work nothing happens.** Files that lay there before are no work, and neither is what was only fetched. So a question makes no ticket,
and costs one look of git.

**3. When something is missing, the agent hears it once,** from Agenity and not in the name of the person, on one line: what is missing and what to
do, "unless the person said otherwise". What it does then is no new step. Only when somebody else tells it something, the next look counts again.
An agent that was told to send and could not is not told that again while nothing but the sending is missing.

**4. What is still missing after that stands under Project,** in one line: "Work without a ticket", "Not sent yet". Each time the page asks, it is looked at
again, so it goes when a person does it. The chat shows nothing of all this.

**5. Where the end of a step is known:**

| Program | How | How it hears it |
|---|---|---|
| Claude Code from 2.1.118 on, Codex | its hook calls `agenity.said` at the end of each turn, and waits for the answer | the answer keeps it at its work, before the turn is over |
| OpenCode | it has no hook that calls a tool, but asks its plugins before it goes idle. Ours (`internal/runtime/opencode_plugin.js`) lies beside its settings and calls `agenity.said` | the plugin gives it the answer as a message, and the same turn goes on. When nothing calls, as after a turn that was stopped or that failed, the still screen counts as below |
| OpenCode when Agenity talks with it ([0041](0041-agenity-talks-with-a-program-and-does-not-read-its-screen.md)) | the end of the turn is an event of the conversation, `turn.ended`. The plugin says nothing then, and no screen is looked at | it is a message like any other, and the next turn begins with it |
| Gemini CLI, Qwen Code, Copilot, Aider, an older Claude Code | nothing says it to us. While they work something moves on their screen, so 8 seconds without that is the end | it is typed into their terminal, as a shift is |
| A shell | never | never |

**6. Nobody is told** who asks the person something or waits for their yes to a plan; who is stopped, paused, at its limit or without its sign-in; who hands
over, or was the lead before; whose money is used up; and Agenity itself. A person who stopped a program with a key in its terminal is left alone too.

**7. Who answers for what.** Only a lead, a Scrum Master and a Product Owner make tickets. A helper hears of its files and commits only, and in a copy of its
lead's repository of its files alone: the lead puts the commits together and sends them. When a helper worked in a folder of its own and no ticket belongs to
that, the one that started it hears it at the end of its own next step. In one folder nobody can say whose the
files are: whoever started the others answers for all of them, once they are still.

## What we did not take

- **More words in the briefing.** They are there already, and each one is read by the model with every call.
- **That Agenity commits, or makes the ticket itself.** It does not know what belongs together or how big it was, and files that a person left there on purpose
  would be in a commit that nobody wanted.
- **A model that judges the step.** It costs with each question, and can be wrong about what git knows.
- **A switch "no tickets" in the settings.** The wish of the person says it, and the agent has read that.
- **A hook of git.** It sees a commit without a ticket, but not that there was no commit.

## What follows

- A lead that ends its step with a question to the person is told only that commits are not sent (since December 2026: it asked whether something works that was
  nowhere to be found). All else waits for the step after their answer. When they never answer, nothing says that a ticket is missing or that files are in no commit.
- Work in a copy that an agent made for itself elsewhere (`git worktree`) is not seen, only what comes back from there into its folder.
- What a person changes in the folder during a step of an agent counts as the work of that step.
- When the Git server does not answer, nobody is told that a ticket is missing.
- What a program prints decides when its step is over. One that is still for 8 seconds in the middle of its work would hear it too early, once.
