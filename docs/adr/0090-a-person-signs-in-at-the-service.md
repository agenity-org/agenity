# 0090: A person signs in at the service

- Status: accepted, 2 January 2027. It adds to [0077](0077-every-service-is-a-connector.md) a third way to an account, beside a key and a code
- Patterns: OAuth 2.1 with a public client, authorization code with PKCE (S256) and a resource indicator (RFC 8707); discovery in two steps (RFC 9728, then
  RFC 8414 or OpenID Connect) with the service as the untrusted side; an anti-corruption layer (`internal/connectors/there` knows the protocol and nothing of Agenity);
  single flight for a renewal, and the new key is written down before the old one is given up; a decorator around the one transport, so no kind of service knows of it;
  least privilege for what acts for everybody, and a saga of two steps (the code becomes a key there, the key is kept here) whose first step is undone when the second may not be
- Builds on: where an account goes ([0077](0077-every-service-is-a-connector.md), `internal/connectors/account.go`), what agents do with tools
  ([0086](0086-what-is-connected-is-used.md)), and the way back of a sign-in ([0084](0084-single-sign-on-is-a-connector.md))

## The problem

Most public tool servers take no key. They answer 401 and want that a person signs in with a browser. Agenity said "does not take the account", and there was nothing to
type that would have helped.

## The decision

**1. The service says it, not the file.** Whenever Agenity calls a service itself and it answers 401, the answer is read for where one signs in. That holds for
tools, documents and agents of others, since it is read where all calls go through. "Try it" then says "It wants you to sign in", the host where that is, and what the service calls the things it will be allowed. A
file may say it beforehand with `with: sign-in-there`, and one for voices or places has to, so that it does not seem to work without. Any other file without an account gets one of
that kind by itself.

**2. Everything is read before the click, and nothing is sent.** Before it Agenity only reads two public documents: that of the service, and that of whoever signs people in for
it. After it come the registration, the code and the keys. The page sends back what it has shown (`Door.Stands`). When an address is another one by then, nothing is sent and the
person looks once more. So no code, key or secret goes to a host that was not on the page. The page says beside "Try it" that Agenity itself reads
there before the yes, and in the log of the way out (0091) these calls stand under the name of the connector with `.before-a-yes` behind it.

**3. An address that a service names is a stranger's.** It has to be https. It leads to nothing in the network of this installation, unless the service itself is there and a person
has typed that. Where a name leads is written by whoever owns it, so a service whose name leads outside and here counts as one outside, and names nothing here but itself.
It follows no redirect, and an answer has 256 KB and ten seconds. The document of a service comes from the service itself, and the issuer in
the second document is the one that was asked for. Without PKCE with S256 there is no sign-in. Whoever signs people in does that at home: the page where a person says yes
lies in the same domain as the issuer, as somebody has registered it (the list of public suffixes says where that begins). When it does not, the sentence names both hosts.

**4. As whom Agenity comes, in this order:** the client that somebody has typed; the one with which another sign-in there still holds; the address of a document that this
Agenity publishes, where the service takes one and can read it here; a registration that the service makes on the spot (RFC 7591). Where there is none of these, the page asks for the
client ID, and for a secret where there is one, and shows the address to come back to. A registration that names another address to come back to is refused. Agenity
registers as "Agenity for" and the host of the connected service, so whoever is asked for a yes there reads where the key will go.

**5. The account is a word, and the keys lie behind it.** The value of the account is a random word that stands for the sign-in and opens nothing. What opens the service and what
renews it lie together in a second entry of the vault, of a kind of its own (`sign-in-there`) that no list, no page and no agent gets. Only the transport to the service puts the key in the
place of the word, and only for the address for which the person signed in. So whatever reads accounts today can go on as it is, and none of it can lose a key. With
several people here it is one more thing that no agent beside Agenity may read, as the sign-ins where documents lie ([0050](0050-documents-that-lie-elsewhere.md)).

