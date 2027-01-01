// The page Board: the backlog in its order, by epic and by kind, the sprint, the pipeline and the estimates, new tickets and new epics (docs/adr/0067).
// The columns and the sheet of a ticket are in board.spec.ts.
import { test, expect, type Page } from '@playwright/test';
import { chooses, chosen, content, filter, opensFilter, ordersBy, place, tab, tooSmall, withoutLine, writes } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { small } from './courses';
import { WORK, speedOf } from './speed';
import { ticket } from './tickets';

let api: StandIn;
let pageErrors: string[];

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

const NOW = '2026-12-29T10:30:00Z'; // 14:30 in Muscat
const REPO = 'https://github.com/example/bakery';
const at = (hour: number, minute = 0, day = 29) => new Date(Date.UTC(2026, 11, day, hour - 4, minute)).toISOString(); // in Muscat
const none = { kept: 0, promise: 0, added_points: 0, back_points: 0, new: 0, keep: 0, repair: 0, learn: 0, proven: 0, net: 0 };
const SPRINT = { ...none, from: at(12), until: at(16), hours: 4, goal: 7, promised: [6, 7, 9, 2], promise: 21, kept: 5, added: [8], added_points: 3, new: 5, proven: 5, net: 5 };

/** A bakery that takes orders, in the middle of a sprint. */
function bakery() {
  api.sessions = [agent('lead', { team: 'bakery', repo_url: REPO, plan: { goal: 'Take orders for bread' } }), agent('ann', { team: 'bakery', repo_url: REPO }), agent('eyes', { team: 'bakery', repo_url: REPO })];
  api.board = {
    server: 'GitHub', sprint: SPRINT,
    epics: [
      { number: 1, name: 'Orders', text: 'A guest orders bread and collects it at a time that they choose.', url: `${REPO}/milestone/1` },
      { number: 2, name: 'Pay and tell', url: `${REPO}/milestone/2` }, { number: 3, name: 'More bakeries', url: `${REPO}/milestone/3` },
      { number: 4, name: 'The door', url: `${REPO}/milestone/4`, closed: true },
    ],
    cards: [
      ticket(7, 'Order bread and choose a time', 'built', { points: 8, asked: 'person', epic: 1, sprint: true, passed: ['checked', 'read', 'merged'] }),
      ticket(9, 'Choose a time to collect', 'work', { points: 5, agent: 'ann', epic: 1, sprint: true, now: { checked: 'runs' } }),
      ticket(8, 'The list of orders loads twice', 'work', { type: 'bug', points: 3, handed: true, epic: 1, sprint: true, passed: ['checks_failed'] }),
      ticket(6, 'A mail when the bread is ready', 'built', { points: 3, asked: 'eyes', epic: 2, sprint: true, passed: ['checked', 'read', 'merged'] }),
      ticket(11, 'Pay with a card', 'ready', { points: 8, epic: 2 }),
      ticket(10, 'Which mail service costs least', 'ready', { type: 'spike', points: 2 }),
      ticket(14, 'Pay for several orders at once', 'ready', { points: 5, epic: 2, when: 'later' }),
      ticket(12, 'Guests see which bread is sold out', 'wishes', { named: false, guessed: true, points: 5, epic: 1 }),
      ticket(13, 'What a guest reads when nothing is left', 'wishes', { type: 'document', named: false, guessed: true, points: 5 }),
      ticket(3, 'The door says when it is open', 'proven', { points: 3, epic: 4, updated: at(9, 0, 28) }),
      ticket(2, 'The page of the bakery', 'proven', { points: 5, epic: 1, sprint: true, updated: at(13) }),
      ticket(20, 'A bell at the door', 'parked', { points: 2 }),
    ],
  };
  api.raci.bakery = { team: 'bakery', lead: 'lead', goal: 'Take orders for bread', who: [{ name: 'person' }, { name: 'lead', program: 'claude-code', leads: true }], rows: [] };
  api.progress.bakery = { repo: REPO, server: 'GitHub', tickets: [], agents: [], checks: { rounds: [{ id: 'r1', repo: REPO, state: 'runs', branch: 'feat/times', commit: 'abcdef0123', agent: 'ann', tickets: [9], step: 'tests', asked: at(14, 25) }] } };
  const course = small(Date.parse(at(8)), [[0, 'ticket.created', 2, 'ready', 5], [0, 'ticket.created', 7, 'ready', 8], [0, 'ticket.created', 3, 'ready', 3]]);
  course.sprints = {
    hours: 4, zone: 'Asia/Muscat', all: [
      { ...none, from: at(4), until: at(8), over: true, hours: 4, new: 6, keep: 2, proven: 8, net: 8 },
      { ...none, from: at(8), until: at(12), over: true, hours: 4, promise: 13, kept: 8, promised: [3], new: 8, repair: 3, proven: 11, net: 11 },
      SPRINT,
    ],
  };
  api.course.bakery = course;
}

