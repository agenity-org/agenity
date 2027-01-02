# 0086: What is connected is used

- Status: accepted, 2 January 2027. It goes on from [0077](0077-every-service-is-a-connector.md), where tools, documents and events could be connected and tried, and nothing used them
- Patterns: an anti-corruption layer (Agenity is the one client of a tool server; an agent knows two tools of Agenity and no address); progressive disclosure for the
  context of an agent (it searches, and reads only the schemas that fit); a capability that is given for exactly one version of a tool (a checksum); at most once for the call
  after a yes, with a durable mark before it goes out, and at least once for telling the agent; for what a service hears a transactional outbox, at least once with a stable
  ID, exponential backoff with jitter, order within one project, a bulkhead for each service, and a place for what did not arrive (dead letter); for folders
  ports and adapters (one more kind behind the port of 0050), polling with a duty cycle where a service has no feed of changes, and fail closed
- Builds on: the account that goes with its address (0077), the documents that lie elsewhere and their two keys ([0050](0050-documents-that-lie-elsewhere.md)), the questions in the Inbox ([0065](0065-the-inbox-holds-what-needs-a-person.md)), the steps with a key
  ([0059](0059-an-agent-asks-for-a-step-and-never-holds-its-key.md)), the book of rules ([0075](0075-a-person-sets-the-rules.md)) and the records

## Tools

**1. Two tools of Agenity, and no more.** `agenity.find_tools` takes words and gives back at most eight tools, each with its connector, its name, a line and its schema, and says that `agenity.use_tool` is the next call, also for a tool that needs a yes. A lead that asks a connected service as if it were a project (`agenity.ask`) hears that it is none, and no project is asked in its place.
`agenity.use_tool` takes the connector, the tool and the arguments. An agent whose project uses no tool server sees neither, and its briefing says nothing of them. The list
of a big tool server is tens of thousands of tokens that each turn of each agent would pay for.

**2. Agenity makes the call, with the account of the connector, which it takes anew each time.** No agent gets the key, and none needs a way into the network for it. An agent at
another place comes over the same road and the same question.

**3. Used nowhere until a person says where.** The sheet of the connector has one row "Used in": every project, or the chosen ones. Whoever may change this Agenity sets it. It
is a decision of its own, because an agent writes the arguments also of a tool that only reads: whoever lets a project use a service lets its agents tell that service something.

**4. Agents use each tool on their own, unless a person wants to be asked first.** The limit `tools-ask` says it, for all of Agenity or for one project, and it is "no" by default: nothing
that makes an agent wait for a person is on by itself. With "no" a call goes at once whatever the tool does, also one that deletes. The records say who used it, and a question about exactly that call that still lies in the Inbox ends.
With "yes" a tool that the server marks with `readOnlyHint` goes at once. Every other one, also one without a mark, lays a question into the
Inbox of an owner of the project: the tool, the arguments of this call in full, each with its value, and what the agent
says about it. There are three answers, and below them stands what the first one lets through from then on.

| Answer | What happens | The next call of this tool |
|---|---|---|
| Always here | Agenity makes this call | goes at once, in this project |
| Only this time | Agenity makes this call | asks again |
| No | nothing | asks again; exactly this call not for a day |

The turn of the agent ends with the question. Agenity makes the call after the yes, exactly the one that the person has read, and the agent hears what came of it. With the question Agenity notes for whom the agent worked in that turn; they get the last words of the turn in which it hears the result, as the answer to their own message.

**5. A yes is for a tool as it was then.** A checksum over the address, the name, the schema and the marks stands with it. When one of them changes, the yes does not count any more
and the next call asks. What may go without a question stands on the sheet, each with "Ask again". It ends too when the project does not use the connector any more, and when the
connector goes.

**6. At most once.** Before the call goes out the item in the Inbox says so, in the store. When the store does not take that, nothing goes out and nobody is told anything: the yes
holds, and the call goes as soon as the store takes it. An Agenity that ends in the middle does not make it a second time: the agent and the person read that nobody knows whether it
was done. A call that may have arrived and has no answer is told in the same way.

**7. What comes back are words of others.** They stand below a line that says so, each line of them with a sign in front, and they are cut at a limit. That holds for an answer, for
an error, and for the name of a file. One place, where the answer of a service is read, covers the account in all of it, in each form in which a program writes one: behind it
nothing has to be covered any more. Pictures and files go to the Library of the project and the agent reads where they are. A call ends after a limit of time. All three numbers
stand under Rules, Limits. The name of a tool stands in sentences of Agenity itself, so it can only be a name: letters, digits and `_ - . /`, at most 128 of them.
A tool with another one is left out, and the sheet of the connector says how many those are and why.

**8. The records say who used which tool, when, and whether it worked,** and not with which arguments: the question in the Inbox has those, for the people who may read it.

### What it does not do

- A server that marks a tool as only reading, though it changes something, is believed. Nobody outside can see it. The choice of the projects is what stands before that.
- Between the list of its tools and the call a server can change what a tool does. What it says of itself is looked at right before each call.
- A new description alone ends no yes: it is rewritten too often, and the agent reads it as words from outside.
- Where nobody signs in there is nobody who could say yes, so only tools that read can be used.
- An agent that runs already sees the two tools when it starts the next time.
- Agenity itself, and an agent in no project, use none.

## Events

**1. What is told is what stands in the log of the project.** A service hears the kinds of the ledger that its file names in `of`, by the same names, and every one when it names
none. What is only counted or measured is none of them. Each is one signed call: what happened, in which project, at which ticket, when, one sentence, and a link to the page.
Never the title or the text of a ticket, a conversation, a reason that somebody wrote, or a document: whoever wants to read more opens the link, and there the rights count.