**6. It is renewed while it is used.** A minute before its end, or when the service says 401, the next call renews it, once for all who wait. The new keys are in the vault before the
call goes on. When the service refuses to renew it, the account says "Sign in again" and nobody asks there any more until its person has. When it is only silent, nothing ends.

**7. More is asked of the person, never taken.** A service that answers 403 and names what it wants besides gets nothing by itself. The account says what that is, the agent reads it, and
"Sign in again" asks for both.

**8. Whose account it is.** What a connector does for everybody goes with one account, the newest that is good for it: tools, agents of others, voices and places. So agents work in the
name of one person, in every project where it is used and whoever gives them work. Only who may change this Agenity signs in there, the same right that choosing the projects
needs. Everybody else reads that, and has no button. The page says at which account it is, and whose. Folders with documents are the other kind: each person reads them with an
account of their own, so everybody signs in for themselves. An account that serves both is one for everybody.

**9. It is used as long as its person is here.** Who has begun a sign-in is asked for before the code becomes a key, before that is kept, and when it is: are they still here, are
they who comes back, and is the connector still the one they read of? A key that may not be kept is ended at the service. Who is taken out is signed out there, where their
phones end too. While somebody is blocked their sign-in rests, and works again after that. Meanwhile the next newest counts. A key that somebody has typed
goes on in both cases, as before: it may have to end a computer that was rented with it.

**10. "It may talk with" has the hosts of a sign-in from the click on**, and as long as it or an account of it is there.

**11. It ends where it began.** Whoever takes the account away ends it at the service too, where that offers it (RFC 7009), once and without waiting for it.

## What it does not do

- Makers of models, Git servers, the sign-in of people and services that hear events are not signed in to this way. Their accounts go other ways than these calls.
- An adapter gets no such account: it has its account at its start, and this one changes.
- A service whose address has moved is signed in to again. Nobody can say yes for it, as with a key: what the service gave is for the address before.
- Signing in again keeps the account, and does not end the sign-in before it at the service.
- One account for several hosts is not signed in to: what a service gives is for that service. The file gives each one an account of its own.
- A registration stays at the service when its last account has gone. Few offer to end one.

## What can still happen

Somebody who runs a service that a person connects can send the browser on from his own page to the page of another service, with the question that Agenity asked and a program
that he has registered there to come back to this Agenity. When the person has an account there and says yes, the code comes back to Agenity, and Agenity sends it to the
address that the first service has named: his. Then he has a key to their account at the other service. The same holds for a service that truthfully names where another one signs
people in, when that one does not look at which service the key is for (`resource`, RFC 8707).

There is no full defence against the first as long as a service may leave out who answers (`iss`, RFC 9207): Agenity cannot see then that the answer comes from somewhere else. This helps:

- The page names the host where one signs in and the hosts that take part, before the click. The browser has to end at that one.
- Where whoever signs people in says that they send `iss`, an answer without it or with another one is refused, and so is another one wherever it comes.
- The page where one signs in lies in the same domain as its issuer (decision 3). So nobody names the page of a third one directly.
- Agenity registers under a name with the host of the connected service (decision 4). When he passes that on, the page of the other service says for whom the key is.
- Only who may change this Agenity connects a service with tools, and they read its address first.

A name that nobody has registered under a public suffix counts by its last two parts, as the list of public suffixes has it for what it does not know. In a network with names of
its own (`one.svc.cluster.local`) all of them are one home.

## What was not chosen

- The client of the sign-in of people (`internal/auth/client.go`). It wants to know who somebody is and insists on a signed ID. Here nobody asks that, and an access is all there is.
- Renewing on a clock. What nobody uses would be kept alive for ever.
- A token address only at the host where one signs in. Some services have it at a host beside that. So the page shows each host instead, and the click holds for those.

## Where it lies

`internal/connectors/there/` (the protocol, and `standin/`, a strict service with its sign-in for the tests), `internal/connectors/there.go` (who asks, and the calls with such an
account), `internal/signedin/` (what is kept, renewed and ended), `internal/runtimehttp/there.go` (the routes), `web/src/components/connectors/SignInThere.svelte`.
