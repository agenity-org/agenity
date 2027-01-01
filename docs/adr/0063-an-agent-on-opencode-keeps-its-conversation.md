# 0063: An agent on OpenCode keeps its conversation

- Status: accepted, 31 December 2026
- Patterns: a copy of the state beside the log (at least once, the last one counts, written as a whole or not at all); the maker's own format as
  the contract between two versions; idempotent restore; ownership by credential, not by name
- Builds on: [0041](0041-agenity-talks-with-a-program-and-does-not-read-its-screen.md) (Agenity talks with the program),
  [0033](0033-the-agents-that-run-move-by-a-hand-over.md) (moves, and what no container may end with),
  [0040](0040-an-agent-without-a-repository-has-a-folder-of-its-own.md) (a home that ends with its container)

## The problem

OpenCode keeps its conversations in its home (`$XDG_DATA_HOME/opencode/opencode.db`). Beside Agenity in a container that home ends with each new
image, and in a container of its own with the container. Then `session/load` says "session not found", Agenity begins a new conversation
(0041), and the agent has forgotten what was said. An agent on Claude Code keeps its own: that is one file, and Agenity takes it along (0033).

Measured with OpenCode 2.6.7: a conversation, then the same program with an empty home. `session/load` fails.

## The decision

**1. Agenity has a copy of the conversation of each agent on OpenCode, in OpenCode's own form for that.** `opencode session export` writes
`{info, messages}`, and `opencode session import` takes it, also from an earlier version. The import keeps the ID of the conversation and of each
message and call, so the driver finds in it what it knows. The copy lies in the state folder (`opencode/<ID>.json.gz`), and only Agenity reads it.

**2. The program itself hands it over, in every place in the same way.** Our plugin in OpenCode (`opencode_plugin.js`) sends the active conversation
to the tool server of Agenity (`PUT /talk`): when the program goes on with one, before each call of the model, and at the end of each turn, which waits
for that, ten seconds at most. It is the door through which the agent reaches its tools anyway: beside Agenity, in a container here, and in a Pod over
its line. So a container that ends for its memory, or with its computer, takes away what was done since its last call of the model and nothing else, and
nobody has to fetch anything while it dies. While Agenity is away the plugin tries again every five seconds, and the last one counts.

**3. Before the program begins, the carrier gives it the copy** (`agenity speak-acp`: the order names the address, `GET /talk`, and the commands). What
OpenCode has already it leaves as it is ("already exists"), and that is as good: so nobody guesses whether a home is a new one. Only an agent that comes
back beside Agenity from another place is different. There the program may have an older state of the same conversation from before, so that one goes
first (`session delete`). The row of the agent says where the copy is from, and which conversation in the log it is: an agent that moves has another ID,
and goes on in that one. All of this has 45 seconds. The driver waits 60 for the first answer of a program, and would take it for dead after that.

**4. When OpenCode does not take it, a new conversation begins,** as before (0041), and the agent hears its last orders. Nothing is held up.

**5. No sign-in is in it.** OpenCode keeps sign-ins in the same database (`credential`, `account`), so Agenity does not touch that: it neither
copies the file nor moves it. A conversation in OpenCode's form has none.

**6. On the computer of a person nothing moves.** Their OpenCode has all conversations where it had them, those of the agents too. The copy is one
beside that, and the import finds that OpenCode has the conversation already.

**7. Whose it is.** An agent hands over and gets back only the conversation that Agenity itself has with it: the credential says who asks, and the
driver says which one that is. Another ID is refused. When an agent goes to another place its next row gets it, as the record of a Claude Code.

**8. How big, and until when.** The copy is the active conversation: since the last time that OpenCode made it shorter. That is bounded by what a
model can read. Measured: 1.3 MB for 154 turns with 8,000 characters each, before it is packed; right after OpenCode had made that one shorter 58 KB,
with the summary in it, and the model was told the same before and after the import. For the big one the plugin needs 40 to 50 ms, and the import
0.9 s and 340 MB for that moment, before the program itself needs its memory. One of more than 64 MB is not kept. The copy goes away when its agent
is deleted for good or begins anew, at the latest with the next look at the luggage.

## What was decided against

- **OpenCode's database on the disk that stays** (`OPENCODE_DB`, `XDG_DATA_HOME`). The least code, but its sign-ins lie in it, and at its first
  start in a new place OpenCode takes over the person's `auth.json`. On the computer of a person their conversations and those of the agents
  would be apart, and the ones of before would be missing. A Pod has no such disk.
- **A copy of the database** (`VACUUM INTO`, the backup of SQLite). Whole also while it is written, but with the sign-ins of the person, and with the
  conversations of all other agents of that home. To take these out Agenity would have to know the tables of each version.
- **`opencode session export` in a second process at each turn.** 0.5 to 0.7 s and 230 to 260 MB each time, where memory is what lacks, and in a
  Pod nothing could be fetched any more once it ends.
- **To write the messages from the log of Agenity.** It has what was said, not what the model has read: the results of its tools, its thoughts and
  the summary are the program's.
- **To give the copy only after `session/load` has failed.** It saves 0.8 s at a start that did not need it and costs a second start of the program
  at each one that did. And an old state in a home would load without an error, and the agent would have forgotten what it did elsewhere.

## What stays open

- The step that was running when the container ended is not in the copy. The agent is told to go on, as after each restart.
- What a helper of OpenCode (`subagent`) said for itself is not in it, only its result. After a new home the agent cannot go on with that helper.
- An agent that already ran under the version before has a copy from its next start on. One in a container that began before that, and one whose home
  ended with the update to this version, begin anew once more.
- Somebody empties the home of a program that runs, and only the program ends: the carrier starts it again without the copy, and a new conversation
  begins, as before. The next start of the agent is a whole one.
- Agenity itself on OpenCode (its own chat, not an agent of a project) is not in this: it begins new conversations by design, and each of them knows the last messages (0019).
- What a model said before the last summary stays in the home of the program and in the chat, and is not in the copy.
- OpenCode calls this export and the hooks for the plugin experimental. A test with the real program of the image holds both
  (`internal/e2e/opencode_keeps_test.go`), so a new version that changes them does not get in unseen.
