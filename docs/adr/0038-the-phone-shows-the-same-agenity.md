# 0038: The phone shows the same Agenity, and does what only a phone can

- Status: accepted, 31 December 2026. Its point 8, the five places, is replaced by [0089](0089-the-phone-has-the-places-of-the-page.md). It goes on from [0020](0020-a-phone-comes-in-through-a-room.md) (how a phone comes in) and [0034](0034-one-look-and-one-frame.md) (the look)
- Patterns: one source for the look and for what is worked out alike; parts with the names and the behaviour of the page's parts; an anti-corruption layer
  before Apple's and Google's recognizers; retry with backoff for what passes by itself, a way out for what does not; stale-while-revalidate with its age
  shown (the start); one note for what comes close together, and an answer that names its question, so that saying it twice does no harm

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

**8. Five places, and one bar at the foot:** Home, Board, Talk, Team, Library, as in the prototype and on the page at the width of a phone. All else stands
under "More": the chats with each agent and the settings.

- **State is the head of Home.** The burn-down stands there, and one finger does two things with it: drawn sideways it goes back in time, a tap opens State,
  with every question below the same picture. "How far it is" stands under it for whoever cannot tap a picture. State keeps its address, so a link to it still
  opens it, and the way back leads to Home.
- **Team shows who works on a project**, on which model, on which ticket, and what it has cost. The room, the roles and the cost stand below.
- **Two signs are red, and each says something else.** Home has a number: the questions that wait, `for_you` as the daemon counts it. Team has a dot without a
  number: an agent stands still until the person signs in again or pays. It is `needs` of `GET /api/v1/chats`, which the daemon decides (`needsOf`) and the page
  reads as well, so both show it at the same time. A limit has none, since it ends by itself. With several people only the one who has connected the
  subscription is told, because nobody else can sign in to it. With several projects the dot stands at the name of that project, too.
- What one has not read has no red sign, since nothing waits for the person there.
- The prototype shows at each agent its memory, "Watch" and "Continue with …". A phone has none of the three: the memory is not measured for one agent yet,
  and a terminal or a change of the model is not open to phones (6, 7).

**9. There is one moment for the whole app** (`src/moment.ts`), and it has two values: the one under the finger, and the one where the finger came to rest.
Only the picture that one drags follows the first. The bar that says "you look at the past", Home, the board and the lists take the second, so nothing comes or
goes above the finger, and Home is asked once and not for each picture. The lines of the burn-down are drawn once for a width; while the point moves, a window
over them gets wider or smaller. When a project is done is said as on the page (0037), and only of now. The Library shows what is known now, and says that while the rest of the app is in the past. A source of it opens in the app,
at its place, because the Git server of a project is often not to be reached from a phone. What a proof has shown comes over the line as well, as a picture.

**10. An older Agenity stays usable.** Each route that is not there answers 404. Then the app shows the projects, how far they are and the board from
`/progress`, as it did before, and says once that the rest comes with an update. Only in that case the app still counts by itself (`web/src/lib/progress.js`).

**11. What rings is what the daemon calls a call** ([0031](0031-each-kind-of-message-has-its-own-way.md)): an open question, and an answer that the person
waits for. The first one rings at once. What comes within the minute after it goes into the same note without a sound, which then says "2 questions for you".
When one of them is answered elsewhere, the note is about the other one again; when none is left, it goes, and what comes after that rings anew. This is
worked out in `mobile/core/waiting.go`, once for both phones, and the phone only draws it.

**12. An answer is given in the note.** The choices of the question are its buttons, the one that the agent names first is the first, "You decide" is always
among them, and there is room for own words. It goes to `/for-you/{id}/answer` with the ID of the question, so it cannot end up at another one, and of two
devices the first one counts. The phone asks for the face, the finger or the code before it sends, because it counts as the word of the person. When it does not
go out, a new note says so and why. While the app has a lock, a note says who asks and not what, and has no buttons.

**13. What an iPhone allows an app from a free account.** Apple's push service needs a paid account and a server with our key; we have neither, and want no
third party that learns of each question (0022). What there is without it:

| When | What happens |
|---|---|
| While one speaks with it, also with the screen off | A question rings at once: the line is open |
| For about half a minute after one has left the app | It waits at the hub as an Android phone does, and rings at once |
| After that | iOS stops the app. It lets it look now and then (`BGAppRefreshTask`): at the earliest after a quarter of an hour, in practice when iOS thinks fit, for an app that is seldom opened after hours, and never when the person has wiped it away or has switched off "Background App Refresh" |

The settings say this in words, so nobody relies on it. The answer in the note works at any time, since iOS starts the app for it. Both parts use what is in
every iPhone (`UserNotifications`, `BackgroundTasks`); nothing of them needs an entitlement, so whoever signs the app with a free account gets them.

**14. The conversation goes on with the screen off, on an iPhone.** The microphone stays open, as in a call: iOS lets an app live as long as it hears or
plays sound, and shows its orange dot. A quiet note says with whom one speaks, and has a button that ends it. The recognizer begins anew with each sentence,
also from behind, but iOS does not let an app open its audio session there: so the app keeps the one session from the first word to the last. What cannot be
seen then is said aloud: that it does not hear any more. That is after a minute and a half of silence, or when the recognizer or the microphone is away for
more than five seconds, as during a call. Then the conversation ends, and the app sleeps when the last sentence has gone out. Muted, or before one has allowed
the microphone, it ends with the app as before. On Android it still ends when one leaves the app: there the recognizer belongs to another app, which not every
phone lets listen from behind.

