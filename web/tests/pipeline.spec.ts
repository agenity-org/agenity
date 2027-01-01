// The whole way of a ticket, from its begin to its release (docs/adr/0082): a project that has all eight steps, one that has three, and one that security holds up.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { agent, standIn, type StandIn } from './stand-in';
import { ticket } from './tickets';

let api: StandIn, pageErrors: string[];
test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const NOW = '2026-12-29T10:30:00Z', REPO = 'https://git.example.org/ada/bakery';
const at = (day: number, hour: number, minute = 0) => new Date(Date.UTC(2026, 11, day, hour - 4, minute)).toISOString(); // in Muscat
const ALL = ['wishes', 'ready', 'work', 'checked', 'safe', 'read', 'merged', 'tried', 'proven', 'rolled_out'];
const NAMES = ['Built', 'Checks', 'Security', 'Second reader', 'Merged', 'Test place', 'Proven', 'Released'];
const NONE = ['', 'no checks yet', 'no security yet', 'no reader yet', 'no merge yet', 'no test place yet', '', 'no release yet'];
const round = (more = {}) => ({ id: 'r1', repo: REPO, state: 'runs', branch: 'feat/times', commit: 'abcdef0123', agent: 'ann', tickets: [9], step: 'tests', asked: at(29, 14, 25), ...more });
const looked = (n: number, by: any[] = []) => [{ name: 'security.secrets', state: 'measured', value: n, of: 0, parts: by }, { name: 'security.known', state: 'measured', value: 0, of: 31 }, { name: 'security.code', state: 'unknown', why: 'nothing-that-it-reads' }];

