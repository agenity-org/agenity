# 0066: The first plan stays as it was, what comes in later is counted, and every number stands beside its whole

- Status: accepted, 1 January 2027. The question of point 5 is news with a button since [0098](0098-nobody-waits-for-a-yes-by-default.md). It adds to [0032](0032-one-log-and-the-rules-of-counting.md) (an event of used tokens names the subscription) and to
  [0037](0037-every-moment-of-a-project.md) (a backlog that grows has no date)
- Patterns: the numbers are a projection of the log (event-sourced read model); the plans are a small table of their own (CRUD, one writer); a question to
  a person with an idempotent answer; hysteresis, so that a question does not come and go; one source of truth for each number
- Builds on: [0032](0032-one-log-and-the-rules-of-counting.md) (the log), [0037](0037-every-moment-of-a-project.md) (each moment of a project, the likely end),
  [0035](0035-proven-poker-and-sprints.md) (points, sprints), [0047](0047-scores-are-looked-up-in-the-log.md) (scores), [0064](0064-a-page-for-each-reason.md) (the pages)

## The problem

Home said "14 points further since your last visit". Nobody can tell whether that is much: of how many, and how many came in meanwhile? A burn-down that
goes up because work was added looks like one that goes up because nobody works. And a likely end that moves a little each day never says that it has
moved by three weeks. A scrum master shows it otherwise: the whole beside the part, the plan as it was, and what came in after it.

## The decision

**1. The first plan is the backlog at the end of the first day on which more than half of its tickets had a size.** At least five tickets must be there: a
project often begins with one or two, and all the others would then be "came in later". The day is that of the person, by the clock of their computer.
Nobody declares a plan, so nobody can forget to.

**2. It is read out of the log, once, and kept.** The log is only ever added to, so whoever reads the same days again finds the same plan. That holds
for projects that were there before this version: their first plan is found where it was, weeks ago, and what came in since is counted from there. It is
written into the table `plans` on the first look after its midnight and is never counted anew. A new rule in a later version changes no plan that stands.

**3. Its end is that of its own work.** On that evening nobody can say a date yet: too little is proven. On the first day on which one can be said
(record 0037), the first plan gets it: the work that it had, at the pace of that day. What came in between is no part of it. Until then its line has
no end, and the page says so.

**4. What comes in later is "came in", by kind.** Between any two moments a project says how much was done, came in, went out (dropped or set aside)
and changed its size, and these four always add up to the change of what is left. The page shows it since the last visit, today and in seven days,
and since the first plan by kind: Story, Bug, Test, Text, Research.

**5. A new plan needs a yes.** When the likely end is further from the plan than such a date usually is from what happens (its own spread, at least a
day), one question "A new plan for ..." stands in the Inbox. It follows the end and never becomes a second one. A yes draws a line from now, with the
work that is left now, to the date that was shown; a yes to a question that has changed since does not count. After "Keep the plan" nobody asks again
until the end is another spread away. When the end comes back to less than half of the spread, the question goes away by itself. In between it stays:
a question must not come and go with each ticket. The first plan is never drawn anew, and the lines before a new one stay.

**6. A backlog that grows has no date.** When at least as much came in as was done in the last seven days (or since the first plan, when that is less,
but at least one day), the page says "No end at this pace" with both numbers, also where record 0037 would still have named a date. The course of a
project says the same (`when.no` is `grows`), so that no two pages disagree.

**7. While nobody has sized a ticket, tickets are counted,** and the page calls them tickets. Projects that are counted in tickets are not added to those
in points: the line "All together" says how many are missing in it.

**8. One answer has it all:** `GET /api/v1/progress`, for all projects of the person or for one, now or at an earlier moment. The page looks up and
adds nothing. All three stretches are in one answer, so a switch asks nothing again. Who may not see a project hears what they hear of one that
never was.

**9. What a subscription did is noted from now on.** The event of used tokens names the subscription by its number in Agenity, never the address of the
person. What was used before has no name, and the page says that instead of guessing.

## What was not chosen

- *A button "This is the plan".* Whoever forgets it has no plan, and with it "came in" would depend on who pressed when.
- *The first backlog at all as the plan.* A project begins with three tickets. All of its work would have come in later.
- *Drawing the new line by itself.* Then a plan is only the last guess, and nobody is ever late.
- *Asking at each day of difference.* With a usual spread of a week that would be a question a day.

## What follows

- Step 049 of the database: the table `plans`, in SQLite and PostgreSQL. Without it all pages work and have no plan. The version before does not read it.
- Home is this page, also as a part of "Side by side". What Home and State showed until now has these places, and every address leads on:

  | Until now | Now |
  |---|---|
  | Home: questions and results | Inbox |
  | Home: who is at work | Team |
  | Home: the list of projects | The table of all projects |
  | Home: what went wrong, what was decided or finished, what holds the work up | Home, below the numbers; "4 went wrong" at the top leads there |
  | Home: who cannot go on, because of which limit | Home, above the numbers, and Team |
  | Home: what it costs | Home, Speed and cost |
  | State: who is in the project, and as what you look into it | The project's Home, at the top |
  | State: the six scores | Home, Quality |
  | State: what stands still, the sprints, each day, who does what | The project's Home, "More about this project" |

- With 49,990 events a project answers in 11 ms from what is counted, and in 71 ms when everything is counted for the first time (measured on a build host).
- Agents get no tool for plans: a plan is between the numbers and the person.