async function open(page: Page, where = '#/board', { theme = 'light' } = {}) {
  await page.clock.setFixedTime(NOW);
  await page.addInitScript((t) => { if (location.protocol === 'about:') return; localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${where}`);
}
const backlog = (page: Page) => page.getByTestId('backlog');
const rows = (page: Page) => backlog(page).getByTestId('ticket-row');
const row = (page: Page, number: number) => backlog(page).locator(`[data-ticket="${number}"]`);
const numbers = (page: Page) => rows(page).evaluateAll((all) => all.map((e) => Number((e as HTMLElement).dataset.ticket)));
const epic = (page: Page, name: string) => backlog(page).getByRole('region', { name });
const sheet = (page: Page) => page.getByRole('dialog');
const heads = (page: Page) => backlog(page).locator('h2.head').evaluateAll((all) => all.map((e) => e.textContent!.replace(/\s+/g, ' ').trim()));

test('the backlog has every open ticket in the order in which it comes, and says how far the project is', async ({ page }) => {
  bakery();
  await open(page);
  await expect(rows(page).first()).toBeVisible();
  expect(await heads(page)).toEqual(['This sprint, until 16:00 4 tickets, 19 points', 'Next sprint, from 16:00 2 tickets, 10 points', 'After that 1 ticket, 5 points', 'Without points 2 tickets']);
  expect(await numbers(page)).toEqual([7, 9, 8, 6, 11, 10, 14, 12, 13]);
  // How far: with what is only guessed, and what is set aside is in no sum.
  await expect(page.getByTestId('whole').locator('p')).toHaveText('8 of 52 points done');
  await expect(page.getByTestId('whole').getByRole('listitem')).toHaveText(['Done 8', 'This sprint 19', 'Ready, with points 15', 'Not estimated, a guess 10']);
  // A row says its kind in a word, its epic, its points, and who has it.
  await expect(row(page, 8)).toHaveAccessibleName(/^Bug The list of orders loads twice #8 Orders 3 points Handed in$/);
  await expect(row(page, 7)).toContainText('Waits for you');
  await expect(row(page, 6)).toContainText('eyes looks whether it works');
  await expect(row(page, 12)).toHaveAccessibleName(/No size yet$/);
  // The numbers at the tabs are those of the page.
  await expect(tab(page, 'Backlog')).toHaveText(/Backlog\s*9/);
  await expect(tab(page, 'Estimate')).toHaveText(/Estimate\s*2/);
});

test('without sprints it says what is in work and what is next', async ({ page }) => {
  bakery();
  delete api.board.sprint;
  await open(page);
  await expect(rows(page).first()).toBeVisible();
  expect(await heads(page)).toEqual(['In work 4 tickets, 19 points', 'Next 2 tickets, 10 points', 'After that 1 ticket, 5 points', 'Without points 2 tickets']);
  await expect(page.getByTestId('whole').getByRole('listitem').nth(1)).toHaveText('In work 19');
});

test('the filter has a word, what it shows, the kind and the order, and what is chosen stands in the address', async ({ page }) => {
  bakery();
  await open(page);
  await expect((await opensFilter(page, 'Word in it')).getByRole('searchbox', { name: 'Search 11 tickets' })).toBeFocused();
  await page.keyboard.press('Escape');
  await writes(page, 'time order');
  await expect.poll(() => numbers(page)).toEqual([7, 9]); // each word: in the title, in the number, or in the name of the epic
  await expect(page).toHaveURL(/q=time/);
  await expect(backlog(page).getByRole('status')).toHaveText('2 found');
  expect(await heads(page)).toEqual(['This sprint, until 16:00 2 found']);
  await writes(page, '#11');
  await expect.poll(() => numbers(page)).toEqual([11]);

  // Among what is open is none, but among all of them: it says so, and leads there.
  await writes(page, 'door');
  await expect(content(page).getByText('2 tickets fit among all of them, also those that are done.')).toBeVisible();
  await content(page).getByRole('button', { name: 'Look among all' }).click();
  await expect.poll(() => numbers(page)).toEqual([3, 20]);
  await expect(chosen(page, 'show')).toContainText('Everything');
  await writes(page, 'nobody wrote this');
  await expect(content(page).getByText('No ticket fits')).toBeVisible();
  await writes(page, '');
  await chooses(page, 'Show', 'Waits for you');
  await expect.poll(() => numbers(page)).toEqual([7]);
  await chooses(page, 'Show', 'Waits for others');
  await expect.poll(() => numbers(page)).toEqual([6]);
  await chooses(page, 'Show', 'Without points');
  await expect.poll(() => numbers(page)).toEqual([12, 13]);
  await chooses(page, 'Show', 'Done');
  await expect.poll(() => numbers(page)).toEqual([2, 3]); // the newest first
  await chooses(page, 'Show', 'Open');
  await expect((await opensFilter(page, 'Kind')).getByRole('listitem')).toHaveText(['Every kind', /^Story\s*6$/, /^Bug\s*1$/, /^Text\s*1$/, /^Research\s*1$/]); // so many are open
  await page.keyboard.press('Escape');
  await chooses(page, 'Kind', 'Bug');
  await expect.poll(() => numbers(page)).toEqual([8]);

  // The address is all that is needed to see the same.
  const address = page.url();
  await page.goto('about:blank');
  await page.goto(address);
  await expect.poll(() => numbers(page)).toEqual([8]);
  // Another tab begins without it, and here it is there again.
  await tab(page, 'Estimate').click();
  await expect(chosen(page, 'kind')).toHaveCount(0);
  await tab(page, 'Backlog').click();
  await expect.poll(() => numbers(page)).toEqual([8]);
  await filter(page).getByRole('button', { name: 'Take Bug out of the filter' }).click();
  await expect.poll(() => numbers(page)).toHaveLength(9);

  await ordersBy(page, 'By kind');
  expect(await heads(page)).toEqual(['Story6 open of 8', 'Bug1 open of 1', 'Text1 open of 1', 'Research1 open of 1'].map((s) => expect.stringMatching(new RegExp(s.replace(/^(\D+)(\d)/, '^$1.*$2')))));
  await expect(row(page, 11)).toContainText('Next sprint'); // the head does not say it here
});

test('by epic: one is open at a time, with how far it is, its text and its tickets', async ({ page }) => {
  bakery();
  await open(page, '#/board');
  await ordersBy(page, 'By epic');
  const names = backlog(page).locator('section.epic');
  await expect(names).toHaveCount(4);
  expect(await names.evaluateAll((all) => all.map((e) => e.getAttribute('aria-label')))).toEqual(['Orders', 'Pay and tell', 'More bakeries', 'Without an epic']); // the closed one is not among what is open
  const orders = epic(page, 'Orders').getByRole('button', { name: /^Epic Orders/ });
  await expect(orders).toHaveAttribute('aria-expanded', 'true');
  await expect(orders).toContainText('5 tickets');
  await expect(orders).toContainText('5 of 26 points');
  await expect(epic(page, 'Orders')).toContainText('A guest orders bread and collects it at a time that they choose.');
  await expect(epic(page, 'Orders').getByRole('link', { name: 'Open it at GitHub' })).toHaveAttribute('href', `${REPO}/milestone/1`);
  expect(await numbers(page)).toEqual([7, 9, 8, 12]);

  await epic(page, 'Pay and tell').getByRole('button', { name: /^Epic Pay/ }).click();
  await expect.poll(() => numbers(page)).toEqual([6, 11, 14]);
  await expect(orders).toHaveAttribute('aria-expanded', 'false');
  await expect(page).toHaveURL(/epic=2/);
  await epic(page, 'Pay and tell').getByRole('button', { name: /^Epic Pay/ }).click();
  await expect(rows(page)).toHaveCount(0);
  await epic(page, 'More bakeries').getByRole('button', { name: /^Epic More/ }).click();
  await expect(epic(page, 'More bakeries')).toContainText('Empty');
  await epic(page, 'Without an epic').getByRole('button').first().click();
  await expect.poll(() => numbers(page)).toEqual([10, 13]);

  await chooses(page, 'Show', 'Everything');
  await expect(names).toHaveCount(5);
  await expect(epic(page, 'The door')).toContainText('1 ticket, closed');
});

test('a project whose tickets are in no epic looks fine, and its first epic is made there', async ({ page }) => {
  bakery();
  api.board.epics = [];
  for (const c of api.board.cards) delete c.epic;
  await open(page, '?project=bakery&by=epic#/board');
  await expect(epic(page, 'Without an epic')).toContainText('11 tickets');
  await backlog(page).getByRole('button', { name: 'New epic' }).click();
  await sheet(page).getByRole('textbox', { name: 'Name' }).fill('Orders');
  await sheet(page).getByRole('textbox', { name: 'What it is about' }).fill('Bread by phone');
  await page.keyboard.press('Tab');
  await sheet(page).getByRole('button', { name: 'Make it' }).click();
  await expect(sheet(page)).toHaveCount(0);
  await expect(page.getByRole('status').filter({ hasText: 'The epic “Orders” is there. Put tickets into it.' })).toBeVisible();
  expect(api.of.epics.asked).toEqual([['epics', { repo: REPO, name: 'Orders', text: 'Bread by phone' }]]);
  await expect(epic(page, 'Orders')).toBeVisible();
});

test('a ticket goes into another epic by hand: it is there at once, and a refusal brings it back with the reason', async ({ page }) => {
  bakery();
  let go = () => {};
  await page.route('**/api/v1/kanban/epic', async (route) => { await new Promise<void>((r) => { go = r; }); await route.continue(); });
  await open(page, '?project=bakery&by=epic#/board');
  await expect(row(page, 9)).toBeVisible();
  await row(page, 9).dragTo(epic(page, 'More bakeries'));
  await expect(row(page, 9)).toHaveCount(0); // the daemon has not answered yet
  await expect.poll(() => { go(); return api.of.epics.asked.length; }).toBe(1);
  expect(api.of.epics.asked).toEqual([['epic', { repo: REPO, number: 9, epic: 3 }]]);
  await expect(page.getByRole('status').filter({ hasText: '“Choose a time to collect” is in the epic “More bakeries” now.' })).toBeVisible();
  await expect(epic(page, 'More bakeries')).toContainText('1 ticket');

  api.of.epics.refuses = 'The connected account at GitHub (Ada) may not change the issues of this repository.';
  await row(page, 8).dragTo(epic(page, 'Pay and tell'));
  await expect.poll(() => { go(); return api.of.epics.asked.length; }).toBe(2);
  await expect(page.getByRole('alert')).toContainText('“The list of orders loads twice” could not be moved');
  await expect(page.getByRole('alert')).toContainText(api.of.epics.refuses);
  await expect(row(page, 8)).toBeVisible();
});

test('the keyboard alone puts a ticket into an epic, opens it and comes back to it', async ({ page }) => {
  bakery();
  await open(page);
  await row(page, 10).focus();
  await page.keyboard.press('Shift+F10');
  const menu = page.getByRole('menu', { name: 'Move “Which mail service costs least”' });
  await expect(menu.getByRole('menuitem')).toHaveText(['Open it', 'Into “Orders”', 'Into “Pay and tell”', 'Into “More bakeries”']); // none that is closed
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Enter');
  await expect(row(page, 10)).toContainText('Pay and tell');
  await expect(row(page, 10)).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(sheet(page)).toContainText('Which mail service costs least');
  // The same in the sheet of the ticket: with a finger there is no menu.
  const chooses = sheet(page).getByRole('combobox', { name: 'Epic' });
  await expect(chooses).toHaveValue('2');
  await chooses.selectOption({ label: 'Without an epic' });
  await expect(sheet(page)).toContainText('Ticket 10 is in no epic now.');
  await expect(chooses).toHaveValue('0');
  expect(api.of.epics.asked.map(([, b]: any) => b.epic)).toEqual([2, 0]);
  await page.keyboard.press('Escape');
  await expect(sheet(page)).toHaveCount(0);
  await expect(row(page, 10)).toBeFocused();
});

test('an epic gets another name, is closed, and is opened again', async ({ page }) => {
  bakery();
  await open(page, '?project=bakery&by=epic&epic=2#/board');
  await epic(page, 'Pay and tell').getByRole('button', { name: 'Change it' }).click();
  await expect(sheet(page).getByRole('textbox', { name: 'Name' })).toHaveValue('Pay and tell');
  await sheet(page).getByRole('textbox', { name: 'Name' }).fill('Pay');
  api.of.epics.refuses = 'GitHub does not answer.';
  await sheet(page).getByRole('button', { name: 'Keep it' }).click();
  await expect(sheet(page).getByRole('alert')).toContainText(/The epic could not be kept\s*GitHub does not answer\./);
  api.of.epics.refuses = '';
  await sheet(page).getByRole('button', { name: 'Keep it' }).click();
  await expect(epic(page, 'Pay')).toBeVisible();
  await epic(page, 'Pay').getByRole('button', { name: 'Change it' }).click();
  await sheet(page).getByRole('button', { name: 'Close it', exact: true }).click();
  await expect(page.getByRole('status').filter({ hasText: 'The epic “Pay” is closed. Its tickets stay as they are.' })).toBeVisible();
  await expect(epic(page, 'Pay')).toContainText('closed'); // its tickets are open, so it stays in sight
  await epic(page, 'Pay').getByRole('button', { name: 'Change it' }).click();
  await sheet(page).getByRole('button', { name: 'Open it again' }).click();
  await expect(epic(page, 'Pay')).not.toContainText('closed');
  expect(api.of.epics.asked.slice(1).map(([, b]: any) => b)).toEqual([{ repo: REPO, number: 2, name: 'Pay', text: '' }, { repo: REPO, number: 2, closed: true }, { repo: REPO, number: 2, closed: false }]);
});

test('a person writes a ticket, with its kind and its epic, and it opens', async ({ page }) => {
  bakery();
  await open(page, '?project=bakery&by=epic&epic=2#/board');
  await content(page).getByRole('button', { name: 'New', exact: true }).click();
  const make = sheet(page).getByRole('button', { name: 'Make it' });
  await expect(make).toBeDisabled();
  await expect(sheet(page).getByRole('combobox', { name: 'Epic' })).toHaveValue('2'); // the one that is open
  await sheet(page).getByRole('textbox', { name: 'Title' }).fill('The bill comes by mail');
  await sheet(page).getByRole('combobox', { name: 'Kind' }).selectOption({ label: 'Bug' });
  api.of.epics.refuses = 'GitHub does not answer.';
  await page.keyboard.press('Tab');
  await make.click();
  await expect(sheet(page).getByRole('alert')).toContainText('The ticket could not be made');
  await expect(sheet(page).getByRole('textbox', { name: 'Title' })).toHaveValue('The bill comes by mail'); // nothing that was written is lost
  api.of.epics.refuses = '';
  api.of.epics.half = 'The label bug is not there.';
  await sheet(page).getByRole('textbox', { name: 'Title' }).press('Enter');
  await expect(sheet(page).getByRole('heading', { name: 'The bill comes by mail' })).toBeVisible();
  await expect(page.getByText('Ticket 21 is there, but not all of it: The label bug is not there.')).toBeVisible();
  expect(api.of.epics.asked.at(-1)).toEqual(['tickets', { repo: REPO, title: 'The bill comes by mail', text: '', kind: 'bug', epic: 2 }]);
});

test('the sprint: what it has kept of its promise, what the last ones brought, and its tickets in columns', async ({ page }) => {
  bakery();
  await open(page, '#/board/sprint');
  const now = page.getByTestId('sprint');
  await expect(now.getByText('This sprint, until 16:00')).toBeVisible();
  await expect(now.getByText('5 of 21 points proven')).toBeVisible();
  await expect(now.getByText('1 ticket came in between, 3 points.')).toBeVisible();
  const past = now.getByRole('list', { name: 'What the last ones brought' }).getByRole('listitem');
  await expect(past).toHaveCount(2);
  await expect(past.first()).toContainText('11 points');
  // Only what the sprint has, and the sums are the same as at the tab.
  await expect(now.getByTestId('ticket-card')).toHaveCount(5);
  await expect(tab(page, 'Sprint')).toHaveText(/Sprint\s*5/);
  await expect(now.locator('[data-column="ready"]')).toContainText('Empty');
  await chooses(page, 'Tickets', 'Every ticket');
  await expect(now.getByTestId('ticket-card')).toHaveCount(12);
  await now.getByRole('button', { name: 'Order bread and choose a time' }).first().click(); // the goal
  await expect(sheet(page)).toContainText('Order bread and choose a time');
  await page.keyboard.press('Escape');
  await past.first().getByRole('button').click();
  await expect(sheet(page)).toContainText('The sprint from 08:00 to 12:00');
  await page.keyboard.press('Escape');
  expect((await now.getByRole('link', { name: 'How long' }).boundingBox())!.height, 'as high as what points at it').toBe((page.viewportSize()!.width < 720) ? 44 : 34);
  await now.getByRole('link', { name: 'How long' }).click();
  await expect(page.getByRole('combobox', { name: 'A sprint lasts' })).toBeFocused();
});

test('where no sprint runs the columns have every ticket, and it says why there is none', async ({ page }) => {
  bakery();
  delete api.board.sprint;
  api.course.bakery.sprints = { off: true, hours: 4, zone: 'Asia/Muscat', all: [] };
  await open(page, '#/board/sprint');
  const now = page.getByTestId('sprint');
  await expect(now.getByText('Sprints are off for this project.')).toBeVisible();
  await expect(now.getByTestId('ticket-card')).toHaveCount(12);
  await expect(now.getByRole('radio')).toHaveCount(0);
  await expect(now.getByRole('link', { name: 'Switch on' })).toBeVisible();
});

test('the pipeline says of each ticket on its way what is behind it, what goes on now, and what waits for the person', async ({ page }) => {
  bakery();
  await open(page, '#/board/pipeline');
  const way = page.getByTestId('pipeline'), of = (n: number) => way.locator(`li[data-ticket="${n}"] li`).evaluateAll((all) => all.map((e) => e.textContent!.replace(/\s+/g, ' ').trim()));
  await expect(way.locator('li[data-ticket]')).toHaveCount(4);
  expect(await way.locator('li[data-ticket]').evaluateAll((all) => all.map((e) => Number((e as HTMLElement).dataset.ticket)))).toEqual([7, 9, 8, 6]);
  const none = { safe: 'no security yet', tried: 'no test place yet', out: 'no release yet' };
  expect(await of(7)).toEqual(['Built: done', 'Checks: done', none.safe, 'Second reader: done', 'Merged: done', none.tried, 'Proven: waits for you', none.out]);
  expect(await of(9)).toEqual(['Built: now', 'Checks: runs', none.safe, 'Second reader: not yet', 'Merged: not yet', none.tried, 'Proven: not yet', none.out]);
  expect(await of(8)).toEqual(['Built: done', 'Checks: failed', none.safe, 'Second reader: now', 'Merged: not yet', none.tried, 'Proven: not yet', none.out]);
  expect((await of(6)).at(-2)).toBe('Proven: now');
  await expect(way.locator('li[data-ticket="8"] [data-step="checked"] a'), 'who sees the sign can read what it means').toHaveAttribute('title', 'Checks: failed');
  await expect(way.getByTestId('checks')).toContainText('feat/times');
  // The checks say something else: the page follows.
  api.progress.bakery.checks.rounds[0] = { ...api.progress.bakery.checks.rounds[0], state: 'red', step: 'tests', first_error: 'expected 3, got 4' };
  Object.assign(api.board.cards.find((c: any) => c.number === 9), { now: {}, passed: ['checks_failed'] });
  api.courseNews();
  await expect.poll(async () => (await of(9)).slice(0, 2)).toEqual(['Built: now', 'Checks: failed']);
  await expect(way.getByTestId('checks')).toContainText('expected 3, got 4');
  await way.getByRole('link', { name: /Order bread and choose a time/ }).click();
  await expect(sheet(page)).toContainText('Order bread and choose a time');

  api.board.cards = [ticket(1, 'Nobody has begun it', 'ready')];
  await page.keyboard.press('Escape');
  api.courseNews();
  await expect(way).toContainText('Nothing is on its way');
});

test('the person says the points, and the next ticket comes', async ({ page }) => {
  bakery();
  api.sheets[12] = { text: 'A guest sees it **before** they come.' };
  await open(page, '#/board/estimate');
  const one = page.getByTestId('estimate');
  await expect(one.getByRole('region', { name: 'Waits for its points 2' })).toBeVisible();
  await expect(one.getByRole('heading', { name: 'Guests see which bread is sold out' })).toBeVisible();
  await expect(one).toContainText('A guest sees it before they come.');
  await one.getByRole('button', { name: '5 points' }).click();
  await expect(one.getByRole('heading', { name: 'What a guest reads when nothing is left' })).toBeFocused();
  expect(api.sized).toEqual([{ repo: REPO, number: 12, points: 5 }]);
  await expect(one.getByRole('region', { name: 'Waits for its points 1' })).toBeVisible();
  await expect(tab(page, 'Estimate')).toHaveText(/Estimate\s*1/);
  api.boardError = 'GitHub does not answer.';
  await one.getByRole('button', { name: '2 points' }).click();
  await expect(one.getByRole('alert')).toContainText('GitHub does not answer.');
  api.boardError = '';
  await one.getByRole('button', { name: '2 points' }).click();
  await expect(content(page).getByText('Every open ticket has its points')).toBeVisible();
});

const deal = (...cards: [string, string, string][]) => cards.map(([question, card, because]) => ({ question, card, because, model: 'Some Model', round: 1 }));
/** One that the agents could not say, and one that they have said, with the same size. */
function plays() {
  bakery();
  api.sheets[12] = { text: 'A guest sees it.', poker: { at: at(9), points: 0, cards: deal(['count', '3', 'One list.'], ['compare', '?', 'Nobody says how many breads there are.']), missing: ['Say how many breads there are.'] } };
  Object.assign(api.board.cards.find((c: any) => c.number === 11), { dealt: true });
  api.sheets[11] = { poker: { at: at(9), points: 8, cards: deal(['count', '5', 'A form and its answer.'], ['compare', '8', 'It is like the page of the bakery.']) } };
}
const faces = (page: Page) => page.getByTestId('poker').locator('.cards b').evaluateAll((all) => all.map((e) => e.textContent!.trim()));

for (const width of [1440, 390]) {
  for (const theme of ['light', 'dark']) {
    test(`the cards of the agents lie face down until the person has chosen one (${width}, ${theme})`, async ({ page }, info) => {
      await page.setViewportSize({ width, height: 844 });
      plays();
      await open(page, '?project=bakery#/board/estimate/11', { theme });
      const poker = page.getByTestId('poker'), button = (name: string) => poker.getByRole('button', { name, exact: true });
      await expect.poll(() => faces(page)).toEqual(['A card, face down', 'A card, face down', '']);
      for (const tells of ['A form and its answer.', 'The higher one counts', '8 points']) await expect(poker).not.toContainText(tells);
      await page.screenshot({ path: info.outputPath(`estimate-down-${width}-${theme}.png`), fullPage: true });
      await button('3 points').click();
      expect(await faces(page)).toEqual(['5', '8', '3']);
      expect(api.sized, 'nothing counts before the person says so').toEqual([]);
      await expect(poker).toContainText('A form and its answer.');
      await expect(button('Agree on 8')).toBeFocused();
      expect(await paleTexts(page, '[data-testid=estimate]')).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
      await page.screenshot({ path: info.outputPath(`estimate-up-${width}-${theme}.png`), fullPage: true });
      await button('Once more').click();
      await expect.poll(() => faces(page)).toEqual(['A card, face down', 'A card, face down', '']);
      await button('5 points').click();
      await button('Take my 5').click(); // one tap more than before
      await expect.poll(() => api.sized).toEqual([{ repo: REPO, number: 11, points: 5 }]);
      await expect(page.getByTestId('estimate').getByRole('region', { name: /^Sized by agents/ })).toHaveCount(0);
    });
  }
}

test('who does not play turns the cards over, and says it where no agent could, with the keyboard alone', async ({ page }) => {
  plays();
  await open(page, '?project=bakery#/board/estimate');
  const poker = page.getByTestId('poker');
  await expect.poll(() => faces(page)).toEqual(['A card, face down', 'A card, face down', '']);
  await expect(poker).not.toContainText('Say how many breads there are.');
  await poker.getByRole('button', { name: '8 points' }).focus();
  await page.keyboard.press('Tab');
  await page.keyboard.press('Enter');
  expect(await faces(page)).toEqual(['3', '?', '']);
  await expect(poker).toContainText('What is missing before it can be sized: Say how many breads there are.');
  await expect(poker.getByRole('button')).toHaveText(['1', '2', '3', '5', '8']);
  await expect(poker.getByRole('button', { name: '1 point', exact: true })).toBeFocused();
  await page.keyboard.press('Tab');
  await page.keyboard.press('Enter');
  await expect.poll(() => api.sized).toEqual([{ repo: REPO, number: 12, points: 2 }]);
});

test('a ticket to estimate has an address', async ({ page }) => {
  bakery();
  await open(page, '?project=bakery#/board/estimate/13');
  const one = page.getByTestId('estimate');
  await expect(one.getByRole('heading', { name: 'What a guest reads when nothing is left' })).toBeVisible();
  await one.getByRole('link', { name: /Guests see which bread is sold out/ }).click();
  await expect(page).toHaveURL(/#\/board\/estimate\/12$/);
  await expect(one.getByRole('heading', { name: 'Guests see which bread is sold out' })).toBeVisible();
});

test('it says what is missing: no ticket, one ticket, no answer, an old one, a slow one', async ({ page }) => {
  bakery();
  api.board = { server: 'GitHub', cards: [] };
  await open(page);
  await expect(content(page).getByText('No tickets yet')).toBeVisible();
  await expect(content(page).getByRole('button', { name: 'New ticket' })).toBeVisible();

  api.board = { server: 'GitHub', cards: [ticket(1, 'The first one', 'wishes', { guessed: true })] };
  api.courseNews();
  await expect.poll(() => numbers(page)).toEqual([1]);
  await expect(page.getByTestId('whole').locator('p')).toHaveText('0 of 1 ticket done'); // nobody has said any points
  expect(await heads(page)).toEqual(['Without points 1 ticket']);

  api.board = { server: 'GitHub', cards: [ticket(1, 'The first one', 'proven')] };
  api.courseNews();
  await expect(content(page).getByText('Nothing is open')).toBeVisible();

  bakery();
  Object.assign(api.board, { error: 'It took more than 15 seconds.', as_of: at(14, 5) });
  api.courseNews();
  await expect(content(page).getByText('GitHub does not answer now. The tickets are as they were on')).toBeVisible();
  await expect(row(page, 9)).toBeVisible();

  // It has never answered.
  api.boardError = 'No account is connected at GitHub.';
  await page.goto('about:blank');
  await open(page);
  await expect(content(page).getByRole('alert')).toContainText(/The board could not be shown\s*No account is connected at GitHub\./);
  api.boardError = '';
  await content(page).getByRole('button', { name: 'Try again' }).click();
  await expect(row(page, 9)).toBeVisible();

  // It takes its time: the page says that something comes, and is not empty before that.
  await page.route('**/api/v1/kanban?*', async (route) => { await new Promise((r) => setTimeout(r, 5000)); await route.continue(); });
  await page.goto('about:blank');
  await open(page);
  await page.waitForTimeout(1200);
  await expect(content(page).getByText('No tickets yet')).toHaveCount(0);
  await expect(content(page).getByRole('status').first()).toBeAttached();
  await expect(row(page, 9)).toBeVisible({ timeout: 8000 });
});

test('no line: the board that was there stays', async ({ page, context }) => {
  bakery();
  await open(page);
  await expect(row(page, 9)).toBeVisible();
  await withoutLine(page);
  await ordersBy(page, 'By epic');
  await expect(epic(page, 'Pay and tell')).toBeVisible();
  await tab(page, 'Estimate').click();
  await expect(content(page).getByRole('heading', { name: 'Waits for its points 2' })).toBeVisible();
  await context.setOffline(false);
});

test('what a ticket or an epic is called runs nothing in the page', async ({ page }) => {
  bakery();
  const evil = '<img src=x onerror="window.hurt=1"><b>Bread</b>';
  Object.assign(api.board.cards[0], { title: evil });
  Object.assign(api.board.epics[0], { name: evil, text: evil, url: 'javascript:window.hurt=1' });
  await open(page, '?project=bakery&by=epic#/board');
  await expect(row(page, 7)).toContainText(evil);
  await expect(epic(page, evil)).toContainText(evil);
  await expect(epic(page, evil).getByRole('link', { name: 'Open it at GitHub' })).toHaveCount(0);
  await tab(page, 'Pipeline').click();
  await expect(page.getByTestId('pipeline')).toContainText(evil);
  expect(await page.evaluate(() => (window as any).hurt)).toBeUndefined();
});

test('who only looks at a project reads all of it, and is offered nothing that it would refuse', async ({ page }) => {
  bakery();
  api.rights = { bakery: { may: 'looks', can: ['project.see', 'history.read', 'project.comment'], people: [{ name: 'Ada', may: 'owns' }, { name: 'Ben', may: 'looks', you: true }] } };
  await open(page, '?project=bakery&by=epic&epic=1#/board');
  const content = page.locator('#content'), none = async (...names: string[]) => { for (const name of names) await expect(content.getByRole('button', { name, exact: true }), name).toHaveCount(0); };
  await expect(row(page, 9)).toBeVisible();
  await none('New', 'New epic', 'Change it');
  await expect(page.locator('#content [draggable=true]')).toHaveCount(0);
  await row(page, 9).click({ button: 'right' });
  await expect(page.getByRole('menu')).toHaveCount(0);
  await row(page, 9).click();
  const it = page.getByTestId('ticket');
  await expect(it.getByTestId('ticket-epic')).toContainText('Epic: Orders');
  await expect(it.getByRole('combobox')).toHaveCount(0);
  await expect(it.getByRole('button', { name: /^(Move it|It works|Say it yourself)/ })).toHaveCount(0);
  await page.keyboard.press('Escape');

  await page.goto(`${api.url}/app/?project=bakery#/board/sprint`);
  await expect(page.getByTestId('ticket-card').first()).toBeVisible();
  await expect(page.locator('#content [draggable=true]')).toHaveCount(0);
  await none('How long');
  await page.goto(`${api.url}/app/?project=bakery#/board/estimate`);
  await expect(page.getByTestId('estimate')).toContainText('You look at this project. How big a ticket is say those who work in it.');
  await expect(page.getByTestId('poker').getByRole('button')).toHaveCount(0);
});

test('500 tickets: how fast each tab stands', async ({ browser }, info) => {
  test.setTimeout(90_000);
  bakery();
  const kinds = ['', '', 'bug', 'test', 'document', 'spike'];
  api.board.epics = Array.from({ length: 13 }, (_, i) => ({ number: i + 1, name: `Part ${i + 1} of the bakery` }));
  api.board.cards = Array.from({ length: 500 }, (_, i) => ticket(i + 1, `Piece ${i + 1} of what the bakery wants to have`, ['wishes', 'ready', 'ready', 'work', 'built', 'proven', 'proven', 'proven', 'proven', 'proven'][i % 10], { points: [1, 2, 3, 5, 8][i % 5], type: kinds[i % 6], ...(i % 10 ? {} : { guessed: true }), ...(i % 7 ? { epic: 1 + (i % 13) } : {}) }));
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, timezoneId: 'Asia/Muscat', locale: 'en-GB' });
  const speed = await speedOf(page);
  await open(page, '#/library');
  await expect(place(page, 'Board')).toBeVisible();
  const took: Record<string, { ms: number; pieces: number; clock: number }> = {}, weighs = async (name: string, does: () => Promise<{ stands: boolean; clock: number }>) => {
    const { is, pieces, one } = await speed.weighs(does);
    expect(is.stands, `${name} stands`).toBe(true);
    took[name] = { ms: is.clock, pieces, clock: +(is.clock / one).toFixed(1) };
  };
  await weighs('backlog', () => speed.tap('Board', '[data-testid=ticket-row]', 12));
  await opensFilter(page);
  await weighs('epics', () => page.evaluate(async () => {
    const w = window as any, by = [...document.querySelectorAll<HTMLElement>('[data-testid=filter-list] button')].find((e) => e.textContent!.trim() === 'By epic')!, from = performance.now(), there = () => document.querySelectorAll('section.epic').length === 14;
    by.click();
    do await w.picture(); while (!there() && performance.now() - from < 10_000);
    return { stands: there(), clock: Math.round(performance.now() - from) };
  }));
  await weighs('pipeline', () => speed.tap('Pipeline', '[data-testid=pipeline] li[data-ticket]', 100));
  await weighs('estimate', () => speed.tap('Estimate', '[data-testid=estimate] li a', 14));
  await weighs('back', () => speed.tap('Backlog', '[data-testid=ticket-row]', 12));
  console.log(`MEASURED ${JSON.stringify({ board: took })}`);
  await info.attach('measured', { body: JSON.stringify(took) });
  for (const [name, { clock }] of Object.entries(took)) expect(clock, `${name}, by the clock`).toBeLessThan(9 * WORK); // a piece takes about 33 milliseconds, so this is 300

  // Of each part a few stand there, and the rest when somebody asks for them; the keyboard goes on where it was.
  await ordersBy(page, 'In their order'); // the one chosen before is there again
  await expect(rows(page)).toHaveCount(12 * 3); // in work, next, without points
  await backlog(page).getByRole('button', { name: '50 more of 100' }).first().click();
  await expect(rows(page)).toHaveCount(12 * 3 + 50);
  await expect(rows(page).nth(12)).toBeFocused();
  await page.close();
});

