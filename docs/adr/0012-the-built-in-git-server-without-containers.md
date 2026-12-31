# 0012: The built-in Git server is a program where there are no containers

- Status: accepted, 28 December 2026
- Patterns: sidecar process with a supervisor; one adapter behind the seam that was there; least exposure (the loopback address only)

## The problem

Agenity needs a Git server: it keeps the code, the tickets and the board. With `scripts/start.sh` it brings one, a Gitea in a container.
In a Pod it can start no container, so the setup offered none there, and said nothing about it. A person without a Git account elsewhere
could not begin.

## The decision

**1. The same Gitea, as a program.** Where agents run without containers and the program `gitea` is on the path, Agenity starts it for
itself. Everything above that stays as it was: it is the account "The built-in Git server", connected already. Without the program the
setup offers what it offered before.

**2. Only this machine reaches it.** It listens on 127.0.0.1, and shows nothing without the token. Registration, SSH, packages, actions and sign-in for other programs are off.

**3. It starts when somebody wants it.** The first project on it starts it, or the end of the setup when it is the account for new projects.
Who works with GitHub alone never has it in memory. It ends with Agenity, comes back with it, and is started again when it breaks down.
On a small computer, and with new tables after an update, its first answer can take minutes. Nobody ends it for that: whoever needs it waits two minutes at most and reads that it is still starting. Only one that has said
nothing for an hour is started again.

**4. A token, no password.** Gitea makes the password of the account up, and nobody reads it. Agenity makes itself a token and keeps it in
a file that only its own user can read. Without containers all agents are that user, as with everything else that lies there.

**5. What it keeps is apart from that of the container.** Both lay their files out in different ways, and a newer Gitea changes its tables
for good. So the program has a folder of its own, `built-in-git/`, and nothing is moved from one to the other.

## What follows

- An image for a Pod brings the program, about 120 MB. Its version is that of the image; a newer one changes the tables at its next start.
- One replica. The state folder has a single writer already.
- A backup of the state folder has the projects in it. Who wants them elsewhere pushes them to another account.
- Its pages cannot be opened from another computer. The Board shows the tickets, and Changes the code.
