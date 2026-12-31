# 0043: Each project has a login of its own at the built-in Git server

- Status: accepted, 31 December 2026. It builds on [0011](0011-a-person-signs-in-at-the-git-server.md) (git asks the daemon) and [0012](0012-the-built-in-git-server-without-containers.md) (the
  server), and [0030](0030-each-push-is-checked-in-a-round.md) rests on it: whoever is judged is not the judge
- Patterns: least privilege for each project; a credential broker, so nobody holds what they only use; no confused deputy: the daemon looks up in its own list whose repository it is, and never
  in what an agent can write, and what it writes in the words of an agent goes with a login that is good for that one project; mutual authentication, the server first: a challenge that is new each time and bound to the connection and to who listens there; separation of duties between who works and who judges; a change of the logins by expand and contract, with a new key at its end; what shall be is written down first and
  then made so, step by step, so each step can be done again

## The problem

An agent needs a login for each push and each ticket, and at the built-in Git server nobody but Agenity can say which one. What a person relies on hangs on it: that who works in a project reads and changes that one and no other, that a
protected branch is protected, and that what Agenity says at a commit is the word of Agenity. A server can hold somebody to that only when it can tell them apart. So one login for all that work there is not enough.

## The decision

**1. Two accounts at the server for each repository.** A project is a repository there. The first account is that of its agents, a collaborator with the right to write: code, tickets, labels, pull requests, reviews, comments. The
server itself keeps the rest from it. Settings, protection, collaborators, hooks and removal belong to who administers a repository: that is the second account, the one of Agenity itself (section 5). Both are "restricted" (they see only what they were let into), make no
repository, no fork and no organization, and do not administer the server. All repositories are private now, because a public one can be read by every account. The repositories stay where they are, under the
administrator, so no address of a clone changes. Nobody but Agenity administers one of them: whoever else was let into it goes on reading and writing there.

**2. What an agent gets is a token of the first account,** for repositories and tickets, and to read who somebody is. No agent gets one of the second. Each account has a password because the server wants one: it is made up, stored nowhere, and nobody
knows it. Agenity keeps the tokens beside the login of the administrator, in a file that only its own user can read (`logins.json`).

**3. Git asks for it.** The settings of a clone name the program that asks, as for an account that a person signed in to (`agenity git-login`). The daemon knows which agent asks and in which clone it works, and
which repository that clone is of: from its own list, never from the settings of the clone, which an agent can write. The folder of a clone is of one repository for good. When the names of two make one name for a folder
("my-app" and "my.app"), the second one gets a few signs of its address behind the name, also when both are opened at one moment. A clone from before Agenity kept that list is of the one repository at the server that its folder is
called after, and is noted then. When several fit, or the clone says that it is of another one, nobody guesses: it has no login until a person opens the project once more, in a folder of its own. No login stands in the environment of an agent. A program that wants one for the API gets it
with `git credential fill`. The same holds for an agent in a Pod, on another computer or in a cluster of somebody's own, whose git goes through the daemon, and for the tickets that an agent reads and writes
with Agenity's tools.

**4. Agenity reads a project with the login of that project too:** the round that fetches a push ([0030](0030-each-push-is-checked-in-a-round.md)), the reader of the log ([0032](0032-one-log-and-the-rules-of-counting.md)), the memory
([0036](0036-what-a-project-knows.md)), and every page and phone. So an address that somebody slips it opens no more than that login does. The box in which a check runs, here or in a cluster, gets no login at all: the files are brought to it.

**5. What Agenity writes in a project goes with its own account there:** what a person does on the Board, "Agenity: check" at a commit, a merge when a person or the method says so. So whoever reads a commit can tell the word of the
judge from that of an agent. This account administers the one repository and sees no other. Much of what Agenity writes are the words of an agent: about the file that a person keeps, in a pull request that it merges. And the server does what words say,
such as "closes owner/name#1", with the rights of who wrote them, wherever that one has any. So nothing is written with a login that has rights in two projects, and what stands in one project works in that one alone.

The login of the administrator is Agenity's alone too. With it Agenity makes projects and their accounts and lists them for the person who opens one, and it writes nothing in them. It is a token now in both ways of running the server, and
Agenity makes a new one at each of its starts.

**6. The move, at the start of Agenity, by itself:**

| Step | When Agenity is stopped after it |
|---|---|
| For each repository: write down which two accounts it gets | The next start goes on with these names |
| Make the repository private | It can be done again |
| For each of the two, that of the agents first: make the account, take away what it shall not have, let it in | Each of them can be done again |
| Make its token, end every other one of that account, write it down | A token that nobody wrote down ends at the next start |
| When each has had its turn: make the administrator a new token and write it down | The next start makes another one |
| Half a minute later, when nothing works with the old one any more: end every other token and the password | The next start does it |
| When somebody has signed in at the pages of the server with an account of Agenity since the last time: start the server anew, because an open page outlives the password that opened it, and end the tokens and the password once more | The next start does it |
| Take the right to administer the server from all other accounts | The next start does it |
| All of it once more for each repository, so that each is as it shall be from the moment on when the old login has ended. Who was let in as an administrator reads and writes there from now on, and the accounts of another project have no place there | The next start does it |

An agent that needs the login of its project before its turn has come gets it at once: the same steps for the one repository. The old login goes on until each project has had its turn, so there is no moment without a way to push. A project whose login the server refuses holds up no other one: it alone has none until it can be made, Agenity tries again by itself, and who works there reads why. An account that cannot be ended holds up nothing either, and is named in the log. When the server itself does not answer, nothing ends.

