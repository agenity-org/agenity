# 0005: Only Claude Code signs in to Claude

- Status: accepted, 28 December 2026
- Patterns: single writer; least knowledge (the daemon holds no sign-in); least privilege (a command gets the one folder it needs); bulkhead
  (one folder for each account); feature detection

## The problem

A sign-in for Claude is an access token that lives for hours and a refresh token that works once. Agenity kept such sign-ins in its vault,
renewed them every five minutes and gave each agent in a container a copy without the refresh token. For that it took part in a
conversation that belongs to two others, Claude Code and Anthropic: it read the link out of a terminal, typed the code, read the file,
and asked Anthropic's sign-in service itself. Each change of theirs could break it, two renewers could end a sign-in for all agents, and a
person had to trust Agenity with the key to their subscription. Without containers all agents had to use one account.

## The decision

**1. A person signs in in a window that shows `claude auth login`,** the command of Claude Code, and nothing else. It is the terminal that
the page has for agents. When the command ends, the window closes. There is no shell behind it.

**2. Agenity never reads, copies, stores or renews a sign-in.** It asks Claude Code who is signed in (`claude auth status`) and looks at
the date of the file to know when to ask again. A test fails when the daemon opens the file.

**3. Each account is one folder. All agents on it use that folder, writable,** and Claude Code renews the sign-in there, as it does for
several terminals on one computer. The folder is shared and never the file alone, because nobody promises that a renewal writes into the
same file.

**4. Apart from the sign-in an agent shares nothing.** Its settings, conversations and history lie in a folder of its own. The variable
`CLAUDE_SECURESTORAGE_CONFIG_DIR` makes that possible. Anthropic does not document it, so Agenity tries it once, with a made-up sign-in in
an empty folder. When it does not work, the agents share the whole folder of their account, and the output says so.

Claude Code's own commands on an account (`auth login`, `auth status`, `auth logout`) are run the same way: with empty settings, which are
removed afterwards, and with nothing of the account but the folder of the sign-in. That folder is a real one, or no command and no agent
gets it. One window at a time signs in to an account.

**5. An agent stays on its account.** When that needs a new sign-in, the agent waits. It does not go over to another subscription by
itself: whose plan pays is the choice of a person.

## What follows

- An agent can read the whole sign-in of its account. Before, one in a container had only a token for some hours. Who does not trust what
  an agent works on connects an account of its own for it, and sets that one to "only what I start on it" ([0010](0010-a-shift-hands-over-by-ticket-and-note.md),
  point 7). Without that it is one of the pool, and other agents come to it with a shift. Removing the account ends it.
- The mail address of an account is the one of the last sign-in in the window. Claude Code keeps it with the settings and not with the sign-in,
  so Agenity asks once, right after the window, and notes it. Whatever changes the sign-in otherwise does not change the address on the page.
- Whoever comes from an earlier version signs in once more for each account. The old entry in the vault is removed then.
- `scripts/start.sh` does not use the sign-in of the person's own Claude Code any more. It would need a copy, and a copy and the original end
  each other. Without containers it can be used, where it lies, as the account "This computer".
- `claude auth logout` with a made-up sign-in removes the file from the folder of the account, so Claude Code also writes there. Whether a
  renewal replaces the file was not seen, and does not matter.

Sources: [Claude Code, authentication](https://code.claude.com/docs/en/authentication); tried with Claude Code 2.1.358.
