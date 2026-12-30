# 0040: An agent without a repository has a folder of its own

- Status: accepted, 31 December 2026. It builds on [0010](0010-a-shift-hands-over-by-ticket-and-note.md): whoever goes on with the work goes on in the folder
- Patterns: the state lives where the state is kept (one volume, one backup); allocation by an exclusive create, which needs no lock and no list; a lazy one-way
  migration of a row, copy before switch; a decision by measured facts, not by the name of an environment

## The problem

An agent that nobody gave a repository or a folder worked in the home of whoever runs Agenity. In a container that home is new with each container. So all that
such an agent made was gone after each update of the installation, and the chat said "The work goes on where it was." Two such agents also worked in one folder,
without anybody having wanted that, among the settings of all programs. On a person's own computer it was their home, with all their files.

## The decision

**1. It gets a folder of its own beside the clones,** `workspaces/<name>.files` in the state folder. No clone has a dot in its name, so none is ever taken for the
other. The runtime makes it (`settleFolder`), so it is the same for a start on the page, by the tools and by a template, and the row of the agent keeps it. So a restart, an
update, a shift and "Continue with ..." find it again without knowing anything of it.

**2. `mkdir` decides whose it is.** A folder that exists belongs to somebody, also when that agent is gone, and the next one of the name gets `<name>-2.files`. When
an agent is removed its folder stays, as a clone does, and the question before the removal says where. An empty one of a start that failed goes.

**3. The same on a person's own computer.** There the home held on, but the agent had all files of the person before it, by nobody's decision, and two agents wrote into
each other's work. A person who wants their own files in it names the folder, and the home is still a folder that can be named. An agent that is there keeps the home: its row names it.

**4. Where the home ends with the container, an agent leaves it at the next start.** Agenity finds that out, and does not ask for the name of an image: agents run beside it, it runs in a
container, and the home lies in the file system of the container while the state folder does not. What lies in the home then is copied, not moved. The settings of programs stay behind: every entry that
begins with a dot, except those that belong to a project (`.git`, `.gitignore`, `.github`, `.env`, `.agenity` and the like, `ofAProject` in `internal/runtime/leave_home.go`). The output names what stayed.
Agents that worked there together on purpose, in one team or started by one another, go to one folder. All others get one each. When it cannot be copied the agent stays where it is, and the reason is in
the output. The conversation of Claude Code and what it noted for itself go along, because it looks for them under the name of the folder.

**5. The line in the chat says what is so.** Only when nothing could be copied, or a folder of its own is gone, the folder is a new one. Then the person reads in the chat whose, once.
The agent reads it before it goes on, and from then on in its briefing at each start: what it made before that day is not there any more, it is not to search for it, and what it can do. An agent that has
nothing open gets no message, and it would search when the person names a file a week later.

**6. What counts for a clone and does not count here:**

| | In a folder of its own |
|---|---|
| Changes | All files that lie there, each to read and to download, and "Download all". There is no version to compare with, and the page says so. A repository that the agent made in it is named |
| Tickets, the login for git, news from the Git server, code graph | None, and nothing is asked. An address that the agent writes into a repository of its own gets no login |
| A repository further up, as when a person keeps their home in git | Does not count, neither for Agenity nor for git in the hands of the agent (`GIT_CEILING_DIRECTORIES`): else its "commit all" would be one of the person's home |
| Other agents | Cannot be started in it, except by the one whose it is. A clone is open to all |

## What we did not take

- **The home in the state folder** (`HOME`, or a volume for all of the home). One line, and the files would be there. But the settings, sign-ins and caches of all programs would lie in the folder of each agent,
  "Download all" would hand them out, and all agents without a repository would still share one folder.
- **A folder by name, used again by the next agent of that name.** It would find files of somebody else and take them for its own.
- **A folder named after the ID of the agent.** Never two of one name, but a shift gives a new ID, and a person who looks for the files sees only numbers.
- **`git init` in it.** Then Changes would work as in a clone. But the agent did not ask for a repository, the method of [0026](0026-agenity-holds-the-method.md) would want each step in a commit, and the first thing that
  an agent does with "clone this" is to make a repository in it.
- **To look into the home for each entry whether it is work.** An unknown entry with a dot can hold a key. So it stays and is named, and it is still there in the home.

## What follows

- The folders stay when their agents are gone, as clones do, and nobody clears them up.
- An agent that a person starts in another folder of the container's own file system than the home loses it with the container, as before. It does not start then, and says that its folder is gone.
- Codex keeps with a conversation the folder in which it began. Whether it asks about the new one when it goes on is not known. The workspace image has no Codex.
