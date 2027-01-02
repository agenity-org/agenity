# 0102: Small tools and addresses are connectors too

- Status: accepted, 2 January 2027. It goes the way of [0096](0096-what-agenity-brings-along-is-a-connector-too.md) for three more jobs and adds two things to it, named below. It takes the place of point 2 of
  [0025](0025-an-ear-in-the-page.md) where it says that the page names its ear, and adds a place for the key to [0042](0042-what-agenity-knows-about-you.md)
- Patterns: ports and adapters; strategy (who does a job is data, read each time); a chain of places that is asked in order, the chosen one first; lazy migration (a key moves when its person comes, so nothing is moved in one go);
  fail closed (a chosen store that is away keeps nothing new, and no other one takes its place by itself); scatter and gather for the servers of a way
- Builds on: every service is a connector ([0077](0077-every-service-is-a-connector.md)), one line for each job ([0095](0095-one-line-for-each-job.md)), a secret destroyed is gone everywhere ([0042](0042-what-agenity-knows-about-you.md))

## The problem

Three small things had names in the program: two speech models that run near the person, the STUN servers by which two devices find each other, and the one store for secrets that an installation could name. None of them stood on the page as a
connector, and none could be exchanged without a change of Agenity.

## The decision

**1. A voice that runs near the person is an ordinary voice with one field more.** `beside` is the address of a program on the computer of Agenity, and `page` is a program for the browser that comes in the folder. The model in the
page and the one beside Agenity each have a folder, `connectors/tinyasr/` and `connectors/llama-cpp/`, with their models, licences and limits. Anybody can add one with `beside`. `page` is only for what comes with Agenity,
because it is code that runs in the page with the rights of the person. Who listens and who speaks is chosen where voices are chosen; there is no second choice.

**2. `way` is a kind, and a connector of it is nothing but an address.** All that are switched on are asked at once: each answers how the internet sees this device, and each answer is one more way to try. A wrong or a silent one costs
nothing, so nobody has to choose. The phone and the other computers get the list from the computer they speak with. With none of them two devices find each other inside one network, and over the relay of a hub.

**3. `keys` is a kind: one store for the secrets of Agenity.** These are the keys to what people have noted and the secrets of automations. The port is `keychain.Tool`, the store in the image is `connectors/openbao/`, and another
one answers three calls with JSON.

- **A new secret goes to the one that was chosen.** An older one of the same name goes from everywhere else then.
- **A secret is found where it lies,** also in a store that is connected and no longer chosen. So the secrets of automations are not moved.
- **The key of a person moves** to the chosen store the next time it is used, and away from the old one only when it was read back from the new one ([0042](0042-what-agenity-knows-about-you.md)). With "This computer" it comes back in
  the same way.
- **While the chosen store is away nothing new is kept.** What lies there does not open, nothing of it is lost or made anew, and the person reads which store it is. No other place steps in by itself.
- **A file that the installation brings for the keys of people** (`AGENITY_OWN_SECRET_FILE`) goes before every choice.
- **The start can name the store,** with `--keychain-backend=<connector>`, `--<connector>-addr` and `--<connector>-token-file`. That goes before the choice, and the page says so. The flags come from the stores that are in the image.

The ID of the connector stands on the disk beside the locked key, as the name of the place did before. So what was locked with the store of an older version opens as it did, and no connector may be called like a place of Agenity
itself (`keychain.Taken`).

## What 0096 did not carry

1. **"Nobody" means this computer, for `keys` only** (`connectors.Itself`). Without a choice, and with "nobody", Agenity does the job itself, and there is one answer for all projects: a person has one key for what they noted in all of
   them. The tool of the image is not taken by itself either, because it needs an address and an account.
2. **Several do one job at once, for `way` only.** There is no choice then, only on and off at each connector, as for tools and events.

## What was not taken

- The servers of the way in the invitation or in the address of a computer: each old invitation would keep an old list.
- A copy of all secrets to the new store at the moment of the choice: one that cannot be read then would stop all others, and a store would get keys of people who never come again.
- Another store that helps when the chosen one is silent: a secret would lie where nobody has chosen, and two stores would differ.

## What follows

- An app of before asks the servers that were built into it. A new app that speaks with an older computer or hub gets no list from it, and has the network they share and the relay until that one is updated.
- Agenity does not renew the token of a store. When it ends, what lies there does not open, a new secret is refused with the words of the store, and "Try it" says why, until somebody types another one.

## Where it lies

| What | Where |
|---|---|
| The two voices | `connectors/tinyasr/`, `connectors/llama-cpp/`, `internal/register/voice.go`, `web/src/lib/ear/` |
| The servers of the way | `connectors/google-stun/`, `connectors/cloudflare-stun/`, `internal/webrtcrtc/servers.go`, `internal/connectors/ways.go`, `internal/rooms/` |
| The stores for secrets | `internal/keychain/stores.go`, `connectors/openbao/`, `internal/connectors/keys.go`, `internal/own/secret.go`, `cmd/keys.go` |
| The choice and its line | `internal/runtimehttp/connector_does.go`, `web/src/components/connectors/Job.svelte` |
