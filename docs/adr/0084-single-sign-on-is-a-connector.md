# 0084: Single sign-on is a connector

- Status: accepted, 2 January 2027. It adds to [0029](0029-people-sign-in-as-themselves.md) the way without a gate. With a gate nothing changes. Built so far is what stands under "The decision"; what
  comes next stands at the end
- Patterns: authorization code with PKCE, Agenity is the client; stateless request (what was begun lies sealed in the browser that began it); server-side sessions, of which only the sum is kept;
  a lease (a sign-in goes on as long as the service renews it, and ends by itself); probe before use (nobody is locked out by a wrong address); provisioning by SCIM 2.0, last writer wins for each person;
  default deny and one point of enforcement as before; an anti-corruption layer (a person is an ID of Agenity); additive schema change; CP on one machine; a fetch for many who wait (single flight)
- Builds on: the check of an ID token and who a person is ([0029](0029-people-sign-in-as-themselves.md)), users, groups and roles ([0076](0076-users-groups-and-roles.md)), connectors and where an account
  goes ([0077](0077-every-service-is-a-connector.md)), the limits ([0080](0080-nothing-that-steers-is-hard-coded.md))

## The problem

A company signs its people in at one service, and Agenity could use that only behind a gate that somebody had set up in front of it. Without one each person got a link, by hand. Whoever left the company had to
be taken out by hand too. And who works in which team was typed a second time.

## The decision

**1. A sign-in service is a file.** Its kind is `sign-in`. It says the address, what the service asks for, how its people come here, and under which word it says the ID that it sends them with. The general one
is for every service that speaks OpenID Connect. Those with an address of a fixed form have a file each, and no line in the program. One service is in use at a time. Where the installation has set a gate, the page
says so and changes nothing.

**2. Without a gate Agenity is the client** (`internal/auth/client.go`).

- The ID token goes through the same check as the one of a gate, and after it come the `nonce` and, where the service says it, `iss`.
- `state`, `nonce` and the verifier lie in a cookie of the browser that began, sealed with a key that ends with the program. It lasts ten minutes. The daemon keeps nothing of somebody who only begins.
- The address to come back to is made from the address that the installation has set (`AGENITY_PUBLIC_URL`), or from `localhost` where Agenity is reached only on its computer. Never from a request.
- The service sends the browser back with a code, and the page takes its session once, with a cookie that no script reads, within a minute. So no token stands in an address.
- The secret and the refresh tokens lie in the vault and go only to the address for which they were typed or given. A service that is somewhere else may name no address on this computer.

**3. A sign-in goes on only as long as the service says so.** With a refresh token the service is asked again after 15 minutes at the latest, earlier when the limit "sign-in asked" says so or when its token ends earlier.

| What happens | The browser | The phone |
|---|---|---|
| The service says no | Out at once, with all that is open | The service is asked about the other sessions of that person. When it says yes to none, the phone waits for the next sign-in |
| The service does not answer | Goes on until what it said last ends, then 503 until it answers | As before |
| It gives no refresh token | Ends with the ID token | Goes on for the time of the limit after the last sign-in, 72 hours as shipped |
| Nobody opens the page | Is asked when they come back | The same time after the last yes |

The page says both times, with the numbers of the limits.

**4. First tried, then used.** "Try it" opens the service in a second tab. The first person signs in, and reads which name, address and groups came. Only then there is "Use it", and who may come in is chosen then: everybody
there, or only whom one adds. Nothing is chosen for them. Before a change and before taking it away the page names who would be out. Each yes names how the sign-in stood when the page showed it. When it has
changed since, the yes counts no more, and the page shows how it is now. Whoever is on the way back from the service comes in by what holds at that moment, and not by what held when they began.

**5. The way back.** The sign-in token on the computer of Agenity always works for the first person, whatever the service does, and the page says where it lies. Only the first person connects, changes and takes away a
service. No right that can be given holds that.

**6. Who is who.** The issuer and its `sub`. An address alone finds nobody, but somebody who is prepared for it, and only when the service says that it has checked it. An address that somebody types here is not checked.
Whoever has a link and comes by the service too joins the two with a click of their own, while they are signed in with the first one.

**7. Out is out.** Whoever was taken out or blocked here stays out: when the service sends them again, and when another service says the same checked address. Whoever had not signed in there yet, also when they
came by a link, is out as who they were there at that moment, whatever ID and address the service gives them afterwards. The first person, or who may change users, lets them in again, and then they are who the
service says.

**8. A group belongs to the service that names it.** Its name alone says nothing: at another service anybody may have made one that is called the same. When another service is in use, the groups of the one before stay with
the roles that were given to them, and nobody is in them. When it is back, they count again. Groups of a gate have no issuer, as before.

**9. When the service is taken away,** its sessions end at once and with them what is open. Whoever has a link too goes on with that. The phones of the others wait. Nobody is removed, and what they did stays.

**10. The service sends its people and groups** (SCIM 2.0 at `/scim/v2`, `internal/scim`): new, changed, `active: false`, and who is in which group. So a group has its role before anybody of it has signed in. There is
one key for it, of which only the sum is kept. It is shown once, and a new one ends the one before. What it can do:

