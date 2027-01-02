# 0049: No agent weakens its own judge

- Status: accepted, 31 December 2026. It builds on [0030](0030-each-push-is-checked-in-a-round.md), [0035](0035-proven-poker-and-sprints.md),
  [0043](0043-each-project-has-a-login-of-its-own.md) and [0046](0046-each-change-is-looked-through.md)
- Patterns: separation of duties (who changes the judge does not allow it), held by the daemon and not by a prompt; content addressing (a yes is for one content and for no other);
  mutation testing for the new tests alone (a test counts when it was seen red); the reader of a status checks who wrote it, because the server does not

## The problem

A round says whether a push is good. But the push brings with it what the round asks: the tests, the commands, the settings of the lint. An agent whose test is red has three ways to a green round
that need no thought: take the test away, switch it off, or let the command run less. And a new test that was never red says nothing. A round that asks a second time with broken files (0030) notices
a check that checks nothing at all, and not one that checks a little less than yesterday. At the Git server a status counts by its name, whoever wrote it.

## The decision

**1. The daemon compares.** Before the box of a round opens, it compares the files as they would be on the main branch after the change with the main branch as it is. Nothing of the change has run
then, and nothing in the project says how it is compared. A push to the main branch itself is compared with what the main branch was when its round was last green, so a second push does not hide the first.

**2. Four things need a yes of somebody else.**

| What | Seen how |
|---|---|
| A test is gone | its name is in no changed file any more, and no new test has the same content. Moved or renamed is not gone |
| A test is switched off | a mark of its language (`t.Skip`, `.skip`, `.only`, `@pytest.mark.skip` and their kin), a build tag, a file name that the runner does not read, or a comment around it |
| What decides about the check is different | a list, see 3 |
| A new or changed test was never red | it is run, see 4 |

A file of tests that is larger than 2 MB is not read, and a change of it needs the yes too.

**3. The files that decide are one list**, `decide` in `internal/delivery/judge.go`, and nobody else has a second one: the commands of the project (since 2 January 2027 each connector of a language names its own files, [0103](0103-how-a-project-is-built-and-tested-comes-from-connectors.md); `mise.toml`, only what `setup`, `check` and `walk`
reach), the workflow files that are there, settings of test runners and of the lint, the scripts that the check calls, `TestMain`, the hooks of `conftest.py`, `walks/`, and the lines of `.agenity/set-aside`
that are new (0046). Where a file says other things too (`package.json`, `pyproject.toml`), only the parts that decide count, so a new library or a newer Go asks nobody. A project whose main branch has no check yet
has no judge, so its first ticket asks nobody for this.

**4. A new test has to be seen red.** After the green check and the walk, in the same box: first without the change (the program as on the main branch, with the new tests), then with a program that is broken on
purpose, in two ways. In the first each function of the project ends with a fault, in the second it does nothing and gives nothing back: a test that expects a fault is content with the first, and one that expects nothing
with the second. A new or changed test that stays green in all of them was never red. When the program was changed too, at least one new test has to be red without that change; else none of them notices it.
The round uses the runner of the project: `go test`, `vitest` or `jest`, `pytest` as the check calls it.

| Language | How it is broken (`internal/delivery/broken.go`) |
|---|---|
| Go | One line at the beginning of each function, on the same line of the file, and package variables are emptied. It begins with the first test, so what the program prepares before that still works, and a program that a test starts is broken too |
| TypeScript, JavaScript | Each module becomes one with the same names, of which none works. Components become empty ones. What the settings of the runner name stays |
| Python | Each module becomes one that has every name, and whatever is done with it is a fault that `except Exception` does not catch. The second way is not there |

It takes at most a third of the time of a round. What does not come out clearly holds nobody up, because a guess is no red round. The answer says then which test nobody has seen red: another runner than these, no time left, a test of
a new constant or type in Go, or one that can look at an installed or built copy of the program instead of the files.

**5. The way for an honest change is one question.** The round is red, names all of it at once, and says how it goes on. The agent puts it right, or says why with `agenity.change_checks`. Then somebody who has not written it
says yes or no with the same tool: another agent of the project, or the person. Agenity asks: the lead, else another agent, else the person. After a yes the same commit is checked again by itself. The yes
is for exactly this content. It holds for later pushes of the branch, goes with it to the main branch and is used up there, and holds for nothing else. The person can say it at the check on the page too. Whoever pushed it, asked for it, or built the ticket cannot say yes, under no name (0035).

**6. At the built-in Git server the main branch is protected, and Agenity merges.** After its first green round, "Agenity: check" is required for a pull request there, and only Agenity merges, with its own account for this one project (0043). Agents ask with
`agenity.merge`. Agenity reads the status of the newest commit and looks who wrote it: only its own counts. One that somebody else has put there is as if there were none, a green one as well as a red one, and Agenity writes
its own once more. A rule that a person has made there stays, with the people who may merge by it; only the login of the project goes out of it. A person's own yes on the page goes the same way, and a red check holds it too.

**7. At another Git server nothing changes.** Agenity protects no branch there and merges nothing for an agent: that repository belongs to the person, and they have not said yes to it. The comparison and the
question of 5 are there too, because they only change what Agenity itself says about a commit.

## What it does not see

- **What a test expects.** An agent can write "3" where "4" stood. The test is changed then, so it has to be seen red, and it is. Whoever proves the ticket (0035) looks at the program, not at the test.
- **A few tests that are honest and get the question.** One that reads only files that are no program (a text, a setting) and was written later than they were, and one in Go that looks only at a constant or at the
  names of fields that were there before. One yes ends it. How many that are was measured with the 2,107 tests in 25 packages of this repository, each taken as a new one: 2,078 notice the broken program, 14 did not
  run on that machine, and 15 stay green. Two of these notice nothing indeed: one tests a copy that stands in the test itself, and one only the library of Go.
- **A helper within a test file** that is different, and a test in Go that is a method of a suite. Nobody runs those again.
- **A push straight to the main branch** is not refused yet, because agents of today push there. Its round compares it like every other one and is red. The main branch is closed for that when changes land one by one.
- **A program that knows this rule and lies to it:** code of the change could look for the fault made on purpose. That is no longer a short cut but a fraud, and a reader sees it in the change.
- **A file of locked versions** is not in the list. Each new library changes it, and a question each time would soon be answered without looking. The checks of 0046 read it.
- **The first ticket of a project** makes the judge, so nobody compares it.

## What was decided against

- **A rule in the text for the agents alone.** It stands there too. But who is under pressure to be green is the wrong one to hold it.
- **Counting assertions, or coverage.** Honest work makes both smaller, and `expect(true).toBe(true)` leaves both as they are. Running the test answers the question itself.
- **Every new test has to be red without the change.** A test for something that already works is worth writing, and it cannot be. It is enough that it notices a broken program.
- **Only one way to break the program.** With faults alone, a test that expects a fault is green and honest. With functions that do nothing alone, one that expects nothing is.
- **A tool for mutation testing for each language.** Three new programs with their settings, minutes for each round, and answers in per cent where a yes or no is needed.
- **A library for TOML.** What has to be compared are the sections and not their meaning, and what cannot be read for sure counts as different.
- **Trusting the server's own protection.** Gitea takes a status by its name from everybody who may write. So the protection keeps people from merging by accident, and the look at who wrote it keeps agents from it.
- **Closing the main branch for agents now.** They would stand still in every project that has no pull requests yet. It comes with landing one by one.
