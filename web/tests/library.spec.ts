// The page Library (docs/adr/0036): one asks, and gets the places that speak of it; how things belong together; and
// from where all this comes. The stand-in answers with library.json, which the program itself writes about a made-up
// bakery (internal/memory/page_test.go), so an answer that changes there is seen here.
import { execFileSync } from 'node:child_process';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer, type AddressInfo } from 'node:net';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { expect, test, type Locator, type Page } from '@playwright/test';
import { around, boxes, called, lines, pieces, rows, said, server, when } from '../src/lib/library.js';
import { paleTexts } from './contrast';
import { GITEA } from './own-git';
import { bar, go, place, tab } from './page';
import { endAll, notBuilt, program, soon, type Program } from './program';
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

async function open(page: Page, size: readonly [number, number] = WIDTHS[2], look = 'light', part = 'Files') {
  await page.setViewportSize({ width: size[0], height: size[1] });
  await page.clock.setFixedTime(NOW);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, look);
  await page.goto(api.url + '/app/#agents');
  await expect(bar(page)).toBeVisible();
  await go(page, 'Library');
  await tab(page, part).click();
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
  await expect(sheet(page).getByRole('link', { name: 'Open at github.com' })).toHaveAttribute('href', BAKERY.open[first.id].url);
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

test('an Arabic clause begins at the right, also on an English page, and an English one at the left', async ({ page }) => {
  const own = JSON.parse(JSON.stringify(BAKERY)), [first, second] = own.search[ASK.allergens].results;
  const arabic = 'يتحمل المؤجر إصلاح السقف والجدران.', english = 'The landlord repairs the roof and the walls.';
  Object.assign(first, { head: 'المادة 2: الإصلاحات', text: arabic, parts: [{ text: arabic }] });
  Object.assign(second, { head: 'Clause 2', text: english, parts: [{ text: english }] });
  own.open[first.id] = { ...own.open[first.id], passages: [{ text: arabic, place: first.id.split('#')[1] }, { text: english, place: 'x' }] };
  api.library.shop = own;
  await open(page);
  await find(page, ASK.allergens);
  /** On which side of its first letter the full stop stands, and where the text begins in its box. */
  const lies = (words: Locator) => words.evaluate((el) => {
    const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT), all: Text[] = [];
    while (walk.nextNode()) if ((walk.currentNode as Text).data.trim()) all.push(walk.currentNode as Text);
    const at = (t: Text, i: number) => { const r = document.createRange(); r.setStart(t, i); r.setEnd(t, i + 1); return r.getBoundingClientRect(); };
    const last = all.at(-1)!, a = at(all[0], 0), z = at(last, last.data.trimEnd().length - 1), box = el.getBoundingClientRect();
    return [z.left < a.left ? 'to the left' : 'to the right', a.left - box.left < box.right - a.right ? 'from the left' : 'from the right'];
  });
  const answers = answer(page).getByRole('list', { name: 'Answer' }).locator('.text span');
  await expect(answers.first()).toHaveText(arabic);
  expect(await lies(answers.first())).toEqual(['to the left', 'from the right']);
  expect(await lies(answers.filter({ hasText: english }))).toEqual(['to the right', 'from the left']);
  await answers.first().click();
  await expect(sheet(page)).toContainText(english);
  expect(await lies(sheet(page).getByText(arabic))).toEqual(['to the left', 'from the right']);
  expect(await lies(sheet(page).getByText(english))).toEqual(['to the right', 'from the left']);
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

test('how things belong together: each line has its word, its sentence is one tap away, and a tap goes there and back', async ({ page }) => {
  await open(page, WIDTHS[2], 'light', 'Relations');
  const of = BAKERY.related[BAKERY.library.center.replace(/[@#].*/, '')];
  await expect(map(page).locator('[data-middle]')).toContainText(called(of.thing));
  const seen = map(page).locator('[data-box]');
  const { up, down } = boxes(of), all = [...up.slice(0, 3), ...down.slice(0, 3)];
  await expect(seen).toHaveCount(all.length);
  expect(new Set(all.map((b) => b.id)).size).toBe(all.length); // each thing once
  // Its name, and the sentence that says it in its title, or a name that is this sentence.
  for (const [i, b] of all.entries()) { await expect(seen.nth(i)).toContainText(called(b)); await expect(seen.nth(i).locator('.box')).toHaveAttribute('title', new RegExp((b.quote || b.title).slice(0, 20).replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))); }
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
  for (const [i, line] of [...of.up, ...of.down].entries()) await expect(every.nth(i), 'the whole sentence').toContainText(line.quote);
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
  await expect(page).toHaveURL(/#\/agents\/chat\/lead$/);
  await expect(sheet(page)).toHaveCount(0);
  await expect(library(page)).toHaveCount(0);
  await expect(inChat(page)).toBeInViewport();
  await expect(inChat(page)).toBeFocused();
  await page.goBack();
  await expect(page).toHaveURL(asked);
  await expect(sheet(page)).toHaveCount(0);
  await expect(answer(page).locator('.name').first()).toContainText('The order page');
  // Whoever goes to that conversation later is not led to the message again.
  await place(page, 'Agents').click();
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
  await expect(map(page).getByRole('button', { name: /is amended by/ })).toHaveAttribute('title', /Clause 2\.1 is replaced by the following:/);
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
  await open(page, WIDTHS[2], 'light', 'Sources');
  const from = page.getByTestId('library-sources');
  await expect(from).toContainText('Not read: 2 files');
  await from.getByRole('button', { name: /^Repository/ }).click(); // which of them, and why, is one tap away
  await expect(from).toContainText('Not read: 1 locked file, 1 scan that is still to be read');
  await tab(page, 'Files').click();
  await find(page, ASK.lease);
  await answer(page).locator('.name', { hasText: 'lease of the oven room.pdf' }).click();
  await expect(sheet(page)).toContainText('The pages of this file are pictures, and none of them is read yet. Until then Agenity knows only its name.');
  await expect(sheet(page).getByRole('link', { name: 'Open at github.com' })).toHaveAttribute('href', /lease%20of%20the%20oven%20room\.pdf$/);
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
  await expect(page).not.toHaveURL(/document/); // it closes by a step back, and that comes a moment later
  scanned();
  await page.reload();
  await find(page, ASK.roof);
  await clauseOf(page).click();
  await expect(sheet(page)).toContainText('2 pages of it were read by a scanner. Letters and numbers can be wrong there, so look at the file before you rely on them.');
  await expect(sheet(page)).toContainText('Not shown here: 1 page that is a picture and not read yet.');
});

// Pages that are pictures: they are read behind everything else, and the page says how far that is.
const scans = (page: Page) => page.getByTestId('library-sources').getByRole('listitem').filter({ hasText: /^\s*Scans/ });
const gets = (page: Page) => scans(page).getByRole('button', { name: /^(Fetch|Try again)/ });
const comesBack = (page: Page) => page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')));

test('scans: how many pages are still to come, and an open question is asked again when more of them is read', async ({ page }) => {
  const about = api.library.shop.library;
  about.scans = { files: 2, pages: 40, waiting: 28, here: true };
  await open(page, WIDTHS[2], 'light', 'Sources');
  await expect(scans(page)).toContainText('12 of 40 read');
  await expect(scans(page).getByRole('meter')).toHaveAttribute('aria-valuenow', '30');
  await expect(scans(page)).toContainText('Agenity reads them one after the other, behind the work of the agents.');
  await expect(gets(page)).toHaveCount(0);
  const wanted = 'Where does the oven stand?';
  await tab(page, 'Files').click();
  await find(page, wanted);
  await expect(answer(page)).toContainText('I find nothing about this');
  about.scans.waiting = 27;
  api.library.shop.search[wanted] = structuredClone(api.library.shop.search[ASK.roof]);
  await comesBack(page);
  await expect(clauseOf(page)).toBeVisible();
  await tab(page, 'Sources').click();
  await expect(scans(page)).toContainText('13 of 40 read');
  about.scans.by = 'Dale';
  await comesBack(page);
  await expect(scans(page)).toContainText('Dale reads them one after the other');
  Object.assign(about.scans, { nobody: 'it is switched off', here: false });
  await comesBack(page);
  await expect(scans(page)).toContainText('Nobody reads pages that are pictures for this project: it is switched off. You can choose somebody under Connectors.');
  Object.assign(about.scans, { nobody: undefined, here: true });
  about.scans.tight = true;
  await comesBack(page);
  await expect(scans(page)).toContainText('so these pages wait. It goes on by itself as soon as there is room.');
  about.scans = { pages: 40, waiting: 0, here: true };
  await comesBack(page);
  await expect(scans(page)).toHaveCount(0); // nothing is to come, and nothing to say
});

test('scans: what it takes to read them comes with one press, and its size is said before', async ({ page }) => {
  const about = api.library.shop.library;
  about.scans = { files: 1, pages: 12, waiting: 12, here: false };
  await open(page, WIDTHS[2], 'light', 'Sources');
  await expect(scans(page)).toContainText('This Agenity came without what it takes to read pictures');
  await expect(gets(page)).toHaveCount(0);
  about.scans.size = 42334661;
  await comesBack(page);
  await expect(scans(page)).toContainText('To read them, Agenity needs 42 MB more, once.');
  let presses = 0;
  api.library.shop.fetches = () => { presses++; Object.assign(about.scans, { fetches: true, came: 12e6, said: undefined }); };
  await scans(page).getByRole('button', { name: 'Fetch 42 MB and read them' }).click();
  await expect(scans(page)).toContainText('12 of 42 MB');
  await expect(gets(page)).toHaveCount(0);
  Object.assign(about.scans, { fetches: false, came: 12e6, said: 'It could not be fetched. Is there a way to the internet where Agenity runs? Try again in a moment.' });
  await expect(scans(page).getByRole('alert')).toContainText('It could not be fetched. Is there a way to the internet where Agenity runs?'); // by itself, every two seconds
  await scans(page).getByRole('button', { name: 'Try again' }).click();
  await expect(scans(page)).toContainText('12 of 42 MB');
  await expect(scans(page).getByRole('alert')).toHaveCount(0);
  expect(presses).toBe(2);
  about.scans = { files: 1, pages: 12, waiting: 12, here: true };
  await expect(scans(page)).toContainText('0 of 12 read');
  await expect(scans(page)).toContainText('What is read can be found at once.');
});

const leaseOf = (kind: 'open' | 'closed') => Object.entries(api.library.shop.open as Record<string, any>).filter(([id]) => id.includes(kind === 'open' ? 'mill%20lane.pdf' : 'oven%20room.pdf')).map(([, o]) => o);

test('scans: an open file says how far it is read, and its text changes only when one wants it', async ({ page }) => {
  for (const o of leaseOf('open')) Object.assign(o, { left: { read: 1, scans: 4 }, scans: { files: 1, pages: 5, waiting: 4, here: true } });
  await open(page);
  await find(page, ASK.roof);
  await page.clock.install({ time: NOW });
  await clauseOf(page).click();
  await expect(sheet(page)).toContainText('Agenity has read one page of it from its picture. Letters and numbers can be wrong there');
  await expect(sheet(page)).toContainText('1 of 5 read');
  await expect(sheet(page)).toContainText('Not shown here: 4 pages that are pictures and not read yet.');
  for (const o of leaseOf('open')) o.scans.waiting = 3;
  await page.clock.fastForward(10_500);
  await expect(sheet(page)).toContainText('2 of 5 read');
  await expect(sheet(page)).not.toContainText('More of it was read since.'); // its text is the same
  for (const o of leaseOf('open')) {
    Object.assign(o, { left: { read: 3, scans: 2 }, scans: { files: 1, pages: 5, waiting: 2, here: true } });
    o.passages = [...(o.passages ?? []), { place: 'art_99', text: '99 The oven stands on the left.' }];
  }
  await page.clock.fastForward(10_500);
  await expect(sheet(page)).toContainText('3 of 5 read');
  await expect(sheet(page)).not.toContainText('The oven stands on the left.');
  await sheet(page).getByRole('button', { name: 'Show it' }).click();
  await expect(sheet(page)).toContainText('The oven stands on the left.');
  await expect(sheet(page)).toContainText('Agenity has read 3 pages of it from their pictures.');
  await expect(sheet(page)).not.toContainText('More of it was read since.');
});

test('scans: a file of which nothing is read yet opens with its text as soon as there is one', async ({ page }) => {
  for (const o of leaseOf('closed')) o.scans = { files: 1, pages: 2, waiting: 2, here: false, size: 42334661 };
  let presses = 0;
  api.library.shop.fetches = () => { presses++; for (const o of leaseOf('closed')) Object.assign(o.scans, { fetches: true, came: 0 }); };
  await open(page);
  await find(page, ASK.lease);
  await page.clock.install({ time: NOW });
  await answer(page).locator('.name', { hasText: 'lease of the oven room.pdf' }).click();
  await expect(sheet(page)).toContainText('0 of 2 read');
  await sheet(page).getByRole('button', { name: 'Fetch 42 MB and read them' }).click();
  await expect(sheet(page)).toContainText('0 of 42 MB');
  expect(presses).toBe(1);
  for (const o of leaseOf('closed')) Object.assign(o, { unread: undefined, text: 'The oven room is let for one year.', left: { read: 1, scans: 1, dark: 2 }, scans: { files: 1, pages: 2, waiting: 1, here: true } });
  await page.clock.fastForward(2_500);
  await expect(sheet(page)).toContainText('The oven room is let for one year.');
  await expect(sheet(page)).toContainText('Not shown here: 1 page that is a picture and not read yet, 2 lines that could not be made out.');
});

test('from where it comes, and what could not be read', async ({ page }) => {
  await open(page, WIDTHS[2], 'light', 'Sources');
  const from = page.getByTestId('library-sources');
  await expect(from).toContainText('Repository');
  await expect(from).toContainText('4 decisions');
  await expect(from).toContainText('Read 12 minutes ago');
  api.library.shop.library.sources.find((s: any) => s.source === 'tickets').said = 'The Git server does not answer.';
  api.library.shop.search[ASK.times].not_asked = [{ source: 'tickets', why: 'The Git server does not answer.' }];
  await page.reload();
  await expect(page.getByTestId('library-sources')).toContainText('The Git server does not answer.');
  await tab(page, 'Files').click();
  await find(page, ASK.times);
  await expect(answer(page)).toContainText('Not everything was looked through: the tickets. The Git server does not answer.');
});

test('no repository, a first reading, a server that fails and one that is slow each say so', async ({ page }) => {
  delete api.library.shop;
  await open(page);
  await expect(library(page).getByRole('heading', { name: 'This project has no repository yet' })).toBeVisible();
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
  await expect(library(page).getByRole('heading', { name: 'Files of the project' })).toBeVisible();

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
  await expect(library(page)).toContainText('Not everything was looked through: the repository. GitHub does not answer.');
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

// The built-in Git server is a stand-in here, see own-git.ts.
/** It, as somebody has left it: with an account, and with the projects that are put there. */
async function builtIn(a: Program) {
  const own = join(a.home, 'state', 'built-in-git'), inner = createServer();
  await new Promise<void>((done) => inner.listen(0, '127.0.0.1', done));
  const port = (inner.address() as AddressInfo).port;
  await new Promise((done) => inner.close(done));
  mkdirSync(join(own, 'repositories', 'agenity'), { recursive: true });
  writeFileSync(join(own, 'app.ini'), `HTTP_PORT = ${port}\n`);
  writeFileSync(join(own, 'credentials.json'), JSON.stringify({ clone_url_base: `http://127.0.0.1:${port}`, admin_user: 'agenity', admin_pass: 'made up' }));
  const git = (...args: string[]) => execFileSync('git', ['-c', 'user.name=Ann', '-c', 'user.email=ann@example.org', '-c', 'commit.gpgsign=false', ...args]);
  return {
    stands: (yes = true) => (yes ? writeFileSync(join(own, 'stands'), '') : rmSync(join(own, 'stands'))),
    /** One more commit with these files. Gives back the folder of the project on this computer. */
    put(project: string, message: string, files: Record<string, string | Buffer>) {
      const folder = join(a.home, 'state', 'workspaces', `embedded-${project}`), bare = join(own, 'repositories', 'agenity', `${project}.git`), is = existsSync(folder);
      if (!is) git('init', '-q', '-b', 'main', folder);
      for (const [name, content] of Object.entries(files)) {
        mkdirSync(dirname(join(folder, name)), { recursive: true });
        writeFileSync(join(folder, name), content);
      }
      git('-C', folder, 'add', ...Object.keys(files));
      git('-C', folder, 'commit', '-q', '-m', message);
      if (is) git('-C', folder, 'push', '-q', bare, 'main');
      else {
        git('clone', '-q', '--bare', folder, bare);
        git('-C', folder, 'remote', 'add', 'origin', `http://127.0.0.1:${port}/agenity/${project}.git`);
      }
      git('-C', bare, 'update-server-info');
      return folder;
    },
  };
}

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
    const server = await builtIn(a);
    const shop = server.put('shop', 'When orders close', { 'docs/adr/0001-orders.md': '# 0001: Orders close at 18:00\n\nWhy do orders close at 18:00? The oven needs the night for the sourdough.\n' });
    await a.restart('SIGTERM');
    const from = a.said.length;
    const started = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'mine', agent: 'sovereign-shell', cwd: shop }) });
    expect(started.status, await started.text()).toBe(201);

    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.setViewportSize({ width: 1360, height: 860 });
    await page.goto(`http://localhost:${a.port}/app/#/library/files`);
    await expect(library(page).getByRole('heading', { name: 'Agenity is starting' })).toBeVisible(soon);
    await find(page, 'Why do orders close at 18:00?');
    await expect(answer(page).getByRole('heading', { name: 'The answer comes in a moment' })).toBeVisible();
    await page.waitForTimeout(3000); // longer than from one look to the next
    await expect(library(page)).not.toContainText(/127\.0\.0\.1|does not answer|nothing|Try again/);
    expect(a.said.slice(from), 'nobody has asked it').not.toMatch(/could not be read|does not answer/);

    server.stands();
    await expect(answer(page).getByRole('list', { name: 'Answer' })).toContainText('Orders close at 18:00', soon);
    await expect(library(page)).toContainText(/read this minute/i);
    await expect(library(page)).not.toContainText(/127\.0\.0\.1|does not answer|Agenity is starting|Try again/);
    await answer(page).locator('.text').first().click();
    await expect(sheet(page)).toContainText('The oven needs the night');
    await expect(sheet(page).getByRole('link')).toHaveCount(0); // no person gets to this server
    await expect(sheet(page)).not.toContainText('127.0.0.1');
    await page.keyboard.press('Escape');

    // The next start: what was read before is there at once, and what is new comes as soon as the server stands.
    server.put('shop', 'The colour of the till', { 'docs/adr/0002-till.md': '# 0002: The till is green\n\nWhy is the till green? Nobody overlooks it beside the ovens.\n' });
    server.stands(false);
    await a.restart('SIGTERM');
    await page.reload();
    await expect(library(page)).toContainText('Here stands what was read before.', soon);
    await expect(answer(page).getByRole('list', { name: 'Answer' })).toContainText('Orders close at 18:00');
    await find(page, 'Why is the till green beside the ovens?');
    await expect(answer(page).getByRole('heading', { name: 'The answer comes in a moment' })).toBeVisible();
    server.stands();
    await expect(answer(page).getByRole('list', { name: 'Answer' })).toContainText('The till is green', soon);

    // A project that comes while Agenity runs is read when somebody looks at it, with its tickets, and not at the next turn of a clock.
    const bakery = server.put('bakery', 'The weight', { 'docs/adr/0001-bread.md': '# 0001: Bread is weighed\n\nWhy is bread weighed? The law wants the weight on each label.\n' });
    const second = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'baker', team: 'bakery', agent: 'sovereign-shell', cwd: bakery }) });
    expect(second.status, await second.text()).toBe(201);
    await page.goto(`http://localhost:${a.port}/app/?project=bakery#/library/${encodeURIComponent('Why is bread weighed?')}`);
    await expect(answer(page).getByRole('list', { name: 'Answer' })).toContainText('Bread is weighed', soon);
    await tab(page, 'Sources').click();
    await expect(library(page).getByRole('listitem').filter({ hasText: /^\s*Tickets/ })).toContainText('Read this minute', soon);
    await expect(library(page)).not.toContainText(/till|sourdough/);
  });

  // With a real Neo4j, where NEO4J_URI is its address, and a real pgvector, where AGENITY_PGVECTOR_URL is one (docs/adr/0061).
  test('from a contract to the rules that touch it through its suppliers, with a real Neo4j beside it', async ({ page, browser }, info) => {
    const { NEO4J_URI, NEO4J_USERNAME, NEO4J_PASSWORD, AGENITY_PGVECTOR_URL, AGENITY_PGVECTOR_PASSWORD_FILE, AGENITY_MEANING_FILES } = process.env;
    test.skip(!NEO4J_URI, 'NEO4J_URI is the address of no Neo4j');
    test.setTimeout(240_000);
    const paper = await (await browser.newContext()).newPage();
    const printed = async (...pages: string[]) => {
      await paper.setContent(pages.map((text) => `<div style="break-after:page">${text}</div>`).join(''));
      return paper.pdf({ format: 'A4' });
    };
    writeFileSync(join(bin, 'gitea'), GITEA);
    chmodSync(join(bin, 'gitea'), 0o755);
    writeFileSync(join(bin, 'password'), NEO4J_PASSWORD!, { mode: 0o600 });
    const a = await program('none', {
      PATH: `${bin}:${process.env.PATH}`, AGENITY_NEO4J_URL: NEO4J_URI!, AGENITY_NEO4J_USER: NEO4J_USERNAME!, AGENITY_NEO4J_PASSWORD_FILE: join(bin, 'password'),
      ...(AGENITY_PGVECTOR_URL && { AGENITY_PGVECTOR_URL, AGENITY_PGVECTOR_PASSWORD_FILE: AGENITY_PGVECTOR_PASSWORD_FILE!, AGENITY_MEANING_FILES: AGENITY_MEANING_FILES! }),
    });
    const server = await builtIn(a);
    server.stands();
    const shop = server.put('shop', 'What the harbour works by', {
      'docs/contracts/supply.md': '# Supply Agreement\n\nContract No. C-2027-04 between Harbour Foods GmbH, Miller Grains Ltd. and Polar Storage B.V.\n\n## Delivery\n\nThe flour comes each Monday, and nobody has to be there for it.\n',
      'docs/audits/inspection.pdf': await printed('<h1>Inspection of the mill</h1><p>This was looked at on 3 November 2026.</p>', '<p>The mill belongs to Miller Grains Ltd.</p>', '<p>What was found stands in the Hygiene Audit Protocol.</p>'),
      'docs/audits/protocol.pdf': await printed('<h1>Hygiene Audit Protocol</h1><p>Two inspectors were there.</p>', '<p>Point 4 of the Food Safety Policy was not met.</p>'),
      'docs/rules/food.md': '# Food Safety Policy\n\nIt follows Regulation (EC) No 852/2004.\n',
      'docs/storage/lease.md': '# Lease of the cold store\n\nPolar Storage B.V. keeps to the Fire Protection Rules.\n',
      'docs/rules/fire.md': '# Fire Protection Rules\n\nDoors stay shut.\n',
      'docs/rules/parking.md': '# Parking Rules\n\nNobody parks at the ramp.\n',
    });
    await a.restart('SIGTERM');
    const started = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'mine', agent: 'sovereign-shell', cwd: shop }) });
    expect(started.status, await started.text()).toBe(201);

    const shot = (name: string) => page.screenshot({ path: info.outputPath(`1360-light-real-${name}.png`) });
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.setViewportSize({ width: 1360, height: 860 });
    await page.goto(`http://localhost:${a.port}/app/#/library/files`);
    await expect(async () => { // the texts are being read
      await find(page, 'What is agreed in contract C-2027-04 about the delivery?');
      await expect(map(page).locator('[data-middle]')).toContainText('Supply Agreement', { timeout: 3000 });
    }).toPass({ timeout: 60_000 });
    await tab(page, 'Sources').click();
    const stores = page.getByTestId('library-stores').getByRole('listitem');
    for (const name of ['Neo4j', ...(AGENITY_PGVECTOR_URL ? ['PostgreSQL with pgvector'] : [])]) await expect(stores.filter({ hasText: name }), a.said).toContainText('Connected.', { timeout: 60_000 });

    await page.goBack();
    await library(page).getByRole('button', { name: 'Follow it over several steps' }).click();
    await further(page).getByRole('combobox', { name: 'Through what' }).selectOption('company');
    await further(page).getByRole('combobox', { name: 'What it leads to' }).selectOption('rule');
    const food = further(page).getByRole('button', { name: /^Food Safety Policy/ });
    await expect(food).toContainText('through Miller Grains Ltd., 4 steps');
    await expect(further(page).getByRole('button', { name: /^Fire Protection Rules/ })).toContainText('through Polar Storage B.V., 3 steps');
    await expect(further(page)).not.toContainText('Parking');
    await food.click();
    const steps = further(page).getByRole('list', { name: 'The way to Food Safety Policy' }).getByRole('listitem');
    await expect(steps).toHaveCount(4);
    await expect(steps.nth(0)).toContainText('Supply Agreement names Miller Grains Ltd.');
    await expect(steps.nth(1)).toContainText('Page 2: “The mill belongs to Miller Grains Ltd.”');
    await expect(steps.nth(2)).toContainText('Page 3: “What was found stands in the Hygiene Audit Protocol.”');
    await expect(steps.nth(3)).toContainText('Page 2: “Point 4 of the Food Safety Policy was not met.”');
    await further(page).evaluate((e) => e.scrollIntoView({ block: 'start' }));
    await shot('1-steps');
    await steps.nth(2).getByRole('button').click();
    await expect(sheet(page)).toContainText('What was found stands in the Hygiene Audit Protocol.');
    await shot('2-its-page');
    await page.keyboard.press('Escape');
    await tab(page, 'Sources').click();
    await stores.last().scrollIntoViewIfNeeded();
    await shot('3-connected');
    if (AGENITY_PGVECTOR_URL) {
      await find(page, 'An welchem Tag wird das Mehl geliefert?');
      await expect(answer(page).getByRole('list', { name: 'In other words' })).toContainText('The flour comes each Monday', soon);
      await shot('4-other-words');
    }
    expect(a.said.match(/^memory: .*/gm) ?? []).toEqual([]);
  });

  // With the models that read scans, where AGENITY_SCAN_FILES names the folder that scripts/scan-files has filled.
  test('a contract that somebody has scanned: its pages are read behind everything, and a question finds the clause', async ({ page, browser }, info) => {
    test.skip(!process.env.AGENITY_SCAN_FILES, 'AGENITY_SCAN_FILES names no folder');
    test.setTimeout(400_000);
    const paper = await (await browser.newContext({ viewport: { width: 794, height: 1123 }, deviceScaleFactor: 2 })).newPage();
    /** Pages that are printed, and pictures of them in a PDF. */
    const scanned = async (...pages: string[]) => {
      const pictures = [];
      for (const text of pages) {
        await paper.setContent(`<body style="margin:80px;font:17px/1.7 serif">${text}`);
        pictures.push(`<img style="display:block;width:210mm;height:296mm;break-after:page" src="data:image/png;base64,${(await paper.screenshot()).toString('base64')}">`);
      }
      await paper.setContent(`<body style="margin:0">${pictures.join('')}`);
      return paper.pdf({ format: 'A4', printBackground: true });
    };
    writeFileSync(join(bin, 'gitea'), GITEA);
    chmodSync(join(bin, 'gitea'), 0o755);
    const a = await program('none', { PATH: `${bin}:${process.env.PATH}`, AGENITY_SCAN_FILES: process.env.AGENITY_SCAN_FILES! });
    const server = await builtIn(a);
    server.stands();
    const shop = server.put('shop', 'The leases', {
      'docs/lease.pdf': await scanned(
        '<h1>Lease of the shop in Mill Lane</h1><h2>1. Rent</h2><p>1.1 The tenant pays 900 euros on the first day of each month.</p><p>1.2 Water and heating are not in it. The landlord sends a bill for them once a year, in March.</p><h2>2. Deposit</h2><p>2.1 The deposit is three rents. The landlord returns it within six months of the end of the lease.</p>',
        '<h2>3. Repairs</h2><p>3.1 The tenant pays for small repairs up to 150 euros each.</p><p>3.2 The roof, the outer walls and the pipes are the business of the landlord.</p><h2>4. Notice</h2><p>4.1 Each side can end the lease at the end of a quarter, six months before.</p>'),
      'docs/lease-ar.pdf': await scanned('<div dir="rtl"><h1>عقد إيجار المخزن</h1><h2>المادة الأولى: الأجرة</h2><p>الأجرة الشهرية 450 ريالا تدفع في أول كل شهر.</p><h2>المادة الثانية: الإصلاحات</h2><p>يتحمل المؤجر إصلاح السقف والجدران، ويتحمل المستأجر إصلاح الأبواب والنوافذ.</p></div>'),
    });
    await a.restart('SIGTERM');
    const started = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'mine', agent: 'sovereign-shell', cwd: shop }) });
    expect(started.status, await started.text()).toBe(201);

    const shot = (name: string) => page.screenshot({ path: info.outputPath(`1360-light-${name}.png`) });
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.setViewportSize({ width: 1360, height: 860 });
    await page.goto(`http://localhost:${a.port}/app/#/library/sources`);
    await expect(scans(page)).toContainText(/[012] of 3 read/, soon);
    await expect(scans(page), 'an installation has the files').not.toContainText(/Fetch|needs/);
    await scans(page).scrollIntoViewIfNeeded();
    await shot('1-walk-reads');
    await expect(scans(page), 'nothing waits any more').toHaveCount(0, { timeout: 240_000 });
    await tab(page, 'Files').click();
    await find(page, 'Who repairs the roof?');
    const first = answer(page).getByRole('list', { name: 'Answer' }).getByRole('listitem').first();
    await expect(first).toContainText('3.2 The roof, the outer walls and the pipes are the business of the landlord.', soon);
    await shot('2-walk-answer');
    await first.locator('.text').first().click();
    await expect(sheet(page)).toContainText('Agenity has read 2 pages of it from their pictures.');
    await sheet(page).getByText('Show all of it').click();
    await expect(sheet(page)).toContainText('1.1 The tenant pays 900 euros on the first day of each month.');
    await shot('3-walk-clause');
    await page.keyboard.press('Escape');
    await find(page, 'من يتحمل إصلاح السقف؟');
    await expect(answer(page).getByRole('list', { name: 'Answer' }).getByRole('listitem').first()).toContainText('يتحمل المؤجر إصلاح السقف والجدران', soon);
    await shot('4-walk-arabic');
    expect(a.said).not.toMatch(/a page could not be read|scans could not be read|the memory of .*: /);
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
    await page.goto(`http://localhost:${a.port}/app/#/library/files`);
    await find(page, 'Why do orders close at 18:00?');
    await expect(answer(page).getByRole('list', { name: 'Answer' })).toContainText('Orders close at 18:00', soon);
    await tab(page, 'Sources').click();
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
  expect(decodeURIComponent(new URL(asked).hash)).toBe(`#/map/${ASK.times}`);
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

