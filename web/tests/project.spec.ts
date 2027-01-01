// One project on one page: who does what, the board, the charts, the team room and the costs.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { costs, progress, ticks } from '../src/lib/progress.js';
import { bar, content, show, tab, unfolds } from './page';
import { courseOf } from './courses';
import { ticket as onBoard } from './tickets';
import { ticketsAt, unpack } from '../src/lib/course.js';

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

const NOW = '2027-01-16T14:00:00Z';
const MARCH = '2026-03-10T12:30:00Z';
const day = (n: number, h = 8) => new Date(Date.UTC(2026, 2, n, h)).toISOString();
const ticket = (number: number, points: number, created: string, closed_at = '', extra: object = {}) => ({ number, title: `Piece ${number}`, url: `https://github.com/example/app/issues/${number}`, points, column: closed_at ? 'completed' : 'backlog', created, ...(closed_at ? { closed_at } : {}), ...extra });
const TICKETS = [
  ticket(9, 0, day(9)), ticket(8, 8, day(1), day(4), { dropped: true }), ticket(7, 5, day(2), '', { column: 'parked' }),
  ticket(6, 8, day(5), '', { column: 'in-progress' }), ticket(5, 5, day(5), day(9)), ticket(4, 3, day(1), day(7)), ticket(3, 5, day(1), day(6)), ticket(2, 8, day(1), day(4)), ticket(1, 3, day(1), day(3)),
];

function team() {
  const repo_url = 'https://github.com/example/app';
  api.sessions = [agent('lead', { team: 'shop', repo_url, plan: { goal: 'A shop' } }), agent('builder', { team: 'shop', repo_url }), agent('reader', { team: 'shop' })];
  api.raci.shop = {
    team: 'shop', lead: 'lead', goal: 'Build the shop, with a basket and payment.',
    who: [{ name: 'person' }, { name: 'lead', program: 'claude-code', model: 'claude-opus-5-6', model_name: 'Opus 5.6', leads: true }, { name: 'builder', program: 'opencode', model: 'deepseek/deepseek-flash', model_name: 'DeepSeek Flash' }, { name: 'reader', program: 'claude-code', model: 'claude-haiku-5-5' }],
    rows: [
      { role: 'product-owner', name: 'Product Owner', what: 'What is built', parts: { person: 'A', lead: 'R', reader: 'I' } },
      { role: 'tech-lead', name: 'Tech Lead', parts: { lead: 'AR', person: 'I' } },
      { role: 'backend-developer', name: 'Backend Developer', parts: { lead: 'A', builder: 'R', reader: 'I' } },
      { role: 'code-reviewer', name: 'Code Reviewer', parts: { lead: 'A', reader: 'R', builder: 'I' } },
      { role: 'frontend-developer', name: 'Frontend Developer', parts: { lead: 'AR', builder: 'C', reader: 'I' } },
    ],
  };
  api.course.shop = courseOf('shop', +new Date(NOW));
  api.progress.shop = { repo: repo_url, server: 'GitHub', tickets: TICKETS, agents: [{ name: 'lead', program: 'claude-code', runs: true, worth_usd: 9.6 }, { name: 'builder', program: 'opencode', runs: true, usd_used: 2.4, tokens: 480_000 }] };
}

async function open(page: Page, theme = 'light', on = '') {
  await page.clock.setFixedTime(NOW);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(api.url + '/app/#agents');
  await expect(bar(page)).toBeVisible();
  await show(page, 'State');
  if (on) await tab(page, on).click();
}
const project = (page: Page) => page.getByTestId('project-page');

test('a project whose lead has ended is still there', async ({ page }) => {
  team();
  api.sessions = [agent('lead', { team: 'shop', plan: { goal: 'A shop' }, exited: true })];
  await open(page);
  await expect(project(page)).toContainText('Build the shop, with a basket and payment.');
});

