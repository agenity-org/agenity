// Without a line to Agenity: what stood there stays, with how old it is, the page says once that there is none, and when it is back everything is of
// now without a reload. Not only the page is asked but the program too: it is stopped under the page and started again.
import { readFileSync } from 'node:fs';
import type { ServerResponse } from 'node:http';
import { expect, test, type Page } from '@playwright/test';
import { bar, go, newWork, show, signsOut, tab, tells } from './page';
import { endAll, notBuilt, program, soon } from './program';
import { courseOf, nowOf } from './courses';
import { agent, standIn, type StandIn } from './stand-in';
import { MADE } from './stand-in/artifacts';
import { ticket } from './tickets';
import { w as words } from '../src/words/index.js';

const BAKERY = JSON.parse(readFileSync(new URL('./library.json', import.meta.url), 'utf8'));
const REPO = BAKERY.library.repo as string;

let api: StandIn;
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('lead', { team: 'shop', repo_url: REPO, plan: { goal: 'A bakery' } }), agent('ann', { team: 'shop', repo_url: REPO })];
  api.library.shop = structuredClone(BAKERY);
  api.course.shop = courseOf('shop');
  api.of.plan.now = nowOf('shop');
  api.of.plan.projects.shop = { of: 32, done: 24, left: 8 };
  api.of.artifacts.has = MADE();
  api.board = { server: 'GitHub', cards: [ticket(11, 'Pay with a card', 'ready', { points: 8 }), ticket(9, 'Choose a time to collect', 'work', { points: 5, agent: 'ann' }), ticket(3, 'The door says when it is open', 'proven', { points: 3 })] };
  api.messages = [{ id: 'm1', author: 'operator', body: '@lead Bake bread', created_at: new Date().toISOString() }];
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
});
test.afterEach(async () => { api.close(); await endAll(); });

const cut = () => { api.instead = (res) => { res.destroy(); }; };
const line = (page: Page) => page.getByTestId('no-line');
/** Whatever tells of a trouble, wherever it stands: each sentence as often as somebody reads it. */
const troubles = async (page: Page) => (await page.evaluate(() => document.body.innerText)).split('\n').map((l) => l.trim())
  .filter((l) => /does not answer|could not|cannot be|not known|did not say|failed|^try again|trying again|connection|loading/i.test(l));
const ONCE = /^Agenity does not answer\. This is how it was at \d{1,2}:\d\d( [AP]M)?, and it goes on by itself\.\s*$/;

