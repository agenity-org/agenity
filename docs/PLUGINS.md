# Connect a service of your own

**A service that speaks MCP or WebDAV, or that takes signed calls, needs no file:** under "Connectors" choose "Add a connector", "Your own", "Service", and type its name and its address. The rest of this page is for everything else, and for a connector that others shall use too.

A connector is a folder with one file, `connector.yaml`. Agenity knows kinds of service and the open forms they speak. It does not know the name of any provider: those that come with it are folders like yours, see [`connectors/`](../connectors).

```
agenity connector new dale     # writes an example that works, here of a voice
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
| `voice` | `openai-audio` | `listens`, `speaks`, `costs`, `hears`; `beside`: see [A voice on the same computer](#a-voice-on-the-same-computer) |
| `place` | `places`, `kubernetes`; `image` is for what is part of Agenity, see [What starts containers](#what-starts-containers) | `trust` (`own`, `checked`, `stranger`), `for` (`agents`, `programs`), `usd_per_hour`, `internet` |
| `code` | `github`, `gitlab`, `gitea`, `bitbucket` | `service`: what is so there, see [A Git service](#a-git-service) |
| `agents` | `a2a` | the address of the card |
| `tools` | `mcp` | |
| `documents` | `webdav` | |
| `sign-in` | `openid-connect` | `client_id`, `people` (`push`: the service can send them as SCIM 2.0; `id`: the word of the ID token that has the ID it sends them with; `page` and `hint`: where and how one sets that up there; `form`: `scim` or `list`, `address`) |
| `events` | `signed-call` | `of`, empty: everything |
| `map` | `json`; `image` is for the tools that are part of Agenity | see [A tool of your own for a job](#a-tool-of-your-own-for-a-job) |
| `pdf` | `json`; `image` as above | the same |
| `scans` | `json`; `image` as above | `letters`: the alphabets that you read, such as `[Latin, Greek]` |
| `way` | `stun` | see [A way between two devices](#a-way-between-two-devices) |
| `keys` | `json`; `image` is for the tools that are part of Agenity | see [A safe for secrets](#a-safe-for-secrets) |
| `meaning`, `relations` | `json`; `image` as above | the same place |
| `meaning-model` | `openai-embeddings`; `image` as above | `model`; the same place |
| `safety` | `json`; `image` as above | `looks_for` (`library`, `secret`, `code`), see [the same place](#a-tool-of-your-own-for-a-job) |
| `browser` | `json`; `image` as above | `has`, `version`, `from`, `sets`, `lacks`, `others`, `libraries`, see [the same place](#a-tool-of-your-own-for-a-job) |
| `release` | `program` | `program`, `steps`, and no address: see [the same place](#a-tool-of-your-own-for-a-job) |
| `kit` | `commands`; `json`, when your service reads the reports; `image` as above | `part`, and what belongs to the language: see [A language of your own](#a-language-of-your-own) |
| `git-server` | `image`, part of Agenity only | see [A Git server that runs beside Agenity](#a-git-server-that-runs-beside-agenity) |

- **An address that only the person knows:** `address: "{server}"`, and a field with the id `server`.
- **An account:** one key at most, and as many other fields as you need. With `with: browser` and an `address`, the person signs in there (RFC 8628) and copies nothing.
- **A maker of models** brings all that there is to know of it ([ADR 0088](adr/0088-a-maker-of-models-brings-all-of-its-own.md)):
  - Each of its `models` can have `name`, `context` and `price` (`in`, `cached`, `written`, `out`, in US dollars for a million tokens). With `written` it says what input costs that it puts into its cache; without it that is a quarter more than `in`.
  - When it says in a way of its own that a limit is reached or a key is no good, a fault has `means: limit` or `means: sign-in`, beside `status`, `code` or `words`. `words` is a piece of the answer. The agent then waits, or the person hears that a new key is needed, as with any other maker.
  - `knows: {names: {hill: "Hill "}}` says how the IDs of its models are written: `hill-peak-2` is "Hill Peak 2". `knows: {fits: [...]}` says how much a model has to be told of a skill; what you have measured yourself and what a person says count more. In a connector that a person adds, both hold for the models that an agent gets from this connector.
  - A `plan` with `ask`, an address, and `form`, `percents` or `counts`, says how full a subscription is. `internal/quota` has an example of each.
- **A sign-in at your service** needs nothing in the file, when it offers tools, documents or an agent and the file asks for no account. Answer `401` with `WWW-Authenticate: Bearer resource_metadata="…"` as MCP authorization says it, and offer PKCE with `S256`. "Try it" then shows where the person signs in and what you ask for ([ADR 0090](adr/0090-a-person-signs-in-at-the-service.md)). `with: sign-in-there` says it beforehand; a service for voices or places has to. Take clients by the address of their document or let them register (RFC 7591), otherwise the person types a client ID. The page where the person signs in lies in the same domain as your issuer, or Agenity goes no further. The account is for the one address of your service, and for tools, agents, voices and places one sign-in counts for everybody.
- **A place** that does not say whose its computers are counts as that of a stranger, and no agent runs there.
- **Names:** the `id` is for good, and neither it nor the `name` can be that of a connector that is there already.
- **The file** has at most 256 KB. A field that Agenity does not know is an error, so nobody says yes to something that they did not read.
- **Variables and files of the installation** (`env`, `settings`, and `setting` at a field, the variable that fills it; that of a secret names the file which has it) are only for the connectors that the installation itself brings. So is what a Git service says of an address, a header or a file that runs there. So are three fields of a maker:
  - `programs`: the coding programs that read its key from `env`, where Agenity can tell them its address. A program that knows your maker by itself says so in its own file, under `keys`, and gets the keys named there and no more. A file that replaces a maker and says nothing of `programs` keeps those that it had.
  - `starts` at a model: agents for whom nobody chose one begin with it, 1 is the first.
  - `hosts`, with `form: program`: the hosts that the program of your maker talks with, such as `[api.hill.example, login.hill.example]`. An agent in a container of its own gets to these through Agenity, at port 443, and to no other ([ADR 0092](adr/0092-an-agent-reaches-the-maker-of-its-model.md)). A file that replaces a maker and says nothing of `hosts` keeps those that it had.
- **Tools** are used in the projects that a person chooses on the page of the connector ([ADR 0086](adr/0086-what-is-connected-is-used.md)). Mark a tool that only reads with `readOnlyHint` in its `annotations`: where a person wants to be asked before a tool changes something (Rules, Limits; off by default), it goes without a question all the same. When the name, the schema or the marks of another one change there, they are asked anew. A name has only letters, digits and `_ - . /`, at most 128 of them: a tool with another one is left out, and "Try it" says so.
- **Events** go to your service from the projects that the row "Used in" names, see below.
- **Documents** come into the Library from the folders that a person chooses, each with an account of their own ([ADR 0086](adr/0086-what-is-connected-is-used.md)). Your server answers `PROPFIND` with `Depth: 1`, `GET` and `HEAD`, and gives each file a `getetag` that changes with its text, or at least its time and its size. With `429` or `503` and `Retry-After` you say when to come again. A folder that somebody may not open answers `403` or `404`, and `401` only when the account itself is wrong.
- **A sign-in** is used as soon as the first person has signed in through it once and said yes ([ADR 0084](adr/0084-single-sign-on-is-a-connector.md)). A list of its people (`form`, `address`) is not read yet. When the service has its tokens or its keys at other hosts than `address`, name them: `reaches: [keys.dale.example.com]`.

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

Put a program into the folder and name it: `adapter: adapter.py`, `reaches: [api.dale.example.com]`. It can speak for `voice`, `place`, `code`, `agents`, `events`, `documents`, `map`, `pdf`, `scans`, `keys`, `meaning`, `meaning-model`, `relations`, `safety` and `browser`. Agenity starts it for each call, and it ends with the call (CGI, RFC 3875):

- The call is in `REQUEST_METHOD`, `PATH_INFO`, `QUERY_STRING`, `CONTENT_TYPE` and `HTTP_...`; its body is on standard input. A library for CGI, such as that of Go, puts `SCRIPT_NAME` before the path: take it off.
- The answer goes to standard output: `Status: 200`, `Content-Type: ...`, an empty line, the body. What you write to standard error is shown when it fails.
- `AGENITY_ACCOUNT` is the account, `AGENITY_ADDRESS` the address of the service, `AGENITY_FIELD_<ID>` each other field, `AGENITY_KIND` and `AGENITY_SERVICE` what is called, `AGENITY_REPOSITORY` the repository at a Git service.

A voice answers `/audio/transcriptions` and `/audio/speech` as OpenAI does. A place answers these, in JSON; the fields are in [`internal/places/places.go`](../internal/places/places.go):

| Call | Answer |
|---|---|
| `GET /programs` | `{"programs": [...]}` |
| `POST /programs` with an order | the program: `id`, `state`, `address` |
| `GET /programs/{id}`, `GET /programs/{id}/log` | the program, its output |
| `DELETE /programs/{id}` | nothing |

An agent answers its card at `/.well-known/agent-card.json` and the calls of A2A at `/`. The address in its card is `http://$SERVER_NAME$SCRIPT_NAME`.

