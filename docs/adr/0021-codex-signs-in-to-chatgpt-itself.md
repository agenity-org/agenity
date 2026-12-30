# 0021: Codex signs in to ChatGPT itself

Accepted, 30 December 2026. It extends [0005](0005-only-claude-code-signs-in-to-claude.md) and
[0017](0017-every-plan-takes-part-in-the-shifts.md).

## Context

A ChatGPT subscription works in Codex, OpenAI's own program. It has limits for five hours and for the
week, as the subscriptions of Claude have. So agents on it should take part in the shifts. Such a
subscription has no key that a person could store: Codex signs in, renews the sign-in and writes it
into a file, `auth.json`.

What Codex 0.180.0 does was tried with the program itself and a stand-in for OpenAI's servers:

- `codex login --device-auth` shows a link and a code for that page. At its start it signs out what
  it finds, and at its end it puts a file in the place of a link.
- `codex app-server` says who is signed in and how full the limits are, without a call to a model.
- It reads and runs the settings of a repository (`.codex/config.toml`), also tool servers in it,
  when the folder is trusted. An untrusted one it asks about at every start.

## Decision

**The same way as for Claude.** The person signs in in a window that shows Codex itself. The sign-in
stays in the folder of the account, readable for this user only. Every agent has a Codex home of its
own, with a link to it. In a container the folder of its account is mounted, and nothing of the others.
Agenity moves that file once, after the sign-in, and never reads, copies or renews it. What both
programs have in common is one type, `signer` in `internal/runtime/signers.go`: the command for each
step, the folder and the file.

**Codex itself says how full it is.** The daemon asks `codex app-server` at the times of 0017. No
request of ours goes to OpenAI with the person's sign-in.

**No work goes by itself from one ChatGPT account to another one.** The terms of OpenAI forbid to get
around a limit. The register says so with `alone: true` at the plan. When a ChatGPT subscription is
nearly used up, its agents hand over to a subscription of another maker, or they pause until it is fresh
again. That holds over a third maker too: work comes back only to the ChatGPT account that it was on, and
work that was on none goes to the first one, however full that is. An agent whose account was removed waits
for a person. A person can connect a second account and start agents on it.

**A repository starts nothing.** The folder of an agent is never marked as trusted, so Codex leaves out
the settings, hooks and tool servers of the repository. The daemon answers its question at the start,
with the first choice: go on without them. Skills of the repository still load, as text; the tool servers
that they name are not installed. The only hook is Agenity's.

**The model sees Agenity's tools at once.** For a server with tools Codex would else let its model look for
them first, at every message (`omit_tools_from = ["deferred"]`).

**Codex asks for no permission**, as the other agents: in a container that is its border; without one
the README says what an agent can do.

## Consequences

- A person needs device codes switched on in ChatGPT, under Security. The window says so.
- Agenity itself (0019) still needs Claude Code. With ChatGPT alone a person speaks with the leads.
- An own `~/.codex` of the person is not used and not touched.
- Questions at the start can change with each version of Codex. The agents' image has the version that
  was tried; `ready` and `asks` in the register name the words that the daemon waits for.
- Every agent of an account can read its sign-in, as with Claude (0005).
- It was tried with the real Codex and a stand-in for OpenAI, not yet with a real subscription.
