// How much of the work is done in one go (docs/adr/0081): one bar for each sprint under Speed and cost, who looks at the work, the tickets behind it, and the lines at a ticket.
import { test, expect, type Page } from '@playwright/test';
import { partsOf, toneOf } from '../src/lib/once.js';
import { paleTexts } from './contrast';
import { NOW, fills, once } from './numbers';
import { bar } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { ticket } from './tickets';

let api: StandIn;
let pageErrors: string[];
const url = 'https://github.com/example/reader', NAMES = ['reader', 'contract', 'website', 'notes'];
test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  api.sessions = NAMES.map((team, i) => agent(['ann', 'bob', 'cat', 'dan'][i], { team, repo_url: `https://github.com/example/${team}`, plan: { goal: 'It works' } }));
  fills(api, NAMES);
  api.board = { server: 'GitHub', cards: [ticket(141, 'Sign in with a link', 'work', { agent: 'ann' }), ticket(163, 'The link is refused on a phone', 'proven', { type: 'bug' }), ticket(7, 'Words for the first page', 'work', { agent: 'ann' }), ticket(8, 'A dark page', 'ready')] };
  const sheet = { text: 'A person gets a link and is signed in.', proven_when: 'A person signs in on a phone.', way: [{ step: 'ready', at: '2027-01-12T08:00:00Z', by: { agent: 'ann' } }], hands: [], models: {}, talk: [] };
  api.sheets[141] = { ...sheet, again: { ticket: 141, times: 4, tokens: 1_240_000, price: 310_000, repairs: [163, 171] } } as any;
  api.sheets[163] = { ...sheet, again: { ticket: 163, times: 1, tokens: 0, mends: 141, used: 190_000 } } as any;
  api.sheets[7] = { ...sheet, again: { ticket: 7, times: 1, tokens: 0 } } as any;
  api.sheets[8] = sheet as any;
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});
const COST = '/app/?project=reader#/home/cost';
async function open(page: Page, at = COST, theme = 'light') {
  await page.clock.setFixedTime(NOW);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(api.url + at);
  await expect(bar(page)).toBeVisible();
}
const card = (page: Page) => page.getByTestId('once'), list = (page: Page) => page.getByTestId('repeats'), lines = (page: Page) => page.getByTestId('ticket-again');
const answer = (page: Page) => card(page).locator('.head b');

test('one bar for each of the last sprints, with what was done again, the checks and the first time', async ({ page }) => {
  await open(page);
  await expect(card(page).getByRole('heading')).toHaveText('In one go');
  await expect(answer(page)).toHaveText('88 of 100 tokens');
  await expect(answer(page)).toHaveClass(/^good /);
  // The picture and its table say the same.
  await expect(card(page).locator('.row small')).toHaveText(['41', '38', '33', '30', '26', '22', '18', '16', '12']);
  const rows = card(page).getByRole('table', { name: 'What the tokens of the last sprints went into, of 100' }).getByRole('row');
  await expect(rows).toHaveCount(10);
  await expect(rows.nth(0)).toHaveText('Sprintdone againchecksfor the first timeFinished tickets');
  await expect(rows.nth(1)).toHaveText('8 sprints ago4115446');
  await expect(rows.last()).toHaveText('This sprint1217718');
  const heights = await card(page).locator('.row').last().locator('i').evaluateAll((all) => all.map((e) => e.getBoundingClientRect().height));
  const whole = heights.reduce((a, b) => a + b, 0);
  expect(heights.map((h) => Math.round((100 * h) / whole)), 'each part is as high as its share').toEqual([12, 17, 71]);
  await expect(card(page)).toContainText('Repairs of our own work bring no points. They stand here.');
  await expect(card(page)).toContainText('How often an agent reads the same file again is not measured here.');
  await expect(card(page).getByTestId('once-since')).toHaveCount(0);
});

test('the numbers of the project decide the colour, and of too few tickets there is none', async ({ page }) => {
  const is = api.of.plan.projects.reader;
  for (const [again, tickets, tone, says] of [[21, 9, 'late', '79 of 100 tokens'], [36, 9, 'bad', '64 of 100 tokens'], [36, 2, '', '64 of 100 tokens, of 2 tickets'], [20, 9, 'good', '80 of 100 tokens']] as const) {
    is.once = once(4, [[90, 5, 5, 9], [80 - again, 20, again, tickets]]);
    await open(page);
    await page.reload();
    await expect(answer(page)).toHaveText(says);
    await expect(answer(page)).toHaveClass(tone ? new RegExp(`^${tone} `) : /^(?!good|late|bad)/);
    await expect(card(page).getByText('The number gets a colour when 5 tickets are finished.')).toHaveCount(tone ? 0 : 1);
  }
  is.once = { ...is.once, tell: 10 };
  await page.reload();
  await expect(answer(page), 'the project has another number').toHaveClass(/^late /);
});

