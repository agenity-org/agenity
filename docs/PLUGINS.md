# Connect a service of your own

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
faults:                          # your own sentences, by status or by the code in the answer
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
- **A place** that does not say whose its computers are counts as that of a stranger, and no agent runs there.
- **Names:** the `id` is for good, and neither it nor the `name` can be that of a connector that is there already.
- **The file** has at most 256 KB. A field that Agenity does not know is an error, so nobody says yes to something that they did not read.
- **Variables and files of the installation** (`env`, `settings`) are only for the connectors that the installation itself brings.
- **Tools, documents and events** can be connected and tried today. Your agents do not use them yet.
- **A sign-in** is used as soon as the first person has signed in through it once and said yes ([ADR 0084](adr/0084-single-sign-on-is-a-connector.md)). A list of its people (`form`, `address`) is not read yet.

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

Under "Connectors" choose "Add", "Your own": the address of a public repository with its folder, or the folder itself. Or say in words what it shall connect, and an agent writes it. You read what it gives, where it goes and what it asks for, try it, and say yes. A new version goes the same way, and one that reaches or asks for more says so first. The repository has to answer at the address itself: Agenity follows no redirect.

An account is used at the addresses that the person read when they connected it: the same scheme, host and port. When a new version sends it to one more, or brings another adapter, it waits until that person says yes to it. Each person says so for their own account. "Try it" uses the account of whoever presses it.

An installation brings its own in `/etc/agenity/connectors` (`AGENITY_CONNECTORS_DIR`): folders like this one, and a file that says which of those that come with Agenity are connected from the start:

```yaml
version: agenity.org/v1
kind: connected
connectors: [dale]
```
