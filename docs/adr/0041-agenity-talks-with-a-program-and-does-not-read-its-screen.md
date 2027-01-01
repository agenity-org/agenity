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
answered, used, limit, helper, compacted, said.all (an answer that is finished, see 14), turn.ended with its reason, failed with its class, closed. It lies in tables of its own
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

**A program can have lost the conversation.** Its container is a new one, somebody has cleared its home, or an update does not know what the last version kept. Then `session/load` fails, and the driver opens a new conversation:

- **That call has a name of its own** (`open:new`). Both were called `open`, and the carrier gives a program once what has one name (as in 9). So OpenCode never heard of the second, the messages waited, the page said "works", and
  after three minutes Agenity took a healthy program for one that hangs. Seen in a real cluster, each time that an agent got a new Pod. A sentence that came at once was not the cause: it is the same three seconds later.
- **The old conversation stays the one to go on with until the new one is there.** A start that is cut off in between tries the old one once more, and a disk that was away only for a moment has lost nothing.
- **What the last model has read is only known from the turn itself,** because nothing is said again. Words in the turn prove that it had the message only when the carrier has handed that over, the program did not refuse it, and no
  helper had ended: else they can be of a turn that the program began by itself. Where they prove nothing the message is given again, with the line of Agenity from 9.
- What the new model does not know is the talk before. An agent whose turn was cut hears its last order and where its work stands, as after each restart. The conversation goes along into a new container and over an update: for Claude Code by 0033, for OpenCode by [0063](0063-an-agent-on-opencode-keeps-its-conversation.md). A new one begins only when the program does not take it.

**5. A message is given whole.** The agent does not have to fetch it with a tool, which some models forgot. It counts as read when the program has taken it. While a turn runs it goes into that turn, where the
program can do that; else it is the next one. Nothing is typed, so no person at the same terminal is in the way.

**6. A question of the program is answered by the rights that the agent has.** OpenCode was set to `allow` everything. Now it asks before it changes something, and Agenity answers at once, each time for
that one time, and both stand in the log. An agent has the same rights as before: all in its own container, and what the project wall and the network allow outside of it. A question for a person
does not go this way: the program is not told that we could show one, and then says to its model that it cannot be asked.

**7. The end of a turn is a fact.** What the method has to say (0026) is said when `turn.ended` is in the log, and not after eight seconds of a still screen. The last words of the turn are the answer to the person, and
what the model had said to its end before that is one too (14).

**8. A program that hangs.** Each call but a turn has a time in which it has to be answered (60 seconds). A turn can take hours, so when nothing has come for two minutes the program is asked something that it does not know. Any
answer means that it lives. Without one in 60 seconds it is ended and started again, as in 4.

**A program that opens no conversation,** although it speaks ACP, is started again once: a full disk or a line that was away may be back. When the next one opens none either, the agent goes into its terminal. It gets there each
message to which the program has said nothing. That the program was given one proves nothing: a program that is dying takes a message too, and nobody reads that. When it was in its work, the turn ends in the log
as cut, and the agent is told in its terminal to go on. A person reads in its chat what the program said, that it was tried twice, and where to look. The next start speaks with it again, because the cause can be gone. One that hangs while it opens counts in the same
way, and a conversation that opens lets both count anew. An Agenity that comes back sees in the log that the program had opened its conversation, so one that hangs then is started again, and does not lose its way for that. The
order to start again is written down before the carrier hears it: an Agenity that ends in between left a program that nobody asked anything any more, so the next one gives that order once more.

**9. A message is never lost, and is given again when nobody can know.** What goes into a turn is read by the next call of the model. The program says that it has taken the message, but not when that call
begins. When the turn ends before it (somebody presses Esc, no answer comes, the program dies), nobody would ever answer. So a message counts as not read until something proves that it was, and what was not read when the turn ends gets
a turn of its own, before all that waits. [owes.go](../../internal/drive/owes.go) decides:

| What came after the message | The turn ended by itself | It was stopped, or it failed |
|---|---|---|
| nothing, or more of the words that ran | given again: it came after the last look | given again |
| words with an ID that is new, after words that had **surely** still gone on behind the message | read | read: each answer of a model has its own ID |
| any text after the last call of a tool has **surely** ended behind it | read | read: that is a new answer |
| a call of a tool that has **surely** ended behind it | read: what comes out of it goes to the model, with all messages that are there | **nobody knows: given again** |
| one new answer, or a call that ended, and not surely behind it | read: only a turn that goes on has another answer | **nobody knows: given again.** Two new answers prove it |
| only what the model thinks | **nobody knows: given again** | **nobody knows: given again** |
| the first words, when none ran as the message came | **nobody knows: given again.** The whole answer can be older than the message | **nobody knows: given again.** That answer can have begun before |

