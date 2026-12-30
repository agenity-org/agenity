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
| All that lies in its folder is on the Git server | the branch | The step is done once more and makes the same commit (it has the time of the commit below it), so the branch is the same |
| The row of the agent says the other place | one change of one row | The new one is started, the old one is not |
| The new one works for a minute | that it has worked | The minute begins once more |

An agent that is waiting for a computer loses nothing meanwhile. A Pod that is there holds a part of the share of the cluster, so after ten minutes in which its agent had no pause it goes
away, and the move begins later.

**3. Its conversation goes with it where its program can go on with it.** That is Claude Code: the conversation is one file, `--resume` reads it, and that is the way
of its maker. The file is sent into the home of the new container behind the briefing, under the name of the folder there, up to 64 MiB. No note is asked for then: it would cost a turn, and
say less than the conversation. OpenCode keeps the conversations of all agents of a home in one database, so it, and a record that is too long, begin with the note, the last orders of the agent and
its own last words, as after a restart. Codex runs only in this installation. A sign-in is never sent: Agenity asks `claude auth status` in the new container, and the
answer is yes or no ([0005](0005-one-container-per-claude-sign-in.md), 0027).

**4. What is in no commit is saved by the script that shows the changes** (`changes.sh`, mode `save`). It writes a commit on top of the last one with an index of its own, so the folder, the index and
the branch there stay as they are, runs no program that the repository names, and never forces a push. It goes to the branch that the agent is on when nobody else works in that folder and it is not the
one of all; else to `agenity/<name>`, or the next free number. An agent that shares its folder with others therefore takes the state of the whole folder along, on a branch of its own. What the
repository does not have yet and looks like a key, is larger than 50 MB, or belongs to Git LFS or to another repository stays, and so does what `.gitignore` names. The agent reads these names in its briefing.

**5. Who moves by itself, and when.** Every agent that the cluster takes ([0027](0027-a-pod-gets-the-folder-of-its-account.md)), one after the other, helpers before their lead, when it is in no turn, has read
all that came for it, its screen is quiet, and no program runs that it has started. One stays:

| Who | Why |
|---|---|
| On a Claude account that nobody has signed in to in the cluster | it would wait for a person (point 6) |
| In no repository that Agenity can send to | nothing would be left of its work |
| With the sign-in of the computer, or with arguments of its own | they go nowhere else |
| Codex, a shell, the shepherd, Agenity itself | they run here only |
| Whom a person or its lead wanted here, by name | their word counts |

While the share of the cluster is used up nobody goes, and that counts as no try. The chat of a project gets one line for all its agents before the first one goes, with what does not come along: a program that
one of them has started, and files outside of its repository. Settings, "Where agents run", turns it off.

**6. Nobody stands still for a sign-in.** An agent on an account without a sign-in in the cluster starts here, also when the cluster was named for it by nobody. The page asks once for each account, on the first page only
when agents wait for it. The button opens the sign-in of Claude Code in a small container that has the disk of that account and nothing else. After it the agents of the account move by point 5. In the same way
a hand-over inside the cluster to a subscription that is not signed in there comes back into this installation first and goes on from here.

**7. It goes back when it does not work.** The old folder, the record of its conversation and its row are kept until the new one has worked for a minute. If its program ends, its repository does not come or
its sign-in is gone, the old one starts again with its conversation. By itself it is tried once more after half an hour. After the second time one sentence says why it stays. When a person wants it
the count begins anew, and each time they read what became of it.

An agent whose container ends gets a new one by itself, up to three times within an hour (`stands_still.go`). That holds for one that has moved too, but only from the moment its move has worked. In the
minute before, its old place stands ready with all that it had, so it goes back there: a new container would begin from the branch. Its lead is told nothing then, because there is nothing to do.

**8. The way back is the same way.** From the cluster the work goes to the Git server, the conversation is fetched over the line, and the agent goes on in a clone of its own. It needs room in the memory of this
installation. Who was moved back by a person stays.

**9. The memory is counted where it is used.** An agent in the cluster is in no count of this installation (`noMemoryLocked`), and the settings say how many still share the one container.

## What it does not do

- A program that has left the process tree of its agent (a daemon that it started) is not seen, and ends with the move.
- After a move that failed, the saved work stays on its branch. When the agent changes something after that, the next try takes the next number.
- The old folder here is not removed. It is the way back, and other agents can work in it.
- It says nothing about an agent on a computer of somebody else ([0008](0008-programs-run-in-places.md)): nobody is sent there by itself.

## What was rejected

- Stop the agent and start a new one there with the note only: a note costs a turn, and says less than the conversation it was made from.
- Order the computer after the agent has ended: with a full cluster it would run nowhere.
- Copy the folder over the line, without the Git server: then what it has made is only on a disk that ends with the Pod.
- Move all of them at the start of the new version: eight Pods at once, each in the middle of something.
- Send the sign-in of this installation along: two containers would renew one sign-in, and the maker's program ends one of them (0005, 0027).
