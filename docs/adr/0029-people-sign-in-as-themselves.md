# 0029: People sign in as themselves

- Status: accepted, 30 December 2026. What it said about projects that are common to all, about lending a subscription and about writing to a lead of somebody else is replaced by
  [0062](0062-a-project-belongs-to-people.md): a project belongs to people. The way without a gate, where Agenity itself is the client, stands in [0084](0084-single-sign-on-is-a-connector.md). Who lets somebody in, blocks and removes them stands in [0076](0076-users-groups-and-roles.md)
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
token ends, which takes minutes: with a token of 15 minutes and the minute that clocks may differ it is 16, and a stream that is open then ends
with it at the latest after `--reconnect-after`. What stays is that whoever sees a token can use it until then. So the client at the issuer has to be there for this one
Agenity: a token for another program is refused.

**3. On a PC there is a list.** The one who has the sign-in token is the first person, and the token goes on working. They let somebody in with a link: a
random code, good once and for a day, of which the file has only the sum. The browser that uses it gets a session of its own, which ends after 90 days without
use, when the person signs out, and when they are taken out. The code stands behind the `#` of the address, which browsers send to nobody. There are no
passwords. One more device of a person, and somebody who has signed out or was let back in, get a link of the same kind that is for this person.

**4. All from before belongs to the first person.** On a PC that is whoever has the token. With a company it is whom `AGENITY_FIRST_PERSON` names, by the
name that the issuer has for them (`sub`) or by an address that the issuer has checked. "Nobody said whose it is" always means the first person; so nothing has
to be rewritten at the update, a phone that was connected goes on and is theirs, and a version before finds everything where it was.

Whom the setting names *is* the first person: also when they came once before, for example before their address was checked, and also when somebody else
was it until now. What they had under their own ID comes along. Whoever was it before gets an ID of their own at that moment, and keeps the subscriptions and
phones that they have connected, and their accounts elsewhere ([0050](0050-documents-that-lie-elsewhere.md)). The log and the events say that it changed. The list keeps who was the first person, and from when until when. So what somebody has said to
Agenity itself, was asked or has kept while they were it stays theirs, and whom the setting names gets only what is from before and their own. That holds for what waits at that moment too: a
question that is open, something that goes on to an agent after its step, a yes to a plan, an answer that an agent owes them. The change happens when Agenity
starts with the new setting. When two people match it, whoever is the first person already stays it. A new address at the issuer takes nothing away from somebody who was
found by an earlier one: they are known by the name that the issuer has for them.

As long as whom the setting names has not come, the log and the events say of everybody new that they do not see what is from before, and what to set if they are meant. When it is their address and
only the issuer does not say that it has checked it, they say that. So nobody has to guess why the owner sees an empty Agenity.

Without the setting it depends on whether there is something from before: an agent, a message, a finished setup, a subscription or a phone. When there is nothing, the
first one who signs in is the first person, and the page tells them so until they have read it. When there is something, **nobody becomes the first person by being
first.** Nobody comes in, the start says which setting is missing, and the page says the same to whoever opens it and shows nothing else. The first to come would
else read the conversations and get the subscriptions of somebody whom Agenity cannot know.

**5. One table says who may call each route** (`whoMay` in `internal/runtimehttp/who_asks.go`): everybody, a person, or only the first person. A route without a
line answers nobody. A test walks all routes and is red for one without a line. What somebody may do in a project is asked after that, in one place too: a project belongs to
people, see [0062](0062-a-project-belongs-to-people.md).

**6. What carries the person.**

| | |
|---|---|
| A message, a yes or a no | who said it: in the message, in the plan, in the events, and in a message to a project of another Agenity by the name that they have here, as soon as several people use this one. Agenity counts who has written to a lead since it proposed its plan. When it was one, the yes is theirs. When there were several, the lead says whose it is, and can name nobody else |
| A phone | whose it is; it acts as this person and as nobody else, and only as long as the company lets them in (see 10) |
| A subscription, a key of a model | who connected it. That is noted before the key is stored: when either fails, there is no key, for one without a note would be the first person's. The work of nobody else runs on it, and nobody else changes it (see 6a) |
| A voice | who connected it. Everybody here speaks with it, so it is chosen by the first person and by whoever may change what counts for everybody; nobody else writes over it or takes it away. There is room for one voice at an address of one's own, so the next person takes another way until it is removed |
| A question, a decision, something to look at, what is kept "for me" | for whom it is. Nobody else reads, answers or keeps it (see 6c) |
| The conversation with Agenity itself | each person has their own. Nobody else reads it, over any route. What goes on to a project is Agenity's own short text (see 6b) |