- **Calls of a tool have no ID of an answer.** One answer can have several calls, and ACP does not say which belong together. OpenCode 2.6.7 says all calls of one answer before it runs the first (measured), but another program need not. So a call proves nothing.
  Neither does a thought: OpenCode gives what a model thinks an ID of its own within the same answer (measured).
- **The yes to an offer overtakes the words.** OpenCode puts the message away and says yes at once, while the words of its turn and the end of it go out on a slower way. So a message can come after the program has looked for the last time,
  and we still hear a whole short answer behind the yes. Until 31 December the driver took that answer for the proof that the message was read, and it was lost: seen with the real OpenCode on a busy machine, 4 times in 56 runs of the test.
- **Surely behind the message is what comes more than a second after the yes** (`overtakes`), on a line that was there all the time. The yes overtakes more than words: the end of a call that was over before the message came was heard
  behind it too, and counted as the proof. How far one way can be ahead of the other no program says; it was some milliseconds where we measured it. What the carrier had already when Agenity came, or when its line was back,
  is old whenever it arrives, and proves nothing by its time: the carrier says how many lines it has, and that number is the boundary.
- **So a message goes into a turn only while an answer is there, or a call runs.** Before the first word of an answer nobody could say afterwards whether that is the answer to it, and the person read one answer twice (seen: 1 of 14 runs). To wait
  for that word costs nothing, because the model has been asked by then, and the message is read by its next call in both cases. The next answer has an ID of its own, and that is the proof.
- **Where nobody can know we choose twice, and not never.** Who gets no answer cannot see why. A second giving costs one short turn, and it comes with a line of Agenity: the agent may have had the message before, and is to do nothing twice. The
  model has its whole conversation in front of it, so it can tell what Agenity cannot. This is carrying at least once to a reader that knows what it has done.
- **After a death the program tells it.** Until a call of the model takes a message, OpenCode keeps it apart, and it is missing when all is said again. So: something stands behind the message, then it was read; else it is given again.
- OpenCode gives a message that nobody took to its model beside the next prompt, whatever that is (measured). So the model can have it twice, one right behind the other. That is the second reason for the line in front.
- **Each time that a message is offered to a turn has a name of its own**, on the wire and in the log. The carrier gives on once what has one name, so the second offer under the old name would reach nobody.

**One list owns each message until something proves that it was read** (`state.Owes` in [owes.go](../../internal/drive/owes.go), with the table of all its steps). Before, a message lay in one of three places: the queue, the turn that it
began, or the turn that it went into, and each end of a turn, of a program and of a line had to remember all three. Now an end can only move a message within the list, and one function takes it out, together with the event that says why:
`turn.ended`, `read` (new) or `not.taken`. Four rules make that hold, whatever ends in between:

- **While an offer has no answer, no turn begins.** So a message that went in always went into the turn that runs. An earlier repair compared the names of turns instead; that gave a message twice when Agenity came back between an offer and its answer.
- **Each giving has words of its own.** After a death the program says its messages again without a name of ours, so only the words tell which one it has. A message that does not name itself gets a line with its name, and a third giving says that it is the third.
- **A fault is no word about what the program can do.** Only when it does not know the call (-32601) no message is offered to it any more. After any other fault the message is offered again, and after the third in a turn it waits for
  a turn of its own. Before, one fault ended all offers until the next start.
- **No message waits for ever.** When a turn is still for two minutes, the program is asked whether it runs, also one that takes no message into a turn. That one was left out, so a message behind a turn whose end got lost waited until a restart.
- **Esc ends the turn and does not take the message away.** What the program never kept is given again; what it has read ends as stopped, and nobody tells the agent to go on.
- **A turn that the program began by itself proves less.** Nothing says how it ends or that another one follows. So its end proves nothing, and neither do words that come after Esc or after a helper has ended.