A place of documents answers three calls, as WebDAV has them. `agenity connector new --kind documents dale` writes an example that works:

| Call | Answer |
|---|---|
| `PROPFIND /plans/` with `Depth: 1` | `207` and a `multistatus`: first the folder itself, then what lies in it. Each `href` is `$SCRIPT_NAME` with the path behind it. A folder has a `collection` and ends with `/`, a file has a `getetag` that changes with its text |
| `GET /plans/a.md` | the file |
| `HEAD /plans/a.md` | `200` when this account may open it now, otherwise `401`, `403` or `404`. It is asked before somebody finds the file, and no answer within two seconds is a no |

Follow no redirect of your service, as most libraries do by themselves: a page for signing in answers `200`, and that would be a yes. Say `401` then, as the example does.

A service at which each person signs in, and that needs more than [ADR 0090](adr/0090-a-person-signs-in-at-the-service.md) has, such as a registration by hand, is code that comes with Agenity: a folder in `connectors/` whose `service.go` speaks `internal/sources/port` and registers itself ([ADR 0097](adr/0097-a-place-of-documents-is-a-connector.md)).

What holds for it:

- It runs in a container of its own, with the account that the person gave for this service and no other. Beside it lie the files of its folder, without `connector.yaml` and the picture. It has bash, curl and python3. For a compiled one bring both processors: a script that starts `bin/$(uname -m)`.
- It reaches the hosts in `reaches` and no other, without wildcards. Whoever tries another one is stopped and named, and its answer does not count.
- A host in the network around Agenity counts only when the person types it (`"{server}"`) or the file has it in numbers.
- It has 60 seconds and 32 MB for an answer, and it keeps nothing between two calls: `$HOME` and `$TMPDIR` are empty each time.

