// The page Records (docs/adr/0069): who did what, and when, people and agents in one log with a search, three lists and a table to take away; and
// where all of it lies. The answers of the daemon are made up.
import { readFileSync } from 'node:fs';
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, chooses, tab, writes } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { act, ago, gone } from './stand-in/history';

let api: StandIn, wrong: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('lead', { team: 'shop' }), agent('eve', { team: 'blog' })];
  api.of.history.records = [
    act(1), act(2, { who: 'dev-1', side: 'agent', does: 'has merged ticket #15', kind: 'work', ticket: 15, about: 'The order page' }),
    act(3, { who: 'Ada', me: true, does: 'has changed how many agents work at once', kind: 'settings', team: '' }),
    act(4, { who: 'Agenity', side: 'agenity', does: 'A new agent goes on as "dev-2" on another subscription' }),
    act(5, { who: 'Grace', of: 'person:p-2', does: 'has let Ben in', kind: 'people', team: '', at: ago(60 * 24 * 12) }),
    act(6, { who: 'dev-9', side: 'agent', does: 'is gone', agent: 'p1', team: 'blog' }),
  ];
  wrong = [];
  page.on('pageerror', (e) => wrong.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(wrong, 'errors on the page').toEqual([]);
});
async function open(page: Page, to = '#/records', { width = 1440, height = 900, theme = 'light' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await bar(page).waitFor();
}
const content = (page: Page) => page.locator('#content');
const rows = (page: Page) => page.getByTestId('records').locator('[data-side]');

test('people and agents stand in one log, the newest first, and each line leads to what it is about', async ({ page }) => {
  api.of.history.past = [gone('p1', { name: 'dev-9', team: 'blog' })];
  await open(page);
  await expect(rows(page)).toHaveCount(6);
  await expect(rows(page).nth(0)).toContainText('Ada has started the agent ben');
  await expect(rows(page).nth(1)).toContainText('dev-1 has merged ticket #15');
  await expect(rows(page).nth(2), 'what I did is said to me').toContainText('You have changed how many agents work at once');
  await expect(rows(page).nth(3), 'what is a whole sentence stays one').toContainText('A new agent goes on as "dev-2" on another subscription');
  await rows(page).nth(1).click();
  await expect(page).toHaveURL(/15/);
  await page.goBack();
  await rows(page).nth(5).click();
  await expect(page.getByTestId('one-agent')).toHaveAttribute('data-agent', 'p1');
});

test('one finds a line by words, by who, by what and by time, in one project or in all of them, and takes away what one sees', async ({ page }) => {
  api.of.history.people = [{ id: 'p-1', name: 'Ada', me: true }, { id: 'p-2', name: 'Grace' }];
  await open(page);
  await chooses(page, 'Who', 'All agents');
  await expect(rows(page)).toHaveCount(2);
  await chooses(page, 'Who', 'Grace');
  await expect(rows(page)).toHaveText([/Grace has let Ben in/]);
  await chooses(page, 'Who', 'Everybody');
  await chooses(page, 'What', 'Settings');
  await expect(rows(page)).toHaveText([/You have changed/]);
  await chooses(page, 'What', 'Everything');
  await chooses(page, 'Since', '7 days');
  await expect(rows(page)).toHaveCount(5);
  await writes(page, 'merged');
  await expect(rows(page)).toHaveText([/merged ticket/]);
  await expect(page, 'the address carries it').toHaveURL(/q=merged/);
  const file = page.waitForEvent('download');
  await page.getByRole('button', { name: 'Export' }).click();
  const got = await file;
  expect(got.suggestedFilename()).toBe('agenity-records.csv');
  expect(readFileSync(await got.path(), 'utf8').split('\n'), 'the table holds what one looks at').toHaveLength(2);
  await page.goto(`${api.url}/app/?project=blog#/records`);
  await expect(rows(page)).toHaveText([/dev-9 is gone/]);
});

test('an empty log, a search without a find, and an answer that fails each say what is so', async ({ page }) => {
  await open(page, '?q=nothing+like+it#/records');
  await expect(content(page)).toContainText('Nothing fits what you look for');
  await expect(page.getByRole('button', { name: 'Export' }), 'there is nothing to take away').toHaveCount(0);
  api.of.history.records = [];
  await page.goto(`${api.url}/app/#/records`);
  await expect(content(page)).toContainText('Nothing is written down yet');
  api.of.history.no = 'The disk is full.';
  await page.reload();
  await expect(content(page).getByRole('alert')).toContainText('The records cannot be read now');
  await expect(content(page).getByRole('alert')).toContainText('The disk is full.');
  api.of.history.no = ''; api.of.history.takes = 700; api.of.history.records = [act(1, { does: '<img src=x onerror="window.hurt=1"> has gone' })];
  await content(page).getByRole('button', { name: 'Try again' }).click();
  await expect(rows(page)).toContainText('<img src=x');
  expect(await page.evaluate(() => (window as any).hurt)).toBeUndefined();
});

test('what happens while the page is open stands there by itself, and what was read stays', async ({ page }) => {
  await open(page);
  await expect(rows(page)).toHaveCount(6);
  const first = await rows(page).first().elementHandle();
  api.of.history.records.unshift(act(0, { does: 'has used the tool search_notes' }));
  api.news();
  await expect(rows(page).first()).toContainText('has used the tool search_notes');
  await expect(rows(page)).toHaveCount(7);
  expect(await first!.evaluate((row) => row.isConnected), 'a row that was there is not drawn anew').toBe(true);
  api.of.history.no = 'The disk is full.';
  const asked = page.waitForResponse((r) => r.url().includes('/records') && !r.ok());
  api.courseNews();
  await asked;
  await expect(rows(page), 'an answer that does not come takes nothing away').toHaveCount(7);
  await expect(content(page).getByRole('alert')).toHaveCount(0);

  api.of.history.no = '';
  api.of.history.records = Array.from({ length: 230 }, (_, i) => act(i + 1));
  await page.reload();
  await page.getByRole('button', { name: 'Show earlier ones' }).click();
  await expect(rows(page)).toHaveCount(200);
  api.of.history.records.unshift(act(0, { id: 'new', does: 'has come in between' }));
  api.news();
  await expect(rows(page).first()).toContainText('has come in between');
  await expect(rows(page), 'the earlier ones that were asked for stay').toHaveCount(201);
  await page.getByRole('button', { name: 'Show earlier ones' }).click();
  await expect(rows(page), 'none is missing and none stands there twice').toHaveCount(231);
});

test('a long log comes in pieces, when one asks for more', async ({ page }) => {
  api.of.history.records = Array.from({ length: 230 }, (_, i) => act(i));
  await open(page);
  await expect(rows(page)).toHaveCount(100);
  await page.getByRole('button', { name: 'Show earlier ones' }).click();
  await expect(rows(page)).toHaveCount(200);
  await page.getByRole('button', { name: 'Show earlier ones' }).click();
  await expect(rows(page)).toHaveCount(230);
  await expect(page.getByRole('button', { name: 'Show earlier ones' })).toHaveCount(0);
});

test('where it lies: what is counted stands there with its size, and who does not see all projects hears that', async ({ page }) => {
  api.of.history.lies = { agents: 214, steps_bytes: 21_400_000, records: 11_204, raw: 1, raw_bytes: 3_100_000_000 };
  await open(page);
  await tab(page, 'Storage').click();
  const line = (what: string) => content(page).getByRole('listitem').filter({ has: page.locator(`[data-lies="${what}"]`) });
  await expect(line('steps')).toContainText('214 agents');
  await expect(line('steps')).toContainText('It stays when the agent is gone.');
  await expect(line('raw')).toContainText('1 agent');
  await expect(line('raw')).toContainText('3.1 GB');
  await expect(line('acts')).toContainText('11,204');
  api.of.history.lies = null;
  await page.reload();
  await expect(content(page)).toContainText('Only somebody who sees all projects sees this');
  await expect(content(page).locator('[data-lies]')).toHaveCount(0);
});

for (const [size, width, height, theme] of [['a phone', 390, 844, 'light'], ['a small window at night', 720, 1000, 'dark'], ['a wide window at night', 1440, 900, 'dark']] as const) {
  test(`on ${size} the log and its places fit and can be read`, async ({ page }) => {
    api.of.history.records.unshift(act(0, { does: `has started the agent ${'with-a-name-without-an-end-'.repeat(12)}` }));
    api.of.history.lies = { agents: 2, steps_bytes: 4000, records: 1, raw: 0, raw_bytes: 0 };
    for (const [to, there] of [['#/records', '[data-side]'], ['#/records/storage', '[data-lies]']]) {
      await open(page, to, { width, height, theme });
      await expect(content(page).locator(there).first()).toBeVisible();
      expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), `${to}: wider than the screen`).toBeLessThanOrEqual(0);
      expect(await paleTexts(page, '#content'), `${to}: too pale`).toEqual([]);
    }
  });
}