**7. Case by case:**

| | |
|---|---|
| Two teams or two projects on one repository | One login: whoever may work there may do the same there |
| A project with several repositories | Each clone has the login of its own repository |
| A second repository that an agent writes into the settings of its clone | None. A person opens it as a project |
| A clone from before the list of projects, while the server starts or does not answer | "Nobody can tell now" is the answer, never "none": no login, no ticket and no memory is given, the pages and the agents hear why, and what happened meanwhile gets into the log as soon as the server stands |
| A folder that Agenity did not clone, with an address of this server in it | No project there: no login, no tickets, no memory. Nobody knows who wrote the address |
| A clone whose settings Agenity cannot read, because they belong to another user | It has its login: that rests on what Agenity knows, not on the settings |
| Two projects that share one folder since an earlier version | Each gets a folder of its own when a person opens it. What was not pushed stays where it is |
| A clone on a person's own computer that signs in as the administrator | That login ends with the move. The person opens the project in Agenity, or makes an account at the server with the commands of Gitea |
| An agent that starts another one in the clone of another project | Refused, because the new one would have the login of that project. A shepherd may: a person made it for all projects |
| An agent that comes home from another computer, or that starts one here from there | A clone for it alone, with the login of the project that the clone is of |
| A team with another name | Nothing changes at the server |
| A repository that gets another name at the server | It keeps its accounts: Agenity knows it by its number |
| A repository that is gone | Its accounts go at the next start; until then they can do nothing |
| A new repository under the name of one that is gone | New accounts and new tokens |
| Words in one project that name a ticket of another one | They do nothing there, whoever has written them in Agenity |
| An account at this server that a person has connected in Agenity | Nothing goes with it at this server: it can have rights in several projects |
| Accounts that somebody made at the server by hand | They stay, and read and write what they were let into. They administer neither the server nor a project of Agenity. What is their own, a repository or an organization with its teams, stays theirs. The log names each account that lost a right |

**8. The way back.** The version before finds the login of the administrator where it always was. It works there as a password too, and that version writes its own way to ask into each clone again. When this one comes
back, the login that agents had meanwhile ends as at the first time.

**9. A login goes to the server itself and to nobody else.** At its address every program of this computer can listen while the server does not run, and with containers those of the agents can too. So the server shows first that it is the
one of this Agenity (`internal/discovery/own.go`, `internal/runtime/gitea_own.go`): Agenity lays a new text into the server's own folder, asks for it, and sends a login on that same connection when it gets that text. Each text is for one
time, so whoever has heard one has nothing. Where the system says who listens, on Linux, Agenity asks once for each listener and looks afterwards whether it is still the same one: as long as somebody else listens there the server does not, so nobody
can pass the question on to it. Where nobody says it, as on a Mac, each connection is asked. That holds for all that Agenity asks and writes there, for the git that it runs, for the git of an agent on another computer, which goes through it, and before
the git of an agent gets a login. In the container the text comes in as the input of a command, because everybody reads the arguments of a program. When it is somebody else, nothing is sent, the log says so, and the person reads that the
address is in use. Gitea stays without listening then, so Agenity ends it and starts it again: when the other one has gone, the server is back.

## What we did not take

- **The login of the project in the environment of the agent.** It would stand in the environment of all its programs and in what they print. It would also have to stay the same while the agent runs.
- **The administrator as a second try** when the project has no login yet. Then nothing would have changed for whoever waits for that moment.
- **The administrator as the one who writes,** with the words taken out that the server acts on. It knows many ways to name a ticket, and a new version can know more.
- **To switch these words off at the server.** Then they would do nothing in their own project either, and a ticket that is named would still show it in the other one.
- **An owner for each project** (an organization of its own at the server). It would change the address of each clone.
- **A key for each agent.** Agents of a project share a folder and a branch, so it would separate nothing, and there would be more to end.
- **To let nobody in without a sign-in, in the container too.** With all repositories private there is nothing to see. And the version before asks the server without a sign-in whether it runs, so it would not come up again.
- **To know the server by a text that stays the same,** or by the name and the version that it says. Who has heard them once can say them too.
- **To open the address in Agenity and hand it to the server.** Then nobody else could ever listen there. But a podman that runs its containers on another machine, as on a Mac, hands nothing over, and the version before would not find its server.
- **To encrypt the file of the administrator.** The version before could not read it, and the key would lie beside it for the same user.

## What follows

- Tickets, comments and pull requests of agents show the account of the project's agents (`agenity-<name>`), those of a person on the Board and of a round that of Agenity there (`agenity-itself-<name>`).
- Without containers all agents are the user of the daemon, as ADR 0012 says. The server holds each login to its rights there too; between the files of the daemon and an agent stands only that user.
  An agent in a container or a Pod of its own does not reach these files. In a container it still shares the network with the server, which is why section 9 is there.
- Git makes its connections itself. Between the look at who listens there and that connection lies a moment. What Agenity asks itself has none.
- A program that holds the address keeps the server from starting there. No login goes to it, and the projects there wait until it has ended.
- The program in the image of an agent has to know `git-login`, as ADR 0011 says already. Those from before 0.19.0 do not.
- The container of the server is made anew once with the update, for two settings: no fork beyond the limit of an account, and open pages of the server end with it. Without containers the file of the server gets
  the same two.
- What a person has set up for a repository at the server by hand, such as a hook or a copy to another server, stays as it is. Agenity makes none of them.
- A protected branch is kept from agents from now on. Which branches are protected is not decided here.
