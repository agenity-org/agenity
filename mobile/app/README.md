# The phone app

One app for iPhone and Android, with the places of the page: Home (how far your projects are at any moment), Inbox
(what waits for you), Agents (the chat with each, and what it did), Board, Library, and the live conversation. The screens are written once with [Expo](https://docs.expo.dev) (React Native); the
line to Agenity is the Go code in [`mobile/core`](../core), the same on both kinds of phones. Why it
is so: [ADR 0020](../../docs/adr/0020-a-phone-comes-in-through-a-room.md).

| Folder | What it is |
|---|---|
| `src/app/` | The screens; a file is an address. `(tabs)/` has the five places of the bar, `more.tsx` what lies behind your picture ([ADR 0089](../../docs/adr/0089-the-phone-has-the-places-of-the-page.md)) |
| `src/filter.ts`, `app/filter.tsx` | The one filter above everything. Its rules and words are the page's |
| `src/theme.ts`, `src/parts/` | The look, made from the page's (`web/src/lib/look.js`), and the parts, with the names of the page's parts ([ADR 0038](../../docs/adr/0038-the-phone-shows-the-same-agenity.md)) |
| `src/words/` | Every text of the app |
| `src/store.ts` | What the phone knows, and every question to Agenity |
| `src/inbox.ts`, `agents.ts`, `home.ts`, `table.ts`, `work.ts`, `artifacts.ts`, `library.ts` | What the places show, each worked out by the page's own code in `web/src/lib` |
| `src/reads.ts` | What a screen reads at one address: what was known at once, then what is so now, and again with each news |
| `src/course.ts`, `sheet.ts`, `moment.ts` | The course of a project, one ticket, and the one moment that Home, State and the Board show |
| `src/voice/` | The conversation aloud: the ear and the voice of Agenity, and those of the phone |
| `src/line/`, `modules/agenity-core/` | The door to `mobile/core` |
| `modules/agenity-core/android/…/Closed.kt`, `ios/Closed.swift` | What calls the person while nobody looks at the app, and the answer in the notification ([ADR 0022](../../docs/adr/0022-a-closed-phone-waits-for-a-bell.md), [0038](../../docs/adr/0038-the-phone-shows-the-same-agenity.md), points 11 to 14). What a notification says is worked out in `mobile/core/waiting.go` |
| `src/memory.ts` | What the phone keeps, so that Home stands before Agenity has answered |
| `tests/` | The screens in a browser, against a stand-in for Agenity. Its courses and its library are written by Agenity itself (`web/tests/courses.json`, `library.json`) |

What the page and the phone work out alike (the filter, the order of the Inbox, the progress of a project, the text that a
voice reads) stands in `web/src/lib`, and what the parts of both say in `web/src/words`.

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
