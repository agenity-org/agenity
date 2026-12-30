# 0006: Voices to choose from

- Status: accepted, 28 December 2026
- Patterns: configuration as data (registers); ports and adapters; supervision with bounded restarts; graceful degradation

## The problem

A person talks with their lead aloud. Until now the browser did the listening and the reading, or a speech service that the
installation had to bring. Browsers differ: Firefox cannot listen, Chrome sends the sound to its maker, and many voices sound like a
machine. A person could choose nothing, and could not switch it off.

## The decision

**1. Voice is an extra that a person chooses, or leaves out.** It is one question with few answers: no voice, the one of the
browser, and a natural one. A click counts at once; only a voice that lacks something (an account that pays, or the word that it may be
fetched) asks for that, in its own card. The rest is folded away (`suggest` in the register). Where a voice runs, and that the browser
does the half that a voice cannot do, follows from the choice. Listening and speaking can be chosen apart from each other over the API
only: on the page that question confused the first person who saw it. The page offers one mix, in the row "Listening" of the settings:
the browser listens in place of the chosen voice, for a person whom that voice does not understand. Another voice brings its own ear
again, because its card says where the words go. An account at ioGrid is connected with a click and a yes on
ioGrid's page (the device grant of RFC 8628, `internal/deviceflow`): Agenity runs on people's own computers and in Pods, where no page
could send a browser back to. As long as ioGrid does not offer that, the voice cannot be chosen, and the page says so; a field for a
key that nobody can get would be a dead end. Until somebody chooses, it is as before: the speech service of the installation, else the browser.

**2. The voices are a register** ([ADR 0002](0002-registers-instead-of-lists-in-the-code.md)), `kind: voice`. An entry says in words for
a person what the voice is good at, what it needs and what it costs, and for the daemon which model listens and which speaks, in which
languages, and in which places it can run: `browser`, `here`, `kubernetes`, `iogrid`, `service`. What a place needs on this machine, and
whether an address answers, is measured when somebody looks. What cannot be used says why in one line.

**3. One interface to all of them: OpenAI's audio API.** The daemon speaks it, adds the key and passes the sound through. So the small
models, ioGrid and a service of one's own differ in an address only, and the lead speaks with its own answers: no second model stands
between it and the person.

**4. Agenity starts a program through one small interface,** `StartProgram(place, order)` in `internal/runtime/programs.go`. The order
stands in the register: the image by its digest, its arguments, its limits and what it keeps. `here` is a container beside the agents,
with the podman or docker that they use, without rights, on a file system that it cannot write, with a key of its own, and only this
machine reaches its port. For a cluster there is only the refusal so far. At ioGrid the service is there already, and nothing is started for it; see point 8 for a card of one's own.

**5. Ready means that it has spoken and listened.** The server says that it is well before its models are there. So the daemon lets it
say one word and write that down. The door of ioGrid's service answers also while no computer there has the model, so the choice asks it for a
word too, every ten minutes at most and only while somebody looks. A program that ends is started again, four times in a row at most, then the choice says why it does not
work. After another choice it finishes the sentence that it is working on.

**6. When the chosen voice does not answer, the browser does it,** and the page says so once.

**7. No sound and no word is kept.** The log of the container is switched off, and an error names the status of the service and never its
answer, which could repeat what was said.

*Names (added on 30 December 2026).* With each sound the model that listens gets the names of the person's projects and agents, and what
the person said just before when they go on. The page sends those last words with the sound, in a header, and the daemon keeps none. They go in
the field `prompt`, only to the service that listens and only to a model that hears by it, which is one with `whisper` or `transcribe` in
its name. The server of llama.cpp puts that field in place of its own order to write down, so a program that Agenity runs gets none. A
service that refuses the field (400 or 422) is asked again without it. Whisper writes such names down for a noise too, so a text
made of them is heard once more without them. When less than half as much comes back, or nothing, that counts.

