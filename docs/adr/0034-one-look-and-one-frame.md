# 0034: One look, one set of parts, and a frame with five places

- Status: accepted, 31 December 2026. It replaces the look of `docs/DESIGN-SYSTEM.md` for the page; that document holds for the command line only
- Patterns: design tokens named after their job, with one source for page and phone; a small set of own parts instead of a library; progressive disclosure; the address as the only state of navigation; list and detail;
  views that are loaded when they are needed, and before that while the page rests

## The problem

The page had three sets of colours for the same things, each view its own buttons, menus and dialogs, and texts of 11 pixels. What needs the person had
the same colour as what merely is new. And whoever opened a project stood in front of seven names for views in two rows.

## The decision

**1. The look is one file.** `web/src/lib/look.js` holds colours, letters, distances, sizes and motion as plain numbers, so the phone app can read the
same file. `web/src/styles/look.js` makes CSS of it while the page is built, and `web/src/layouts/Look.astro` puts that into the head. So the right look
is there before the first thing is drawn, also for whoever has chosen dark on a light device.

**2. A colour is named after its job:** ground, ink, soft, line, edge, tint, sun, red, sea. Two rules carry the page:

- **Red is only what needs this person:** a question, or something that went wrong and is theirs to do. Nothing else is red, so one glance is enough.
- **The sun is Agenity itself and the place where one is.** It carries dark letters in both looks.

There is no green for "good" and no yellow for "careful": what goes well needs no colour, and what does not is said in words. A part that lies on ink (a
question) or on the sun says so with `data-on`, and all names inside it mean the colours that can be read there. The same parts work on all three.

**3. The letters are Archivo,** as a file of our own (SIL Open Font License 1.1, 39 KB for Latin, 33 KB more only for a page with letters such as "ł").
One file with all weights is smaller than one for each of the three that we use (45 KB). No other server is asked. Until it is there, the letters of the
device take the same room, so no line jumps.

**4. The parts are in `web/src/parts/`, each one once:** Button, Rows and Row, Card, Sheet, Menu, Switch, Bar, Badge, Empty, Waiting, Trouble, SayBox, Fold (one of several things to set) and Field (what one writes or chooses, with its name). They
are built on what the browser has (`<dialog>`, radio buttons, `role=meter`), so the keyboard and a reader of the screen work without code of ours.
`/parts/` shows all of them in all states. `tests/look.spec.ts` measures them there: contrast, 44 pixels for a finger, three widths, light and dark, right
to left, less motion, the keyboard alone.

**5. Every text is in `web/src/words/`,** a file for each view. A view does not hold a sentence itself, and a test reads every component for one. So a second language is a second folder.

**6. The old names of colours are gone.** For a day a bridge in `web/src/styles/base.css` led each to one of the new ones, because several people worked on views at the
same time. With the last view in the new look it went, and a test refuses a name that the look does not have.

**7. There are five places, and each says what it is for:** Home (what waits for you), State (how far it is), Board (which ticket is where), Team (who works),
Library (what is known). Talk belongs to all of them: from 1,240 pixels on the conversation stands at the right of every place, below that it is a place of its
own, on a phone in the middle of the bar. On a phone the chart of State is the head of Home and the rest of it one tap below, because five places are what a thumb can tell apart. A project without a ticket has no chart; there Home says in a sentence how it stands (record 0031). Projects and
More come after a line. Two places say from afar that something waits: Home has the number of the questions, and Team a red dot while an agent goes on only when this person does something, such as signing in again (`needs` in the list of the conversations, `internal/runtimehttp/needs.go`, for the page and the phone app; of several people only the one hears it who has connected the subscription). What is only new, a black dot on Talk says. No place has a second row of tabs. What stands on a place is not repeated beside it: while Home shows the card of a question or of something
to look at, the conversation has its words and a line that leads there (`onHome` in `web/src/lib/home.svelte.js`). Home says itself what it shows, so no width of the screen is asked.
Since record [0064](0064-a-page-for-each-reason.md) the places are Home, Inbox, Chat, Board, Team and Library, with People, Connectors, Places, Rules ([0075](0075-a-person-sets-the-rules.md)) and Records below them.

**8. The address is where one is** (`web/src/lib/address.js`, `here.svelte.js`). `/app/?project=shop&at=...#/agent/tester/files`: behind "?" what holds for the
whole page, the project and the moment (record 0037), behind "#/" the place. Every link is a plain link, so it can be opened beside, sent and gone back to, and a reload stands
where one was, also as far down. New work, a ticket and a source of the Library lie over the place one was at, and closing them leads back
there. A ticket names its project itself, so one can open it over the Home of all projects without leaving that. At an earlier moment (record 0037)
a ticket has no sheet, for the sheet says what is now; the board of that moment shows its card. An address of before 0.38 leads to where the same stands now.