The author of a message is who asks, and never what the request says. Only a peer from outside that is registered here speaks under its own name. Only the first
person registers one, because whoever is registered under a name gets what is written to it, and the name of an agent that is here counts for the agent.

**6a. Subscriptions of different people are never pooled.** That is a rule of this product and of those who sell the subscriptions. Pattern: ownership checked at the
one place where work gets its account, not at the places that ask for it (`internal/runtime/whose_work.go`).

- Each agent carries who ordered its work: who started it, or who ordered the work of the one that started it. A successor in a shift has the same. An agent
  from before there were people has the first person.
- It runs on a subscription or a stored key of that person: at its start, at each shift, when it comes back, and when somebody names one. When a run is on one that is
  not for it any more, it goes on elsewhere at once.
- When that person has none, or none with room, **the work waits**, and says in one sentence whose subscription it needs and where that person connects one. It never
  goes to somebody else's by itself.
- Nobody lends theirs. When it is used up, somebody else who may order work in the project takes the work over, and it goes on with theirs
  ([0062](0062-a-project-belongs-to-people.md), 3).
- Naming, moving, switching off or removing the subscription of somebody else is refused (403), for the first person too. One exception: what somebody has left who
  was taken out, the first person can remove, for nobody else could. Nothing runs on it from the moment they were taken out.
- The switch with which agents hand over by themselves holds for everybody, so it is the first person's.
- **Agenity itself** answers each person on what is theirs, and an agent on what belongs to whoever ordered that agent's work. Each person chooses its model for
  themselves. Whoever has nothing on which it could answer reads that in their conversation, their message waits, and nobody else waits for it.
- What the installation brings belongs to nobody, and all may use it. A key for a place where computers are rented is one for the whole installation, as a voice is.
- Whoever writes to a lead gives it work. So an agent that runs on what somebody has connected hears the words of nobody else
  ([0062](0062-a-project-belongs-to-people.md), 3).

We looked at two other ways. One list with a mark for "may be used by others" is a pool with a fence: a forgotten mark, and somebody pays for work that they
did not order. A program for each person would separate them best, and cost the memory of one for each ([0019](0019-agenity-is-an-agent-with-four-tools.md)).

**6b. What a person tells Agenity is theirs.** With one person alone their own words go on to a lead, for no model shall change what they want. With several people a
project is read by all of them. So only the short text of Agenity goes on, marked as passed on by Agenity, and the goal of a project that begins from a conversation
follows the same rule. The person reads in their conversation exactly what went out, and to whom. What somebody has told Agenity while they were alone here stays theirs when somebody else
comes in: the others read the short text of it, in the project, in the lists and in the search.

**6c. What an agent asks somebody is between the two.** The kinds of [0031](0031-each-kind-of-message-has-its-own-way.md) that need a person, or were decided for one, belong to one person:
a question, a decision, and something to look at. What an agent has finished, a problem and an answer in the project are for everybody there. Pattern: ownership checked
at the one place where rows and items are read, not in each view.

- **To whom a question goes.** To whoever has written to the agent and waits for its answer. Else to the person who has ordered its work. When they are not here any more, to the first
  person, so that no question goes to nobody.
- Only they see it on Home and under "For you", only their number goes up and only their phone rings. Only they answer it, take the decision back, or keep what they were
  shown. Whoever else asks for it by its ID gets the answer for one that there is not.
- The others read a line in the project: there is a question, and for whom. Else a project would stand still, and nobody could say why. The sentence about how a project
  stands says the same. The words are in no list, no search, no event, no list of the messages between agents (`/api/v1/tasks`) and no message that anybody else can read, and Agenity itself knows them only in the
  conversation of that person.
- What somebody keeps "for me" is theirs alone, and the first person does not see it on the page either. It lies in the state folder of the installation, so whoever runs the computer
  can read it there; its folder is named to nobody else. What is kept "for the project" goes to the project, which all read.
- The first answer, which says at once what is known while an agent is at work, stands at the message of whoever asked. Agenity itself writes it only when it is in the
  conversation of that person already: it does not leave somebody else for it. Else the daemon says in plain words what it knows.
