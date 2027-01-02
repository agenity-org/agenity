# 0089: The phone has the places of the page

- Status: accepted, 2 January 2027. It replaces point 8 of [0038](0038-the-phone-shows-the-same-agenity.md) (five places) and goes on with its points 3, 6, 7 and 10
- Patterns: one source for the rules, in plain files that the page and the app read (no second implementation); a read model for each place, asked for by the
  name of a project; stale-while-revalidate with its age shown; an outbox for an answer that is given without a line, effectively once by the ID of its question;
  least privilege for what a phone may ask; a way of graceful degradation for each route that an older Agenity does not have
- Builds on: one filter ([0074](0074-one-filter-at-the-top.md)), the Inbox ([0065](0065-the-inbox-holds-what-needs-a-person.md)), one page for the agents
  ([0078](0078-one-page-for-the-agents.md)), what an agent did ([0069](0069-what-an-agent-did-stays.md)), the eight steps ([0082](0082-the-whole-way-of-a-ticket.md)),
  the Library ([0068](0068-what-agents-make-lies-in-the-library.md))

## The problem

The page has an Inbox, one page for the agents and one filter. The app still had the frame from before: Talk beside Team with the same agents in both, a choice of
the project on each place, and what waits for the person between the messages. Whoever knows the page had to learn the phone anew.

## The decision

**1. Home, Inbox, Agents, Board, Library stand in the bar, and More behind the picture of the person,** at the top right. The page has all six in its bar. The bar of
iOS shows five: with a sixth it puts the last two behind a "More" of its own, with its own list and its own head (`moreNavigationController`, which
`react-native-screens` passes on). So More is where the page has the person, and the system folds nothing away. The address of each place is the one it had.
Talk, Team and "all conversations" went up in Agents.

**2. One filter above everything,** with the project as its first kind. A place says which more kinds it offers, and the choice of the project is one for all
places and is kept over a restart. What the filter means (its words, which kinds go together, what a choice sifts out) is read from `web/src/lib`. A place about
one project at a time says which one it shows, when no project is chosen. There is no other choice of a project in the app.

**3. The Inbox is the page's**: For me, I asked, Done, the order, the words, and a form for each kind of question. Its number stands at the bar, so there is no bell. An
answer that is given without a line waits and goes out by itself; the question is then marked as answered, and the first answer counts. Nothing of the Inbox is
written to the phone. A message that stands in the Inbox is not in the conversation too. The answer in the notification stays as it was (0038, 11 to 13). A tap on one
leads to the thing in the Inbox, and the number at the icon is the Inbox's, also while the app is closed.

**4. An agent opens with its chat,** then Steps, Results and Record. The wave in the message field begins the live conversation. A phone has no terminal (0038, 6).

**5. Home and the Board take their numbers from the page's own code.** Home says how far it is, each number beside its whole, with the burn-down whose moment one
drags. The Board has Backlog, Sprint, Pipeline with the eight steps, and Estimate. It is read and not changed (0038, 7).

**6. The Library has Artifacts, Files, Memory and Sources,** to read. What an agent has made is shown as a table, a text or a picture. A page or a drawing that an
agent wrote is a program of somebody else: the page shows it in a closed frame, the app has none and says where it can be seen.

**7. More has three groups:** the work, the person's own things, the places of the organization. Voice, when to tell me, appearance and this phone are screens of the
app. Users, Connectors, Places, Rules and Records open as the page, in the browser of the phone. `GET /api/v1/phone` tells the phone at which address, and only when
it is one that leads somewhere from a phone: the public address of this installation, never one of the computer itself, and never one taken from the head of a
request. Where there is none, one sentence says that these places are on the computer.

**8. Light or dark can be chosen in the app,** or as the phone has it. It is kept on the phone, as the page keeps its own in the browser.

## What a phone may ask now

A phone is its person and never more. Each new route is one that the page has, reads a project by its name, and answers somebody without a role in that project
as it does on the page:

| Route | For |
|---|---|
| `GET /api/v1/history`, `GET /api/v1/history/{id}` | The agents that have ended, and the steps, results and record of one |
| `GET /api/v1/teams/{name}/board` | The Board of one project. New, because the page's own takes the address of a repository (0038, 6) |
| `GET /api/v1/sources` | Which folders and stores the Library reads, without a key or a password |
| `GET /api/v1/phone` | Answers the address of the page too |
| `GET /api/v1/chats` | Answers the ID under which the past of each agent is kept, and the ID in the Inbox of what calls the person |

An older Agenity does not have some of these. Then the app shows the view from before, or says in one sentence that it comes with an update.

## What stays on the page

What needs a keyboard or a large picture, and what takes more rights than a phone has: a terminal, the record of a program in its own words, making or changing
an agent, moving a card, a new ticket, connecting a source, saying where an artifact stays, relations and the map of the code, two versions side by side,
automations, giving a file as an answer, and a yes that holds from now on. The six schemes of colours are the page's. The phone itself
says how large the letters are.

## What was not chosen

- **Six entries in a bar of our own.** It would look like the page, and would be the one bar on the phone that does not behave as all others do: with a
  screen reader, with larger letters, at the edge where one swipes.
- **The page inside the app** for the five places of the organization. See 0038: a page in an app needs a library, a sign-in of its own, and a network.
- **A copy of the rules in TypeScript.** Two copies differ after a month. So what was bound to Svelte and is needed here went into plain files beside it.

## Consequences

- `web/src/lib` has more files that both sides read, and a change there is tested on both.
- To have one of the five places in the app, its routes have to be opened for phones, one by one, with the rights of the page. Users and Records are lists and
  would come first. Connectors has sign-ins that end at the address of the page, so it stays in the browser.
