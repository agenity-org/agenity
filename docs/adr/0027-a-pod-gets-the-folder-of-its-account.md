# 0027: An agent in a Pod of this installation gets the folder of its Claude account

- Status: accepted, 30 December 2026. Changes point 6 of [0007](0007-agents-call-home.md) for the installation's own cluster; everywhere else that point stays
- Patterns: single writer (Claude Code alone reads and renews a sign-in, under a lock of its own); least privilege (a Pod sees the folder of one
  account); least knowledge (Agenity names a folder and opens no file); bulkhead (a volume with the sign-ins and nothing else); graceful degradation

## The problem

An agent in a Pod of its own has memory of its own, and no other agent can end it. But each new Pod asked a person to sign in to Claude in its
terminal ([0007](0007-agents-call-home.md), point 6), and the sign-in went away with the Pod. A lead that starts five helpers would need five sign-ins, each
time. So agents stayed in the one container of Agenity.

## The decision

**1. One folder for each account** ([0005](0005-only-claude-code-signs-in-to-claude.md), point 3), on storage that has the sign-ins and nothing else. Every Claude Code on
that account works in this one folder, so nothing is ever copied and a person signs in once for each account. How the folder reaches several Pods depends on the storage of the cluster:

| The storage | How it reaches them | Where the Pods run | |
|---|---|---|---|
| Several nodes can use it at the same time (`ReadWriteMany`) | One claim with the folders of all accounts. Agenity has it where they were, and a Pod sees the folder of its account | Anywhere | Built |
| One node can use it (`ReadWriteOnce`), and one node is enough | The same claim | All with a sign-in on the node of Agenity | Built |
| **One node can use it, as disks of clouds are. The default** | One claim for each account. Every Pod of the account has it, Agenity does not | Those of one account on one node. Two accounts can be on two nodes | Built, see below |

`elsewhere.kubernetes.signIns.enabled` of the chart turns it on, and `signIns.volume` chooses: `account` for the last row, `shared` for the first two.

**2. A Pod gets the folder of one account,** at `/run/claude-login`, writable. Its Claude Code reads the sign-in there and renews it there, as each
Claude Code beside Agenity does. The order for the Pod has the name of the account and nothing else of it: no part of a sign-in is in an order, a variable, an
argument, a log or the database, and Agenity still opens no such file. A test asks the kernel.

**3. Only in the cluster of this installation.** The computer of a stranger never gets a folder; there a person signs in, as before. The program that
creates Pods takes the name of an account only from an order for an agent, and the rule of the cluster takes this one volume and of it one folder `<account>/.claude`.

**4. The account is chosen as for an agent here:** the one that was picked, else that of the lead, else the one with the most room. With the shared volume nothing is ordered while the
account needs a sign-in, and the agent waits. With a claim for each account Agenity cannot see whether somebody is signed in there, so it orders the Pod, and that asks in its
terminal. An account cannot be removed while an agent in a Pod works with it.

**5. Without the volume everything is as before.**

## What we did not take

