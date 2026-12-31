# 0047: The scores of a project are made of its log, by rules that a person can read

- Status: accepted, 31 December 2026. It builds on [0037](0037-every-moment-of-a-project.md) (the past never moves, the page looks up) and on 0046 (a measurement of a
  commit is an event of the log)
- Patterns: a pure function over an append-only log; rules as data with a version, kept beside the old ones; a bitemporal reading (what was known then); a delta by a
  mark that the reader hands back

## The problem

A person who runs a project and writes no code wants to know: is the plan good, is the code good, is it safe, do we get on, what do the tokens buy, does it work? Agenity knows most
of that, in many places and in units that nobody can compare. A chart with six axes gives it one shape. But scores lie easily: a gap reads as a zero, a mean hides the one thing that is bad, a new
way to count looks like progress, and a number that is compared between two people makes them work for the number.

## The decision

**1. Six axes from 0 to 100, and no number over all of them.** Plan, Code, Security, Pace, Tokens, Proof. Each one is the mean by weight of two to five parts, and each part is one straight line from a number that is
0 to a number that is 100. A person can calculate it after us: the page shows the number, both ends of the line and the weight.

| Axis | Made of |
|---|---|
| Plan | Of the open tickets those with "proven when", with a size, with what they need, not older than 14 days; of the dates that were foretold those that held |
| Code | Lines that tests run, functions that are too complex, doubled lines, findings of the linter |
| Security | Known weak spots in libraries, secrets, insecure code. A critical one or any secret holds the axis at 40 or below |
| Pace | Proven points a day and time for a ticket, against what is usual in this project |
| Tokens | Tokens for a proven point against what is usual in this project; work that was dropped; what was read again out of the cache |
| Proof | Right at the first try, came back after it was proven, and what those found who looked and had not built it |

**2. The rules are one file, `internal/ledger/scores.json`,** with a version. The page gets them with the answer and shows them, so what a person reads is what counted. A new version is a new entry, and the old ones stay.
Agenity writes into the log of a project when a new one begins to count (`scores.ruled`). A day is scored by the version that held when it ended, so old values stay, and the course marks the day.

**3. What is not measured is a gap with its reason.** A part without a number has none, the others make the axis, and when too little of the weight is measured the axis has no number. The chart leaves it out, and the page says why. A check
that has not run on the newest files of the main branch says nothing new: the number before it stays, and the page says of which day it is. Two
exceptions, both to the side of care: Security has a number only when all of it is measured, and one critical finding is said also when the rest is not. What a project cannot have (no library, so
no weak spot in one) is not missed.

**4. A day that is over never changes.** It is made of what was known when it ended, as every moment is ([0037](0037-every-moment-of-a-project.md)). So the page gets each day once.

**5. Pace and Tokens compare a project with itself.** The last days (a quarter of its life, from one day to seven) against up to 28 days before. As fast as usual is 75 and not 100, so that there is something above. There is nothing here to compare two
projects or two people with, and no name of an agent.

**6. `internal/ledger` makes them, the page looks up.** `State.Scores` is a pure function of the state of the log and a time. What it needs and nobody counted yet (how many open tickets have a size, and so on) is one more row of differences in the state, so a day in the past costs
a look-up and not a second reading of the log. They come with the course of the team, `GET /api/v1/teams/{name}/course`, only when they are different from what the page has.

**7. A person hears of it without asking in one case:** an axis is 10 or more lower than a week before, by the same rules and of the same parts. Then Home has one line: which, what pulled it down, and who works on that. When several fell, Security comes first, and then the one that fell the most.

**8. What a ticket needs is a line in its text,** "Needs: #3, #7" or "Needs: nothing", as "Proven when:" is. Until one ticket in the project says it, nobody asks for it, and the part is a gap.

## What we did not take

- **One number for the project.** It would be quoted without its reasons, and a leak would be paid for by quick work.
- **A model that judges the plan or the code.** Two readings give two numbers, and nobody can calculate them after it. The page of Plan says plainly what it does not know: whether the plan is wise.
- **A gap as 0 or as the mean of the others.** The first is a false alarm, and the second a guess.
- **To score a project against others.** Points of two projects are not the same size.
- **Letters or colours for good and bad.** Where good begins is an opinion. A score has its number, and red stays for what needs a person.
- **To score the old days again by new rules.** The course would be smooth, and nobody could find the number again that they saw last week.
- **Scores as events of the log.** Then the same thing would be known twice, and a repair of the counting would not reach them.
- **To count in the page.** The phone app and the tools of the agents would count again, and one day differently.

## What follows

- A part that is measured for the first time moves its axis without any change of the project. It does not count as a fall, and the page names what each score was made of on each day.
- Proof and the share of the lost tokens count from the first day on, so they move slowly in an old project. That is meant: they are a habit and not an event.
- Rules that turn out wrong are repaired by a new version, also when the mistake is ours.
