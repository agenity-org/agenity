// The chart of a project as the head of the first page (docs/adr/0034 and 0037): how far it is, and right under it what waits for the person.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { courseOf, datedOf, long, nowOf } from './courses';
import { paleTexts } from './contrast';
import { bar, go } from './page';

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
const home = (page: Page) => page.getByTestId('home');
const hero = (page: Page) => home(page).getByTestId('hero');
const slider = (page: Page) => page.getByRole('slider', { name: 'Go to a moment of the project' });
const says = (page: Page) => page.getByTestId('home-says');

for (const theme of ['light', 'dark']) for (const [width, height] of [[390, 844], [720, 1000], [1360, 860]]) {
  test(`the chart is the head of Home, and what waits stands in sight under it, ${width}, ${theme}`, async ({ page }, info) => {
    await page.setViewportSize({ width, height });
    await open(page, theme);
    await expect(hero(page).getByRole('heading')).toHaveText('All 34 points proven');
    await expect(says(page), 'it is said once').toHaveCount(0);
    const question = home(page).getByTestId('question'), foot = width < 960 ? (await bar(page).boundingBox())!.y : height;
    const text = (await question.getByRole('heading').boundingBox())!;
    expect(text.y + text.height, 'one reads the question without scrolling').toBeLessThanOrEqual(foot);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    expect(await paleTexts(page, '[data-testid="home"]')).toEqual([]);
    await page.screenshot({ path: info.outputPath(`home-chart-${width}-${theme}.png`) });
    // On a phone what has no name in the bar is one tap away.
    if (width < 960) {
      await home(page).getByRole('link', { name: 'How far it is' }).click();
      await expect(page).toHaveURL(/project=shop#\/state$/);
      await go(page, 'Home');
      await home(page).getByRole('link', { name: 'More' }).click();
      await expect(page).toHaveURL(/#\/more$/);
    }
  });
}

test('who drags the point takes all of Home with it, and the chart is not drawn anew for that', async ({ page }) => {
  api.homeThen = (at) => ({ says: `It was ${new Date(at).toISOString()}.`, work: [{ name: 'ann', team: 'shop', ticket: { number: 9, title: `Seen at ${new Date(at).toISOString()}` } }], at_work: 1 });
  await open(page);
  await expect(hero(page).getByRole('heading')).toHaveText('All 34 points proven');
  await hero(page).evaluate((e) => { (e as any).same = true; });
  const course = courseOf('shop').course, at = (course.from + course.at.slice(0, 41).reduce((a: number, b: number) => a + b, 0)) * 1000;
  await slider(page).fill(String(at));
  await expect(page.getByTestId('past')).toBeVisible();
  await expect(hero(page).getByRole('heading')).not.toHaveText('All 34 points proven');
  await expect(home(page).getByTestId('home-does')).toContainText(/Seen at 20/);
  await expect(home(page).getByTestId('question')).toHaveCount(0);
  await page.getByTestId('past').getByRole('button', { name: 'Back to now' }).click();
  await expect(home(page).getByTestId('question')).toBeVisible();
  await expect(hero(page).getByRole('heading')).toHaveText('All 34 points proven');
  expect(await hero(page).evaluate((e) => (e as any).same), 'the same chart all the time').toBe(true);
});

for (const [width, height] of [[390, 844], [1360, 860]]) test(`Home and State say the same of a project at the same moment, ${width}`, async ({ page }) => {
  const { now, answer } = datedOf('shop', -1), course = answer.course; // with a likely and a safe date for its end
  api.course.shop = answer;
  api.homeThen = () => ({ says: 'It was so.' });
  await page.setViewportSize({ width, height });
  await page.clock.setFixedTime(now);
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  const at = (part: number) => new Date((course.from + course.at.slice(0, Math.floor(course.at.length * part)).reduce((a: number, b: number) => a + b, 0)) * 1000).toISOString();
  const said = new Set<string>();
  for (const moment of ['', at(0.25), at(0.6), new Date((course.from - 3600) * 1000).toISOString()]) {
    const of = async (place: string) => {
      await page.goto(`${api.url}/app/?project=shop${moment && `&at=${encodeURIComponent(moment)}`}#/${place}`);
      await page.reload(); // only what stands behind the # is another one
      const hero = page.locator('#content').getByTestId('hero');
      await expect(hero.getByRole('heading')).toBeVisible();
      await expect(slider(page)).toBeVisible();
      await page.evaluate(() => document.fonts.ready);
      return hero.evaluate((e) => ({ words: (e as HTMLElement).innerText.replace(/\s+/g, ' ').trim(), moment: e.querySelector('[role=slider], input[type=range]')!.getAttribute('aria-valuetext'), drawn: [...e.querySelectorAll('svg path')].map((p) => p.getAttribute('d')) }));
    };
    const [home, state] = [await of(''), await of('state')];
    expect(home, moment || 'now').toEqual(state);
    expect(home.drawn.length).toBeGreaterThan(2);
    if (!moment) expect(home.words).toMatch(/[Ll]ikely/);
    said.add(home.words);
  }
  expect(said.size, 'and each moment says its own').toBe(4);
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

test('without a ticket, and above several projects, the sentence says how it stands', async ({ page }) => {
  api.home.shop = { says: 'There is no ticket yet.', lead: 'ann' };
  api.course.shop = { cards: [], course: { at: [], lines: {}, ways: [] } };
  await open(page);
  await expect(says(page)).toHaveText('There is no ticket yet.');
  await expect(hero(page)).toHaveCount(0);
  // The first ticket comes, and with it the chart.
  api.course.shop = courseOf('shop');
  api.courseNews();
  await expect(hero(page).getByRole('heading')).toHaveText('All 34 points proven');

  api.sessions.push(agent('cem', { team: 'blog', plan: { goal: 'y' } }));
  api.home[''] = { says: 'Your 2 projects go on.' };
  await page.reload();
  await expect(says(page)).toHaveText('Your 2 projects go on.');
  await expect(hero(page)).toHaveCount(0);
  await page.getByTestId('home-project').filter({ hasText: 'shop' }).click();
  await expect(hero(page).getByRole('heading')).toHaveText('All 34 points proven');
  await expect(page).toHaveURL(/project=shop/);
});

test('with 500 tickets and 50,000 events on a phone four times slower Home moves with the finger', async ({ browser }) => {
  test.setTimeout(120_000);
  api.course.shop = long(50_000, 500, NOW);
  const context = await browser.newContext({ hasTouch: true, isMobile: true, deviceScaleFactor: 3, viewport: { width: 390, height: 844 }, timezoneId: 'Asia/Muscat', locale: 'en-GB' });
  const page = await context.newPage(), cdp = await context.newCDPSession(page);
  await cdp.send('Emulation.setCPUThrottlingRate', { rate: 4 });
  await open(page);
  await expect(hero(page).getByRole('heading')).toContainText('points proven', { timeout: 20_000 });
  const box = (await hero(page).getByRole('img').boundingBox())!, y = box.y + box.height / 2;
  const pictures = page.evaluate(() => new Promise<number[]>((done) => { const all: number[] = []; let before = performance.now(); const tick = (t: number) => { all.push(t - before); before = t; if (all.length < 240) requestAnimationFrame(tick); else done(all.slice(5)); }; requestAnimationFrame(tick); }));
  const touch = (type: string, x: number) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y }] } as any);
  await touch('touchStart', box.x + 260);
  let on = true, n = 0;
  const moves = (async () => { while (on) { n++; await touch('touchMove', box.x + 150 + 110 * Math.cos(n / 25)); } await touch('touchEnd', 0); })();
  const all = await pictures;
  on = false;
  await moves;
  await context.close();
  all.sort((a, b) => a - b);
  const second = Math.round((1000 * all.length) / all.reduce((a, b) => a + b, 0));
  console.log(`MEASURED ${JSON.stringify({ home_with_the_chart: second, slowest_of_20: Math.round(all[Math.floor(all.length * 0.95)]) })}`);
  expect(second, 'pictures in a second').toBeGreaterThan(30); // 62 where it was measured; a chart that is drawn anew with each answer has 20
});