// Over several steps (docs/adr/0061): the answer about the bakery, and one over four steps.
const one = (id: string, title: string, kind = 'text', there = true) => ({ id, title, kind, there });
const FOUR = (() => {
  const flour = one(FLOUR, 'Flour Agreement'), mill = one('name:riverside%20mill', 'Riverside Mill Ltd.', 'name'), look = one('file:docs/inspection.pdf', 'Inspection of the mill');
  const water = one('file:docs/water.pdf', 'Protocol about the water'), rule = one('file:docs/rules/clean-water.docx', 'Rule 4: clean water', 'rule');
  const step = (from: object, kind: string, to: object, quote: string, place: string, page = 0) => ({ from, kind, to, quote, place, state: 'current', ...(page && { page }) });
  return { thing: flour, more: 12, ways: [{ to: rule, through: mill, steps: [
    step(flour, 'names', mill, 'between Morning Bread GmbH and Riverside Mill Ltd.', `${FLOUR}#para_3`),
    step(look, 'names', mill, 'We were at Riverside Mill Ltd. on 3 May.', 'file:docs/inspection.pdf#page_2__para_1', 2),
    step(look, 'refers', water, 'The water is in the protocol of the same day.', 'file:docs/inspection.pdf#page_3__para_4', 3),
    step(water, 'refers', rule, 'Rule 4 holds for the well.', 'file:docs/water.pdf#page_2__para_2', 2),
  ] }] };
})();
const further = (page: Page) => page.getByTestId('library-further');
async function follow(page: Page) {
  await find(page, ASK.late);
  await expect(map(page).locator('[data-middle]')).toContainText('Flour Agreement');
  await library(page).getByRole('button', { name: 'Follow it over several steps' }).click();
}