for (const [width, height] of [[1360, 860], [390, 780]]) test.describe(`${width} wide`, () => {
  test.use({ viewport: { width, height } });

  test('what stood there stays in each place, one line says once that there is none, and then all of it is of now', async ({ page }, info) => {
    await page.goto(`${api.url}/app/?project=shop#/board`);
    await expect(page.getByText('Choose a time to collect')).toBeVisible();
    await go(page, 'Home');
    await expect(page.getByText('8 of 32 points left')).toBeVisible();
    await go(page, 'Library');
    await expect(page.getByRole('link', { name: /What the front page could look like/ })).toBeVisible();
    await tab(page, 'Relations').click();
    await expect(page.getByTestId('library-map')).toBeVisible();
    await go(page, 'Board');
    cut();
    await expect(line(page)).toHaveText(ONCE, soon);
    await expect(page.getByText('Choose a time to collect')).toBeVisible();

    // From place to place: none is empty, and none says it again.
    for (const [where, there] of [
      ['Home', page.getByText('8 of 32 points left')], ['Library', page.getByRole('link', { name: /What the front page could look like/ })],
      ['Agents', page.getByTestId('conversation')], ['Board', page.getByText('Choose a time to collect')],
    ] as const) {
      await go(page, where);
      await expect(there, where).toBeVisible();
      await page.waitForTimeout(600);
      expect(await troubles(page), where).toEqual([expect.stringMatching(ONCE)]);
      await expect(page.getByRole('alert'), where).toHaveCount(0);
      if (where !== 'Library') continue;
      await tab(page, 'Relations').click();
      await expect(page.getByTestId('library-map')).toBeVisible();
      expect(await troubles(page), 'Relations').toEqual([expect.stringMatching(ONCE)]);
    }
    await page.screenshot({ path: info.outputPath('without-a-line.png') });

    // Nobody has looked at this one yet. It is not lost, it comes.
    await page.evaluate(() => { location.hash = '#/ticket/3'; });
    await expect(page.getByRole('dialog').getByText('Not here yet. It comes by itself.')).toBeVisible();
    expect(await troubles(page)).toEqual([expect.stringMatching(ONCE)]);
    await page.screenshot({ path: info.outputPath('not-here-yet.png') });

    // Meanwhile the world went on. The line is back, and nobody reloads.
    api.board.cards.push(ticket(12, 'Bread for tomorrow', 'ready', { points: 2 }));
    api.of.plan.projects.shop = { of: 34, done: 27, left: 7 };
    api.instead = null;
    await expect(page.getByRole('dialog').getByText('The door says when it is open')).toBeVisible(soon);
    await expect(line(page)).toHaveCount(0, soon);
    await page.keyboard.press('Escape');
    await expect(page.getByText('Bread for tomorrow')).toBeVisible();
    await go(page, 'Home');
    await expect(page.getByText('7 of 34 points left')).toBeVisible();
    expect(await troubles(page)).toEqual([]);
  });

  test('what is older says from when it is, until the new one is there', async ({ page }) => {
    await page.clock.install({ time: new Date(2026, 11, 30, 22, 0) });
    await page.goto(`${api.url}/app/?project=shop#/home`);
    await expect(page.getByText('8 of 32 points left')).toBeVisible();
    await go(page, 'Board');
    await expect(page.getByText('Choose a time to collect')).toBeVisible();
    await page.clock.fastForward('03:00:00');
    await expect.poll(() => api.calls.length).toBeGreaterThan(0);
    await page.waitForTimeout(500);
    cut();
    await page.clock.fastForward(3000);
    await page.clock.fastForward(3000);
    await expect(line(page)).toContainText(/This is how it was at 0?1:0\d( AM)?,/, soon);
    await expect(page.getByTestId('as-of'), 'the board was asked for again since').toHaveCount(0);
    await go(page, 'Home');
    await expect(page.getByTestId('as-of')).toHaveText(/^This is how it was yesterday, (22:0\d|10:0\d PM)\.$/);
    await expect(page.getByText('8 of 32 points left')).toBeVisible();
    api.instead = null;
    await page.clock.fastForward(3000);
    await expect(page.getByTestId('as-of')).toHaveCount(0, soon);
  });

  test('nobody is at work on what never reached them', async ({ page }) => {
    api.sessions[0] = { ...api.sessions[0], idle_seconds: 1, bytes_5m: 900 };
    await page.goto(`${api.url}/app/?project=shop#/talk/lead`);
    const talk = page.getByTestId('conversation');
    await expect(talk.getByText('Bake bread')).toBeVisible();
    await expect(talk.getByTestId('at-work')).toBeVisible();
    cut();
    await talk.getByRole('textbox').fill('And rolls');
    await talk.getByRole('textbox').press('Enter');
    await expect(talk.getByText('And rolls')).toBeVisible();
    await expect(talk.getByTestId('at-work')).toHaveCount(0);
    await expect(line(page)).toBeVisible(soon);
    await expect(talk.getByTestId('at-work')).toHaveCount(0);
    await expect(talk.getByText('Bake bread')).toBeVisible();
  });
});

test('one call that finds nobody is no news', async ({ page }) => {
  await page.goto(`${api.url}/app/?project=shop#/board`);
  await expect(page.getByText('Choose a time to collect')).toBeVisible();
  let said = false;
  await page.exposeFunction('says', () => { said = true; });
  await page.evaluate(() => new MutationObserver(() => { if (document.querySelector('[data-testid="no-line"]')) (window as any).says(); }).observe(document.body, { childList: true, subtree: true }));
  const before = api.calls.length;
  let first = true;
  api.instead = (res) => { if (!first) return false; first = false; res.destroy(); };
  await expect.poll(() => first).toBe(false);
  await page.waitForTimeout(3500);
  expect(api.calls.length).toBeGreaterThan(before);
  expect(said).toBe(false);
});

test('what the person does without a line says so at once, where they did it', async ({ page }) => {
  await page.goto(`${api.url}/app/?project=shop#/board`);
  await expect(page.getByText('Choose a time to collect')).toBeVisible();
  await tells(page, 'My subscriptions');
  cut();
  await expect(line(page)).toBeVisible(soon);
  await newWork(page);
  const sheet = page.getByRole('dialog', { name: 'New work' });
  await sheet.getByRole('textbox').first().fill('Bread for the weekend');
  await expect(sheet.locator('.project')).toHaveCount(0);
  expect((await troubles(page)).filter((l) => !ONCE.test(l)), 'the sheet does not tell the same once more').toEqual([]);
  api.instead = null;
  await expect(sheet.locator('.project'), 'and then the rest of the form is there by itself').toBeVisible(soon);
  await expect(sheet.getByRole('textbox').first()).toHaveValue('Bread for the weekend');
});

