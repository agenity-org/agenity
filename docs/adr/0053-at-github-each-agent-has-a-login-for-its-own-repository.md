# 0053: At GitHub each agent has a login for its own repository, for an hour

- Status: accepted, 31 December 2026. Built and tried with a stand-in for GitHub, not with the real one: "What only the real GitHub shows" says what is open. Corrected the same day, after a second reader had tried to refute it: points 4 to 7, 10 and 11, "Who wrote it", "What follows". It builds on
  [0011](0011-a-person-signs-in-at-the-git-server.md) (git asks the daemon) and does at GitHub what [0043](0043-each-project-has-a-login-of-its-own.md) does at the built-in server
- Patterns: a credential broker with a new source behind it (ports and adapters: the port is "a login for this repository, for this work"); short-lived tokens made when they are needed, one
  request at a time for each (single flight); least privilege for each repository and each kind of work; no confused deputy: Agenity looks up in its own list of which repository a clone is;
  separation of duties between who works and who judges; ownership at the resource; fail closed, with the reason; change over by expand and contract

## The problem

A person connected GitHub with a classic token that they made by hand. GitHub gives such a token the rights for all that the person may do, in every repository of every organization, without an end. An agent
needs one repository, for the hour in which it works. Whoever brings the products of several companies into one Agenity wants that difference held by GitHub itself.

## The decision

**1. A GitHub App that belongs to the person or to their organization, made with GitHub's manifest flow.** Agenity's page sends what the App shall be, the person says "Create" at GitHub, and the browser comes back
with a code. Agenity changes the code into the App's number and private key, and leads on to where the person chooses the repositories. Nobody copies a key. It needs no address that GitHub could reach: the browser
carries the code, and Agenity asks. So the App has no webhook.

**2. Each account has an App of its own, a private one.** GitHub installs a private App only on the account that owns it. With one public App for all, any stranger could install it, and their repositories would
stand among those of the person; and one key would open every organization. The price is one more "Create" for each organization.

**3. Agenity asks for these rights, and passes on fewer.**

| Right | Agenity | An agent | For |
|---|---|---|---|
| Code (`contents`) | write | write | branches; a merge |
| Pull requests, tickets (`pull_requests`, `issues`) | write | write | |
| What came out of builds (`checks`, `actions`) | read | read | to see why something is red |
| The state at a commit (`statuses`) | write | read | "Agenity: check" is Agenity's word alone |
| What GitHub runs by itself (`workflows`) | write | none, until the person allows it | a workflow gets the secrets of the repository, so whoever writes one can read them. Agenity needs it to merge a change of a person that has one |

Not asked for: administration, organizations, members, packages, secrets. So whoever administers a repository can install the App without the owner of the organization, as GitHub allows it for such an App.

**4. A login is for one repository, for one kind of work, and for an hour at most.** Git asks for it as in 0011: the daemon knows the agent and the clone, and finds the repository in its own list. It asks GitHub for a token
with the number of that one repository and the rights above, looks whether the answer names this one and no other, and hands it on. It keeps the token in its memory until ten minutes before its end; then the next one who asks
gets a new one. Tokens are in no file and in no environment. A tool that is not git asks with `agenity git-login token`, which prints the login alone: `GH_TOKEN=$(agenity git-login token) gh pr list`. A repository goes by its number, so another one that gets the name later is not meant.
**With which login a project works is a property of the project as it is now:** of the account that its clone is bound to (`internal/runtime/account_now.go`). It does not hang on who asks, on what an agent began with, on what a person has picked for one agent, or on what else lies in this Agenity.
When that login fails, whoever asks reads why, and gets no wider one instead. Nothing else that signs in at GitHub goes to the agents of a project of an App: no key that a person keeps for all agents, and no `GITHUB_TOKEN` of the environment in which Agenity was started, also when `AGENITY_AGENT_ENV` names it. Its name tells, or how the value begins; an old token of a company's own GitHub server under a name of its own tells neither. The key of an agent's model stays, and that of GitHub Copilot is such a token: it comes from the accounts here, and in such a project no more from the environment of Agenity. In a folder that Agenity did not clone, nobody knows who wrote the address into it, so an agent there has no login of an App.
A helper has the repository of the agent that started it.
What Agenity itself reads for a project (a round of checks, the tickets, the Board, the memory) goes with the login of an agent; what a person does on the Board, the state at a commit and a merge go with Agenity's.

