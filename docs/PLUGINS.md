# Connect a service of your own

**A service that speaks MCP or WebDAV, or that takes signed calls, needs no file:** under "Connectors" choose "Add a connector", "Your own", "Service", and type its name and its address. The rest of this page is for everything else, and for a connector that others shall use too.

A connector is a folder with one file, `connector.yaml`. Agenity knows kinds of service and the open forms they speak. It does not know the name of any provider: those that come with it are folders like yours, see [`connectors/`](../connectors).

```
agenity connector new dale     # writes an example that works
agenity connector try dale     # reads it, calls each of its services once, says what works
```

`try` ends with an error when something does not work, so the pipeline of your repository can run it. What the connector asks for comes from variables: the field `key` of the account `dale` is `DALE_KEY`. An adapter runs on your computer there, not in a container.

## The file

```yaml
version: agenity.org/v1
kind: connector
id: dale                         # small letters, digits, hyphens; for good
name: Dale
about: Listens and speaks, in our own house.
page: https://dale.example.com
picture: sign.svg                # an SVG or PNG beside this file
release: 1.0.0
gives:                           # each is switched on and off by itself
  - kind: voice
    address: https://api.dale.example.com/v1
    listens: {model: ear-1}
    speaks: {model: mouth-1, voices: [anna, ben]}
    hears: What you say goes to Dale.
asks:                            # leave it out when everybody may use the service
  - id: dale
    name: Dale account
    get_key: https://dale.example.com/keys
    fields:
      - {id: key, name: Key, secret: true}
faults:                          # your own sentences, at most 50, by status, by the code or by words in the answer
  - {status: 402, says: There is no credit left at Dale., link: "https://dale.example.com/credit"}
```

| `kind` | `form`, the first is the usual one | More in the file |
|---|---|---|
| `models` | `openai-chat`, `anthropic-messages`, `gemini`, `program` | `models`, empty: Agenity asks the service |
| `voice` | `openai-audio` | `listens`, `speaks`, `costs`, `hears` |
| `place` | `places`, `kubernetes` | `trust` (`own`, `checked`, `stranger`), `for` (`agents`, `programs`), `usd_per_hour`, `internet` |
| `code` | `github`, `gitlab`, `gitea`, `bitbucket` | |
| `agents` | `a2a` | the address of the card |
| `tools` | `mcp` | |
| `documents` | `webdav` | |
| `sign-in` | `openid-connect` | `client_id`, `people` (`push`: the service can send them as SCIM 2.0; `id`: the word of the ID token that has the ID it sends them with; `page` and `hint`: where and how one sets that up there; `form`: `scim` or `list`, `address`) |
| `events` | `signed-call` | `of`, empty: everything |

- **An address that only the person knows:** `address: "{server}"`, and a field with the id `server`.
- **An account:** one key at most, and as many other fields as you need. With `with: browser` and an `address`, the person signs in there (RFC 8628) and copies nothing.
- **A maker of models** brings all that there is to know of it ([ADR 0088](adr/0088-a-maker-of-models-brings-all-of-its-own.md)):
  - Each of its `models` can have `name`, `context` and `price` (`in`, `cached`, `written`, `out`, in US dollars for a million tokens). With `written` it says what input costs that it puts into its cache; without it that is a quarter more than `in`.
  - When it says in a way of its own that a limit is reached or a key is no good, a fault has `means: limit` or `means: sign-in`, beside `status`, `code` or `words`. `words` is a piece of the answer. The agent then waits, or the person hears that a new key is needed, as with any other maker.
  - `knows: {names: {hill: "Hill "}}` says how the IDs of its models are written: `hill-peak-2` is "Hill Peak 2". `knows: {fits: [...]}` says how much a model has to be told of a skill; what you have measured yourself and what a person says count more. In a connector that a person adds, both hold for the models that an agent gets from this connector.
  - A `plan` with `ask`, an address, and `form`, `percents` or `counts`, says how full a subscription is. `internal/quota` has an example of each.
- **A place** that does not say whose its computers are counts as that of a stranger, and no agent runs there.
- **Names:** the `id` is for good, and neither it nor the `name` can be that of a connector that is there already.
- **The file** has at most 256 KB. A field that Agenity does not know is an error, so nobody says yes to something that they did not read.
- **Variables and files of the installation** (`env`, `settings`) are only for the connectors that the installation itself brings. So are two fields of a maker:
  - `programs`: the coding programs that read its key from `env`, where Agenity can tell them its address. A program that knows your maker by itself says so in its own file, under `keys`, and gets the keys named there and no more. A file that replaces a maker and says nothing of `programs` keeps those that it had.
  - `starts` at a model: agents for whom nobody chose one begin with it, 1 is the first.
- **Tools** are used in the projects that a person chooses on the page of the connector ([ADR 0086](adr/0086-what-is-connected-is-used.md)). Mark a tool that only reads with `readOnlyHint` in its `annotations`: where a person wants to be asked before a tool changes something (Rules, Limits; off by default), it goes without a question all the same. When the name, the schema or the marks of another one change there, they are asked anew. A name has only letters, digits and `_ - . /`, at most 128 of them: a tool with another one is left out, and "Try it" says so.
- **Events** go to your service from the projects that the row "Used in" names, see below.
- **Documents** come into the Library from the folders that a person chooses, each with an account of their own ([ADR 0086](adr/0086-what-is-connected-is-used.md)). Your server answers `PROPFIND` with `Depth: 1`, `GET` and `HEAD`, and gives each file a `getetag` that changes with its text, or at least its time and its size. With `429` or `503` and `Retry-After` you say when to come again. A folder that somebody may not open answers `403` or `404`, and `401` only when the account itself is wrong.
- **A sign-in** is used as soon as the first person has signed in through it once and said yes ([ADR 0084](adr/0084-single-sign-on-is-a-connector.md)). A list of its people (`form`, `address`) is not read yet.

