// Read a second time (docs/adr/0085): the step at a ticket, as it is needed, waited for, read, passed and given back, what a person says there, and the two lists on
// the page Rules that say which tickets need it. Who reads and what holds a merge up is proven in the daemon; its answers are made up here.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { agent, standIn, type StandIn } from './stand-in';
import { ticket } from './tickets';

let api: StandIn, wrong: string[];
test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  wrong = [];
  page.on('pageerror', (e) => wrong.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(wrong, 'errors on the page').toEqual([]);
});

const NOW = '2026-12-29T10:30:00Z', REPO = 'https://git.example.org/ada/bakery', COMMIT = 'abcdef0123456789';
const at = (hour: number, minute = 0) => new Date(Date.UTC(2026, 11, 29, hour - 4, minute)).toISOString(); // in Muscat
const STEPS = ['wishes', 'ready', 'work', 'checked', 'safe', 'read', 'merged', 'proven'];
const BECAUSE = 'it has the label “payments”';
const POINTS = [{ file: 'shop/pay.go', line: 42, what: 'The sum comes from the page, so a guest can pay one cent for a cake.' }, { file: 'shop/refund.go', line: 17, what: 'Nobody checks who asks for the money back.' }];

/** Ticket 9 is handed in with green checks, and its step stands as `of` says it: what the daemon says at the card, and what on the sheet. */
function stands(now: string | undefined, second: any, more: any = {}) {
  const passed = ['safe', 'checked', ...(now === 'passed' ? ['read'] : [])];
  const card = ticket(9, 'Pay with a card', 'work', { points: 5, handed: true, agent: 'ann', labels: [{ name: 'payments' }], passed, ...(now ? { now: { read: now } } : {}) });
  api.board = { server: 'Our Git', steps: STEPS, cards: [card, ticket(8, 'The list of orders loads twice', 'work', { type: 'bug', handed: true, passed: ['safe', 'checked'], now: { read: 'spared' } }), ticket(7, 'The opening hours', 'proven', { passed: ['safe', 'checked', 'merged', 'proven'], now: { read: 'spared' } })] };
  const way = [{ step: 'work', at: at(9), by: { agent: 'ann', id: 'ann' } }, { step: 'review', at: at(13), by: { agent: 'ann', id: 'ann' } }, { step: 'safe', at: at(13, 2), by: {} }, { step: 'checked', at: at(13, 6), by: {} }];
  api.sheets[9] = {
    steps: STEPS, second_reader: second, text: 'A guest pays with a card before the bread is baked.', way: [...way, ...(now === 'passed' ? [{ step: 'read', at: at(13, 20), by: { agent: 'eyes', id: 'eyes' } }] : [])],
    pulls: [{ number: 31, title: 'Pay with a card', url: `${REPO}/pulls/31`, commit: COMMIT, into: 'main', author: 'ann', open: true, merged: false }], ...more,
  };
}
const reading = (state: string, more: any = {}) => ({ now: { ticket: 9, branch: 'feat/9-pay', commit: COMMIT, agent: 'ann', why: BECAUSE, state, ...more } });
async function open(page: Page, where: string, { theme = 'light', width = 1440 } = {}) {
  api.sessions = [agent('lead', { team: 'bakery', repo_url: REPO, plan: { goal: 'Take orders for bread' } }), agent('ann', { team: 'bakery', repo_url: REPO }), agent('eyes', { team: 'bakery', repo_url: REPO })];
  await page.setViewportSize({ width, height: width === 390 ? 844 : 900 });
  await page.clock.setFixedTime(NOW);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/?project=bakery${where}`);
}
const sheet = (page: Page) => page.getByTestId('ticket');
const step = (page: Page) => sheet(page).getByTestId('way').locator('[data-step="read"]');
const button = (page: Page, name: string) => step(page).getByRole('button', { name, exact: true });
/** It can be read, nothing is wider than the page, and a finger finds each control. */
async function isWell(page: Page, where: string) {
  expect(await paleTexts(page, where)).toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  expect(await page.locator(where).evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0);
  const small = await page.locator(where).locator('button, a.button, summary, textarea').filter({ visible: true }).evaluateAll((all) => all.filter((e) => e.getBoundingClientRect().height < 43.5).map((e) => e.textContent));
  expect(small, 'a finger finds it').toEqual([]);
}

for (const width of [1440, 390]) for (const theme of ['light', 'dark']) {
  const named = (name: string) => `${name}-${width}-${theme}.png`;

  test(`the step at a ticket, passed and given back (${width}, ${theme})`, async ({ page }, info) => {
    stands('runs', reading('reads', { by: 'eyes' }));
    await open(page, '#/ticket/9/read', { theme, width });
    await expect(step(page).locator('.fact')).toHaveText(/reads it$/);
    await expect(step(page)).toContainText(`Because ${BECAUSE}.`);
    await expect(step(page).getByRole('link', { name: 'See the change' })).toHaveAttribute('href', `${REPO}/pulls/31`);
    await isWell(page, '[data-testid="ticket"]');
    await page.screenshot({ path: info.outputPath(named('reader-open')), animations: 'disabled' });

    stands('passed', reading('passed', { who: 'eyes', at: at(13, 20) }));
    api.courseNews();
    await expect(step(page).locator('.fact')).toHaveText('Tue 29 Dec, 13:20');
    await expect(step(page)).toContainText('Nothing stands against it.');
    await expect(step(page)).toContainText('It holds for abcdef01. What comes after that is read again.');
    await expect(step(page).getByRole('button')).toHaveCount(0);
    await isWell(page, '[data-testid="ticket"]');
    await page.screenshot({ path: info.outputPath(named('reader-passed')), animations: 'disabled' });

    stands('failed', reading('returned', { who: 'eyes', at: at(13, 20), points: POINTS }));
    api.courseNews();
    await expect(step(page).locator('.fact')).toHaveText('given back');
    await expect(step(page).getByRole('listitem')).toHaveText([/^shop\/pay\.go:42 The sum comes from the page/, /^shop\/refund\.go:17 Nobody checks/]);
    await isWell(page, '[data-testid="ticket"]');
    await page.screenshot({ path: info.outputPath(named('reader-returned')), animations: 'disabled' });

    // In the list a ticket that does not need it has a dash, and says so.
    await page.goto(`${api.url}/app/?project=bakery#/board/pipeline`);
    const its = (n: number) => page.getByTestId('pipeline').locator(`li[data-ticket="${n}"] [data-step="read"]`);
    await expect(its(8)).toHaveText('Second reader: not needed for this kind');
    await expect(its(9)).toHaveText('Second reader: failed');
    await expect(page.getByTestId('pipeline').locator('li[data-ticket="8"] [data-step="merged"]'), 'it waits for nobody').toHaveText('Merged: now');
    await isWell(page, '[data-testid="pipeline"]');
    await page.screenshot({ path: info.outputPath(named('reader-pipeline')), animations: 'disabled' });
  });

  test(`which tickets need it, on the page Rules (${width}, ${theme})`, async ({ page }, info) => {
    await open(page, '#/rules', { theme, width });
    const line = page.getByTestId('who-does-what').getByRole('button', { name: /^Read it a second time 4 labels, 8 paths$/ });
    await expect(line).toBeVisible();
    await isWell(page, '[data-testid="who-does-what"]');
    await page.screenshot({ path: info.outputPath(named('rule-line')), animations: 'disabled' });
    await line.click();
    const lists = page.getByTestId('twice');
    await expect(lists.getByLabel('Labels of a ticket')).toHaveValue('security\naccess\npayments\nmigration');
    await expect(lists.getByLabel('Paths of changed files')).toHaveValue(/^auth\/\n.*migrations\/$/s);
    await isWell(page, '[data-testid="twice"]');
    await page.screenshot({ path: info.outputPath(named('rule-open')), animations: 'disabled' });
  });
}

