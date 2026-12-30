# 0034: One look, one set of parts, and a frame with five places

- Status: accepted, 31 December 2026. It replaces the look of `docs/DESIGN-SYSTEM.md` for the page; that document holds for the command line only
- Patterns: design tokens named after their job, with one source for page and phone; a small set of own parts instead of a library; a bridge from the
  old names, in one place, until the last view is taken in hand; progressive disclosure

## The problem

The page had three sets of colours for the same things, each view its own buttons, menus and dialogs, and texts of 11 pixels. What needs the person had
the same colour as what merely is new. And whoever opened a project stood in front of seven names for views in two rows.

## The decision

**1. The look is one file.** `web/src/lib/look.js` holds colours, letters, distances, sizes and motion as plain numbers, so the phone app can read the
same file. `web/src/styles/look.js` makes CSS of it while the page is built, and `web/src/layouts/Look.astro` puts that into the head. So the right look
is there before the first thing is drawn, also for whoever has chosen dark on a light device.

**2. A colour is named after its job:** ground, ink, soft, line, edge, tint, sun, red, sea. Two rules carry the page:

- **Red is only what needs this person:** a question, or something that went wrong and is theirs to do. Nothing else is red, so one glance is enough.
- **The sun is Agenity itself and the place where one is.** It carries dark letters in both looks.

There is no green for "good" and no yellow for "careful": what goes well needs no colour, and what does not is said in words. A part that lies on ink (a
question) or on the sun says so with `data-on`, and all names inside it mean the colours that can be read there. The same parts work on all three.

**3. The letters are Archivo,** as a file of our own (SIL Open Font License 1.1, 39 KB for Latin, 33 KB more only for a page with letters such as "ł").
One file with all weights is smaller than one for each of the three that we use (45 KB). No other server is asked. Until it is there, the letters of the
device take the same room, so no line jumps.

**4. The parts are in `web/src/parts/`, each one once:** Button, Rows and Row, Card, Sheet, Menu, Switch, Bar, Badge, Empty, Waiting, Trouble, SayBox. They
are built on what the browser has (`<dialog>`, radio buttons, `role=meter`), so the keyboard and a reader of the screen work without code of ours.
`/parts/` shows all of them in all states. `tests/look.spec.ts` measures them there: contrast, 44 pixels for a finger, three widths, light and dark, right
to left, less motion, the keyboard alone.

**5. Every text is in `web/src/words/`,** a file for each view. A view does not hold a sentence itself. So a second language is a second folder.

**6. The old names of colours stay for now** as a bridge at the end of `web/src/styles/base.css`: each points to one of the new ones. Several people work on
views at the same time, and renaming some 700 lines at once would stand in the way of all of them. A view that is taken in hand uses the new names, and with
the last one the bridge goes.

## What we decided against

| Instead | Why not |
|---|---|
| A library of parts (Bits UI, Skeleton, shadcn-svelte) | Twelve parts on top of what the browser has are 24 KB with their page of samples. A library brings its own look, which one then has to fight |
| Tailwind | Every view would hold its own numbers again, which is what we want to end |
| CSS only as the source of the look | The phone app is React Native and cannot read CSS |
| Three files, one for each weight | 45 instead of 39 KB, and three questions instead of one |
| The ring of the keyboard in red | Red is only what needs the person. The ring has the colour of the letters, which is seen on every ground |

## What follows

- A new dependency: none. The font lies in `web/src/fonts` with its licence, and a release names it in `THIRD_PARTY_NOTICES`.
- The pages for visitors (`/`, `/docs`, `/brand` and others) keep their own look until somebody decides about them.
