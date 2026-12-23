# 0001: the knock marker is `[agenity-knock …]`

Status: accepted, 23 December 2026. Refs #472, #473.

## Context

When a message arrives for an agent, one line is written into its terminal:

```
[chepherd-knock taskID=<uuid> from=<name>]
```

The agent then fetches the message with `agenity.get_task`. `internal/runtime/knock` locks the exact bytes and asks for a
decision record before a rename. The product has been called Agenity since June 2026, and this line stands in every
terminal a person watches.

| | Where |
|---|---|
| Written | the daemon and the runner, always on the receiving side. It does not travel between hosts: messages between hosts are A2A calls |
| Read by a model | most agent programs; the briefing that the daemon writes at each start shows them the line |
| Read by code | `lean-coder` and `tool-coder`, two scripts in the agent image, and `knock.ParseKnock` |

The agent image is updated apart from the daemon, and nothing notices when it is old. A script that does not know the line
answers it as chat: the message is never fetched and the sender hears nothing.

## Decision

- The line is `[agenity-knock taskID=<uuid> from=<name>]`. The fields and their order do not change.
- All code that reads it accepts both names.
- The daemon still writes the old name to `lean-coder` and `tool-coder` (`knock.FormatKnockFor`), and the new one to all others.

The pattern is expand and contract: the readers in code learn the new name one release before it is written to them.

## Consequences

- An agent image of 0.9.5 or older works with the new daemon. A new image does not work with an old daemon: its scripts call
  `agenity.get_task`, which 0.9.5 refuses. Update the daemon first.
- A model behind a runner of 0.9.5 or older sees the old name in the line and the new one in its briefing. The fields are the
  same.
- Still to do, when images of 0.9.5 and older are gone: remove `FormatKnockFor`, then the old name from the readers.