## What a service hears

A connector with `events` gets a `POST` at its address for each thing that happens in a project that uses it ([ADR 0086](adr/0086-what-is-connected-is-used.md)):

```json
{"id": "0197…", "kind": "ticket.created", "project": "shop", "ticket": 12, "at": "2027-01-02T09:30:00Z", "says": "Ticket 12: An agent has written it down.", "link": "https://agenity.example.com/app/?project=shop#/ticket/12"}
```

- **Who calls:** `X-Hub-Signature-256` is `sha256=` and the HMAC-SHA256 of the body in hex, with the account as the key. Compare it before you read the body.
- **Answer** with any 2xx within 15 seconds, and do your work after that. What you answer besides is not read.
- **The same one can come twice,** with the same `id`. Keep the ones you have seen.
- **In order** within one project. The next one comes after you have taken the one before.
- **When you are away** it comes again: after 30 seconds, then ever later, for a day. With 400, 409, 413, 415 or 422 you say that you do not take this one, and it does not come again by itself.
- **`link` and `ticket`** are not always there. "Try it" sends one of the kind `connector_tried`.

`of` takes these, and none means all of them:

`deploy.done`, `deploy.failed`, `deploy.restored`, `epic.done`, `flow.chosen`, `limit.reached`, `limit.reset`, `proof.asked`, `proof.failed`, `proof.passed`, `proofs.began`, `review.passed`, `review.returned`, `round.green`, `round.red`, `sprint.closed`, `sprint.opened`, `sprint.promised`, `sprint.reviewed`, `step.answered`, `step.asked`, `step.began`, `step.over`, `ticket.created`, `ticket.dropped`, `ticket.needs`, `ticket.parked`, `ticket.ready`, `ticket.reopened`, `ticket.sized`, `ticket.split`, `ticket.typed`, `ticket.voted`, `ticket.waits`, `work.anew`, `work.built`, `work.handed_over`, `work.laid_down`, `work.started`, `work.submitted`.

## An adapter, when the service has a form of its own

Put a program into the folder and name it: `adapter: adapter.py`, `reaches: [api.dale.example.com]`. It can speak for `voice`, `place`, `agents` and `events`. Agenity starts it for each call, and it ends with the call (CGI, RFC 3875):

- The call is in `REQUEST_METHOD`, `PATH_INFO`, `QUERY_STRING`, `CONTENT_TYPE` and `HTTP_...`; its body is on standard input. A library for CGI, such as that of Go, puts `SCRIPT_NAME` before the path: take it off.
- The answer goes to standard output: `Status: 200`, `Content-Type: ...`, an empty line, the body. What you write to standard error is shown when it fails.
- `AGENITY_ACCOUNT` is the account, `AGENITY_ADDRESS` the address of the service, `AGENITY_FIELD_<ID>` each other field, `AGENITY_KIND` and `AGENITY_SERVICE` what is called.

A voice answers `/audio/transcriptions` and `/audio/speech` as OpenAI does. A place answers these, in JSON; the fields are in [`internal/places/places.go`](../internal/places/places.go):

| Call | Answer |
|---|---|
| `GET /programs` | `{"programs": [...]}` |
| `POST /programs` with an order | the program: `id`, `state`, `address` |
| `GET /programs/{id}`, `GET /programs/{id}/log` | the program, its output |
| `DELETE /programs/{id}` | nothing |

An agent answers its card at `/.well-known/agent-card.json` and the calls of A2A at `/`. The address in its card is `http://$SERVER_NAME$SCRIPT_NAME`.

What holds for it:

- It runs in a container of its own, with the account that the person gave for this service and no other. Beside it lie the files of its folder, without `connector.yaml` and the picture. It has bash, curl and python3. For a compiled one bring both processors: a script that starts `bin/$(uname -m)`.
- It reaches the hosts in `reaches` and no other, without wildcards. Whoever tries another one is stopped and named, and its answer does not count.
- A host in the network around Agenity counts only when the person types it (`"{server}"`) or the file has it in numbers.
- It has 60 seconds and 32 MB for an answer, and it keeps nothing between two calls: `$HOME` and `$TMPDIR` are empty each time.

## Add it

Under "Connectors" choose "Add a connector", "Your own": "Repository" with the address of a public one that has the file, or the "Folder" itself. Or say in words what it shall connect, and an agent writes it. You read what it gives, where it goes and what it asks for, try it, and say yes. A new version goes the same way, and one that reaches or asks for more says so first. The repository has to answer at the address itself: Agenity follows no redirect.

An account is used at the addresses that the person read when they connected it: the same scheme, host and port. When a new version sends it to one more, or brings another adapter, it waits until that person says yes to it. Each person says so for their own account. "Try it" uses the account of whoever presses it.

An installation brings its own in `/etc/agenity/connectors` (`AGENITY_CONNECTORS_DIR`): folders like this one, and a file that says which of those that come with Agenity are connected from the start:

```yaml
version: agenity.org/v1
kind: connected
connectors: [dale]
```