const LONG = 'The very long wish of a guest who wrote down everything that came to their mind while they waited for the bread, with Donaudampfschifffahrtsgesellschaftskapitänsmützenabzeichenverordnung in it';
for (const [width, height] of [[390, 844], [720, 1000], [1440, 900]]) {
  for (const theme of ['light', 'dark']) {
    test(`every tab fits and can be read, ${width} wide, ${theme}`, async ({ page }, info) => {
      await page.setViewportSize({ width, height });
      bakery();
      api.board.cards.push(ticket(15, LONG, 'work', { points: 1, epic: 1, agent: 'ann' }), ticket(16, `${LONG} 2`, 'wishes', { points: 1, guessed: true }));
      api.board.epics[2].name = LONG;
      api.sheets[12] = { text: 'A guest sees it **before** they come.\n\n- On the first page\n- Without signing in' };
      const shoot = async (name: string, root = '#content') => {
        await page.mouse.move(width - 1, 1);
        if (name !== 'new') await page.evaluate(() => document.querySelectorAll('.page').forEach((e) => { e.scrollTop = 0; }));
        await page.waitForTimeout(250);
        await page.screenshot({ path: info.outputPath(`${name}-${width}-${theme}.png`) });
        expect.soft(await paleTexts(page, root), name).toEqual([]);
        expect.soft(await page.evaluate(() => document.documentElement.scrollWidth), name).toBeLessThanOrEqual(width);
        expect.soft(await tooSmall(page.locator(root), 'a, button, summary, select, input:not([type=radio])'), `${name}: too small for a finger`).toEqual([]);
        const cut = await page.evaluate((r) => [...document.querySelectorAll(`${r} :is(a, button, h2, p, li, span)`)].filter((e) => { const s = getComputedStyle(e), b = e.getBoundingClientRect(); return b.width > 2 && b.right > innerWidth + 1 && s.position !== 'absolute' && !e.closest('.board, nav, [data-testid=checks]'); }).map((e) => `${e.tagName} ${e.textContent!.trim().slice(0, 30)}`), root);
        expect.soft(cut, `${name}: outside of the page`).toEqual([]);
      };
      await open(page, '?project=bakery#/board', { theme });
      await expect(row(page, 7)).toBeVisible();
      await shoot('backlog');
      await page.goto(`${api.url}/app/?project=bakery&by=epic#/board`);
      await expect(epic(page, 'Orders')).toBeVisible();
      await shoot('epics');
      await page.goto(`${api.url}/app/?project=bakery#/board/sprint`);
      await expect(page.getByTestId('ticket-card').first()).toBeVisible();
      await shoot('sprint');
      await page.goto(`${api.url}/app/?project=bakery#/board/pipeline`);
      await expect(page.getByTestId('checks')).toBeVisible();
      await shoot('pipeline');
      await page.goto(`${api.url}/app/?project=bakery#/board/estimate`);
      await expect(page.getByTestId('poker')).toBeVisible();
      await shoot('estimate');
      await content(page).getByRole('button', { name: 'New', exact: true }).click();
      await page.waitForTimeout(350);
      await shoot('new', 'dialog');
    });
  }
}
