# 0001: the knock marker is `[agenity-knock …]`

Status: accepted, 23 December 2026. Refs #472, #473.

## Context

When a message arrives for an agent, one line is written into its terminal:

```
[chepherd-knock taskID=<uuid> from=<name>]
```

The agent then fetches the message with `agenity.get_task`. `internal/runtime/knock` locks the exact bytes and asks for a
decision record before a rename. The product has been called Agenity since June 2026, the agents' tools since 0.9.6, and
this line stands in every terminal a person watches.

Who writes and who reads it:

| | Where |
|---|---|
| Written | the daemon and the runner, always on the receiving side. It does not travel between hosts: messages between hosts are A2A calls |
| Read by a model | every agent program; its briefing, written by the same daemon at each start, shows the line |
| Read by code | `knock.ParseKnock`, and `lean-coder` and `tool-coder` in the agent image |

## Decision

- The line is `[agenity-knock taskID=<uuid> from=<name>]`. The fields and their order do not change.
- All code that reads it accepts both names. Only the new one is written.
- The line about teams, `[chepherd team-event]`, becomes `[agenity team-event]`. No code reads it.

The pattern is expand and contract: readers learn the new name while they still know the old one.

## Consequences

- A runner of 0.9.5 or earlier keeps working with newer readers.
- **`lean-coder` and `tool-coder` need an agent image built from the same version as the daemon.** In an older image they do
  not know the new line and treat it as a typed question. The other agent programs are not affected. The changelog says so.
- The old name can go from the readers once no runner of 0.9.5 or earlier is in use.
