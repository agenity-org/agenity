// The page Library (docs/adr/0036): one asks, and gets the places that speak of it; how things belong together; and
// from where all this comes. The stand-in answers with library.json, which the program itself writes about a made-up
// bakery (internal/memory/page_test.go), so an answer that changes there is seen here.
import { execFileSync } from 'node:child_process';
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer, type AddressInfo } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { expect, test, type Page } from '@playwright/test';
import { around, boxes, called, lines, pieces, rows, said, server, when } from '../src/lib/library.js';
import { paleTexts } from './contrast';
import { bar, place } from './page';
import { endAll, notBuilt, program, soon } from './program';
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

test('a ticket opens here, and nothing leads to a Git server that only Agenity reaches', async ({ page }) => {
  const built = 'http://127.0.0.1:3000', first = BAKERY.search[ASK.allergens].results[0];
  api.git = built;
  api.library.shop = JSON.parse(JSON.stringify(BAKERY).replaceAll('https://github.com/example', `${built}/agenity`));
  api.sessions[0].repo_url = api.library.shop.library.repo;
  await open(page);
  expect(api.library.shop.open[first.id].url, 'the Library says where it lies').toContain(built);
  await find(page, ASK.allergens);
  await answer(page).getByRole('list', { name: 'Answer' }).locator('> li').first().locator('.text').first().click();
  await expect(sheet(page).getByRole('button', { name: 'How it belongs together' })).toBeVisible();
  expect(await sheet(page).innerText()).not.toMatch(/127\.0\.0\.1|localhost/);
  expect(await sheet(page).getByRole('link').evaluateAll((all) => all.map((a) => (a as HTMLAnchorElement).href))).not.toContainEqual(expect.stringContaining(built));
  await page.evaluate(() => { location.hash = '#/document/' + encodeURIComponent('ticket:12'); });
  await sheet(page).getByRole('link', { name: 'Open the ticket' }).click();
  await expect(page).toHaveURL(/#\/ticket\/12$/);
  await expect(page.getByTestId('ticket')).toBeVisible();
  await expect(sheet(page)).toHaveCount(0);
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
  const talk = page.getByTestId('conversation'), says = talk.getByText('This message does not stand here any more.');
  await expect(says).toBeVisible();
  // It stays when something new comes, and goes with the next step of the person.
  api.messages.push({ id: 'new', author: 'lead', body: 'Something new.', created_at: NOW });
  api.news();
  await expect(talk).toContainText('Something new.');
  await expect(says).toBeVisible();
  await talk.getByRole('textbox').fill('Then show it again.');
  await talk.getByRole('textbox').press('Enter');
  await expect(says).toHaveCount(0);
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

// Contracts in Word, prices in Excel, and a PDF that nobody reads yet (docs/adr/0044).
const FLOUR = 'file:docs/contracts/flour.docx';
const byName = (page: Page, name: RegExp) => answer(page).locator('ol > li', { has: page.locator('.name', { hasText: name }) });

test('a clause of a contract is found by a question, and says that another document has changed it', async ({ page }) => {
  await open(page);
  await find(page, ASK.late);
  const contract = byName(page, /Flour Agreement/);
  await expect(contract).toContainText('For each hour of delay the Mill pays 2% of the price.');
  await expect(contract).toContainText('This clause was changed by Amendment No. 1');
  // The clause opens at its place, with who has changed it, and leads there and back to the whole.
  await contract.locator('.text', { hasText: '2.1' }).click();
  const marked = sheet(page).locator('.place');
  await expect(marked).toHaveCount(1);
  await expect(marked).toBeInViewport();
  await expect(marked).toContainText('2.1 For each hour of delay the Mill pays 2% of the price.');
  await expect(sheet(page)).toContainText('2 changes in it are not accepted yet. What was added stands here, what was deleted does not.');
  await sheet(page).getByRole('button', { name: 'Show all of it' }).click();
  await expect(sheet(page)).toContainText('The Mill calls the Bakery at once when flour comes late.');
  await expect(sheet(page)).not.toContainText('on the next day');
  await sheet(page).locator('.text').getByRole('button', { name: 'Amendment No. 1' }).click();
  await expect(sheet(page).locator('.place').last()).toContainText('the Mill pays 5% of the price');
  await expect(sheet(page).getByRole('heading', { level: 2 })).toContainText('Amendment No. 1');
});

test('documents lead to each other by the sentences that name them, and a company to all that name it', async ({ page }) => {
  await open(page);
  await find(page, ASK.late);
  await byName(page, /Flour Agreement/).locator('.name').click();
  await sheet(page).getByRole('button', { name: 'How it belongs together' }).click();
  const middle = map(page).locator('[data-middle]');
  await expect(middle).toContainText('Flour Agreement');
  await expect(map(page)).toContainText('is amended by');
  await expect(map(page)).toContainText('Clause 2.1 is replaced by the following:');
  // What speaks of the same has the words that both have.
  const same = library(page).getByRole('list', { name: 'Speaks of the same' }).getByRole('button', { name: /A morning at the mill/ });
  await expect(same).toContainText('ground');
  // A company is no text: it stands in the middle, and there is nothing to open.
  await library(page).getByRole('button', { name: /^Show all/ }).click();
  await library(page).getByRole('list', { name: 'How things belong together' }).getByRole('button', { name: /^Riverside Mill Ltd/ }).click();
  await expect(middle).toContainText('Riverside Mill Ltd.');
  await expect(middle).toHaveJSProperty('tagName', 'DIV');
  await expect(map(page).locator('[data-box]')).toHaveCount(2);
  await library(page).getByRole('button', { name: 'Back to Flour Agreement' }).click();
  await same.click();
  await expect(sheet(page).locator('.place')).toContainText('nut flour comes on another day');
});

test('what Agenity cannot read is known by its name, and says why', async ({ page }) => {
  await open(page);
  await expect(library(page).locator('section').last()).toContainText('Not read: 1 locked file, 1 scan or picture');
  await find(page, ASK.lease);
  await answer(page).locator('.name', { hasText: 'lease of the oven room.pdf' }).click();
  await expect(sheet(page)).toContainText('This file is a picture, also where it shows a text, and Agenity cannot read pictures yet. It knows only its name.');
  await expect(sheet(page).getByRole('link', { name: 'Open at GitHub' })).toHaveAttribute('href', /lease%20of%20the%20oven%20room\.pdf$/);
});

// A contract that was printed as PDF. Two of its pages are said to come from a scanner here, and one is only a picture.
const scanned = () => {
  for (const [id, o] of Object.entries(api.library.shop.open) as any) if (id.includes('mill%20lane.pdf')) o.left = { scanned: 2, scans: 1 };
};
const clauseOf = (page: Page) => answer(page).locator('.text', { hasText: 'The roof, the outer walls' });

test('a clause of a PDF is found, opened at its place, and says when a scanner has read it', async ({ page }) => {
  await open(page);
  await find(page, ASK.roof);
  await clauseOf(page).click();
  await expect(sheet(page).locator('.place')).toContainText('5.2 The roof, the outer walls, the pipes and the heating boiler');
  await expect(sheet(page)).not.toContainText('scanner');
  await page.keyboard.press('Escape');
  scanned();
  await page.reload();
  await find(page, ASK.roof);
  await clauseOf(page).click();
  await expect(sheet(page)).toContainText('2 pages of it were read by a scanner. Letters and numbers can be wrong there, so look at the file before you rely on them.');
  await expect(sheet(page)).toContainText('Not shown here: 1 page that is a picture.');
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
  await expect(library(page).locator('section').last()).toContainText('The Git server does not answer.');
  await find(page, ASK.times);
  await expect(answer(page)).toContainText('Not everything was looked through: the tickets. The Git server does not answer.');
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

/** The library as it is before its Git server has been read. */
const before = (library: any, not_asked: any[]) => ({ ...structuredClone(BAKERY), library: { repo: BAKERY.library.repo, sources: [], newest: [], ...library }, search: { [ASK.times]: { results: [], unknown: ['18', '00'], not_asked } } });

test('while the Git server starts, or the first reading runs, nobody reads that there is nothing, and the answer comes by itself', async ({ page }) => {
  const why = 'The Git server of this project is starting. What it has is read in a moment.';
  api.library.shop = before({ starts: true }, [{ source: 'repository', why }, { source: 'tickets', why }]);
  await open(page);
  await expect(library(page).getByRole('heading', { name: 'Agenity is starting' })).toBeVisible();
  await find(page, ASK.times);
  await expect(answer(page).getByRole('heading', { name: 'The answer comes in a moment' })).toBeVisible();
  await expect(library(page)).not.toContainText(/nothing|nowhere|Not everything|Try again/);
  api.library.shop = before({ sources: [{ source: 'tickets', count: { ticket: 3 }, read: NOW }] }, [{ source: 'repository', why: 'It has not been read yet.' }]);
  await expect(answer(page)).toContainText('Agenity still reads the project.', { timeout: 6000 });
  await expect(library(page)).not.toContainText(/nothing about|nowhere|Not everything|Try again/);
  // The answer stands in the repository. It does not wait for the tickets.
  api.library.shop = structuredClone(BAKERY);
  api.library.shop.library.sources = api.library.shop.library.sources.filter((s: any) => s.source === 'repository');
  await expect(answer(page).getByRole('list', { name: 'Answer' })).toBeVisible({ timeout: 6000 });
  await expect(answer(page).locator('.name b').first()).toContainText('0002');
  const searches = () => api.calls.filter((c) => c.includes('/memory/search')).length, had = searches();
  api.library.shop = structuredClone(BAKERY);
  await expect.poll(searches, { timeout: 6000 }).toBe(had + 1); // now with the tickets
  await page.waitForTimeout(2500);
  expect(searches(), 'nobody asks without a reason').toBe(had + 1);

  // What was read before the start is there all the while.
  api.library.shop.library.starts = true;
  await page.reload();
  await expect(library(page)).toContainText('Here stands what was read before.');
  await expect(answer(page).getByRole('list', { name: 'Answer' })).toBeVisible();
});

/** The daemon has read the project again, and somebody comes back to the page. */
async function readAgain(page: Page, minutes: number, change = () => {}) {
  const read = new Date(Date.parse(NOW) + minutes * 60_000).toISOString();
  change();
  for (const s of api.library.shop.library.sources) s.read = read;
  for (const a of Object.values(api.library.shop.search) as any[]) a.read = read;
  await page.clock.setFixedTime(read);
  await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));
}

test('an answer belongs to what was read: when a source is read again, the open question is asked again, and nothing jumps', async ({ page }) => {
  const whole = structuredClone(BAKERY.search[ASK.allergens]);
  api.library.shop.search[ASK.allergens] = { results: [], unknown: ['allergens'], read: NOW };
  await open(page, WIDTHS[0]);
  await find(page, ASK.allergens);
  await expect(answer(page).getByRole('heading', { name: 'I find nothing about this' })).toBeVisible();
  await expect(answer(page)).toContainText('From what was read this minute.');
  const news = answer(page).getByRole('status');
  await expect(news).toHaveText('');

  // An agent writes it down, and the page has it without a hand.
  await readAgain(page, 5, () => { api.library.shop.search[ASK.allergens] = structuredClone(whole); });
  const hits = answer(page).getByRole('list', { name: 'Answer' }).locator('> li');
  await expect(hits.first()).toBeVisible();
  await expect(news).toHaveText('This answer is new.');
  expect(await hits.count()).toBeGreaterThan(1);

  // Nothing about it has changed: the same answer stands there, and the question asked anew has no news.
  await find(page, ASK.times);
  await expect(hits.first()).toBeVisible();
  await find(page, ASK.allergens);
  await expect(news).toHaveText('');
  await page.addStyleTag({ content: '* { overflow-anchor: none !important; }' }); // not every browser holds the place by itself
  const last = hits.last(), button = last.getByRole('button').first();
  await button.focus();
  await last.evaluate((e) => { e.scrollIntoView({ block: 'start' }); (window as any).stays = e; });
  const at = (await last.boundingBox())!.y, searches = () => api.calls.filter((c) => c.includes('/memory/search')).length;
  const had = searches();
  await readAgain(page, 10);
  await expect.poll(searches).toBe(had + 1);
  await expect(news).toHaveText('');
  expect(await last.evaluate((e) => e === (window as any).stays)).toBe(true);

  // Something new stands before it: what one reads stays where it is, and so does the keyboard.
  const more = { ...structuredClone(whole.results[0]), id: 'file:docs/adr/0009-hours.md@0123456789ab#L1-L3', title: '0009: Half hours in the summer too' };
  await readAgain(page, 15, () => { api.library.shop.search[ASK.allergens].results.unshift(more); });
  await expect(hits.first()).toContainText('0009');
  await expect(news).toHaveText('This answer is new.');
  expect(Math.abs((await last.boundingBox())!.y - at), 'it has moved under the eyes').toBeLessThan(2);
  await expect(button).toBeFocused();

  // What the keyboard is on goes away. And a server that fails takes no answer away.
  await readAgain(page, 20, () => { api.library.shop.search[ASK.allergens].results = [more]; });
  await expect(hits).toHaveCount(1);
  await expect(library(page)).toBeFocused();
  let failed = 0;
  await page.route(/\/memory\/search/, (r) => { failed++; return r.fulfill({ status: 500, contentType: 'application/json', body: '{"error":"The library cannot be read now. The log says why."}' }); });
  await readAgain(page, 25);
  await expect.poll(() => failed).toBe(1);
  await page.waitForTimeout(200);
  await expect(hits).toHaveCount(1);
  await expect(answer(page).getByRole('alert')).toHaveCount(0);
});

test('what could not be read is said, and one press asks again', async ({ page }) => {
  const why = 'GitHub does not answer.';
  api.library.shop = before({ sources: [{ source: 'repository', count: {}, said: why }, { source: 'tickets', count: { ticket: 11 }, read: NOW }] }, [{ source: 'repository', why }]);
  await open(page);
  await expect(library(page)).toContainText('GitHub does not answer.');
  const asks = library(page).getByRole('button', { name: 'Try again' }), posts = () => api.calls.filter((c) => c.includes('POST') && c.includes('/memory/read')).length;
  await asks.press('Enter');
  await expect.poll(posts).toBe(1);
  await expect(asks, 'it is still so').toBeFocused();
  await find(page, ASK.times);
  await expect(answer(page).getByRole('heading', { name: 'I find nothing about this in what I could read' })).toBeVisible();
  await expect(answer(page)).toContainText('Not everything was looked through: the repository. GitHub does not answer.');
  await expect(answer(page)).not.toContainText('stand nowhere');
  api.library.shop.reads = () => { Object.assign(api.library.shop, structuredClone(BAKERY)); };
  await asks.press('Enter');
  await expect(answer(page).getByRole('list', { name: 'Answer' })).toBeVisible();
  await expect(asks).toHaveCount(0);
  await expect(library(page), 'the keyboard goes on from here').toBeFocused();
});

for (const size of WIDTHS) for (const look of ['light', 'dark']) {
  test(`how it looks before all is read (${size[0]}, ${look})`, async ({ page }, info) => {
    const why = 'GitHub does not answer. Check the address and the connection, and try again.';
    api.library.shop = before({ starts: true }, []);
    await open(page, size, look);
    await expect(library(page).getByRole('heading', { name: 'Agenity is starting' })).toBeVisible();
    await page.screenshot({ path: info.outputPath(`${size[0]}-${look}-1-starts.png`) });
    await find(page, ASK.times);
    await expect(answer(page).getByRole('heading', { name: 'The answer comes in a moment' })).toBeVisible();
    await page.screenshot({ path: info.outputPath(`${size[0]}-${look}-2-soon.png`) });
    api.library.shop = before({ sources: [{ source: 'repository', count: {}, said: why }, { source: 'tickets', count: { ticket: 11 }, read: NOW }] }, [{ source: 'repository', why }]);
    await page.reload();
    await expect(answer(page).getByRole('button', { name: 'Try again' })).toBeVisible();
    expect((await answer(page).getByRole('button', { name: 'Try again' }).boundingBox())!.height).toBeGreaterThanOrEqual(44);
    expect(await paleTexts(page, '[data-testid="library"]')).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(size[0]);
    await page.screenshot({ path: info.outputPath(`${size[0]}-${look}-3-fails.png`) });
    // An answer that is another one, since something new was read.
    api.library.shop = structuredClone(BAKERY);
    api.library.shop.search[ASK.allergens] = { results: [], unknown: ['allergens'], read: NOW };
    await page.reload();
    await find(page, ASK.allergens);
    await expect(answer(page).getByRole('heading', { name: 'I find nothing about this' })).toBeVisible();
    await readAgain(page, 5, () => { api.library.shop.search[ASK.allergens] = structuredClone(BAKERY.search[ASK.allergens]); });
    await expect(answer(page).getByRole('status')).toHaveText('This answer is new.');
    expect(await paleTexts(page, '[data-testid="library"]')).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(size[0]);
    await page.screenshot({ path: info.outputPath(`${size[0]}-${look}-4-again.png`) });
  });
}

// The built-in Git server is a stand-in here: it has the files of one private repository, and answers only from the
// moment on that the test says so.
const GITEA = `#!/usr/bin/env node
const fs = require('fs'), path = require('path'), args = process.argv.slice(2), dir = path.dirname(args[args.indexOf('--config') + 1]);
if (!args.includes('web')) process.exit(0);
const port = Number(/HTTP_PORT = (\\d+)/.exec(fs.readFileSync(dir + '/app.ini', 'utf8'))[1]);
const stands = () => require('http').createServer((asked, answer) => {
  const url = new URL(asked.url, 'http://x'), at = url.pathname, is = (full_name) => ({ id: full_name.length, full_name, private: true });
  const all = () => fs.readdirSync(dir + '/repositories/agenity').map((name) => is('agenity/' + name.replace(/.git$/, '')));
  if (at.startsWith('/assets/')) return fs.readFile(dir + '/custom/public' + at, (no, file) => { answer.writeHead(no ? 404 : 200).end(no ? '' : file); }); // with it the server shows who it is
  if (!asked.headers.authorization && at !== '/api/v1/version') return answer.writeHead(401, { 'www-authenticate': 'Basic realm="Gitea"' }).end();
  if (at.startsWith('/api/')) {
    const [, repo] = /^.api.v1.repos.(agenity.[^/]+)$/.exec(at) || [], asks = asked.method + ' ' + at;
    if (/^GET .api.v1.users.[^/]+$/.test(asks)) return answer.writeHead(404).end(); // no project has an account yet
    const says = repo ? is(repo) : /^POST .*.tokens$/.test(asks) ? { sha1: 'a'.repeat(40) } : at === '/api/v1/user' ? { login: 'agenity' } : at.endsWith('/search') ? { data: url.searchParams.get('page') > 1 ? [] : all() } : [];
    return answer.writeHead(200, { 'content-type': 'application/json' }).end(JSON.stringify(says));
  }
  fs.readFile(dir + '/repositories' + at.replace(/^(.[^/]+.[^/.]+)(?:.git)?[/]/, '$1.git/'), (no, file) => { answer.writeHead(no ? 404 : 200).end(no ? '' : file); });
}).listen(port, '127.0.0.1');
const waits = () => (fs.existsSync(dir + '/stands') ? stands() : setTimeout(waits, 20));
waits();
`;

test.describe('with the real program', () => {
  test.skip(notBuilt, 'the program is not built');
  let bin = '';
  test.beforeEach(() => { bin = mkdtempSync(join(tmpdir(), 'agenity-gitea-')); });
  test.afterEach(async () => { await endAll(); rmSync(bin, { recursive: true, force: true }); });

  test('a Git server that starts slowly: the page waits for it, and has the answer without a hand', async ({ page }) => {
    test.setTimeout(120_000);
    writeFileSync(join(bin, 'gitea'), GITEA);
    chmodSync(join(bin, 'gitea'), 0o755);
    const a = await program('none', { PATH: `${bin}:${process.env.PATH}` });
    // Somebody has used it before: it has an account and a project.
    const own = join(a.home, 'state', 'built-in-git'), clones = join(a.home, 'state', 'workspaces'), shop = join(clones, 'embedded-shop'), inner = createServer();
    await new Promise<void>((done) => inner.listen(0, '127.0.0.1', done));
    const port = (inner.address() as AddressInfo).port;
    await new Promise((done) => inner.close(done));
    mkdirSync(join(own, 'repositories', 'agenity'), { recursive: true });
    writeFileSync(join(own, 'app.ini'), `HTTP_PORT = ${port}\n`);
    writeFileSync(join(own, 'credentials.json'), JSON.stringify({ clone_url_base: `http://127.0.0.1:${port}`, admin_user: 'agenity', admin_pass: 'made up' }));
    const git = (...args: string[]) => execFileSync('git', ['-c', 'user.name=Ann', '-c', 'user.email=ann@example.org', '-c', 'commit.gpgsign=false', ...args]);
    mkdirSync(join(shop, 'docs', 'adr'), { recursive: true });
    writeFileSync(join(shop, 'docs', 'adr', '0001-orders.md'), '# 0001: Orders close at 18:00\n\nWhy do orders close at 18:00? The oven needs the night for the sourdough.\n');
    git('init', '-q', '-b', 'main', shop);
    git('-C', shop, 'add', 'docs');
    git('-C', shop, 'commit', '-q', '-m', 'When orders close');
    const bare = join(own, 'repositories', 'agenity', 'shop.git');
    git('clone', '-q', '--bare', shop, bare);
    git('-C', bare, 'update-server-info');
    git('-C', shop, 'remote', 'add', 'origin', `http://127.0.0.1:${port}/agenity/shop.git`);
    await a.restart('SIGTERM');
    const from = a.said.length;
    const started = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'mine', agent: 'sovereign-shell', cwd: shop }) });
    expect(started.status, await started.text()).toBe(201);

    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.setViewportSize({ width: 1360, height: 860 });
    await page.goto(`http://localhost:${a.port}/app/#/library`);
    await expect(library(page).getByRole('heading', { name: 'Agenity is starting' })).toBeVisible(soon);
    await find(page, 'Why do orders close at 18:00?');
    await expect(answer(page).getByRole('heading', { name: 'The answer comes in a moment' })).toBeVisible();
    await page.waitForTimeout(3000); // longer than from one look to the next
    await expect(library(page)).not.toContainText(/127\.0\.0\.1|does not answer|nothing|Try again/);
    expect(a.said.slice(from), 'nobody has asked it').not.toMatch(/could not be read|does not answer/);

    writeFileSync(join(own, 'stands'), '');
    await expect(answer(page).getByRole('list', { name: 'Answer' })).toContainText('Orders close at 18:00', soon);
    await expect(library(page)).toContainText('Read this minute');
    await expect(library(page)).not.toContainText(/127\.0\.0\.1|does not answer|Agenity is starting|Try again/);
    await answer(page).locator('.text').first().click();
    await expect(sheet(page)).toContainText('The oven needs the night');
    await expect(sheet(page).getByRole('link')).toHaveCount(0); // no person gets to this server
    await expect(sheet(page)).not.toContainText('127.0.0.1');
    await page.keyboard.press('Escape');

    // The next start: what was read before is there at once, and what is new comes as soon as the server stands.
    writeFileSync(join(shop, 'docs', 'adr', '0002-till.md'), '# 0002: The till is green\n\nWhy is the till green? Nobody overlooks it beside the ovens.\n');
    git('-C', shop, 'add', 'docs');
    git('-C', shop, 'commit', '-q', '-m', 'The colour of the till');
    git('-C', shop, 'push', '-q', bare, 'main');
    git('-C', bare, 'update-server-info');
    rmSync(join(own, 'stands'));
    await a.restart('SIGTERM');
    await page.reload();
    await expect(library(page)).toContainText('Here stands what was read before.', soon);
    await expect(answer(page).getByRole('list', { name: 'Answer' })).toContainText('Orders close at 18:00');
    await find(page, 'Why is the till green beside the ovens?');
    await expect(answer(page).getByRole('heading', { name: 'The answer comes in a moment' })).toBeVisible();
    writeFileSync(join(own, 'stands'), '');
    await expect(answer(page).getByRole('list', { name: 'Answer' })).toContainText('The till is green', soon);

    // A project that comes while Agenity runs is read when somebody looks at it, with its tickets, and not at the next turn of a clock.
    const bakery = join(clones, 'embedded-bakery');
    mkdirSync(join(bakery, 'docs', 'adr'), { recursive: true });
    writeFileSync(join(bakery, 'docs', 'adr', '0001-bread.md'), '# 0001: Bread is weighed\n\nWhy is bread weighed? The law wants the weight on each label.\n');
    git('init', '-q', '-b', 'main', bakery);
    git('-C', bakery, 'add', 'docs');
    git('-C', bakery, 'commit', '-q', '-m', 'The weight');
    git('clone', '-q', '--bare', bakery, join(own, 'repositories', 'agenity', 'bakery.git'));
    git('-C', join(own, 'repositories', 'agenity', 'bakery.git'), 'update-server-info');
    git('-C', bakery, 'remote', 'add', 'origin', `http://127.0.0.1:${port}/agenity/bakery.git`);
    const second = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'baker', team: 'bakery', agent: 'sovereign-shell', cwd: bakery }) });
    expect(second.status, await second.text()).toBe(201);
    await page.goto(`http://localhost:${a.port}/app/?project=bakery#/library/${encodeURIComponent('Why is bread weighed?')}`);
    await expect(answer(page).getByRole('list', { name: 'Answer' })).toContainText('Bread is weighed', soon);
    await expect(library(page).getByRole('listitem').filter({ hasText: /^\s*Tickets/ })).toContainText('Read this minute', soon);
    await expect(library(page)).not.toContainText(/till|sourdough/);
  });

  // With the Git server that Agenity brings, where AGENITY_REAL_GITEA names a folder with the program gitea.
  test('a new project at the built-in Git server: what an agent has pushed there is found by a question', async ({ page }) => {
    const real = process.env.AGENITY_REAL_GITEA;
    test.skip(!real, 'AGENITY_REAL_GITEA names no folder with the program gitea');
    test.setTimeout(180_000);
    const a = await program('none', { PATH: `${real}:${process.env.PATH}` }, [
      'mkdir -p docs/adr',
      "printf '# 0001: Orders close at 18:00\\n\\nWhy do orders close at 18:00? The oven needs the night for the sourdough.\\n' > docs/adr/0001-orders.md",
      "git add docs && git -c user.name=Ann -c user.email=ann@example.org commit -q -m 'When orders close' && git push -q origin HEAD && touch \"$HOME/work/pushed\"",
    ].join('\n') + '\n');
    const started = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'mine', agent: 'sovereign-shell', provider_id: 'embedded', cwd: '/home/chepherd/repos/ann/shop' }) });
    expect(started.status, await started.text()).toBe(201);
    await expect.poll(() => a.has('pushed'), { message: 'the agent has pushed', ...soon }).toBe(true);

    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.setViewportSize({ width: 1360, height: 860 });
    await page.goto(`http://localhost:${a.port}/app/#/library`);
    await find(page, 'Why do orders close at 18:00?');
    await expect(answer(page).getByRole('list', { name: 'Answer' })).toContainText('Orders close at 18:00', soon);
    await expect(library(page).getByRole('listitem').filter({ hasText: 'Read this minute' })).toHaveCount(2, soon); // the repository and the tickets
    await expect(library(page)).not.toContainText(/127\.0\.0\.1|private|connect your account|could not|Try again/);
    expect(a.said).not.toMatch(/could not read Username|the memory of .*: /);
  });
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
    test(`contracts and prices, ${size[0]} wide, ${look}`, async ({ page }, info) => {
      await open(page, size, look);
      const shot = async (name: string) => { await page.mouse.move(1, 1); await page.waitForTimeout(250); await page.screenshot({ path: info.outputPath(`${size[0]}-${look}-${name}.png`) }); };
      const wide = () => page.evaluate(() => document.documentElement.scrollWidth - innerWidth);
      await find(page, ASK.late);
      await expect(byName(page, /Flour Agreement/)).toBeVisible();
      await box(page).evaluate((e) => e.scrollIntoView({ block: 'start' }));
      await shot('1-late');
      await byName(page, /Flour Agreement/).locator('.text', { hasText: '2.1' }).click();
      await expect(sheet(page).locator('.place')).toBeInViewport();
      await shot('2-clause');
      expect(await paleTexts(page, '[data-testid=library-source]')).toEqual([]);
      await sheet(page).getByRole('button', { name: 'How it belongs together' }).click();
      await expect(map(page).locator('[data-middle]')).toContainText('Flour Agreement');
      await library(page).getByRole('heading', { name: 'How things belong together' }).evaluate((e) => e.scrollIntoView({ block: 'start' }));
      await shot('3-together');
      await library(page).getByRole('heading', { name: 'Speaks of the same' }).evaluate((e) => e.scrollIntoView({ block: 'end' }));
      await page.mouse.wheel(0, 300);
      await shot('4-same');
      expect(await paleTexts(page, '[data-testid=library]')).toEqual([]);
      expect(await wide()).toBeLessThanOrEqual(0);
      await find(page, ASK.sack);
      await answer(page).locator('.text', { hasText: 'Price of a sack' }).click();
      await expect(sheet(page).locator('table')).toBeVisible();
      await shot('5-prices');
      await page.keyboard.press('Escape');
      await find(page, ASK.lease);
      await answer(page).locator('.name', { hasText: 'lease of the oven room.pdf' }).click();
      await expect(sheet(page)).toContainText('cannot read pictures yet');
      await shot('6-unread');
      await page.keyboard.press('Escape');
      scanned();
      await find(page, ASK.roof);
      await clauseOf(page).click();
      await expect(sheet(page).locator('.place')).toBeInViewport();
      await shot('8-printed');
      expect(await paleTexts(page, '[data-testid=library-source]')).toEqual([]);
      await page.keyboard.press('Escape');
      await library(page).getByRole('heading', { name: 'Sources' }).evaluate((e) => e.scrollIntoView({ block: 'end' }));
      await page.mouse.wheel(0, 400);
      await shot('7-sources');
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
