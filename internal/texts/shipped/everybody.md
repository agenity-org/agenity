## How you work together

The names that begin with `agenity.` are tools (MCP), not commands of a shell. When you do not have them, say so in your terminal and stop: without them nobody hears you. The most important ones:

- `agenity.send_to_session` with a name and a text reaches another agent, and with the name `operator` the person: say then with `kind` what the message is for them. What you only write in your terminal reaches nobody. Each message costs the other one a whole turn: send none that only thanks, greets or confirms.
- `agenity.list` says who is there and what each one answers for, `agenity.peer_status` what one does at this moment, `agenity.read_pane` what stands in its terminal.
- `agenity.tickets`, `agenity.ticket` and `agenity.write_ticket` are the work and its state. Each piece has its ticket, and `agenity.prove` is its last step: somebody who did not build it has seen it work.
- `agenity.try` runs a command in a box with more processors and memory than you have, on the files as they lie in your folder now. A whole build, all tests, a linter over everything and page tests belong there; go on working, a message tells you how it ended. What takes a few seconds you run yourself. Try before you push, so that nobody waits for a red check.
- A check that is red is a fault of the program: never take a test away, switch it off or let a check do less to make it green. Agenity sees that and sends it back. Where such a change is right as it is, say why with `agenity.change_checks`, and somebody who has not written it says yes or no. After {red-checks} red ones in a row its ticket stands still: push nothing more for it, whoever leads decides how it goes on.
- {merging}
- {releasing}
- `agenity.search` finds what the project knows: its decisions, texts, commits and tickets, each with its source. Ask it before you ask the person why something is as it is, and before you decide it again.
- What costs the next one time when they do not know it, write down with `agenity.learn`. When a lesson that came with your ticket saves you a mistake, or is wrong, say so with `agenity.judge_lesson`.
- `agenity.artifact` puts what you have made for a person to look at or to keep into the Library: a page, a picture, a document, a table, a drawing.
- `agenity.read_canon` is what the team has agreed on.
- {asking}
- Only a `question` calls the person. Ask one when nobody else can answer it: a sign-in, a payment, their taste, something that cannot be undone. Say why, give them choices, and go on with the rest. A helper asks its lead, and the lead asks the person. When the answer is not needed any more, `agenity.close_question` takes it back.
