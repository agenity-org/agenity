# 0027: An agent in a Pod of this installation gets the folder of its Claude account

- Status: proposed, 30 December 2026. Changes point 6 of [0007](0007-agents-call-home.md) for the installation's own cluster; everywhere else that point stays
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
| One node can use it, and one node is too small | One claim for each account. Every Pod of the account has it | Those of one account on one node: each has the label `agenity.org/account` and asks for the node where another with that label is. Two accounts can be on two nodes | **Open,** see below |

`elsewhere.kubernetes.signIns.enabled` of the chart turns the first two on.

**2. A Pod gets the folder of one account,** at `/run/claude-login`, writable. Its Claude Code reads the sign-in there and renews it there, as each
Claude Code beside Agenity does. The order for the Pod has the name of the account and nothing else of it: no part of a sign-in is in an order, a variable, an
argument, a log or the database, and Agenity still opens no such file. A test asks the kernel.

**3. Only in the cluster of this installation.** The computer of a stranger never gets a folder; there a person signs in, as before. The program that
creates Pods takes the name of an account only from an order for an agent, and the rule of the cluster takes this one volume and of it one folder `<account>/.claude`.

**4. The account is chosen as for an agent here:** the one that was picked, else that of the lead, else the one with the most room. When it needs a sign-in, nothing is
ordered, and the agent waits. An account cannot be removed while an agent in a Pod works with it.

**5. Without the volume everything is as before.**

## What we did not take

- **The daemon hands each Pod the part of the sign-in that lives for hours,** over the line. It needs no volume. But then Agenity reads and passes on sign-ins again,
  which 0005 ended, and Anthropic does not allow it: developers "may not collect, store, or intermediate Claude.ai credentials or session tokens"
  ([legal and compliance](https://code.claude.com/docs/en/legal-and-compliance), read on 30 December 2026). A person signing in to the unmodified Claude Code, also where a platform
  hosts it, is what that page allows. That is our reading, and no advice of a lawyer.
- **A token of `claude setup-token` in a variable.** One more sign-in for each account, and a key for a year where every process of the Pod reads it.
- **The whole volume of Agenity in each Pod.** It has the database, the keys and the folders of all projects.
- **A volume for each agent with a sign-in of its own.** It works with any disk, but a person signs in once for each agent. It is what is left where no volume can be on
  several nodes and one node is too small.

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

## Open: one claim for each account

It needs three things that are not decided, so nothing of it is built:

- **Who makes the claims.** The program that creates Pods has no right for that today, and the rule of the cluster takes one claim by its name. Either it gets the right to create
  claims, and the rule takes those with the name of this installation and of an account, or whoever runs the cluster makes them.
- **Where a person signs in.** Agenity's own Pod does not have these claims. So the first Pod of an account shows the sign-in in its terminal, and all later ones find it. An agent of that
  account beside Agenity would need a sign-in of its own.
- **What happens when the node is full.** The next Pod of the account waits, although other nodes have room. It says so, and nothing is lost.

## What follows

- The volume has to be usable by several nodes at the same time (`ReadWriteMany`). Most disks of clouds are not. With `accessMode: ReadWriteOnce` all Pods with a sign-in run on the node of
  Agenity. Each still has its own memory, but the cluster cannot spread them. The claim alone does not see to that: a Pod on another node would wait for its volume for ever, so
  the Pods ask for that node.
- An agent can read the whole sign-in of its account, as one beside Agenity can (0005). Who does not trust what an agent works on gives it an account of its own.
- Whoever turns this on later signs in once more for each account: the volume begins empty, and Agenity moves no sign-in.
- The sign-ins lie in the cluster also while no agent runs. 0007 decided against a volume for that reason. But Agenity's own volume has had them all along, so this adds no
  place where there was none.
- Codex and the others still run beside Agenity only: they do not run elsewhere at all yet.
