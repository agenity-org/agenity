# 0068: What agents make for a person lies in the Library, with its versions

- Status: accepted, 1 January 2027. It amends point 5 of [0031](0031-each-kind-of-message-has-its-own-way.md) (the files of something to look at)
- Patterns: bounded context (`internal/artifacts` alone knows what an artifact is); content addressing (the same files twice are one version); one
  writer (CP: a version has its number from one place); rows with a body that only its owner reads, additive schema; sandbox without origin and
  without scripts; least privilege (an agent names files, and nothing about itself); saga with a repeatable step for "with the project"
- Builds on: [0031](0031-each-kind-of-message-has-its-own-way.md) (kinds of messages), [0042](0042-what-agenity-knows-about-you.md) (what is a person's
  own), [0029](0029-people-sign-in-as-themselves.md) (who reads what), [0060](0060-automations-come-do-one-thing-and-are-gone.md) (automations)

## The problem

Agents make more than code: a page with the numbers of a month, a drawing of a hall, a price list. Until now such a thing lay in the folder of the
agent and was gone with it, or it came once with a message and nobody found it a week later. Claude Code can put it on a page of its maker; that page
lies in the account of one subscription, nobody else in the project comes there, and the other programs have no such thing. So the same wish ended in
four places or in none, and nobody saw which one was the newest.

## The decision

**1. One thing is one artifact.** It has a title, a kind (page, picture, document, table, drawing), a project, a ticket, and versions. A version
names the agent, the program, the way on which it came, the message with which it came, and its files. Numbers of versions come once and never again.
Which one is the current one a person can change; the newest is so by itself. The rows stand in the database (step 050, SQLite and PostgreSQL), the
files in `<state>/library/<id>/<version>/`, and `internal/artifacts` alone writes both.

**2. Two ways in, and they meet.**
- *The agent hands it in.* It calls `agenity.artifact` with the files, a title, and for a next version what it replaces. Who the agent is, whom it
  works for, its ticket and its program Agenity knows itself. A skill of eleven lines says when; every agent gets it, whatever its roles are, as a
  file that it opens when it needs it (Claude Code) or in its briefing (all others). An agent on a model that takes only a few tools gets neither;
  the net is there for it.
- *A net after each step.* When an agent has ended a step, Agenity looks at what is new in its folder and takes what was made for a person. An agent
  that forgets the tool loses nothing, and when it calls the tool later for the same files, its words go to what the net has found.
- What an agent sends the person to look at lies there too, and what an agent of others brings over A2A as an artifact with a file. A file for which
  it only names an address is not fetched: the address comes from the agent, and not from a person.

**3. The rules of the net.** It would rather miss something than fill the Library with what nobody made for a person.
- *Never:* folders of sources, builds, tests and assets, and hidden ones; names such as readme, changelog, test, draft, tmp, screenshot; more than six
  things in one step (then a program has made them); anything with a password or a key in it.
- *Anywhere:* a whole web page with at least eighty letters of words, or one that draws, without the marks of a template, of an app or of a page
  that was downloaded; a PDF that was made in this step; files of Word, Excel and PowerPoint; a table (`.csv`) that is in no commit.
- *Only in a folder for people* (`artifacts`, `reports`, `deliverables`, `wireframes`, `slides` and the like): pictures, drawings and Markdown.
- *New* is what is in no commit or was committed here since the step began. What came with a fetch or a merge is not.
- The same agent and the same title are the next version, because agents write `report-2.html` beside `report.html`.

We measured it on real repositories and on the folders of agents that had worked in them.

| | Files | Steps | Taken | Right | Wrong |
|---|---|---|---|---|---|
| What was committed | 8,226 with a known ending | 2,628 | 9 | 7 | 2 |
| What agents had left outside of commits | 2,372 | 796 | 165 | about 156 | 9 |
| The same, one of each title | | | 49 | 38 | 11 |

So nine of ten files were right, and of the different things four of five: the wrong ones are pages that came with a cloned project, pages that a
program had made, and test pages. What it missed were mostly pages inside of `public/` (about twenty) and pieces of pages without a frame; of fifty
that it had looked into and left, about four had been made for a person, and of sixty left by their name about five. A wrong one costs a person one
tap ("Not at all"), and the net does not bring it again.

