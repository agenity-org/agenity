# 0033: The agents that run already move into containers of their own, by a hand-over

- Status: accepted, 31 December 2026. It adds a target to the hand-over of [0010](0010-a-shift-hands-over-by-ticket-and-note.md) and changes who starts
  in the cluster in [0027](0027-a-pod-gets-the-folder-of-its-account.md)
- Patterns: a saga whose compensation is "go on where it was", driven by one loop, each step one idempotent change of one row; make before break; a
  reservation with an end; at most two tries; the sign-in as an anti-corruption boundary

## The problem

New agents get a container of their own in the cluster of an installation. Two gaps were left. The agents that were there before stayed together in the one container
of Agenity, so for whoever had eight of them an update changed nothing. And a new agent on a Claude account that nobody had signed in to in the cluster started there
and waited in its terminal for a person whom nobody told.

## The decision

**1. A move is a hand-over whose target is a place.** The shift has a target already (`shift.to`: program, model, account); it gets `where`. The same loop drives it, "Continue with ..."
offers it, and what holds for every hand-over holds here: name, role, branch, tickets, team and chat stay, a restart of Agenity goes on with it, and what does not work
goes back. A second mechanism beside it would have to learn all of that once more, and two of them could take the same agent.

**2. The computer comes first.** The steps, each one saved before the next one begins:

| Step | What is saved | When Agenity ends right after it |
|---|---|---|
| The Pod is ordered, the agent goes on working | the run beside the old one (`shift.run`) | Agenity finds the Pod by its key. One that never called home is stopped, its token is lost, and another one is ordered |
| The Pod has called home, Claude Code finds its sign-in there, the agent has nothing in work | nothing new | The step is done once more |
| Its commits are on the Git server, and what is in none lies in the state folder of Agenity | nothing new | The step is done once more. The branch is the same, and an archive that no row names goes away |
| The row of the agent says the other place | one change of one row | The new one is started, the old one is not |
| The new one works for a minute, counted from the start of its program and not of its container | that it has worked | The minute begins once more |

An agent that is waiting for a computer loses nothing meanwhile. A Pod that is there holds a part of the share of the cluster, so after ten minutes in which its agent had no pause it goes
away, and the move begins later.

**3. Its conversation goes with it where its program can go on with it.** That is Claude Code: the conversation is one file, `--resume` reads it, and that is the way
of its maker. The file is sent into the home of the new container behind the briefing, under the name of the folder there, up to 64 MiB. No note is asked for then: it would cost a turn, and
say less than the conversation. OpenCode keeps the conversations of all agents of a home in one database, so it, and a record that is too long, begin with the note, the last orders of the agent and
its own last words, as after a restart. Codex runs only in this installation.
That the record lies in the right folder with all its messages does not say that the program goes on with it. So Claude Code says that itself: its first hook (`SessionStart`) names the source, `resume` or `startup`, and
sends it over the line (`/conversation`). When it is `startup`, or the record is gone before the start, the agent hears its orders and its last words once, as after the loss of its container, and the person reads that its
conversation did not come along. It is not sent back for that: a program that never takes it would hold all agents in one container. The record here stays where it is. When the hook does not come, a line in the log
of Agenity says so. A sign-in is never sent: Agenity asks `claude auth status` in the new container, and the
answer is yes or no ([0005](0005-one-container-per-claude-sign-in.md), 0027).

**4. Only what the agent has committed goes to the Git server. What is in no commit goes over Agenity's own line.** The first try made a commit of all that lay in the folder and pushed it, without
the files that look like a key by their names. But no list of names is ever whole: of 21 files with a private key in them it knew two. And what was on a Git server once counts as read by all who can read there, also after it is
deleted. So the rule is the other way round. A commit is the word of the agent that others may have this; a file that is in none has no such word, and it goes only to the one place that needs it, over the line that carries the
terminal and the conversation of the agent too ([0007](0007-agents-call-home.md), 0027). Then a name that nobody thought of costs nothing. How it goes:

- `changes.sh`, mode `save`, pushes the last commit to a branch, never by force. It is the branch in the folder when nobody else works there, it is not the one of all, and it is not at the server already. Else
  it is `agenity/<name>`, or the next free number: a branch that is there can be one on which people work together (`develop`), and nobody has said that this work belongs on it yet.
- Mode `pack` writes the rest as `git stash` does, so what was staged, changed, removed and new stays what it was, with an index of its own: the folder, the index and the branch there stay as they are, and no program
  that the repository names runs. Agenity keeps the archive in its state folder (`luggage/`, only for its own user), and the row of the agent names it before the old place goes away.
- The new place lays it into its fresh clone (`lay.sh`) before the program of the agent begins. When that does not work the program does not begin, and the agent goes back. When its container is lost later it gets the
  archive once more. Where the branch has moved on by then, it lies in the stash, not over the newer work.
