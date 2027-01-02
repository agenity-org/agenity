# 0106: The Git server that comes along is a connector too

- Status: accepted, 2 January 2027. It replaces point 7 of [0087](0087-a-git-service-is-a-connector.md)
- Patterns: ports and adapters (`gitserver.Server` owns the questions, each server answers them); dependency inversion at that seam; a registry that is filled at the start; one owner for each repository (the server whose
  folder it lies in); fail closed (what was chosen and cannot is followed by nothing)
- Builds on: what Agenity brings along is a connector ([0096](0096-what-agenity-brings-along-is-a-connector-too.md)), a Git service is a connector ([0087](0087-a-git-service-is-a-connector.md)), each project has a login of its
  own ([0043](0043-each-project-has-a-login-of-its-own.md)), where agents run is a connector too ([0105](0105-where-agents-run-is-a-connector-too.md))

## The problem

Whoever has no Git server works at the one that Agenity starts itself. 0087 made each Git service a connector, and left this one in the program: five files of `internal/runtime` knew its name, its settings, its container, its
accounts and its table. Nobody could do without it, and nobody could bring another one.

## The decision

**1. A Git server beside Agenity answers questions** (`gitserver.Server`): can you run here, start, make a repository, give me the login that is for this repository alone, which repositories have you, what did you have before this
version, end. How it answers over HTTP is asked nowhere here: it says its kind, and that is a service of the kind `code` like every other one. What is the same for all of them stays in `internal/runtime/built_in_git.go`: when it
starts, how often it is tried again, what a person reads, which address is its own.

**2. It is a kind of its own, `git-server`,** with the form `image` alone. It is started with the rights of Agenity and keeps the login of an administrator, so it comes with the image, and nobody adds one on the page. One
connector can give both: `gitea` has `code` for the servers of people, and `git-server` for the one that comes along. They are switched off apart from each other, so whoever had switched off the first keeps the second.

**3. Which one it is, is a choice,** kept where 0096 keeps such choices (`internal/rules`, area `job`, key `git-server`): one of them, or nobody. Nobody has to choose. Then it is the one whose repositories are here already, and
only on a new computer the first that can run. On the page it stands at "Code", where the Git accounts are, and it has no line of its own. As with what starts the agents (0105), the answer comes from
`GET /api/v1/connectors/jobs/git-server`, because each of them is asked.

**4. It is the same for every project, and holds from the next start on.** That is the one thing in which 0096 does not carry this kind. A project does not choose its tool here: its repository lies at a server, and it is
there for as long as it exists. Whoever wants another server for a project chooses an account of it for that project, as before.

**5. What was made stays with the server that made it.** No other one serves it, and nothing is moved. When another one or nobody is chosen, the server of before ends, its folder stays as it is, and each project in it says which
server has it, why it does not run, and how it comes back. Choose it again, and everything is there. `git-servers.json` beside the folders keeps the address and the name of each that was here, so a project says this also when the
connector is no part of the image any more.

**6. What was chosen and cannot is followed by nothing.** No other server takes its place: a new project there would be at the wrong one, and nobody would see it.

**7. Without any, Agenity starts with the Git service of the person.** The first start says it in one sentence and asks for an account. Nothing waits for a server that does not come, no agent reads an error, and "Code" says it too.

## What was before the update goes on

The folders, the files in them, the name and the label of the container, the accounts, the variable `AGENITY_GIT_ASK_BUILTIN` and the ID of the account are as they were, also where they have the name of the first server or the
former name of Agenity. `TestTheProjectsOfTodayGoOnAfterTheUpdate` begins with the folder of an installation that the code before this change made, once as a program and once in a container of its own. Each project is there, with the same
commits, the same logins and the same address, and the container is not made anew.

## What keeps its name outside the folder, and why

- The image, the scripts that build and try it, and the pipeline: they are for one of them, and not a part of the program.
- The folders `embedded-gitea` and the prefix of a clone: they are stored.
- The tests that start this server with the program (`internal/runtime/gitea_*_test.go`). They prove the two together, and need the connector, as those of podman do.

`internal/connectors/testdata/names-kept.txt` and `tests-need.txt` have each with its reason, and `TestNoProviderHasANameInTheProgram` is red for every other one.

## What this does not do

- No moving of a project from one built-in server to another. A person can push it to another one, as to every Git service.
- No Git server from the folder of a person. One that runs already is a Git service of theirs, over an address ([0087](0087-a-git-service-is-a-connector.md)).
- No end for the container of a server whose connector is no part of the image any more: nobody knows its name then. Whoever builds an image without it first chooses nobody, and Agenity ends it.

## Where it lies

| What | Where |
|---|---|
| The questions | `internal/gitserver/gitserver.go` |
| The one that comes along | `connectors/gitea/server/`, its place in the list `connectors/gitea/connector.yaml` |
| What is the same for all, and the choice | `internal/runtime/built_in_git.go`, `internal/runtimehttp/connector_does.go`, `web/src/components/connectors/Job.svelte` |
| The files of all connectors, for the image | `connectors/folders.go`, written by `go generate ./connectors`: without any connector there is nothing to embed, and Agenity builds and starts all the same |
| The proof | `internal/runtime/built_in_git_today_test.go`, `internal/runtime/anygit/` (two made-up servers), `internal/connectors/names_test.go`, `scripts/without-providers.sh`, `web/tests/git-server.spec.ts` |

Older records name the files of before. Those of `internal/runtime` lie in `connectors/gitea/server/` now: `embedded_gitea.go` is `container.go`, `gitea_program.go` is `program.go`, `gitea_logins.go` is `logins.go`, `gitea_own.go` is `own.go`, and
`from_before_gitea.go` is `before.go`.