test('what leads there over several steps: each step is a sentence with its source and its page', async ({ page }) => {
  api.library.shop.ways[`${FLOUR}|rule|company`] = FOUR;
  await open(page);
  await follow(page);
  // First to documents, through anything: the answer of the program itself.
  const near = BAKERY.ways[`${FLOUR}|text|`];
  await expect(further(page).getByRole('button', { name: /^Amendment No\. 1/ })).toHaveCount(near.ways.length);
  await further(page).getByRole('combobox', { name: 'What it leads to' }).selectOption('rule');
  await expect(further(page)).toContainText('Nothing of this kind is reached in four steps.');
  await further(page).getByRole('combobox', { name: 'Through what' }).selectOption('company');
  const end = further(page).getByRole('button', { name: /^Rule 4: clean water/ });
  await expect(end).toContainText('through Riverside Mill Ltd., 4 steps');
  await expect(further(page)).toContainText('Open them before you rely on it.');
  await expect(further(page)).toContainText('At least 12 more were found.');
  expect(api.ways.at(-1)).toMatchObject({ id: FLOUR, to: 'rule', through: 'company' });
  await end.click();
  const steps = further(page).getByRole('list', { name: 'The way to Rule 4: clean water' }).getByRole('listitem');
  await expect(steps).toHaveCount(4);
  await expect(steps.nth(0)).toContainText('Flour Agreement names Riverside Mill Ltd.');
  await expect(steps.nth(1)).toContainText('Page 2: “We were at Riverside Mill Ltd. on 3 May.”');
  await expect(steps.nth(3)).toContainText('Protocol about the water points to Rule 4: clean water');
  await steps.nth(0).getByRole('button').click();
  await expect(sheet(page)).toBeVisible();
  await page.keyboard.press('Escape');
  await library(page).getByRole('button', { name: 'Close the steps' }).click();
  await expect(further(page)).toHaveCount(0);
});