Pattern: a ledger with one writer. The proof is a model of the whole conversation in one goroutine ([world_test.go](../../internal/drive/world_test.go)): the real driver, and a line, a carrier and a program that take one small step each in an
order that a seed decides. It found three ways to lose a message that hundreds of rounds with real processes had not shown. Since 14 it also knows a program that takes no offers, offers that fail, calls whose end nobody says, and the
slow way of what overtakes; and it looks whether each answer that the program has finished is in the log once, whole, and before the next one, and whether each message has one.

**10. An agent on another computer goes the same way.** `agenity speak-acp` stands in front of its program there too, behind what the container does first (its briefing, its repository). The run that is saved with the agent
(`farRun.Talk`) names the conversation, so an Agenity that comes back goes on with it, and an agent that began in its terminal stays there. An agent that moves into a container of its own (0033) begins there with a new
conversation and is spoken with from its first word on: its container is ordered long before its program begins, so the order says whether the program is there yet, and not whether the container is.
Nothing is owed at a move, because an agent moves only when it has read everything. Four things are different from here:

- **The line can be away for hours, and the program works on.** So its silence says something only when the carrier has answered since. While that does not answer, no clock runs and nothing is said twice into the line, which takes 1 MB. When
  the line is back, each clock begins anew. Without that, somebody who pressed Esc while the line was away would have ended a healthy program 30 seconds later.
- **The terminal there says all once more to an Agenity that comes back, from its beginning.** In that are old words of the carrier, about how much it had then. So a question of Agenity has a name, the answer repeats it, and only
  that says how far the carrier is. Else the log would have everything of the running turn twice (seen in a test).
- **Until the program begins, nobody asks it anything.** A computer can be waited for as long as it takes, and what is typed before would go to the script that fetches the repository.
- **`opened` comes again when only Agenity was away,** with the sign `again`. Who reads the log from there on would not know else that the agent takes messages. It comes once the carrier has answered that the same program still runs. On
  the computer of Agenity the programs end with it, and nobody says there that the agent has gone on.

**11. Turns that nobody has asked for, and four numbers.**

- **A program can begin a turn by itself,** when a helper of it comes back. ACP has no word for its end. OpenCode is asked, once nothing has come for 0.7 seconds, with a message that has an empty picture in it: whether a turn runs is
  what it looks at first, and the picture is never taken. A program that cannot be asked has ended such a turn when it was still for 8 seconds.
- **A message can come while such a turn runs, before Agenity has seen a word of it.** The program then refuses it ("already has an active ACP prompt"). That was an end of the turn with a failure, and nobody gave the message again.
  Now the turn waits: OpenCode is asked as above, and gets the message when its own turn is over.
- **A message that ends the program is given 3 times.** Then the log says `not.taken`, the page says it, and the next message has its turn.
- **A question waits 10 seconds for Agenity** (`Alone`). While Agenity is away nobody can answer, so the carrier then allows it, for that one time, and writes that down first. The answer is known: all agents may do all in their own box.
- **When an agent goes back into its terminal,** each message to which its program has said nothing is told there again, once, with a knock (8).

**12. Several people, and what one of them wants (0042).** Each message carries who wrote it, from the queue to the log, so what the agent answers in the chat belongs to them; when there are
several, the message names them. What is typed in the terminal is the message of who typed it. Each message also carries who else reads it, and one that is
brought again keeps that. What a person types into the terminal while the agent waits for an answer of them alone is marked as such an answer, because it can be one: the others see that something was said, and not what. When somebody else
has become the first person since a message was written, its answer still goes to who has written it: the log knows the time.

The card of 0042 does not come with the message, although that would be the surest way: the driver keeps
each message in the database and in the folder of the agent, and 0042 lets the card into neither. So as long as there is a card that the session has not read, the message ends with the order to call
`agenity.get_task` before anything else, and the card stands beside that answer, as for every other program. This is weaker than for a program in its terminal, which hears nothing at all without that tool:
a model that does not do what it is told begins without the card, and has it with its next call of a tool of Agenity. The other choice, a message without its text until the tool was called, was not
taken: a model that forgets the tool would leave a person without an answer, and that costs more than an answer in another style.

