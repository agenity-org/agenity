# 0029: People sign in as themselves

- Status: accepted, 30 December 2026
- Patterns: token verification at the resource (the signature of the issuer counts, on each request); default deny (a table says who may call each
  route); capability link (a random code, once, for a day); server-side sessions that can be ended; anti-corruption layer (a person is an ID of
  Agenity, whatever the way in calls them); additive schema change; CP on one machine (what cannot be written down does not count)

## The problem

Agenity knew one person. There was one shared token, or a gate in front of it that Agenity never asked who came. A second one who came in could not be
told from the first: a yes to a plan, a message to a lead, a phone, a subscription and the conversation with Agenity itself were all of "the person".

## The decision

**1. A person is an ID that Agenity makes up** (`internal/people`, `people.json` in the state folder). Behind it stands the way in. A name and an address are
only shown: an address goes to somebody else when its owner leaves, and a name everybody can choose. Two with the same name are shown with what tells them
apart.

**2. With the sign-in of a company, Agenity checks the ID token itself, on each request** (`AGENITY_AUTH_MODE=oidc`, `internal/auth/oidc.go`). The gate in front
passes on what the issuer has said, in `Authorization`. Agenity looks at the signature against the keys of the issuer, the issuer, the audience, who asked for
the token, and the time. No other header counts, no cookie and nothing in the address.

We compared two ways. If Agenity did the sign-in itself (a code with PKCE), the gate would not have to be trusted at all. But then everybody signs in twice,
Agenity needs a client with a way back, and it has a session of its own that goes on when the company has shut somebody out. With the token of the gate Agenity
trusts the keys of the issuer and nobody else: a gate that is broken or left out lets nobody in, and somebody whom the company shuts out is out when their
token ends, which takes minutes. What stays is that whoever sees a token can use it until then. So the client at the issuer has to be there for this one
Agenity: a token for another program is refused.

**3. On a PC there is a list.** The one who has the sign-in token is the first person, and the token goes on working. They let somebody in with a link: a
random code, good once and for a day, of which the file has only the sum. The browser that uses it gets a session of its own, which ends after 90 days without
use, when the person signs out, and when they are taken out. The code stands behind the `#` of the address, which browsers send to nobody. There are no
passwords. One more device of a person, and somebody who has signed out or was let back in, get a link of the same kind that is for this person.

**4. All from before belongs to the first person.** On a PC that is whoever has the token. With a company it is whom `AGENITY_FIRST_PERSON` names, by the
name that the issuer has for them (`sub`) or by an address that the issuer has checked. Without that setting it is the first one who signs in, and the page tells
them so until they have read it. Nobody is asked to do anything twice, and a phone that was connected goes on and is theirs. "Nobody said whose it is" always
means the first person; so nothing has to be rewritten at the update, and a version before finds everything where it was.

**5. One table says who may call each route** (`whoMay` in `internal/runtimehttp/who_asks.go`): everybody, a person, or only the first person. A route without a
line answers nobody. A test walks all routes and is red for one without a line. Projects are common to all who may sign in. A right for each project has its
place in that table some day; nothing of it is built.

**6. What carries the person.**

| | |
|---|---|
| A message, a yes or a no | who said it: in the message, in the plan, in the events. Agenity counts who has written to a lead since it proposed its plan. When it was one, the yes is theirs. When there were several, the lead says whose it is, and can name nobody else |
| A phone | whose it is; it acts as this person and as nobody else |
| A subscription | who connected it. All agents use it; only they and the first person change it or take it away |
| The conversation with Agenity itself | each person has their own. Nobody else reads it, over any route |

**7. Agenity itself is one program, and talks to one person at a time.** It has one conversation and one memory of it. When somebody else writes, it finishes
its answer and begins a new conversation, with what this person and it have said lately, and with nothing of anybody else's. So one person cannot ask it for
the words of another one. What agents write to Agenity while several people are here stands in a conversation of nobody, and what Agenity makes of it goes
to the person for whom the agent works on it. The price is some seconds when two people talk to it in turns. A program for each person would cost the memory of one for each, all
the time, and that is what small machines do not have ([0019](0019-agenity-is-an-agent-with-four-tools.md)).

**8. Agents and phones keep their own ways in.** An agent has a credential of its own, for its tools. It is no person there, and cannot become one.

**9. Without any sign-in** (`AGENITY_AUTH_MODE=none`) everybody who comes is the first person, as before. That is for one person on their own computer.

## Who could do what (STRIDE)

| | |
|---|---|
| Spoofing | Headers of a gate, a cookie and an ID in the address count for nothing. `alg: none`, a shared secret made of the public key, a key that the token brings along, another issuer, another audience, a token for other servers and one that ran out are refused, each with a test. A list that cannot be read ends the start: with an empty one the next to come would be the first person |
| Tampering | The first person is written down before anybody gets an answer as such. A link is gone from the file before its session exists: of two who use it at once one comes in |
| Repudiation | A message, a yes and a no carry the ID of who gave them, and the page shows the name |
| Information | The conversations with Agenity itself. A test asks every route as somebody else and looks for a word of them. A link is worth something to whoever has it: it is for one use, and the list shows who came in. The log never has a token or a code |
| Denial of service | A token with an unknown key can make Agenity ask the issuer once in 30 seconds. When the issuer is away, known keys count for a day more |
| Elevation | Only the first person lets somebody in or takes somebody out. Whoever is taken out loses their sessions, phones and links at that moment, and terminals and streams that are open end. Agents run with what is connected, for whoever may write to them: people who share an Agenity trust each other with the projects |

## What follows

- **What an installation behind a gate sets.** Agenity: `AGENITY_AUTH_MODE=oidc`, `AGENITY_OIDC_ISSUER` (as it stands in the token, letter for letter),
  `AGENITY_OIDC_AUDIENCE` (the client of the gate at the issuer), where the issuer is not reached from inside `AGENITY_OIDC_KEYS_URL`, and best
  `AGENITY_FIRST_PERSON`. The gate, for oauth2-proxy: `--pass-authorization-header=true`, which passes the ID token on as `Authorization: Bearer`; a
  `--cookie-refresh` that is shorter than an ID token lives; and a client for this Agenity alone. Who may come in at all stays with the gate (its groups).
- **Between the people of one Agenity stands the program, not the machine.** Whoever is let in may give work to every agent. Without containers an agent
  runs as the user of the machine and can read the state folder: the sign-in token of the first person, and what the others have said to Agenity. So
  there the first person lets in only whom they trust with their computer, and the page says so. In a container an agent does not have that folder.
- A program inside a cluster that called Agenity past the gate is refused from then on.
- To go back, set `AGENITY_AUTH_MODE=none`, or start the version before: it reads everything, knows one person again, and leaves the list as it is.
- A subscription of somebody who was taken out stays connected until the first person takes it away: agents may be working on it.