test('a phone counts from the tickets where Agenity gives no course', () => {
  const p = progress(TICKETS, +new Date(MARCH));
  expect(p).toMatchObject({ unit: 'points', all: 32, done: 24, open: 8, tickets: 7, ready: 5, without: 1, parked: 1, each: 'day' });
  expect(p.left.map((s) => s.left)).toEqual([19, 16, 8, 21, 16, 13, 8]);
  expect(p.speed.reduce((n, s) => n + s.done, 0)).toBe(24);
  expect(p.speed).toHaveLength(10);
  expect(p.pace).toBe((5 + 3 + 0 + 5) / 4);
  // Nobody has estimated a ticket: each one counts as one.
  expect(progress([ticket(1, 0, day(1), day(2)), ticket(2, 0, day(1))], +new Date(MARCH))).toMatchObject({ unit: 'tickets', all: 2, done: 1, without: 0 });
  // Work of one morning is cut into hours, work of a year into months.
  expect(progress([ticket(1, 3, day(10, 8), day(10, 11))], +new Date(MARCH)).each).toBe('hour');
  expect(progress([ticket(1, 3, '2025-03-10T08:00:00Z', day(10, 11))], +new Date(MARCH)).each).toBe('month');
  expect(progress([], +new Date(MARCH))).toMatchObject({ all: 0, left: [], speed: [], pace: 0 });
  expect([ticks(0), ticks(3), ticks(21), ticks(1000)]).toEqual([[0, 1], [0, 1, 2, 3], [0, 10, 20, 30], [0, 500, 1000]]);
  expect(costs([{ usd_used: 2, worth_usd: 10, tokens: 60 }, { usd_used: 1 }], 13)).toEqual({ paid: 3, worth: 10, tokens: 60, all: 13, each: 1, tokensEach: 60 / 13 });
});

for (const [width, theme] of [[390, 'light'], [390, 'dark'], [1360, 'light'], [1360, 'dark']] as const) test(`who does what is said in words, ${width} wide, ${theme}`, async ({ page }, info) => {
  team();
  await page.setViewportSize({ width, height: 860 });
  await open(page, theme);
  const who = page.getByTestId('who');
  await expect(who.getByRole('heading', { level: 3 })).toHaveText('Who does what');
  await expect(who.getByRole('row', { name: /^Frontend Developer/ }).getByRole('cell')).toHaveText([/^\s*$/, /^answers for it\s+does it\s*$/, /^is asked\s*$/, /^is told\s*$/]);
  await expect(who).not.toContainText(/RACI|letters/);
  expect(await who.locator('td *').evaluateAll((all) => all.map((e) => e.textContent!.trim()).filter((text) => /^[RACI]+$/.test(text)))).toEqual([]);
  await who.scrollIntoViewIfNeeded();
  await who.screenshot({ path: info.outputPath(`who-${width}-${theme}.png`) });
  expect(await paleTexts(page, '[data-testid="who"]')).toEqual([]);
});

for (const theme of ['light', 'dark']) {
  test(`a project shows who does what, and its charts (${theme})`, async ({ page }, info) => {
    team();
    await open(page, theme);
    await expect(project(page)).toContainText('Build the shop, with a basket and payment.');
    const course = unpack(api.course.shop), end = course.many - 1, now = (line: string) => course.lines[line][end];
    await expect(page.getByTestId('hero').getByRole('heading')).toHaveText(`${now('proven')} of ${now('scope')} points proven`);
    const works = ticketsAt(course, end).filter((t: any) => t.place === 'work');
    expect(works.length).toBeGreaterThan(0);
    for (const t of works) await expect(project(page).getByRole('listitem').filter({ hasText: t.title })).toContainText(`${t.points} point`);
    const raci = page.getByTestId('raci');
    await expect(raci.getByRole('columnheader')).toHaveText([/Role/, /You/, /Tech Lead.*leads.*Opus 5\.6/s, /builder.*DeepSeek Flash/s, /reader/]);
    await expect(raci.getByRole('row', { name: /^Tech Lead/ })).toContainText(/answers for it\s+does it/);
    await expect(raci.getByRole('row', { name: /^Backend Developer/ }).getByRole('cell')).toHaveText(['', 'answers for it', 'does it', 'is told']);
    await expect(project(page), 'no word that needs a legend').not.toContainText(/RACI|What the letters mean/);
    expect(await paleTexts(page, '.project')).toEqual([]);
    await page.screenshot({ path: info.outputPath(`project-overview-${theme}.png`) });

    await expect(project(page)).toContainText(`${now('proven')} points proven in 7 days.`);
    const daily = page.getByRole('group', { name: /What was proven on each day/ });
    await daily.focus();
    await page.keyboard.press('ArrowLeft');
    await expect(daily.getByRole('status')).toContainText('points');
    await expect(daily.getByRole('status')).toContainText('proven on Sat 16');
    expect(await paleTexts(page, '.project')).toEqual([]);
    await page.screenshot({ path: info.outputPath(`project-charts-${theme}.png`) });
    await page.getByText('The numbers as a table').click();
    await expect(page.getByRole('row', { name: /^Fri 15/ }).getByRole('cell')).toHaveText(['35', '20', '5', '15', '6']);
    await tab(page, 'Speed and cost').click();
    await expect(project(page)).toContainText(`$${(12 / now('proven')).toFixed(2)}`);
    expect(await paleTexts(page, '.project')).toEqual([]);
    await page.screenshot({ path: info.outputPath(`project-cost-${theme}.png`) });
  });
}

