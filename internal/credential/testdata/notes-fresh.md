# Allotment planner

Status of 3 December. The old app is still online, nobody has written to it since October.

## Where we stopped

- The calendar shows the beds of one garden. With two gardens it mixes them up, see `BedStore.byGarden`.
- Sowing dates come from a table of 214 plants, `data/plants.csv`, last changed on 2026-10-02.
- Half of the pictures are 4032x3024 and take 9 seconds on a slow line. Thumbnails of 480 px are made, but not used yet.
- Commit 8f3c21e broke the sorting of the watering list; 41d09ab repairs it for one garden only.

## What holds

1. One garden has one owner. Helpers can tick a task, they cannot move a bed.
2. Every date is stored in UTC and shown in the time of the garden.
3. No tracking, no advertisement, no newsletter.
4. A plant is never deleted, it is only hidden, because old plans point to it.
5. The page works without a connection for at least 48 hours and sends the changes later.
6. When two people change the same bed, the later one wins and the other one is told.
7. The unlock screen comes after 10 minutes, and only on a shared tablet.
8. We sign the releases. How that is done stands in the handbook of the release manager.

## Decided against

- Push messages through a third service: 0.4 % of the people had switched them on.
- A tree of categories. Three testers of five did not find "Herbs" below "Kitchen".
- GraphQL. There are four queries, and each has its own cache already.
- Signing in with a phone number, it costs 7 cents each time.

## To do

- [ ] Two gardens in one calendar
- [ ] Ask before a bed is emptied, with "Undo" for 10 seconds
- [ ] Import from the spreadsheet of the club (columns A to H, header in row 3)
- [ ] Say in the sign-in form what went wrong, today it only turns red
- [ ] Rotate the pictures by their EXIF data
- [x] Search by the Latin name
- [x] Print the plan on A4 and A3
- [ ] Remove `lodash` 4.17.21, only `debounce` is used

## Numbers

| Page | First view | With pictures |
|---|---|---|
| Calendar | 1.2 s | 4.8 s |
| Bed | 0.7 s | 9.1 s |
| Plants | 2.4 s | 2.9 s |

The list of plants has 1,284 lines after the import, 37 of them twice.

## Notizen vom Treffen

- Die Beete heißen überall gleich, auch im Ausdruck.
- Der Kalender beginnt am Montag, nicht am Sonntag.
- Offen: Wer pflegt die Liste der Pflanzen, wenn der Verein eine neue Vorsitzende hat?
- Das Formular für die Anmeldung braucht ein Feld weniger.
- Version 2.3.1 läuft auf dem Tablet im Vereinsheim, 2.4.0 noch nicht.

## Notlar

- Takvim pazartesi günü başlar.
- Bir bahçenin tek bir sahibi vardır.
- Fotoğraflar küçük boyutta yüklenecek, en fazla 480 piksel.

## ملاحظات

- يبدأ الأسبوع يوم الاثنين.
- لا نحذف أي نبات، نخفيه فقط.

## Commands

- `make dev` starts everything on port 5173.
- `make test` takes 40 seconds, `make test-all` 6 minutes.
- The database of the tests is thrown away each time: `make fresh`.
- Logs of the night job: `/var/log/planner/night.log`, the last one had 0 errors.

## Odds and ends

- The keyboard on an iPad hides the button "Save". Scroll the form by 260 px.
- Colours: `#2F6B3A` for beds, `#C8A24B` for paths, contrast 4.9 : 1.
- The key to a good plan is the crop rotation: never the same family twice in 3 years.
- A tooltip says what the symbols mean, 16 of 24 were not understood without one.
- `GET /gardens/{id}/beds?from=2026-03-01&to=2026-11-30` gives the season.
- Error 409 means that somebody else was faster. Show both versions.
- The icon of the club is in `static/club.svg`, 3 KB.
- Requests per minute: 60 for each garden, then 429 with `Retry-After`.
