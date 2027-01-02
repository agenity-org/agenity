// What belongs to no project (docs/adr/0083): sorted, each with its number beside the whole, one yes for each, and every yes can be taken back. The
// answers of the daemon are made up.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, filter, tab, tooSmall } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { PAGE, made, version } from './stand-in/artifacts';
import { pile } from './stand-in/loose';

test.use({ locale: 'en-GB' });
let api: StandIn, wrong: string[];
const SHOP = { team: 'shop', repo_url: 'https://github.com/ada/shop' }, BAND = { team: 'band', repo_url: 'https://github.com/ada/band' };
const numbered = (n: number, title: string) => Array.from({ length: n }, (_, i) => `${title} ${i + 1}`);
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.itself = { state: 'idle' };
  api.claude = [{ id: 'c1', label: 'my account' }];
  api.providers = [{ id: 'github-ada', kind: 'github', repo_url: 'https://github.com', login: 'ada', display_name: 'ada at github.com', registered_at: '2026-01-01T00:00:00Z' }];
  api.sessions = [agent('lead', { ...SHOP, plan: { goal: 'Sell bread' } }), agent('kim', { ...BAND, plan: { goal: 'Play' } })];
  const ada = { id: 'p1', name: 'Ada', shown: 'Ada', first: true, me: true };
  api.people = { how: 'link', me: ada, people: [ada, { id: 'p2', name: 'Grace', shown: 'Grace' }, { id: 'p3', name: 'Eve', shown: 'Eve', out: true }], links: [], address: '', found: false, token: true };
  api.of.loose.names = { p2: 'Grace' };
  api.of.loose.things = [
    ...pile({ why: 'old' }, numbered(60, 'Old list'), 40),
    ...pile({ why: 'name', project: 'shop' }, ['Shop hours in winter', 'The shop from outside', 'Prices of the shop']),
    ...pile({ why: 'together', word: 'garden' }, ['Plan of the garden', 'Garden in March', 'Water for the garden', 'What the garden costs']),
    ...pile({ why: 'gone', person: 'Eve' }, ['x', 'y']),
    ...pile({ why: 'rest' }, ['A letter']),
  ];
  wrong = [];
  page.on('pageerror', (e) => wrong.push(e.message));
});
test.afterEach(async () => { await api.close(); expect(wrong, 'errors on the page').toEqual([]); });