- **The daemon hands each Pod the part of the sign-in that lives for hours,** over the line. It needs no volume. But then Agenity reads and passes on sign-ins again,
  which 0005 ended, and Anthropic does not allow it: developers "may not collect, store, or intermediate Claude.ai credentials or session tokens"
  ([legal and compliance](https://code.claude.com/docs/en/legal-and-compliance), read on 30 December 2026). A person signing in to the unmodified Claude Code, also where a platform
  hosts it, is what that page allows. That is our reading, and no advice of a lawyer.
- **A token of `claude setup-token` in a variable.** One more sign-in for each account, and a key for a year where every process of the Pod reads it.
- **The whole volume of Agenity in each Pod.** It has the database, the keys and the folders of all projects.
- **A volume for each agent with a sign-in of its own.** It works with any disk, but a person signs in once for each agent.

## Two Claude Codes on one sign-in

A renewal ends the token before it, so two at once would end the sign-in. Claude Code holds a lock while it renews: it makes the folder `.oauth_refresh.lock` in the folder of the
account and notes beside it who holds it. To make a folder is one step that only one can win, also on a file system over the network. Tried with
Claude Code 2.1.357 and a made-up sign-in that had run out:

| | What the second one did |
|---|---|
| The first one holds the lock and waits for an answer | It did not ask for a renewal |
| The first one was killed while it held the lock | It took the lock over 9 seconds later and asked |

Whether the holder still lives a Claude Code can only see among its own processes, and a Pod sees no processes of another. Its program has a case for that and then leaves the lock alone
("foreign_pid_space"). **Not tried:** two Pods, and a file system over the network. There a file that was just renewed must not look old to the next one that gets the
lock. Before several Pods share an account in earnest, that is to be tried on the storage of the installation.

## One claim for each account

- **The program that creates Pods makes the claim,** and nobody else (`connectors/kubernetes/pods/claims.go`): `ReadWriteOnce`, 1 GB, of the class in the settings, before the first Pod of the account. It may
  create and get claims, and not delete one: nothing removes a sign-in by itself, also not the end of the installation, because the claim has no owner. A person who wants it gone removes the claim.
- **Two installations can be in one namespace,** and both can have an account of the same ID. So the claim is called `<installation>-account-<account>`. Over 63 characters that is cut to the first 52, a dash and
  ten characters of its SHA-256. A claim that is there is taken only when its labels `agenity.org/pods-of` and `agenity.org/account` have the right values; else the order is refused in one sentence. The rule of the
  cluster holds the Pod and the claim to the same names. It cannot compute a hash: of a name that is cut it sees the first 52 characters only, and there the labels alone tell two accounts apart.
- **All Pods of an account are on one node.** Each has the two labels, and asks for a node where another Pod with both is (`podAffinity`, required). The first one matches nobody but itself. The scheduler lets such a
  Pod run anywhere, because otherwise none of a series would ever begin (`satisfyPodAffinity` in Kubernetes). Its code of version 1.34.1 was tried with Pods as this program makes them: the first one may go to each of
  three nodes, the second one only to that of the first, one of the other installation to all three. Without the label on the Pod itself it may go nowhere.
- **A person signs in once for each account, and no agent waits for it.** While nobody has signed in to an account in the cluster, its agents start and stay beside Agenity (`StartsIn` in
  `internal/runtime/signs_in_there.go`). Settings, "Where agents run", asks once for each account, and Home only when an agent waits for it ([ADR 0033](0033-the-agents-that-run-move-by-a-hand-over.md), 6). The button opens the program's own sign-in in a small container with the disk of the account, as the window for an account here does. When Claude Code says there that somebody else is signed in than
  the one as whom the agents of that account work, the sign-in is taken away again and the person reads why.
- **Agenity knows that an account is signed in there from Claude Code only.** `claude auth status` in a container says it, and Agenity keeps the ID of the account and the time in `signed-in-there.json`, nothing else. When a
  container finds no sign-in any more, the note goes and the question is there again.
- **Where no agent may run beside Agenity,** one on Claude goes to the cluster all the same and asks in its terminal, because the choice is to wait there or not to start. The page asks for that account too. When several wait
  at the same time, one sign-in is enough: the others see that the file was written, without reading it, and go on. Where Agenity has no account at all, the agents in the cluster share one that is called `claude`.
- **When the node is full, the next Pod waits,** although other nodes have room. Its card says that all agents of one account share one computer, and that it begins when another one ends. Nothing is lost.
- **The rights of the files stay as they are** (`fsGroupChangePolicy: OnRootMismatch`). Without it the node opens every file of the disk for the group at each start of a Pod, also the sign-in, while others work with it.

**Not tried yet: two Pods on one sign-in** on such a disk in a real cluster. That a lock and a renewal are seen at once by the others is what one node and one file system promise, and not what somebody has watched.

## What follows

- A sign-in in the cluster that ends while its agents work is noticed at the next start of a container. An agent that is asked for it in the middle of its work waits, and the page says so.
- The shared volume has to be usable by several nodes at the same time (`ReadWriteMany`). Most disks of clouds are not. With `accessMode: ReadWriteOnce` all Pods with a sign-in run on the node of
  Agenity. Each still has its own memory, but the cluster cannot spread them. The claim alone does not see to that: a Pod on another node would wait for its volume for ever, so
  the Pods ask for that node.
- An agent can read the whole sign-in of its account, as one beside Agenity can (0005). Who does not trust what an agent works on gives it an account of its own.
- Whoever turns this on later signs in once more for each account: the volume begins empty, and Agenity moves no sign-in.
- The sign-ins lie in the cluster also while no agent runs. 0007 decided against a volume for that reason. But Agenity's own volume has had them all along, so this adds no
  place where there was none.
- Since January 2027 Codex runs there too ([0092](0092-an-agent-reaches-the-maker-of-its-model.md)). Each account of ChatGPT has a claim of its own as those of Claude have, with the same
  folder in it, and the same window. That is so with a claim for each account only. On the shared volume Agenity would see those sign-ins, and there an agent on Codex is asked in its own terminal.