test('a sprint in which nothing was used yet, files that were read again, and the day from which on it counts like this', async ({ page }) => {
  const is = api.of.plan.projects.reader;
  is.once = once(4, [[50, 10, 40, 6], [90, 10, 0, 7], [0, 0, 0, 0]], { read: 1200, reread: 35, since: '2027-01-13T07:00:00Z' });
  await open(page);
  await expect(answer(page)).toHaveCount(0);
  await expect(card(page)).toContainText('No agent has used any tokens in this sprint yet.');
  await expect(card(page).getByRole('row').last()).toHaveText('This sprintnothingnothingnothing0');
  await expect(card(page)).toContainText('Agents read 35 of 1,200 files again that they had read before.');
  const since = 'Since 13 Jan repairs of our own work bring no points. What was before stays as it was.';
  await expect(card(page).getByTestId('once-since')).toHaveText(since);
  await expect(page.getByTestId('velocity-since')).toHaveText(since);
  await expect(list(page)).toContainText('Nothing was done again.');

  // The large picture says it too, and only where it shows something of before.
  api.course.reader = { ...(api.course.reader as any), once_since: '2027-01-13T07:00:00Z' };
  await page.goto(`${api.url}/app/?project=reader#/home/progress`);
  await page.reload();
  await expect(page.getByTestId('counts-since')).toHaveText(since);
  api.course.reader = { ...(api.course.reader as any), once_since: '2026-01-13T07:00:00Z' };
  await page.reload();
  await expect(page.getByTestId('hero')).toBeVisible();
  await expect(page.getByTestId('counts-since')).toHaveCount(0);
});

test('a project without sprints has days, and one in which nobody has used a token yet says so', async ({ page }) => {
  await open(page, '/app/?project=notes#/home/cost');
  await expect(card(page).getByRole('table', { name: 'What the tokens of the last days went into, of 100' }).getByRole('row').nth(1)).toHaveText('Yesterday1122671');
  api.of.plan.projects.notes.once = once(24, [[0, 0, 0, 0]]);
  await page.reload();
  await expect(card(page)).toContainText('It is known from the first tokens on that an agent has used for a ticket.');
  // An older daemon does not know it, and then there is no such card.
  delete api.of.plan.projects.notes.once;
  await page.reload();
  await expect(page.getByTestId('velocity')).toBeVisible();
  await expect(card(page)).toHaveCount(0);
  await expect(list(page)).toHaveCount(0);
});