## A tool of your own for a job

Some jobs one tool at a time does, and Agenity brings one along: a folder in [`connectors/`](../connectors) like yours, with its code in the image. Yours takes its place without a change of Agenity ([ADR 0096](adr/0096-what-agenity-brings-along-is-a-connector-too.md)). Once it is added, somebody chooses it: Connectors, the line of the job, "Change". With a project in the filter the choice is for that one, otherwise for all. "Nobody" can be chosen too, and your agents work on without it.

**The map of the code** (`map`). Agents ask it what a name is connected with, and how one thing leads to another. `gives: [{kind: map, address: "https://dale.example.com/map"}]`, or no address and an `adapter`. These calls come to the address, in JSON:

| Call | Answer |
|---|---|
| `POST /draw` `{files: [{path, text}]}` | the map, in any JSON that you like, at most 20 MiB. 204: there is no code in it that you know |
| `POST /explain` `{map, node}` | `{text}`: what is around this name, or which names are like it |
| `POST /path` `{map, from, to}` | `{text}`: how one leads to the other |

- **What you get** is the code of each project for which somebody has chosen you, up to 20 MiB: what git lists there, without packages, texts, data and what a program has made ([the whole list](GRAPHIFY-PLUGIN.md#what-it-does)). Nothing comes before you are chosen. The page says so to whoever adds your connector.
- **Agenity keeps the map** and sends it along with each question, so you keep nothing. `text` goes to the agent as it is.
- **When** it is drawn: when an agent starts, and behind a question, when a file of code has changed. One at a time for all of Agenity.
- **How long:** a service has 30 minutes for a map. An adapter has 60 seconds and 32 MB, as for every call.
- **When you cannot,** answer with an error, such as 500. The person reads once that you did not draw it, the agent works on with the files, and Agenity tries again after an hour, a day, a week.

**The pages of documents** are two jobs, so one tool can do both or only one ([ADR 0099](adr/0099-who-reads-pdf-files-and-scans-is-a-choice.md)). `pdf` opens PDF files, and `scans` reads what stands on the picture of a page:

| Kind | Call | Answer |
|---|---|---|
| `pdf` | `POST /read` `{file}` | `{title, count, pages: [{width, height, words, pictures, hidden, comments, drawn}]}`, or `{why: "password"}`, `{why: "broken"}` |
| `pdf` | `POST /draw` `{file, page}`, from 1 | `{picture, width, height}`: the page as PNG or JPEG, for who reads scans |
| `scans` | `POST /read` `{picture, width, height}`, a JPEG | `{words, dark}`, or `{unreadable: true}`. `dark` is how many lines nobody can make out |

- **`file` and `picture`** are in Base64. Lengths are points, 72 to an inch, from the top left corner.
- **A word** is `{text, left, right, base, size, bold, turn, joined}`. `base` is the line that it stands on, `size` the size of its letters, `turn` 90, 180 or 270 when it does not stand upright, clockwise. `joined` says that it goes on where the one before it ends. A whole line can be one word. Agenity itself finds headings, columns, tables and paragraphs by where the words stand.
- **Of a PDF page** `drawn` is the part of it, from 0 to 1, that has something on it when its letters are taken away. Say it: a page with hardly a word and something on it goes to who reads scans. `pictures` is how many it has that are more than an ornament, `hidden` the places with words that nobody sees, and `comments` the notes of a reader. A word with `laid: true` is one that the program of a scanner has laid over its picture, unseen. When a page lies on its side, give `width` and `height` as it is read.
- **What you get:** the PDF files or the pages of the projects for which somebody has chosen you, and nothing before that. Before a file goes into the memory it is looked through for keys and passwords, and that is after you have read it.
- **When you do not answer,** or say 401, 429 or 5xx, the file waits and comes again within minutes. With 400, 413, 415 or 422 you say that you cannot read this one, and it does not come again until it changes.
- **How long:** a service has 5 minutes for a file or a page. An adapter has 60 seconds and 32 MB, as for every call.

**The browser for tests** (`browser`). Tests that open a page drive a browser that belongs to the version of their own tool, and that version stands in a file of the project ([ADR 0104](adr/0104-the-browser-for-tests-is-a-connector.md)). You say how that file names it, and which files the browser is. Agenity fetches them once for all who ask, keeps them, and lays them beside the tests. One tool does it for all projects, and a project can go without it.

```yaml
version: agenity.org/v1
kind: connector
id: dale
name: Dale
about: Brings the browser for tests written with Dale.
gives:
  - kind: browser
    address: "https://dale.example.com/browsers"   # or none, and an adapter
    has: Chromium                                  # the browser that you bring
    version:                                       # the files that name your version, in any folder, and how: one group
      - {files: [dale.lock], words: 'dale-tests@(\d+\.\d+\.\d+)'}
    from: ["https://get.example.com/browsers/"]    # below these your files lie. Nothing is fetched from anywhere else
    sets: {DALE_BROWSERS: "{folder}"}              # the variables that the tests get. {folder} is where the browser lies
    lacks: {browser: No browser at, libraries: Missing libraries, display: No display}   # what your tests say then
    others: {Firefox: No firefox at}               # browsers that they can want and that you do not bring
    libraries: dale-tests install-libraries        # what a person types when libraries of the system are missing
```

| Call | Answer |
|---|---|
| `POST /files` `{version, processor}` | `{files: [{folder, from: [...], sha256}]}` |

- **What you get** is the version as the project names it, and `amd64` or `arm64`. It is for a Linux. No version means your newest one: "Try it" asks for that and fetches nothing.
- **Each file** is a zip of at most 1 GB, and there are at most 20. `folder` is where your tests look for it. `from` has the same file at one or more addresses, and the next one is taken when one does not answer. `sha256` can be left out where each address begins with `https`.
- **A mirror:** `from: ["{server}/"]` takes what the person types in a field `server`. Agenity fetches the files directly, so where its network is closed somebody has to open it for that host.
- **`words`, `lacks` and `others`** are regular expressions as Go has them. What every browser on Linux says when a library or the display is missing, Agenity knows already.
- **When you cannot,** answer with an error. The round says that nobody knows whether the change is good, and why, and nothing is merged. After a minute the next one who needs it asks again.
- **How long it stays:** 30 days after the last use, and one day when the disk needs the room.

## A language of your own

Agenity knows how projects in TypeScript, Go, Python and Rust are built and tested. Each of them is a folder in [`connectors/`](../connectors), and yours takes its place beside them without a change of Agenity ([ADR 0103](adr/0103-how-a-project-is-built-and-tested-comes-from-connectors.md)). For most languages the file is enough:

```yml
version: agenity.org/v1
kind: connector
id: elixir
name: Elixir
about: "Knows projects in Elixir: how one is built and tested, and what its tests write."
gives:
  - kind: kit
    form: commands
    part: elixir                     # the language in one word, as somebody writes it behind `agenity commands`
    projects: [mix.exs]              # files at the top of a repository: with one of them the project is in this language
    endings: [.ex, .exs]             # of its sources
    tests: ["*_test.exs"]            # files with tests. A name without a folder is meant in every folder
    decides: [.credo.exs]            # files that decide what the check says: a change of one is shown to whoever judges it
    locks: [mix.lock]                # name the libraries. What was fetched is kept until one of them changes
    tools:
      - {name: elixir, version: 1.19.4, named: [.elixir-version]}   # with which a new project begins. The project can say another one
      - {name: erlang, version: "28.1"}
    hosts: [repo.hex.pm, builds.hex.pm]      # from which a check may fetch, where this language is on
    keeps: {MIX_HOME: mix, HEX_HOME: hex}    # where its programs keep what they have fetched: a variable, and a folder of that name
    commands:
      setup: {run: [mix deps.get], sources: [mix.lock], outputs: [deps]}
      check: {needs: setup, run: [mix format --check-formatted, "mix test --formatter JUnitFormatter"]}
      build: {needs: setup, run: [mix release]}
    reports:
      - {file: _build/test/lib/shop/test-junit-report.xml, form: junit, tool: exunit}
```

Only `part` and `projects` have to be there. Each other line lets Agenity do more: without `tests` it does not know that a change has some, and without `reports` nobody counts them.

- **It works as soon as it is added,** in every project that has one of these files. Connectors, "Build and test", switches it off, for all projects or for the one in the filter. Where the language comes with Agenity too, the one of Agenity goes first until somebody chooses yours.
- **The commands** are `setup`, `check:fast`, `check`, `walk` and `build`, as in every project ([what each does](adr/0030-each-push-is-checked-in-a-round.md)). `agenity commands elixir` writes them into the project, and there they can be changed. A project that has its own commands keeps them.
- **Each line runs in the box of a check,** never next to Agenity and never with a key. An agent can write the same lines into the project itself, so your file gives nobody a right that they do not have. Only the hosts are more, and the page names them before the yes.
- **A report** is a file that the check writes, in the folder of the project or of one of its packages. One that lies in the repository already is not read, because it says nothing of this check:

| `form` | What Agenity reads in it |
|---|---|
| `junit`, `tap` | how many tests ran, how many were red or left out, and the first error. For `tap` without `file`, what the check says itself is read |
| `sarif` | how much a linter has found, and the first finding |
| `lcov`, `cobertura` | which lines the tests have run |
| `own` | the first two, answered by you |

- **With `form: own` at a report** your service or your adapter reads it, and the `form` of the connector is `json`. One call comes to the `address`:

| Call | Answer |
|---|---|
| `POST /read` `{part, file, text}` | `{tests: {run, red, skipped}, found: {"credo": 2}, first: "lib/shop.ex:7: …"}`. Leave out what the report does not say. `first` is the first error in one line |

  You get at most 16 MiB of a report, and you have a minute. When you do not answer, the check counts as it ended, and the numbers are missing. What an agent tries before it pushes is read without you. To try you, Agenity sends an empty `text`.
- **What a file cannot say:** how one test alone is run, and how a program is broken to see whether a new test notices. New tests in your language are not tried in this way, and the check says so. Whoever wants that writes a folder with code, as [`connectors/language-go`](../connectors/language-go) is one. So does a program that runs the commands of all projects in place of [`connectors/mise`](../connectors/mise).

## A voice on the same computer

A `voice` with `beside` is a program that Agenity starts next to itself when somebody chooses it, and ends when nobody does ([ADR 0102](adr/0102-small-tools-and-addresses-are-connectors.md)). Nobody types an address or a key:

```yaml
version: agenity.org/v1
kind: connector
id: dale
name: Dale
about: Listens and speaks on your own computer.
page: https://dale.example.com
picture: sign.svg
gives:
  - kind: voice
    listens: {model: ear}
    speaks: {model: mouth, voices: [anna]}
    beside:
      image: registry.example.com/voice@sha256:0000000000000000000000000000000000000000000000000000000000000000
      args: [--host, "{host}", --port, "{port}"]   # {cores} is there too
      key_env: KEY              # the variable in which it finds the key that Agenity makes for it
      path: /v1                 # where it answers in the form openai-audio
      keeps: /models            # the folder that stays
      fetches_mib: 700
      memory_mib: 2048
      cores: 4
```

It needs a place where Agenity can start containers. The people read before the yes what it fetches and how much memory it takes.

## A way between two devices

Two computers, or a computer and a phone, speak with each other directly. To find the way each asks a STUN server how the internet sees it. `gives: [{kind: way, address: "stun:stun.example.com:3478"}]`, or `address: "stun:{host}"` with a field for it. No account goes there, and nothing of what the two say.

**All that are switched on are asked at once,** and each answer is one more way to try, so there is nothing to choose between them: switch on what you like, and off what you do not. A phone asks those of its computer. With none the devices find each other in one network, and over the relay of a hub that has one.

## A safe for secrets

It keeps the keys to what people noted, and the secrets of automations ([ADR 0102](adr/0102-small-tools-and-addresses-are-connectors.md)). `gives: [{kind: keys, address: "https://dale.example.com/safe"}]`, or no address and an `adapter`. Once it is added and has its account, somebody chooses it: Connectors, "Safe for secrets", "Change". The choice is for all projects, and "This computer" is always there. These calls come to the address, in JSON:

| Call | Answer |
|---|---|
| `PUT /keys/{name}` `{value}` | nothing. It is there when you have answered, and an older one of this name is gone |
| `GET /keys/{name}` | `{value}`, as it came. 404: there is none of this name |
| `DELETE /keys/{name}` | nothing, and it is gone for good, also each older version. 404: there is none of this name |

- **A name** can have slashes, such as `automation/0197…/call`. In the address they are written as `%2F`; an adapter reads it decoded in `PATH_INFO`.
- **404 means that it is not there.** When you are closed, or the account may not do it, answer with another status and a sentence: Agenity then waits, and makes no new key.
- **How long:** 10 seconds for a call, and 60 for an adapter.
- **What comes to you:** nothing before you are chosen. The key of a person comes the next time that person needs it, a new secret of an automation at once. When another safe is chosen you are still asked for what you have, and nothing new comes.

**Search by meaning** ([ADR 0100](adr/0100-who-searches-by-meaning-is-a-choice.md)). Three jobs, and each can be done by a tool of its own. One does them for all projects; a project can only go without.

- **`meaning`** is a store that finds which passages are the nearest to a question. It gets numbers and addresses, no text.
- **`meaning-model`** makes those numbers from a text. So it gets the texts of your projects, and what people and agents look for. It belongs to the store: you choose it in the same sheet. Agenity calls `POST /embeddings` at your address or your adapter as OpenAI has it, with the `model` of your file.
- **`relations`** is a copy of how things belong together, for people who look into it with its own tools. Agenity does not ask it.

`gives: [{kind: meaning, address: "https://dale.example.com/near"}]`, and these calls come to the address, in JSON:

| Call | Answer |
|---|---|
| `POST /begin` `{index}` | `{up_to}`: you have everything of this index up to here, 0 when it is new. You make room for it |
| `POST /take` `{index, up_to, put, gone}` | keep what is in `put` in place of what you had of it, forget what is in `gone`, note `up_to`. All of it or nothing. It can come twice |
| `POST /near` `{index, project, numbers, kinds, readers, limit}` | `{passages: [{source, id, near}]}`, the nearest first. `near` is the cosine, 1 is the same |
| `POST /drop` `{index}` | forget all of it. It can come twice |

- **`put`** is `[{project, address, source, set, kind, passages: [{id, numbers}]}]`, and `gone` is `[{project, address}]`. A source is known by its project and its address.
- **`readers`** is `{sets, sources, without}`: look only at sources whose `set` is in `sets` or whose `source` is in `sources`, and at none in `without`. Agenity looks up what you answer in its own database, and nobody reads there what is not for them.
- **For `relations`** the same calls without `/near`. In place of `passages` each source has `says: [{id, kind, target, sort}]`.
- **How long:** an answer to `/near` has 5 seconds, then the person gets what the words alone have found. Nobody gets an error.
- **When you come back** with less than Agenity has given you, it fills you anew. When another store is chosen, it is filled from the beginning, and yours gets `/drop`.

**What is not safe** (`safety`). Each change is looked through before it is merged, and the main branch once a day, for three things. Each has a tool of its own, chosen apart ([ADR 0101](adr/0101-who-looks-for-what-is-not-safe-is-a-connector.md)): `looks_for: library` finds libraries with a known vulnerability, `secret` finds passwords and keys, `code` finds insecure code. `gives: [{kind: safety, looks_for: secret, address: "https://dale.example.com/safe"}]`, or no address and an `adapter`. A tool that does two of them has two lines in `gives`, each with an `id`. One call comes to the address, in JSON:

| Call | Answer |
|---|---|
| `POST /look` `{looks_for, files: [{name, path, kind, text}]}` | `{found: [...]}`, for `library` also `{libraries: [{file, name, version}]}`: every library in the files, whether something is known of it or not. `{unread: {"<name>": "why"}}` names what you could not read |

One of `found` is `{file, line, end, rule, level, words, repair}`. `file` is the `name` that you got, `rule` your name for what is wrong, `level` is `critical`, `high`, `medium` or `low`, `words` and `repair` are one line each. For a library also `{library, version, also, fixed, evil}`: its other names, the first version without the fault, and whether the library itself is made to do harm.

- **What you get:** for `library` the lock files, with `kind` as the OSV schema names it (`npm`, `Go`, `PyPI`). For `secret` the texts of the project, and for `code` its code. Of a change only the files in it. The page says to whoever adds your connector which files go to you.
- **You only say what you see.** Agenity says what is new, what somebody has set aside, and what stops a change. So leave nothing out because it is old. Of a secret people see the file, the line and your `rule`, so the secret itself has no place in `rule`.
- **How much:** at most 8 MiB of files in one call, more of them come in several. All calls for one change have five minutes together, and an adapter has 60 seconds and 32 MB for each.
- **An answer without `found`,** or for `library` without `libraries`, counts as none. Nothing found is `{"found": []}`.
- **When you are away** (no answer, 401, 403, 404, 429, 502, 503, 504), the change goes on, and the person reads that nobody has looked and why. Any other error can be the fault of the change: once you have worked in a project, the change waits there, as for a check that broke.
- **When you change** the connector, Agenity has all files looked at again. Between two calls you keep nothing.

**A program for a step with a key** (`release`). Such a step brings a version to where people use it, and a person has accepted its text ([ADR 0059](adr/0059-an-agent-asks-for-a-step-and-never-holds-its-key.md)). Your connector brings the program that the step calls, and can propose whole steps ([ADR 0101](adr/0101-who-looks-for-what-is-not-safe-is-a-connector.md)). Nothing is called at an address:

```yml
version: agenity.org/v1
kind: connector
id: dale
name: Dale
about: Lifts a version onto the machines of Dale.
gives:
  - kind: release
    program:
      name: lift                     # as a step calls it. Leave it out when that is the id of your connector
      version: 1.4.0
      from: https://get.dale.example.com/lift/1.4.0/   # the folder with the files
      packed: lift                   # its name in a .tar.gz. Leave it out when the file is the program itself
      files:
        linux/amd64: {name: lift-amd64.tar.gz, sha256: 1f2c6f5d0a4be0c7a5b7c1c9f9b8a0f35c0e6f0c3a7b1d2e4f5a6b7c8d9e0f12}
    steps:                           # optional: a person reads one, fills in what is missing and accepts it
      - title: Lift a version
        key: An account that can lift this one project and nothing else.
        step:
          name: lift-version
          does: Lifts a version of {PROJECT} at {SERVER}.
          program:
            text: |
              set -euo pipefail
              lift "$SERVER" "$PROJECT" "$APP_VERSION" --token "$LIFT_TOKEN"
          values: [{name: APP_VERSION, about: The version, kind: version}]
          settings:
            - {name: SERVER, about: Its server}
            - {name: PROJECT, about: Its name there, text: "{image}"}
          keys: [{name: LIFT_TOKEN, about: Lifts this project}]
          hosts: ["{SERVER}"]
          place: "{PROJECT} at {SERVER}"
          minutes: 10
```

- **Where it runs:** in the box of a step that a person has accepted, with the keys and hosts of that step, and nowhere else. It is fetched when a step needs it first, and has to have the sum that your file says. Linux only.
- **A step** has the names of `POST /api/v1/steps`: `name`, `does`, `program`, `values`, `settings`, `keys`, `hosts`, `work`, `place`, `minutes`, `undoes`, `back`. In `does`, `hosts` and `place` a name in `{ }` is the setting of that name. In the `text` of a setting `{repository}` is `owner/name` of the project, `{image}` the same in small letters, and `{registry}` where its Git service keeps images, empty when that is not known.
- **Another program in a new version of your connector** is not what the person has accepted. The step says so and waits until somebody has read it and accepted it once more.
- **Two connectors can bring one program,** under the same `name`. Who brings it is chosen under "Released to", for all projects or for one. With "Nobody" the steps that need it do not run, and an agent that asks for one reads why.

## What starts containers

On the computer of Agenity each agent gets a container from an engine, and an engine is a folder in [`connectors/`](../connectors) too ([ADR 0105](adr/0105-where-agents-run-is-a-connector-too.md)). It works beside Agenity and with its rights, so it is part of the image: a change of
this repository, and no folder that a person adds. Yours from outside is a service with `form: places`.

1. `connectors/<id>/connector.yaml` with `gives: [{kind: place, form: image}]`, and `sign.svg`.
2. A Go file beside it with `func init() { places.Bring(file, func() places.Engine { ... }) }`. The questions that it answers are in [`internal/places/engine.go`](../internal/places/engine.go). [`connectors/docker`](../connectors/docker) is the shortest example, [`connectors/podman`](../connectors/podman) can also give a check a container without a network.
3. `go generate ./connectors`, and it is there: under Connectors, "Agents run on", a person can choose it. Nothing else of the program knows its name, and a test is red if it does.

## A Git server that runs beside Agenity

Whoever has no Git server of their own works at the one that comes along, and that one is a folder in [`connectors/`](../connectors) too ([ADR 0106](adr/0106-the-git-server-that-comes-along-is-a-connector-too.md)). Agenity starts it, and it keeps the login of an
administrator for Agenity, so it is part of the image as what starts containers is. One that runs already is a [Git service](#a-git-service).

1. `connectors/<id>/connector.yaml` with `gives: [{kind: git-server, form: image}]`, and `sign.svg`. How it answers is a service of the kind `code`, in the same file or in that of another connector.
2. A Go file beside it with `func init() { gitserver.Bring(file, func(in gitserver.In) gitserver.Server { ... }) }`. The questions that it answers are in [`internal/gitserver/gitserver.go`](../internal/gitserver/gitserver.go): start and end, make a repository, a login for one repository alone.
   It keeps what it has in a folder of its own below `in.State`, and calls `discovery.Own` with its address, so that no login goes to another program that answers there. [`connectors/gitea/server`](../connectors/gitea/server) is the example.
3. `go generate ./connectors`, and it is there: under Connectors, "Code", a person can choose it, or nobody. Nothing else of the program knows its name, and a test is red if it does.

## A Git service

`agenity connector new --kind code dale` writes an example that works. Once it is added, its repositories can be chosen, its tickets stand on the Board, agents push to it, offer and merge pull requests there, and the result of the checks stands at the commit. `gives` has the kind `code`, `by: adapter` and the `address` of the server; git itself uses that address, `/owner/name` behind it, and the account from Agenity's own store. One connector speaks with one server. For another one add the folder again under another `id`.

What is so at the service stands under `service`. Leave out what is not:

| `service:` | What it says |
|---|---|
| `rights` | what the token needs, in the words of the service. It is shown when it refuses something |
| `no_tickets` | why it has no tickets, as a sentence. Agenity then asks for none |
| `undated` | `true`: it does not say when a ticket got a label. Agenity notes it then when it sees it |
| `apart` | `true`: tickets and pull requests are numbered apart |
| `nested` | `true`: a repository can lie in groups in groups |
| `words` | so many characters fit into a status |
| `pair`, `named` | `true`: the account is a name and a password; git needs the name of the account |
| `tokens` | the variables in which programs of the service look for a token. Each begins with the `id` of your connector and ends with `_TOKEN` or `_KEY`, such as `DALE_TOKEN`, and it is none that another program reads |
| `files` | what in a repository is its own, such as `[.dale]`. A place where programs keep keys and settings, such as `.ssh`, is none |
| `links` | where a page of it lies behind the repository: `change`, `commit`, `file`, `newest`, `lines`, with `{number}`, `{commit}`, `{path}`, `{from}`, `{to}` |
| `new_token` | `page`: where a person makes a token, behind the address of the server. `help`: what to choose there, in the words of the service |
| `sign_in` | `consent`, `token`, `scopes`: a person signs in there with the browser (OAuth 2.0) |

The adapter answers these calls, in JSON. `AGENITY_REPOSITORY` is `owner/name`; it is not there for the first three. A time is as in `2027-01-02T10:00:00Z`, and an empty branch means the main one. A list says `"more": true` when the next `page` has more.

| Call | Answer |
|---|---|
| `GET /account` | `{login, name, email}`, who the account is and how it signs a commit |
| `GET /repositories?page=` | `{repositories: [{path, branch, private, updated}], more}` |
| `POST /repositories` `{name, private}` | the new one. 409: there is one of that name |
| `GET /` | `{path, branch, private, writes, tickets}`. `path` is the one that was asked for. `writes`: the account may push. `tickets: false`: they are switched off |
| `GET /tickets?state=&since=&page=` (`open`, `closed`, `all`) | `{tickets: [ticket], more}`, the newest change first |
| `GET /tickets/{n}`, `POST /tickets` `{title, text}` | `ticket`: `{number, title, text, closed, dropped, labels: [{name, color}], author, assignees, url, comments, created, updated, ended, epic: {number, name}}`. `dropped`: closed, and nobody will do it. `{number, pull: true}`: this number is a pull request |
| `PATCH /tickets/{n}` with some of `{title, text, closed, dropped, assignee, epic, gives: [{name, color}], takes: [name]}` | the ticket. `gives` and `takes` are labels; `epic: 0` takes it out. 422: nobody has that name |
| `GET /tickets/{n}/comments`, `POST /tickets/{n}/comments` `{text}` | `{comments: [{id, author, created, text}]}`, the oldest first; `{id}` |
| `GET /events?ticket=&since=&page=` | `{events: [{id, ticket, at, what, label, why, dropped}], more}`. `what`: `labeled`, `unlabeled`, `closed`, `reopened`. Not asked with `undated` |
| `GET /epics`, `POST /epics`, `PATCH /epics/{n}` `{name, text, closed}` | `{epics: [{number, name, text, url, closed}]}`; the one |
| `GET /pulls?state=&branch=&since=&page=` (`open`, `all`) | `{pulls: [pull], more}` |
| `GET /pulls/{n}`, `POST /pulls` `{title, text, branch, into, from}` | `pull`: `{number, title, text, url, branch, into, commit, author, open, merged, created, updated, fork, clash, files, added, removed}`. `merged` is a time, or nothing. `from` is there when the branch lies in a fork. When the branch has an open one already, answer that |
| `POST /pulls/{n}/merge` `{commit}` | nothing. 409: it has other commits by now, or does not fit |
| `POST /pulls/{n}/comments` `{text}` | nothing |
| `POST /fork` | `{path}`, for an account that may not push |
| `POST /branches` `{name}` | nothing, from the main one. 409: it is there, which is fine |
| `GET /commits?branch=` | `{commits: [{message}]}`, the newest first. 404: no such branch |
| `GET /files?page=` | `{files: [{path, id}], more}` of the main branch, `id` as git counts it |
| `GET /file?path=&branch=` | `{content, folder}`, `content` in base64; `folder: true` when it is one |
| `PUT /file` `{path, branch, id, content, message}`, `DELETE /file` `{path, id, message}` | nothing. Without an `id` the file is new. 409: it has changed since |
| `PUT /statuses/{commit}` `{state, name, words}` | nothing. `state`: `pending`, `success`, `failure`, `error` |

- **What it does not have** it answers with 501: epics, events and comments then count as none, and anything else is refused with its `{"message": "..."}`, one sentence that the person reads as the words of your adapter. 504 means that the service does not answer, and Agenity asks again later. Every other error keeps the status of the service.
- **What it says is checked.** An answer about another ticket or another repository than the one asked for, an address that is not below the repository, a commit that is none, a pull request that is open and merged, a file whose `id` is none of git, and a list without an end are refused, and the person reads what the adapter did. So is the name of a branch in which git or a shell could read something else: it begins with a letter, a digit or `_`, and then also `.` `/` `-` `+` `@` `=` `#` `,` and `%` can stand there. In a list only the one thing that has such a name is left out. What was merged is read again.
- **The account stands in nothing that it says.** What it writes when something fails, many read. Agenity takes the account out of it, also its secret half alone and in the forms in which it goes over the network.
- **A call ends with its service.** When somebody switches your connector off while a call goes on, its container ends.

## What is not a connector

What somebody else makes, or what could be exchanged for another product, is a connector. Fixed in the program is only the work of Agenity itself: tickets, conversations, rules, rights, the Inbox and the history. Beside that stand

- **parts of the system:** git, a shell, tar, and what else belongs to the computer or to its image;
- **the database of Agenity,** SQLite or PostgreSQL, chosen when it is installed: without it nothing else can be read, also not which connectors there are;
- **libraries** that are built into the program.

A test holds this (`internal/connectors/outside_test.go`). It reads the code of the daemon and finds by itself each program that it starts, each address outside that it knows, and what its images are built from. Each of them has a line in `internal/connectors/testdata/outside.tsv` with its job: `connector`, `to move`, `part of the system`, or `stays` with the reason. Without a line the test is red, and also when a line is left of something that is gone.

`to move` is what was fixed in the program before this rule. The number of these lines only gets less. So a new tool is a connector from its first day: a folder in `connectors/<id>/`, and nothing of it in the program. What lies there needs no line. The test does not see what a program does that Agenity starts, and not which libraries are built in. Code that speaks for one product without starting it or naming an address gets its line from whoever finds it: `made for <product>`, with the place.

## Add it

Under "Connectors" choose "Add a connector", "Your own": "Repository" with the address of a public one that has the file, or the "Folder" itself. Or say in words what it shall connect, and an agent writes it. You read what it gives, where it goes and what it asks for, try it, and say yes. A new version goes the same way, and one that reaches or asks for more says so first. The repository has to answer at the address itself: Agenity follows no redirect.

An account is used at the addresses that the person read when they connected it: the same scheme, host and port. When a new version sends it to one more, or brings another adapter, it waits until that person says yes to it. Each person says so for their own account. "Try it" uses the account of whoever presses it.

An installation brings its own in `/etc/agenity/connectors` (`AGENITY_CONNECTORS_DIR`): folders like this one, and a file that says which of those that come with Agenity are connected from the start:

```yaml
version: agenity.org/v1
kind: connected
connectors: [dale]
```