- What looks like a key by its name (`.env`, `*.pem`, `.npmrc` and so on) or begins as one, is larger than 50 MB, or is a repository in this one stays in the old folder, and so does what `.gitignore` names. The agent reads these
  names in its briefing, and asks the person for a key that it needs. The person reads them too, with the folder, also after a move by itself: only they can bring a key there. This list guards nothing any more. It only says what is better left where it is.
- Branches, tags and stashes that no server has go along too, from a repository that the agent has alone. No branch that is there already is changed: then the other one is `kept/<commit>`.

**A container that ends takes nothing with it.** That is so on the way back, when somebody else goes on with the work of an agent in the cluster, and at each stop (below). There nothing is left behind, so nothing is chosen: also what
`.gitignore` names, keys, repositories in the repository, what Claude Code noted for itself, and what lies beside the repository in the home come along, here in `.agenity/from-its-container`, because this home belongs to all.
Only three things end with it: programs, `/tmp` and what begins with a dot in the home (settings and caches of programs), and folders that programs make again (`node_modules`, `.venv` and so on), which the agent reads by name.
When it is more than 256 MB, or a submodule has work that no server has, or the Git server does not answer, the container stays, however long that is. It is tried again each minute. The person reads why once: at once when only
the agent can change it, else after ten minutes. What a person chose is off then, and they can choose again.

**The same holds for whatever ends a container** (`keeps_work.go`): Stop, Restart, Start fresh, a subscription that is taken back, a computer whose money is used up, and a program that ends by itself. Beside Agenity a person finds
the files and the conversation of an agent again after each of these, because they lie on the disk of the installation, and the page says "Its files stay". In a Pod they lie on a disk that ends with it. So:

- `keeps` saves the commits, the archive and, of Claude Code, the record of its conversation, and the row of the agent names them (`moves.kept`). It does so twice: while the program still runs, because then nothing has ended yet when it does not
  work, and once more after the program has ended, because a program writes when it ends too. Only then the Pod goes (`endFar`).
- The next start lays the archive into its folder, and Claude Code goes on with the record. "Start fresh" and a hand-over leave the record out. When a hand-over that a person chose does not start, the agent goes back to its own record, with the files as they are then.
- The names of the folders that programs make again stand in the briefing of the next one, and stay there until its agent has worked: when it is stopped twice before that, nobody has read them.
- An agent without a repository that Agenity knows has its files nowhere else at all. Its whole folder goes along (mode `folder`), but for what programs make again.
- Of what git leaves out, build output (`target`, `dist`, `build` and so on) stays behind when it is 20 MB or more. A smaller one goes along: nobody can tell from its name whether somebody has written it.
- Where it cannot be saved nothing ends. The answer is `NotKept`, 409 with `anyway`: the page asks, and only after a yes the container ends with what is in it. When the program has ended already, its container stays and Agenity goes on trying, also
  the next Agenity, and a start waits for it. The person reads that once.
- After that yes all is saved that can be, and only the rest is lost. When nothing could be saved, the next one does not go on with the conversation of the stop before: it would do again what came after that.
- A conversation of more than 64 MB cannot go along. A person who stops or starts the agent reads that and decides: its files stay, and a new conversation begins. Where nobody is there to decide, at a hand-over and when a subscription is taken back,
  it is so by itself.
- A delete ends all of it. Before that the answer names what lies nowhere else: files in no commit, and branches, tags and stashes that no server has. The archive goes away at once.
- A container that goes away by itself takes along what was done since its start. When nobody had said anything to its agent since then, the next one goes on with the saved record. Else it begins a new conversation and hears its orders and last words:
  with the old record it would do all of that once more.
- An archive goes away when the next one is there, when its agent is deleted, or when no row names it. As long as one row cannot be read none goes away: it can be the one that names it.
- A lock that a git has left which was ended in the middle (`index.lock`) counts for a minute, and as long as a git runs in that folder. Nobody else would ever take it away.

**5. Who moves by itself, and when.** Every agent that the cluster takes ([0027](0027-a-pod-gets-the-folder-of-its-account.md)), one after the other, helpers before their lead, when it is in no turn, has read
all that came for it, its screen is quiet, and no program runs that it has started. One stays:

| Who | Why |
|---|---|
| On a Claude account that nobody has signed in to in the cluster | it would wait for a person (point 6) |
| In no repository that Agenity can send to | nothing would be left of its work |
| With the sign-in of the computer, or with arguments of its own | they go nowhere else |
| Codex, a shell, the shepherd, Agenity itself | they run here only |
| Whom a person or its lead wanted here, by name | their word counts |
| Whose sign-in at the Git server has ended | only a person can sign in again. They read it once for all agents, with where to do that. No computer is ordered and no note asked for before, because a note costs a turn each time |
| Who shares its folder with others while something in it is in no commit | see below |
| Whose folder has a merge, a rebase or conflicts open | its state is in no commit and in no file, and only the agent can finish it. The person reads that once, and it counts as no try |

