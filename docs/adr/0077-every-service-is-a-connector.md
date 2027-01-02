# 0077: Every service is a connector, and anybody can add one

- Status: accepted, 1 January 2027. It extends [0002](0002-registers-instead-of-lists-in-the-code.md) (the registers stay, and connectors fill them) and takes the place of
  point 8 of [0008](0008-programs-run-in-places.md) (a provider of computers was a part of the program)
- Patterns: ports and adapters; an anti-corruption layer at the edge of each provider; strangler fig; least privilege and zero trust for an adapter; one process for each
  call and no state at rest (CGI, RFC 3875); an account and its address are asked for in one step, like a capability
- Builds on: the registers, the places (0008), the voices ([0006](0006-voices-to-choose-from.md)), a box for each step with a key
  ([0059](0059-an-agent-asks-for-a-step-and-never-holds-its-key.md)), the automations ([0060](0060-automations-come-do-one-thing-and-are-gone.md))

## The problem

Agenity knew the names of some providers. Their addresses, prices and sentences lay in Go files and on pages, and one of them had a client, a page and a field of its own in A2A.
Somebody with another provider had to change Agenity.

## The decision

**1. Agenity knows kinds of service and the open forms that they speak, never a name.** The kinds are sign-in, code and tickets, models, hearing and speaking, a place for
agents and programs, agents of others, tools, documents and events. `internal/connectors/kinds.go` has one interface for each.

**2. A connector is a folder with one file,** `connector.yaml`: its name, its picture, what it gives (each switched by itself), in which form, what it asks for, and its own
sentences for faults. Those that come with Agenity lie in `connectors/` and look like everybody else's. [docs/PLUGINS.md](../PLUGINS.md) is the whole description.

**3. Connectors fill the registers.** What a connector gives becomes an entry for models, a voice, a place or a Git server. So everything behind the registers works as before, and a change
counts without a restart. The ids of entries and accounts stayed the same: whoever was connected before stays connected, and signs in nowhere again.

**4. A service with a form of its own has an adapter:** a program in the folder, in any language. It answers one call as CGI and ends with it. To the rest of Agenity it is
an address like any other (`http.RoundTripper`), so nobody behind it knows whether there is one. It can speak for a voice, a place, agents and events.

**5. An adapter is not trusted.**

| What could go wrong | What holds |
|---|---|
| It takes an account that is not for it | It gets one account, the one its file names for the service that is called, and only after a yes. `internal/connectors/account.go` is the only file that gives one |
| It sends it somewhere else | Its box reaches the hosts of its file and no other. One try of another host, and its answer does not count |
| A name in its file leads into the network here | For a connector that a person has added, only an address that somebody typed, or one in numbers, may be there. Any other is refused and named |
| It leaves something for the next call | Its home and its folder for temporary files are empty at the start of each call |
| It hangs or never ends its answer | 60 seconds and 32 MB, then its box is closed |
| It sends Agenity to an address of its choice | Agenity goes there only when the file names that host too |
| It is changed after the yes | The yes is for the sum over all its files. A folder that is not as it was accepted does nothing |

Each of these stands on the page of the connector, with its name.

**An account goes with its address.** It belongs to a connector and to the addresses for which its person gave it, with or without an adapter:

- Whoever needs an account names the address to which the very next call goes (`connectors.At`), or says that a program here gets it (`connectors.InHand`). The store (`internal/vault`)
  asks `account.go` at that moment, and gives it only for an address that it was given for. Models, voices, places, adapters, agents and "Try it" all ask there. Nobody reads an
  address first and shows an account there later, so it does not matter who changes a connector in between. `internal/vault/callers_test.go` has the list of all who ask.
- Two addresses are the same when scheme, host and port are. `http` never counts as `https`.
- When a new version or a new address sends it elsewhere, the whole account waits until its own person says yes to that. This yes is added to what they had said before. Whoever types an
  address says yes for their own accounts and for that address, and for nothing else.
- For a connector with an adapter that a person has added, the yes is also for the program: a sum over all its files without `connector.yaml`. Another program at the same hosts is another one.
- "Try it" uses only accounts of whoever presses it, or those of the installation.
- It ends with its connector. What was connected before this record goes on where it went: to the fixed addresses of Agenity and its installation, and into the hands of its program. It goes to no
  address that somebody types later.
- A connector that a person adds gets no variable and no file of the installation, its accounts have names of their own, and it cannot take the id or the name of another one.

**6. Before a yes you see what it is.** Agenity reads the folder and shows what it gives, which hosts it reaches and what it asks for. Nothing of it runs until the person presses "Try it".
Then each service is called once, with what was typed for it and is kept nowhere. A new version that reaches or asks for more says what is new. Both come from one list,
`internal/connectors/told.go`: each field of the file has its sentence there, or the file is refused.

**7. Nothing that uses it is cut off in silence.** Before a service is switched off, or a connector removed, the page names what uses it and who goes on for it: the next one of the same kind.

**8. An agent can write one and never add one.** `agenity.propose_connector` hands the folder in, and it waits on the page for a person.

**9. An installation brings its own by a file,** `kind: connected`, in `/etc/agenity/connectors` (`connectors` in the values of the chart). No line of the program says which those are.

**10. A test holds the rule.** `internal/connectors/names_test.go` fails when a line of the program names a provider. The places that did so before are counted in
`testdata/names-left.txt`, and that list only gets shorter. `scripts/without-providers.sh` takes the folders of those away that have a name nowhere else, builds, starts and tests what is left. [0088](0088-a-maker-of-models-brings-all-of-its-own.md) went on with it for the makers of models.

## Where an adapter runs

One of somebody else runs in a box of its own and nowhere else. Where no box can be started, it is refused with the reason. A box stays up to five minutes for the next call of the same
connector in the same version, because a voice is asked for every sentence. One that comes with Agenity is built with it: it runs as a process beside Agenity, with an
environment of its own. `agenity connector try` starts the adapter of whoever writes it on their own computer, without a box.

## What was not chosen

- **A plug-in in the process of Agenity** (Go plugins, WebAssembly). The first needs the same compiler and sees everything. The second needs a system interface of our own.
- **A server for each adapter.** It would have a port, a state and a life to watch. One process for each call has none of that, and costs a start of it each time.
- **A market with a list.** An address of a repository is enough to begin with.
- **A copy of the account for the connector, made at the yes.** It would be out of date at the next change, and each place that uses it would have to know that.

## Consequences

- Who signs in is still set when Agenity starts. A connector for the sign-in can be read and tried, and its page comes later. Who uses tools, documents and events is in [0086](0086-what-is-connected-is-used.md).
- A connector of agents is there for everybody in this Agenity, with its one account. An automation with a key of its own uses that one.
- Hosts are named in full, without wildcards. A provider that gives each program a host of its own cannot be reached that way.
- Repositories by address are public ones. A private one is uploaded as a folder.
- Podman on this computer is a place of Agenity itself and no connector.
- A computer that was rented at an address is stopped there only as long as the account may go there. When the installation takes that address out of its file, its person stops it at the provider.
