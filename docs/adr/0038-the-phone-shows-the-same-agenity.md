# 0038: The phone shows the same Agenity, and does what only a phone can

- Status: accepted, 31 December 2026. It goes on from [0020](0020-a-phone-comes-in-through-a-room.md) (how a phone comes in) and [0034](0034-one-look-and-one-frame.md) (the look)
- Patterns: one source for the look and for what is worked out alike; parts with the names and the behaviour of the page's parts; an anti-corruption layer
  before Apple's and Google's recognizers; retry with backoff for what passes by itself, a way out for what does not

## The problem

The phone app had colours, letters and distances of its own, so page and phone looked like two products. And when Apple's recognizer was not available for a
moment, the app sent people to a setting that had nothing to do with it, and did not try again.

## The decision

**1. The look is read, not copied.** `mobile/app/src/theme.ts` makes the styles of the app out of `web/src/lib/look.js`. No colour, size of a letter or
distance is written out in the app. What lies on ink or on the sun says so with `<On surface>`, as `data-on` does on the page.

**2. Archivo lies in the app,** as three files, one for each weight (361 KB of a package of 17 MB), because neither iOS nor Android reads the page's `woff2`,
and React Native cannot take a weight out of a font that has all of them. They are in the package itself, so no letter changes after the first picture.
`expo-font` (MIT, 58.0.12, brought by Expo anyway) writes them into the package; nothing of it runs on a phone. Archivo is under the SIL Open Font License 1.1.
There is no slanted file: what somebody stresses in a text is strong instead.

**3. The parts have the names of the page's parts** (`mobile/app/src/parts`): Button, Rows and Row, Card, Sheet, Switch, Bar, Badge, Empty, Waiting, Trouble,
SayBox. Whoever knows one side knows the other. Three things stay the phone's own, because it does them better: a sheet is the one of the system, which one
pulls down; on and off is the switch of the system; one goes back by swiping. The signs are the page's, and a test compares them line by line.
`src/app/parts.tsx` shows every part in every state, on every ground; on a phone that address leads to the first page.

**The words stand in one folder,** `src/words`, as on the page, and what the parts say is read from the page's own (`web/src/words/parts.js`).

**4. Whoever has set larger letters gets larger ones, up to the largest.** Only headings stop at 1.7 times, as the large titles of iOS do. So no box has a
fixed height, and a row puts what stands behind it below when there is no room. The tests measure each screen at 1.35 and at 2 times.

**5. What a recognizer says is translated in one place** (`src/voice/lack.ts`). Apple's library calls four things "service not allowed" or "network" that
need four different answers. The app asks the phone itself whether it has a network, and then knows six cases:

| What is missing | Does it pass by itself? | What the person reads |
|---|---|---|
| The right to use the microphone or the recognizer | No | What is missing, and a button to this app's page in the settings |
| Dictation is off | No | The way to the switch. An app may not open that page |
| The language is not there | No | A button to choose another one |
| No network | Yes, when it is back | At once, because it helps to know |
| The microphone is taken, by a call or another app | Yes | Only after five seconds |
| The recognizer is not available for a moment | Yes | Only after five seconds, and that the app goes on trying |

What passes is tried again after a half, one, two and four seconds, then each five, and at once when the network comes back. Meanwhile the screen says
"One moment", never "Listening". What does not pass is tried once more when the person comes back from the settings: the conversation waits for that and does
not end, since nobody is listening while it waits. In all six cases one tap leads to the chat, to write instead.

**6. A phone reads a project by its name, never a repository by its address.** What it may ask lies below `/api/v1/teams/{name}/`: the course of the project
(0037), the sheet of one ticket, the Library. It reads the chats of these projects already, so this shows it no more than it may see. The routes of the
page for the board take the address of any repository that the Git accounts of the installation can read, so they stay shut for phones: whoever finds a phone
must not find more than its projects. The board on the phone is therefore looked up in the course, with the same code as on the page (`web/src/lib/course.js`).

**7. The phone changes nothing on the board.** No card is moved there and no size is changed. What a person does on the phone is to answer, to write and to
speak. Where a route is not there, because Agenity is older, the screen says so in one sentence and shows no number.

**8. Five places, and one bar at the foot:** Home, State, Talk, Board, Library, as in the prototype. All else stands under "More": the chats with each agent,
the team of each project, the settings. Only Home has a number, and it is `for_you` as the daemon counts it. What one has not read has no red number, since
nothing waits for the person there.

**9. There is one moment for the whole app** (`src/moment.ts`), and it has two values: the one under the finger, and the one where the finger came to rest.
Only the picture that one drags follows the first. The bar that says "you look at the past", Home, the board and the lists take the second, so nothing comes or
goes above the finger, and Home is asked once and not for each picture. The lines of the burn-down are drawn once for a width; while the point moves, a window
over them gets wider or smaller. The Library shows what is known now, and says that while the rest of the app is in the past.

**10. An older Agenity stays usable.** Each route that is not there answers 404. Then the app shows the projects, how far they are and the board from
`/progress`, as it did before, and says once that the rest comes with an update. Only in that case the app still counts by itself (`web/src/lib/progress.js`).

## What we decided against

| Instead | Why not |
|---|---|
| A web page inside the app | It cannot be there without a network, does not follow the letters of the system, and feels like a foreign thing in the hand |
| A library of parts (React Native Paper, Tamagui) | It brings its own look. Twelve small parts are less than the code to talk it out of that |
| A library for charts (Victory Native, react-native-gifted-charts) | One line, one band and one point, which have to say the same as on the page. They are 150 lines on `react-native-svg`, which the signs use already |
| The board of the page's route `/kanban` on the phone | It takes the address of any repository, see 6 |
| The library `expo-network` | One question, "is there a network", is ten lines in our own module, which is there already |
| To ask whether dictation is on | iOS has no public way to ask. The recognizer's own no says it, and only that no is believed |
| To open the page "Keyboard" of the settings | The address for it is not public, and Apple refuses apps that use it |

## What follows

- `mobile/app` reads two folders of the page: `web/src/lib` and `web/src/words`. Whoever changes them runs the tests of the app too; CI does.
- The meaning of two sentences of the recognizer's library decides between two cases. A test reads them in the library itself and fails when they change.