**13. Who gives an order again after a stop.** The driver gives again what the agent had not read, and Agenity tells the agent to go on, with its last order in those words. An order that stood in both was done twice. So Agenity
writes those words only when the program has nothing to do **and** Agenity has noted every event of the log until then (`spoke.rests`). The first alone was not enough: a short turn was over in the program before Agenity had
noted that it had begun (seen in a test, 30 ms). An order that the agent has got since it is back is then named as a newer one and not repeated.
A message that is on its way in that moment is no order from before either. While somebody brings one to the agent, from before it is stored
until the program has it, Agenity tells the agent nothing, and it reads where each message stands only after it has read the messages. Without
that a person who wrote just when the agent came back was read twice: once by itself, and once as "your last order" or as a message not read.
The same holds while a program is started again, until the agent has what the person wrote meanwhile (`startAgain`).
An agent on another computer is not told to go on: it was there all the time. So Agenity notes which messages it still has in its hands for that
one (`work.Waits`), and the next Agenity brings exactly those. When it is killed in the moment between the typing of a knock and that note, the
agent hears of the message twice. The other order would lose it.

**14. Whoever writes gets the answer to what they wrote.** Agenity kept the last words of a turn, and who had written last. But what the second person writes goes into the turn that the first one began, so a turn can have several answers. The first
person lost theirs, or read that of the other. [answers.go](../../internal/drive/answers.go) alone knows whom an answer is for:

| What happens | What is in the chat |
|---|---|
| the model begins another answer, and no call was in between: it goes on only because a new message is there | the finished one, as `said.all`, stored before the first word of the next one |
| a message is there, and the model had said words before a call of a tool | those words too; who waits for an answer waits on |
| a message comes while a tool runs | the next answer is the first after both messages: it is for both, begins with "For Ada and Grace:", and lies in the conversation of the newer one |
| the turn ends and helpers still work | its last words at once. What the helpers bring is for those for whom they had begun, whoever has got an answer since |
| somebody presses Esc | what was said until then, with "[It was stopped here.]" |
| the last thing in a turn is a call, and nothing comes behind it | the words in front of it |
| an answer is longer than 64 KB | its beginning, how long it is, and that the rest stands in the terminal |

- **One event for each answer, and one message in the chat for each event.** The ID in the chat is made from the conversation and the event, so what is told again after a kill is there once. Pattern: a transactional outbox with a reader that knows what it has.
  While an event has an effect for the first time Agenity can end; it then has it once more at the next start.
- **Who started an agent anew loses nobody's message.** The new conversation takes over what the last one of the same agent and program never got or read, with the time at which it was written. It is stored there before it is taken away here: a kill in between gives
  it twice, and never not at all. Who wrote something that the agent had read and not answered hears "I have not answered your message", with its beginning: the new conversation does not know it. So does who wrote what the program did not take after three times.
- **Each person at a terminal has a line of their own.** The keys come with who pressed them. Before, two who typed at the same time wrote one message, and it counted as that of whoever pressed Enter. When two type, the terminal shows both lines with their names.
  Whether a line is an answer for the agent alone is decided when it begins, and the stricter one of then and Enter counts: a question can be taken back while somebody types the answer.
- **What is pasted is one message.** The terminal is told to say where a pasted text begins and ends (`ESC [?2004h`). For one that does not, an Enter with text behind it in the same piece is a new line, because nobody types on within the same moment.
  Messages from a terminal go one after the other, in their order.
- **A program in its terminal** knows no such events. The plugin of OpenCode hands over each answer behind which somebody has written, with the messages it answers, and does so while helpers work. It stays, because an OpenCode that cannot be spoken with goes
  on in its terminal. Of Claude Code the runtime reads what it has said to its end in the file of its conversation, see below.

## Claude Code, which stays in its terminal

Its hook `Stop` hands over only the last words of a turn. An answer behind which the agent works on, or somebody else writes, never left the screen; a Claude Code in a container of its own had no hook at all, and there not even the last words came.

- **One source of the words: the file of the conversation**, which Claude Code writes line by line. `internal/runtime/claude_answers.go` is one pure function over its lines, as `answers` in the plugin of OpenCode: it knows who
  waits (`get_task` has read the message of a person), what was told with a tool, and what was said to its end. What it finds goes the way of every other answer (`Runtime.Says`), with the ID of the message in the file: so it stands in the chat once,
  also after a kill (at-least-once reading, idempotent writing).
- **The hooks say when, and stay the net.** `Stop` brings the last words as before. They get the ID and the askers from the file; when the file does not have them within a second, or cannot be understood, they go into the chat as they
  did before. So an update of Claude Code that changes the file, which is not a published format, costs the answers in the middle of a turn and nothing else.