**A folder that several share** is what a lead and its helpers have by default. Whose a file is that is in no commit nobody can tell: git does not know, and the time of a file does not say who wrote it. When
each took all of it along, the half work of everybody was in the branch of each one, and the first merge of the lead was a conflict. When each took a part, a build of two that belong together was torn apart. So by itself
nobody leaves such a folder before all in it is committed. The person reads once who shares which folder, and which files are open. When it is committed, each goes with the same last commit, on a branch of its own. The
branches and stashes stay in the folder, and go with the last one who is left there alone. When a person moves one of them before that, all goes along, and the agent reads that some of it can be of others.

While the share of the cluster is used up nobody goes, and that counts as no try. The chat of a project gets one line for all its agents before the first one goes, with what does not come along: a program that
one of them has started, and files outside of its repository. Settings, "Where agents run", turns it off.

**6. Nobody stands still for a sign-in.** An agent on an account without a sign-in in the cluster starts here, also when the cluster was named for it by nobody. The settings ask once for each account. Above the page the question
stands when two or more agents of the account have shared the container for an hour and nothing else there needs the person. "Not now" puts it away there for good, and Agenity keeps that for the person (`SignInLater`). An agent that
can run only in the cluster does wait: then the line says so at once and cannot be put away. The button opens the sign-in of Claude Code in a small container that has the disk of that account and nothing else. After it the agents of the account move by point 5. Whoever signs in with another address than the one of the account, there or in the terminal of an agent, reads as whom its agents work, and the sign-in is
taken away: else all of them would go on with the subscription of somebody else. In the same way
a hand-over inside the cluster to a subscription that is not signed in there comes back into this installation first and goes on from here.

**7. It goes back when it does not work.** The old folder, the record of its conversation and its row are kept until the new one has worked for a minute. If its program ends, its repository does not come or
its sign-in is gone, the old one starts again with its conversation. By itself it is tried once more after half an hour. After the second time one sentence says why it stays. When a person wants it
the count begins anew, and each time they read what became of it.

An agent whose container ends gets a new one by itself, up to three times within an hour (`stands_still.go`). That holds for one that has moved too, but only from the moment its move has worked. In the
minute before, its old place stands ready with all that it had, so it goes back there: a new container would begin from the branch. Its lead is told nothing then, because there is nothing to do.

**8. The way back is the same way.** From the cluster the commits go to the Git server, all else and the conversation are fetched over the line (point 4), and the agent goes on in a clone of its own. It needs room in the memory of this
installation. Who was moved back by a person stays.

**9. The memory is counted where it is used.** An agent in the cluster is in no count of this installation (`noMemoryLocked`), and the settings say how many still share the one container.

## What it does not do

- A program that has left the process tree of its agent (a daemon that it started) is not seen, and ends with the move. The same holds for one that an agent starts in the first minute after its own start: what begins
  then counts as its tools. All others are looked for twice, before the computer is ordered and right before the move.
- After a move that failed, its commits stay on their branch. When the agent changes what it had committed, the next try takes the next number.
- The old folder here is not removed. It is the way back, and other agents can work in it.
- An older version of Agenity knows no moves. When somebody sets it back to 0.36.0, an agent that is on its way goes on where it is: the move stands in a field of the row (`move`) that this version
  leaves out, and it takes away the container that nobody knows. One that has moved stays in its container. But when that ends, its new one begins on `agenity/<name>` and without what was in no commit,
  because 0.36.0 knows neither the branch (`moves.branch`) nor the archive (`moves.kept`). The branch stays at the Git server, and the archive in `luggage/` until a newer version starts again. So before you set it back, move the agents back
  into this installation, or let them commit what they have.
- Before a move Agenity asks in the new container only whether somebody is signed in, and not who: the address stands beside the sign-in in the home where somebody signed in, and not on the disk of the account. So it is
  compared where the sign-in is made (point 6).
- It says nothing about an agent on a computer of somebody else ([0008](0008-programs-run-in-places.md)): nobody is sent there by itself.

## What was rejected

- Stop the agent and start a new one there with the note only: a note costs a turn, and says less than the conversation it was made from.
- Order the computer after the agent has ended: with a full cluster it would run nowhere.
- Copy the whole folder over the line, without the Git server: the history of a large repository goes over it at each move, and the commits of the agent are only on a disk that ends with the Pod.
- A disk of the cluster for the folder of each agent: it stays on one computer of the cluster or needs storage that many clusters do not have, it costs all the time, and what lies in it is no more readable for Agenity when that computer
  is away. An archive in the state folder needs only the disk that the installation has anyway.
- A commit of all that lies in the folder, pushed for the agent: see point 4.
- Move all of them at the start of the new version: eight Pods at once, each in the middle of something.
- Send the sign-in of this installation along: two containers would renew one sign-in, and the maker's program ends one of them (0005, 0027).
