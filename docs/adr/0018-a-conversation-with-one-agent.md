# 0018: A conversation with one agent

- Status: accepted, 30 December 2026. It builds on [0003](0003-a-lead-decides-a-person-approves-once.md) and [0013](0013-a-yes-is-a-word-in-the-conversation.md)
- Patterns: CQRS in the small (one store, two views); at-least-once with the client reading the full state; optimistic update with a way back; progressive disclosure

## The problem

A person who opened Agenity saw terminals first. The place to write to an agent was the transcript of the team, a room in which all agents write to each other
too. To find the answer to a question one had to look for it among names, tools and reports. It was a group where a person wanted a conversation.

Sometimes there was no answer at all. An agent has to call a tool to write to the person, and some models end their turn with the answer on their own screen.

## The decision

**1. A chat is between the person and one agent.** Its messages are what the two wrote each other, and nothing else. The person stands on the right, the agent on
the left. What an agent does meanwhile is one quiet line that leads to its terminal. It is the first tab, and the page opens on it.

**2. It has no store of its own.** A chat is a part of the transcript of the team, chosen by who wrote to whom (`internal/runtimehttp/chats.go`). The transcript
stays complete and is now called the **Team room**: there one sees how the agents work together, and there one writes to several of them.

**3. The address says who gets a message, not the text.** What is written in a chat goes to its agent alone. A name in the text is only a word there.

**4. The last words of a turn are the answer.** When Claude Code ends a turn, it gives its last text to Agenity by a hook (`agenity.said`). It becomes a message only if the
agent has read something from the person since it last answered. So nothing is said twice, and the talk of the agents among themselves stays among them.
The tool is not in the list that a model sees. A Claude Code older than 2.1.118 does not know such hooks and gets none. Codex and OpenCode do the same (31 December 2026,
[0026](0026-agenity-holds-the-method.md)); other programs answer with the tool as before.

OpenCode also says when the agent used a tool last. One that told the person "I begin", worked and wrote the end only on its own screen owes them that end: its last words are a message
too when the turn was for the person and the agent has worked since it told them something last. They are none while a question to the person is open, when they were told already, or when the turn
was for another agent. What a helper reports belongs to the wish that its lead gave it for.

**5. What is read is read everywhere.** Until when a person has read each chat stands at the daemon (`chats-read.json`), not in the browser. The mark only moves forward.

**6. One stream for a page.** The news of the chats come with the events that the page listens to anyway, as a word without content; the page then reads what is
there. A browser opens no more than six connections to one address, and a page has terminals too.

**7. What an agent writes never becomes HTML.** The page reads the Markdown with `marked`, which only takes it apart, and draws each part itself.

## What we did not take

- **A filter on the old transcript.** It would keep names, mentions and delivery reports on the screen, for a conversation that has two sides.
- **A store of messages for each chat.** Two copies of one message drift apart, and the agents already answer from the one that there is.
- **Reading the answer from the terminal.** What stands there is drawn for eyes: lines break, boxes and tools stand between them.

## What follows

- When a person gives an agent another name, what they wrote to the old name stays in the Team room and leaves the chat.
- Programs that have no such hook can still end a turn without an answer. The line "working on it" ends then, and the person sees the terminal with one click.
