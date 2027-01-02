# 0050: Documents that lie elsewhere are found here, and only by those who may open them there

- Status: accepted, 31 December 2026. OneDrive and SharePoint first. Since [0097](0097-a-place-of-documents-is-a-connector.md) their code is a connector, and they are connected under Connectors
- Patterns: anti-corruption layer (what a source calls things ends in its adapter); ports and adapters, one socket for every source; change feed with a mark and a complete round as its net; two keys for each document; reference monitor (one door through which every answer passes); at-least-once with idempotent writes; fail closed
- Builds on: [0036](0036-what-a-project-knows.md) (the memory and its sets of readers), [0044](0044-documents-and-their-clauses.md) (clauses), [0029](0029-people-sign-in-as-themselves.md) (persons), [0042](0042-what-agenity-knows-about-you.md) (when others take part)

## The problem

The Library of a project reads what lies in its repository. Contracts, price lists and minutes lie in OneDrive and SharePoint. Copying them
into a repository makes a second truth that is old the next day, and gives everybody who reads the project what two people may read.

So Agenity has to read them where they lie, follow what changes there, and never show one to somebody who may not open it there.

## The decision

**1. One socket for all sources.** `internal/sources` asks a source four things and knows nothing of who answers:

| Question | Answer |
|---|---|
| What can you do? (`Abilities`) | whether it needs a registration, whether it says each change, whether one can look for a site |
| What has changed since this mark? (`Changes`) | a page of items, then the next page or a new mark; or "that mark is too old, begin again here" |
| Give me this file (`Open`) | its bytes, up to a size |
| May this person open these, now? (`MayRead`) | yes for each that they may, up to twenty at once |

Beside it stand two for choosing (`Drives`, `Folders`) and those for signing in. Two more questions of the design, *who may read this* and
*write this back*, have no caller yet; each becomes an interface of its own when it has one. All words of Microsoft (drive item, facet,
delta link, AADSTS numbers) end in `connectors/microsoft`. That the socket is not made for Microsoft alone a test shows with a folder on a computer.

**2. A person connects their account, and chooses folders.** The connection is theirs: made by their sign-in in their own browser, and nobody
else sees that it is there. It is the connection of a human and not of a place: when the installation names somebody else as the first person, it stays with whoever made it (0029, 4). Then they choose for a project the folders of their OneDrive, or a library of a SharePoint site or folders in
it. Nothing is chosen beforehand, and of OneDrive the whole cannot be chosen. The page of each project names the folders that the same account has in others, also when such a project
is not there any more, and each can be taken away there.

- *In the browser*: authorization code with PKCE. The verifier stays here, the state counts once, a cookie binds it to the browser that began,
  and Microsoft sends it back to `/api/v1/sources/callback`. That works at the address that the registration names, and on a computer of
  one's own at `http://localhost`. A second page that comes back with nothing leaves a sign-in that runs as it is.
- *With a code*: when the browser cannot come back, the page shows a code and Microsoft's address. Agenity asks at the pace that Microsoft names.
- `internal/deviceflow` is not used: it speaks JSON to a service of our own, knows one kind of answer and gives back an access token only. Here
  the answers are forms, the errors have other names, and the renewal token is what counts.

**3. The smallest right there is.** Reading only, asked for in the name of the person, so Agenity never can more than they can.

| Chosen | Rights asked for | Who has to allow it |
|---|---|---|
| OneDrive | `Files.Read` | the person |
| SharePoint, only sites that were opened for Agenity | `Files.Read Sites.Selected` | an administrator once, and for each site somebody who owns it |
| SharePoint, every site that the person may open | `Files.Read Sites.Read.All` | an administrator once |

Beside them `openid profile` (the name of the account) and `offline_access`. Whoever types in the registration chooses between the two for
SharePoint; the narrow one stands first. No client secret: this is a public client, and one in a program that everybody can download is none.

**4. The registration.** Microsoft gives rights to a registered program. Whoever runs an Agenity can type in the registration of their own
house (its ID and the tenant), and a release can carry one (`AGENITY_MICROSOFT_CLIENT`, `AGENITY_MICROSOFT_TENANT`, or the same two at build time). The one
that was typed in counts. A connection keeps the registration with which it was made, so a new one breaks none.

**5. The renewal token is in the vault, and nowhere else.** `internal/vault` keeps it under a kind of its own that has no variable, so no
agent gets it into its environment, and no list or call of the page has it. It is in no log, address, event or database row. An access token lives in memory only.
Microsoft gives a new renewal token at each use, and it is stored before the new access token is used. It takes the place of the one before and never makes an entry: what
comes back after a connection has ended is thrown away. *What this does not protect:* the key of the
vault lies in the same folder (0042 says it for the rest too). Whoever copies the whole folder of Agenity has both.

