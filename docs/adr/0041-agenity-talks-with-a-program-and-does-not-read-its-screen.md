# 0041: Agenity talks with a program, and does not read its screen

- Status: accepted, 31 December 2026. It carries out [0002](0002-acp-as-cli-adapter-interface.md) and replaces the table of the ends of a step in
  [0026](0026-agenity-holds-the-method.md) for programs that it starts this way
- Patterns: ports and adapters (one driver, two ways); an append-only log that is written before anything has an effect; a transactional outbox at the source
  and an idempotent reader, so at-least-once carrying ends in each event once; a sliding window with positions; one writer for each conversation (an actor);
  a translation at the edge, so that no word of the protocol gets into the rest

## The problem

Agenity types a message into the terminal of an agent and looks at the screen to learn whether it was taken, whether the agent works and whether it is
done. Eight seconds without a change count as "done". A message can wait for the cursor of a person. A question that a program shows stands there until
somebody looks. For OpenCode and Codex most of that is a guess, and an answer is what the agent sends beside its terminal, or nothing.

OpenCode speaks the Agent Client Protocol (ACP), version 1. There a message is a call with an answer, the end of a turn is said, and each question comes as one.

## The decision

**1. One driver, two ways.** `internal/drive` has the interface: `Open`, `Send`, `Steer`, `Cancel`, `Answer`, `Set`, `Events`, `Can`. Over ACP it can do all of it, in a
terminal a part. Which way a program goes stands in its entry of the register (`drive: [acp, terminal]`, the first one that works counts, and `acp:` is how it
is started for that). Nothing outside of the register asks for the name of a program. OpenCode goes over ACP. Claude Code stays in its terminal, and so does
Agenity itself, whose settings were tested against reading files there.

**2. One log of each conversation.** Each thing that happens is one event with a number: opened, told, turn.began, said, thought, plan, tool.began, tool.ended, asks,
answered, used, limit, helper, compacted, turn.ended with its reason, failed with its class, closed. It lies in tables of its own
(`conversations`, `conversation_events`), because the log of the projects (0032) refuses every text that somebody wrote.

- **The boundary of order is one conversation.** Inside of it the log gives the number, in the step that stores the event. Nobody else counts. Between two conversations there is
  no order but the time.
- **Each event has an identity of its own**, made from what it is about and never from when it was seen: a turn has the ID of the message that began it, a call of
  a tool the ID that the program gave it and how often that ID has come, and a piece of text the ID of its message and the place where it begins. So the same thing seen twice is stored once.
- **What is stored with the events in one step:** how far the program has been read, and where the conversation stands. After a crash both fit together.
- **Nothing has an effect before it is stored:** neither the answer to a question of the program, nor the line on the page, nor what the method says at the end of a turn.

**3. A carrier beside the program.** `agenity speak-acp` runs in the container of the agent, in the terminal that it has anyway. It starts the program on pipes, writes each line that
it says into a file, and sends it on with a number. It throws a line away when the log has it. When the program dies, it starts it again (5 times in 10 minutes at most) and says so.

- So no container, no place and no line to another computer has to change: for them it is a program in a terminal.
- An agent in another cluster works on while Agenity is away, and what it said meanwhile comes afterwards. The buffer of the line (16 MiB) forgets the oldest; the carrier
  sends at most 4 MiB ahead, so that buffer never runs over.
- What Agenity says to a program has an ID too. The carrier gives it on once.
- A program can say anything. A line that is no message is noted and skipped. One of more than 8 MiB is not carried, only its beginning and its length are; a
  program that says 100 MB costs a file, not the memory of Agenity.

**4. After a crash the program itself tells what is missing.** `session/load` says all that was said once more. Because of rule 2 only the rest is stored. We measured it with OpenCode
2.6.7: killed in the middle of an answer, it has 28 characters more in its own store than it had sent, and they come with the load under the same ID. A turn that was cut ends in the log
with the reason `cut`, and the agent is told to go on, as after each restart ([goes_on.go](../../internal/runtime/goes_on.go)).

**5. A message is given whole.** The agent does not have to fetch it with a tool, which some models forgot. It counts as read when the program has taken it. While a turn runs it goes into that turn, where the
program can do that; else it is the next one. Nothing is typed, so no person at the same terminal is in the way.

**6. A question of the program is answered by the rights that the agent has.** OpenCode was set to `allow` everything. Now it asks before it changes something, and Agenity answers at once, each time for
that one time, and both stand in the log. An agent has the same rights as before: all in its own container, and what the project wall and the network allow outside of it. A question for a person
does not go this way: the program is not told that we could show one, and then says to its model that it cannot be asked.

**7. The end of a turn is a fact.** What the method has to say (0026) is said when `turn.ended` is in the log, and not after eight seconds of a still screen. The last words of the turn are the answer to the person.

**8. A program that hangs.** Each call but a turn has a time in which it has to be answered (60 seconds). A turn can take hours, so when nothing has come for two minutes the program is asked something that it does not know. Any
answer means that it lives. Without one in 60 seconds it is ended and started again, as in 4.

## Going back, and what is older

- An agent of an earlier version goes on: the way is chosen at a start, and a run in another cluster that began in a terminal stays there until it ends.
- Older versions do not know the two tables and leave them alone. A local agent starts there in its terminal, as before.
- When an older version finds an agent in another cluster that goes over ACP, it types into its terminal. The carrier sees text without its sign, ends the program there and starts it in the terminal, with the settings for that.
- When the carrier is missing in an image, or the program does not answer the first call, the agent starts in its terminal. The log says why.

## What we decided against

- **`coder/acp-go-sdk`** (Apache-2.0, 890 KB of Go), which the design named. READ in its source, v0.20.0: the number of a call comes from a counter in memory, and an answer finds its call in a map in memory, so after a
  restart of Agenity the answer of a turn that went on would find nobody; more than 1,024 updates that wait end the connection; a line of more than 10 MiB ends the reading. Each of the three is one of our conditions. What we need
  of the protocol is eight calls and twelve kinds of updates.
- **Pipes instead of the terminal of the container.** It would need a change in how containers, Pods and the line start a program, and all three of them would still lose what was said while nobody listened.
- **Keeping only what the program keeps.** `session/load` has no turns, no use of tokens, no question and no answer to it, and a program may forget.
- **The events in NATS JetStream.** A PC has none, and a conversation must be whole in one place. What others want to hear can be published from the log.
- **To answer "always" to a question.** Then the program stops asking, and the log does not say any more what was allowed.

## What is not proven, and where it ends

- A provider that gives two calls of a tool the same ID, in a conversation that the program has made shorter, and a crash just then: the second call can be missing in the log.
- The power of the computer goes off: the file of the carrier is not forced to the disk with each line. What the program has stored comes with the load.
