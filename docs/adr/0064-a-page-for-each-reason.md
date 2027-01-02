# 0064: A page for each reason one comes, and no menu inside a menu

- Status: accepted, 31 December 2026. It replaces points 7, 9 and 12 of [0034](0034-one-look-and-one-frame.md), and what 0034 says about "no second
  row of tabs" and about good and careful having no colour of their own
- Patterns: the address is the only state of the navigation; progressive disclosure; optimistic update with rollback (the star at a project); one
  source of truth for each number; adapter for the addresses of before
- Builds on: [0034](0034-one-look-and-one-frame.md) (look, words, address), [0062](0062-a-project-belongs-to-people.md) (roles, who sees which project)

## The problem

0034 made five places and put everything else under "More". Since then "More" had thirteen entries with a list of its own, State had grown to five
screens one below the other, and the conversation took a third of every page, also of a table. People said it plainly: too many menus in menus, too
much on one page, the sign-in of a model beside the sign-in of the person, and no way to see one project of ten at a glance.

## The decision

**1. A page has one reason to come.** The menu has six pages for the work, Home, Inbox, Chat, Board, Team and Library, and below them four of the
organization: People (who may do what), Connectors (what Agenity can reach: Git accounts, tools, models and voice), Places (where each part runs) and
Records (who did what). There is no other menu in the frame. A page can have one row of tabs, each with an address, and no tab has tabs.

**2. What is about the person is behind their picture:** profile, their subscriptions, when to tell them, appearance, voice, devices, signing out. A
subscription is something that work runs on, so it is never shown like a sign-in to Agenity, and never beside the Git accounts of the house.

**3. The project is chosen at the top, once for all pages.** Above every page stand All, the projects that this person keeps there with a star, and a
list of all of them with a search. Each shows how many questions of it wait for this person. The chosen one stands in the address and stays from page
to page. A page that is about one project (Board, map) leads All to Home. Who has set no star has the first three of their projects there. The stars
are kept for the person in Agenity, not in the browser: `GET` and `PUT /api/v1/me`. A star is seen at once and goes back, with the reason, when it
could not be kept.

**4. One speaks from the pages where the work is, and the page keeps its width.** At the bottom of Home, Board, Library and Agents is a field that says
with whom one speaks; the conversation itself has its own. Where one sets something up (Rules, Connectors, Users, Places, Records, the person's own
pages) it would only take room, so it is not there (since 1 January 2027). What one sends there opens the conversation beside the page, and it stays there from page to page until one closes it. On a phone it leads
into Chat. What was begun in the field stands in the conversation too, because both write to the same draft.

**5. What waits is counted in one place.** `inbox()` in `web/src/lib/chats.svelte.js`, which the server counts (0065), is what the menu, the bell, the projects, the strip on Home and
the title of the browser show. No page counts for itself.

**6. On a phone** the bar has Home, Inbox, Chat, Board, Team and More. More is a page there with all that has no name in the bar. A computer never
shows it.

**7. Good and careful have a colour now,** because a list of what runs well and what does not is read by it: `good` and `warn` in
`web/src/lib/look.js`, for each scheme, light and dark, checked for contrast like the others. A word stands beside the colour every time.

**8. The address stays the only thing that knows where one is.** `web/src/lib/address.js` holds the pages, their tabs and what lies over them. A page
and its first tab have one address. Every address of before leads to where the same stands now, with what one had asked or opened there:

| Before | Now |
|---|---|
| State `#/state` | Home: Progress `#/`, Quality `#/home/quality`, Speed and cost `#/home/cost` |
| Home, what waits for you `#/` | Inbox `#/inbox`, and one strip of it on Home |
| Talk `#/talk`, `#/talk/<agent>` | Chat `#/chat`, `#/chat/<agent>` |
| Board `#/board` | Board: at the same address the whole backlog in its order, the columns at `#/board/sprint` ([0067](0067-an-epic-is-a-milestone-of-the-git-server.md)) |
| Library `#/library`, a question or a middle in it | Library `#/library`, the map `#/map/...` |
| What Agenity knows about you `#/mine` | Library, Memory `#/library/memory` |
| More, Accounts | the person's own accounts, of every kind, `#/me/accounts`; what there is to connect `#/connectors`; where agents run `#/connectors/job/place` ([0095](0095-one-line-for-each-job.md)) |
| More, Appearance, Voice, Phones | `#/me/appearance`, `#/me/voice`, `#/me/devices` |
| More, People, Roles | `#/people`, `#/rules/roles` ([0079](0079-a-person-changes-the-roles.md)) |
| More, About | the person's own pages: `#/me/about` ([0095](0095-one-line-for-each-job.md)) |
| More, All agents, Project rules | `#/rules/limits`, `#/rules/texts` ([0080](0080-nothing-that-steers-is-hard-coded.md)) |
| More, Skills | `#/rules/skills` ([0079](0079-a-person-changes-the-roles.md)) |
| More, Checks, Clusters | a job of Connectors: `#/connectors/job/checks` ([0095](0095-one-line-for-each-job.md)) |
| State, People (record 0062) | People `#/people`, with the project chosen at the top; the faces at Home lead there |
| More, Costs and limits | Home, Speed and cost `#/home/cost` |
| More, Projects, Team room | the list at the top `#/projects`; Chat and Team `#/room` |
| New work, at the left | the button on Home, in the list of projects, and under More on a phone |

**9. The frame gives each page the same four things** (`web/src/frame/Page.svelte`): the project, the tab, the one thing in it, and how to open a
ticket or begin work. So a page can be replaced without the frame knowing.

**10. Ctrl+1 to 6 go to the six pages,** also while one writes, but not inside a terminal, where the keys belong to the program (0034, 16).

## What we decided against

- *Two rows of names, the group and then its pages.* Three models were drawn. The one with one menu needed one tap less for everything but rights.
- *The conversation beside every page from the start, as before.* It is the reason why tables and boards were narrow, and most pages are read, not
  spoken with.
- *The stars in the browser.* Then a phone shows other projects than the computer of the same person.
- *A choice of the project on each page.* It was there, on five pages, in five places. The one at the top is seen from all of them.

## What follows

- A sentence of Agenity that sends somebody to a page names it as the menu does. `web/tests/look.spec.ts` reads the page, the daemon and the phone app
  for the names of before.
- The tests go through the page with `web/tests/page.ts`: when a page moves, one line there changes.
- Pages whose own records say more: the Inbox (0065), the plan and what came in (0066), epics (0067), artifacts (0068), the history of the agents
  (0069). Until each is there, the frame shows the part of before in the new place.
