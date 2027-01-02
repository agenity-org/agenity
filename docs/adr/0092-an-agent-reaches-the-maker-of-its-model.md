# 0092: An agent reaches the maker of its model, whoever that is

- Status: accepted, 2 January 2027
- Patterns: a forward proxy (`CONNECT`) as an egress gateway with one list for each workload; zero trust (who asks is known by its line, and asked again while the
  connection is open); least privilege (the hosts of one maker, port 443); one place of decision at the border of trust; look up once and connect to the checked address; a
  bulkhead (32 connections for each agent); fail closed, with the reason in words; a published language (the file of the maker says its hosts)
- Builds on: a maker of models brings all of its own ([0088](0088-a-maker-of-models-brings-all-of-its-own.md)); what a person connects has a way out
  ([0091](0091-what-a-person-connects-has-a-way-out.md)); an agent elsewhere has one line home, and that says who it is
  ([0008](0008-programs-run-in-places.md)); accounts in the cluster ([0027](0027-a-pod-gets-the-folder-of-its-account.md))

## The problem

Most programs ask their model through Agenity (`/model/`). Two sign in with a subscription themselves and talk with its maker: Claude Code and Codex. An agent in a container
of its own gets there only when the network of the container is open for that maker. Where it is closed, somebody has to write the names of a maker into a rule of the network
before anybody can use it, and the next maker needs the next rule. And Codex did not run in a container of its own at all.

## The decision

**1. The maker says its hosts,** in its file, beside `form: program`: `hosts: [api.hill.example, login.hill.example]`. Names only, no star, no port, no address in numbers. They
are in Agenity or come with the installation. Nobody types them, and a connector that a person adds cannot name any.

**2. An agent asks Agenity for a connection, over the line that it has.** The line ends in its container at `127.0.0.1:9090`, where its tools and the way to other models are. There
Agenity now takes `CONNECT host:443` too. The line says which agent asks, so there is no password in the container, and nothing that could stand in a log, a terminal or a history.
Agenity puts the credential of the agent to the call, as it does for the tools, and the same check looks at it. What is in the connection is between the program and its maker.

**3. It gets the hosts of the maker on which it runs, and no other.** Agenity looks that up itself at each connection. A program that signs in
itself runs on the maker to which it does, whatever name somebody gives its model. Another host, another port or an address in numbers is refused with a sentence that names the host. The program says inside of the connection which host it wants (the name in the first message of TLS). When that is another one, or the program
hides it, the connection ends: many hosts share one address, and without this the name of a maker would open all of them.

**4. Onwards it goes as what is connected does:** over the way out where there is one, for the maker by its ID in the register, and else from Agenity itself. Both look the name up once and go
only to an address of the open internet. What the way out finds in the network here stays closed to an agent, also where Agenity would go there itself for a person. An agent never gets the
way out itself, its address or its token.

**5. A connection ends with what it was given for.** Agenity asks again whether the agent still runs with this credential and on this maker, before the first byte goes on and then every
five seconds. When its container ends, its line does, and all that goes over it. An agent has at most 32 connections at once, and one without a byte for ten minutes ends.

**6. One line for each connection,** JSON on standard output: `time`, `agent`, `host`, `verdict`. The verdicts are those of 0091, and two more: `not-its-maker`, and `other-name` for
a connection whose first message names another host or hides it. Where somebody signs in and no agent is there yet, `for` with the maker stands in the place of `agent`. Nothing else of the
call stands there.

**7. Only the program takes this way, and only where it has to.** Before it starts, a small script in the container tries the hosts of the maker directly. When it reaches all of them, all stays as it was, and
what the program opens on the web works. Else the program gets `HTTPS_PROXY`. What it runs (`git`, `npm`, `curl`) does not get it: Codex leaves the variable out
(`shell_environment_policy`), and Claude Code takes it away before each command (`CLAUDE_ENV_FILE`). Both are settings that Agenity writes for it anyway.
This is for the commands and no guard: one that asks Agenity itself gets the hosts of the same maker and no others.

**8. Whoever signs in there goes the same way.** That is an agent without an account, in its terminal, and the window that opens for an account of the cluster. This window belongs
to no agent and gets the hosts of the maker to whose account somebody signs in. So does the question who is signed in there, before an agent moves: Codex asks its maker for that.
The container that waits for the move gets this connection for the maker of its sign-in, and nothing else of Agenity before the agent is there.
Whoever is taken out of this Agenity or blocked loses the open windows of their sign-ins at once.

**9. A program that signs in itself runs elsewhere, whichever it is.** What was written for Claude Code holds for each one that Agenity knows how to sign in (`signers.go`): the sign-in
in the terminal, the account of the cluster, and the question for it on the page. So Codex runs there now, with `codex login` and its code. Its file with the sign-in lies on the disk of
that one account, and the folder of an agent has a link to it, as here ([0021](0021-codex-signs-in-to-chatgpt-itself.md)). That needs a cluster with a disk for each account
([0027](0027-a-pod-gets-the-folder-of-its-account.md)); without one, and on the computer of a stranger, somebody signs in for each agent.

## What was not chosen

- **A proxy with a password in its address.** The brief had it. The line knows the agent already, and an address with a password shows up in what a program prints.
- **Always through Agenity.** Claude Code opens pages of the web itself. Where the network of the container lets it, that would stop.
- **The hosts in a rule of the network, written by Agenity.** It would need the right to write such rules, and they hold for addresses and not for names.
- **Opening the calls** and counting what they use. It would need the sign-in of the person in Agenity, and the makers give it to their own program only.

## Consequences

- An installation can close the network of agents for everything but Agenity. It needs no name of a maker any more.
- In a closed network the program itself opens no page of the web: it is refused and told so. What an agent runs was closed there before.
- Agenity does not go over a proxy that stands in its own environment for an agent: it would not know the address to which it leads. Such an installation needs the way out.
- Agenity reads no conversation of Codex in a container, as here. An agent on Codex that moves into the cluster begins a new one there and reads where the work stands.
- A third program that signs in itself needs an entry in `signers.go` and its words for a container in `signers_there.go`. Its maker and its hosts stand in files.
- Whoever takes a new version of Codex or Claude Code into the image runs `TestTheRealProgramsReachTheirMakersThroughAgenity` first (`AGENITY_REAL_PROGRAMS`, as in
  [0019](0019-agenity-itself.md)): what they ask, and how, is theirs.
- A maker that takes a new host needs a new line in its file. Until then the log says `not-its-maker` with the name.
