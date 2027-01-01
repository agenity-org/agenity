// A project is paused and goes on (docs/adr/0083): one button on the page Agents, and the line that says it there, on Home and above the field of a
// conversation. The answers of the daemon are made up.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, go, ofProject, tooSmall } from './page';
import { agent, standIn, type StandIn } from './stand-in';

test.use({ locale: 'en-GB' }); // its clock has 24 hours
let api: StandIn, wrong: string[];
const SHOP = { team: 'shop', repo_url: 'https://github.com/example/shop' }, BAND = { team: 'band', repo_url: 'https://github.com/example/band' };
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.itself = { state: 'idle' };
  api.sessions = [agent('lead', { ...SHOP, plan: { goal: 'Sell bread' } }), agent('ann', SHOP), agent('kim', { ...BAND, plan: { goal: 'Play' } })];
  api.messages = ['lead', 'kim'].map((author, i) => ({ id: author, author, body: `This is ${author}.`, created_at: new Date(Date.now() - (9 - i) * 60_000).toISOString() }));
  wrong = [];
  page.on('pageerror', (e) => wrong.push(e.message));
});
test.afterEach(async () => { await api.close(); expect(wrong, 'errors on the page').toEqual([]); });

async function open(page: Page, to = '#/agents', { width = 1440, height = 900, theme = 'light' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await bar(page).waitFor();
}
const button = (page: Page) => page.getByTestId('pause');
const head = (page: Page) => page.getByTestId('agents').locator('header').first();

test('with the keyboard alone somebody pauses a project and lets it go on, and the page says so wherever one is', async ({ page }) => {
  await open(page, '?project=shop#/agents/chat/lead');
  await expect(button(page)).toHaveAccessibleName('Pause shop');
  await button(page).focus();
  await page.keyboard.press('Enter');
  await expect(button(page)).toHaveAccessibleName('Let shop go on');
  await expect(button(page), 'the keyboard stays there').toBeFocused();
  await expect(page.getByText('shop is paused. Who is at work finishes the step.')).toBeVisible();
  expect(Object.keys(api.paused)).toEqual(['shop']);
  api.paused.shop.since = new Date(Date.now() - 86_400_000).toISOString();
  await expect(head(page)).toContainText(/Paused by Ada, since yesterday, \d\d:\d\d/);
  const line = page.getByTestId('conversation').getByTestId('paused');
  await expect(line).toContainText('What you write waits, and is answered when the project goes on.');

  // Home says it for this project, and for all of them by name; from there it is one step.
  await go(page, 'Home');
  await expect(page.getByTestId('home-page').getByTestId('paused')).toHaveText(/^Paused by Ada, since yesterday, \d\d:\d\d\.$/);
  await ofProject(page, '');
  const all = page.getByTestId('home-page').getByTestId('paused');
  await expect(all).toHaveText(/^shop: paused by Ada, since yesterday, \d\d:\d\d\.$/);
  await all.getByRole('link').click();
  await expect(page).toHaveURL(/project=shop.*#\/agents/);
  await button(page).focus();
  await page.keyboard.press('Space');
  await expect(button(page)).toHaveAccessibleName('Pause shop');
  await expect(head(page)).not.toContainText('Paused');
  await expect(line).toHaveCount(0);
  expect(api.paused).toEqual({});
});

test('of all projects there is no button, and the conversation with an agent of a paused one says that it waits', async ({ page }) => {
  api.paused.band = { since: new Date().toISOString() };
  await open(page, '#/agents/chat/kim');
  await expect(page.getByTestId('conversation').getByTestId('paused')).toContainText(/^Paused since \d\d:\d\d/);
  await expect(button(page)).toHaveCount(0);
});

test('who only looks at a project reads that it is paused, and has no button', async ({ page }) => {
  api.paused.shop = { by: 'Ada', since: new Date().toISOString() };
  api.rights = { shop: { may: 'looks', can: ['project.comment'], people: [] }, band: { may: 'owns', can: ['work.order'], people: [] } };
  await open(page, '?project=shop#/agents/chat/lead');
  await expect(head(page)).toContainText('Paused by Ada');
  await expect(button(page)).toHaveCount(0);
});

test('a pause that fails says why, and nothing changes', async ({ page }) => {
  api.pauseNo = 'You do not order work here any more.';
  await open(page, '?project=shop#/agents/chat/lead');
  await button(page).click();
  await expect(page.getByText('You do not order work here any more.')).toBeVisible();
  await expect(button(page)).toHaveAccessibleName('Pause shop');
});

test('on a phone the longest name ends before the buttons, paused or not', async ({ page }) => {
  const team = `${'the-bakery-at-the-corner-'.repeat(7)}end`, LONG = { team, repo_url: 'https://github.com/example/long' }, name = `${'w'.repeat(190)}-dev`;
  api.sessions.push(agent('lead-2', { ...LONG, plan: { goal: 'Bread' } }), agent(name, LONG));
  for (const width of [390, 320]) for (const who of ['lead-2', name]) {
    delete api.paused[team];
    await open(page, `?project=${team}#/agents/chat/${who}`, { width, height: 844 });
    for (const is of ['Pause', 'Go on']) {
      await expect(button(page)).toHaveAccessibleName(is === 'Pause' ? /^Pause / : /go on$/);
      const title = head(page).locator('h1 button'), at = (await title.boundingBox())!, next = (await button(page).boundingBox())!;
      const ends = await title.evaluate((e) => Math.max(...[...e.children].map((c) => c.getBoundingClientRect().right)));
      expect(Math.max(ends, at.x + at.width), `${who.slice(0, 9)} ${width} ${is}: it ends before the button`).toBeLessThanOrEqual(next.x);
      expect(await title.locator('span').evaluate((e) => e.scrollWidth > e.clientWidth && e.clientWidth > 20 && getComputedStyle(e).textOverflow), 'with three dots').toBe('ellipsis');
      expect(Math.abs(at.y + at.height / 2 - next.y - next.height / 2), 'in one row').toBeLessThan(3);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'nothing stands beside the screen').toBe(true);
      await button(page).click();
    }
  }
});

for (const theme of ['light', 'dark']) {
  for (const [width, height] of [[1440, 900], [390, 844]]) {
    test(`at ${width} in ${theme} everything has its room, can be hit and read`, async ({ page }) => {
      api.paused.shop = { by: 'Ada', since: new Date().toISOString() };
      await open(page, '?project=shop#/agents/chat/lead', { width, height, theme });
      await expect(button(page)).toBeVisible();
      for (const is of ['Go on', 'Pause']) {
        await expect(button(page)).toHaveAccessibleName(is === 'Pause' ? 'Pause shop' : 'Let shop go on');
        if (width > 720 || is === 'Go on') await expect(button(page)).toHaveText(is);
        const at = (await head(page).boundingBox())!, hit = (await button(page).boundingBox())!;
        expect(hit.y + hit.height, 'it stands in the head').toBeLessThanOrEqual(at.y + at.height);
        expect(at.height, 'the head has one row, and on a phone one more for the tabs').toBeLessThan(width > 720 ? 70 : 125);
        if (width < 720 && is === 'Pause') expect(hit.width, 'a sign alone has no room for words').toBeLessThan(50);
        const row = await head(page).locator('h1 button, .actions button').evaluateAll((all) => all.map((e) => e.getBoundingClientRect()).map((r) => [r.left, r.right]).sort((a, b) => a[0] - b[0]));
        for (let i = 1; i < row.length; i++) expect(row[i][0], `nothing in the head lies upon another: ${JSON.stringify(row)}`).toBeGreaterThanOrEqual(row[i - 1][1]);
        expect(await tooSmall(head(page))).toEqual([]);
        expect(await paleTexts(page, '.frame')).toEqual([]);
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'nothing stands beside the screen').toBe(true);
        await button(page).click();
      }
      await go(page, 'Home');
      await expect(page.getByTestId('home-page').getByTestId('paused')).toBeVisible();
      expect(await paleTexts(page, '.frame')).toEqual([]);
    });
  }
}
