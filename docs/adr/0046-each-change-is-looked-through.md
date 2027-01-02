# 0046: Each change is looked through for what is not safe, and what is measured stands in the log

- Status: accepted, 31 December 2026
- Patterns: ratchet (what is new is held to the rule, what is old is counted and worked off); content-addressed cache (a file is looked at
  once); pinned programs fetched by their sum; a judge that the judged cannot change; an append-only log of counts
- Builds on: [0030](0030-each-push-is-checked-in-a-round.md) (the rounds), [0032](0032-one-log-and-the-rules-of-counting.md) (the log),
  [0039](0039-each-round-has-a-box-of-its-own.md) (a box for each round)

## The problem

A round runs the commands of a project: format, types, lint, tests, build. None of them looks for a library with a known vulnerability,
for a password in a file, or for a line that lets a stranger run commands. And nobody could say how good a project is and whether it gets
better, because nothing was counted.

## The decision

**1. A step "safe" in each round, which the project does not bring and cannot switch off.** It asks three things: known vulnerabilities of the
libraries, secrets, insecure code. It is Agenity's own and stands in no file of the project: not in `mise.toml`, where a change could take it out.
The programs get their settings from Agenity alone. A file of the repository that would silence them is not laid before them, and a
comment such as `nosem` or `betterleaks:allow` counts for nothing. That was tried for each program.

**2. Three programs, fetched as `mise` is:** osv-scanner (libraries), betterleaks (secrets), opengrep (code). Since 2 January 2027 each is a connector, and another one can take its place
([0101](0101-who-looks-for-what-is-not-safe-is-a-connector.md)). One file each, a pinned version,
a sum for each kind of computer in its folder in `connectors/`, from the release page of their maker, none of them younger than a month.
Agenity fetches them once and hands them into each box; the image does not grow. None of them needs a network.
- *Against:* one program for all three (trivy) finds no insecure code, and a release of it was poisoned in 2026. trufflehog has a licence
  that would bind Agenity. gitleaks gets no new rules any more; betterleaks is what its maker goes on with. Lint programs of each language
  (gosec, bandit, eslint-plugin-security) would be three programs with three forms for the same question.

**3. Two sets of rules for code.** The rules in `connectors/opengrep/rules/own` are few and narrow: a value in an SQL statement, in a line for the shell, in `eval`;
a connection that believes any certificate; a file that a request chooses. Each has examples of what it must find and what it must leave alone.
They are of high severity, and only they stop a change. The rules in `rules/gitlab` (open source, for Go, Python and JavaScript) find far
more and are wrong far more often: on Agenity itself they call 48 findings high.
So they count, at most as medium, and stop nothing. *Against:* to let all of them stop. An agent that is sent back for nothing learns
to write around the rule. Files of tests are not looked at for insecure code: nobody else reaches them.

