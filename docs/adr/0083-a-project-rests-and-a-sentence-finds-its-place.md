# 0083: A project can rest, a sentence finds its place, and so does what has no project

- Status: accepted, 1 January 2027
- Patterns: one source of truth (the pause is one fact of the project, read wherever work begins, and no second state machine of the agents); at-least-once
  delivery with a stable ID for what waits, so effectively once in the conversation; an additive step of the database; for the sentence, rules in
  the page with a guess that can be seen and overruled (no model, no call), and an idempotent second try; for what has no project, plain rules too, one write for each yes, and a memento that puts it back
- Builds on: the list of messages for a later conversation ([0071](0071-a-ticket-begins-a-new-conversation.md)), who may do what in which project
  ([0062](0062-a-project-belongs-to-people.md)), routines ([0060](0060-automations-come-do-one-thing-and-are-gone.md)) and the page Agents
  ([0078](0078-one-page-for-the-agents.md))

## The problem

Somebody who wants a project to stand still for an afternoon had to stop its agents one by one. That cut off their steps, a routine started the next one, and what anybody wrote began them again.

Whoever pressed "New work" always got a project, or wrote to the lead of one. A question, a small task and something that comes back every Monday had to find another page first.

What agents make for somebody outside of a project lay in one long list. Nobody moves a thousand things one by one, so nobody moved any.

## The decision

1. **A pause belongs to the project, not to its agents.** The row of the project holds who paused it and since when. Nothing is written to an agent, so nothing has to be taken back when the project goes on, and one that joins it later cannot be forgotten.
2. **A step is never cut off.** What an agent has got before the pause belongs to its step, also a second message that its program already holds. When that is done it begins nothing new.
3. **What is written waits where it waits already.** Messages for a later conversation have a list of their own in the row of the agent, which survives a restart. A paused project uses the same list, up to 500 messages for each agent. When the project goes on they arrive in the order in which they were written, each under its own ID, so no agent gets one twice. Whoever writes reads at once that the project is paused.
4. **Agenity itself is held too:** its reminders, moves, checks, and the word that an agent goes on after a restart. Two kinds pass, because they belong to a step that has begun: the first page of a conversation that just started, and what an agent needs to take over from another one.
5. **Nobody starts an agent in it.** A new agent, a start, a fresh start, another program or subscription, and starting the team again are refused with a sentence that says where the project goes on. Agents that a restart of Agenity ended come back, and wait.
6. **A routine of that project is skipped and says so.** "Run now" is refused. A run that was to be tried again waits, and one that works ends its work.
7. **Whoever may order work there pauses it and lets it go on.** Who pauses first is the one that the page names. Both are events of the project, and both stand in the records.
8. **New work says what it makes of a sentence, and one tap makes something else of it.** Four things are possible: a small task that Agenity itself does in its chat, a ticket in the project, a new project, a routine. Each is offered only where it can be done. What the person has said holds, whatever the words are after that.
9. **The guess comes from plain rules over the words**, in `web/src/lib/sentence.js`: words of a time that comes back are a routine, a question is a small task, "an app", "a website" a project unless one is chosen. Everything else is what it was before, work in the project. The rules are wrong at times. That is cheap, because the guess stands in sight before anything is sent.
10. **A wish in a project is a ticket before its lead hears of it**, with title, text and kind, and the lead gets the words with its number. A second try makes no second ticket. Where the Git server makes none, the lead gets the words alone and the page says why. A lead that has to begin first asks before it makes tickets, as before.
11. **A routine has one form and one call** ([0060](0060-automations-come-do-one-thing-and-are-gone.md)): it opens over New work, filled in, and the words are gone from there only when the routine exists.
12. **What lies in no project is sorted by plain rules over its words**, in `internal/artifacts/loose.go`, and each thing is in one part: left behind by somebody who is gone; the name of a project stands in its title or its path; it shares two words or more with one ticket of a project; its person was asked where it stays; nobody has changed it for 30 days; three or more share a word that says something; the rest. With the same things the same parts come. Of what stays with its person anyway, nothing is proposed.
13. **One yes moves all of a part, and can be taken back.** It changes where the entries belong, in one write with the yes itself, and moves no file. The yes keeps where each of them was. Taking it back puts back what nobody has touched since, and says how many that are. What is put away is not deleted: lists leave it out, a search finds it, and a new version brings it back.
14. **Everybody sorts what is theirs.** To put something into a project needs the right to order work there. What somebody left behind is sorted by the first person, who reads how many there are and no title.
15. **What becomes a project goes along with New work** and moves when the project has begun, so nothing lies in a project that never came. Agents in no project that had nothing to do for an hour are stopped with one yes and started again with another; nothing more about them is kept.
16. **The way back in time has a sign of its own.** Until now one began it only at the picture of the burn-down ([0037](0037-every-moment-of-a-project.md)). A clock beside the tabs of a project goes back one day, from each tab, and the bar that says which moment is shown goes on from day to day, never to before the project began. There is still one moment for the whole app, and it stands in the address.
17. **A project that nobody owns any more stands on the page of the people too**, for the first person, with "Choose an owner". The list of all projects has it as before, and who may choose does not change ([0062](0062-a-project-belongs-to-people.md)).
18. **The end of the Team room stays in sight.** What stands above the messages comes later than they do. The box of the messages watches its own height and
    goes to its end again, as long as the person has not scrolled up.
19. **Record says each thing once.** What the head of an agent holds (its name, project, state, ticket, program and model, and the place where it runs
    elsewhere) is not in the list below it, and the button for another program stands in the head alone. In the arrangement with terminals, where no head stands
    above it, the same list is complete.
20. **The files under Results are rows of the page.** The box with a height of its own is gone. A long folder begins with twenty files and a button for all of
    them. A file opens in the place of the list, at each width, and "All files" leads back to its row. In the arrangement with terminals the list and the file
    still stand side by side.

## Where it lies

`internal/runtime/paused.go` and `internal/runtimehttp/pause.go`; `POST /api/v1/teams/{name}/pause`; the columns `paused_by` and `paused_at` of the projects (step 057); `Options.Paused` of the routines. On the page `web/src/lib/pause.svelte.js`, the button in `components/agents/Agents.svelte`, the line in `components/state/Paused.svelte`. The sentence: `web/src/lib/sentence.js`, `components/ws/LeadStart.svelte`, and `from` in `components/team/NewAgent.svelte`. What has no project: `internal/artifacts/loose.go`, `internal/runtimehttp/loose.go`; `GET` and `POST /api/v1/loose`, `POST /api/v1/loose/{id}/back`; the column `away` and the table `library_yeses` (step 057); `components/library/Loose.svelte`.

## What was not chosen

- **To stop every agent and start them again.** It cuts off steps and loses what stands in a program's own list.
- **A pause of each agent, set for all of them.** The next agent, and the next start of Agenity, would not know of it.
- **To hold the screen of an agent.** Somebody who types into a terminal does it with their own hands, and a pause does not stop them.
- **A model that sorts the sentence.** It takes seconds and tokens, it needs a line, and it is wrong at times too.
- **A project that collects what has none.** People would have to know which one, and small things would look like work of a project.
- **To sort by itself over night.** Somebody would find their things moved without having said so.
- **To ask first what it shall be.** That is one more question for everybody, to spare a tap for a few.

## Consequences

The checks of what was handed in already go on, since no agent works on them; what they say to an agent waits. A project that is paused for days collects messages, and its agents read all of them when it goes on.
