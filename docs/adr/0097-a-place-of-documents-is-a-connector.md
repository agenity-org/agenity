# 0097: A place of documents is a connector

- Status: accepted, 2 January 2027. It changes where the service of [0050](0050-documents-that-lie-elsewhere.md) lies and where it is connected; who finds what stays as it was
- Patterns: ports and adapters with dependency inversion (the keeper of the connections knows a port, and each service fills a register itself); an anti-corruption layer for each service; a contract
  test with a made-up place in memory; one reason for one page; fail closed (a place that is switched off or unknown answers every question with no); no change of stored data, so a start with a state from
  before is the same start
- Builds on: every service is a connector ([0077](0077-every-service-is-a-connector.md)), what is connected is used ([0086](0086-what-is-connected-is-used.md)), a Git service is a connector
  ([0087](0087-a-git-service-is-a-connector.md)), one line for each job ([0095](0095-one-line-for-each-job.md))

## The problem

A connector could bring folders over WebDAV, and one service stood beside all that: its sign-in, its calls and its name were in the program, in its settings and on a page of the Library. It was no connector,
so nobody found it under Connectors, nobody could switch it off, and a second service with a sign-in for each person would have meant a second set of all of it.

## The decision

**1. There is one port** (`internal/sources/port`). A `Source` is what the rounds and a search need: what changed since a mark, a file, whether this person may open these now, and the libraries and folders to choose
from. A `Kind` is a service at which each person signs in: its page, its code, its renewal, what its errors mean, and what has to be registered there. WebDAV speaks the first one (`internal/sources/folders`), and a
service with a sign-in of its own speaks both. The keeper (`internal/sources`) has no name of a service, and neither have the routes and the pages.

**2. The code of a service lies in its folder** (`connectors/<id>/service.go`), registers itself with its `connector.yaml`, and `go generate ./connectors` writes the list. Take the folder away, and Agenity builds,
starts and passes its tests (`scripts/without-providers.sh`), and the Library says: "No place of documents is connected: connect one under Connectors, then choose its folders in the Library."

**3. One account with two things that it gives.** Microsoft 365 is one connector, because one account and one registration open both of its places. It gives the folders of the person, and those with the sites. These
ask for different rights there, so each connection is of exactly one of them (`sites: true` in the file), and each can be switched off alone.

**4. It is connected under Connectors, and its folders are chosen in the Library.** The connector has the sign-in, the registration, the account with its state, and the way to take it away. The Library has the folders, what was
read and what is left. Each links to the other, and neither shows the controls of the other. Who may not change this Agenity signs in for themselves there too.

**5. What was connected goes on without a step.** The id of the connector is the word under which connections, registrations, keys and documents were kept before, so nothing is moved and nothing is read again. A test starts from
rows that the version before wrote (`connectors/microsoft/testdata/before.sql`).

**6. Switched off is off at once.** Every question to a place asks first whether it is on: before a service with a sign-in for each person stands one gate, and before folders each question asks for the way again, also in the middle
of a walk through them. So nothing new is asked there and nothing is found here, a search says that this place was left out, and a sign-in that was begun before ends without an account. A call of an adapter that is under way is
stopped, because it holds the account of a person. A question that is under way at a service that speaks WebDAV itself runs to its end, and no other follows it. The state is "switched off" and not "does not answer". What was read stays, so switched on again it is there without a round. A person can always take their connection away, also when the service came with an older version and is not there any more.

**7. A place of somebody else needs no line here.** Where it speaks WebDAV, its address is enough. Where it has a form of its own, an adapter answers the three calls that Agenity makes: `PROPFIND` with `Depth: 1`, `GET` and
`HEAD`. That was there and is enough, so there is no second form. `agenity connector new --kind documents` writes one that works, and a test connects, reads and searches a made-up place with exactly that example.
The example follows no redirect and says `401` instead: many services send whoever may not open a file to a page for signing in, and that page answers `200`. With `401` Agenity asks for the folder above, and knows then whether one file is closed or the account
is not taken any more. What an adapter does wrong for a person stands at its connector without the words of the adapter itself: everybody reads it there, and they can name a file.

## Why the sign-in does not go the way of 0090

There the service itself says with a `401` where a person signs in, Agenity registers itself or is known by the address of a document, and the account is for one address. Here a person registers the program by hand
and types its ID; the directory of the company and the rights are chosen; an installation that no browser comes back to needs a code instead; and the renewal token belongs to the connection of one person and never to everybody.
So a `Kind` has a sign-in of its own. What is the same is shared: PKCE with `S256`, one use of each state, the browser cookie, and the vault. A service that can do what 0090 wants needs no `Kind`: it takes that way with WebDAV.

## Who may see what

Nothing of this got wider. A connection belongs to the person who signed in, and every route asks for that first (`theirs`). A document goes out only when a reader of it is known here and the source says yes for their account at
that moment; no answer within two seconds is a no. The list of accounts of a connector has the sign-ins of whoever looks and says nothing of others, also not to who may change this Agenity. Services with folders and those with a sign-in for
each person are apart: an account of one is never given to the other (`ByPerson`).

## What this does not do

- No real account was used. The stand-in of the service (`connectors/microsoft/standin`) speaks what its documentation says.
- A new service with a sign-in of its own is code in this repository and comes with a version. Without that a service takes WebDAV or an adapter, and an account that is typed or the sign-in of 0090.
- An adapter starts in a container. When that takes longer than two seconds, the first search after a while leaves its documents out and says so; the next one has them.
- The hosts from which this service sends its files stand in its code and not in `reaches`, because its answer names them and the list is wider than what Agenity asks ([0091](0091-what-a-person-connects-has-a-way-out.md)).

## Where it lies

| What | Where |
|---|---|
| The port and the register | `internal/sources/port/` |
| The connections, the rounds, the gate | `internal/sources/` (`keeper.go`, `round.go`, `rights.go`, `gate.go`) |
| The service | `connectors/microsoft/` |
| The place in memory for tests | `internal/sources/sourcestest/` |
| The example of an adapter | `internal/connectors/template-documents/` |
| The pages | `web/src/components/connectors/SignInDocuments.svelte`, `web/src/components/library/Elsewhere.svelte` |
| The proof | `TestWhatWasConnectedBeforeGoesOn`, `TestAPlaceThatIsSwitchedOff`, `TestAPlaceThatIsNotThereAnyMore`, `TestAPlaceOfDocumentsThatNobodyKnew`, `TestAWalkEndsWhenItsPlaceDoes`, `TestAWayToThePageForSigningInIsANo`, `TestTheConnectorOfAPlaceShowsEachTheirOwn`, `web/tests/documents.spec.ts`, `elsewhere.spec.ts` |