**2. Written down with the event itself.** In the transaction that writes an event into the log stands for each service that hears of it that it has to be told. Either both are there
or none. An Agenity that ends in the middle goes on where it was.

**3. At least once.** A call that may have arrived and has no answer is made again, with the ID that the event has in the log. The service knows a repeat by it.

**4. In order, within one project.** The next event of a project goes out when the service has taken the one before. Projects do not wait for each other, and neither do services:
one that hangs holds up nobody else.

**5. Again, until a limit.** After 30 seconds, then twice as long each time, at most an hour, and by chance up to half of it less. What was not taken after a day is laid aside, and so is at
once what the service says it cannot read (400, 409, 413, 415, 422), so that it does not hold up the ones behind it. The day is a limit under Rules. The sheet says when the
last one arrived, what waits, what did not arrive and why. "Send again" lets all of that go once more. It is kept for 30 days.

**6. The same "Used in".** It is looked at right before each call, not when the event is written: whoever takes a project away has taken away what still waits too. What
happened while a service was switched off it hears when it is back. Only what is older than the limit by then is over, each event for itself, and what was laid aside stays.

**7. Only with an account.** The account signs the body (HMAC-SHA256) and is not sent. Without one nothing goes out: the service could not know who calls.

### What it does not do

- It tells nothing of what was before the service was connected, and nothing that was older than the limit when Agenity heard of it: a project that comes here brings its past along.
- After "Send again" an old event can come behind newer ones. Each has its time.
- A service that has taken a call and lost it does not get it again by itself.

## Documents

**1. One more kind of source, and nothing beside it.** A service that gives documents over WebDAV (RFC 4918) is a source like the one of 0050: the same page, the same
round, the same store, the same question before much is deleted, and the same two keys for each document. The adapter is `internal/sources/folders/`. What a server calls
things ends there.

**2. Each person connects with an account of their own.** The one that they gave at the connector counts, and never that of somebody else or of the whole installation: with
it a person would find what only the other one may open. A service that asks for no account is open to everybody who may use the connector. The connection has no key in it,
and the account is taken anew for each round.

**3. The path says which file it is, and the ID does not say the path.** A server tells no other name that holds. So the same path can be another document for two accounts, and
what one person has connected is never one document with what another one has: each connection is a library of its own. Two people who connect the same folder have it read
twice. The ID of a document stands wherever somebody names it, also where others read along. So it is 16 signs, a checksum over the connection and the path, and stays as long as both
do. Where the file lies stands in the table of the connection, and whoever asks the service takes it from there.

**4. What changed is found by going through the folders,** because there is no feed. Five questions go out at once, a folder inside another chosen one is gone through once, and
names that begin with a dot are left out. The mark of a file is its ETag, or its time and its size where there is none; only a file with a new mark is fetched. Going through takes at
most a twentieth of the time: whoever took a minute rests for twenty, at least four minutes and at most a day. "Look now" and another choice of folders go at once.
0050 decided against walking for its own source, which has a feed that is complete. Here there is none, so point 5 has to hold.

**5. Only a round that is complete says what is gone.** An answer that is broken, late, a redirect or an error ends it, and nothing counts as gone. A chosen folder that is
not there any more, or that the account may not open any more, is never deleted by itself: it is found by nobody at once, and the page asks.

**6. A file that moved is one that went and one that came.** When the same name with the same size and the same mark turns up at another place in the same round, nobody is
asked about it. It is read anew there, and what somebody had linked to the old place is not taken along.

**7. Before a document is shown the service is asked with the account of whoever looks,** one short question for each (`HEAD`), several at once. No answer in two seconds is a no.

**8. A refused account is not tried again and again.** Some servers lock it after a few times. When a folder answers 401, the one above it is asked: when that opens, only this folder
is closed. Otherwise the connection says that it does not open with this account, and the account is shown to that server again after half an hour, or at once when the person gives
another one.

**9. It ends with its service.** Whoever switches the service off reads before that the folders in the Library are found by nobody until it is on again. Whoever takes the
connector away reads that what was read goes out of the Library, for everybody who has connected it, without who they are. The same holds for a new version that does not have
these folders any more: it says so before the yes, and with the yes the connections to them end, and only those. A service keeps its name when others come or go beside it.

**10. Too much ends early, and stays so.** What is found is counted before it is kept, by all five questions together, so they stop at the limit wherever it is passed. Of an
answer there is never more here than one entry, and an entry has a limit of length (64 KiB) and of depth (32 elements). A choice with too much in it is not gone through again by
itself, also not after a start: the page says that there is more in it than Agenity reads, until its person chooses something else there, takes a folder away or presses "Look now".

### What it does not do

- It writes nothing there.
- A change is seen after minutes, in a big folder after hours, and "Look now" does not wait.
- There is no link that opens the document at the service: an address for a browser is not part of WebDAV.
- It does not say before the choice how much lies in a folder. Nobody could without going through it.
- A path of more than 2,000 bytes is left out. What one person has chosen at one service can hold 200,000 files in 20,000 folders, with 64 MiB of paths: with more, nothing
  of it is read and the page says so.
- Whoever knows the connection and guesses a path can see whether an ID belongs to it. They still cannot open it.
- A server that keeps the ETag, the time and the size of a file whose text has changed is believed.
- Two people with the same rights hear of the same document each from their own copy, and an agent that works for both finds neither: what it may say has to be open to all
  of them as one document.