// Above all projects each has the line of its own picture, in small.
for (const [wide, theme] of [[390, 'light'], [390, 'dark'], [720, 'light'], [1360, 'light'], [1360, 'dark']] as const)
  test(`all projects: each has a small line, ${wide} wide, ${theme}`, async ({ page }, info) => {
    await page.setViewportSize({ width: wide, height: 900 });
    api.sessions = [agent('ann', { team: 'shop', plan: { goal: 'A shop' } }), agent('cem', { team: 'blog', plan: { goal: 'A blog' } }), agent('dee', { team: 'a-very-long-name-of-a-project-that-somebody-gave', plan: { goal: 'y' } })];
    Object.assign(api.home, {
      '': { says: 'One agent is at work in your 3 projects, and one question waits for you. Nobody works on 2 tickets that are in work.' },
      shop: { lead: 'ann', says: '25 of 35 points are proven, and one agent is at work. Nobody works on 2 tickets that are in work.', work: [{ name: 'ann', team: 'shop', lead: true, model: 'Opus 5.5', ticket: { number: 9, title: 'The list of cakes' }, step: 'I ask the baker which cakes there are on Sunday.', at: new Date().toISOString() }], left: [5, 20, 30, 28, 28, 20, 14, 10] },
      blog: { lead: 'cem', says: 'There is no ticket yet, and nobody is at work now.' },
      'a-very-long-name-of-a-project-that-somebody-gave': { lead: 'dee', says: 'Finished: all 12 points are proven.', left: [12, 12, 12, 6, 6, 3, 0, 0] },
    });
    await open(page, theme);
    const rows = home(page).locator('section.projects').getByRole('listitem');
    await expect(rows).toHaveCount(3);
    const drawn = await rows.evaluateAll((all) => all.map((li) => {
      const svg = li.querySelector('.tail svg'), row = li.getBoundingClientRect(), words = li.querySelector('.words')!.getBoundingClientRect();
      const line = svg?.querySelector<SVGPathElement>('.line'), box = svg?.getBoundingClientRect();
      return { name: li.querySelector('b')!.textContent, words: words.width, inside: !box || (box.left >= words.right && box.right <= row.right + 1), at: line ? [0, 1].map((part) => Math.round(line.getPointAtLength(line.getTotalLength() * part).y)) : null, hidden: svg?.getAttribute('aria-hidden') };
    }));
    const of = (name: string) => drawn.find((d) => d.name!.startsWith(name))!;
    expect(of('blog').at, 'a project without tickets has no line').toBeNull();
    expect(of('shop').at, 'it begins at 5 of 30, which was the most, and ends at 10').toEqual([22, 19]);
    expect(of('a-very').at, 'and what is finished ends on the floor').toEqual([4, 26]);
    for (const d of drawn) { expect(d.inside, d.name!).toBe(true); expect(d.words, d.name!).toBeGreaterThan(130); }
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await rows.first().scrollIntoViewIfNeeded();
    await page.screenshot({ path: info.outputPath('all.png'), fullPage: true });
  });