**Agents beside the daemon.** An agent without a container of its own runs as the user of the daemon, and reads that folder. So there a connection is for one person alone, who reads this before they sign in.
As soon as somebody else uses the same Agenity no connection can be made, and one that is there *rests* (`resting`): Microsoft is asked nothing, nothing of it is found, and the page says why, and that the sign-in still
lies here until the person disconnects. When every agent has a container of its own, it goes on by itself. It is one question for all that must not lie beside such an agent
(`AgentsAreContained` in `internal/runtime/no_agent_reads.go`), and it is asked at each use and not only when somebody connects.

**6. Rounds: a mark, and a complete round as the net.** Every five minutes Agenity asks for each library what has changed since its mark. Once
a day, for a folder that was chosen anew, and when Microsoft says that the mark is too old (410), it goes through all of it. Files are read only when
their fingerprint is another one.

- **Nothing is deleted because nothing was seen.** A document goes only when the feed says that it was deleted, when it says that it lies in another
  folder now, or when a complete round came to its end without it. A round that broke off changes nothing.
- *A folder that comes in brings children that the feed does not name.* Microsoft says so for a folder that was moved. Agenity sees it by the number of children, and goes through all.
- *A parent that is missing* is no proof that its children are gone. Then too it goes through all.
- **A file that does not open stops nothing.** It is noted, passed over, and tried again in the next round. When five in a row do not open, it is the source, and the round waits for the next one. The address from which a file is fetched
  says nothing about the sign-in, whatever it answers.
- **A file has an end** in what it becomes, in memory and in time ([0044](0044-documents-and-their-clauses.md), 9). One that goes over it is named as too large, also after a restart, and the next one is read.
- **When more than 5 % of a folder vanish in one round, and at least five documents, it stops and asks the person.** They read how many, and say "They are gone" or "Look again".
  A folder that is not there any more is the same question. Fewer than five it takes as they are, else each deleted page of a small folder would be a question.
- The new mark is stored in one step with what the feed said. What has to be read stands in the same table, so a restart goes on where it was. Reading a document twice does no harm.
- Microsoft names no notice that would reach an Agenity behind a wall, so there are none. Its guide asks for a complete feed at most once a day, and that is the pace of the complete round.
- *The feed is of the whole library.* Microsoft documents it for the root only. The names of files outside the chosen folders pass through the memory of the program and are not kept. The page says so where one chooses.

**7. Two keys for each document.**

- *The first stands in front of the ranking.* A document belongs to the set of persons whose own connection has it. The search looks only into the sets in
  which whoever asks is. Two who have connected the same folder share one reading, and each has their own right.
- *The second is asked at the source.* Before one word, title or number of a document goes to a person or to a model, Agenity asks Microsoft with the sign-in
  of this person whether they may open it now. Yes is yes; no, not found, no answer within two seconds, an account that is signed out: all are no.
- *One door.* The second key is no check at the end of each function. The memory reads its database through a gate that lets out nothing
  of such a document before the source has said yes: hits, near misses, titles, what amends what, what is alike, what a link points to. A document that
  the source refused is taken out and the search is made again without it, also in the statistics of the words, so "nobody knows this word" is
  said as if the document were not there.
- *A limit counts what may be seen.* Whatever looks at so many passages, names or ways and at no more counts them behind the gate. So hidden documents change no answer, however many there are.
- Twenty at once, three times for the best of a ranking, eight times in all for one question. Whoever may open none of the best sixty gets no answer from them. It is never said that something was left out. One number stays: how many passages the folders of this person have weighs in the order of the hits. It names no document. When
  the source did not answer, the page says that it did not, and nothing else.

**8. Agents.** An agent asks for the person for whom it works, and for everybody who takes part in the project with it: they read what it writes. It finds only
what all of them may open. An agent without a person finds none, and neither does the agent of an automation ([ADR 0060](0060-automations-come-do-one-thing-and-are-gone.md), 9): what it says can go into a ticket.
What an agent says from then on is read by those alone who may open what it has read ([0029](0029-people-sign-in-as-themselves.md), 6d): whoever takes part, and of the others in the project those with a connection of
their own for whom Microsoft says yes to these documents at that moment. This mark comes after the rights ([ADR 0062](0062-a-project-belongs-to-people.md)) and only takes away: whoever is not in the project
reads nothing there, also with such a connection. With each such text the agent is told
who reads it, and that it writes its words into no file, ticket or plan, for those everybody reads. No agent sees a token, a
connection or a list of them. Who takes part is decided as for what Agenity knows about a person
([ADR 0029](0029-people-sign-in-as-themselves.md)): they are in the project, also when they only look, because they read there what an agent
has said; or an agent there works for them, or they have written to one that has read it. So an agent finds less when somebody comes into the project, and whoever comes
reads who may read it in the place of what was said before. Whoever wants to keep such folders for themselves and their agents connects them in a project of their own.

