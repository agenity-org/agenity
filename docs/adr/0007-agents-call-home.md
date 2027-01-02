# 0007: An agent on another computer calls home, over one line

- Status: accepted, 28 December 2026
- Patterns: outward-calling agent; one multiplexed, end-to-end encrypted connection (SSH) over any stream; at least once with positions; back pressure; adapter in front of the git server; least privilege

## The problem

An agent beside Agenity gets its terminal, its tools, its keys and its folder from the machine that both are on. An agent in a Pod or on
the computer of a stranger has none of that. To give it a copy of each would put keys and sign-ins of a person where others can read
them. To let Agenity connect to it needs an open port there, which neither a home computer nor a careful cluster has.

## The decision

**1. The container calls.** One image runs `agenity elsewhere` as its first program. It opens no port. It holds one line to its Agenity
and opens it again when it breaks (`internal/line/`).

**2. One line, and two ways to lay it.** The line is an SSH connection, whatever carries it: in a cluster a WebSocket to `/line` on the
port of the tools, everywhere else the hub, over WebRTC. It is encrypted from end to end, so neither the hub nor who runs the computer
between them reads it. The container knows Agenity by the fingerprint of its key, and Agenity the container by a token that opens the
line once and then by the key that the container made for itself. The token stands in the order, so whoever runs the place can read it.
It opens the line for whoever comes first, for at most 15 minutes, and whoever comes first has what the agent gets. A container that
comes second is refused, says so and ends, and the agent is shown as gone. On the hub the two meet in a room, as the Agenities of a
project do ([0009](0009-projects-of-several-agenities.md)): the room is named by the key of Agenity, and the hub lets in only whom
Agenity has named.

**3. All that the agent has comes over the line.** Its terminal, its first files, the tools of Agenity, the way to its model, and git.
Programs in the container find them at `127.0.0.1:9090`. Who asks is decided by the line and never by what a request says.

**4. Nothing breaks when the line does.** The container keeps the terminal and what it shows; each side says up to where it has heard
the other, so nothing is lost or arrives twice. An Agenity that starts anew finds its agents again: their run is saved with them, and
they have gone on meanwhile. After 12 hours without an Agenity a container ends by itself.

**5. No secret of the person travels.** A key of a model stays with the daemon, as for the agents beside it ([0003](0003-a-lead-decides-a-person-approves-once.md)).
Git asks the daemon, which adds the account for one repository only. The agent can fetch all of that, and push to one branch,
`agenity/<its name>`: no other branch, no tag, no removal, no other repository, and no wish to the server besides those of git itself
(`internal/runtime/git_elsewhere.go`). An agent that another agent started gets an account only when that one has it itself. The account
is the one that the agent began with: when a person removes it, the agent has none, and an agent that began without one gets none
later. The next one that a person starts gets it.

**6. A Claude subscription is signed in there or not at all.** Before anything of the project is in the container, its terminal runs
`claude auth login`, and a person signs in. The agent starts afterwards, as a process of its own. No sign-in is copied from one
computer to another. The image switches Remote Control off.

**7. The computer can go away.** The agent commits and pushes each step. When its computer is gone, whoever started it is told, and the
next agent of that name goes on from the branch. The ticket is as it was.

Since 31 December 2026 the agent itself goes on where the place is the installation's own cluster: it gets a new container by itself, and
is told once what happened, why, and what it had to do. Until then it stood still until somebody saw it. On the computer of a stranger each
container costs money, so there a person or the lead decides as before.

## What follows

- A program that needs its key beside it runs in this installation only. Elsewhere run OpenCode, whose model Agenity reaches for it, and the programs
  that sign in to a subscription themselves: Claude Code, and since January 2027 Codex ([0092](0092-an-agent-reaches-the-maker-of-its-model.md)).
- A sign-in goes away with its container. We decided against a volume for it: it would be a sign-in of a person that lies in the cluster
  while no agent uses it.
- What Agenity reads from the files of Claude Code (its limits, the conversation) it does not know of an agent elsewhere. The terminal
  shows it.
- The owner of a computer can read what runs on it, whatever the line does. That is a matter of the place, see
  [0008](0008-programs-run-in-places.md).
