// The chart of a project as the head of the first page (docs/adr/0034 and 0037): how far it is, and right under it what waits for the person.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { courseOf, datedOf, long, nowOf } from './courses';
import { paleTexts } from './contrast';
import { WORK, speedOf } from './speed';
import { bar } from './page';

let api: StandIn;
let pageErrors: string[];
const NOW = nowOf('shop');
test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  const repo_url = 'https://github.com/example/app';
  api.sessions = [agent('ann', { team: 'shop', repo_url, plan: { goal: 'A shop' } })];
  api.home.shop = { says: 'All 34 points are proven.', lead: 'ann', proven: 34, of: 34 };
  api.progress.shop = { repo: repo_url, server: 'GitHub', tickets: [], agents: [] };
  api.course.shop = courseOf('shop');
  api.tells('ann', 'question', 'Which bank account gets the payments?', { why: 'The contract with the bank is yours.', choices: ['The one of the shop', 'A new one'], at: new Date(NOW - 20 * 60_000).toISOString() });
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

async function open(page: Page, theme = 'light', at = '/app/') {
  await page.clock.setFixedTime(NOW);
  await page.addInitScript((t) => { if (window !== top) return; localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(api.url + at);
  await expect(bar(page)).toBeVisible();
}
const home = (page: Page) => page.getByTestId('home-page');
const hero = (page: Page) => home(page).getByTestId('hero');
const slider = (page: Page) => page.getByRole('slider', { name: 'Go to a moment of the project' });

for (const theme of ['light', 'dark']) for (const [width, height] of [[390, 844], [720, 1000], [1360, 860]]) {
  test(`the chart is the head of Home, and what waits stands in sight above it, ${width}, ${theme}`, async ({ page }, info) => {
    await page.setViewportSize({ width, height });
    await open(page, theme);
    await expect(hero(page).getByRole('heading')).toHaveText('All 34 points proven');
    const waits = page.getByTestId('waits-for-you'), foot = width < 960 ? (await bar(page).boundingBox())!.y : height;
    const text = (await waits.getByRole('link', { name: 'Which bank account gets the payments?' }).boundingBox())!, head = (await hero(page).getByRole('heading').boundingBox())!;
    expect(text.y + text.height, 'one reads the question without scrolling').toBeLessThanOrEqual(foot);
    expect(head.y, 'and above the chart').toBeGreaterThan(text.y);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    expect(await paleTexts(page, '[data-testid="home-page"]')).toEqual([]);
    await page.screenshot({ path: info.outputPath(`home-chart-${width}-${theme}.png`) });
    // One tap, and the question stands there with its answers.
    await waits.getByRole('link', { name: 'Which bank account gets the payments?' }).click();
    await expect(page).toHaveURL(/#\/inbox\/open\/[\w-]+$/);
    await expect(page.getByTestId('in-form').getByRole('button').first()).toBeInViewport();
  });
}

test('who drags the point takes all of Home with it, and the chart is not drawn anew for that', async ({ page }) => {
  api.homeThen = (at) => ({ news: [{ id: 'n', kind: 'finished', team: 'shop', by: 'ann', text: `Seen at ${new Date(at).toISOString()}`, at: new Date(at).toISOString() }] });
  await open(page);
  await expect(hero(page).getByRole('heading')).toHaveText('All 34 points proven');
  await hero(page).evaluate((e) => { (e as any).same = true; });
  const course = courseOf('shop').course, at = (course.from + course.at.slice(0, 41).reduce((a: number, b: number) => a + b, 0)) * 1000;
  await slider(page).fill(String(at));
  await expect(page.getByTestId('past')).toBeVisible();
  await expect(hero(page).getByRole('heading')).not.toHaveText('All 34 points proven');
  await expect(home(page).getByTestId('home-news')).toContainText(/Seen at 20/);
  await expect(page.getByTestId('waits-for-you')).toHaveCount(0);
  await page.getByTestId('past').getByRole('button', { name: 'Back to now' }).click();
  await expect(page.getByTestId('waits-for-you')).toBeVisible();
  await expect(hero(page).getByRole('heading')).toHaveText('All 34 points proven');
  expect(await hero(page).evaluate((e) => (e as any).same), 'the same chart all the time').toBe(true);
});

test('Home and State side by side are at one moment', async ({ page }) => {
  await page.setViewportSize({ width: 1500, height: 900 });
  const leaf = (id: string, widget: string) => ({ kind: 'leaf', id, widget, config: {} });
  api.views = { mine: [{ id: 'mine', name: 'My own', layout: { kind: 'h', id: 's', ratio: 0.5, a: leaf('a', 'home'), b: leaf('b', 'project') } }] };
  api.homeThen = () => ({ says: 'It was so.' });
  await page.addInitScript(() => { if (window === top) localStorage.setItem('ws-default-view-v4', 'mine'); });
  await open(page, 'light', '/app/?project=shop#/watch/mine');
  const heads = page.getByTestId('hero').getByRole('heading');
  await expect(heads).toHaveText(['All 34 points proven', 'All 34 points proven']);
  const course = courseOf('shop').course, at = (course.from + course.at.slice(0, 41).reduce((a: number, b: number) => a + b, 0)) * 1000;
  await slider(page).first().fill(String(at));
  await expect(page.getByTestId('past')).toBeVisible();
  await expect(heads.first()).not.toHaveText('All 34 points proven');
  await expect(heads.last()).toHaveText(await heads.first().innerText());
  await page.getByTestId('past').getByRole('button', { name: 'Back to now' }).click();
  await expect(heads).toHaveText(['All 34 points proven', 'All 34 points proven']);
});

test('with 500 tickets and 50,000 events on a phone four times slower Home moves with the finger', async ({ browser }) => {
  test.setTimeout(120_000);
  api.course.shop = long(50_000, 500, NOW);
  const context = await browser.newContext({ hasTouch: true, isMobile: true, deviceScaleFactor: 3, viewport: { width: 390, height: 844 }, timezoneId: 'Asia/Muscat', locale: 'en-GB' });
  const page = await context.newPage(), speed = await speedOf(page);
  await speed.cdp.send('Emulation.setCPUThrottlingRate', { rate: 4 });
  await open(page);
  await expect(hero(page).getByRole('heading')).toContainText('points proven', { timeout: 20_000 });
  const drag = await speed.finger(hero(page).getByRole('img'));
  await context.close();
  console.log(`MEASURED ${JSON.stringify({ home_with_the_chart: drag })}`);
  expect(drag.pieces, 'the work while the point moves').toBeLessThan(6 * WORK); // 3 to 5.1, and rarely 5.7 with more heavy pages beside it than processors; 6.4 to 9.8 with a chart that is there a second time
  expect(drag.longer, 'the time for a picture then').toBeLessThan(2.5 * WORK); // 1 to 2; a chart that is drawn anew with each answer has 3
});