test('a database that does not answer: the own one goes on, and one sentence says so', async ({ page }) => {
  const why = 'Cabinet does not answer, so nothing of it is shown.', its = BAKERY.ways[`${FLOUR}|text|`];
  api.library.shop.ways[`${FLOUR}|text|`] = { ...its, silent: [{ source: 'documents', why }] };
  const said = "PostgreSQL with pgvector does not answer. Agenity's own database is used instead.";
  api.library.shop.search[ASK.nothing].not_asked = [{ source: 'meaning', why: said }];
  await open(page);
  await follow(page);
  await expect(further(page).getByText(why)).toHaveCount(1);
  await expect(further(page).getByRole('button', { name: /^Amendment No\. 1/ })).toBeVisible();
  // It leaves nothing out of the words, so "nothing" stays the answer, and nobody is asked to try again.
  await find(page, ASK.nothing);
  await expect(answer(page).getByRole('heading', { name: 'I find nothing about this', exact: true })).toBeVisible();
  await expect(answer(page).getByText(said)).toHaveCount(1);
  await expect(answer(page)).not.toContainText('Not everything was looked through');
  await expect(answer(page).getByRole('button', { name: 'Try again' })).toHaveCount(0);
});

test('what means the same in other words stands apart, and is not called the answer', async ({ page }) => {
  const hit = BAKERY.search[ASK.allergens].results[0];
  api.library.shop.search[ASK.nothing].meant = [{ ...hit, parts: undefined }];
  await open(page);
  await find(page, ASK.nothing);
  await expect(answer(page).getByRole('heading', { name: 'I find nothing about this' })).toBeVisible();
  const others = answer(page).getByRole('list', { name: 'In other words' }).locator('> li');
  await expect(others).toHaveCount(1);
  await expect(answer(page)).toContainText('Look yourself whether they answer it.');
  await others.locator('.text').click();
  await expect(sheet(page).getByRole('heading', { level: 2 })).toHaveText(called(hit));
});

