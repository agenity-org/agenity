# 0037: Every moment of a project, and going back to it

- Status: accepted, 31 December 2026. It builds on [0032](0032-one-log-and-the-rules-of-counting.md) and ends what stayed open there: the page does not count
  any more
- Patterns: a read model (projection) of an event log, sent whole; column store with differences, packed; conditional GET; stale-while-revalidate; news as
  a sign that says "ask again", not as a difference; M4 aggregation (first, lowest, highest and last of each pixel) for the lines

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
| News as differences | One lost and the page is wrong until it is loaded again. Asking again costs 9 ms and nothing when nothing changed (`ETag`) |

**3. A moment shows what was known then.** That is the rule of 0032, and it is why the past never moves. What was learned later stands at the moment at which it
was learned, and says when it happened. Times go to the page in whole seconds, rounded up, so that nothing is there too early.

**4. Nobody waits for the Git server.** `Scribe.Known` answers from the log at once, asks the server meanwhile when its last answer is older than 20 seconds, and
says "there is news" when there is. The stream of events then says `course`, and each page that shows a project asks again. It also asks again
each time its stream opens, for news can come between its first answer and that, and once more when news comes while an answer is on its way, for that
answer can be from before it. Only when nothing at all is
known yet it waits, five seconds at most. When the server is down everything stays, and the page says since when it is not up to date.
Titles are not in the log, by its own rule. They come from the last answer of the server, so after a restart while it is down a ticket reads "Ticket 12".

**5. There is one moment for the whole page** (`web/src/lib/moment.svelte.js`), now or an earlier one, and it stands in the address as `?at=`. It can be sent
to somebody, and the way back of the browser leads to now. While somebody drags, nothing is written there. The board in the past is another component, which has
nothing that changes something. The red bar comes when the hand has let go: before that the time stands on the axis under the point, so that the
picture stays where the hand is. What has no past (terminals, changes, the chat, costs) stays as it is now, and the red bar says so.

**6. "What happened here" names the last thing that happened before the point,** not the nearest one. The nearest one may lie just after it, and then the
sentence would name something that the numbers beside it do not have yet.

**7. The line is drawn once.** For a width it becomes a path with at most four points for each pixel, which looks the same as with all of them; a test compares
them. While the point moves, only what is cut off, the point and the words change. Measured on a phone of 390 pixels, three to a point, with a processor four times slower: 50,000 events and
500 tickets, 61 pictures a second, 19 of 20 within 23 ms. Another view stands within 190 ms after a tap.

**8. For every hand.** The slider under the picture is a real one: the arrow keys go to what happened before or after, Page Up and Page Down go a day, Home and End to the
first moment and to now, and it says the numbers of the moment. A finger that wants to move the page up does not take the point with it. The film of the project
("Replay") takes nine seconds; whoever has asked the device for less motion gets twelve pictures instead.

## What it costs

- The daemon keeps the last answer of the server and the counted state of each project that is looked at in its memory.
- `GET .../progress` stays for the phone app of older versions, with the tickets and the costs. Its `series` is gone: it was never drawn.
- A page that is opened for a project that the daemon has never read waits for the first answer of the Git server, five seconds at most, and says so.

## How it is kept right

- 200 moments of the example of the method, and of a real public history (455 tickets, 2,372 events, other numbers and times, no names), as
  `Fold` counts them when that moment is now, against what the page looks up. The same file (`web/tests/courses.json`) is checked on both sides.
- Programs that would be wrong have to be found out by these tests: one that shows today at each moment, one whose board stays behind its numbers, one that is a moment late.
- What a view costs is measured as the time that the processor gives to the page, with 50,000 events and 500 tickets on a processor four times slower, so the
  neighbours of the test do not count. The picture goes through all moments once for each width and is kept with its course. On a build machine a change to the
  picture costs 20 ms, one to the board of then about 40, and each picture while the point moves 7; the limits are 100 (140 the first time) and 20. A board that lays
  out all its cards costs 134 to 158, and 175 to 215 the first time, so it fails.