for (const theme of ['light', 'dark']) {
  test(`a project shows the checks after each push (${theme})`, async ({ page }, info) => {
    team();
    const round = (id: string, branch: string, state: string, extra: object = {}) => ({ id, repo: api.progress.shop.repo, branch, commit: id.repeat(40).slice(0, 40), agent: 'builder', tickets: [6], state, asked: NOW, ...extra });
    api.progress.shop.checks = { rounds: [
      round('6', 'feat/pay', 'waits'), round('5', 'feat/basket', 'runs', { step: 'check' }),
      round('4', 'feat/search', 'red', { step: 'check', first_error: 'search.test.ts:14: <b>expected</b> 3, got 2' }), round('3', 'feat/search', 'green'),
      round('2', 'main', 'green', { no_walk: true }), round('1', 'feat/old', 'ended', { words: 'A newer push took its place.' }),
    ], open: ['the ports of Agenity', 'ending other programs of yours'] };
    api.roundLogs['4'] = 'the whole story\n<img src=x onerror=alert(1)>';
    await open(page, theme, 'Quality');
    const rows = page.getByTestId('checks').getByRole('listitem');
    await expect(rows).toHaveText([/waits feat\/pay 66666666, builder, #6/, /runs feat\/basket.*check/s, /red feat\/search.*check: search\.test\.ts:14: <b>expected<\/b> 3, got 2/s, /green main.*there is no walk yet/s]);
    await expect(project(page)).toContainText('here it is not kept from: the ports of Agenity, ending other programs of yours.');
    await rows.nth(2).getByText('The log').click();
    await expect(rows.nth(2).locator('pre')).toHaveText('the whole story\n<img src=x onerror=alert(1)>');
    expect(await page.getByTestId('checks').locator('img, code b').count()).toBe(0);
    expect(await paleTexts(page, '.project')).toEqual([]);
    await page.getByTestId('checks').scrollIntoViewIfNeeded();
    await page.screenshot({ path: info.outputPath(`project-checks-${theme}.png`) });
  });
}

// One waits and says for how long, one was ended by a limit, one wanted a host: one tap allows it and checks again.
for (const theme of ['light', 'dark']) {
  test(`a check in a box says where it runs, why it waits and what ended it (${theme})`, async ({ page }, info) => {
    team();
    const round = (id: string, branch: string, state: string, extra: object = {}) => ({ id, repo: api.progress.shop.repo, branch, commit: id.repeat(40).slice(0, 40), agent: 'builder', tickets: [6], state, asked: NOW, ...extra });
    const checks = { rounds: [
      round('6', 'feat/late', 'broke', { step: 'merge', words: 'The commit could not be fetched from the Git server.', help: 'Look whether the Git server of this project answers.', next: new Date(new Date(NOW).getTime() + 5 * 60e3).toISOString() }),
      round('5', 'feat/pay', 'waits', { waiting: { before: 1, why: '2 checks run, and no more run at once.', soon: 130 } }),
      round('4', 'feat/basket', 'runs', { step: 'check' }),
      round('3', 'feat/search', 'red', { step: 'setup', words: 'Setup wanted something from registry.example.org, and a box does not reach that.', refused: ['registry.example.org'], onto: 'abcdef0123456789abcdef0123456789abcdef01', where: 'It ran in a box of its own on this computer, because podman is here.' }),
      round('2', 'feat/big', 'red', { step: 'check', limit: 'memory', words: 'Check needed more than the 4 GB of memory that a box may use.', help: 'If the project really needs more, the person can raise it under Places.', where: 'It ran beside Agenity, because there was no image for a box.' }),
    ], where: { ...api.rounds.where, ran: 'It ran in a box of its own on this computer, because podman is here.' }, settings: { memory_mib: 4096, hosts: ['npm.example.org'] } };
    api.progress.shop.checks = checks;
    await open(page, theme, 'Quality');
    const rows = page.getByTestId('checks').getByRole('listitem');
    await expect(project(page)).toContainText('Each check runs in a box of its own on this computer, because podman is here.');
    await expect(rows.nth(0)).toContainText('Look whether the Git server of this project answers. It is tried again by itself in about 5 minutes.');
    await expect(rows.nth(1)).toContainText('2 checks run, and no more run at once. 1 check goes first. It begins in about 2 minutes.');
    await expect(rows.nth(4)).toContainText('Check needed more than the 4 GB of memory that a box may use.');
    await expect(rows.nth(4)).toContainText('the person can raise it under Places.');
    await expect(rows.nth(4)).toContainText('It ran beside Agenity'); // elsewhere than now
    await expect(rows.nth(3)).toContainText('Joined with the main branch at abcdef01.');
    await expect(rows.nth(3)).not.toContainText('It ran');
    await expect(rows.nth(4).getByRole('button')).toHaveCount(0);
    expect(await paleTexts(page, '.project')).toEqual([]);
    await page.getByTestId('checks').scrollIntoViewIfNeeded();
    await page.screenshot({ path: info.outputPath(`project-boxes-${theme}.png`) });
    await page.setViewportSize({ width: 390, height: 844 });
    // The phone has another frame, so all of it is built anew.
    await expect(() => page.getByTestId('checks').scrollIntoViewIfNeeded({ timeout: 1000 })).toPass();
    expect(await page.getByTestId('checks').evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0);
    await page.screenshot({ path: info.outputPath(`project-boxes-phone-${theme}.png`) });
    await rows.nth(3).getByRole('button', { name: 'Let the checks of this project reach registry.example.org, and check again' }).click();
    await expect.poll(() => api.again).toEqual(['3']);
    expect(api.rounds.settings).toEqual({ memory_mib: 4096, hosts: ['npm.example.org'], hosts_of: { [api.progress.shop.repo]: ['registry.example.org'] } });
  });
}

// In a cluster a round has its turn, and its box can still wait for a computer. The page says that and no step.
test('a check whose box waits for a computer of the cluster', async ({ page }, info) => {
  team();
  const why = 'No computer of the cluster has room for it now. It waits.';
  api.progress.shop.checks = { rounds: [{ id: '4', repo: api.progress.shop.repo, branch: 'feat/basket', commit: '4'.repeat(40), agent: 'builder', tickets: [6], state: 'runs', step: 'tools', asked: new Date(Date.parse(NOW) - 4 * 60_000).toISOString(), waiting: { before: 0, why } }],
    where: { place: 'box', kind: 'cluster', words: 'Each check runs in a box of its own in the cluster, because Agenity itself runs there.' } };
  await open(page, 'light', 'Quality');
  const row = page.getByTestId('checks').getByRole('listitem');
  await expect(row).toHaveText(/^waits feat\/basket .*, #6 No computer of the cluster has room for it now\. It waits\. It has waited 4 minutes\.\s*$/);
  await expect(row).not.toContainText('tools');
  await page.getByTestId('checks').scrollIntoViewIfNeeded();
  await page.screenshot({ path: info.outputPath('project-cluster.png') });
});

// Who changes the checks does not allow it (docs/adr/0049): the person can, at the check itself.
for (const theme of ['light', 'dark']) {
  test(`a push that changes the checks waits for a yes (${theme})`, async ({ page }, info) => {
    team();
    const push = { repo: api.progress.shop.repo, commit: '5'.repeat(40), agent: 'builder', tickets: [6], state: 'red', asked: NOW };
    const gone = { kind: 'gone', file: 'pay_test.go', what: 'TestPay', print: '1', says: 'the test "TestPay" of pay_test.go is gone' };
    const less = { kind: 'decides', file: 'mise.toml', what: 'check', print: '2', says: '"check" in mise.toml decides what is checked, and it is different' };
    api.progress.shop.checks = { where: { place: 'box', words: '' }, rounds: [
      { ...push, id: '7', branch: 'feat/pay', step: 'tests', first_error: `${gone.says}, and 1 more`, changes: [gone, less], ask: { by: 'builder', why: 'Nobody pays with that any more.' } },
      { ...push, id: '8', branch: 'feat/red', step: 'check', first_error: 'pay.go:3: no', changes: [less] }] };
    await page.setViewportSize({ width: 390, height: 900 });
    await open(page, theme, 'Quality');
    const rows = page.getByTestId('checks').locator(':scope > li');
    await expect(rows.nth(0)).toContainText('waits until somebody who has not written it lets that stay');
    await expect(rows.nth(0).getByRole('listitem')).toHaveText([gone.says, less.says]);
    await expect(rows.nth(0)).toContainText('builder says why: Nobody pays with that any more.');
    await expect(rows.nth(1)).toContainText('check: pay.go:3: no');
    await expect(rows.nth(1).getByRole('listitem')).toHaveText([less.says]);
    await expect(rows.nth(1).getByRole('button')).toHaveCount(0);
    expect(await page.getByTestId('checks').evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0);
    await page.getByTestId('checks').scrollIntoViewIfNeeded();
    await page.screenshot({ path: info.outputPath(`project-weaker-${theme}.png`) });
    await rows.nth(0).getByRole('button', { name: 'Let it stay, and check again' }).click();
    await expect.poll(() => api.allowed).toEqual(['7']);
  });
}

test('it says so when nothing is checked, and why', async ({ page }) => {
  team();
  await open(page, 'light', 'Quality');
  await expect(project(page)).toContainText('Is it right at the first try?');
  await expect(project(page)).not.toContainText('Checks after each push');
  api.progress.shop.checks = { rounds: [], off: 'Nothing is checked after a push: this computer cannot keep the code apart.' };
  await page.reload();
  await expect(project(page)).toContainText('this computer cannot keep the code apart');
});

test('it counts who works and what is done, and the Board counts the same', async ({ page }, info) => {
  team();
  const [lead, builder, reader] = api.sessions;
  Object.assign(lead, { idle_seconds: 90, bytes_5m: 4000 }); // it waits for the builder
  Object.assign(builder, { idle_seconds: 1, bytes_5m: 4000 });
  Object.assign(reader, { idle_seconds: 1, bytes_5m: 0 });
  // As the daemon says it: what is proven is closed, and what was dropped is not on the Board.
  api.board.cards = TICKETS.filter((t) => !(t as any).dropped).map((t) => onBoard(t.number, t.title, { completed: 'proven', backlog: 'ready', 'in-progress': 'work' }[t.column] ?? t.column, { points: t.points }));
  await open(page);
  await expect(page.getByTestId('who')).toContainText('1 of 3 agents is at work.');
  await expect(project(page).getByRole('heading', { name: 'Who does what', exact: true })).toBeVisible();
  await page.screenshot({ path: info.outputPath('counts.png') });
  builder.idle_seconds = 60;
  await expect(page.getByTestId('who')).toContainText('0 of 3 agents are at work.');

  await show(page, 'Board');
  await expect(page.getByTestId('whole')).toContainText(/^24 of \d+ points done/);
  await tab(page, 'Sprint').click();
  const column = (id: string) => page.locator(`[data-column="${id}"]`);
  await expect(column('proven')).toContainText('24 points');
  await expect(column('proven').getByTestId('ticket-card')).toHaveCount(5);
  await expect(column('work').getByTestId('ticket-card')).toHaveText(/Piece 6/);
  await expect(page.locator('#content').getByText('shop', { exact: true })).toHaveCount(0); // its name stands at the top, once
});

test('what was left undone stands there in one line, and only then', async ({ page }) => {
  team();
  await open(page);
  await expect(project(page).getByRole('heading', { name: 'Who does what', exact: true })).toBeVisible();
  await expect(project(page).locator('.undone')).toHaveCount(0);
  api.progress.shop.undone = ['ticket', 'sent'];
  await page.reload();
  await expect(project(page).locator('.undone')).toHaveText('Work without a ticket · Not sent yet');
  api.progress.shop.undone = ['saved', 'something newer'];
  await page.reload();
  await expect(project(page).locator('.undone')).toHaveText('Not saved yet');
  expect(await paleTexts(page, '.project')).toEqual([]);
});

test('the lead gives a role away, and the matrix follows', async ({ page }) => {
  team();
  await open(page);
  await expect(page.getByTestId('raci')).toBeVisible();
  api.raci.shop.rows[4].parts = { lead: 'A', newcomer: 'R' };
  api.raci.shop.who.push({ name: 'newcomer', program: 'opencode' });
  api.sessions.push(agent('newcomer', { team: 'shop' }));
  await expect(page.getByTestId('raci').getByRole('columnheader', { name: /newcomer/ })).toBeVisible({ timeout: 15_000 });
});

test('the state, the costs and the board of a project, on two of them', async ({ page }) => {
  team();
  api.sessions.push(agent('writer', { team: 'blog' }));
  api.raci.blog = { team: 'blog', who: [{ name: 'person' }, { name: 'writer', program: 'claude-code' }], rows: [] };
  api.progress.blog = { tickets: [], agents: [] };
  api.economy = { now: NOW, hands_over_by_itself: true, subscriptions: [], agents: [{ name: 'lead', program: 'claude-code', runs: true, worth_usd: 9.6 }, { name: 'writer', program: 'claude-code', runs: true, worth_usd: 1 }] };
  await open(page);
  const top = page.getByTestId('top-projects'), chosen = top.locator('[aria-current]');
  await top.getByRole('link', { name: 'shop' }).click();
  await tab(page, 'Speed and cost').click();
  await page.getByTestId('more').getByRole('button').first().click();
  await expect(project(page).getByRole('row', { name: /^Tech Lead/ }).filter({ hasText: '$' })).toContainText('$9.60');
  await expect(project(page).getByRole('row', { name: /^writer/ })).toHaveCount(0);
  await show(page, 'Board');
  await expect(page.getByTestId('backlog')).toContainText('The first issue');
  await expect(chosen).toContainText('shop'); // the choice holds for every place

  await show(page, 'State');
  await top.getByRole('link', { name: 'blog' }).click();
  await unfolds(page);
  await expect(project(page)).toContainText('Nobody here has a role yet.');
  await expect(content(page)).toContainText('This project is not on GitHub, GitLab or another Git server');
  await page.reload(); // it stays where the person was
  await expect(content(page)).toContainText('This project is not on GitHub, GitLab or another Git server');
});

test('without an agent there is no project yet', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.goto(api.url + '/app/#agents');
  await show(page, 'Home');
  await expect(content(page).getByRole('heading', { name: 'What do you want to get done?' }), 'so Home asks for the first one').toBeVisible();
});

test('a project fits on a phone', async ({ page }, info) => {
  await page.setViewportSize({ width: 390, height: 844 });
  team();
  await open(page);
  await expect(page.getByTestId('raci')).toBeVisible();
  await page.screenshot({ path: info.outputPath('project-phone.png') });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await expect(page.getByRole('group', { name: /What was proven/ })).toBeVisible();
  await page.screenshot({ path: info.outputPath('project-phone-charts.png') });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
});
