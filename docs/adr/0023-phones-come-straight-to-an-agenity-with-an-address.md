# 0023: Phones come straight to an Agenity that has an address of its own

- Status: accepted, 30 December 2026
- Patterns: bulkhead (a port of its own, with nothing else behind it); default deny; proof before work (a signature on each request); ports and
  adapters (the phone's line does not know by which way it goes); least privilege

## The problem

A phone finds its Agenity over a hub ([0020](0020-a-phone-comes-in-through-a-room.md)), because an Agenity at home cannot be reached from outside. On a
platform it can: the workspace has an address with HTTPS. There a hub of somebody else is one more party that sees who talks to whom, one more
thing that can be away, and it needs UDP and a relay. But the address stands behind the sign-in of the platform, and an app has no such sign-in.

## The decision

**1. A second port, for phones alone.** `--phones-listen` names it, and `--phones-address` the address under which phones reach it. The page, the API and
the tools of the agents are not there, whatever somebody writes into a path. The platform sends two paths there and leaves out its sign-in for
them: `/v2/rooms/`, and `/phone`, a page that says how to open the app.

**2. It is a hub with only its own rooms** (`internal/rooms/front.go`). The code of the hub is the same, with the same signed requests, limits and bell.
What is different: a room is there only when this very Agenity keeps it. Nobody else can make one, and the owner asks inside the program, not over
the network.

**3. The line goes straight.** The answer to `GET …/relay` says so, and the phone opens a WebSocket at `…/line` with a signed request, good once. In it
runs the same SSH as over a hub, with the same check of both keys. No UDP, no relay, no servers that help to find a way.

**4. The code on the page says the address.** The app needs no setting, and the same app works with both.

## Who could do what (STRIDE)

| | |
|---|---|
| Spoofing | Each request is signed by a key that the owner has let in. The line itself checks both keys again, and the phone the fingerprint of the code |
| Tampering, replay | The method, the path, the time and the body are signed. A request is taken once, and only for some minutes. The owner asks inside the program alone, so what it once signed for a common hub does nothing here |
| Information | A stranger gets the same answer for a room that is not there and for one that is. The proxy in front sees when a phone talks and how much |
| Denial of service | Who names no room of this Agenity, or no key that it has let in, is sent away before a body is read or a signature is checked, and nothing is kept of him. A key that is known has a limit of its own, and one long wait. Each request has 20 seconds to arrive, and an answer that comes before the whole of it ends the connection: half requests would fill the ways of the proxy. No limit counts by address: behind a proxy all have the same one |
| Elevation | Behind the port are only the rooms. In a line there is only the list of [0020](0020-a-phone-comes-in-through-a-room.md), point 3 |

## What follows

- A phone that came in over a hub does not know the address. Connect it again after the first start with `--phones-address`.
- Projects with other Agenities ([0009](0009-projects-of-several-agenities.md)) still meet on the hub of `--hub-url`.
- The proxy in front has to let a WebSocket through, and a question that is open for four minutes ([0022](0022-a-closed-phone-waits-for-a-bell.md)). Where it ends such a
  question earlier, the phone asks again after a pause and looks for itself.