- **While somebody waits, and only then, the file is looked at again and again**: after a second, and the longer they wait the more seldom, up to ten. No hook says "words are done, and a call comes behind them" without a price: `MessageDisplay` comes for
  each line and the terminal waits for its answer; `PreToolUse` would hold each step of every agent, also while Agenity is away. Only what is new in the file is read, of an unknown file only its last 8 MB.
- **Elsewhere the same**: an agent in a container of its own gets the same hooks, and its file is read there, over its line, with `tail`.
- **Words beside a call are an answer or a remark.** Claude Code says small sentences between two calls. They are the work. Words beside a call go to who waits only when they say more than what the agent does next ("Let me look at the file"), and are
  - the first after the message was read: the agent has nothing else to speak about than that message; or
  - said while a question waits, one with a question mark: who gives an order waits for the work, and who asks waits for words; or
  - the last before it reads the message of another person: the same rule as point 14; or
  - longer than a remark: more than one paragraph, a list, a table, or 280 letters without what it does next.

  There is one of these for each question, and who waits, waits on: the last words of the turn are theirs too. What the agent has told with a tool since is not said again. A wrong guess costs one small sentence in the chat, or an answer that comes with the end of
  the turn or not at all in the middle; so the instructions of an agent stay: answer with `agenity.send_to_session`.
- **Helpers.** `Stop` says which helpers still work (`background_tasks`): then the turn goes on. What they bring is for those for whom they began.
- **Who starts an agent anew loses nobody's message** here too: what it had not read is given to the new conversation, and who wrote what it had read and not answered hears so.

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
- **To wait longer instead of a proof,** for example to give a message into a turn only after some seconds. It makes each message slower and the same fault rarer.
- **To hold back what others write until an answer is said.** Then each has a turn of their own and no answer needs a name. But who writes "stop, not that file" would be heard after the file is written.
- **To let the runtime say whom an answer is for,** from who wrote last and what was typed last. That were two truths beside the log, and each repair of the one was a fault in the other.
- **To give the new conversation what the last one had read as well.** The agent could have done half of it, and nothing says which half.
- **A new name for each giving of the call that opens,** or a carrier that gives a name again after an error. With the first, an Agenity that ends between the call and its answer opens two conversations. For the second the carrier
  would have to know what an answer means, and it is right because it does not. The name says what is wanted, the old conversation or a new one, and one start of a program needs each of them once.
- **To say sooner that a program hangs which opens its conversation.** It makes the wait shorter and leaves the agent without its conversation.
- **For Claude Code the hook `MessageDisplay`** instead of the file. It is documented and comes at once. But it comes for each line and the terminal waits for it, it brings pieces that somebody has to put together, all of it is lost while Agenity is away, and
  its ID is not the one in the conversation, so nothing could be found again after a kill.
- **To ask a model whether words are an answer.** It costs a call for each small sentence, and it guesses as well.
- **To answer "always" to a question.** Then the program stops asking, and the log does not say any more what was allowed.

## What is not proven, and where it ends

- That nothing a program says needs more than a second longer than its yes. A line to another computer that stands still for longer, without anybody noticing, could make an old end of a call look new. The program would have to have looked
  for messages for the last time within that same moment.
- One answer for two people lies in the conversation of the one who wrote last. The other one reads it in the chat of the agent, unless the newer message was for the agent alone: then it stays with who wrote that.
- What the rule for words beside a call does with real conversations: it was measured with sentences that we made up.
- An answer of Claude Code that looks like a remark, in the middle of a long turn and not first: it is only on the screen until the agent sends it or ends.
- That a call of the model takes longer than the words of the one before need to reach us. If a whole second answer came and went within that time, its words would count as the proof for a message that came after both.
- A provider that gives two calls of a tool the same ID, in a conversation that the program has made shorter, and a crash just then: the second call can be missing in the log.
- A model that says words, calls a tool, and says more words in the same answer, while a call has ended and a message has come in between: the later words count as a new answer, and when the turn is stopped just then, that message stays unread. We know of no model that does it.
- The power of the computer goes off: the file of the carrier is not forced to the disk with each line. What the program has stored comes with the load.
- A provider that begins to count its calls of a tool anew in a new conversation, after the last one was lost: what a later load says again can take such a call for an older one with the same ID. No message is lost by that.