test('the two databases that help: connected, being filled, silent, wrong, or what one can do', async ({ page }) => {
  const stores = page.getByTestId('library-stores'), row = (name: string) => stores.getByRole('listitem').filter({ hasText: name });
  await open(page, WIDTHS[2], 'light', 'Sources');
  await expect(row('Copy of the relations')).toContainText('Nobody does it here. One that you have can be connected at Connectors.');
  await expect(row('Search by meaning')).toContainText('Nobody does it here, so the words alone are compared.');
  await expect(row('Search by meaning').getByRole('link')).toHaveAttribute('href', /#\/connectors\/job\/meaning$/);
  const [ways, meaning] = [{ name: 'Neo4j', for: 'relations' }, { name: 'PostgreSQL with pgvector', for: 'meaning' }];
  const again = async (all: object[]) => { api.library.shop.stores = all; await page.reload(); await expect(library(page)).toBeVisible(); };
  await again([{ ...ways, state: 'connected' }, { ...meaning, state: 'filling', waits: 1240 }]);
  await expect(row('Neo4j')).toContainText('Connected.');
  await expect(row('PostgreSQL with pgvector')).toContainText('1,240 texts are still to come. Until then Agenity uses its own database.');
  await again([{ ...ways, state: 'filling' }]);
  await expect(row('Neo4j')).toContainText('Is getting ready.');
  await expect(row('Neo4j'), 'nothing waits for it').not.toContainText('its own database');
  await again([{ ...ways, state: 'silent', since: '2027-01-06T09:02:00Z' }, { ...meaning, state: 'silent', why: 'the address has a password in it' }]);
  await expect(row('Neo4j')).toContainText('Does not answer since 10 minutes ago. What it misses, it gets when it is back.');
  await expect(row('PostgreSQL with pgvector')).toContainText('Cannot be connected as it is set up: the address has a password in it');
  await again([{ ...meaning, state: 'off' }]);
  await expect(row('PostgreSQL with pgvector')).toContainText('Not used in this project.');
});

for (const look of ['light', 'dark'] as const) {
  for (const size of WIDTHS) {
    test(`steps, other words and databases, ${size[0]} wide, ${look}`, async ({ page }, info) => {
      api.library.shop.ways[`${FLOUR}|text|`] = FOUR;
      api.library.shop.stores = [{ name: 'Neo4j', for: 'relations', state: 'connected' }];
      api.library.shop.search[ASK.late].meant = [{ ...BAKERY.search[ASK.allergens].results[0] }];
      await open(page, size, look);
      const shot = async (name: string) => { await page.mouse.move(1, 1); await page.waitForTimeout(250); await page.screenshot({ path: info.outputPath(`${size[0]}-${look}-${name}.png`) }); };
      await follow(page);
      await further(page).getByRole('button', { name: /^Rule 4: clean water/ }).click();
      await further(page).evaluate((e) => e.scrollIntoView({ block: 'start' }));
      await shot('steps');
      await answer(page).getByRole('heading', { name: 'In other words' }).evaluate((e) => e.scrollIntoView({ block: 'start' }));
      await shot('other-words');
      await tab(page, 'Sources').click();
      await page.getByTestId('library-stores').evaluate((e) => e.scrollIntoView({ block: 'start' }));
      await shot('databases');
      expect(await paleTexts(page, '[data-testid=library]')).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
    });
  }
}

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
      await open(page, size, look, 'Relations');
      const shot = async (name: string) => { await page.mouse.move(1, 1); await page.waitForTimeout(250); await info.attach(name, { path: await page.screenshot({ path: info.outputPath(`${size[0]}-${look}-${name}.png`) }).then(() => info.outputPath(`${size[0]}-${look}-${name}.png`)) }); };
      const fits = async (root: string) => {
        expect(await paleTexts(page, root)).toEqual([]);
        expect(await page.locator(root).evaluate((e) => [...e.querySelectorAll('*')].filter((x) => !x.closest('pre, .wide, svg') && x.scrollWidth > x.clientWidth + 1 && getComputedStyle(x).overflowX !== 'visible' && getComputedStyle(x).display !== 'inline' && !(getComputedStyle(x).textOverflow === 'ellipsis' && x.closest('[title]'))).map((x) => `${x.className} ${x.textContent?.slice(0, 40)}`)), 'cut off').toEqual([]);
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
      await tab(page, 'Files').click();
      await expect(page.getByTestId('library-files')).toBeVisible();
      await fits('[data-testid=library]');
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
      await expect(sheet(page)).toContainText('none of them is read yet');
      await shot('6-unread');
      await page.keyboard.press('Escape');
      scanned();
      await find(page, ASK.roof);
      await clauseOf(page).click();
      await expect(sheet(page).locator('.place')).toBeInViewport();
      await shot('8-printed');
      expect(await paleTexts(page, '[data-testid=library-source]')).toEqual([]);
      await page.keyboard.press('Escape');
      await tab(page, 'Sources').click();
      await library(page).getByRole('heading', { name: 'Sources' }).evaluate((e) => e.scrollIntoView({ block: 'end' }));
      await page.mouse.wheel(0, 400);
      await shot('7-sources');
    });
  }
}