for (const lasts of [0, 2500]) test(`a question that was on its way when the line went is no trouble of its own (${lasts} ms)`, async ({ page }) => {
  await page.goto(`${api.url}/app/?project=shop#/board`);
  await expect(page.getByText('Choose a time to collect')).toBeVisible();
  let held: ServerResponse | undefined;
  api.instead = (res) => { if (held || !res.req.url!.endsWith('/vault')) return false; held = res; };
  await tells(page, 'My subscriptions');
  await expect.poll(() => !!held).toBe(true);
  await page.waitForResponse(/api.v1.sessions/); // answered after that one was asked
  cut();
  held!.destroy();
  await expect(line(page)).toBeVisible(soon);
  await page.waitForTimeout(lasts);
  expect((await troubles(page)).filter((l) => !ONCE.test(l))).toEqual([]);
  api.instead = null;
  await expect(line(page)).toHaveCount(0, soon);
  await expect(page.getByTestId('setup-models').getByText(words.setup.models.waits), 'and it comes by itself').toHaveCount(0, soon);
});

test('a call that was on its way when the line broke tells nothing beside it, also when the line is back', async ({ page }) => {
  await page.goto(`${api.url}/app/?project=shop#/board`);
  await expect(page.getByText('Choose a time to collect')).toBeVisible();
  // What the page asks for goes on being answered, but for one call. So that one began before the last answer.
  let held: ServerResponse | null = null, after = 0;
  api.instead = (res) => { if (!held && res.req.url!.endsWith('/api/v1/setup')) { held = res; return; } if (held) after++; return false; };
  await tells(page, 'Places');
  await expect.poll(() => after, soon).toBeGreaterThan(3);
  await page.waitForTimeout(200);
  cut();
  held!.destroy();
  await expect(line(page)).toBeVisible(soon);
  expect((await troubles(page)).filter((l) => !ONCE.test(l))).toEqual([]);
  api.instead = null;
  await expect(line(page)).toHaveCount(0, soon);
  expect(await troubles(page)).toEqual([]);
});

test('whoever signs out leaves nothing behind for the next one', async ({ page }) => {
  await page.setViewportSize({ width: 1360, height: 860 });
  await page.goto(`${api.url}/app/?project=shop#/home`);
  await expect(page.getByText('8 of 32 points left')).toBeVisible();
  await signsOut(page);
  await expect(bar(page)).toHaveCount(0);
  api.of.plan.projects.shop = { of: 5, done: 0, left: 5 };
  let holds = () => {};
  const waits = new Promise<void>((go) => { holds = go; });
  await page.route('**/api/v1/progress?*', async (route) => { await waits; await route.continue(); });
  await page.getByLabel(/token/i).fill('x');
  await page.getByRole('button', { name: words.frame.enter }).click();
  await go(page, 'Home');
  await page.waitForTimeout(500);
  await expect(page.getByText('8 of 32 points left')).toHaveCount(0);
  holds();
  await expect(page.getByText('5 of 5 points left')).toBeVisible();
});

test.describe('with the program', () => {
  test.skip(notBuilt, 'the program is not built: go build -o ./agenity ./cmd/agenity');
  test('it stops and starts: what stood there stays, and what was new meanwhile is there without a reload', async ({ page }) => {
    test.setTimeout(120_000);
    const a = await program('local');
    const call = (path: string, body: object) => fetch(`http://127.0.0.1:${a.port}/api/v1${path}`, { method: 'POST', headers: { authorization: `Bearer ${a.token}`, 'content-type': 'application/json' }, body: JSON.stringify(body) });
    expect((await call('/sessions', { name: 'ann', agent: 'sovereign-shell', team: 'shop', cwd: a.work })).status).toBe(201);
    await page.setViewportSize({ width: 1360, height: 860 });
    await page.addInitScript((t) => localStorage.setItem('chepherd-token', t), a.token);
    await page.goto(`http://127.0.0.1:${a.port}/app/?project=shop#/team`);
    const team = page.locator('#content');
    await expect(team.getByText('ann').first()).toBeVisible(soon);
    await go(page, 'Home');
    await page.waitForTimeout(1000);
    await show(page, 'Terminals');
    let reloads = 0;
    page.on('load', () => reloads++);

    await a.restart('SIGTERM', async () => {
      await expect(line(page)).toHaveText(ONCE, soon);
      await expect(team.getByText('ann').first()).toBeVisible();
      await go(page, 'Home');
      await page.waitForTimeout(600);
      expect(await troubles(page)).toEqual([expect.stringMatching(ONCE)]);
      await show(page, 'Terminals');
      await expect(team.getByText('ann').first()).toBeVisible();
    });
    await expect(line(page)).toHaveCount(0, soon);
    expect((await call('/sessions', { name: 'ben', agent: 'sovereign-shell', team: 'shop', cwd: a.work })).status).toBe(201);
    await expect(team.getByText('ben').first()).toBeVisible(soon);
    expect(await troubles(page)).toEqual([]);
    expect(reloads).toBe(0);
  });
});
