# 0055: The tools of the agents are an image of their own

- Status: accepted, 31 December 2026
- Patterns: immutable base image; content-addressed name (the name is the sum of what it is made from); cache by layer, ordered by how often a thing changes; make once, look it up after that
- Builds on: [0007](0007-agents-call-home.md) (agents on another computer), [0039](0039-each-round-has-a-box-of-its-own.md) (a round of checks in the same image)

## The problem

After each version of Agenity the first helper on a computer waited seven to nine minutes for its image, 4.7 GB unpacked. Agenity's program was
copied in near the beginning of `Dockerfile.agent`, and everything large was installed after it. So each version made every layer anew. The
computers of the releases keep no layers either, so the order alone would not have helped: the same steps, run a second time, give other layers.

## The decision

**1. Two parts in one file.** `Dockerfile.agent` has a part `tools` (the system, node, mise, the programs of others, the user and its folders)
and on top of it Agenity's program and three scripts, 18 MB packed. Whoever builds from the source gets both with the one command
as before, with podman or docker, and needs no image of ours.

**2. At the registry the tools are an image with the name of their content.** It is `tools-<month>-<sum of the text>-<processor>`, in the package of the
agents' image. `scripts/agent-image.sh` cuts the text out, looks the name up, and builds only where it is not there. It builds from the text
alone, without any folder, so nothing can be in it that the name does not cover. The image of the agents is then built on it by digest. After the push
the script compares the layers at the registry: the image has to begin with those of the tools. If not, main is red.

**3. What changes most often stands last.** claude-code, codex and opencode change every few days, the system does not. A build takes over the steps
that did not change from the last tools of the same month, as the same layers. So a new claude-code brings itself and not the rest.

**4. The month is in the name.** That is how the system gets its repairs. The workflow `agent-tools` makes the tools on the first of each month, and
whenever somebody starts it; the first release of a month makes them when it did not run. The trade: once a month a computer fetches
everything again, and between two of them a repair of the system can be a month old. Until now each version had them. When one cannot wait, somebody starts the
workflow and releases a version. What has no fixed version (node 22, aider) is that of the day on which the tools were made.

**5. mise comes by its checksum, not by Agenity's program.** The program fetched it, and so it had to be there first. Now the recipe names the version
and the sums, and a test compares them with those in `internal/delivery/mise.go`.

**6. The tools are signed.** A release now takes over what lies at the registry. So it takes only what a workflow of this repository has signed on
main or for a version; write access to the package alone is not enough.

## What was decided against

- **Only another order of the steps.** Without kept layers each release would still make all of them anew.
- **A cache of the build service.** It is emptied when it is full or a week old, and then every computer fetches everything again, on a day that nobody chose.
- **A recipe of its own for the tools**, or an address of our registry in `Dockerfile.agent`. Whoever builds would need two commands, or our registry.
- **A number that somebody raises by hand.** It is forgotten once, and then the old tools go on without a word.
- **To take "no answer" for "not there".** Only the registry's own word that it does not know the name leads to new tools. After any other trouble the release stops and can be started again.
- **The same for Agenity's own image** (`Containerfile`). Its order is right already, it is much smaller, and one computer fetches it, not each. It is
  reached from outside and looked through for known faults at each release, so it keeps the repairs of the day.

## What it does not do

The first version made this way, and the first of each month, take as long as before. When Ubuntu gives out a new base image and a tool changes
in the same month, everything is made anew too. Nothing is fetched ahead of the first agent.