for (const look of ['light', 'dark'] as const) {
  for (const size of WIDTHS) {
    test(`scans, ${size[0]} wide, ${look}`, async ({ page }, info) => {
      const about = api.library.shop.library;
      about.scans = { files: 1, pages: 12, waiting: 12, here: false, size: 42334661 };
      for (const o of leaseOf('closed')) o.scans = { files: 1, pages: 2, waiting: 2, here: true };
      for (const o of leaseOf('open')) Object.assign(o, { left: { read: 3, scans: 2, dark: 1 }, scans: { files: 1, pages: 5, waiting: 2, here: true } });
      await open(page, size, look, 'Sources');
      const shot = async (name: string) => { await page.mouse.move(1, 1); await page.waitForTimeout(250); await page.screenshot({ path: info.outputPath(`${size[0]}-${look}-${name}.png`) }); };
      const seen = async (name: string) => {
        await scans(page).evaluate((e) => e.scrollIntoView({ block: 'center' }));
        await shot(name);
        expect(await paleTexts(page, '[data-testid=library]')).toEqual([]);
        expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
      };
      await expect(scans(page)).toBeVisible();
      expect((await gets(page).boundingBox())!.height).toBeGreaterThanOrEqual(44);
      await seen('1-scans-fetch');
      Object.assign(about.scans, { fetches: true, came: 17e6 });
      await comesBack(page);
      await expect(scans(page)).toContainText('17 of 42 MB');
      await seen('2-scans-come');
      Object.assign(about.scans, { fetches: false, said: 'It could not be fetched. Is there a way to the internet where Agenity runs? Try again in a moment. If it stays so, whoever runs this Agenity finds the reason in its log.' });
      await comesBack(page);
      await expect(scans(page).getByRole('alert')).toBeVisible();
      await seen('3-scans-fail');
      about.scans = { files: 1, pages: 40, waiting: 28, here: true };
      await comesBack(page);
      await expect(scans(page)).toContainText('12 of 40 read');
      await seen('4-scans-read');
      await tab(page, 'Files').click();
      await find(page, ASK.lease);
      await answer(page).locator('.name', { hasText: 'lease of the oven room.pdf' }).click();
      await expect(sheet(page)).toContainText('0 of 2 read');
      await shot('5-scans-file');
      expect(await paleTexts(page, '[data-testid=library-source]')).toEqual([]);
      await page.keyboard.press('Escape');
      await find(page, ASK.roof);
      await clauseOf(page).click();
      await expect(sheet(page)).toContainText('3 of 5 read');
      await sheet(page).getByText('3 of 5 read').evaluate((e) => e.scrollIntoView({ block: 'center' }));
      await shot('6-scans-part');
      expect(await paleTexts(page, '[data-testid=library-source]')).toEqual([]);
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
  expect([server('https://github.com/a/b'), server('https://git.example.org/a'), server('')]).toEqual(['github.com', 'git.example.org', '']);
  const now = +new Date('2027-01-06T09:00:00Z');
  expect([when('2027-01-06T08:48:00Z', now, 'en'), when('2027-01-06T04:00:00Z', now, 'en'), when('2027-01-02T04:00:00Z', now, 'en-GB'), when('2026-12-02T04:00:00Z', now, 'en-GB'), when(undefined, now, 'en')])
    .toEqual(['12 minutes ago', '5 hours ago', '2 Jan', '2 Dec 2026', '']);
});
