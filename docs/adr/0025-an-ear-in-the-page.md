# 0025: An ear in the page

- Status: accepted, 30 December 2026
- Patterns: configuration as data (registers); ports and adapters (who writes down a sentence: a service, or the page itself); a store
  addressed by content, filled once for all who ask (single flight); graceful degradation

## The problem

Who wants to talk without sending their voice to somebody had one choice, the private voice of [0006](0006-voices-to-choose-from.md). It runs
in a container with up to 2 GB of memory, and not every Agenity can start one. The browser's own ear needs nothing, but some browsers send
the sound to their maker, and Firefox has none.

## The decision

**1. One more entry in the list of voices, "This device".** It only listens. Who reads out stays as it was. What is chosen when nobody has
chosen does not change.

**2. The program is TinyASR,** a small open model that turns speech into text on a normal processor. It runs in a Web Worker of the page, on one
thread. The page finds where a sentence begins and ends as before (`web/src/lib/speech.js`); only who writes it down is another one
(`web/src/lib/ear/`; the program is a connector since [0102](0102-small-tools-and-addresses-are-connectors.md)). So the pause, another microphone, stop, and what is said without a microphone are the same as with a service. What
is new: the words stand there while the person speaks.

**3. The page asks nobody but its Agenity.** The program is part of the page, in two files of 0.9 MB: one with relaxed SIMD, and a plain
one for browsers without that. A browser keeps to the first when it can. The model of a language (31 to 39 MB) and the file that finds
speech (2 MB) are fetched by the daemon from their makers when a person chooses this voice, and when they speak another language
(`internal/runtime/voice_files.go`). The register names the address, with the revision in it, and for each file its length and its SHA-256.
The daemon keeps them in `ear/` of its state folder, the browser in its own store.

**4. It is chosen only once it works.** The page fetches the files and starts the program before it tells the daemon the choice. When
that fails, one sentence says why, and the voice from before goes on. When it fails later, the browser listens for a minute, as with every voice.

## Measured

On 30 December 2026, in Chromium 151 on one thread of a server (Xeon 8488C, which others used too), with 60 recordings for each language from the
test set of FLEURS (CC BY 4.0). We count "20%" for "20 percent" as wrong; how the makers count, we do not know. The numbers are for the file with
relaxed SIMD.

| | English | Turkish |
|---|---|---|
| Wrong words in 100, by the makers | 7.8 | 7.5 |
| Wrong words in 100, the whole recording at once | 8.6 | 9.4 |
| Wrong words in 100, while somebody speaks | 9.1 | 9.4 |
| The whole recording, faster than it lasts | 17 times | 10 times |
| First words after somebody begins | 0.6 s | 0.3 s |
| The last words after the end of the sound is known | 0.2 s | 0.2 s |
| The browser fetches, once | 35 MB | 33 MB |

The program takes about 90 MB of memory with one language. Only one is there at a time, and it goes five minutes after its last use. A
wider search was better in English (7.9) and worse in Turkish (10.0), where it lost half a sentence: it is off. The other languages in the
list are those for which the makers count at most 12 wrong words in 100. We looked only whether their files load.
The plain file is half as fast: 12 recordings for each language went 8 and 5 times faster than they last, the first words came after 0.8 and
0.4 s, and the last ones after 0.4 s.
A phone or an old computer is slower than this server; that is not measured. The program then leaves out words in between, not the end.
Firefox and Safari should have all that it needs, but we tried it in Chromium only. A browser that lacks something says so before the choice counts.

## Licence

TinyASR and its models: Apache-2.0, in its repository, on the page of the models and by the word of its author, since 29 December 2026; it was GPL-3
before. Four of the commits before that came from three others, and that they agreed is written nowhere. Two of these are for another kind of processor and
not in our file. Inside is only the standard library of Rust (MIT or Apache-2.0). Silero VAD, which finds speech: MIT. The models learned mainly
from YODAS (CC BY 3.0). The licence and the names are in `connectors/tinyasr/licences/` and in `THIRD_PARTY_NOTICES`.

We take the files that the makers built and pin their sums in a test. Our build has no Rust for WebAssembly, and nobody outside can build
exactly the same ones, as they used a version of Rust of that night. So we trust them that it is what the source says. What limits that: the
program can call nothing but a clock (a test looks), so it can read and send nothing.

## Who could do what (STRIDE)

| | |
|---|---|
| Spoofing | Somebody plays the source: HTTPS, and a file with another sum is thrown away. The source may send on to its own store, only over HTTPS |
| Tampering | The sum stands in the register, which comes with the program. Who can write the register of an installation could already name any service. A model is data for a program that can only compute |
| Repudiation | Nothing is decided here |
| Information | The makers' host sees the address of the Agenity and which language it fetches. It gets no sound, no word, no name and no sign-in. The sound does not leave the browser |
| Denial of service | Only a signed-in page may ask, and only for sums that the register names. A file is fetched once, one after the other, never longer than its length says. A failure ends that fetch only, and files that no entry names any more are removed |
| Elevation | The Content-Security-Policy stays as it is: it limits only who may show the page in a frame. If scripts are limited one day, this needs `'wasm-unsafe-eval'` and nothing more |

## Not taken

- **More threads.** They need a page that is cut off from others (COOP and COEP), and that would break what is shown inside it. One is fast enough.
- **The page fetches from the makers itself.** Then they would see each person, and a company without a way out could not bring the files in one place.
- **A program beside the daemon.** That is the private voice, and it needs a container.

## What follows

- An installation without a way out can put the files on a server of its own: an entry `device` in its register, with another `from`.
- The phone app listens with the ear of the phone and does not use this.
- A new version of the models is a change of the register: the revision, the lengths and the sums.
