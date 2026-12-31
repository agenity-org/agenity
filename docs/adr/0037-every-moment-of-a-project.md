# 0037: Every moment of a project, and going back to it

- Status: accepted, 31 December 2026. It builds on [0032](0032-one-log-and-the-rules-of-counting.md) and ends what stayed open there: the page does not count
  any more
- Patterns: a read model (projection) of an event log; column store with differences, packed; conditional GET; stale-while-revalidate; news as a sign that
  says "ask again"; whoever asks says how much they have and gets what is behind it (a cursor in an append-only list, kept by the asker), else all; M4 aggregation (first, lowest, highest and last of each pixel) for the lines; for the end a
  Monte Carlo simulation over a block bootstrap, with a back-test on the project's own past

## The problem

The first question of a person is how far a project is, and the second one what has happened. Agenity could answer the first one only for now, and counted it
in two places. Nobody could go back: to see why the line went up on Tuesday one had to read the tickets one by one.

A point on the burn-down that a person drags, and that takes all of the page with it, asks for a new state of the whole project at each picture, 60 times a
second. And each of these states has to be what `ledger.Fold` says, or two parts of the page tell two stories.

## The decision

**1. `Fold` notes each moment while it counts.** `State.Course` (`internal/ledger/course.go`) has each moment at which something happened, with all lines from
then on, and for each ticket its steps: from which moment on it stood where, with how many points, with whom, and how often it had come back. No rule is
written twice: a moment is what the counter had in its hand when it passed there. Where a ticket stands is `Ticket.Place`, one function, also for the board.

**2. The page gets all moments in one answer** (`GET /api/v1/teams/{name}/course`) and only looks them up (`web/src/lib/course.js`): a binary search for the
moment, one for each ticket. So dragging needs no request, and works while the network is away. Measured with 50,000 events, of which 41,232 are moments: 36 ms to count,
51 ms to write, 2.3 MB, 436 kB packed in 9 ms. Each line is a list of its own and each number the difference to the one before, because most of them are 0. A
project like this repository, 455 tickets in seven months, is far below that.

| Decided against | Why |
|---|---|
| A request for each moment | 60 a second, and each one late. With a rest between them the board follows the hand after a pause |
| The events go to the page, and it counts | A second `Fold` in another language, which has to stay the same for ever |
| Only the days | On most days of a project of agents twenty things happen. What a person looks for lies between two days |
| What is new in the stream of events itself | One lost and the page is wrong until it is loaded again. The page asks, and says what it has: see 14 |

**3. A moment shows what was known then.** That is the rule of 0032, and it is why the past never moves. What was learned later stands at the moment at which it
was learned, and says when it happened. Times go to the page in whole seconds, rounded up, so that nothing is there too early.

**4. Nobody waits for the Git server.** `Scribe.Known` answers from the log at once, asks the server meanwhile when its last answer is older than 20 seconds, and
says "there is news" when there is. The stream of events then says `course`, and each page that shows a project asks again. It also asks again
each time its stream opens, for news can come between its first answer and that, and once more when news comes while an answer is on its way, for that
answer can be from before it. Only when nothing at all is
known yet it waits, five seconds at most. When the server is down everything stays, and the page says since when it is not up to date.
The history is counted once. News are counted on from there (`ledger.Counting`), and only when something in between was learned earlier than the last event all of it is counted
again. `Fold` begins one and ends it, so there is no second way to count; a test compares both after each step of 25 histories. In a project with 50,000 events the first page asks for
0.4 MB after news and stands in 1 ms, where counting everything takes 56 MB. Until then each news cost each open page and phone 100 ms and more.
Titles are not in the log, by its own rule. They come from the last answer of the server, so after a restart while it is down a ticket reads "Ticket 12".

**5. There is one moment for the whole page** (`web/src/lib/moment.svelte.js`), now or an earlier one, and it stands in the address as `?at=`. It can be sent
to somebody, and the way back of the browser leads to now. While somebody drags, nothing is written there. The board in the past is another component, which has
nothing that changes something. The red bar comes when the hand has let go: before that the time stands on the axis under the point, so that the
picture stays where the hand is. On Home and State each part is of that moment, or it is not there: no limits of today, no button that changes something.
No part has to remember that. Home, State and Board stand in `components/state/OneMoment.svelte`, and at an earlier moment every button and field in it is held, except a link and what
says of itself that it only leads somewhere (`data-leads`): a new button that nobody thought of does nothing there, and the page says why. When a place cannot be drawn, all of it goes and it
says so, for what stood there before is of another moment. A test goes over all parts of these pages by their names, and presses all that can be pressed. The sheet of a ticket says what is now,
so its address has no earlier moment.
An answer says of which moment it is, and what was said of another one goes as soon as the page is elsewhere (`HomeView.svelte`): from now to the past and back at once, and while
somebody drags when the next answer takes longer than 300 ms. It keeps its place, so that nothing moves under the hand. `web/tests/past.spec.ts` goes over every part of both pages and
has the words of each at an earlier moment: a new part that is not in its list is red. Team, Library and the conversations are of now, and the red bar says so.