async function open(page: Page, to = '#/library/loose', { width = 1440, height = 900, theme = 'light' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { if (self.origin === 'null') return; localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await bar(page).waitFor();
}
const all = (page: Page) => page.getByTestId('loose');
const list = (page: Page) => all(page).getByRole('list', { name: 'What has no project' });
const rows = (page: Page) => list(page).locator(':scope > li');
const row = (page: Page, title: string) => rows(page).filter({ hasText: title });
const yes = (page: Page, name: string | RegExp) => list(page).getByRole('button', { name });
const back = (page: Page, name: string) => all(page).getByRole('button', { name: `Take back: ${name}` });

test('one yes moves all of them, and it can be taken back', async ({ page }) => {
  await open(page);
  await expect(rows(page)).toHaveCount(5);
  await expect(row(page, 'About shop')).toContainText('3 of 70');
  await expect(row(page, 'About shop')).toContainText('The name of the project stands in it.');
  await expect(row(page, 'Nothing says where it belongs').getByRole('button')).toHaveText([/Nothing says where it belongs/, 'Say where to']);

  await yes(page, 'To shop: About shop, 3 things').click();
  await expect.poll(() => api.of.loose.asked).toEqual([{ things: ['name-shop-0', 'name-shop-1', 'name-shop-2'], project: 'shop' }]);
  await expect(row(page, 'About shop')).toHaveCount(0);
  await expect(row(page, 'All about garden')).toContainText('4 of 67');
  await expect(all(page).getByRole('heading', { name: 'Sorted' })).toBeVisible();
  await expect(back(page, '3 things to shop'), 'the keyboard is where one can take it back').toBeFocused();

  await yes(page, 'Put away: Not changed for a long time, 60 things').click();
  await expect.poll(() => api.of.loose.asked.at(-1)).toMatchObject({ away: true });
  await expect(back(page, '60 things put away')).toBeFocused();
  await yes(page, 'Take over: Left behind by Eve, 2 things').click();
  await expect.poll(() => api.of.loose.asked.at(-1)).toMatchObject({ person: '' });
  await expect(back(page, '2 things taken over')).toBeVisible();

  await back(page, '3 things to shop').click();
  await expect(page.getByText('3 are back where they were.')).toBeVisible();
  await expect(row(page, 'About shop')).toContainText('3 of 8');
  // What somebody has changed since stays where it is, and the page says so.
  api.of.loose.changed = ['old-1-0', ...api.of.loose.things.filter((t) => t.of.why === 'old').slice(0, 2).map((t) => t.id)];
  await back(page, '60 things put away').click();
  await expect(page.getByText('58 of 60 are back. Somebody has changed the others since.')).toBeVisible();
  await expect(row(page, 'Not changed for a long time')).toContainText('58 of 66');
});

test('with the keyboard alone somebody reads what they are and gives them to another person', async ({ page }) => {
  await open(page);
  const garden = row(page, 'All about garden').locator('[data-leads]');
  await garden.focus();
  await page.keyboard.press('Enter');
  await expect(garden).toHaveAttribute('aria-expanded', 'true');
  const titles = list(page).getByRole('list', { name: 'All about garden' });
  await expect(titles.getByRole('listitem')).toHaveCount(4);
  await expect(titles.getByRole('link', { name: 'Garden in March' })).toHaveAttribute('href', /#\/library\/artifacts\/together-garden-1/);
  await expect(titles).toContainText(/Document, /);
  // Of somebody who is gone one sees how many, and it opens only another place for them.
  const eve = row(page, 'Left behind by Eve');
  await expect(eve).toContainText('You see how many there are, and not what they are.');
  await expect(eve.getByRole('button'), 'one thing to press beside what opens it').toHaveText([/Left behind by Eve/, 'Take over']);
  await eve.locator('[data-leads]').click();
  await expect(eve.getByRole('button', { name: 'Somewhere else: Left behind by Eve, 2 things' })).toBeVisible();
  await expect(eve.getByRole('list')).toHaveCount(0);
  await garden.click();

  await yes(page, 'Somewhere else: All about garden, 4 things').focus();
  await page.keyboard.press('Enter');
  const sheet = page.getByTestId('where-to');
  await expect(sheet.getByRole('heading')).toHaveText('Where do these 4 belong?');
  await expect(sheet.getByRole('list').getByRole('button')).toHaveText([/^\s*band/, /^\s*shop/, /^\s*Grace/, /^\s*A new project/, /^\s*Put away/]);
  await sheet.getByRole('button', { name: /^Grace/ }).focus();
  await page.keyboard.press('Enter');
  await expect(sheet).toHaveCount(0);
  await expect.poll(() => api.of.loose.asked).toEqual([{ things: [0, 1, 2, 3].map((i) => `together-garden-${i}`), person: 'p2' }]);
  await expect(back(page, '4 things to Grace')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(row(page, 'All about garden')).toBeVisible();
  await expect(rows(page).first().locator('[data-leads]'), 'and it stays on the page').toBeFocused();
});

test('they become a new project, and go along when it has begun', async ({ page }) => {
  await open(page);
  await yes(page, 'New project: All about garden, 4 things').click();
  const sheet = page.getByRole('dialog', { name: 'New work' });
  await expect(sheet.getByRole('textbox').first()).toHaveValue('Go on with what is there about garden: Plan of the garden, Garden in March, Water for the garden and 1 more.');
  await expect(sheet.getByTestId('becomes').getByRole('radio', { name: 'New project' })).toBeChecked();
  await expect(sheet.locator('.project')).toContainText('A new project, garden,');
  await expect(sheet.getByTestId('along')).toContainText('4 things without a project go along.');
  expect(api.of.loose.asked, 'nothing moves before there is a project').toEqual([]);
  await sheet.getByRole('button', { name: 'Send', exact: true }).click();
  await expect.poll(() => api.of.loose.asked).toEqual([{ things: [0, 1, 2, 3].map((i) => `together-garden-${i}`), project: 'garden' }]);

  // Another time somebody leaves them out, and nothing moves. What they had written before is not overwritten.
  await page.goto(`${api.url}/app/#/library/loose`);
  api.of.loose.things.push(...pile({ why: 'together', word: 'kitchen' }, ['Kitchen', 'The kitchen', 'Kitchen plan']));
  await page.evaluate(() => { location.hash = '#/new'; });
  await sheet.getByRole('textbox').first().fill('My own words');
  await page.keyboard.press('Escape');
  await page.goto(`${api.url}/app/#/library/loose`);
  await page.reload();
  await yes(page, 'New project: All about kitchen, 3 things').click();
  await expect(sheet.getByRole('textbox').first()).toHaveValue('My own words');
  await sheet.getByRole('button', { name: 'Leave them out' }).click();
  await expect(sheet.getByTestId('along')).toHaveCount(0);
  await expect(sheet.getByRole('textbox').first()).toBeFocused();
});

test('agents in no project that have nothing to do are stopped, and started again', async ({ page }) => {
  api.of.loose.things = [];
  api.sessions = [...api.sessions, agent('ann', { idle_seconds: 7200 }), agent('ben', { idle_seconds: 90_000 }), agent('cleo', { idle_seconds: 4, bytes_5m: 9 })];
  await open(page);
  await expect(row(page, 'Agents with nothing to do')).toContainText('2 of 3');
  await yes(page, 'Stop them').click();
  await expect(rows(page)).toHaveCount(0);
  await expect(all(page)).toContainText('All of it is sorted');
  const again = all(page).getByRole('button', { name: 'Start again: 2 agents without a project are stopped' });
  await expect(again).toBeFocused();
  expect(api.sessions.filter((s: any) => s.coming_back?.state === 'stopped').map((s: any) => s.name)).toEqual(['ann', 'ben']);
  await again.click();
  await expect(again).toHaveCount(0);
  expect(api.sessions.some((s: any) => s.coming_back)).toBe(false);
});

test('the Library leads there while something has no project, and what does not work is said', async ({ page }) => {
  api.of.artifacts.has = [made('art-1', 'A letter', 'page', [version(1, [{ name: 'a.html', content: PAGE('Letter') }])], { team: '' })];
  await open(page, '#/library');
  const leads = page.getByTestId('library-page').getByRole('link', { name: 'Sort what has no project' });
  await leads.click();
  await expect(page).toHaveURL(/#\/library\/loose/);
  await expect(filter(page)).toContainText('Mine');
  await expect(tab(page, 'Without a project')).toHaveAttribute('aria-current', 'page');
  await expect(leads, 'it stands on the artifacts alone').toHaveCount(0);
  api.of.loose.no = 'None of these lies without a project any more.';
  await yes(page, 'To shop: About shop, 3 things').click();
  await expect(page.getByText('None of these lies without a project any more.')).toBeVisible();
  await expect(row(page, 'About shop')).toBeVisible();
  // All have a project: nothing leads there.
  api.of.artifacts.has = [made('art-2', 'A page of the shop', 'page', [version(1, [{ name: 'a.html', content: PAGE('Shop') }])])];
  await page.goto(`${api.url}/app/#/library`);
  await page.reload();
  await expect(page.getByTestId('artifacts').getByRole('link')).toHaveCount(1);
  await expect(leads).toHaveCount(0);
});

for (const theme of ['light', 'dark']) for (const [width, height] of [[1440, 900], [390, 844]]) {
  test(`it reads well at ${width} in the ${theme}`, async ({ page }) => {
    await open(page, '#/library/loose', { width, height, theme });
    await yes(page, 'To shop: About shop, 3 things').click();
    await expect(back(page, '3 things to shop')).toBeVisible();
    for (const r of await rows(page).all()) expect((await r.boundingBox())!.height, 'two lines').toBeLessThanOrEqual(width < 720 ? 64 : 56);
    await row(page, 'All about garden').locator('[data-leads]').click();
    await expect(row(page, 'All about garden')).toContainText('The word');
    await page.mouse.move(1, 1);
    await expect.poll(() => paleTexts(page, '[data-testid="loose"]')).toEqual([]);
    expect(await tooSmall(all(page))).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), 'nothing is wider than the page').toBeLessThanOrEqual(0);
    const first = (await rows(page).first().boundingBox())!;
    expect(first.y, 'it begins near the top').toBeLessThan(width < 720 ? 250 : 170);
    await yes(page, 'Somewhere else: All about garden, 4 things').click();
    await expect(page.getByTestId('where-to')).toBeVisible();
    await expect.poll(() => paleTexts(page, '[data-testid="where-to"]')).toEqual([]);
    expect(await tooSmall(page.getByTestId('where-to'))).toEqual([]);
  });
}
