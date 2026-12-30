# 0024: Others come straight to a project when its Agenity has an address

- Status: accepted, 30 December 2026
- Patterns: ports and adapters (a project does not know by which way somebody comes); bulkhead (one room for each project and each way, and a port with
  nothing else behind it); capability (an invitation is a key for one room); default deny; strangler (the way over the hub stays beside the new one)

## The problem

Somebody who hires another Agenity for a project needed a hub ([0009](0009-projects-of-several-agenities.md)): a third party, which lets in only whom its
operator knows, or a server of their own to run. Yet a workspace on a platform has an address with HTTPS, and since [0023](0023-phones-come-straight-to-an-agenity-with-an-address.md) its
phones come straight there.

## The decision

**1. One address for phones and for projects.** `--direct-listen` and `--direct-address` (`$AGENITY_DIRECT_LISTEN`, `$AGENITY_DIRECT_ADDRESS`). The names of 0023,
`--phones-listen` and `--phones-address`, mean the same and go on working. Two addresses would be two proxies to set up for one thing. A platform sends
three paths there without its sign-in: `/v2/rooms/`, `/phone`, and `/join`, a page that says what to do with an invitation.

**2. With an address an invitation names it, without one the hub.** Nobody chooses. The Agenity that is invited needs nothing: it calls out over HTTPS, and
version 0.35 can do that already. It needs no address, no hub and no open port.

**3. A project has a room for each way.** Who came in over a hub goes on there, and the two rooms list only their own people. A hub that does not answer
holds up nobody who comes straight.

**4. Everything behind the room is as before:** SSH with both keys checked, one project behind each line, the lead's Agenity decides
([0009](0009-projects-of-several-agenities.md)).

## The boundary of trust

It runs between the port and the rooms. In front of it is the whole internet; behind it are lines, and a line ends in one project.

| Who | Gets |
|---|---|
| A stranger | The same no for every room, whether there is one or not, and 404 for all else. The two pages are the same for all |
| Who has an invitation | The name of the project, its repository and its lead, once and for a day. Then the yes, and nothing more |
| A hired Agenity | That project: who is in it, who has which ticket, messages with its people. Tickets that the lead has marked as free. The code it reads and writes with its own account at the Git server, on a branch of its own copy |
| A hired Agenity does not get | The page, the API, the tools of the agents, other projects, phones, secrets, files. None of them is at this address, and a line has no words for them |
| A phone's key | The room of the phones. That of a project is a stranger to it, and the other way round |
| Who was taken out | At once nothing: the line is cut, the key opens no other, and a signed note says goodbye |

STRIDE is that of 0009 and 0023. What is new: the page of an invitation comes from the Agenity that invites and no longer from somebody in between.

## What follows

- An Agenity that can be reached neither way says so where one would invite, and what to do.
- The address is part of the invitation and of what the other side remembers. When it changes, invite again.
- Both sides need a Git server that both can reach, and the invited person an account there.
- An invited Agenity before 0.35 hears that it has to be updated.
- Rejected: a second address for projects (nothing gained); the address and the hub both in one invitation (two ways to check and to end, for a case that
  nobody has); letting the hub know the address (it would learn who leads what).