**6. "What happened here" names the last thing that happened before the point,** not the nearest one. The nearest one may lie just after it, and then the
sentence would name something that the numbers beside it do not have yet.

**7. The line is drawn once.** For a width it becomes a path with at most four points for each pixel, which looks the same as with all of them; a test compares
them. While the point moves, only what is cut off, the point and the words change. Measured on a phone of 390 pixels, three to a point, with a processor four times slower: 50,000 events and
500 tickets, 61 pictures a second, 19 of 20 within 23 ms. Another view stands within 190 ms after a tap.

**8. For every hand.** The slider under the picture is a real one: the arrow keys go to what happened before or after, Page Up and Page Down go a day, Home and End to the
first moment and to now, and it says the numbers of the moment. A finger that wants to move the page up does not take the point with it. The film of the project
("Replay") takes nine seconds; whoever has asked the device for less motion gets twelve pictures instead.

**9. When it is done is counted from what the project really did, and only said when such dates held** (`internal/ledger/when.go`). The daemon counts it, once in
each hour and after each news, and the answer of 2 has it as `when`. It goes by full hours, so a date does not change with every minute; an hour in which something was
proven, or came back, counts at once.

- *How.* The last 7 days are cut into pieces of 8 hours. A possible course is a row of such pieces, drawn again and again until as much is proven as is left. 200 of
  them give the likely end (half are done by then) and the safe one (85 of 100). Pieces and not hours, because agents work in bursts and stand still for a night or a
  limit; and hours in which work waited for the person are in them as they were. The seed comes from the log, so everybody sees the same date.
- *Then it is compared with what happened.* The same is asked for each sixth hour of the last 60 days, for all that was left then and for a half, a quarter and an
  eighth of it. As late as 95 of 100 of those dates came true, the safe one of today is moved. The page says how often the safe date held the last 20 times.
- *No date* while less than a day has passed or fewer than 5 tickets are proven (`early`), when nothing was proven for 24 hours (`quiet`), while fewer than 8 earlier
  dates came due (`untested`), and when the project is hard to foresee (`uneven`): fewer than 4 of 5 of its own last 20 safe dates held, or the safe end would lie more than 90
  days away. The page says which, in one sentence. A date that is called safe and beside which stands "10 of 15 held" is not safe.
- *From now on only.* At an earlier moment there is no date: it would have to be the one that was said then, and it would stand beside an end that everybody knows.

Measured on the histories of six real repositories, whole and by each label with 20 tickets or more, 39 projects in all, asked every 7 hours, 15,480 times:

| What | Of 100 dates held |
|---|---|
| The safe date, 847 in 23 projects | 82 (each project counted alike: 74) |
| The same without the biggest repository, 190 dates | 76 (70) |
| The likely date, 847 | 47 |
| The safe date also where fewer than 4 of 5 of the last ones held, 927 dates | 81 (74) |
| Moved further where fewer held, until 80, 90 or all of the last ones would have, 881 to 795 dates | 81 to 83 (73 to 74) |
| Days instead of pieces, over the whole history or the last 7 or 14 days, what comes in counted too | 6 to 40 |
| The same without what comes in | 57 to 72 |
| Silent unless earlier dates held, without moving the date | 45 to 66 |

So it is a good date and no promise, and the page never says "85 of 100". There was no date 12,342 times because nothing was being proven, 1,813 times because it had
just begun, 322 times because it was hard to foresee, and 155 times because too few had come due. In a project at work that is a date in 6 of 10 hours. A call takes 45 ms at most.

**10. Tickets while nobody has sized one.** The log counts a ticket without a size as the middle one of the others, 2 at the beginning. "898 points" would then be points that
nobody gave. So `ledger.Show` counts each ticket as 1 as long as none of those that count has a size, by the same rule by which Home speaks of tickets.

**11. A ticket that is "in work" while nobody works on it comes before everything else** (`internal/runtimehttp/alone.go`). The board says "in work" from the moment
somebody began, and nothing in the log ends that when the agent stops, waits for its subscription or is gone. So the answer of 2 has `alone`: the daemon puts what the
log knows beside what each agent does at this moment, and gives for each such ticket who has it, one reason, and since or until when.

| Why | When |
|---|---|
| `waits` | whoever has it has asked a person something about this ticket, and does nothing meanwhile. To everybody but the one who was asked `for` says who that is, and they need not do anything ([0029](0029-people-sign-in-as-themselves.md)) |
| `nobody`, `gone`, `stopped`, `paused` | no agent has it, it is no agent any more, its program does not run and nothing starts it but a person, a person has paused it |
| `halted` | its model does not answer: the sign-in, the model or the subscription |
| `rests`, `again` | it goes on by itself at a known time: its subscription is used up, or it is started again |
| `quiet` | it runs and has done nothing for 10 minutes. The limit is the one by which Home says it, and there is one constant for both |

An agent that is still because it lets a helper do the work is not on this list while a helper works. A ticket that is handed in, or that waits for its proof, is not "in work". `needs`
says that nothing goes on before the person does something: a question, a subscription, or nobody in the whole project who works. Only that is red. It is said for now and never for an
earlier moment: what an agent did then is not known. Above all projects each says it in its own sentence, beside a small line of what is left (`Course.LeftUntil`). `GET /api/v1/home` counts
both from the course that the page of that project has, so they cannot differ.