**5. The private key stays in a file of its own,** encrypted as the tokens of the other Git accounts are, readable for the user of Agenity alone. It is not in the list of keys from which the environment of an agent is made, so that no setting there
can give it to one. No answer of Agenity has it, and no log. The key for the encryption lies in the same folder, as for all that Agenity keeps: whoever has the whole folder has the App. Then the person takes the key back at GitHub.
**Where agents have no container of their own, each of them can do that:** it runs as the same user, so it can read the folder, and with the key it has all repositories that the App reaches. The page says so before it leads to GitHub. What Agenity does there: its memory, its environment and its open files are closed to the
other programs of the user (`PR_SET_DUMPABLE`, on Linux), and the kernel writes no core dump of it. The files stay open. Landlock is no way: it can only allow, so to hide one folder in the home of a person it would have to forbid them every new file directly in it, and `sudo`. A user namespace of the agent's own breaks `sudo` too, and any
other program of the user leads around it. So the wall is a container for each agent, and there the state folder is not mounted.

**6. The browser that began is the one that comes back, and so is the person.** A cookie, a secret word (`state`), once, within the hour that GitHub gives. Two windows are two beginnings. What has begun is on the disk (`git-apps-begun.json`: sums of the cookie and of the word, the code encrypted), so a restart loses none.
Agenity looks on the way back whether who began is still here and whether the browser shows the sign-in of somebody else; then it makes no App, and what has begun waits for its owner. It sees that only where the browser shows a sign-in by itself, as behind the sign-in of a company; with Agenity's own token nothing of it comes along from GitHub, so there the App belongs to who began, whoever sits at the browser then. Whoever is taken out has begun nothing any more. The address to come back to is the one in the browser of the person who began: the page says it in `Origin`,
which a browser writes itself, and Agenity has already looked whether it is its own (a request of another page is refused). The code is good once and is used at once. When GitHub does not answer just then, Agenity keeps the code and the page offers "Try again",
so an App that Agenity does not know is left at GitHub only when Agenity stops in the moment between GitHub's answer and the disk.

**7. Moving over.** When an App reaches the repository of a project that works with a token of the same server, and may do there all that the agents of a project need, the project gets the App's login, once such a login has been made for it. What the App does not reach stays with the token and is named on the page. A repository on which agents work on other computers alone goes over in the same way, and stays with the App too when that fails. The commits keep the name that they
had. When nothing needs the token any more the page says so, with the way to end it at GitHub. When the App is taken out, a project that had moved goes back to its token, if that is still there.
An App that GitHub does not know any more makes way when the person connects the same owner again, and its projects go on with the new one. The new one takes over the numbers of the repositories, so a repository that has the name of a renamed one is not meant, and what the person said about workflows.
An agent that runs meanwhile keeps the token in its environment until it starts again. The page names these agents, helpers too, by what is in their environment and not by how it came there, and offers the end of the token only when there is none.
**The way back to the version before works:** the list of projects keeps the token from before where that version reads it, and the App beside it (`savedProject` in `internal/runtime/git_accounts.go`). The rehearsal of an update has this case (`TestAProjectAtGitHubGoesThroughAnUpdateAndBack`, with the program of 0.36.0). A project that never had a token has none there either:
a person connects one in that version.

**8. Where nobody can make an App:** a token of GitHub's fine-grained kind, for chosen repositories. The page opens GitHub's form with the rights filled in and says what the token reaches. A classic token that is there goes on. The page says beside it, once, that there is something better.