test('a person says whether this one is read', async ({ page }) => {
  stands('spared', {});
  api.of.reader.then = (told) => (told.need === undefined || told.need === null ? stands('spared', {}) : told.need ? stands(undefined, { word: { yes: true, by: 'Ada', at: at(14) }, why: 'Ada wants it' }) : stands('spared', { word: { yes: false, by: 'Ada', at: at(14) } }));
  await open(page, '#/ticket/9/read');
  await expect(step(page).locator('.fact')).toHaveText('not needed for this kind');
  await expect(step(page)).toContainText('none of its labels asks for it');
  await button(page, 'Have it read').click();
  await expect(step(page)).toContainText('Ada wants it read.');
  await expect(step(page).locator('.fact')).toHaveText('now');
  await button(page, 'As the rules say').click();
  await expect(button(page, 'Have it read')).toBeVisible();
  expect(api.of.reader.told).toEqual([{ path: '/kanban/second-reader', repo: REPO, number: 9, need: true }, { path: '/kanban/second-reader', repo: REPO, number: 9, need: null }]);

  // One that the rules name can go on without it.
  stands('waits', reading('waits'));
  api.courseNews();
  await button(page, 'Nobody has to read it').click();
  await expect(step(page)).toContainText('Ada has said that nobody has to read it.');
  expect(api.of.reader.told.at(-1)).toMatchObject({ need: false });
});

