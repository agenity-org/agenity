# 0058: A browser for the checks

- Status: accepted, 31 December 2026. Amended by [0104](0104-the-browser-for-tests-is-a-connector.md): whose browser it is, is a choice, and Playwright is a connector
- Patterns: fetch once, by the lock file, and share read-only; the supervisor does the dangerous call itself (broker); least privilege; bulkhead (each step its own display)
- Builds on: [0030](0030-each-push-is-checked-in-a-round.md) (the round and its walls), [0039](0039-each-round-has-a-box-of-its-own.md) (a round in a container)

## The problem

A project whose tests drive a browser had no green round. There was no browser, no display for one with a window, and beside Agenity the walls refused
every Unix socket, so Chromium ended at once. Extensions of a browser are tested in a window, with a full Chromium.

## The decision

This is built for **Playwright with Chromium**, for rounds beside Agenity and for those in a container of their own. What is missing stands at the end.

**1. The lock file names the version, and Agenity fetches it.** A round looks into the lock files of npm, pnpm, yarn and bun for `playwright-core`. Agenity fetches
the package of that version, reads out of it which Chromium belongs to it and where it lies, and fetches that. The program in the package is read and
never run. The code of a change never needs a way to those hosts, one of which (`storage.googleapis.com`) holds the files of anybody.

| From | What | What is looked at |
|---|---|---|
| `registry.npmjs.org` | The package `playwright-core`, 3 MB | The sha512 that the registry names for it |
| `storage.googleapis.com` (Chrome for Testing) | Chromium, and the small one without a window | TLS, the size, and the md5 of the store |
| `playwright.download.prss.microsoft.com` | ffmpeg; Chromium too for older versions and for arm64 | TLS and the size. It publishes no sum |

So what is trusted for the browser itself is the sign of the host in TLS: Playwright trusts no more than that. A sum of our own would have to be noted by hand for
each version. When an address sends on, only to these places and to `cdn.playwright.dev`, which is asked where the first one fails.

**2. It is fetched once and kept.** It lies in the state folder under `browsers/playwright-<version>-<processor>`, and a round can only read it. For Playwright 1.66: 358 MB to fetch, 724 MB on the disk.
One serves all projects that name the same version. What no round has wanted for 30 days goes when the next one is fetched.
Before that Agenity looks whether the disk has room for three times what the servers say, and 1 GB more. When it has not, what nobody has wanted since yesterday goes. When that is not enough, nothing is written, and the check says how much is free and what helps. A round that waits for it has its own time for that. Playwright finds it by
`PLAYWRIGHT_BROWSERS_PATH`, and `PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1` lets a `playwright install` of the project end at once.

A box of its own ([0039](0039-each-round-has-a-box-of-its-own.md)) gets a copy over the line to Agenity, packed as the tools of the main branch are, before anything of the change runs. It is unpacked beside the files of the change, and a
step can only read it. So a cluster needs no way to those hosts either. The copy counts as what the box writes: 724 MB of its 10 GB.

**3. Libraries, letters and the display come from the image** of whatever Agenity runs in: they belong to the system and need root. Chromium's libraries, Xvfb and two
families of letters are 67 MB packed and 227 MB unpacked on Ubuntu 22.04. More than half of that is what Xvfb draws with. The image of the agents has them, in which a box runs, and so has Agenity's own.

**4. Each check and each walk gets a display of its own**, when the project names Playwright. Xvfb runs in a second box, with a key that only this step has, listens on no port, and
ends with the step. It is never the display of a person.
The new tests that run alone ([0049](0049-no-agent-weakens-its-own-judge.md), 4) get one too: without it a browser test is red whatever the program does, and would count as one that notices a fault.

**5. Sockets between the programs of one box work, and none leads out.** Chromium needs one for itself and one to the display. The filter hands `socket`, `bind`, `listen` and
`connect` to the half of the box that has no foreign code in it (seccomp user notification, Linux 5.14). For a Unix socket that half does the call itself:

- The program first gets an end of a pair, which the kernel connects to nothing. At `listen` or `connect` the real socket takes its place, under the same number.
- Listening: only in folders of the box, by a thread with the same walls as the box.
- Connecting: only to a socket that this box has opened itself, known by its file and not by its name, and to its display.
- Sockets without a file stay shut. Sockets for datagrams stay shut.

That half forgets what the programs have closed, and one box has at most 65,536 of them open at once.

The program never holds a Unix socket that could still be connected. So a second thread that swaps a name or a number at the right moment gains nothing. Where the system cannot do this, all Unix sockets are refused as before.

**6. Chromium's own sandbox is off in there.** Playwright starts it so. The sandbox keeps a foreign page from the account that opens it. Here the change itself already runs with the same rights
as the browser, and the walls of the box hold both: no secrets, no files but its own, thrown away at the end. The box is not opened for it: user namespaces would give the
code of a change a much larger part of the kernel.

**7. A browser that cannot be had is not a red round.** When the step fails and says that its browser, a library or the display is missing, nobody knows whether the change is good. The round says so, with
the reason and what helps, and tries again. A change can print those words too; it gains nothing, because it is not green then. When the tests want Firefox or WebKit, the round is red and says that Agenity has Chromium.

**8. Whoever works in the folder of a project has the same browser.** `agenity mise run walk` and `agenity mise x -- <any command>` bring it, and a display where there is none. An agent beside Agenity
reads what the rounds have fetched; what it fetches itself goes into its own cache, so it changes nothing that a round trusts. Its briefing says so in one sentence.

## What was decided against

- **The box fetches it itself.** Every project would need `storage.googleapis.com` open, and each round would fetch 358 MB.
- **A browser in the image.** Playwright drives exactly one version. Each project has another one, and 724 MB for all who need none.
- **Looking at the name and then letting the kernel connect.** Between the two a second thread puts another name there.
- **A folder of the computer mounted into the box:** a cluster has none, and the box would hold a piece of the state of Agenity.
- **`pidfd_getfd`,** to work on the program's own socket: the usual filter of a Pod refuses it.
- **Landlock alone:** it knows connecting to a socket file only from version 9 on.
- **A display over TCP:** Xvfb would listen on all addresses.

## The cost

An answer to `socket`, `bind`, `listen` or `connect` goes through a second process, also for TCP. A page with a window took up to 780 MB of memory in a check, and 43 seconds for 52 tests.

## Not built yet

- Puppeteer and Cypress. Each is a connector of its own since [0104](0104-the-browser-for-tests-is-a-connector.md): another name in the lock file, another list of addresses, another variable. Puppeteer does not switch the sandbox of Chromium off by itself.
- Firefox and WebKit.