**9. Trouble is told apart,** each with a sentence and a link to the page that helps:

| What | How Agenity knows |
|---|---|
| The App was deleted, or its key was taken back | GitHub does not know the App (401 or 404 to its own signature, with the right time) |
| It is not installed yet, or was taken out | No installation in its list |
| The installation is suspended | `suspended_at`, or 403 at a token |
| New rights wait for a yes | The installation has fewer rights than the App. What does not need them goes on |
| The App itself has fewer rights than Agenity needs | `GET /app` |
| A repository was taken away | It is not in the list of the installation, or 422 at a token |
| The limit of questions is reached | 403 or 429 with `x-ratelimit-remaining: 0` or `retry-after`. Agenity asks nothing more until then |
| GitHub does not answer | No answer, or 5xx. Tokens that are there go on until their end |
| The clock of the computer is wrong | The time in GitHub's answer. Agenity signs with GitHub's time, so it goes on working, and the page says by how much the clock is off |

**10. An App belongs to the person who connected it.** Only they see it, begin projects with it, change what agents may do with it and take it out, as with every other account at a Git server ([0062](0062-a-project-belongs-to-people.md), 5). The page of a project says whose account its repository was opened with. An App takes over (point 7) only projects that work with a token of the same person.
Whoever takes a person out reads what that person has connected and which projects live from it, and says for each whether it stays. When the Apps of two people reach one repository, its project stays with the one that it has, so nobody changes with their own App what the agents of the other may do: whoever wants the other one has the first taken out. Without a word the App of an organization stays and then belongs to the first person, and the one of the person's own account goes. Tokens are for all as before: anybody can take one out.

**11. Agenity looks at the main branch itself.** Where a check of a project was green once, each commit that comes to the main branch without a green one is said once to the person: who, what, and how to take it back (`internal/delivery/main_branch.go`). The check of the commit itself has the last word. Where it has none, green counts for exactly the same files, so a squashed change
has passed when its branch had, and for what it merges, when the merge has the files that git makes of the two by itself (`git merge-tree`, from git 2.38 on; with an older one the person hears of such a merge). It says it after the fact and takes nothing back. It is for the places where GitHub has no rule, see below.

## Who wrote it

Commits have the name of the person whose work it is: of the token that this person had connected at that server, also after it was ended, or else the name that they have in Agenity, with no address of theirs, because nobody has said that it may be published. In one clone the agents of several people each have theirs, in a file in their own home that the clone includes. Without
containers there is one home, so there the last agent that started gives the name. Pull requests, comments and states come from the App: `agenity-…[bot]`. What that does to the rules of a repository:

- **A person can approve now what their agents offer.** GitHub lets nobody approve their own pull request, and until now it was that of the person.
- **"Only people may approve" is no rule of GitHub.** An agent may write a review, because reviews belong to pull requests. For its own pull requests it is no approval. Whether the approval of an App counts for the pull request of a person GitHub does not say (people report that it does). Who
  wants to be sure asks for a review from code owners and names people there.
- **A required check can ask for its source.** With a ruleset that requires "Agenity: check" *from this App*, a state that anybody else writes does not count. An agent cannot write one, so it cannot merge or push what is red.
- **Without such a rule a red check stops nobody.** GitHub has one right (`contents`) for a push, a merge, a release, a tag and the end of a branch, so an agent can do all of these although a check is red. With `pull_requests` it can also approve the pull request of somebody else and take back the review of a person who asked for changes. "What decides whether a change goes in, only Agenity can say" holds with the rule and not without it. Agenity cannot make the rule by itself, because
  that needs the right to administer. The page says it in two sentences and leads to the rules of each project.