- Whether a ticket works ([0035](0035-proven-poker-and-sprints.md)) is asked of one person as every other question: only their Home, number and phone call them, and only their answer is an
  answer. The ticket itself belongs to all of you, and so does what stands in it, also the reason why somebody has to look; the tool of the agent says so. The Board and the sheet say
  "Waits for you" in red to whoever was asked, and "Waits for Grace", not in red, to the others. Whoever of them has seen it can say so there. Then the question of the one who was asked is over
  as not needed any more, and nowhere stands that they have answered; whoever asked hears how the ticket stands. The daemon knows the name from the question. The log of the
  tickets keeps none ([0032](0032-one-log-and-the-rules-of-counting.md)), only that it was a person. So as soon as more than one has been here, the page and the phone say "one of you" about a
  proof, and never "you" to each of them. What a project knows ([0036](0036-what-a-project-knows.md)) is read from its repository and its tickets, and from no conversation.
- When somebody is taken out, their open questions end, and the agent hears that nobody answers and asks again. It hears from when its question was, and not what it said: what is written to it
  then, everybody in the project reads. A yes of theirs that no lead has noted yet does not hold.
- **What stays open:** the terminal of an agent shows what the program prints, also what it asks and hears. Whoever may look into its project may open it, but for an agent that has the mark of 6d for documents. An agent can also write into the team room, a ticket or a file what
  somebody has told it alone; it reads at each such answer, and before it hands over, that it does not ([0036](0036-what-a-project-knows.md), 10a), and nothing enforces that.

**6d. Whose words a message has in it is a mark, and no text.** The daemon sets it when it sends the message, for only then it is known: an answer to what one person was asked alone, or their own
words to Agenity. It stands in a column of the message (`private`) and in its task, no request can set it, and one function (`withoutWords` in `internal/runtimehttp/whose_words.go`) decides by it what
everybody else reads. So nobody hides an order from the others by writing it like an answer. While an agent waits for an answer of somebody and they do not say whether this is it, it counts as
one: the others then read that there was an answer, and see less, never more.

- **What is from before belongs to the first person.** Until then there was one person, who did not know that others would come, and no message says who reads it. So what they and an agent have said to
  each other before this version is theirs alone: whoever comes later does not see that it is there. What they wrote into the room of a project, to nobody by name or to everyone, and what agents wrote
  each other, is for everybody. A message in the room that names one agent counts as said to that agent. No time is compared: this version marks each message that a person writes or gets, so one without a mark is from before.
- **What Agenity itself tells an agent** when it goes on after a restart has the last orders of that agent in it. It is for the agent, and no person reads it, not even whoever gave the order. The lead of
  that agent reads its orders there too, but not an answer that is between it and somebody else.
- **An event says that there is an answer to a plan**, and none of its words.
- **What an agent says that has read a document which not everybody may open** ([0050](0050-documents-that-lie-elsewhere.md)) is read by those who may open it. No program sees in which sentence the
  words of a document are, so the mark is on the agent, before it gets the first passage: the persons who may open all that it has got (`only:` with their IDs; code: `internal/runtime/only.go`). From then on
  it is on each message, question, decision, note and event of that agent, on what it is doing, on its last words and on its screen, on the page and on the phone. The others read "Only Grace reads it."
  What it said before stays as it was.
  - The mark stays as long as the agent does: over a restart, for the one that goes on in its place, and for each that it starts. A new agent begins without one.
  - Whoever gets words of such an agent has its mark too, and gets none when somebody reads along there who may not open the document. To another project it can write nothing; its person does.
    An agent that is there for one task, as that of an automation, gets none: everybody can read what comes out of it.
  - Agenity itself tells such words only those persons, when they ask. A conversation in which it did passes nothing on to an agent that others read.
  - The mark is of the human, as everything here: when somebody else becomes the first person, it goes with whoever it named.
  - *What everybody reads all the same:* files, commits, tickets, plans and reviews that an agent writes. They are what a project is made of. The agent hears with each document that it writes its words
    into none of them and names the document there and its place, and the page says it before a folder is chosen.
  - When a project belongs to some of the people, that is asked first, and this mark after it: it only ever takes away.

**7. Agenity itself is one program, and talks to one person at a time.** It has one conversation and one memory of it. When somebody else writes, it finishes
its answer and begins a new conversation, with what this person and it have said lately, and with nothing of anybody else's. So one person cannot ask it for
the words of another one. What agents write to Agenity while several people are here stands in a conversation of nobody, and what Agenity makes of it goes
to the person for whom the agent works on it. The price is some seconds when two people talk to it in turns. A program for each person would cost the memory of one for each, all
the time, and that is what small machines do not have ([0019](0019-agenity-is-an-agent-with-four-tools.md)). It begins anew in the same way when the next one is answered on another subscription.

