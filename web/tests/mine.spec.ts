// What Agenity knows about the person who looks (docs/adr/0042): their own sentences under their messages and in the library, where each holds, what they
// kept for themselves, and what forgetting reaches and what it does not.
import { expect, test, type Page } from '@playwright/test';
import { chmodSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { byPlace, foundOf, whoOf } from '../src/lib/mine.js';
import { paleTexts } from './contrast';
import { bar, beside, chosen, go, place, tab, whose } from './page';
import { endAll, notBuilt, program, soon } from './program';
import { agent, standIn, type StandIn } from './stand-in';

const NOW = '2027-01-06T09:12:00Z', REPO = 'https://git.example.org/ada/shop';
const WIDTHS = [[390, 844], [720, 1000], [1360, 860]] as const;
const ago = (minutes: number) => new Date(+new Date(NOW) - minutes * 60_000).toISOString();

let api: StandIn;
let pageErrors: string[];
test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('ann', { team: 'shop', repo_url: REPO, plan: { goal: 'A bakery' } }), agent('bob', { team: 'blog', plan: { goal: 'A blog' } })];
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const CENTS = { id: 'c1', kind: 'said', text: 'No cents, please.', project: REPO, team: 'shop', message: 'm-1', by: 'id-ann', from: 'ann', chat: 'ann', at: ago(12), noted: ago(12) };
const LEYLA = { id: 'l1', kind: 'said', text: 'Call me Leyla in all my projects.', message: 'm-1', by: 'id-ann', from: 'ann', chat: 'ann', at: ago(12), noted: ago(12) };
const HAND = { id: 'h1', kind: 'said', text: 'Write short sentences.', at: ago(60 * 30), noted: ago(60 * 30) };
const CAKE = { id: 'k1', kind: 'kept', text: 'The new **order page** for small phones.', team: 'shop', project: REPO, message: 'm-0', by: 'id-ann', from: 'ann', chat: 'ann', at: ago(50), noted: ago(40), files: [{ name: 'order.html', size: 1200 }, { name: 'bread.png', size: 90_000 }] };
function fills() {
  api.mine = structuredClone([CENTS, LEYLA, HAND]);
  api.kept = structuredClone([CAKE]);
  api.shown.k1 = { 'order.html': '<h1>Order bread</h1>', 'bread.png': 'x' };
}

const mine = (page: Page) => page.getByTestId('mine');
const own = (page: Page) => page.getByTestId('own');
const holds = (page: Page) => page.getByRole('combobox', { name: 'It holds' });
async function begins(page: Page, size: readonly [number, number] = WIDTHS[2], look = 'light', to = '#/mine') {
  await page.setViewportSize({ width: size[0], height: size[1] });
  await page.clock.setFixedTime(NOW);
  await page.addInitScript((t) => { if (window === top) { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); } }, look); // not in the frame of what an agent wrote
  await page.goto(api.url + '/app/' + to);
  await expect(bar(page)).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}
const lies = (page: Page) => page.getByTestId('mine-lies'); // the row that says where all of it lies, and opens the rest
const said = (page: Page) => mine(page).getByRole('listitem').filter({ hasNot: lies(page) });
const head = (page: Page) => page.getByTestId('library-page'); // what one does here stands at the top right