- **Not every repository can have a rule.** For a private repository GitHub has them from its Pro and Team plans on, and none on the free one. There point 11 is all there is: the person hears of it, after it has happened.
- **`workflows` keeps an agent from the files of the workflows, not from the secrets.** A workflow calls scripts of the repository, and an agent may change those. So a secret of a repository whose workflows run on branches is safe from no agent. An environment at GitHub that waits for a person's yes is what holds it.
- **"Signed commits only" refuses the commits of agents, as before.** They come with git and are not signed. GitHub signs what an App makes over the API without a name of its own, so a merge is signed.
- **Workflows run.** GitHub starts none for its own `GITHUB_TOKEN`, but for the token of an App it does. A workflow that leaves out bots by itself (`github.actor`, `user.type`) leaves these out too.
- **A push that changes a workflow is refused** until the person allows it. `agenity commands` leaves the file for GitHub's runners out there and says so.

## Other servers

The port is the same: a login for this repository, for this work, with an end. Only GitHub is built.

| Server | The same thing there | What it would cost |
|---|---|---|
| The built-in one | An account for each repository | Built: 0043 |
| GitLab | A project access token: a bot for one project, with a role and scopes, an end after a day at the earliest and 365 days at most. At gitlab.com only with Premium or Ultimate; on a server of one's own always | The sign-in of the person (0011) makes one for each project and renews it each day. Who may push where is said by the role |
| Bitbucket | A repository access token: one repository, chosen scopes | It is made by hand on a page for each repository |
| Gitea, Forgejo of somebody else | None: scopes are for kinds of work, not for repositories | An account for each repository as in 0043, which only an administrator can make |

## What we did not take

