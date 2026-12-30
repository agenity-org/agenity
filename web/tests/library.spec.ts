// The page Library (docs/adr/0036): one asks, and gets the places that speak of it; how things belong together; and
// from where all this comes. The stand-in answers with library.json, which the program itself writes about a made-up
// bakery (internal/memory/page_test.go), so an answer that changes there is seen here.
import { readFileSync } from 'node:fs';
import { expect, test, type Page } from '@playwright/test';
import { around, boxes, called, lines, pieces, rows, said, server, when } from '../src/lib/library.js';
import { paleTexts } from './contrast';
import { bar, place } from './page';
import { agent, standIn, type StandIn } from './stand-in';

const BAKERY = JSON.parse(readFileSync(new URL('./library.json', import.meta.url), 'utf8'));
const ASK = BAKERY.places as Record<string, string>;
const NOW = '2027-01-06T09:12:00Z';
const WIDTHS = [[390, 844], [720, 1000], [1360, 860]] as const;

let api: StandIn;
let pageErrors: string[];
test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('lead', { team: 'shop', repo_url: BAKERY.library.repo, plan: { goal: 'A bakery' } })];
  api.library.shop = structuredClone(BAKERY);
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const library = (page: Page) => page.getByTestId('library');
const box = (page: Page) => page.getByTestId('library-box');
const answer = (page: Page) => page.getByTestId('library-answer');
const map = (page: Page) => page.getByTestId('library-map');
const sheet = (page: Page) => page.getByTestId('library-source');

async function open(page: Page, size: readonly [number, number] = WIDTHS[2], look = 'light') {
  await page.setViewportSize({ width: size[0], height: size[1] });
  await page.clock.setFixedTime(NOW);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, look);
  await page.goto(api.url + '/app/#agents');
  await expect(bar(page)).toBeVisible();
  await place(page, 'Library').click();
  await expect(library(page)).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}
async function find(page: Page, words: string) { await box(page).fill(words); await box(page).press('Enter'); }