test('a person reads it: what is wrong goes back with the commit that they have seen', async ({ page }) => {
  stands('asks', reading('waits', { person: true }));
  await open(page, '#/ticket/9');
  await expect(step(page), 'what waits for the person stands open').toHaveAttribute('open');
  await expect(step(page)).toContainText('None of the agents can read it, so it waits for you.');
  await button(page, 'Give it back').click();
  const field = step(page).getByLabel('What is wrong?');
  await expect(field).toBeFocused();
  await expect(button(page, 'Give it back')).toBeDisabled();
  await field.fill('A guest can pay one cent.\n\nThe receipt names no sum.');
  api.of.reader.no = 'Somebody has pushed on feat/9-pay since you have opened this. Look at it once more.';
  await button(page, 'Give it back').click();
  await expect(step(page).getByRole('alert')).toHaveText(api.of.reader.no);
  await expect(field, 'what they wrote is there').toHaveValue(/one cent/);
  api.of.reader.no = '';
  api.of.reader.then = () => stands('failed', reading('returned', { who: 'Ada', at: at(14), points: [{ what: 'A guest can pay one cent.' }, { what: 'The receipt names no sum.' }] }));
  await button(page, 'Give it back').click();
  await expect(step(page).getByRole('listitem')).toHaveText(['A guest can pay one cent.', 'The receipt names no sum.']);
  expect(api.of.reader.told.at(-1)).toEqual({ path: '/kanban/read', repo: REPO, number: 9, branch: 'feat/9-pay', commit: COMMIT, passed: false, points: [{ what: 'A guest can pay one cent.' }, { what: 'The receipt names no sum.' }] });

  stands('asks', reading('waits', { person: true }));
  api.courseNews();
  api.of.reader.then = () => stands('passed', reading('passed', { who: 'Ada', at: at(14, 5) }));
  await button(page, 'Nothing stands against it').focus();
  await page.keyboard.press('Enter');
  await expect(step(page)).toContainText('Nothing stands against it.');
  await expect(step(page).locator('.fact')).toHaveText('Tue 29 Dec, 13:20');
  expect(api.of.reader.told.at(-1)).toEqual({ path: '/kanban/read', repo: REPO, number: 9, branch: 'feat/9-pay', commit: COMMIT, passed: true });
});

test('the lists are changed with the keys alone, counted, and go back', async ({ page }) => {
  await open(page, '#/rules');
  const table = page.getByTestId('who-does-what'), line = table.getByRole('button', { name: /^Read it a second time \d+ labels?, \d+ paths?/ }), lists = page.getByTestId('twice');
  await table.getByRole('button', { name: /^Read it a second time, You: / }).focus();
  await page.keyboard.press('ArrowLeft');
  await expect(line).toBeFocused();
  await page.keyboard.press('ArrowRight');
  await expect(table.getByRole('button', { name: /^Read it a second time, You: / })).toBeFocused();
  await page.keyboard.press('ArrowLeft');
  await page.keyboard.press('Enter');
  await lists.getByLabel('Labels of a ticket').fill('payments');
  await lists.getByLabel('Paths of changed files').fill('**');
  await lists.getByRole('button', { name: 'Save' }).click();
  await expect(lists.getByRole('alert')).toHaveText(/^“\*\*” is every file\./);
  await lists.getByLabel('Paths of changed files').fill('money/\n\n *.sql ');
  await lists.getByLabel('Paths of changed files').press('Tab');
  await expect(lists.getByRole('button', { name: 'Save' })).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(lists).toHaveCount(0);
  await expect(line).toHaveAccessibleName(/^Read it a second time 1 label, 2 paths ?, changed$/);
  await expect(line, 'the keyboard is where it was').toBeFocused();
  expect(api.of.rules.told).toEqual([{ project: 'bakery', list: 'labels', entries: ['payments'] }, { project: 'bakery', list: 'paths', entries: ['**'] }, { project: 'bakery', list: 'paths', entries: ['money/', '*.sql'] }]);

  await page.getByRole('button', { name: '2 changed' }).click();
  const changed = page.getByRole('dialog', { name: 'What was changed here' });
  await expect(changed.getByRole('listitem')).toHaveText([/Read it a second time: Labels of a ticket.*payments.*Without the change: security, access, payments, migration/s, /Paths of changed files.*money\/, \*\.sql/s]);
  await changed.getByRole('button', { name: 'Back to what it was: Read it a second time: Labels of a ticket' }).click();
  await expect(line).toHaveAccessibleName(/^Read it a second time 4 labels, 2 paths ?, changed$/);
});

test('who only looks sees what is read, and changes nothing', async ({ page }) => {
  api.of.rules.may = false;
  await open(page, '#/rules');
  await page.getByTestId('who-does-what').getByRole('button').click();
  const lists = page.getByTestId('twice');
  await expect(lists).toContainText('security, access, payments, migration');
  await expect(lists.getByRole('textbox')).toHaveCount(0);
  await expect(lists.getByRole('button', { name: 'Save' })).toHaveCount(0);
});
