# The phone app

One app for iPhone and Android: what waits for you, how far your projects are at any moment, the board, what
the project knows, the chats with your agents, and the live conversation. The screens are written once with [Expo](https://docs.expo.dev) (React Native); the
line to Agenity is the Go code in [`mobile/core`](../core), the same on both kinds of phones. Why it
is so: [ADR 0020](../../docs/adr/0020-a-phone-comes-in-through-a-room.md).

| Folder | What it is |
|---|---|
| `src/app/` | The screens; a file is an address |
| `src/theme.ts`, `src/parts/` | The look, made from the page's (`web/src/lib/look.js`), and the parts, with the names of the page's parts ([ADR 0038](../../docs/adr/0038-the-phone-shows-the-same-agenity.md)) |
| `src/words/` | Every text of the app |
| `src/store.ts` | What the phone knows, and every question to Agenity |
| `src/home.ts`, `course.ts`, `sheet.ts`, `library.ts`, `moment.ts` | What the five places show, and the one moment that all of them show |
| `src/voice/` | The conversation aloud: the ear and the voice of Agenity, and those of the phone |
| `src/line/`, `modules/agenity-core/` | The door to `mobile/core` |
| `modules/agenity-core/android/…/Closed.kt`, `ios/Closed.swift` | What calls the person while nobody looks at the app, and the answer in the notification ([ADR 0022](../../docs/adr/0022-a-closed-phone-waits-for-a-bell.md), [0038](../../docs/adr/0038-the-phone-shows-the-same-agenity.md), points 11 to 14). What a notification says is worked out in `mobile/core/waiting.go` |
| `src/memory.ts` | What the phone keeps, so that Home stands before Agenity has answered |
| `tests/` | The screens in a browser, against a stand-in for Agenity. Its courses and its library are written by Agenity itself (`web/tests/courses.json`, `library.json`) |

What the page and the phone work out alike (the progress of a project, the text that a voice reads)
stands in `web/src/lib`, and what the parts of both say in `web/src/words`.

## Check it

```sh
bash scripts/check.sh   # the types, the build for a browser and all tests of the screens: needs Playwright's Chromium
```

It reads the words and the numbers of the page (`web/src/words`, `web/src/lib`), so it is run after a change there too.

## Build it

**Android** needs Go, Java 17 and the Android kit with its NDK:

```sh
bash scripts/android-build.sh                        # out/Agenity.apk, signed with the key of a trial
ANDROID_ABI=x86_64 bash scripts/android-build.sh     # for an emulator on a PC
```

A release builds it the same way, and then a job of its own signs it with the key of Agenity. That job has
the key and the finished package, and runs no other code. `release-key.sha256` is the mark of that key:
the job stops when the package carries another one.

**iPhone** needs a Mac with Xcode 26. The script brings what else is missing:

```sh
bash scripts/ios-build.sh               # out/Agenity.ipa, not signed
bash scripts/ios-build.sh --simulator   # out/Agenity.app
```

Each package gets a number of its own, the UTC time of its build, such as `20261230.1405`. So an iPhone takes
the newer one of two packages of the same version.