- **One App of ours for everybody.** Its private key would have to be in every Agenity, or a server of ours between all of them and GitHub.
- **The sign-in of a person with an App or an OAuth App** (a user's token). It reaches what the person reaches, and an OAuth App has no single repositories.
- **A deploy key for each repository.** It is for git alone, has no end, and gives no tickets and no pull requests.
- **To trust the number of the installation that comes back with the browser.** GitHub says itself that anybody can write it. Agenity asks GitHub for the list.
- **Two Apps, one for agents and one for the judge.** GitHub could then keep a merge for Agenity alone. It would double the clicks. A required check from its source holds what is red without it.
- **To let the daemon push for agents here** as it does for those on other computers. Nobody would hold a token at all then, but `git` in a shell, large files and every tool with an API would need a way of their own.
- **The key in the list of keys (`vault.json`).** Entries there are made to be given to agents.
- **The right to administer, to make repositories.** With it only owners could install the App, and its key could delete a repository. A new project at GitHub is made on GitHub's page, which Agenity opens with the name filled in.

## What follows

- A private submodule, or a private package in another repository, is not reached by an agent: its login is for one repository.
- A login that somebody ended early at GitHub is not handed out again: before it gives one, Agenity asks GitHub whether it still goes, every ten seconds at most, with a question that counts against no limit.
- When an App is suspended, or its installation is gone, the projects at it stand still until the person has put it right, also those that once had a token. The page says why.
- A clone of which Agenity has not noted the repository (from before 0.18.0) gets no login of an App before a person opens the project once more. Until then it stays with the token.
- Tokens have about 520 characters since October 2026, with dots in them. What looks for keys in texts knows that form.
- Taking the App out in Agenity ends the tokens that are out and forgets the key. The App itself is deleted at GitHub; the page leads there.
- An installation has 5,000 questions in an hour of its own, and a token costs one of the App's. What 20 projects ask for stands under "What was measured".
- The answers of GitHub to what the Board and the rounds read are kept in memory, each for the login that it was given to, 32 MB at most.

## What was measured

With the stand-ins, on 31 December 2026 (`TestQuestionsWithTwentyProjects`, `TestWhatAProjectAsksOfGitHub`), for 20 projects of one organization, which share the 5,000 questions of one installation:

| What | Questions that GitHub counts |
|---|---|
| The logins, for agents and for Agenity, however often somebody asks | 40 in 50 minutes, of the App |
| One look at which repositories there are | 5 |
| One reading of a project in which a ticket has changed | 2 (tickets, and what happened to them), and 1 in the next one; with pull requests 3. In a project with epics 1 more when one of them is different ([0067](0067-an-epic-is-a-milestone-of-the-git-server.md)): a milestone says how many of its tickets are open |
| The first reading of a project | 4: tickets, what happened to them, what was said, and the epics |
| One reading of a project at rest | 0. GitHub does not count a question to which it answers "nothing has changed", when it comes with a login |

Before, each reading cost 3. A project is read every five minutes, and every 20 seconds while somebody looks at Home and news comes in. That is 720 questions in an hour for 20 projects at rest, and up to 10,800 with Home open: more than
the 5,000. So Agenity now asks GitHub only for what is different from its last answer. With a new login it asks for all of it once, so 20 projects at rest cost some 75 in an hour. Too many it would be again if in all 20 something changed every 20 seconds.

## What only the real GitHub shows

- That GitHub takes a manifest without a webhook, and an address on `localhost` or in a private network to come back to. Its documentation asks for neither to be public; other tools do it.
- The paths of the manifest flow at a GitHub Enterprise Server. Its documentation has no others than those of github.com; Agenity takes the address of the App from the answer.
- The status and the words of each refusal in the table of point 9, above all for a deleted App and a suspended installation.
- That a merge of a change with a workflow in it needs `workflows`, and that a ruleset offers the App as the source of a check after its first state.

## Sources

All read on 31 December 2026.

- [Registering a GitHub App from a manifest](https://docs.github.com/en/apps/sharing-github-apps/registering-a-github-app-from-a-manifest): the three steps, one hour, `url` as the only field that is required, the addresses for a person and for an organization
- [Public or private](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/making-a-github-app-public-or-private): a private App "can only be installed on the account that owns the app"
- [Token of an installation](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-an-installation-access-token-for-a-github-app): `repository_ids`, `permissions`, one hour, the new form; [rolled out, about 520 characters](https://github.blog/changelog/2026-10-02-stateless-github-app-installation-tokens-rolled-out/)
- [Its signature](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-json-web-token-jwt-for-a-github-app): RS256, 60 seconds back, 10 minutes at most; [git with a token](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/authenticating-as-a-github-app-installation): `x-access-token`
- [The API of Apps](https://docs.github.com/en/rest/apps/apps), [the rights for each request](https://docs.github.com/en/rest/authentication/permissions-required-for-github-apps): a merge needs `contents`, a state `statuses`
- [The page after the installation](https://docs.github.com/en/apps/creating-github-apps/registering-a-github-app/about-the-setup-url): `installation_id` can be made up; also after a change of the repositories
- [Who may install](https://docs.github.com/en/apps/using-github-apps/installing-a-github-app-from-a-third-party), [new rights](https://docs.github.com/en/apps/maintaining-github-apps/modifying-a-github-app-registration), [suspending](https://docs.github.com/en/apps/maintaining-github-apps/suspending-a-github-app-installation)
- [Limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api): 5,000 an hour for an installation, 50 more for each repository above 20, 12,500 at most; 900 points a minute;
  [an answer 304 is not counted](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api) when the question came with a login
- [Fine-grained tokens and their form](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens): no choice of repositories in the address, one owner, "pending" until the organization agrees; [a new repository from an address](https://docs.github.com/en/repositories/creating-and-managing-repositories/creating-a-new-repository)
- [Rules](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/available-rules-for-rulesets): the source of a check; [GitHub's plans](https://docs.github.com/en/get-started/learning-about-github/githubs-plans): protected branches in private repositories stand under Pro and Team, and not under Free; [signatures of bots](https://docs.github.com/en/authentication/managing-commit-signature-verification/about-commit-signature-verification); [what starts a workflow](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/trigger-a-workflow)
- [GitLab: project access tokens](https://docs.gitlab.com/user/project/settings/project_access_tokens/), [Bitbucket: repository access tokens](https://support.atlassian.com/bitbucket-cloud/docs/repository-access-tokens/), [Gitea: scopes](https://docs.gitea.com/development/oauth2-provider)
