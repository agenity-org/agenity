# 0087: A Git service is a connector

- Status: accepted, 2 January 2027. Point 7 is replaced by [0106](0106-the-git-server-that-comes-along-is-a-connector-too.md): the Git server that Agenity itself starts is a connector too
- Patterns: ports and adapters with dependency inversion at the seam (the program asks an interface and never for a name); one registry that the services fill themselves; facts as data, behaviour as code; an
  anti-corruption layer towards an adapter that somebody else has written, with the Board as the trust boundary; capability by asking (what a service cannot do it says itself); one contract test for all;
  a generated list of imports; least privilege for an adapter. Nothing in the store changes, so there is no step of the database
- Builds on: a service is a connector ([0077](0077-every-service-is-a-connector.md)) and the Board on tickets of a Git service, for which the same tests run at each of them

## The problem

Voice, models, places, agents, tools and events could be added by anybody. Git services could not. Four of them stood in the program by name, in about 90 files: in the Board, in what an agent has in its
environment, in the links of the memory, in the forms of the page. Whoever works with a fifth one had no way in, and each of the four was a case of its own wherever something was asked.

## The decision

**1. There is one contract** (`internal/forge`). It has no HTTP and no store. A service gives a `Server` for an address and an account, and that gives a `Repository`: its tickets, pull requests, files, branches and
the result of the checks at a commit. Small interfaces, put together. What only some can do, such as a sign-in with the browser or a repository of one's own, is an interface of its own, and the program asks for it.

**2. What is a fact stands in the file, what is behaviour in the code of the service.** `service:` in `connector.yaml` says the hosts, how the token is sent, in which variables programs look for it, what it has to be
allowed to do, whether there are groups in groups, how long a status may be, where a page lies, why there are no tickets, and where a token is made. The program asks `forge.Of(kind)` and never for a name.

**3. The code of a service lies in its folder** (`connectors/<name>/service.go`), and `go generate ./connectors` writes the list of them. What three of them share is `internal/forge/hub`. Take a folder away, write
the list anew, and Agenity builds, starts and passes its tests (`scripts/without-providers.sh`).

**4. A folder alone is enough.** With `by: adapter` a program in any language answers about thirty calls in JSON, and `internal/connectors/git_calls.go` makes the same contract of them. `agenity connector new --kind code`
writes one that works. The calls stand in `docs/PLUGINS.md`.

- **What an adapter says is checked**, for it is somebody else's. An answer about another repository or another ticket, an address that is not below the repository, a pull request that is open and merged, or a list
  without an end is refused, and the person reads what it did. What was merged is read again. This is done in one place, where its JSON becomes ours (`git_calls.go`). The name of a branch goes on from there to git and into the
  words for an agent, so one in which git or a shell could read something else is no name, and where Agenity writes a command line it quotes the name besides (`forge.InShell`).
- **What it says in its own words stands there as its words,** and without its account: neither the whole nor its secret half, nor the forms in which they go over the network (`hides` in `adapter.go`, where each answer comes in).
- **One function says whether an account rests** (`GitProvider.Rests`): its service is switched off or gone, or another program speaks for it, or that one goes elsewhere. Then nobody gets its token: no agent that starts, no push,
  no clone, no step of Agenity itself. It stays where it is, and the page says why. A call that goes on at that moment ends.
- **The form for a token names the program and each host to which it goes** (`git.services`). The answer comes back with the mark of what was shown, and another one in the meantime is refused.
- **Git itself never asks the adapter.** The address, the name and the token for a push come from the vault of Agenity.
- **An adapter says less about itself than one of ours.** Which header carries the account, which other hosts there are, or that a file there runs on its own, would be a way around what the person has read. So a file
  with an adapter that says it is refused.
- **One folder speaks with one server.** Another server of the same kind is the same folder with another `id`.

**5. An App is something that a service can do** (`internal/forge/gitapp`). Whoever can make one offers it, with its own pages and sentences, and the page says "with a few clicks". The same holds for steps with a key at
a service that runs them itself.

**6. The page gets the services with the answer about the setup** (`git.services`): the name, the address, whether there can be one of your own, where a token is made and what to choose there, whether there is an App.

**7. The Git server that Agenity itself starts keeps its name in four files** of `internal/runtime` (`embedded_gitea.go`, `gitea_logins.go`, `gitea_own.go`, `gitea_program.go`). They start a certain program, write its
settings and make its users. To speak with it, they take the way of all.

**8. A test holds it.** It reads the program and the page, and is red for each line with the name of a Git service outside of its folder. `internal/connectors/testdata/names-kept.txt` has the few that stay, each with its
reason.

## Who could do what (STRIDE), for an adapter

| | Who tries it | What stands against it |
|---|---|---|
| Spoofing | An adapter says that an account is somebody else, or speaks as if it were Agenity | It is asked with the account of one person, and its answer counts for that account alone. Its sentences stand there as those of the adapter |
| Tampering | It answers with the address, the commit or the ticket of another repository | Each answer is held against what was asked, and refused by name |
| Repudiation | Somebody says that it was not their yes | Who said yes to which program and which addresses is kept with the account |
| Information disclosure | It sends the account to another host | It reaches the hosts that the person read and no other; the account is given for one program and its addresses, and rests when one of them changes or the service is switched off. No text of it has the account in it |
| Denial of service | An answer without an end, a program that hangs | 60 seconds, 32 MB, a bound on the pages of a list |
| Elevation of privilege | Its file names a variable that another program reads, or a place where programs keep keys; the name of a branch is a command | A variable begins with the `id` of the connector, ends with `_TOKEN` or `_KEY` and is none of another service or coding program; such places and files that run are refused; such a name is none |

## What was left

- **A plug-in that runs inside of Agenity** (Go plug-ins, a shared library): it would see each account, and it would have to be built for each version.
- **A general file that describes any REST service without code:** tickets, labels and pull requests differ in what they mean and not only in how the fields are called.
- **A package of its own for the Git server that Agenity starts:** it shares the lock, the vault and the process list with the runtime, and the move would have changed more than it tidied.

## What follows

- An adapter is a container for each call, so a Board at one is slower to read than at one of ours.
- An agent that works while a service is switched off still has the token in the variable of the service's own tool until it starts again. Git asks Agenity each time where a program speaks for the service or a person has signed in, and gets none. A token that was pasted for a service that came with Agenity is in the environment of that agent for git too, until it starts again.
- A program that Agenity does not know can read a variable with the `id` of a connector that is called like it. The person reads the name of the variable before they add it.
- "Try it" on the shelf cannot try a Git service before it has an account, as before.
- A project at a service that runs no workflow file gets none any more, and a note says that Agenity runs the checks itself.
- The ways of the three servers and of an adapter are held by the same tests of the Board. An adapter was proven with a made-up service, and with no real one yet.