test('an answer is the places that say it, each with its source, and a tap opens the source there', async ({ page }) => {
  await open(page);
  await find(page, ASK.allergens);
  const hits = answer(page).getByRole('list', { name: 'Answer' }).locator('> li');
  await expect(answer(page).getByRole('heading')).toContainText(ASK.allergens);
  await expect(hits).toHaveCount(new Set(BAKERY.search[ASK.allergens].results.map((h: any) => h.id.replace(/[@#].*/, ''))).size);
  const first = BAKERY.search[ASK.allergens].results[0];
  await expect(hits.first()).toContainText(first.title);
  await expect(hits.first().locator('mark').first()).toBeVisible();
  // Nothing stands there that no source says.
  const shown = (await hits.locator('.text span').allInnerTexts()).join(' ').replace(/\s+/g, ' ');
  for (const word of new Set(shown.match(/\p{L}{4,}/gu))) expect(JSON.stringify(BAKERY.search[ASK.allergens]), `the word ${word}`).toContain(word);

  await hits.first().locator('.text').first().click();
  await expect(sheet(page)).toBeVisible();
  await expect(sheet(page).getByRole('heading', { level: 2 })).toHaveText(called(first));
  await expect(sheet(page).locator('.place')).toBeInViewport();
  await expect(sheet(page).getByRole('link', { name: 'Open at GitHub' })).toHaveAttribute('href', BAKERY.open[first.id].url);
  await page.keyboard.press('Escape');
  await expect(sheet(page)).toBeHidden();
  await expect(answer(page)).toBeVisible(); // the answer is still there
});

test('what is not in the project gets no answer, and what comes near only when one wants it', async ({ page }) => {
  await open(page);
  await find(page, ASK.nothing);
  await expect(answer(page).getByRole('heading', { name: 'I find nothing about this' })).toBeVisible();
  await expect(answer(page)).toContainText('stand nowhere in this project');
  await expect(answer(page).getByRole('list')).toHaveCount(0);
  const some = Object.values(ASK).find((q) => !BAKERY.search[q].results.length && BAKERY.search[q].near?.length)!;
  await find(page, some);
  await expect(answer(page).getByRole('list')).toHaveCount(0);
  await answer(page).getByRole('button', { name: 'Show what comes near' }).click();
  await expect(answer(page).getByRole('list', { name: 'This does not answer it, but it comes near' })).toBeVisible();
});

test('a decision that was replaced says so and leads to the one that holds', async ({ page }) => {
  await open(page);
  await find(page, ASK.paid);
  const old = answer(page).locator('li', { has: page.getByRole('button', { name: /^0001/ }) });
  await expect(old).toContainText('Replaced by');
  await old.getByRole('button', { name: /^0004/ }).click();
  await expect(sheet(page).getByRole('heading', { level: 2 })).toContainText('0004');
  // The one that holds stands before it.
  await page.keyboard.press('Escape');
  const names = await answer(page).locator('.name b').allInnerTexts();
  expect(names.findIndex((n) => n.startsWith('0004'))).toBeLessThan(names.findIndex((n) => n.startsWith('0001')));
});

test('how things belong together: each line has its word and its sentence, a tap goes there and back', async ({ page }) => {
  await open(page);
  const of = BAKERY.related[BAKERY.library.center.replace(/[@#].*/, '')];
  await expect(map(page).locator('[data-middle]')).toContainText(called(of.thing));
  const seen = map(page).locator('[data-box]');
  const { up, down } = boxes(of), all = [...up.slice(0, 3), ...down.slice(0, 3)];
  await expect(seen).toHaveCount(all.length);
  expect(new Set(all.map((b) => b.id)).size).toBe(all.length); // each thing once
  // The sentence that says it, or a title that is this sentence.
  for (const [i, b] of all.entries()) await expect(seen.nth(i)).toContainText(b.quote || b.title);
  // A line for each box, and each begins or ends at it.
  await expect(map(page).locator('path')).toHaveCount(await seen.count());
  const next = seen.locator('button').first(), title = await next.locator('b').innerText();
  await next.click();
  await expect(map(page).locator('[data-middle]')).toContainText(title);
  await library(page).getByRole('button', { name: `Back to ${of.thing.title}` }).click();
  await expect(map(page).locator('[data-middle]')).toContainText(of.thing.title);
  await library(page).getByRole('button', { name: /^Show all/ }).click();
  const every = library(page).getByRole('list', { name: 'How things belong together' }).getByRole('listitem');
  await expect(every).toHaveCount(of.up.length + of.down.length);
  await every.first().getByRole('button', { name: 'Open the sentence' }).click();
  await expect(sheet(page).locator('.place')).toBeInViewport();
  await page.keyboard.press('Escape');
  await map(page).locator('[data-middle]').click();
  await expect(sheet(page)).toContainText(of.thing.title);
});

test('from a source to what belongs to it', async ({ page }) => {
  await open(page);
  await find(page, ASK.sesame);
  await answer(page).locator('.text').first().click();
  await expect(sheet(page)).toContainText('Comment, 19 hours ago');
  await sheet(page).getByRole('button', { name: 'How it belongs together' }).click();
  await expect(sheet(page)).toBeHidden();
  await expect(map(page).locator('[data-middle]')).toContainText('Show allergens before the payment');
  await expect(map(page).locator('[data-middle]')).toBeInViewport();
});

// What an agent has shown and the person has kept for the project (docs/adr/0031): the daemon adds the chat to it.
const SHOWN = '0190a5c2-7d11-7cc0-8000-aabbccddeeff';
function keptOne(there = true) {
  const from = +new Date('2027-01-05T08:00:00Z');
  for (let i = 0; i < 40; i++) {
    const at = new Date(from + i * 600_000).toISOString();
    if (i === 6) api.messages.push({ id: there ? SHOWN : 'another', author: 'lead', body: 'The order page for a **narrow** telephone. Look at the part with the times.', created_at: at, kind: 'alert:look' });
    else api.messages.push(i % 2 ? { id: `m-${i}`, author: 'lead', body: `Step ${i} is over, and the next one runs.`, created_at: at } : { id: `m-${i}`, author: 'operator', body: `And number ${i}?`, created_at: at, delivered: ['lead'] });
  }
  for (const [id, o] of Object.entries<any>(api.library.shop.open)) if (id.startsWith('file:docs/kept/')) o.chat = 'lead';
}
const inChat = (page: Page) => page.getByTestId('conversation').locator(`[id="m-${SHOWN}"]`);

test('what was kept for the project is found, and leads back to the message in which it was shown', async ({ page }) => {
  keptOne();
  await open(page);
  await find(page, ASK.kept);
  await expect(answer(page).locator('.name').first()).toContainText('The order page');
  await answer(page).locator('.text').first().click();
  await expect(sheet(page).locator('.place')).toBeInViewport();
  await expect(sheet(page).locator('.place')).toContainText('The last basket leaves at noon.');
  await expect(sheet(page)).toContainText('This is the part around the place.');
  await expect(sheet(page)).not.toContainText('Ask at the counter.');
  await sheet(page).getByRole('button', { name: 'Show all of it' }).click();
  await expect(sheet(page)).toContainText('Ask at the counter.');
  await expect(sheet(page)).not.toContainText('sends all orders to somebody else');
  await expect(sheet(page)).toContainText('lead has shown this, and the person has kept it for the project');
  await sheet(page).getByRole('button', { name: 'Go to the message' }).click();
  await expect(sheet(page)).toBeHidden();
  await expect(library(page)).toBeVisible(); // the conversation stands beside it
  await expect(inChat(page)).toBeInViewport();
  await expect(inChat(page)).toHaveClass(/sought/);
  await expect(inChat(page)).toBeFocused();
  // News does not take it out of sight.
  api.messages.push({ id: 'new', author: 'lead', body: 'Something new.', created_at: NOW });
  api.news();
  await expect(page.getByRole('button', { name: 'New message' })).toBeVisible();
  await expect(inChat(page)).toBeInViewport();
});

test('where the conversation has no room beside the page, the way back from the message leads to the answer', async ({ page }) => {
  keptOne();
  await open(page, WIDTHS[0]);
  await find(page, ASK.kept);
  const asked = page.url();
  await answer(page).locator('.text').first().click();
  await sheet(page).getByRole('button', { name: 'Go to the message' }).click();
  await expect(page).toHaveURL(/#\/talk\/lead$/);
  await expect(sheet(page)).toHaveCount(0);
  await expect(library(page)).toHaveCount(0);
  await expect(inChat(page)).toBeInViewport();
  await expect(inChat(page)).toBeFocused();
  await page.goBack();
  await expect(page).toHaveURL(asked);
  await expect(sheet(page)).toHaveCount(0);
  await expect(answer(page).locator('.name').first()).toContainText('The order page');
  // Whoever goes to that conversation later is not led to the message again.
  await place(page, 'Talk').click();
  await expect(page.locator('.sought')).toHaveCount(0);
});

test('a message that is not there any more says so', async ({ page }) => {
  keptOne(false);
  await open(page);
  await find(page, ASK.kept);
  await answer(page).locator('.text').first().click();
  await sheet(page).getByRole('button', { name: 'Go to the message' }).click();
  await expect(sheet(page)).toBeHidden();
  await expect(page.getByTestId('conversation')).toContainText('This message does not stand here any more.');
});

test('what somebody kept whose message this browser may not see has its sentence, and no button', async ({ page }) => {
  await open(page);
  await find(page, ASK.kept);
  await answer(page).locator('.text').first().click();
  await expect(sheet(page)).toContainText('lead has shown this');
  await expect(sheet(page).getByRole('button', { name: 'Go to the message' })).toHaveCount(0);
});

test('the lines of the map go through no other box', () => {
  const middle = { x: 200, y: 200, w: 200, h: 60 }, wide = [{ x: 60, y: 50, w: 200, h: 100 }, { x: 340, y: 50, w: 200, h: 100 }, { x: 200, y: 320, w: 200, h: 100 }];
  expect(lines(middle, wide, false)).toEqual(['M160 150C160 175 300 175 300 200', 'M440 150C440 175 300 175 300 200', 'M300 320C300 290 300 290 300 260']);
  const narrow = [{ x: 26, y: 0, w: 300, h: 80 }, { x: 26, y: 100, w: 300, h: 80 }, { x: 26, y: 300, w: 300, h: 80 }], in26 = { x: 26, y: 200, w: 300, h: 60 };
  for (const [side, right] of [[14, false], [338, true]] as const) {
    for (const d of lines(in26, narrow, true, right)) {
      const x = [...d.matchAll(/[MHQ]([\d.]+)/g)].map((m) => Number(m[1]));
      for (const v of x) expect(v <= 26 || v >= 326, d).toBe(true); // only beside the boxes
      expect(d).toContain(String(side));
    }
  }
});

test('from where it comes, and what could not be read', async ({ page }) => {
  await open(page);
  const from = library(page).locator('section').last();
  await expect(from).toContainText('Repository');
  await expect(from).toContainText('4 decisions');
  await expect(from).toContainText('Read 12 minutes ago');
  api.library.shop.library.sources.find((s: any) => s.source === 'tickets').said = 'The Git server does not answer.';
  api.library.shop.search[ASK.times].not_asked = [{ source: 'tickets', why: 'The Git server does not answer.' }];
  await page.reload();
  await expect(library(page).locator('section').last()).toContainText('The last try failed. The Git server does not answer.');
  await find(page, ASK.times);
  await expect(answer(page)).toContainText('Not looked in: the tickets. The Git server does not answer.');
});

test('no repository, a first reading, a server that fails and one that is slow each say so', async ({ page }) => {
  delete api.library.shop;
  await open(page);
  await expect(library(page).getByRole('heading', { name: 'This project has no library yet' })).toBeVisible();
  await expect(box(page)).toHaveCount(0);

  const again = () => page.reload();
  api.library.shop = { ...structuredClone(BAKERY), library: { repo: BAKERY.library.repo, sources: [], newest: [] } };
  await again();
  await expect(library(page).getByRole('heading', { name: 'Agenity reads the repository' })).toBeVisible();

  api.library.shop = { error: 'The library cannot be read now. The log says why.' };
  await again();
  await expect(library(page).getByRole('alert')).toContainText('The library cannot be read now.');
  api.library.shop = structuredClone(BAKERY);
  await library(page).getByRole('button', { name: 'Try again' }).click();
  await expect(map(page)).toBeVisible();

  api.library.shop.error = 'The library cannot be read now. The log says why.';
  await find(page, ASK.times);
  await expect(answer(page).getByRole('alert')).toContainText('The library could not answer');
  delete api.library.shop.error;
  await answer(page).getByRole('button', { name: 'Try again' }).click();
  await expect(answer(page).getByRole('list', { name: 'Answer' })).toBeVisible();
});

test('a slow answer says that it is on its way, and one that comes too late is not shown', async ({ page }) => {
  await open(page);
  await page.clock.resume();
  api.libraryTakes = 5600;
  await find(page, ASK.allergens);
  await expect(answer(page).getByRole('status')).toContainText('Looking up what the project knows');
  await expect(answer(page).getByRole('status')).toContainText('This takes longer than usual', { timeout: 7000 });
  await expect(answer(page).getByRole('list', { name: 'Answer' })).toBeVisible({ timeout: 9000 });
  api.libraryTakes = 1500;
  await find(page, ASK.allergens + ' '); // the same again asks nothing new
  await find(page, ASK.sesame);
  api.libraryTakes = 0;
  await find(page, ASK.times);
  await expect(answer(page).locator('.name b').first()).toContainText('0002');
  await page.waitForTimeout(1800);
  await expect(answer(page).getByRole('heading').first()).toContainText(ASK.times);
  await expect(answer(page).locator('.name b').first()).toContainText('0002');
});

test('a question, its source and the middle of the map have an address, and one goes back through them', async ({ page }) => {
  await open(page);
  await find(page, ASK.times);
  await expect(answer(page).getByRole('list', { name: 'Answer' })).toBeVisible();
  const asked = page.url(), searches = () => api.calls.filter((c) => /library.*search/.test(c)).length, before = searches();
  expect(decodeURIComponent(new URL(asked).hash)).toBe(`#/library/${ASK.times}`);
  await answer(page).locator('.name').first().click();
  await expect(sheet(page)).toBeVisible();
  await expect(page).toHaveURL(/project=shop#\/document\/./);
  const document = page.url();
  // The way back closes it, the way forward opens it again, and the answer below it is not asked for anew.
  await page.goBack();
  await expect(sheet(page)).toHaveCount(0);
  await expect(page).toHaveURL(asked);
  await page.goForward();
  await expect(sheet(page)).toBeVisible();
  expect(searches()).toBe(before);
  // To what belongs to it: the sheet goes, the map has it in the middle, and that is one step.
  await sheet(page).getByRole('button', { name: 'How it belongs together' }).click();
  await expect(sheet(page)).toHaveCount(0);
  await expect(page).toHaveURL(new RegExp(`^${asked.replace(/[?.*+^$()|[\]\\]/g, '\\$&')}/.`));
  await page.reload();
  await expect(answer(page).getByRole('list', { name: 'Answer' })).toBeVisible();
  await expect(map(page)).toBeVisible();
  await page.goBack();
  await expect(page).toHaveURL(asked);
  // Whoever gets the address of a source finds it, and the library behind it.
  await page.goto(document);
  await page.reload();
  await expect(sheet(page)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(sheet(page)).toHaveCount(0);
  await expect(library(page)).toBeVisible();
});

test('the keyboard alone, and who listens', async ({ page }) => {
  await open(page);
  await expect(library(page).getByRole('textbox', { name: 'Ask the library' })).toBeVisible();
  await box(page).focus();
  await page.keyboard.type(ASK.times);
  await page.keyboard.press('Enter');
  await expect(answer(page).getByRole('list', { name: 'Answer' })).toBeVisible();
  await page.keyboard.press('Tab'); // the button that sends is off, so this is the first answer
  await expect(answer(page).locator('.name').first()).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(sheet(page)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(answer(page).locator('.name').first()).toBeFocused();
});

for (const look of ['light', 'dark'] as const) {
  for (const size of WIDTHS) {
    test(`it can be read and used, ${size[0]} wide, ${look}`, async ({ page }, info) => {
      await open(page, size, look);
      const shot = async (name: string) => { await page.mouse.move(1, 1); await page.waitForTimeout(250); await info.attach(name, { path: await page.screenshot({ path: info.outputPath(`${size[0]}-${look}-${name}.png`) }).then(() => info.outputPath(`${size[0]}-${look}-${name}.png`)) }); };
      const fits = async (root: string) => {
        expect(await paleTexts(page, root)).toEqual([]);
        expect(await page.locator(root).evaluate((e) => [...e.querySelectorAll('*')].filter((x) => !x.closest('pre, .wide, svg') && x.scrollWidth > x.clientWidth + 1 && getComputedStyle(x).overflowX !== 'visible' && getComputedStyle(x).display !== 'inline').map((x) => `${x.className} ${x.textContent?.slice(0, 40)}`)), 'cut off').toEqual([]);
        expect(await page.locator(root).evaluate((e) => [...e.querySelectorAll('button, a')].map((x) => [x, x.getBoundingClientRect()] as const).filter(([x, b]) => b.height && b.height < 44 && !x.closest('p, .words') && !x.matches('.text')).map(([x, b]) => `${x.textContent?.slice(0, 40)}: ${b.height}`)), 'too small to tap').toEqual([]);
      };
      await expect(map(page)).toBeVisible();
      await shot('1-begin');
      await fits('[data-testid=library]');
      await library(page).getByRole('heading', { name: 'How things belong together' }).scrollIntoViewIfNeeded();
      await map(page).evaluate((e) => e.closest('section')!.scrollIntoView());
      await shot('2-map');
      const all = library(page).getByRole('button', { name: /^Show all/ });
      if (await all.count()) { await all.click(); await shot('3-all'); await fits('[data-testid=library]'); }
      await find(page, ASK.paid);
      await expect(answer(page).getByRole('list', { name: 'Answer' })).toBeVisible();
      await box(page).evaluate((e) => e.scrollIntoView({ block: 'start' }));
      await shot('4-answer');
      await fits('[data-testid=library]');
      await answer(page).locator('.text').first().click();
      await expect(sheet(page).locator('.words').first()).toBeVisible();
      await shot('5-source');
      await fits('[data-testid=library-source]');
      await page.keyboard.press('Escape');
      await find(page, ASK.nothing);
      await expect(answer(page).getByRole('heading', { name: 'I find nothing about this' })).toBeVisible();
      await shot('6-nothing');
    });
  }
}

for (const look of ['light', 'dark'] as const) {
  for (const size of WIDTHS) {
    test(`what was kept, ${size[0]} wide, ${look}`, async ({ page }, info) => {
      keptOne();
      await open(page, size, look);
      const shot = async (name: string) => { await page.mouse.move(1, 1); await page.waitForTimeout(250); await page.screenshot({ path: info.outputPath(`${size[0]}-${look}-${name}.png`) }); };
      await find(page, ASK.kept);
      await expect(answer(page).getByRole('list', { name: 'Answer' })).toBeVisible();
      await box(page).evaluate((e) => e.scrollIntoView({ block: 'start' }));
      await shot('1-found');
      await answer(page).locator('.text').first().click();
      await expect(sheet(page).locator('.place')).toBeVisible();
      await shot('2-source');
      expect(await paleTexts(page, '[data-testid=library-source]')).toEqual([]);
      await sheet(page).getByRole('button', { name: 'Go to the message' }).click();
      await expect(inChat(page)).toBeInViewport();
      await shot('3-message');
      expect(await paleTexts(page, '[data-testid=conversation]')).toEqual([]);
    });
  }
}

test('what the page makes of the answers', () => {
  expect(pieces({ parts: [{ text: 'See [the **' }, { text: 'list', hit: true }, { text: '** of `bread`](../a.md) | rye |' }] })).toEqual([{ text: 'See the ' }, { text: 'list', hit: true }, { text: ' of bread · rye' }]);
  expect(pieces({ text: '# Head\n\n| Bread | Contains |\n|---|:---:|\n| Rye | rye |\n> said' })).toEqual([{ text: 'Bread · Contains\nRye · rye\nsaid' }]);
  expect(pieces({ parts: [{ text: '# The ' }, { text: 'list', hit: true }, { text: '\n\n## Of ' }, { text: 'bread', hit: true }, { text: '\n' }] })).toEqual([{ text: 'Of ' }, { text: 'bread', hit: true }, { text: '\n' }]);
  expect(pieces({ text: 'a - b, an array[1], 3 | 4 and -- so' })).toEqual([{ text: 'a - b, an array[1], 3 · 4 and -- so' }]);
  expect([called({ id: 'ticket:12@3', kind: 'ticket', title: 'Pay' }), called({ id: 'ticket:9', kind: 'ticket', title: '#9' }), called({ id: 'file:a.md', kind: 'text', title: 'A' })]).toEqual(['#12 Pay', '#9', 'A']);
  expect([rows('L3-L9'), rows('L3'), rows('text'), rows(undefined)]).toEqual([[3, 9], [3, 3], null, null]);
  expect(around({ text: 'a\nb\nc\nd', from: 10, place: 'L11-L12' })).toEqual(['a', 'b\nc', 'd']);
  expect(around({ text: 'a\nb', from: 1, place: 'L9' })).toEqual(['a\nb', '', '']);
  expect(around({ text: 'a\nb', from: 1 })).toEqual(['a\nb', '', '']);
  expect([said('comment-20261230T141502'), said('text')]).toEqual(['2026-12-30T14:15:02Z', null]);
  expect([server('https://github.com/a/b'), server('https://git.example.org/a'), server('')]).toEqual(['GitHub', 'git.example.org', '']);
  const now = +new Date('2027-01-06T09:00:00Z');
  expect([when('2027-01-06T08:48:00Z', now, 'en'), when('2027-01-06T04:00:00Z', now, 'en'), when('2027-01-02T04:00:00Z', now, 'en-GB'), when('2026-12-02T04:00:00Z', now, 'en-GB'), when(undefined, now, 'en')])
    .toEqual(['12 minutes ago', '5 hours ago', '2 Jan', '2 Dec 2026', '']);
});
