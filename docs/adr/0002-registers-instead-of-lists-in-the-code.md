# 0002: Registers instead of lists in the code

- Status: accepted, 27 December 2026. Since [0077](0077-every-service-is-a-connector.md) connectors fill the registers
- Patterns: ports and adapters; strangler fig; policy apart from judgement

## The problem

Agenity knows eleven agent types by name. The name stands in 108 lines of Go and 83 lines of the page: which file takes the
settings, which variable takes the key, which flag takes the model, which account fits which type. A new model provider or a new
program needs a new release. An agent that is to choose other agents has nothing to choose from: it cannot see what is there.

## The decision

**1. Four registers hold what can change. The code holds what it means.**

| Register | One entry says |
|---|---|
| `programs` | how a coding program is started, which model interfaces it speaks, where its settings, its briefing and its tools go, how it takes a model, how it goes on with a conversation, how much memory it needs, whether it starts helpers of its own |
| `providers` | a source of models: its address, the interface it speaks, how it takes a key, its models with context, longest answer, price and limits |
| `places` | where an agent can run: beside the daemon, in a container, in a Pod, on a computer of somebody else; its price, how far it is trusted, whether it is ready |
| `skills` and `roles` | what an agent is told to be. They are files already |
| `voices`, since 28 December 2026 | who writes down what a person says and reads the answers out, and where that can run ([ADR 0006](0006-voices-to-choose-from.md)) |

Added on 28 December 2026: `git`, a Git server that the installation brings, with a token in a file or without one.

An entry is a YAML file with a version and a schema. The defaults are part of the program. A folder of the installation adds entries
and replaces them by `id`; a changed file counts without a restart. An entry that breaks the schema is refused with its reason, and
the last good one stays.

**2. What fits together is calculated, never listed.** A program and a provider fit when the program speaks an interface that the
provider offers and the provider's kind of sign-in is one that the program can take.

**3. Behaviour stays code, but no code asks for a name.** Where a program needs more than values, for example to renew a sign-in
or to find its conversation again, its entry names an adapter (`sign_in: claude-code`). The code looks up the adapter. A comparison
with the name of a program outside of its adapter fails a test.

**4. Open interfaces at every edge.** Models: OpenAI Chat Completions, Anthropic Messages. Steering a program: the Agent Client
Protocol where the program offers it, else its terminal. Tools: MCP. Agent to agent: A2A. Places: OCI images. Work: Git and issues.
Measurements: OpenTelemetry. Talking aloud: OpenAI's audio API, transcriptions and speech.

**5. An agent decides what is to be done, Agenity decides what is allowed.** An agent can read the registers without any key in
them. When it asks for another agent it says what the work needs. Agenity leaves out what the person did not allow, what has no
money or no limit left, and every place that must not see the work. From the rest it takes the cheapest that has proven itself for
this kind of work.

**6. A place has a level of trust, and work has one too.** `own`, `checked`, `stranger`. The owner of a computer can read all that
runs on it. Work goes only to a place that is trusted at least as far as the work demands. No key of an account ever goes to a place
that is not `own`: an agent there gets a token for itself alone, with an end and a money limit.

**7. How well a model does is measured, not believed.** The field `measured` of a model says which share of the points it reached at a
kind of work: repair a fault, build a feature, review a change, lead. Each kind is a small task with hidden tests or a list of faults that
somebody put in, done three times from a clean start by the same small agent program. The number says how models compare at these tasks,
and nothing about work that is much larger. A model without the field has not been measured.

## What follows

- Step by step, with the behaviour kept: before a list goes, a test holds the exact command, variables and files that each program
  gets today; after it, they are the same, except where this record says otherwise.
- One change on purpose: OpenCode gets its tools for files and commands back. They were taken away to fit free accounts with small
  limits. A small limit now belongs to the entry of the provider, not to the program.
- An entry can start any program and send a key to any address, so only the installation writes registers. No agent can, over any tool.
- Rejected: a plug-in system that loads code (a second way to run foreign code inside the daemon); one more table in Go (still a
  release for each model); a database for the registers (nobody can read, compare or review them in Git).