| Address | What it shows |
|---|---|
| `#/`, `#/state`, `#/board`, `#/team`, `#/library` | the five places |
| `#/talk`, `#/talk/<agent>`, `#/room`, `#/room/<number>` | the conversations, one of them, what the agents of the project write each other, only what names this ticket |
| `#/agent/<name>`, `/files`, `/about` | the terminal of an agent, the files it changed, what is known of it and what was asked of it |
| `#/watch/<name>` | terminals and other panes side by side, in an arrangement of one's own |
| `#/library/<question>/<id>` | what the Library answers, and what stands in the middle of its map; the second one also without the first |
| `#/ticket/<number>`, `#/document/<id>`, `#/new` | a ticket, a source of the Library, new work, each over the place one was at |
| `#/projects`, `#/more`, `#/settings/<section>` | all projects, and what one sets |

**9. A second tap on a place leads to its beginning.** The bar remembers where one was in Talk and in Team: one tap from anywhere shows the last conversation or the terminal
of the last agent, one more the list. That is how the bars of phones work, and it keeps the promise of one tap without a sixth place.
Since record [0064](0064-a-page-for-each-reason.md) this holds for Chat in the bar of a phone; every other name leads to the beginning of its page.

**10. Side by side is one thing of Team, not the frame of everything.** The panes that can be split, moved and saved stay as they were, at `#/watch`. Until now the whole page was made of them, and
that is why each view had to carry a head, a menu and a drag. The usual views Chat, Project, Team room and Board are places now and leave the list of arrangements, unless a person has changed them. The panes Mesh and Tasks
go: who has asked an agent for what, and what it has not answered yet, stands at the agent, in words.
An arrangement is made on one screen and looked at on others. So as many of its panes are in sight as one can read, which for a terminal is 60 columns and ten lines (`fitTo` in `web/src/components/ws/layoutWs.js`): those without room beside each other
stand one above the other, and those without room there share a place, one at a time, with their names above it. What was made stays as it is. Only the room counts, never what a terminal measures of itself, so nothing changes back and forth.

**11. What a place needs is loaded with it.** The terminal, the settings and the way to begin are pieces of their own (dynamic import). While the page rests after the first
view it fetches them, so a change of place waits for nothing.

**12. What stands beside a place is about the same project.** The conversation at the right is the one with the lead of the project on the page, and changes with it (`goesWith` in `web/src/lib/chats.svelte.js`).
Two conversations stay: the one with Agenity itself, which is about all projects, and one that the person opened while the page was about this project. Beside a project in which nobody is stands Agenity itself, or nobody, never the lead of another one. What was begun to write is kept for each agent.
Since record [0064](0064-a-page-for-each-reason.md) the conversation opens beside a page when a person begins one there, and not by itself on a wide screen.

**13. An agent and a project have one name.** `agent` and `called` in `web/src/words/home.js` say it, for the page and the phone app, and `calledOf` in `web/src/lib/chats.svelte.js` is how a view asks. "lead", "lead-2" and "shop-lead" are
handles that nobody chose, so such a lead is called what it is, "Tech Lead", and "Tech Lead of shop" where nothing beside it says of which project. A name that a person gave wins everywhere. The handle stands where one needs it: under About and in the Team room.
The agents without a project are in one that the daemon calls "default"; no person reads that word. A model has one name too, "Opus 5.6": the daemon makes it (`NameOf` in `internal/register`) and hands it on beside each ID, and a page shows no ID.

**14. A late answer moves up under its question** when the person has written something in between, and one line stays where it came in. When nothing of the person stands between, it stays where it is and names the question.
Moving always would let the newest line jump away from whoever reads at the end.

**15. The live conversation is the same conversation, in the night.** While somebody speaks with Agenity the conversation has the surface `night` of `web/src/lib/look.js`, dark in both looks as in the phone app. The newest words are large, if they
are not more than 280 letters, and what was said before stands back. A wave (`web/src/components/chat/Wave.svelte`) moves with the microphone and with the voice that reads. The prototype lays this over the whole screen. Here it stays where the
conversation stands: so one speaks about the board that one sees, reads back, writes a word that nobody shall hear, and on a phone goes to another place while the conversation goes on.

**16. A terminal takes every key but one.** Tab, Escape and F6 belong to the program in it, and whoever has no mouse still has to get out (WCAG 2.1.2). Ctrl+M leads out, to a button of the same pane from where Tab goes on and Enter leads back in. To a terminal
Ctrl+M and Enter are the same byte, so no program can miss it. VS Code has the same key, but there it changes what Tab does until it is pressed again: here nobody has to remember in which state the page is. A line below the terminal names the key while the keyboard is in it.

**17. The pages for visitors have the same look, and no program of their own.** `web/src/layouts/Layout.astro` puts the head of the app (`Look.astro`) into each of them, and `web/src/styles/visitors.css` holds only what a page has that one
reads from top to bottom. The two pages that the daemon draws by itself (`internal/rooms/page.go`) may load nothing, so they carry the values with them, and `web/tests/look.spec.ts` compares those with `look.js`.
Their words are in `web/src/words/visitors.js` and promise nothing: what is planned does not stand there, and what stands there about another product can be read at its own page, with the day on which somebody read it. The pictures in
`web/src/pictures` are the page itself, taken by `web/tests/pictures.spec.ts`, which turns red when the colours change and the pictures do not. `/brand` and the mark in the tab are made from `look.js` too (`web/src/lib/brand.js`).

