# 0078: One page for the agents

- Status: accepted, 1 January 2027. It replaces the pages Chat and Team of [0064](0064-a-page-for-each-reason.md), and the tabs and views of Team in
  [0069](0069-what-an-agent-did-stays.md). What those pages show of an agent stays as it was decided there
- Patterns: master and detail (a list at the right, and one of it in the middle, which the address names); one source of truth (who it is and how one sees them is
  in the address, and nowhere else); an anti-corruption layer at the old addresses (`lead` in `address.js` is the only place that knows them); code that is
  fetched when it is needed (the terminals are a file of their own)
- Builds on: the one filter ([0074](0074-one-filter-at-the-top.md)), the one address of a page, and the parts of every page (`web/src/parts/`)

## The problem

Chat had a list of agents at the left, beside the menu, and Team had the same agents once more with other tabs. Whoever read a conversation and wanted to
see the terminal of the same agent went to the other page and looked for it there. Who was at work stood as tiles, as terminals and as a list, and a row
of tabs held what is a state of an agent: at work, on a schedule, with an event, finished. One tab had the name of one provider.

## The decision

**1. One page, Agents, in the place of the two.** The menu has Home, Inbox, Agents, Board and Library. The bar of a phone has the same five, and More.

**2. The conversation is in the middle, and everybody else at its right.** First Agenity itself and the Team room, then the agents of the chosen project, each
with what they do or what waits for a person, then what comes by itself. Nothing stands between the conversation and the menu. The list folds to its signs and stays as one left it.
A phone shows the conversation alone, and the list opens from the name in the head.

**3. How one sees an agent is a tab of the page, and who it is stays.** Chat, Terminal, Steps, Results, Record. The address says both: `#/agents/steps/ann`. A
tap on somebody else in the list shows them the same way, where they have it. What has no conversation or no terminal has no such tab.

**4. The terminals begin as tiles.** All who work, those of the chosen project, each as it looks now. A tap makes one large, and the others stand in the list, with
"All as tiles" above them. Who has no terminal shows their last steps in the tile. A tile out of sight holds no connection.

**5. A state is a value of the filter, not a tab.** At work, stopped, on a schedule, on an event, from elsewhere, finished. Those that come by themselves and those that
are gone have a view of their own in the middle, because one searches them by other things. Agents of other providers stand in the list as all
others do, and no name of a provider is in the program.

**6. The Team room is a row of the list.** It begins with who waits for whom and since when. Whose messages one reads is the kind "Agent" of the filter.

**7. Every address of before leads to the same thing.** `lead` in `web/src/lib/address.js` has them in one table, and `web/tests/agents.spec.ts` opens
each of them.

## Where it lies

`web/src/components/agents/`: `Agents.svelte` is the page, `AgentList.svelte` the list, `who.svelte.js` says who is in it and which tabs somebody has, `Work.svelte` has the
terminals, `Room.svelte` the Team room. What one agent did, the automations and the finished ones are in `web/src/components/team/`, as before.

## What was not chosen

- **The list at the left.** There it would stand beside the menu, and a person would read two lists of names before the conversation begins.
- **A switch between tiles, terminals and a list.** Three ways to see the same, and each person would have to learn which one shows what.
- **A terminal beside the conversation.** At 1440 pixels neither would be wide enough to be read.
- **A tab "Finished".** It would be a place for one state, and the next state would want one too.

## Consequences

- The daemon still hears the names of places that it knew before: `inFront` in `here.svelte.js` translates them, so an older phone and a newer one say the same.
- An arrangement of panes that a person has made has an address, `#/watch/<name>`, and no name in the menu.
- The numbers at the tabs of Team are in the filter now, beside each state.