**9. Whoever takes a connection away gets a receipt.** What runs for it ends at once, also in the middle of a file. The token is destroyed first, then what was read, then the connection. The page says how many documents went,
and that the permission stands at Microsoft until the person removes it there, with the address. When somebody is taken out of this Agenity, their connections end in the same way.

*What "deleted" means.* In Agenity's own database what is deleted is overwritten with zeros (`secure_delete`), and after a folder or a connection was taken away its log beside the file is emptied. A PostgreSQL overwrites
at its own cleaning. Neo4j and pgvector hold no sentence of a document ([0061](0061-neo4j-and-pgvector-beside-the-own-database.md)) and delete with the own database; a daily copy of Neo4j has the names in it for a week, and a store
that is not connected any more keeps what it had. Copies that somebody makes of the folder of Agenity are theirs to delete. What it costs, with 1,500 documents of 38 KB in a database of 194 MB,
is less than what one run differs from the next: 110 s with it and 129 s without to read them, 341 s and 326 s to read half of them anew, and the file is as large. While much is taken away
the log grows more (52 MB instead of 7 for 400 documents), until it is emptied at the end. An Agenity that exists has it from its next start, for what is deleted from then on; nothing is written anew for it.

## Threats (STRIDE)

| | Threat | What stands against it |
|---|---|---|
| S | Somebody slips their code or their account to another person's browser | State once, cookie, PKCE; a sign-in "again" has to come back with the same account |
| S | Somebody is talked into entering a code that another one has asked for: known of every sign-in with a code | The code is the second way, for where the browser cannot come back; beside it stands that one enters only a code of one's own. What it gives is a right to read, for the one who asked, until the person takes it back at Microsoft. A house can forbid this kind of sign-in at Microsoft altogether |
| T | A next page or a file points to another host | The token goes to the host of Graph only; the file is fetched from the address that Microsoft gives, without the token |
| R | Who connected what | A line in the log of the program: what and the ID of the person, never a name of a file or an account. No event, because those everybody reads |
| I | A title or a number gives a document away | The gate of point 7; the answer 404 for one that is closed is the same as for one that is not there |
| I | An agent tells what it has read | Its mark (point 8; 0029, 6d), before it gets the first passage. Files, commits, tickets and plans are read by everybody, and the page says so before a folder is chosen |
| D | 50,000 files, a file of 2 GB, throttling | Pages, four files at once, nothing above 32 MB is fetched, `Retry-After` stops everything of this connection; each file is taken apart in a process of its own that has an end (0044, 9) |
| E | An agent wants the token or another project | It has no tool that names either; the project comes from its credential. Without containers of their own for the agents a connection is for one person alone (point 5) |

## Trouble has a state and a sentence

`signed_out`, `admin` (an administrator has to allow it), `refused`, `busy` (with the time from which it goes on), `silent`, `gone`, `many` (the question of point 6), `registration`, `resting` (point 5), `too_large`. What was read stays until the state is
over, and nobody finds it meanwhile when the second key cannot be asked.

## What was decided against

- **A copy of the files.** Agenity keeps the text of the clauses, as for the repository, and never the file.
- **One sign-in for all (application rights).** It reads the whole house, so one mistake here shows everything to everybody.
- **Reading the list of rights of each file.** It needs `Sites.FullControl.All`, costs five times as much, and is a copy that is old at once. The live question is right by construction.
- **Following a folder by its own feed.** Examples of Microsoft's kits have it, the text does not. We build on what is written.
- **Walking through folders to list them.** Microsoft says that a list is not complete while others write, and that the feed is. A service without a feed is gone through all the same: [0086](0086-what-is-connected-is-used.md), Documents.
- **Hiding a hit after it was found.** Whoever filters at the end tells by a count, a title or "nothing near it" what is there.
- **Microsoft's Go kit.** Eleven requests, against a dependency of many megabytes that is generated.

## What was read at Microsoft, on 31 December 2026

All under `learn.microsoft.com/en-us`: `graph/api/driveitem-delta` and `graph/api/driveitem-get-content` (feed, 410, deleted, download over an address that needs no token);
`onedrive/developer/rest-api/concepts/scan-guidance` (feed first, once a day, stop at 429); `sharepoint/dev/general-development/how-to-avoid-getting-throttled-or-blocked-in-sharepoint-online`
(what a request costs, `Retry-After`, the name of the program); `graph/json-batching` (twenty, each with its own answer); `entra/identity-platform/v2-oauth2-auth-code-flow`, `v2-oauth2-device-code` and `refresh-tokens`;
`graph/permissions-selected-overview` (`Sites.Selected`); `entra/identity/enterprise-apps/myapps-overview` (a person takes the permission back under My Apps; what an administrator has allowed they cannot). Not read but inferred, and to be seen with a real account: that a person can allow `Files.Read` alone and not `Sites.Read.All`, and that an https address can be entered for a public client.

## What is not built yet

Google Drive and a file share, notices from Microsoft, writing back, national clouds (the two addresses can be set, nobody has tried it), pictures and slides (0044).