*While it arrives (added on 30 December 2026).* The person hears the first word while the service still makes the rest. For that the daemon
asks for a WAV first, whose head comes with sizes that nobody knows yet, and for an mp3 only from a service that makes no WAV: what a
page decodes in one call (`decodeAudioData`) has to be all there. It begins when so much has come that it need not stop later, a quarter
of a second at least, and more when the service is slower than the voice.
- *Rejected:* asking for smaller pieces (each is spoken as a sentence of its own, and one hears that); an mp3 through
  WebCodecs (the page would have to find its frames, and older phones have no such decoder); Media Source Extensions (they take no WAV).
- *The price of that:* about 90 KB for each second of a voice of 44.1 kHz, several times an mp3. On a slower line the page collects more first.

**8. A graphics card can be rented at ioGrid** (added on 28 December 2026). ioGrid sells voice in two ways: as a service, by the minute of
sound, and as a computer with a card, by the minute that it is switched on. The second is an entry of the register too (`listens` and
`speaks` of a place, each with its image and arguments). The program is the same server of llama.cpp, in its image for cards, with the bigger
models: Cohere Transcribe 2.0 and ZONOS3 Mini (both Apache-2.0). It is no agent, so point 8 of [ADR 0008](0008-programs-run-in-places.md)
is not touched: no subscription and no code of a project goes there, only sound and the text that is read out.

- *Ordered once:* each order has a key of its own, so a repeated request is one program (idempotent, at least once). A program is stopped by
  its name, also when the answer about it got lost.
- *Rejected:* one program for both halves (an order takes arguments and no files, and our own image with the models would have to be public
  and built anew for each model); a time after which it ends by itself (six hours at most there, then a gap of minutes in the middle of a talk).
- *The price of that:* when the machine of Agenity is gone for good, the program runs until its owner stops it at ioGrid or the credit is used up.
- *Measured:* the two models with the real server on processors, through a stand-in for ioGrid. **Not measured:** a real card at ioGrid.

## The small models: which program

Looked for on 28 December 2026: an open image with a licence that allows to pass it on, kept up by its makers, for amd64 and arm64, that
listens and speaks on a processor over this interface.

| Program | Licence | amd64 and arm64 | Kept up | Why, or why not |
|---|---|---|---|---|
| **Server of llama.cpp**, `ghcr.io/ggml-org/llama.cpp`, `server-b13728` | MIT | both | every day | **Taken.** It listens and speaks in one program, takes a key, keeps no sound, is small (about 310 MB packed), and runs the bigger models too where there is a graphics card |
| LocalAI 5.3.1 | MIT | both | every week | It does both, but keeps each sound that it makes as a file, and fetches its engines apart, by names that move |
| Speaches 0.9.0-rc.3 | MIT | both | last change in April 2026 | It does both, but nobody has worked on it for eight months |
| Kokoro-FastAPI | Apache-2.0 | both | yes | It only speaks, and has 1.5 GB |
| whisper-server and kokoro-server of hwdsl2 | MIT | both | yes | Two containers, and they report their use to their maker unless one switches that off |
| Server of whisper.cpp | MIT | amd64 | yes | It only listens |
| openedai-speech | AGPL-3.0 | not looked at | archived | Nobody works on it any more |

**The models** are Cohere Transcribe 2.0 Nano for listening (14 languages) and Kokoro 82M for speaking, both under Apache-2.0, in the
form that the makers of llama.cpp publish. The register names each file by the commit of its repository, so nobody can put another one in
its place. They have 708 MB, come once and stay in the folder of the daemon.

**Measured** with the released program of that build outside of a container, on four cores of a server: ready five seconds after the start,
download included; about 1.3 GB of memory with both models; a sentence of 3.6 seconds is spoken in 2.8 seconds and written down in 0.3, word
for word. In silence it hears a few words that nobody said, so it matters that the page sends only what is loud enough.

## What follows

- Another voice, another model or a newer image is a change of a file, not a release.
- An entry can start any image and send a key to any address, so only the installation writes registers, as before.
- Without containers, as in one Pod, Agenity starts no program. The installation starts the service itself and writes its address as the
  place `here` ([README](../../README.md)).
- The small voice speaks English only. In another language the browser reads.
- Rejected: an engine inside of Agenity (cgo, and a release for each model); a second language model that talks with the person in place of
  the lead (it would answer for somebody who does the work); the newest image by its tag (it could be another one tomorrow).
