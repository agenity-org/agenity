# 0020: A phone comes in through a room, and one app is made for both kinds of phones

- Status: accepted, 30 December 2026
- Patterns: rendezvous server that knows nothing; capability (a code that works once), then a key of its own; least privilege (a list of what a
  phone may ask); ports and adapters (the line is one library, the screens know only its door); optimistic update with a visible failure

## The problem

A person wants to talk to Agenity away from the computer. Agenity runs where nobody can reach it: on a computer at home behind a router, or
behind the sign-in of a platform, which knows browsers and no apps. The phone apps that were here before needed a relay that nobody ran, showed
terminals and scores, and were written twice, in Swift and in Kotlin.

## The decision

**1. The way of the shared projects (0009), for phones.** Agenity keeps a second room on the hub, for phones alone, with a key of its own. The phone
calls there. The two find a direct way to each other where there is one, and the relay of the hub where not. The line is SSH with Agenity as
the server, so the hub carries bytes that it cannot read. Neither side opens a port, and no sign-in of a platform is in between.

**2. A code, then a key.** The page shows a code for ten minutes, in *Settings*, *Phones*. It works once. It holds the fingerprint of Agenity's key,
so nobody can take its place. The phone makes a key of its own, keeps it in the safe place of its system, and comes in with that from then on. One
code is good at a time, and it is only in the memory of Agenity. "Remove" ends the line of a phone at once, also when the hub is not there; the
hub tells it for 30 days that it is out.

**3. A phone may ask for a list of things, and nothing else** (`Server.ForPhones`): the chats, how far the projects are, who does what, the talk of a
team, listening and speaking. There is no way from there to the subscriptions, the Git accounts, the terminals, the settings and the other phones.
What is written on it counts as the word of the person, as in the Chat of the page.

**4. The line of the phone is the Go code of Agenity** (`mobile/core`), as a library that gomobile makes for Android and iOS. The same tests hold for it,
and there is no second program of the same protocol to keep in step.

**5. The screens are written once, with React Native and Expo** (`mobile/app`), in TypeScript as the page is. They use the lists, fields, sheets
and moves of each system. The older two apps (`mobile/ios`, `mobile/android`) are gone. Two apps of their own would be twice the work for a team of one
product; the page in a frame would not feel like an app, and has no safe place for a key.

## Who could do what (STRIDE)

| | |
|---|---|
| Spoofing | The phone checks the fingerprint of the code, Agenity the key of the phone |
| Tampering, information | SSH from end to end. The hub sees two addresses, when and how much |
| Repudiation | The page shows each phone with a name, and when it was last used |
| Denial of service | At most 20 phones, 12 questions at once for each, and the limits of the hub for a room |
| Elevation | The list in 3. A phone cannot let in another phone |

## What follows

- Without a hub no phone finds Agenity. `--hub-url` names one, the common one is there without it.
- Whoever holds an unlocked phone talks in the person's name. The app can ask for the face, the finger or the code of the phone first.
- The systems of the phones stop an app that is not on the screen, and its line with it. How an Android phone hears of a message all the same is in
  [0022](0022-a-closed-phone-waits-for-a-bell.md). On an iPhone it is seen when the app opens.
- Agenity and phone must both know the hub's rooms: an older hub answers with a sentence that says so.