**8. Agents and phones keep their own ways in.** An agent has a credential of its own, for its tools. It is no person there, and cannot become one.

**9. Without any sign-in** (`AGENITY_AUTH_MODE=none`) everybody who comes is the first person, as before. That is for one person on their own computer.

**10. A phone lives as long as its person.** It has a key of its own and no token of the company, so Agenity does not learn from it that the company has shut
somebody out. So with `oidc` a phone counts for three days after the last sign-in of its person that Agenity has checked. After that it is refused, and says what helps:
open the page once. `AGENITY_PHONE_DAYS` is another number of days. The time of that sign-in stands apart from "last here", which each call of the phone renews. Three days
are a weekend and a day; shorter would stop phones of people who do not open the page each day, and longer would leave somebody who was dismissed on a Monday in for the week.

## Who could do what (STRIDE)

| | |
|---|---|
| Spoofing | Headers of a gate, a cookie and an ID in the address count for nothing. `alg: none`, a shared secret made of the public key, a key that the token brings along, another issuer, another audience, a token for other servers and one that ran out are refused, each with a test. A list that cannot be read ends the start: with an empty one the next to come would be the first person |
| Tampering | The first person is written down before anybody gets an answer as such. A link is gone from the file before its session exists: of two who use it at once one comes in |
| Repudiation | A message, a yes and a no carry the ID of who gave them, and the page shows the name. So do a rename, a stop, a new start, a hand-over and new instructions of an agent, and a change of the rules for all |
| Information | The conversations with Agenity itself, and what goes on from them to a project (see 6b). A test asks every route as somebody else and looks for a word of them. A link is worth something to whoever has it: it is for one use, and the list shows who came in. The log never has a token or a code |
| Denial of service | A token with an unknown key can make Agenity ask the issuer once in 30 seconds; the first one asks at once, and all who wait share its answer. Who has no subscription holds up nobody else. When the issuer is away, known keys count for a day more |
| Elevation | Only the first person lets somebody in or takes somebody out. Whoever is taken out loses their sessions, phones and links at that moment, and terminals and streams that are open end. The first person can make a link for somebody and come in as them: each person sees under "People" where they are signed in and with whose link, ends what is not theirs, and each of their browsers says it when another one has come in after it. Only the browser in which they have read that stops saying it, so whoever came in as them cannot take the word away. A browser says itself what it is called, so that is only a hint. What somebody can do in a project, and to its agents, is in [0062](0062-a-project-belongs-to-people.md) |

## What follows

- **What an installation behind a gate sets.** Agenity: `AGENITY_AUTH_MODE=oidc`, `AGENITY_OIDC_ISSUER` (as it stands in the token, letter for letter),
  `AGENITY_OIDC_AUDIENCE` (the client of the gate at the issuer), where the issuer is not reached from inside `AGENITY_OIDC_KEYS_URL`, and
  `AGENITY_FIRST_PERSON`, without which nobody comes in where there is something from before. The gate, for oauth2-proxy: `--pass-authorization-header=true`, which passes the ID token on as `Authorization: Bearer`; a
  `--cookie-refresh` that is shorter than an ID token lives; and a client for this Agenity alone. Who may come in at all stays with the gate (its groups).
- **Between the people of one Agenity stands the program, not the machine.** Whoever is let in may give work to every agent. Without containers an agent
  runs as the user of the machine and can read the state folder: the sign-in token of the first person, and what the others have said to Agenity. So
  there the first person lets in only whom they trust with their computer, and the page says so. In a container an agent does not have that folder.
  Whoever comes in only because a sign-in service knows them starts nothing there before somebody here gives them a role ([0084](0084-single-sign-on-is-a-connector.md), 12).
- A program inside a cluster that called Agenity past the gate is refused from then on.
- To go back, set `AGENITY_AUTH_MODE=none`, or start the version before: it reads everything, knows one person again, and leaves the list as it is.
  **In the version before every connected phone speaks as the owner, also that of somebody else, and all subscriptions are in one pool again.** So take the others
  out first, which ends their phones too, and then remove their subscriptions: only of somebody who is out the first person can do that. Let back in later, they connect both again. What each of them was asked and has kept stands in one list there too.
- At the update from a version that had all subscriptions in one pool nobody has said yet who connected which, so all are the first person's.
- Somebody who came in by a link and later signs in with a company gets a new ID: Agenity cannot know that it is the same person. Their phones, their subscriptions and their
  conversation stay with the old one. They connect them once more, and the first person takes the old one out.
