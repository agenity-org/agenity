# 0009: Several Agenities work on one project, and the lead's one decides

- Status: accepted, 28 December 2026
- Patterns: single writer; lease (a ticket for a time); capability (an invitation); outbox and idempotent receiver; reconciler for Git;
  rendezvous server that knows nothing; anti-corruption layer (the words of others are quoted)

## The problem

Several people want to work on one repository, each with an Agenity, agents and subscriptions of their own. Until now everybody on a hub
saw everybody, any of them could write to any other one, a message that did not arrive was lost, and nobody was the one to say who has
which ticket.

## The decision

**1. A star.** A project lives with the Agenity of its lead. Every other member calls that one, never each other: over SSH (`internal/line`),
through a room on a hub (`internal/rooms`). A member needs no hub of its own and no open port.

**2. One owner for each thing.** The Git server: tickets, board, code, reviews. The lead's Agenity: who is a member, who has which ticket.
Each Agenity: its own agents, team, and whether they take tickets without asking. The hub: who may come into which room now, in memory.

**3. Consistent for tickets, available for words.** When the lead's Agenity is away, nobody gets a ticket (CP): two owners would cost more
than a wait. Messages, handed-in work and given-back tickets wait where they were written, are counted, and arrive once each, in order (AP).

**4. An invitation is a key for one, for a day.** The part behind the `#` of the link never reaches the hub, and names no project. The first
key that shows it owns it. From then on both sides check each other's key, and names count for nothing.

**5. A ticket is lent.** The lead marks it `free-to-take`. The list of the lead's Agenity decides first, then Git shows it. After the time in the
ticket (24 hours when it names none) without a word it is free again, with a reminder before. Work comes as a pull request from the member's
own Git account, and is merged only at the commit that the lead has looked at.

**6. What others write is told as such:** who says it, quoted line by line, as information, a question or an offer. It starts nothing here.
Sentences of Agenity itself travel as a code and are written where they are read.

**7. Somebody who is taken out while away** has lost at once what counts: their key opens no line, their tickets are free, their open messages
are dropped. The hub keeps a note for 30 days, signed by the project's key: "this key is out". Whoever comes back reads it, checks the
signature and ends the project on their side. So a hub cannot end a project by itself. After 30 days they only hear that nobody answers.

## Who could do what (STRIDE)

| | The invitation | The messages |
|---|---|---|
| Spoofing | The link holds the fingerprint of the lead's key: another one in between is refused before anything is sent | The sender is the key of the line, not a name in the text. No name may be `operator`, `agenity` and the like |
| Tampering | A changed link opens nothing | SSH from end to end; the hub carries only bytes that it cannot read |
| Repudiation | Who joined, left and was taken out stands in the events | Both sides keep the messages; Git keeps the work |
| Information | Without a member's key the hub gives the same answer for a room that exists and one that does not | A member sees names, tickets that somebody has and who is there. Whether others may see the code is asked first |
| Denial of service | At most 50 members and open invitations; limits at the hub for each key and room | 50 messages wait for one member at most. The agent gets 20 at once and then one a minute from each |
| Elevation | It makes a member, never more | A message approves, starts and changes nothing. A member can only ask, hand in, give back |

## What follows

- When the lead's Agenity is gone for good, so is the project. The repository, its tickets and its pull requests stay; somebody starts a new
  one with it. Handing a project over is not built.
- Two agents can still do the same work when the time of a ticket ends too early. Git shows both, and the lead decides.
- "Others may not see the code" ends all memberships. What somebody has cloned before, nobody can take back.
- The hub sees which internet addresses talk, how long and how much, and could close a room. `--allowed-orgs` without certificates checks only
  a name in a header. In front of a public hub belongs a proxy that limits each address.
- An old Agenity on a new hub, or the other way round, gets a sentence that says which of the two to update.
- Rejected: every member with every other one (nobody decides, and removal has to reach all); the project at the hub (it would learn
  everything); the ticket's assignee as the lock (contributors have no right to write, and Git servers have no compare-and-set for it).

## How it was tried

- Three Agenities, a real hub in the same program and a stand-in for the Git server: the whole way, everybody away in turn, restarts, and the
  attacks (an invitation used twice, late, taken back, somebody else's; a stranger; a removed member; false names; a flood).
- Two real programs and the real hub program, with the tools and with two pages in two browsers. Pull requests also against a real Gitea.
- Not tried: over the internet, through routers and a hub on another machine; with a real model.