test('behind it the tickets that were done again, the dearest first, and each leads to its ticket', async ({ page }) => {
  await open(page);
  const rows = list(page).getByRole('listitem');
  await expect(list(page).getByRole('heading')).toHaveText('Done again, the dearest first 14 tickets');
  await expect(rows).toHaveCount(6);
  await expect(rows.nth(0)).toContainText('#141 Sign in with a link');
  await expect(rows.nth(0)).toContainText('Fourth time, 1.2 million tokens again. Its repairs #163, #171 took 310 thousand tokens');
  await expect(rows.nth(2)).toContainText('Its repair #158 took 640 thousand tokens');
  await list(page).getByRole('button', { name: 'Show 6 more' }).click();
  await expect(rows).toHaveCount(12);
  await expect(list(page)).toContainText('And 2 more that cost less.');
  // With the keyboard alone: into the ticket, over its repair, and back.
  await rows.nth(0).getByRole('link').focus();
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/#\/ticket\/141$/);
  await expect(lines(page)).toContainText('Fourth time. What was done again took 1.2 million tokens.');
  await expect(lines(page)).toContainText('Its repairs have used 310 thousand tokens: #163 #171');
  await lines(page).getByRole('link', { name: '#163' }).focus();
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/#\/ticket\/163$/);
  await expect(lines(page)).toContainText('First time. It has used 190 thousand tokens.');
  await expect(lines(page)).toContainText('It repairs our own work, so it brings no points: #141');
  await page.keyboard.press('Escape');
  await expect(page).toHaveURL(/#\/home\/cost$/);
});

test('who checks the work, how often, how often it found something, and what one look takes', async ({ page }) => {
  const looks = page.getByTestId('looks'), rows = looks.getByRole('listitem');
  await open(page);
  await expect(looks.getByRole('heading')).toHaveText('Who checks, and what it finds');
  // A program has no tokens, and that is not said as 0.
  await expect(rows).toHaveText([/^Tests\s*1,840 runs\s*31 found\s*$/, /^Browser\s*212 looks\s*9 found\s*$/, /^Security\s*1,796 looks\s*4 found\s*$/, /^Second reader\s*14 reads\s*3 found\s*4\.1 million tokens each\s*$/, /^Proof\s*58 looks\s*0 found\s*310 thousand tokens each\s*$/]);
  await expect(looks).toContainText('In the last 7 days. However much one look finds, it counts once.');

  // It stands beside the number, and what a point costs leaves no empty field: it shares its place with the subscriptions.
  const box = async (id: string) => (await page.getByTestId(id).boundingBox())!;
  await page.setViewportSize({ width: 1440, height: 900 });
  const [once, beside, velocity, took, price, whose] = [await box('once'), await box('looks'), await box('velocity'), await box('took'), await box('price'), await box('whose')];
  expect([beside.y, beside.height], 'one row').toEqual([once.y, once.height]);
  expect(beside.x).toBeGreaterThan(once.x + once.width);
  expect([took.y, price.y], 'the next row').toEqual([velocity.y, velocity.y]);
  expect(whose.y).toBeGreaterThan(price.y + price.height);
  expect(whose.y + whose.height, 'they end where the others end').toBeCloseTo(velocity.y + velocity.height, 0);

  // The same for all projects, and an older daemon does not know it.
  await page.goto(`${api.url}/app/#/home/cost`);
  await expect(rows).toHaveCount(5);
  api.of.plan.top.looks = { days: 7, by: [{ who: 'tests', times: 1, found: 1 }, { who: 'reader', times: 1, found: 0 }] };
  await page.reload();
  await expect(rows).toHaveText([/^Tests\s*1 run\s*1 found\s*$/, /^Second reader\s*1 read\s*0 found\s*$/]);
  api.of.plan.top.looks = { days: 7, by: [] };
  await page.reload();
  await expect(looks).toContainText('Nothing was checked in the last 7 days.');
  await expect(rows).toHaveCount(0);
  delete api.of.plan.top.looks;
  await page.reload();
  await expect(card(page)).toBeVisible();
  await expect(looks).toHaveCount(0);
});

test('a place where nothing new begins stands above the list, and a ticket that waits for it says so', async ({ page }) => {
  const is = api.of.plan.projects.reader;
  await open(page);
  await expect(list(page)).toBeVisible();
  await expect(page.getByTestId('shut')).toHaveCount(0);
  is.once = { ...is.once, shut: [{ place: 'web/login', since: '2027-01-14T07:00:00Z', anew: 7, share: 48, by: [141, 88] }] };
  api.board.cards.find((c: any) => c.number === 8).held = { reds: 0, place: 'web/login', anew: 7 };
  await page.reload();
  const shut = page.getByTestId('shut');
  await expect(shut.getByRole('heading')).toHaveText('Nothing new begins here');
  await expect(shut.getByRole('listitem')).toHaveText(/^\s*web\/login\s*48 of 100 tokens there went into work that was done again, at #141, #88\. #7 builds it anew\.\s*$/);
  await shut.getByRole('link').focus();
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/#\/ticket\/7$/);
  await page.goto(`${api.url}/app/?project=reader#/board`);
  await expect(page.locator('[data-ticket="8"]')).toContainText('It waits until web/login is built anew, #7');
  await page.goto(`${api.url}/app/?project=reader#/ticket/8`);
  await expect(lines(page)).toHaveText(/^It waits until web\/login is built anew\s*#7\s*$/);
  await lines(page).getByRole('link', { name: '#7' }).click();
  await expect(page).toHaveURL(/#\/ticket\/7$/);
  await expect(lines(page)).toHaveText('First time.');
});

test('a ticket that goes well says that it is the first time, and one that nobody has begun says nothing', async ({ page }) => {
  await open(page, '/app/?project=reader#/ticket/7');
  await expect(lines(page)).toHaveText('First time.');
  await page.goto(`${api.url}/app/?project=reader#/ticket/8`);
  await expect(page.getByTestId('ticket').getByRole('heading', { name: 'A dark page' })).toBeVisible();
  await expect(lines(page)).toHaveCount(0);
});

test('all projects stand beside each other, each with its number', async ({ page }) => {
  await open(page, '/app/#/home/cost');
  await expect(answer(page)).toHaveText('75 of 100 tokens'); // 372 of 1,482
  const rows = card(page).getByRole('listitem');
  await expect(rows).toHaveText([/^\s*contract\s*56\s*$/, /^\s*notes\s*89\s*of 1 ticket\s*$/, /^\s*reader\s*74\s*$/, /^\s*website\s*96\s*of 2 tickets\s*$/]);
  await expect(list(page)).toHaveCount(0);
  // In the shape of a project a number of too few tickets has a hollow point.
  await page.goto(`${api.url}/app/#/home/quality`);
  const website = page.getByTestId('shapes').getByRole('region', { name: 'website' });
  await expect(website.locator('circle.few')).toHaveAttribute('data-axis', 'once');
  await expect(website.getByRole('listitem').last()).toHaveText('In one go: 96, of 2 tickets');
  await expect(page.getByTestId('shapes').locator('circle.few')).toHaveCount(1);
});

for (const theme of ['light', 'dark']) for (const [width, height] of [[390, 844], [1440, 900]]) {
  test(`it can be read and hit with a finger, ${width}, ${theme}`, async ({ page }, info) => {
    await page.setViewportSize({ width, height });
    const good = async (name: string, root: string) => {
      await page.mouse.move(width - 1, 1);
      await page.waitForTimeout(350);
      expect(await paleTexts(page, root), name).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth), name).toBeLessThanOrEqual(width);
      expect(await page.evaluate((r) => [...document.querySelectorAll(`${r} :is(a, button, summary)`)].filter((e) => { const b = e.getBoundingClientRect(); return b.width > 2 && (b.height < 43.5 || b.width < 43.5); }).map((e) => e.textContent!.trim()), root), name).toEqual([]);
      await page.screenshot({ path: info.outputPath(`${name}-${width}-${theme}.png`) });
    };
    api.of.plan.projects.reader.once = { ...api.of.plan.projects.reader.once, shut: [{ place: 'web/login', since: '2027-01-14T07:00:00Z', anew: 7, share: 48, by: [141, 88] }] };
    await open(page, COST, theme);
    await expect(card(page)).toBeVisible();
    await good('speed', '[data-testid="numbers"]');
    await page.getByTestId('looks').evaluate((e) => e.scrollIntoView({ block: 'center' }));
    await good('looks', '[data-testid="looks"]');
    await list(page).scrollIntoViewIfNeeded();
    await good('repeats', ':is([data-testid="repeats"], [data-testid="shut"])');
    await page.goto(`${api.url}/app/?project=reader#/ticket/141`);
    await expect(lines(page)).toBeVisible();
    await good('ticket', '[data-testid="ticket-again"]');
    await page.goto(`${api.url}/app/#/home/cost`);
    await expect(card(page)).toBeVisible();
    await good('speed-all', '[data-testid="numbers"]');
    await page.goto(`${api.url}/app/#/home/quality`);
    await expect(page.getByTestId('shapes')).toBeVisible();
    await good('quality-all', '[data-testid="shapes"]');
  });
}

test('the three parts are 100 together, also where each was rounded', () => {
  for (const [first, checks, again] of [[1, 1, 1], [335, 335, 330], [0, 5, 995], [2, 0, 0], [995, 4, 1], [5, 5, 990]]) {
    const is = partsOf({ first, checks, again })!;
    expect(is.first + is.checks + is.again, `${first} ${checks} ${again}`).toBe(100);
    expect(Math.min(is.first, is.checks, is.again)).toBeGreaterThanOrEqual(0);
  }
  expect(partsOf({ first: 0, checks: 0, again: 0 })).toBeNull();
  expect(partsOf(undefined)).toBeNull();
  const rules = { few: 5, tell: 20, stop: 35 };
  expect(toneOf({ first: 80, checks: 0, again: 20, tickets: 5 }, rules), 'at the number itself nothing happens yet').toBe('good');
  expect(toneOf({ first: 7999, checks: 0, again: 2001, tickets: 5 }, rules)).toBe('late');
  expect(toneOf({ first: 0, checks: 0, again: 0, tickets: 9 }, rules)).toBe('');
});