**15. Home stands before Agenity has answered.** The phone keeps the last Home, the list of the chats and the courses of the projects that one has looked at.
At a start it shows them at once, with the time from which they are, and nothing in them can be pressed that would act on something old: a question can be
answered, since its ID decides, and a decision taken back, but no number is worked on by the app. A date for the end of a project that is over by now is not
shown, because it would name as coming what has passed. When the answer comes, the line with the time goes. What is kept
lies in the folder of the app, closed by the phone until it was unlocked once, and goes with "Disconnect this phone". When iOS starts the app only for an
answer or to look, no screen is drawn and nothing is asked for that nobody sees.

**16. State answers the same questions as the page** ([0037](0037-every-moment-of-a-project.md)), and what it shows is chosen once: `web/src/lib/questions.js` says which bars there are and in
which order, for both, and `web/src/words/state.js` has every sentence. Only the drawing is the phone's own. Two things are different, because a finger is not a
pointer: a bar in "Who worked on what?" can be 3 px wide, so an agent opens as a whole and names its tickets in rows; and with larger letters the name of a bar
stands above it. The list "In work now" is gone, "What stands still?" says the same and more. The rounds of the checks and the money stay on the page.

**17. What is the person's own stands in the Library, under "Mine"** ([0042](0042-what-agenity-knows-about-you.md)): what they have said, where each sentence
holds, and what they kept. They write a sentence down, put it into other words, say where it holds, go to the message in which they said it, and forget it, with
the words of the page. "Kept for you" on Home leads there, and under a message in a chat stands what was noted of it, with the way to take it back. Three
things are the phone's own:

- It writes none of it into its folder. It is locked at Agenity, and a copy on the phone would be a second place from which it can be read. Without a line
  the app therefore says that it cannot be shown now. The chats stay on the phone as before, so a message is still there to be read; what was noted of it is not.
  Neither is that something of it was not noted because it looks like a password: that would say in which message to look for one.
- One forgets one thing at a time. "Forget all about me" and "Take it along" are not there, and Agenity refuses them to a phone: whoever finds it open can
  neither destroy all of it nor carry it away.
- A sentence is written on a page of its own, because the keyboard covers half of a sheet.

**18. What they say to Agenity says from where** ([0019](0019-agenity-itself.md)). The app sends the same as the page (`place` of a message), out of its own path
(`mobile/app/src/where.ts`): the place, its project, the open ticket, and the moment when it is over. A conversation fills the screen, so it is what they came
from. Three things are the phone's own:

- A ticket covers the bar, so whoever wants to speak about it has to close it first. It still counts for a minute, unless they go to another place before:
  else "stop that" would name the whole Board.
- The chat with an agent counts in the same way, and it leads to Agenity with one tap: then "stop him" has a meaning. In that chat itself it is the place before.
- A message can wait for the line. It keeps the place where they began to say it, not the one at which the line came back.

Who opens the app in a conversation came from nowhere, and then nothing is sent. An Agenity from before that does not read the field.

**19. After the first time the app asks only for what is new in a course** ([0037](0037-every-moment-of-a-project.md), point 14). It uses the function of the
page (`web/src/lib/course.js`). The page forgets a course when it is closed, but the app writes it down, so that it stands at the next start without a network. It
writes down what came: all of it once, and each part after that, and puts them together at the start with the same function. So nothing on the phone has a form of its own.
A part in which nothing had happened is replaced by the next one. Once there are 24 parts, the app asks for what is new since the first,
which is one part again, and asks for all only when that would be as much. Agenity decides whether a mark still holds: after another time zone, a new counting or something learned
late it gives all of it. One without marks gives all of it each time, as before.

## What we decided against

| Instead | Why not |
|---|---|
| A web page inside the app | It cannot be there without a network, does not follow the letters of the system, and feels like a foreign thing in the hand |
| A library of parts (React Native Paper, Tamagui) | It brings its own look. Twelve small parts are less than the code to talk it out of that |
| A library for charts (Victory Native, react-native-gifted-charts) | They have to say the same as on the page, and all of them are 300 lines on `react-native-svg`, which the signs use already |
| The board of the page's route `/kanban` on the phone | It takes the address of any repository, see 6 |
| The library `expo-network` | One question, "is there a network", is ten lines in our own module, which is there already |
| To ask whether dictation is on | iOS has no public way to ask. The recognizer's own no says it, and only that no is believed |
| To open the page "Keyboard" of the settings | The address for it is not public, and Apple refuses apps that use it |
| The library `expo-notifications` | It asks for the right to push, which a free account cannot give, so the app could not be installed any more. It also needs the screens to run before an answer goes out |
| To play silence so that iOS never stops the app | It costs the battery of a day, and Apple forbids it. Sound is open only while one speaks |
| To send questions through a push service of somebody else | See 0022: three companies would learn when somebody is needed |
| A switch for the conversation with the screen off | A call has none either. One ends it with the button, or by not speaking |

## What follows

- `mobile/app` reads two folders of the page: `web/src/lib` and `web/src/words`. Whoever changes them runs the tests of the app too; CI does.
- The meaning of two sentences of the recognizer's library decides between two cases. A test reads them in the library itself and fails when they change.