**18. What somebody wants goes to whoever has it already.** Before anything new begins, the form says in one sentence who gets it, and the usual answer is the one that keeps
one repository in one project: its lead gets a message. The other way, a second project on the same code, is one step deeper (progressive disclosure) and says what it means. Agenity itself has the same rule.

**19. What is known stays, and a trouble is told once.** Each answer of the daemon is kept in the memory of the page (`web/src/lib/kept.svelte.js`): a place shows it at once and asks again meanwhile, and without a line it stays, with how old it
is (stale-while-revalidate, and stale-if-error). Whether there is a line is known in one place (`web/src/lib/line.svelte.js`, which hears of every call) and said in one line above everything. So no place has a sentence of its own for it, and
none has a button to try again: it goes on by itself. What the daemon itself cannot do is one sentence with what the person can do (`internal/trouble`); the words of a database stay in the log.

**20. What somebody wrote is theirs until it has arrived or they throw it away.** Every box in which a person writes to an agent, an answer or a wish takes its words from `web/src/lib/written.svelte.js`: `draft(place)` for what they
began, `sends()` for what they sent. The second is an outbox in the browser: one after the other for each agent, at least once, with pauses that grow. The page gives each message its ID and the daemon keeps it under that ID, so a second one is
heard once (`internal/runtimehttp/once.go`), also after a restart. What the daemon refuses waits for the person and is never sent again by itself. All of it lies under the person who wrote it, a message says whose it is and the daemon
does not take it in the name of somebody else. A sign-out deletes it, and so does another person who comes in there: this can be a computer of many, and it lies there as plain text. A sign-in that only ended deletes nothing.

**21. The person chooses the colours.** `SCHEMES` in `web/src/lib/look.js` holds six: Ocean, Forest, Clay, Violet, Graphite and Sun, the yellow one that the
app began with. Each has the same names for light and dark, so no view knows which one is shown, and the two rules of point 2 hold in all of them: the sun is
Agenity itself and where one is, red is only what needs the person. A scheme also says what is written on its sun, and it can give the head of a page a pale
ground of its own, because a whole head in a strong colour is loud, and was the first thing that a person asked to change. `web/tests/look.spec.ts` measures every pair of colours in every scheme, so a
seventh is a few lines and a green test. The choice stands under More, Appearance, holds in that browser as light and dark do, and is there before the first thing is
drawn. Who has chosen nothing sees `SCHEME`, which is Ocean. The phone app shows that one too; choosing there comes with its next version.

**22. The page has the whole screen of a phone, and keeps clear of what the phone takes of it.** `viewport-fit=cover` stands in `Look.astro`, and `base.css` calls the notch and the line at the bottom `--in-top`, `--in-bottom`, `--in-left`
and `--in-right`. The frame adds them once for all places; a sheet, a menu, the way in and the pages for visitors, which lie at the edge by themselves, add their own. `web/tests/notch.spec.ts` gives the browser the numbers of an iPhone and
looks at each word and each button.

## What we decided against

| Instead | Why not |
|---|---|
| A library of parts (Bits UI, Skeleton, shadcn-svelte) | Twelve parts on top of what the browser has are 24 KB with their page of samples. A library brings its own look, which one then has to fight |
| Tailwind | Every view would hold its own numbers again, which is what we want to end |
| CSS only as the source of the look | The phone app is React Native and cannot read CSS |
| Three files, one for each weight | 45 instead of 39 KB, and three questions instead of one |
| The ring of the keyboard in red | Red is only what needs the person. The ring has the colour of the letters, which is seen on every ground |

| A router from a library | Sixteen addresses are 60 lines. A library brings loading, guards and nested layouts for which there is no use here |
| Real paths, `/app/board` | The page is one file inside the program, and visitors' pages lie beside it. The server would have to answer each path, and a sign-in gate in front would have to know them |
| The place in "?" too | A link with another "?" loads the whole page again |
| Talk as a window over the page, as the bubbles of shops | It covers what one speaks about |
| The conversation that one had last beside every project | Two leads are called the same, and whoever writes "stop that" tells the wrong one |
| The handle of a lead as its name on all pages | "lead-2" says nothing to a person, and nobody chose it |
| What was not sent kept by a service worker, or in the daemon as a draft | A worker sends when no page is open, also after somebody else has sat down there. A draft in the daemon is what the daemon cannot take while there is no line |
| "Not sent" and a button, as before | Most of it is a line that is back a minute later. The button stays for what was refused, where sending again needs a person |
| Home, State and Library in panes as well, so that all can be combined | Every view would need a head and a way to be too small. The one who wants terminals beside the board has `#/watch` |

## What follows

- A new dependency: none. The font lies in `web/src/fonts` with its licence, and a release names it in `THIRD_PARTY_NOTICES`.
- Whoever changes the first colours takes the pictures for visitors anew: `PICTURES=1 npx playwright test -c playwright.page.config.ts pictures` in `web/`.
