# 0051: The code map is kept, and brought up to date

- Status: accepted, 31 December 2026. Which tool draws the map is a choice since [0096](0096-what-agenity-brings-along-is-a-connector-too.md); all else holds for each of them
- Patterns: incremental view maintenance, with a complete recomputation now and then; stale while revalidate (who asks gets what is there, and the renewal goes on behind it); a circuit breaker with a growing wait; work bounded in proportion to its own length; publication by one rename
- Builds on: the code graph as `docs/GRAPHIFY-PLUGIN.md` describes it, which had no record until now

## The problem

A project with 7,752 files of code never got its map. graphify had read 800 of them when its 90 seconds were over. All it had read was thrown away, and each
time a file changed the same began anew, with a process for each processor, beside the agents. Nobody but the log said so.

Measured with public repositories on a machine with 16 processors (`s` is time that passed, `CPU s` time of processors):

| 17,685 files, 642 MiB, 7,752 of them code | s | CPU s | Memory |
|---|---|---|---|
| graphify 0.8.35, 8 processes, as it was, without the 90 seconds | 352 | 391 | 2.1 GiB |
| the same again, nothing changed | 335 | 391 | 2.4 GiB |

- **Of the 352 seconds, 178 pass before the first file is read,** in which graphify looks through all names. To read all files takes 7.5. To join what was read takes 167, in one
  process. So neither more processes nor more parts would have helped, and a cache of what was read does not either.
- **Where the number comes from:** it is the project's own code. But half of what was copied for graphify is none: Markdown and YAML, pictures, data. In other repositories it is
  packages: one has 24,439 files of code, of which 17,159 lie in `vendor/` and 6,395 say in their first lines that a program made them.

## The decision

**1. graphify 0.9.139 in the place of 0.8.35.** It looks through the names in seconds, writes nothing twice any more, and brings a map up to date itself. Its licence is Apache-2.0
(before: MIT), and it takes 224 MB in place of 336. With it come its parts `sql` (MIT) and `terraform` (Apache-2.0): a file for which the part is missing counts as failed there and is read again each time.

**2. Only code of the project goes in.** git says what it ignores, with its own rules, and `.gitattributes` what is `linguist-generated` or `linguist-vendored`. Beyond that are left out: folders in
which packages of others lie, files that say in their first lines that a program made them, files with zeros in them (pictures, programs), texts and data, links, and other repositories
that lie in a folder of this one unless `.gitmodules` names them. `-linguist-vendored` or `-linguist-generated` brings a file back. The limits of 20,000 files and 512 MiB count what is left.
git runs on a folder of the daemon's own, without settings and commits: the settings of an agent's repository can name programs that git starts.

**3. What was read is kept, and there are two ways to a new map.**

- *Its own update* reads what changed and puts it into the map. It is fast, but it loses some links to files that did not change (0.04 % in the largest one, up to 1.4 % after a file of Go was removed).
- *A complete one* joins everything anew, from what was read before. It is the same, byte for byte, as one made from nothing.

A change goes in by the first way. The second is owed from then on, and is made when 20 times as long as it takes has passed since the last one. It is made at once when there is no map, when
graphify is another one, when more than a tenth of the files changed, when an update was cut off, or when there is memory for it and not for an update, which needs more.
A build that is cut off, or ends at its limit of 30 minutes, leaves what it has read, and the next one goes on from there.

**4. It costs little, whatever happens.** Two processes at most, one where there are fewer than eight processors, with the lowest priority. After an update none follows for five times as long as it
took. So a map takes at most about a quarter of one processor in the long run, also when agents write without a pause. Before a build and before a question Agenity looks whether there is memory for it beside what
the agents still come to; and when it gets scarce all the same, the kernel ends graphify first.

**5. Who asks does not wait.** An agent gets the map that is there, with the time from which it is, and a question looks behind the answer whether something changed (once a minute at most). While the
first map is made it hears how many files are read.

**6. What does not work ends.** After a failure the next try comes after an hour, then after a day, then after a week, and from the second failure on only when a file has changed. That a build was
cut off together with Agenity counts as a failure too: it may have been the cause. The person reads once, under "Events", why there is no map, until one was made again.

Measured with this code and two processes, on a machine of the same kind. "Files" are those that went in:

| | First map | A change: its own update | Complete, from what was read | Memory at most | Disk |
|---|---|---|---|---|---|
| 1,768 files (1,923 in the repository) | 22 s, 34 CPU s | 6 s, 7 CPU s | 17 s, 23 CPU s | 0.6 GiB | 102 MiB |
| 8,243 files (17,698): the project above | 148 s, 206 CPU s | 27 s, 28 CPU s | 116 s, 142 CPU s | 2.3 GiB | 498 MiB |
| 10,418 files (12,993) | 250 s, 414 CPU s | 69 s, 67 CPU s | 162 s, 249 CPU s | 2.7 GiB | 452 MiB |
| 4,808 files (28,402): the one that is mostly packages | 53 s, 65 CPU s | 15 s, 15 CPU s | 29 s, 29 CPU s | 1.2 GiB | 237 MiB |

When nothing changed, a look takes 0.3 seconds. The last one was refused before, as too large.

## What was decided against

- **More time for what was there.** Six minutes, with every processor, after each change.
- **Parts of a repository, each with a map of its own.** The links between the parts are what one asks a map for, and the joining takes the time, not the reading.
- **Only its own update.** What it loses stays lost, and grows with each change.
- **Only the complete one.** It would be right each time and simpler, but two minutes and three times the work for each change in a large project.
- **A second program beside graphify,** or a map of our own. With only code in it this one is fast enough.
- **To read `.gitignore` ourselves.** Its rules are long, and git is there.
- **Texts and YAML in the map.** They made half of its nodes, nearly all without a link to any code, and most of the time: graphify compares each name in each text with the names of all files. The Library is what finds texts.
- **To wait until no agent works.** In a busy project that never comes.

## What it does not do

A question reads the whole map each time, which takes 8 to 23 seconds in the two largest maps, and one question waits for the other. The cache of graphify forgets nothing by itself: when it holds
more than twice as many files as the project, it is thrown away with the next complete map.
