# 0074: One filter at the top, for every page

- Status: accepted, 1 January 2027. It replaces the row of projects at the top, and the fields, lists and chips with which each page was filtered
- Patterns: one source of truth (what is chosen is in the address, and nowhere else); dependency inversion (a page hands in what it can be filtered by, and
  the filter knows no page); progressive disclosure (one button, and the kinds behind it)
- Builds on: the address of a page (`web/src/lib/address.js`, `here.svelte.js`), the parts of every page (`web/src/parts/`), and who sees which project
  ([0062](0062-a-project-belongs-to-people.md))

## The problem

Every page had its own way to choose: a row of chips, three lists, a field, a second choice of the project. Each took a row of its own, looked a little
different, and held for that page only. With a project chosen at the top, some pages still showed the others. And above what a page is for stood its title, a
sentence, its tabs and its choices, one below the other.

## The decision

**1. One filter, at the top, for every page.** It stands where the projects stood, and the project is its first kind. What is chosen stands beside it, each with
a cross. Two letters find any value of any kind, and Enter takes the first. The projects used last stand first, with the number that waits in each;
where none was used yet, the ones with a star.

**2. A page hands in its kinds, and nothing else.** `offers(() => [kind, ...])` in `web/src/lib/filter.svelte.js`: a name, its options with how many there are of
each, and what it says where nothing is chosen. The order of a list and words to look for are kinds too. The filter draws them, writes what is chosen into the
address, and takes them away with the page. No page has a field, a list or chips of its own for this. Whose a thing of the Library is, "Mine", "Projects" or
"Organization", is a kind too, for all of its parts.

**3. The address holds it.** `?project=shop&kind=bug#/board/backlog` shows the same to whoever opens it. The project stays when the page changes. The kinds of a page
belong to it, and are there again when one comes back to it with the same project.

**4. The project holds on every page.** Also in Team, People and Records. A page that is about one project by its nature (its rules, its code, a room) says at the
top which one, also while none is chosen (`aboutOne`), and the filter has no cross there.

**5. The head of a page is one row.** Its title, its tabs, its choices and its button, in that order (`parts/Page.svelte`). What a page is for is said by its
title, and no sentence stands below it. With a mouse a control there is 34 pixels high, by touch 44. On a phone the tabs have a second row that goes sideways.

**6. A choice stands at the right end of what it belongs to**, and never in a row of its own below it.

**7. Two tests hold it for all pages** (`web/tests/one-filter.spec.ts`). They take the pages from `lib/address.js`, so a new one is in them by itself. At 1440 by 900
what a page is for begins at most 130 pixels below the bar. And with a project chosen no page has a name or a ticket of another one.

## What the filter does not have yet

Who a ticket is for and its labels are kinds of the backlog, because the Git server says them for tickets. Agents, artifacts, records and connections have neither,
so these two are not among the kinds of every page.

## What was not chosen

- **The filter kept in the browser.** A link would show something else to each person.
- **A bar with filters on each page, all of one kind.** It would look the same everywhere and still take a row on each page, and the project would be chosen twice.
- **The kinds of all pages at all times.** Somebody who chooses a state in the Library would see nothing happen.

## Consequences

- To change the project takes one tap more than before. So the last ones used stand first, and two letters find any of them.
- What is chosen is seen on every page, also far down in a long list, because the bar stays.
- The choice of an agent in the room of a team, and the list of what waits over all projects, are still on their pages.