**4. Claude Code puts no page at its maker.** Its agents start with `"enableArtifact": false` where Agenity has a Library. With it on, the same thing
would lie in two places, one of them closed to the others in the project, and its next version could be made only on that subscription. Whoever
wants it all the same says so in the arguments of that agent, and Agenity leaves it.

**5. Whose it is.** Three levels: *mine* (in the place of that person, where nobody else reads), *project*, *organization*. The level of teams has its
name in the model and is not offered: Agenity knows no teams of people yet, and one that is empty would be a promise.
- What somebody has asked for waits until they say where it stays: with the project, with them, or not at all. Until then only they see it. What
  nobody has asked for belongs to the project at once. While it waits the question is always about the newest version: a message about the one
  before goes, or shows the new one when the net has found it.
- *An agent that has read a document which not everybody may open* has a mark ([0029](0029-people-sign-in-as-themselves.md), 6d), and no program
  sees whether words of the document are in what it makes. So what it hands in waits for its person in any case, who reads why before they say
  "With the project". It never becomes a version of something that others read, the net takes nothing from this agent, and when the person leaves the
  project before they have said it, it goes too. Where the person it works for may not open the document, nothing goes in and the agent hears why.
- *With the project* brings the current version as a commit into `docs/kept/` of the repository, where it is found like any other document. A later
  version that is kept too gets a file of its own beside the first one, so nothing that somebody links to changes under them. A project without a
  repository at a Git server keeps it in the Library alone.
- *With me* takes all versions into the place of that person. It is there only for whoever it was made for: nobody takes something out of the
  project that others work with.
- *To everybody* (organization) asks the person whose Agenity it is, and the first person says it alone. Their yes names the version that they have
  looked at, and is for no other one. What comes later is offered to them again, and everybody keeps the version that they have until then.
- An agent that works for one person does not go on with what waits for another one or belongs to them, and hears no more than that it is not there.
- What was given to everybody shows itself, the version that was given and its files. Of its other versions and of where it comes from (project, ticket, people, agents, folder) it says nothing
  to whoever does not see that project. In its own project it stays in the list.

Who may do what follows [0062](0062-a-project-belongs-to-people.md):

| | In the project of the thing |
|---|---|
| See it, load it, take for oneself what was made for oneself | sees the project |
| Keep it for the project, make an older version the current one, ask that everybody gets it | orders work |
| Take it away | what waits for me: sees the project; made for me: orders work; anything else: changes the project |
| Say yes to "everybody", take it away from everybody | the person whose Agenity it is |

An unknown thing and one that this person may not see get the same answer, letter for letter. The page gets with each thing what this person may do
with it, and offers nothing else. When a project gets another name its things go along; when somebody is taken out, what waited for their word
belongs to the project; when a skill is tried out, nothing of that try comes into the Library.

**6. What an agent has made is foreign.** The page draws it in a frame without an origin, without scripts and without the network. One that shows
nothing so says "This page needs its script", and is a download. The small picture of a tile is worked out by the server from pictures alone; a page
is shown small in the same frame. A download has the name of the file, the type of an attachment, and no place in our origin.

**7. Limits.** 12 files and 30 MB in a version, 10 MB in a file, 50 versions (the oldest one goes, never the first nor the current one), 2,000 things
and 2 GB in a project. One more version counts like a new thing. When it is full it says so and takes nothing out by itself. What an agent of others brings has at most 4 MB in one answer.

## What we did not take

- **Reading the Library from the repository alone.** Then a version is a commit, and each try of an agent stands in the history of the project. What a
  person has not said yes to does not belong there.
- **A page of its own under an address of its own, with scripts.** A second origin has to be set up by whoever installs Agenity, and on a laptop there
  is none. It can come later without a change of what is stored.
- **A picture of each page, made by a browser.** It would run what an agent has written, on the server, for a picture as large as a stamp.
- **Letting a model say what was made for a person.** It would cost tokens after each step, and the rules above are right as often as a person needs.

## What follows

- The history of agents, the Inbox and the Library speak of one thing with one ID. Said once is said in all three.
- What was kept before this version is in the Library as it was: files in `docs/kept/` and what people have for themselves.
- A project that is removed takes its artifacts with it. What people have for themselves stays with them.
- Not proven: how often a model calls the tool by itself. The net was built for that, and `how` in each version counts it.