**12. What moves no line has times of its own** (`internal/ledger/tally.go`): how the checks of each push ended (`checks`), what the work cost (`cost`), and how long tickets took (`took`). They are no moments, or the point
would stop at each token. A push is a first try unless the one before it, of the same agent for the same ticket, was red. Tokens are what went in and out, as on the sheet of a ticket; what was
read again from the cache stands beside them. They belong to the ticket, and are "proven" only while it is: when it comes back they go back to the open ones. Where nobody told of any tokens the
points are in no sum, so "not known" never becomes 0. By model only those tickets count that one model did alone. How long a ticket took is from its first beginning to its last proof, by spans
of time, and half of a size once three of that size are proven. A ticket went over to another agent when it was with one already: a lead that puts it into work and gives it away within two
minutes has not worked at it.

**13. State answers questions** (`components/state/Questions.svelte`): what stands still, when it is done, how fast it goes, whether it is good, what it costs, whether it waits for me, where work
piles up, who worked on what, how long a ticket takes. Each is one sentence with its numbers, one picture on one scale, and the tickets behind it. What the project does not know is said
in that place, and no picture is drawn of it. Work on which nobody works goes to the top. The rules of the pictures: a length means the same amount in all rows, the value stands beside it in
words, nothing is told by a colour alone, red only waits for this person, and blue is in work.

- *Burn-up and queue are one picture* (`Flow.svelte`): what is proven at the bottom, over it what waits for proof, what is in work and what nobody has begun. The edge over the lowest band is the
  burn-up, the top is all there was to do, and a band that grows wider is a queue.
- *At an earlier moment* all of them are looked up in the same course as the picture above. When it is done, the checks of the last pushes, who does what and the limits are of now, and are not there.
- *Whom it waited for* is not in the course: it changes with each minute, and it is of whoever asks ([0029](0029-people-sign-in-as-themselves.md)). `GET .../waited` has it for now and for `?at=`. Ada
  reads neither how often Grace was asked nor what.
- *What each sprint brought* has four patterns and not four colours: yellow, blue and red mean other things on this page. At an earlier moment those stand there that were over by then
  ([0035](0035-proven-poker-and-sprints.md), 20 to 26).
- *How often a new version goes live and fails* is not on the page. Nothing writes `deploy.*` into the log yet.

**14. After news a page gets what is new** (`internal/ledger/since.go`). Each answer has a mark, and the page asks with it: `?since=`. The mark says which counting the
answer is of and how much of each of its lists the page has, for these lists only grow at their end while a counting goes on (4). So the daemon keeps nothing about
any page. It answers with the moments, days and rows behind the mark, with the tickets to which something happened since, and with `after`, the mark that this goes on from. What
can be another one without news, the end and the tickets on which nobody works, is always whole. The page puts it behind what it has (`unpack` in `web/src/lib/course.js`) and
has the same then as with all of it at once.

A page gets all of it again when what it has is no part of the course any more: something was learned that happened earlier, a ticket has another title, sizes came to a project that was
counted in tickets, the daemon was started again. It need not know why. It asks, and `after` is not there. The mark stands for all that is counted, so when nothing is new the
daemon says so (`304`) before it writes any of it. Of a project with 100,000 events, of which 31,000 are moments, one more event is 1.1 kB and a tenth of a millisecond, and all of it 4.3 MB and
80 ms. Ten open pages in a project of 50,000 events take 41 ms of the daemon together after one more event, of which 15 are for the end of the project, once for all of them, and
2.4 kB each. With all of it each time it was 820 ms, and 0.5 MB each.

## What it costs

- The daemon keeps the last answer of the server and the counted state of each project that is looked at in its memory.
- `GET .../progress` stays for the phone app of older versions, with the tickets and the costs. Its `series` is gone: it was never drawn.
- A page that is opened for a project that the daemon has never read waits for the first answer of the Git server, five seconds at most, and says so.

## How it is kept right

- 200 moments of the example of the method, and of a real public history (455 tickets, 2,372 events, other numbers and times, no names), as
  `Fold` counts them when that moment is now, against what the page looks up. The same file (`web/tests/courses.json`) is checked on both sides.
- What came in parts is compared with all of it at once: after each news of 26 histories for three pages, of which two ask only now and then (`since_test.go`), and on the page with the
  example as the daemon gives it in parts (`web/tests/course-in-parts.json`). What the page had before must stay as it was.
- Programs that would be wrong have to be found out by these tests: one that shows today at each moment, one whose board stays behind its numbers, one that is a moment late.
- What a view costs is measured as the time that the processor gives to the page, with 50,000 events and 500 tickets on a processor four times slower, so the
  neighbours of the test do not count. The picture goes through all moments once for each width and is kept with its course. On a build machine a change to the
  picture costs 20 ms, one to the board of then about 40, and each picture while the point moves 7; the limits are 100 (140 the first time) and 20. A board that lays
  out all its cards costs 134 to 158, and 175 to 215 the first time, so it fails.
