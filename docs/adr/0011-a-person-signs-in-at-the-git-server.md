# 0011: A person signs in at the Git server, and git asks for the token

- Status: accepted, 28 December 2026
- Patterns: OAuth 2 authorization code with PKCE; confidential client; refresh token rotation, stored before it is used; single flight;
  credential helper; least privilege

## The problem

A person connects a Git account with a token that they make by hand: a page of settings, a choice of rights, a word to copy. It is the
longest step of the setup, and the token lives for months. Where the installation brings its Git server, that server knows the person
already. But a token from a sign-in ends after an hour or two, and an agent works for days. Agenity gives each agent its token in its
environment at the start, and nothing can change an environment later.

## The decision

**1. The client belongs to the installation.** Its entry of `kind: git` names `client_id` (or `client_id_file`: Gitea makes the ID up), and
`client_secret_file` for a confidential client. The files are read at each use; the page never hears of it. This is for Gitea and GitLab. A token stays possible everywhere.

**2. There is one way back,** `<public address>/api/v1/git-accounts/callback`. The public address is a setting, `--public-url`. No header
of a request can say it, because a stranger can write those. Without the setting the page offers the token only.

**3. The code in the address of the browser is worth nothing alone.** The exchange needs a verifier that never leaves the daemon (PKCE,
S256, always). `state` has to be that of the browser which began, known by a cookie, once, within ten minutes. The answer is always a
redirect to the page, at an address without the code that says in one word how it was. No address of a request is ever used for it.

**4. One function gives the token** (`Fresh` in `internal/runtime/git_signin.go`), for the clone, the Board, new repositories, the git of
agents elsewhere and the helper below. It renews a token with less than five minutes left. One renewal runs at a time for an account, all
others wait for it: many servers accept a refresh token once only. The new pair is on the disk before anybody uses it.

**5. A refusal and a fault are not the same.** When the server refuses the renewal, the account says "Sign-in ended" and asks for a new
sign-in, the Board says so, and agents read it in the words of git. When the server does not answer, nothing changes, and the next one
who needs the token tries again.

**6. An agent has no token of such an account.** In its clone git runs `agenity git-login` (gitcredentials(7)), which asks the daemon on
the port of the tools with the credential of the agent. The daemon looks up the project that this agent works in and answers with the
account of that project only, for its server only. After a new sign-in an agent that runs goes on, without a start.

**7. The list on the disk only gets more fields.** An earlier version of Agenity reads such an account as one with a token, until the
token ends.

## What follows

- Register a **confidential** client. Gitea 1.21 to 1.23 stores no challenge at the first consent of a person, so PKCE protects nothing
  there; the secret does. Gitea 28.5 checks it.
- Register **one client for each Agenity**, with one redirect address. The secret protects a code only from those who do not have it: with a
  client that several share, a code that was never used opens the account of its person in another Agenity. And a server that takes each
  refresh token once can end the sign-in of a person in one when they sign in at the next.
- A public client is only for an installation that brings one Git server. With two, a dishonest one could get the code of the other.
- A project whose account is one of a sign-in keeps it. A token in an address of its clone is taken out and not stored: it is mostly an
  earlier one of the same account, which an agent wrote there.
- We ask Gitea for `read:organization write:issue write:repository write:user` and GitLab for `api write_repository`: code, issues, pull
  requests, new repositories, who the person is. Gitea before 1.23 knows no scopes for this and gives all that the person may do. Another
  list needs a new consent of everybody.
- Commands such as `gh` or `tea`, which read a token from their environment, find none for such an account.
- An agent can ask for the token of its project and read it, as it could read one in its environment. It is good for an hour or two.
- The program of an agent's image has to know `git-login`. With an older image git says that it does not.
- GitLab ends the old token when it gives a new one, so a push under way at that moment can fail once.
- When the answer to a renewal is lost on its way, or the disk is full just then, a server that accepts a refresh token once can refuse
  the next one. Then the person signs in again. There is no way around it for a client.
- Removing the account in Agenity forgets the tokens and does not end the consent at the server. The person does that there.

## Sources

- [RFC 6749](https://www.rfc-editor.org/rfc/rfc6749), [RFC 7636](https://www.rfc-editor.org/rfc/rfc7636) (PKCE), [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700) (security of OAuth 2)
- [Gitea as an OAuth2 provider](https://docs.gitea.com/development/oauth2-provider), and its source at 1.21.11, 1.22.6 and 1.23.8
- [GitLab as an OAuth 2.0 provider](https://docs.gitlab.com/api/oauth2/), [gitcredentials(7)](https://git-scm.com/docs/gitcredentials)