/** A project with each of the eight steps: what is in the box now, what waits for the person, and what is out. */
function bakery() {
  api.sessions = [agent('lead', { team: 'bakery', repo_url: REPO, plan: { goal: 'Take orders for bread' } }), agent('ann', { team: 'bakery', repo_url: REPO, crew: { ticket: { number: 9, title: 'Choose a time to collect' }, tries: [{ agent: 'ann', state: 'runs', step: 'command', command: 'go test ./...', since: at(29, 14, 26), ticket: 9 }] } })];
  api.board = {
    server: 'Our Git', steps: ALL, cards: [
      ticket(9, 'Choose a time to collect', 'work', { points: 5, agent: 'ann', now: { safe: 'passed', checked: 'runs', tried: 'runs' }, passed: ['checks_failed', 'safe'] }),
      ticket(8, 'The list of orders loads twice', 'work', { type: 'bug', handed: true, passed: ['checked', 'safe', 'tried'] }),
      ticket(7, 'Order bread and choose a time', 'built', { points: 8, asked: 'person', passed: ['checked', 'safe', 'read', 'merged', 'tried'] }),
      ticket(5, 'Pay with a card', 'proven', { now: { rolled_out: 'asks' }, passed: ['checked', 'unseen', 'merged', 'proven'] }),
      ticket(2, 'The page of the bakery', 'proven', { passed: ['checked', 'safe', 'read', 'merged', 'tried', 'proven', 'rolled_out'] }),
      ticket(1, 'The first bread', 'proven'),
    ],
  };
  api.sheets[2] = {
    steps: ALL, out: { how: 'step', run: 's1', step: 'deploy', place: 'the shop', commit: 'abcdef0123456789', at: at(29, 9) }, looked: looked(0),
    way: [['wishes', 27], ['ready', 27], ['work', 28], ['review', 28], ['safe', 28], ['checked', 28], ['read', 28], ['merged', 28], ['tried', 28], ['built', 28], ['proven', 28], ['rolled_out', 29]].map(([step, day], i) => ({ step, at: at(day as number, 9, i), by: step === 'proven' ? { person: true } : {} })),
  };
  api.sheets[9] = { steps: ALL, way: [{ step: 'work', at: at(29, 9), by: { agent: 'ann', id: 'ann' } }], round: round(), looked: looked(0) };
  api.progress.bakery = {
    repo: REPO, server: 'Our Git', tickets: [], agents: [],
    checks: { rounds: [round()], where: { place: 'box', kind: 'cluster', words: '', ran: true }, clusters: [{ id: 'k1', name: 'The cluster in the hall' }], settings: { at: 'k1' } },
  };
  api.steps.steps = [{ name: 'deploy', place: 'the shop', accepted: 'x', at: at(28, 9) }];
}
async function open(page: Page, where: string, { theme = 'light', width = 1440 } = {}) {
  await page.setViewportSize({ width, height: width === 390 ? 844 : 900 });
  await page.clock.setFixedTime(NOW);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/?project=bakery${where}`);
}
const pipeline = (page: Page) => page.getByTestId('pipeline');
const row = (page: Page, n: number) => pipeline(page).locator(`li[data-ticket="${n}"]`);
const of = (page: Page, n: number) => row(page, n).locator('ol li').evaluateAll((all) => all.map((e) => e.textContent!.replace(/\s+/g, ' ').trim()));
const runsAt = (page: Page) => page.getByTestId('where-runs').getByRole('link').evaluateAll((all) => all.map((e) => [e.querySelector('small')!.textContent, e.querySelector('b')!.textContent]));
const sheet = (page: Page) => page.getByRole('dialog');
const step = (page: Page, id: string) => sheet(page).getByTestId('way').locator(`[data-step="${id}"]`);
const words = (...is: string[]) => is.map((s, i) => `${NAMES[i]}: ${s}`);
const fits = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
/** No control is smaller than a finger, and none lies over another one. */
const taps = (page: Page) => pipeline(page).locator('[data-testid="where-runs"] a, li[data-ticket] a').evaluateAll((all) => {
  const its = all.map((e) => ({ name: e.textContent!.trim(), is: e.getBoundingClientRect() }));
  const over = its.filter((a, i) => its.slice(i + 1).some((b) => a.is.left < b.is.right - 1 && b.is.left < a.is.right - 1 && a.is.top < b.is.bottom - 1 && b.is.top < a.is.bottom - 1));
  return [...its.filter((a) => a.is.height < 44), ...over].map((a) => a.name);
});

for (const width of [1440, 390]) {
  for (const theme of ['light', 'dark']) {
    test(`a project with all eight steps (${width}, ${theme})`, async ({ page }, info) => {
      bakery();
      await open(page, '#/board/pipeline', { theme, width });
      await expect.poll(() => runsAt(page)).toEqual([['Code', 'Our Git'], ['Builds and checks', 'The cluster in the hall'], ['Test place', 'The cluster in the hall'], ['Released to', 'the shop']]);
      expect(await pipeline(page).locator('li[data-ticket]').evaluateAll((all) => all.map((e) => Number((e as HTMLElement).dataset.ticket)))).toEqual([7, 9, 8, 5, 2]); // what waits for the person, what is at work, what waits for its release
      expect(await of(page, 9)).toEqual(words('now', 'runs', 'done', 'not yet', 'not yet', 'runs', 'not yet', 'not yet'));
      expect(await of(page, 8)).toEqual(words('done', 'done', 'done', 'now', 'not yet', 'done', 'not yet', 'not yet'));
      expect(await of(page, 7)).toEqual(words('done', 'done', 'done', 'done', 'done', 'done', 'waits for you', 'not yet'));
      expect(await of(page, 5)).toEqual(words('done', 'done', 'nobody could look', 'went on without it', 'done', 'went on without it', 'done', 'waits for you'));
      expect(await of(page, 2)).toEqual(words('done', 'done', 'done', 'done', 'done', 'done', 'done', 'done'));
      expect(await paleTexts(page, '[data-testid=pipeline]')).toEqual([]);
      expect(await fits(page)).toBeLessThanOrEqual(0);
      expect(await taps(page)).toEqual([]);
      await page.screenshot({ path: info.outputPath(`whole-${width}-${theme}.png`), fullPage: true });

      // A tap on a step shows what happened there.
      await row(page, 2).locator('[data-step="rolled_out"] a').click();
      await expect(page).toHaveURL(/#\/ticket\/2\/rolled_out$/);
      await expect(step(page, 'rolled_out')).toContainText('By the step deploy, into the shop, since Tue 29 Dec, 09:00.');
      await expect(step(page, 'rolled_out')).toContainText('With the code of abcdef01.');
      await expect(step(page, 'rolled_out')).toBeInViewport();
      await expect(step(page, 'safe')).not.toHaveAttribute('open'); // it is out
      await step(page, 'safe').locator('summary').click();
      await expect(step(page, 'safe')).toContainText('Secrets in the code: None');
      await expect(step(page, 'safe')).toContainText('Unsafe code: Nobody has measured it.');
      expect(await paleTexts(page, 'dialog')).toEqual([]);
      expect(await sheet(page).evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0);
      await page.screenshot({ path: info.outputPath(`way-${width}-${theme}.png`) });
    });

    test(`a project with three steps (${width}, ${theme})`, async ({ page }, info) => {
      api.sessions = [agent('lead', { team: 'bakery', repo_url: REPO })];
      const steps = ['wishes', 'ready', 'work', 'merged', 'proven'];
      api.sheets[3] = { steps };
      api.board = { server: 'Our Git', steps, cards: [ticket(3, 'The door says when it is open', 'work', { agent: 'lead' }), ticket(4, 'A bell', 'built', { asked: 'lead', passed: ['merged'] })] };
      api.progress.bakery = { repo: REPO, server: 'Our Git', tickets: [], agents: [], checks: { rounds: [], where: { place: 'beside', kind: '', words: '' }, clusters: [], settings: {} } };
      await open(page, '#/board/pipeline', { theme, width });
      await expect.poll(() => runsAt(page)).toEqual([['Code', 'Our Git'], ['Builds and checks', 'Beside Agenity, without a box'], ['Test place', 'no test place yet'], ['Released to', 'no release yet']]);
      expect(await of(page, 3)).toEqual(['Built: now', NONE[1], NONE[2], NONE[3], 'Merged: not yet', NONE[5], 'Proven: not yet', NONE[7]]);
      expect(await of(page, 4)).toEqual(['Built: done', NONE[1], NONE[2], NONE[3], 'Merged: done', NONE[5], 'Proven: now', NONE[7]]);
      await expect(row(page, 3).locator('ol a'), 'what is not there leads nowhere').toHaveCount(3);
      expect(await paleTexts(page, '[data-testid=pipeline]')).toEqual([]);
      expect(await fits(page)).toBeLessThanOrEqual(0);
      await page.screenshot({ path: info.outputPath(`three-${width}-${theme}.png`), fullPage: true });
      await row(page, 3).locator('a').first().click();
      await expect(sheet(page).getByTestId('way').locator('details')).toHaveCount(3);
      await expect(step(page, 'safe')).toHaveText(/Security\s*no security yet/);
    });

    test(`security holds a ticket up (${width}, ${theme})`, async ({ page }, info) => {
      bakery();
      Object.assign(api.board.cards[0], { now: {}, passed: ['unsafe'] });
      api.sheets[9] = {
        steps: ALL, looked: looked(1, [{ part: 'password', value: 1 }]), round: round({ state: 'red', step: 'safe', words: 'A password stands in the code.', first_error: 'shop/pay.go:12: a password' }),
        way: [{ step: 'work', at: at(29, 9), by: { agent: 'ann', id: 'ann' } }, { step: 'unsafe', at: at(29, 14, 27), by: {} }],
      };
      await open(page, '#/board/pipeline', { theme, width });
      await expect.poll(async () => (await of(page, 9)).slice(0, 5)).toEqual(['Built: now', 'Checks: not yet', 'Security: failed', 'Second reader: not yet', 'Merged: not yet']);
      await row(page, 9).locator('[data-step="safe"] a').click();
      await expect(step(page, 'safe')).toHaveAttribute('open');
      await expect(step(page, 'safe').locator('.fact')).toHaveText('failed'); // one of the three could not look, so nobody knows how many there are
      await expect(step(page, 'safe')).toContainText('Security held it up');
      await expect(step(page, 'safe').getByTestId('round')).toContainText('shop/pay.go:12: a password');
      await expect(step(page, 'checked').getByTestId('round')).toHaveCount(0);
      expect(await paleTexts(page, 'dialog')).toEqual([]);
      await page.screenshot({ path: info.outputPath(`red-${width}-${theme}.png`) });
    });
  }
}

test('with the keyboard alone: from ticket to ticket, along its steps, into one and back', async ({ page }) => {
  bakery();
  await open(page, '#/board/pipeline');
  await row(page, 9).locator('a').first().focus();
  await page.keyboard.press('Tab');
  await expect(row(page, 8).locator('a').first(), 'the tab key goes from ticket to ticket').toBeFocused();
  for (let i = 0; i < 3; i++) await page.keyboard.press('ArrowRight');
  await expect(row(page, 8).locator('[data-step="safe"] a')).toBeFocused();
  await page.keyboard.press('ArrowLeft');
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/#\/ticket\/8\/checked$/);
  await expect(step(page, 'checked').locator('summary')).toBeFocused();
  await expect(step(page, 'checked')).toHaveAttribute('open');
  await page.keyboard.press('Enter');
  await expect(step(page, 'checked')).not.toHaveAttribute('open');
  await page.keyboard.press('Escape');
  await expect(sheet(page)).toHaveCount(0);
  await expect(page).toHaveURL(/#\/board\/pipeline$/);
  await expect(row(page, 8).locator('[data-step="checked"] a')).toBeFocused();
  // Above it, each part leads to its line in Places.
  await page.getByTestId('where-runs').getByRole('link', { name: /Test place/ }).focus();
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/#\/places\/all\/tests$/);
});

test('each step turns while somebody looks, in the list and in the sheet', async ({ page }) => {
  bakery();
  await open(page, '#/ticket/9/checked');
  await expect(step(page, 'checked').locator('.fact')).toHaveText('runs');
  await expect(step(page, 'tried').getByTestId('tries')).toContainText('go test ./...');
  Object.assign(api.board.cards[0], { now: {}, handed: true, passed: ['checked', 'safe', 'read', 'merged'] });
  api.sheets[9] = { ...api.sheets[9], round: round({ state: 'green', step: '' }), way: [{ step: 'work', at: at(29, 9), by: {} }, { step: 'review', at: at(29, 14), by: {} }, { step: 'safe', at: at(29, 14, 27), by: {} }, { step: 'checked', at: at(29, 14, 29), by: {} }, { step: 'read', at: at(29, 14, 29), by: {} }, { step: 'merged', at: at(29, 14, 30), by: {} }] };
  api.courseNews();
  await expect(step(page, 'checked').locator('.fact')).toHaveText('Tue 29 Dec, 14:29');
  await expect(step(page, 'merged').locator('.fact')).toHaveText('Tue 29 Dec, 14:30');
  await page.keyboard.press('Escape');
  await page.evaluate(() => { location.hash = '#/board/pipeline'; });
  await expect.poll(async () => (await of(page, 9)).slice(0, 5)).toEqual(words('done', 'done', 'done', 'done', 'done'));
});