test('what is theirs is about no project, and stands apart in the library', async ({ page }) => {
  fills();
  await begins(page, WIDTHS[2], 'light', '');
  await go(page, 'Library');
  await tab(page, 'Files').click();
  await expect(page.getByTestId('library')).toBeVisible();
  await whose(page, 'Mine');
  await tab(page, 'Memory').click();
  await expect(page).toHaveURL(/#\/library\/memory$/);
  await expect(place(page, 'Library')).toHaveAttribute('aria-current', 'page');
  await expect(page.getByTestId('library')).toHaveCount(0);
  await expect(mine(page).getByRole('heading', { level: 2 })).toHaveText(['In all your projects', 'Only in shop', 'Kept for you']);
  await expect(said(page)).toHaveText([/Call me Leyla.*Said to ann, 12 minutes ago/s, /Write short sentences\..*Written here, Jan 5/s, /No cents, please\..*Said to ann/s, /The new order page for small phones\..*Shown by ann, 50 minutes ago · 2 files/s]);
  await page.goBack();
  await expect(chosen(page, 'of')).toContainText('Mine');
  await expect(tab(page, 'Artifacts')).toHaveAttribute('aria-current', 'page');
  await tab(page, 'Memory').click();
  await whose(page, 'Projects');
  await expect(page).toHaveURL(/of=project#\/library\/memory$/);
  await tab(page, 'Artifacts').click();
  await expect(chosen(page, 'of'), 'what was chosen last holds').toHaveCount(0);
});

test('a sentence is changed, holds everywhere or in one project, and leads to its message', async ({ page }) => {
  fills();
  for (let i = 0; i < 30; i++) api.messages.push({ id: `m-${i}`, author: i % 2 ? 'operator' : 'ann', body: i === 1 ? 'No cents, please. Call me Leyla in all my projects.' : `Word ${i}.`, created_at: ago(200 - i), ...(i % 2 ? { delivered: ['ann'] } : {}) });
  await begins(page);
  await mine(page).getByRole('button', { name: /No cents, please\./ }).click();
  await expect(page).toHaveURL(/#\/own\/c1$/);
  await expect(own(page)).toContainText('Said to ann, 12 minutes ago');
  await expect(holds(page)).toHaveValue('shop');
  await holds(page).selectOption({ label: 'In all your projects' });
  await expect(own(page).getByRole('status')).toHaveText('Saved. Agents get it with their next step.');
  expect(api.sent.at(-1)).toEqual(['PATCH', '/c1', { team: '' }]);
  await expect(page.locator('h2', { hasText: 'Only in shop' })).toHaveCount(0); // the page behind it knows it too
  // A project without a repository has no place of its own: it stays as it was, and the reason stands there.
  await holds(page).selectOption({ label: 'Only in blog' });
  await expect(own(page).getByRole('alert')).toContainText('nothing can hold only there');
  await expect(holds(page)).toHaveValue('');
  await own(page).getByRole('button', { name: 'Change the words' }).click();
  const field = own(page).getByRole('textbox', { name: 'In one sentence' });
  await expect(field).toBeFocused();
  await expect(field).toHaveValue('No cents, please.');
  await field.fill('   ');
  await expect(own(page).getByRole('button', { name: 'Save' })).toBeDisabled();
  await field.fill('No cents, and always the tax.');
  await field.press('Control+Enter');
  await expect(own(page)).toContainText('No cents, and always the tax.');
  await expect(field).toHaveCount(0);
  expect(api.sent.at(-1)).toEqual(['PATCH', '/c1', { text: 'No cents, and always the tax.' }]);
  await own(page).getByRole('button', { name: 'Go to the message' }).click();
  await expect(own(page)).toBeHidden();
  await expect(beside(page).locator('[id="m-m-1"]')).toBeInViewport();
  await expect(beside(page).locator('[id="m-m-1"]')).toBeFocused();
});

test('forgetting takes a second tap, and says what it could not reach', async ({ page }) => {
  fills();
  await begins(page);
  await mine(page).getByRole('button', { name: /No cents/ }).click();
  await own(page).getByRole('button', { name: 'Forget it' }).click();
  expect(api.mine).toHaveLength(3);
  await expect(own(page).getByRole('heading', { level: 2 })).toHaveText('Forget this for good?');
  await own(page).getByRole('button', { name: 'Keep it' }).click();
  await own(page).getByRole('button', { name: 'Forget it' }).click();
  await own(page).getByRole('button', { name: 'Forget it for good' }).click();
  await expect(own(page).getByRole('heading', { level: 2 })).toHaveText('Forgotten');
  await expect(own(page).getByRole('status')).toContainText('1 thing is gone here');
  await expect(own(page).getByRole('listitem')).toHaveText([/^The message in which it was said/, /^What agents have read already/, /^Copies that somebody made .* the key can read it there\.$/]);
  await expect(own(page)).not.toContainText('cents');
  await own(page).getByRole('button', { name: 'Good' }).click();
  await expect(own(page)).toBeHidden();
  await expect(mine(page)).not.toContainText('No cents');
  // Its address, on another device: nothing says what it was.
  await page.evaluate(() => { location.hash = '#/own/c1'; });
  await expect(own(page)).toContainText('This is not here any more');

  // What they kept, with its files.
  await own(page).getByRole('button', { name: 'Good' }).click();
  await mine(page).getByRole('button', { name: /order page/ }).click();
  await own(page).getByRole('button', { name: '2 files' }).click();
  await expect(page.getByTestId('shown')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(own(page)).toBeVisible();
  await expect(holds(page)).toHaveCount(0);

  // All at once.
  await page.keyboard.press('Escape');
  await lies(page).click();
  await expect(mine(page).getByRole('link', { name: 'Take it along' })).toHaveAttribute('href', '/api/v1/mine/along');
  await mine(page).getByRole('button', { name: 'Forget all about me' }).click();
  const all = page.getByTestId('mine-all');
  await expect(all).toContainText('All 3 things on this page go at once');
  await all.getByRole('button', { name: 'Forget all of it' }).click();
  await expect(all).toContainText('3 things with 2 files are gone here');
  await expect(all).toContainText('Nobody can open them any more');
  await all.getByRole('button', { name: 'Good' }).click();
  await expect(mine(page)).toContainText('Nothing is noted yet');
  expect([api.mine, api.kept]).toEqual([[], []]);
});

test('they write something down, for all projects or for one', async ({ page }) => {
  await begins(page);
  await expect(mine(page)).toContainText('Nothing is noted yet');
  await lies(page).click();
  await expect(mine(page)).toContainText('It will lie on the computer where Agenity runs');
  await expect(mine(page).getByRole('button', { name: 'Forget all about me' })).toHaveCount(0);
  await head(page).getByRole('button', { name: 'Write something down' }).click();
  const add = page.getByTestId('mine-add'), field = add.getByRole('textbox');
  await expect(field).toBeFocused();
  await expect(add.getByRole('button', { name: 'Save' })).toBeDisabled();
  await field.fill('I read in the morning.');
  await holds(page).selectOption({ label: 'Only in blog' });
  await add.getByRole('button', { name: 'Save' }).click();
  await expect(add.getByRole('alert')).toContainText('nothing can hold only there');
  await expect(field).toHaveValue('I read in the morning.');
  await holds(page).selectOption({ label: 'Only in shop' });
  await add.getByRole('button', { name: 'Save' }).click();
  await expect(add).toBeHidden();
  await expect(said(page)).toHaveText([/I read in the morning\..*Written here/s]);
  await expect(head(page).getByRole('button', { name: 'Write something down' })).toBeFocused();
  expect(api.sent.at(-1)).toEqual(['POST', '', { text: 'I read in the morning.', team: 'shop' }]);
});

test('off the record is seen, and ends when they say so', async ({ page }) => {
  fills();
  await begins(page);
  const off = head(page).getByRole('button', { name: 'Off the record' });
  await head(page).getByRole('button', { name: 'What do agents get of this?' }).click();
  const tells = page.getByRole('dialog', { name: 'What you have said' });
  await expect(tells).toContainText('Every agent that works for you gets the newest of this before it begins');
  await expect(tells).toContainText('While this is on, no agent notes what you say.');
  await page.keyboard.press('Escape');
  await expect(tells).toHaveCount(0);
  await expect(off).toHaveAttribute('aria-pressed', 'false');
  await off.click();
  await expect(off).toHaveAttribute('aria-pressed', 'true');
  await expect(mine(page)).toContainText('You speak off the record: no agent notes what you say');
  await page.reload();
  await expect(off).toHaveAttribute('aria-pressed', 'true');
  await off.click();
  await expect(off).toHaveAttribute('aria-pressed', 'false');
  expect(api.sent).toEqual([['PUT', '/off-the-record', { off: true }], ['PUT', '/off-the-record', { off: false }]]);
});

test('they look for something of theirs, and what comes near is said to be only near', async ({ page }) => {
  fills();
  for (let i = 0; i < 6; i++) api.mine.push({ ...HAND, id: `more-${i}`, text: `Wish number ${i}.` });
  const hit = (id: string, parts: any[]) => ({ id: `own:${id}#text`, kind: 'own', title: '', text: '', parts });
  api.mineFinds = {
    'which prices?': { results: [hit('k1', [{ text: 'All ' }, { text: 'prices', hit: true }, { text: ' in lira.' }]), hit('c1', []), hit('c1', [])], near: [] },
    'which bread?': { results: [], near: [hit('h1', [])] },
  };
  await begins(page);
  const box = page.getByTestId('mine-box'), answer = page.getByTestId('mine-answer');
  await box.fill('which prices?');
  await box.press('Enter');
  await expect(page).toHaveURL(/#\/library\/memory\/which%20prices%3F$/);
  await expect(answer.getByRole('listitem')).toHaveText([/The new order page.*Kept for you.*All prices in lira\./s, /No cents, please\..*Only in shop/s]);
  await expect(answer.locator('mark')).toHaveText('prices');
  await answer.getByRole('button', { name: /No cents/ }).click();
  await expect(own(page)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page).toHaveURL(/#\/library\/memory\/which%20prices%3F$/); // back at what they looked for
  await box.fill('which bread?');
  await box.press('Enter');
  await expect(answer).toContainText('You have said nothing about this');
  await expect(answer).not.toContainText('Write short sentences.');
  await answer.getByRole('button', { name: 'Show what comes near' }).click();
  await expect(answer.getByRole('listitem')).toHaveText([/Write short sentences\./]);
});

test('under their message stands what was noted, and one tap takes it back', async ({ page }) => {
  fills();
  api.messages.push({ id: 'm-0', author: 'ann', body: 'How shall I write prices?', created_at: ago(13) });
  api.messages.push({ id: 'm-1', author: 'operator', body: 'No cents, please. Call me Leyla in all my projects.', created_at: ago(12), delivered: ['ann'] });
  api.messages.push({ id: 'm-2', author: 'operator', body: 'Write short sentences.', created_at: ago(11), delivered: ['ann'] });
  Object.assign(api.mine[2], { message: 'm-2' });
  await begins(page, WIDTHS[2], 'light', '#/talk/ann');
  const first = page.locator('[id="m-m-1"]'), second = page.locator('[id="m-m-2"]');
  await expect(first.getByTestId('noted')).toHaveText([/Noted for shop: No cents, please\./, /Noted for all your projects: Call me Leyla/]);
  await expect(second.getByTestId('noted')).toHaveText(/^\s*Noted for all your projects\s*Take it back\s*$/); // the whole message is not said again
  await first.getByRole('button', { name: 'For all my projects' }).click();
  await expect(first.getByTestId('noted').first()).toContainText('Noted for all your projects: No cents');
  await first.getByRole('button', { name: 'Take it back' }).first().click();
  await expect(first.getByTestId('noted')).toHaveCount(1);
  await expect(first.getByRole('status')).toHaveText('It is forgotten here. Your message stays.');
  await expect(first).toContainText('No cents, please.'); // the message itself
  expect(api.mine.map((x) => x.id)).toEqual(['l1', 'h1']);
  api.mineNo = [503, 'What you have here is all still there, but its key cannot be opened now. The log says why.'];
  await second.getByRole('button', { name: 'Take it back' }).click();
  await expect(second.getByRole('status')).toContainText('its key cannot be opened now');
});

test('a password is not noted, and under that message stands where it belongs', async ({ page }) => {
  api.messages.push({ id: 'm-1', author: 'operator', body: 'The password of the shop is Tulip-Garden-4711xy.', created_at: ago(12), delivered: ['ann'] });
  api.messages.push({ id: 'm-2', author: 'operator', body: 'Write short sentences.', created_at: ago(11), delivered: ['ann'] });
  await begins(page, WIDTHS[2], 'light', '#/talk/ann');
  await expect(page.locator('[id="m-m-2"]')).toBeVisible();
  await expect(page.getByTestId('not-noted')).toHaveCount(0);
  api.refused = ['m-1'];
  api.news();
  await expect(page.locator('[id="m-m-1"]').getByTestId('not-noted')).toHaveText('Not noted: this looks like a password or a key. Those belong in the settings of an agent, under “Keys of this installation”.');
  await expect(page.getByTestId('not-noted')).toHaveCount(1);
});

test('while they speak off the record their conversations say so where they write, and one tap ends it', async ({ page }) => {
  api.messages.push({ id: 'm-1', author: 'operator', body: 'Write short sentences.', created_at: ago(11), delivered: ['ann'] });
  await begins(page, WIDTHS[2], 'light', '#/talk/ann');
  await expect(page.locator('[id="m-m-1"]')).toBeVisible();
  const line = page.getByTestId('conversation').getByTestId('off-the-record');
  await expect(line).toHaveCount(0);
  api.mineOff = true; // on another device
  api.news();
  await expect(line).toContainText('You speak off the record: no agent notes what you say.');
  api.mineNo = [503, 'What you have here is all still there, but its key cannot be opened now. The log says why.'];
  await line.getByRole('button', { name: 'Let agents note again' }).click();
  await expect(page.getByTestId('conversation')).toContainText('its key cannot be opened now');
  await expect(line).toBeVisible();
  api.mineNo = null;
  await line.getByRole('button', { name: 'Let agents note again' }).focus();
  await page.keyboard.press('Enter');
  await expect(line).toHaveCount(0);
  expect(api.sent.at(-1)).toEqual(['PUT', '/off-the-record', { off: false }]);
  expect(api.mineOff).toBe(false);
});

for (const look of ['light', 'dark'] as const) for (const size of [[390, 844], [1440, 900]] as const) {
  test(`the sign in the field where they write begins it and ends it, by the keyboard too, ${size[0]} wide, ${look}`, async ({ page }, info) => {
    api.messages.push({ id: 'm-1', author: 'operator', body: 'Write short sentences.', created_at: ago(11), delivered: ['ann'] });
    await begins(page, size, look, '#/talk/ann');
    const talk = page.getByTestId('conversation'), sign = talk.getByRole('button', { name: 'Off the record' }), line = talk.getByTestId('off-the-record'), box = talk.getByTestId('chat-box');
    await expect(sign).toHaveAttribute('aria-pressed', 'false');
    await box.fill('Nobody has to');
    await sign.click();
    await expect(line).toContainText('You speak off the record: no agent notes what you say.');
    await expect(sign).toHaveAttribute('aria-pressed', 'true');
    await expect(box, 'what they have begun to write stays').toHaveValue('Nobody has to');
    await page.screenshot({ path: info.outputPath(`unseen-${size[0]}-${look}.png`) });
    expect(await paleTexts(page, '[data-testid="conversation"] footer')).toEqual([]);
    const is = await talk.locator('footer').evaluate((e) => ({ over: e.scrollWidth - e.clientWidth, field: e.querySelector('textarea')!.getBoundingClientRect().width, small: [...e.querySelectorAll('button')].map((b) => b.getBoundingClientRect()).filter((r) => r.height < 43.5 || r.width < 43.5).length }));
    expect(is.over).toBeLessThanOrEqual(0);
    expect(is.small, 'too small for a finger').toBe(0);
    expect(is.field, 'there is room to write').toBeGreaterThan(140);
    await sign.focus();
    await page.keyboard.press('Enter');
    await expect(line).toHaveCount(0);
    await expect(sign, 'and the keyboard stays where it is').toBeFocused();
    expect(api.sent.slice(-2)).toEqual([['PUT', '/off-the-record', { off: true }], ['PUT', '/off-the-record', { off: false }]]);
    api.mineNo = [503, 'What you have here is all still there, but its key cannot be opened now. The log says why.'];
    await page.keyboard.press('Enter');
    await expect(talk).toContainText('its key cannot be opened now');
    await expect(sign).toHaveAttribute('aria-pressed', 'false');
  });
}

test('when it does not open the page says that nothing is lost, and a slow one that it is on its way', async ({ page }) => {
  fills();
  api.mineNo = [503, 'What you have here is all still there, but its key cannot be opened now. The log says why.'];
  await begins(page);
  await expect(mine(page).getByRole('alert')).toContainText('all still there, but its key cannot be opened now');
  await expect(said(page)).toHaveCount(0);
  api.mineNo = null;
  await mine(page).getByRole('button', { name: 'Try again' }).click();
  await expect(said(page)).toHaveCount(4);
  // The program goes away while the page is open: what it showed stays, and it says so.
  api.mineNo = [500, 'This did not work. The log says why.'];
  api.news();
  await expect(mine(page).getByRole('alert')).toContainText('This did not work');
  await expect(said(page)).toHaveCount(4);
  api.mineNo = null;
  api.mineTakes = 5000;
  await page.reload();
  await expect(mine(page).getByRole('status').first()).toBeVisible();
  await expect(said(page)).toHaveCount(4, { timeout: 9000 });
});

test('where the key lies is said as it is', async ({ page }) => {
  fills();
  await begins(page);
  await expect(lies(page)).toContainText('Encrypted on the computer where Agenity runs. Who rules it can read it all the same.');
  await lies(page).click();
  await expect(mine(page)).toContainText('who has a copy of the whole disk has both');
  await expect(mine(page)).toContainText('what an agent reads goes to the maker of its model');
  api.minePlace = 'beside';
  api.news();
  await expect(lies(page)).toContainText('Not protected yet');
  await expect(mine(page)).toContainText('It is not protected yet');
  await expect(mine(page)).not.toContainText('It lies encrypted');
  api.minePlace = 'mounted';
  api.news();
  await expect(mine(page)).toContainText('from the place where this installation keeps its secrets');
  Object.assign(api, { minePlace: 'moor', mineSafe: 'Moor' });
  api.news();
  await expect(mine(page)).toContainText('The key lies in Moor.');
});

test('when a key was lost, it says since when, and one notes anew', async ({ page }) => {
  await begins(page);
  await expect(mine(page)).toBeVisible();
  await expect(page.getByTestId('mine-lost')).toHaveCount(0);
  api.mineLost = '2026-12-31T10:46:00Z';
  api.news();
  await expect(page.getByTestId('mine-lost')).toContainText('cannot be opened any more');
  await expect(page.getByTestId('mine-lost')).toContainText('What you kept for a project is all there');
  await expect(head(page).getByRole('button', { name: 'Write something down' })).toBeEnabled();
});

test('it says in which projects no agent gets it, because others take part, and who can see a terminal', async ({ page }) => {
  fills();
  await begins(page);
  await lies(page).click();
  await expect(page.getByTestId('mine-shared')).toHaveCount(0);
  await expect(mine(page)).not.toContainText('Others use this Agenity too');
  api.mineSeveral = true;
  api.mineShared = ['shop'];
  api.news();
  await expect(page.getByTestId('mine-shared')).toHaveText('Not in shop: others take part in this project, so no agent there gets any of this. What is to hold there for everybody belongs into the rules of the project.');
  await expect(lies(page)).toContainText('Who rules it, or opens the terminal of an agent, can read it all the same.');
  await expect(mine(page)).toContainText('each of them can open the terminal of an agent');
  api.mineShared = ['blog', 'shop'];
  api.news();
  await expect(page.getByTestId('mine-shared')).toContainText('Not in blog and shop: others take part in these projects');
});

test('the keyboard alone, and a long word and 200 of them fit', async ({ page }) => {
  fills();
  api.mine = [{ ...LEYLA, text: 'Donaudampfschifffahrtsgesellschaftskapitänsmützenabzeichen'.repeat(4) }, { ...HAND, id: 'ar', text: 'اكتب الأسعار بدون كسور.' }, ...Array.from({ length: 200 }, (_, i) => ({ ...CENTS, id: `n${i}`, text: `Wish ${i}.` }))];
  await begins(page, WIDTHS[0]);
  await expect(said(page)).toHaveCount(203);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect(await mine(page).evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0);
  await head(page).getByRole('button', { name: 'Off the record' }).focus();
  await page.keyboard.press('Tab');
  await expect(head(page).getByRole('button', { name: 'Write something down' })).toBeFocused();
  await page.keyboard.press('Tab');
  await page.keyboard.press('Tab');
  await expect(page.getByTestId('mine-box')).toBeFocused();
  const wish = mine(page).getByRole('button', { name: /^Wish 0\./ });
  await wish.focus();
  await page.keyboard.press('Enter');
  await expect(own(page)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(own(page)).toBeHidden();
  await expect(wish).toBeFocused();
});

for (const look of ['light', 'dark'] as const) {
  for (const size of WIDTHS) {
    test(`it can be read and used, ${size[0]} wide, ${look}`, async ({ page }, info) => {
      fills();
      api.messages.push({ id: 'm-0', author: 'ann', body: 'How shall I write prices?', created_at: ago(13) });
      api.messages.push({ id: 'm-1', author: 'operator', body: 'No cents, please. Call me Leyla in all my projects.', created_at: ago(12), delivered: ['ann'] });
      await begins(page, size, look);
      await expect(said(page)).toHaveCount(4);
      const shot = async (name: string, of: string) => {
        await page.mouse.move(1, 1);
        await page.waitForTimeout(250);
        await page.screenshot({ path: info.outputPath(`${size[0]}-${look}-${name}.png`) });
        expect(await paleTexts(page, of), name).toEqual([]);
        const small = await page.locator(of).locator('button:visible, a:visible, select:visible, textarea:visible').evaluateAll((all) => all.map((e) => ({ is: e.textContent!.trim().slice(0, 30), h: e.getBoundingClientRect().height })).filter((b) => b.h < 43.5));
        expect(small, `${name}: too small for a finger`).toEqual([]);
        expect(await page.locator(of).evaluate((e) => e.scrollWidth - e.clientWidth), name).toBeLessThanOrEqual(0);
      };
      await shot('1-mine', '[data-testid="mine"]');
      await lies(page).click();
      await mine(page).getByRole('button', { name: 'Forget all about me' }).scrollIntoViewIfNeeded();
      await shot('2-lies', '[data-testid="mine"]');
      await mine(page).getByRole('button', { name: /No cents/ }).click();
      await shot('3-one', '[data-testid="own"]');
      await own(page).getByRole('button', { name: 'Forget it' }).click();
      await shot('4-sure', '[data-testid="own"]');
      await own(page).getByRole('button', { name: 'Forget it for good' }).click();
      await expect(own(page)).toContainText('What Agenity could not reach');
      await shot('5-receipt', '[data-testid="own"]');
      await page.keyboard.press('Escape');
      await head(page).getByRole('button', { name: 'Write something down' }).click();
      await shot('6-write', '[data-testid="mine-add"]');
      await page.keyboard.press('Escape');
      api.mine.push(structuredClone(CENTS));
      await page.goto(api.url + '/app/#/talk/ann');
      api.news();
      await expect(page.getByTestId('noted')).toHaveCount(2);
      await shot('7-chat', '[data-testid="conversation"] .paper');
      api.messages.push({ id: 'm-9', author: 'operator', body: 'The password of the shop is Tulip-Garden-4711xy.', created_at: ago(2), delivered: ['ann'] });
      Object.assign(api, { refused: ['m-9'], mineOff: true });
      api.news();
      await expect(page.getByTestId('not-noted')).toBeVisible();
      await expect(page.getByTestId('off-the-record')).toBeVisible();
      await shot('9-secret', '[data-testid="conversation"] .paper');
      await shot('9-off', '[data-testid="conversation"] footer');
      api.mineOff = false;
      fills();
      api.mineSeveral = true;
      api.mineShared = ['shop'];
      await page.goto(api.url + '/app/#/mine');
      await expect(page.getByTestId('mine-shared')).toBeVisible();
      await shot('8-others', '[data-testid="mine"]');
    });
  }
}

test('what the page makes of the answers', () => {
  expect(byPlace([])).toEqual([]);
  expect(byPlace([CENTS, LEYLA, { ...HAND, project: 'x' }, CAKE]).map((g) => [g.team, g.of.map((t) => t.id)])).toEqual([['', ['l1']], ['shop', ['c1']], ['x', ['h1']]]);
  expect([whoOf(CENTS, { name: 'shop-lead', team: 'shop', lead: true }), whoOf(CENTS, { name: 'ann', team: 'shop', lead: true }), whoOf(CENTS, { name: 'tester', team: 'shop' }), whoOf(CENTS, undefined), whoOf(HAND, undefined)]).toEqual(['Tech Lead of shop', 'ann', 'tester', 'ann', '']);
  expect(foundOf([{ id: 'own:c1#text' }, { id: 'own:c1@2#x' }, { id: 'own:gone#text' }, { id: 'own:l1' }], [CENTS, LEYLA]).map((f) => f.thing.id)).toEqual(['c1', 'l1']);
});

// The program of an agent is a stand-in here, with sign-ins that are made up. It does what its briefing asks for, knows nothing but what Agenity tells it,
// and says to the person what it has read about them.
const CLAUDE = `#!/usr/bin/env node
const fs = require('fs'), path = require('path');
const env = process.env, args = process.argv.slice(2);
const login = path.join(env.CLAUDE_SECURESTORAGE_CONFIG_DIR || env.CLAUDE_CONFIG_DIR || env.HOME + '/.claude', '.credentials.json');
if (args[0] === 'auth') {
  const loggedIn = fs.existsSync(login);
  console.log(JSON.stringify({ loggedIn, email: 'ann@example.org', subscriptionType: 'max' }, null, 2));
  process.exit(loggedIn ? 0 : 1);
}
const model = args[args.indexOf('--model') + 1];
const tools = env.CHEPHERD_MCP_URL.replace(/^ws/, 'http').replace(/\\/ws$/, '');
let read = 'nothing';
const call = async (name, args) => {
  const r = await (await fetch(tools, { method: 'POST', headers: { 'content-type': 'application/json', authorization: 'Bearer ' + env.CHEPHERD_TOKEN }, body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'agenity.' + name, arguments: args } }) })).json();
  if (r.result?.content?.[1]) read = r.result.content[1].text;
  return r.result?.content?.[0]?.text || JSON.stringify(r);
};
const tells = (body) => call('send_to_session', { name: 'operator', body });
require('readline').createInterface({ input: process.stdin }).on('line', async (line) => {
  const task = /taskID[= ]"?([0-9a-f-]+)/.exec(line)?.[1]; // what the person writes it gets with a tool, and beside the answer what it has to know about them
  if (task) line = await call('get_task', { taskID: task });
  if (line.includes('agenity.hand_over')) await call('hand_over', { note: 'The cart is there. Next is the payment page.' });
  else if (line.includes('You take over the lead')) { await call('take_over', {}); await tells('I go on.'); }
  else if (line.includes('cents')) await tells('Noted: ' + (await call('remember', { quote: 'no cents in prices, please' })));
  else if (line.includes('sunflower')) await tells('Noted: ' + (await call('remember', { quote: 'The password for the test account is sunflower.' })));
  else if (line.includes('What do you know')) { await call('list', {}); await tells(model + ' has read: ' + read); }
});
console.log('I am ' + model);
console.log('bypass permissions on');
`;

test.describe('with the real program', () => {
  test.skip(notBuilt, 'the program is not built');
  let bin = '';
  test.beforeEach(() => { bin = mkdtempSync(join(tmpdir(), 'agenity-claude-')); });
  test.afterEach(async () => { await endAll(); rmSync(bin, { recursive: true, force: true }); });

  test('said once, noted, read by the next model, taken back, and then in no file any more', async ({ page }) => {
    test.setTimeout(150_000);
    writeFileSync(join(bin, 'claude'), CLAUDE);
    chmodSync(join(bin, 'claude'), 0o755);
    const a = await program('none', { PATH: `${bin}:${process.env.PATH}` });
    const dir = join(a.home, 'state', 'claude-accounts', 'claude-1');
    mkdirSync(join(dir, '.claude'), { recursive: true });
    writeFileSync(join(dir, '.claude', '.credentials.json'), 'made up');
    writeFileSync(join(dir, 'account.json'), JSON.stringify({ id: 'claude-1', name: 'First', added: '2026-01-01T00:00:00Z' }));
    const api = `http://127.0.0.1:${a.port}/api/v1`;
    const started = await fetch(`${api}/sessions`, { method: 'POST', body: JSON.stringify({ name: 'tara', agent: 'claude-code', cwd: a.work, claude_token_id: 'claude-1', stat_sheet: { model_tier: 'claude-sonnet-5-6' } }) });
    expect(started.status, await started.text()).toBe(201);
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.setViewportSize({ width: 1360, height: 860 });
    await page.goto(`http://localhost:${a.port}/app/#/talk/tara`);
    const talk = page.getByTestId('conversation'), write = async (words: string) => { await talk.getByTestId('chat-box').fill(words); await talk.getByTestId('chat-box').press('Enter'); };
    await expect(talk.getByTestId('chat-box')).toBeVisible(soon);
    const heard = async () => (await (await fetch(`${api}/sessions`)).json()).sessions.find((s: any) => s.name === 'tara');
    await expect.poll(async () => (await heard())?.live, soon).toBe(true);
    /** The words that lie in the clear anywhere in the state of the program, but for the conversation itself and the log of the terminal. */
    const lies = (words: string) => readdirSync(join(a.home, 'state', 'own'), { recursive: true, withFileTypes: true }).filter((f) => f.isFile()).map((f) => readFileSync(join(f.parentPath, f.name))).filter((b) => b.includes(words)).length;

    await write('In all my projects: no cents in prices, please.');
    const noted = talk.getByTestId('noted');
    await expect(talk).toContainText('"holds":"everywhere"', soon); // what the agent has got back
    await expect(noted).toContainText('Noted for all your projects', soon);
    expect(lies('cents'), 'it lies in the clear').toBe(0);

    // A password is not noted. The agent hears why, and they read it under their message.
    await write('The password for the test account is sunflower.');
    await expect(talk).toContainText('nothing was noted: this looks like a password', soon);
    await expect(talk.getByTestId('not-noted')).toHaveCount(1, soon);
    expect((await (await fetch(`${api}/mine`)).json()).things).toHaveLength(1);

    // Another model takes its place. It has read nothing of the conversation, and knows it.
    const options = await (await fetch(`${api}/sessions/tara/continue`)).json();
    const to = options.options.find((o: any) => o.model === 'claude-opus-5-6');
    const goes = await fetch(`${api}/sessions/tara/continue`, { method: 'POST', body: JSON.stringify({ program: to.program, model: to.model, account: to.account }) });
    expect(goes.ok, await goes.text()).toBe(true);
    await expect.poll(async () => { const s = await heard(); return s?.live && !s.continues && (s.model || s.stat_sheet?.model_tier); }, { timeout: 60_000 }).toBe('claude-opus-5-6');
    await write('What do you know about me?');
    await expect(talk).toContainText('claude-opus-5-6 has read: What the person for whom you work has said', soon);
    await expect(talk).toContainText('no cents in prices, please');
    await expect(talk.getByText('has read: What the person')).not.toContainText('sunflower');

    // They take it back on the page. The same agent hears that too, and no file has it.
    await page.goto(`http://localhost:${a.port}/app/#/mine`);
    await mine(page).getByRole('button', { name: /no cents in prices/ }).click();
    await own(page).getByRole('button', { name: 'Forget it' }).click();
    await own(page).getByRole('button', { name: 'Forget it for good' }).click();
    await expect(own(page).getByRole('listitem')).toHaveCount(3, soon);
    await own(page).getByRole('button', { name: 'Good' }).click();
    await expect(mine(page)).toContainText('Nothing is noted yet');
    await page.goto(`http://localhost:${a.port}/app/#/talk/tara`);
    await expect(noted).toHaveCount(0, soon);
    await write('What do you know about me now?');
    await expect(talk).toContainText('has read: The person has taken back all that you have read about them here.', soon);
    await a.restart('SIGKILL');
    expect(await (await fetch(`${api}/mine`)).json()).toMatchObject({ things: [] });
  });
});