- It touches only people of its own service, and whoever somebody here has prepared for an address that it sends. Nobody who was let in by a link alone, nobody of another service, and never the first person.
- It gives no role. A role comes from here: to the group, or to the person. But it says who is in a group, and who somebody is that has a role and has not come yet. So the key is worth all that these groups and
  these people have here. It is kept like a password, and the page says so where it is shown.
- Whoever is not active there is out here at once, with what is open and their phones.
- From the first one that it sends, somebody new comes in only when they were sent. When its key is ended after that, the door opens to nobody: only whom one adds comes in, until the first person opens it for
  everybody there.
- All is bounded: the size of a request, the changes in one, the people who wait. The requests are done one after the other, so a large one holds the next for as long as it takes.

**11. Everything stands in the history,** with who did it, and what the service did stands there as done by the service. No token, code or secret is in it, nor in a log, an address or an error.

**12. Whoever has no role reads, and that is all, wherever agents run** (`internal/rights/let_in.go`). Work is for those whom somebody here has let in: added, given a link, or given a role, to them or to a group
of theirs. Whoever is here only because the service knows them begins no project, and gives no work to an agent or a shell, by no way, on the page, on the phone and through an agent. What they would begin needs the
computers, the places and the keys of this Agenity, and so it is for those who were given that. Where agents run on the computer of Agenity itself ([0094](0094-only-agenity-runs-in-its-container.md)) whoever gives
them work can also read what Agenity can. Nor do they change anything, whatever role has come to them: a text or a rule is what an agent goes by, and whoever may change users could make one who counts as let in. Two
places hold that: what somebody may is worked out without more than reading for them, and in front of all routes stands a short list of what they can write (`strangersMay` in
`internal/runtimehttp/whose_project.go`), so a route that asks for no right is closed to them too, and a new one until somebody has thought about it. They read why, and who can change it. What they give each other
lets nobody in.

Whoever wants all who come in to work gives a role to a group of the service in which they all are, under Users: each of its members is let in by that, also who comes later (`TestARoleOfTheGroupOfEverybodyLetsEachOfThemWork`).

It is asked at every use. So when the last role of somebody is taken away, their agents hear nothing more of them from that moment, also in a terminal that is open. What runs goes on with what it has to do until
its end. None of it is started anew, here or in another place, also not when Agenity starts: it waits, and says why, until somebody lets them in again. What they have pushed is checked beside Agenity only behind
walls that keep its files from it. At "Everybody there" the page says that whoever comes in needs a role, and where to give one; whoever comes in reads it in the place of the first steps, before they set anything up.

## Who could do what (STRIDE)

| | Who tries it | What stands against it |
|---|---|---|
| Spoofing | Somebody brings the code or the `state` of another browser; a token of another issuer, another client, or with another `nonce` | What was begun lies in the browser that began; the one check of the ID token |
| | Somebody says an address that is not theirs | Only a checked one counts, and only for somebody prepared |
| Tampering | A service names an address on this computer for its tokens | Refused, unless the service is on this computer itself |
| Repudiation | Somebody says that it was not them | Each sign-in, each change and what the service sent stand in the history |
| Information disclosure | Somebody reads logs, addresses, `people.json` | No secret is in them, only sums |
| Denial of service | Many begin a sign-in; a service does not answer | Nothing is kept of one that began; a service is asked once for all who wait, and again only after a pause |
| Elevation of privilege | A group with a name that has a role here, at another service; a push that names the first person | A group is known by issuer and name; the push touches nobody who is not of its service, and gives no role |
| | Somebody without a role gives work to an agent, or changes what it goes by, or what counts for everybody | Both are for those whom somebody here has let in, asked where a role is asked, at every use, and again at each start |

## What was left

- **A session in the ID token itself,** without one of Agenity's own: nobody could end it before its time.
- **A link between an address and a person without a yes of the service:** whoever can type an address there would be that person here.
- **Asking the service every few minutes for all people:** it is asked about whoever is here, when they are here. All others come by the push.
- **Several services at once:** two could say the same address of two people. It is one organization for each Agenity.
- **Another rule where each agent has a container of its own:** one more agent needs a place, and can need a key, wherever it runs. One rule for all is asked in one place.
- **A group "Everybody there" that Agenity makes itself,** for a service that names no groups: a group made under Users, or a role for each person, does the same and says who is in it.

## What follows

- Whoever goes from a gate to a connector gives the roles to the groups once more, for the groups are those of another issuer.
- Between the last yes and the next one somebody who was removed there is still in here: 15 minutes at most with the page open, and with only a phone up to the limit. The push makes it at once.
- Any role lets somebody in, also one to read. When it ends, what runs for them goes on until its end, hears nothing more of them, and nothing new begins.
- A project whose only owner has no role any more that somebody gave who is in is changed by the first person, and by whoever may do that in all projects.
- An agent in another place that was working for somebody without a role any more is not taken up again after a start of Agenity. Its work stays there until somebody lets
  them in or ends it.
- **Not built yet:** a list of people at an address of the service, for one that cannot send; making and switching off a user there from the page Users;
  signing out at the service too. The fields `form`, `address` and `adds` of a connector's file are read and checked, and nothing uses them yet.
- Tried with a service made for the tests, with real signatures and in a browser (`internal/auth/signintest`, `web/tests/sign-in-program.spec.ts`), and not with a real one yet.