**4. What is known of libraries is a copy that says its day.** Agenity fetches the data of [OSV](https://osv.dev) for the kinds of libraries that its
projects have, once a day, all of a kind at once. So nobody outside learns which libraries a project has. For each round it takes out only the
records of those libraries, which makes the search take a tenth of a second and not eleven. A round does not wait for a newer copy; the daily look at the main branch does.
A copy is all of a kind: on 31 December 2026 npm had 226 MB, Python 39 MB, Go 13 MB and Rust 4 MB, and it is fetched again only when it has changed. The day of the copy stands at each measurement. After
two weeks without a new one a copy is no answer any more: it still stops what it knows, and the measurement says `old_data`.

**5. New stops, old counts.** A finding is new when the main branch does not have it, looked at with the same rules and the same data in the same minute.
- *A secret* is known by its rule and its line, wherever in the repository that stands. All commits of the branch are looked at, not only the
  last one: whoever can read the branch has the secret of the first. What the program itself calls a guess (`password = "..."` in any file) is counted,
  and stops only in a file that is there for settings, such as `.env`.
- *A library* is new with a vulnerability when no lock file of the main branch has that library with that vulnerability. It stops when it is high or critical and there is
  a version without it, or when the library itself is malicious.
- *A line of code* is known by its rule and its text without the blanks. Whoever moves it has not written it; whoever changes it has.

News about a library that nobody has touched never makes a round red. It becomes a ticket.

**6. What is old becomes tickets of the type "security",** one for each library, for each file with secrets, and for each rule of high severity, the worst
first and never more than ten open at once: forty tickets on one morning are read by nobody. Agenity made them and nobody asked for them, so they count apart
(`ticket.own`, 0032). It does not close them. When the finding is gone it says so there.

**7. A wrong finding is set aside by a line in `.agenity/set-aside`,** with what, until when and why. It counts from the main branch as it was
before the change, so nobody lets their own change through; whoever wants the line brings it alone, and somebody else has to say yes to it
([0049](0049-no-agent-weakens-its-own-judge.md)). It ends after a year at most.

**8. Where and when it runs.** In the box of the round, before the first line of code of the change runs, also before its tools and packages are fetched. So nothing of the
change can touch the programs, their files or what they say; it takes no memory from the tests; and what is not safe is told within seconds, without a test. Agenity reads the files from git itself
and lays only those into the box that nobody has looked at yet. A file that was looked at once with the same rules is not looked at again, so most rounds need none of the programs.
Beside Agenity the programs have the same walls as each step. One more is open for osv-scanner alone: it may see the names of folders, because it goes to a lock file from the first folder of the
computer, step by step. It may read nothing there.
Measured on a build host: a project of a few files needs half a second beside Agenity and one second in a box; Agenity itself (770 files with code, 1,100 libraries) seven seconds the first
time and a tenth of a second after that. *Against:* beside the tests, to save those seconds. Then the walls between two steps of one box carry the whole proof, and a test that ends at the limit for memory has two suspects.

**9. When it cannot look.** Without its programs or its data (a computer without a way to github.com) the round goes on, says so, and the
measurement is a gap with its reason. Everything else would stop every project of such an installation. When the search breaks on a change, although it went
through for this project before, nobody knows whether the change is good, and it is that answer (0030).

**10. Measurements are counts in the log,** written by the daemon, for each round and for the main branch, and a gap says why it is one (`internal/ledger/measure.go`).
Tests, coverage and lint are read out of what the check of the project wrote anyway; it runs exactly as the project has it, because to measure must never make a check
red. Complexity and doubled lines Agenity counts itself (`internal/quality`), so that they are the same thing in each language and need no program.
- *Complex* is a function with more than 15 ways through it: one, and one more for each condition, loop, case, "and" and "or". Go is read by its own parser, Python and JavaScript (with TypeScript, and the scripts
  in Svelte, Vue and Astro files) by small readers of our own, which can be off by one in the text of a page. Other languages are not counted.
- *Doubled* is a line that stands in ten alike lines in a row somewhere else too. Comments, imports and closing brackets are left out, and so are tests and what a program has written.
- *Tests* and *lint* are read from the last lines of the usual programs, and *coverage* from the files that they write (`internal/quality/report.go`). A program that says "ok" and no number is a gap (`no_report`), and no guess.
  The check of a project can lie there, as it can lie about everything else that only it knows. It gains nothing by that: no number of this kind stops or lets through anything.
- A change that was stopped before its check has its numbers from the files, and `not_run` for the rest.

The main branch gets its numbers when nobody waits (`internal/delivery/watch.go`): when it has moved, and once a day for the news about libraries. That look gives way to each round.
What it could not look for it looks for again after a quarter of an hour, and then later and later, up to 16 hours: each look stands in the log, and a computer without a way out never gets the data. The files are known
by then, so it mostly needs no box. Tests, coverage and lint it gets from the round
that checked the very same files, by git's name for all of them together: a squashed or merged change is another commit there and the same files. Where there was none, that is a gap.

## What it is not

It finds what is known and what has a form. It does not find that a page shows the orders of somebody else. A small number is no proof that a project is safe, and the
page must not say so.

## What is not built yet

- The standard library of Go and the images of containers are not looked at.
- Insecure code in Rust, Java, C and the script part of Svelte, Vue and Astro files is not looked at; secrets and libraries are.
- Whether the vulnerable part of a library is ever called nobody looks.
- Files of more than 1 MB are not looked at. All older commits of the main branch are looked at for secrets, 100 MB at a time, so in a big repository that takes several looks.
- A plain `go test` does not say how many tests ran, so a Go project has that number only with `-v`, `-json` or gotestsum. The new commands for Go write which lines the tests have run.
