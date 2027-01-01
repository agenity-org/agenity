// Home as a scrum master shows it (docs/adr/0066): every number beside its whole, the first plan and the new one, and every switch changes what one sees.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { NOW, fills, finished, reader } from './numbers';
import { small } from './courses';
import { bar, content } from './page';

let api: StandIn;
let pageErrors: string[];
test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  works('reader', 'contract', 'website', 'notes');
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});
function works(...teams: string[]) {
  api.sessions = teams.map((team, i) => agent(['ann', 'bob', 'cat', 'dan'][i], { team, repo_url: `https://github.com/example/${team}`, plan: { goal: 'It works' } }));
  fills(api, teams);
}
async function open(page: Page, at = '/app/', theme = 'light', wait = true) {
  await page.clock.setFixedTime(NOW);
  await page.addInitScript((t) => { if (window !== top) return; localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(api.url + at);
  await expect(bar(page)).toBeVisible();
  if (wait) await expect(page.getByTestId('numbers')).toBeVisible();
}
const row = (page: Page, name: string) => page.locator(`[data-testid="project-row"][data-project="${name}"]`);
const band = (page: Page) => page.getByTestId('band');
const pick = (page: Page, name: string) => page.locator('#content').getByText(name, { exact: true }).click();
const ONE = '/app/?project=reader#/home/progress';
/** What agents told since the last visit, of one project and above all of them. */
function told() {
  const ago = (hours: number) => new Date(NOW - hours * 36e5).toISOString(), by = 'ann', team = 'reader';
  const news = [
    { id: 'p1', kind: 'problem', by, team, text: 'The recorder of the phone answers no more', at: ago(1), ticket: { number: 91, title: 'Sound', url: 'https://github.com/example/reader/issues/91' } },
    { id: 'p2', kind: 'problem', by, team, text: 'The store has refused the new version: it wants a picture of each size of a screen, and there is none for the small ones yet', at: ago(3) },
    { id: 'p3', kind: 'problem', by, team, text: 'A test on Safari fails', at: ago(5) }, { id: 'p4', kind: 'problem', by, team, text: 'The certificate ends in a week', at: ago(4.5) },
    { id: 'd1', kind: 'decision', by, team, text: 'The bar at the top stays while one reads', at: ago(2) },
    { id: 'f1', kind: 'finished', by, team, text: 'The new version is in the store for testers', at: ago(4) },
  ];
  api.home.reader = { news, since: ago(5), waited: [{ day: '2027-01-12', asked: 3, hours: 3.5 }, { day: '2027-01-13', asked: 1, hours: 0 }] };
  api.home[''] = { ...api.home.reader };
}

for (const theme of ['light', 'dark']) for (const [width, height] of [[390, 844], [720, 1000], [1440, 900]]) {
  for (const [name, at, seen] of [['all', '/app/#/home/progress', 'portfolio'], ['one', ONE, 'one-project'], ['quality', '/app/#/home/quality', 'shapes'], ['cost', '/app/#/home/cost', 'speed']] as const) {
    test(`it can be read, ${name}, ${width}, ${theme}`, async ({ page }, info) => {
      await page.setViewportSize({ width, height });
      told();
      await open(page, at, theme);
      await expect(page.getByTestId(seen)).toBeVisible();
      if (['all', 'one'].includes(name)) await expect(page.getByTestId('home-wrong')).toHaveCount(4);
      if (process.env.PICTURES) {
        await page.screenshot({ path: info.outputPath(`${name}-${width}-${theme}.png`) });
        await page.setViewportSize({ width, height: name === 'one' ? 3400 : 2200 });
        await page.screenshot({ path: info.outputPath(`${name}-whole-${width}-${theme}.png`) });
        await page.setViewportSize({ width, height });
      }
      expect(await page.evaluate(() => document.documentElement.scrollWidth), 'nothing sticks out').toBeLessThanOrEqual(width);
      expect(await page.locator('#content').evaluate((e) => [...e.querySelectorAll('*')].filter((x) => { const r = x.getBoundingClientRect(); return r.width && r.right > innerWidth + 1 && !x.closest('.heard, svg, [data-testid="tabs"]') && getComputedStyle(x).position !== 'absolute'; }).map((x) => x.outerHTML.slice(0, 90)))).toEqual([]);
      expect(await paleTexts(page, '[data-testid="numbers"]')).toEqual([]);
      const small = await page.getByTestId('numbers').evaluate((e) => [...e.querySelectorAll('a, button, label, summary')].filter((x) => { const r = x.getBoundingClientRect(); return r.height > 0 && r.height < 43.5; }).map((x) => x.outerHTML.slice(0, 80)));
      expect(small, 'all of it can be hit with a finger').toEqual([]);
    });
  }
}

test('all projects stand beside each other, each number beside its whole', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await open(page);
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('How the work stands');
  const contract = row(page, 'contract');
  await expect(contract).toContainText('288 points');
  await expect(contract).toContainText('122 of 410');
  await expect(contract).toContainText('29%');
  await expect(contract).toContainText('4 done');
  await expect(contract).toContainText('9 came in');
  await expect(contract, 'more comes in than is done, and it says so').toContainText('No end at this pace');
  await expect(row(page, 'website')).toContainText('8 of 19');
  await expect(row(page, 'website')).toContainText('1 day before the first plan');
  await expect(row(page, 'reader')).toContainText('3 days after the new plan');
  await expect(row(page, 'notes')).toContainText('7 tickets');
  await expect(page.getByTestId('portfolio').getByRole('row')).toHaveCount(6);
  await expect(page.getByRole('main').getByText('One project is not in the last line')).toBeVisible();
  await contract.getByRole('link').click();
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('contract');
  await expect(page).toHaveURL(/project=contract/);
});

test('it is a table for who hears it, also where it does not look like one', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await open(page);
  const table = page.getByRole('table', { name: 'All projects and how far they are' });
  await expect(table.getByRole('columnheader')).toHaveCount(6);
  await expect(table.getByRole('row').nth(1).getByRole('cell')).toHaveCount(5);
  await expect(table.getByRole('img', { name: /^From \d+ points on .* to 288$/ })).toHaveCount(1);
});

test('whoever is here for the first time is not told of a last visit', async ({ page }) => {
  api.of.plan.top = { first_visit: true };
  await open(page, ONE);
  await expect(band(page)).toContainText('Last day');
  await expect(band(page)).not.toContainText('Last visit');
});

test('whoever chooses since when they look sees other numbers, another part of the picture and another list', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 1200 });
  await open(page, ONE);
  const says: string[] = [], wide: number[] = [], list: number[] = [];
  for (const name of ['Last visit', 'Today', '7 days']) {
    await pick(page, name);
    says.push(await band(page).getByRole('paragraph').first().innerText());
    wide.push((await page.getByTestId('burn-span').boundingBox())!.width);
    list.push(Number((await page.getByTestId('finished').getByRole('heading').innerText()).match(/(\d+) ticket/)![1]));
  }
  const { visit, today, week } = reader.moved, as = (m: any) => new RegExp(`${m.done} points done\\D+${m.came} came in\\D+${-m.left} fewer left`, 's');
  expect(new Set([visit.done, today.done, week.done]).size).toBe(3);
  expect(says[0]).toMatch(as(visit));
  expect(says[0]).toContain('since your last visit');
  expect(says[1]).toMatch(as(today));
  expect(says[2]).toMatch(as(week));
  await expect(band(page), 'and they add up').toContainText('3 points went out with a ticket that was dropped or set aside. Other sizes made it 2 more.');
  expect(new Set(list).size).toBe(3);
  expect(wide[2]).toBeGreaterThan(wide[0]);
  await page.reload();
  await expect(band(page).getByRole('radio', { name: '7 days' }), 'it is in the address').toBeChecked();
  await band(page).getByRole('radio', { name: '7 days' }).press('ArrowLeft');
  await expect(band(page), 'the keys do the same').toContainText(`${today.done} points done`);
});

test('the burn-down goes up when one wants it to', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await open(page, ONE);
  const hero = page.getByTestId('hero'), left = await hero.locator('svg .line').first().getAttribute('d');
  await expect(hero.getByRole('img', { name: /^Burn-down since/ })).toBeVisible();
  await pick(page, 'Burn-up');
  await expect(hero.getByRole('img', { name: /^Burn-up since .* proven, \S+ left of/ })).toBeVisible();
  expect(await hero.locator('svg .line').first().getAttribute('d')).not.toBe(left);
  await expect(hero.getByRole('listitem').filter({ hasText: 'all there is to do' })).toBeVisible();
  await expect(page).toHaveURL(/chart=up/);
});

test('the first plan, the new one and how it goes on are three lines with their dates', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await open(page, ONE);
  const hero = page.getByTestId('hero');
  await expect(page.getByTestId('verdict')).toHaveText('3 days after the new plan');
  for (const [what, plan] of [['first plan', 'first'], ['new plan', 'new']]) {
    await expect(hero.getByRole('listitem').filter({ hasText: what })).toContainText(/\d+ \w{3}$/);
    await expect(hero.locator(`path.plan.${plan}`)).toHaveCount(1);
  }
  await expect(hero.getByRole('listitem').filter({ hasText: 'likely done' })).toContainText(/\d+ \w{3}$/);
  await expect(page.getByTestId('came')).toContainText('92 points');
  await expect(page.getByTestId('came')).toContainText('Bugs');
  await expect(page.getByTestId('sprint')).toContainText('8 behind');
  await expect(page.getByTestId('sprint')).toContainText('13 of 39 points proven. At an even pace it would be 21 now.');
  await expect(page.getByTestId('velocity')).toContainText('The plan needs 11.2 points a sprint. That is more than it brings now.');
  await expect(page.getByTestId('shrinks')).toContainText('Yes');
  api.of.plan.projects.reader.plans.push({ nr: 3, state: 'asked', at: new Date(NOW).toISOString(), of: 1, left: 1, tickets: 1, ends: new Date(NOW).toISOString() });
  await page.reload();
  await expect(hero).toContainText('A new one waits for your yes.');
  await hero.getByRole('link', { name: 'See it in the Inbox' }).click();
  await expect(page).toHaveURL(/#\/inbox/);
});

test('the velocity: the line of the mean is where a sprint of that size would end, and few of them reach from the first to the last', async ({ page }) => {
  await open(page, ONE);
  const box = (at: string) => page.getByTestId('velocity').locator(at).evaluateAll((all) => all.map((x) => { const b = x.getBoundingClientRect(); return { top: b.top, right: b.right, bottom: b.bottom }; }));
  const [mean] = await box('.mean'), bars = await box('.row i'); // 6 9 8 11 7 10 12 9, and 9 is what they bring
  expect(bars).toHaveLength(8);
  expect(Math.abs(mean.top - bars[1].top), 'the bar of nine ends at the line').toBeLessThanOrEqual(2.5);
  await open(page, '/app/?project=contract#/home/progress');
  const [field] = await box('.field'), last = (await box('.row')).at(-1)!;
  expect(field.right - last.right, 'the last one stands over "The last sprint"').toBeLessThanOrEqual(2);
});

test('where more comes in than is done it says that there is no end, and why', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  api.course.contract = { ...api.course.reader, when: { at: new Date(NOW).toISOString(), no: 'grows' } } as any;
  await open(page, '/app/?project=contract#/home/progress');
  await expect(page.getByTestId('verdict')).toHaveText('No date');
  await expect(page.getByTestId('grows-says')).toHaveText('In the last 7 days 96 points came in and 38 were done, so the backlog does not shrink. At this pace the work does not end.');
  await expect(page.getByTestId('grows')).toBeVisible();
  await expect(page.getByTestId('hero').getByText('likely done')).toHaveCount(0);
  await expect(page.getByTestId('shrinks')).toContainText('No');
});

test('what was finished stands below, a few of them, and more in the same place', async ({ page }) => {
  await open(page, ONE);
  await pick(page, '7 days');
  const list = page.getByTestId('finished');
  await expect(list.getByRole('listitem')).toHaveCount(6);
  await list.getByRole('button', { name: 'Show 24 more' }).click();
  await expect(list.getByRole('listitem')).toHaveCount(30);
  await list.getByRole('link', { name: /Fast search over papers/ }).first().click();
  await expect(page).toHaveURL(/#\/ticket\/900/);
});

test('an earlier moment says how it was then, and has no last visit', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  api.of.plan.then = () => ({ projects: { reader: { moved: { today: { done: 4, came: 1, out: 0, sized: 0, left: -3, tickets: 1 }, week: { done: 50, came: 2, out: 0, sized: 0, left: -48, tickets: 1 } }, sprint: undefined } } });
  await open(page, `/app/?project=reader&at=${new Date(NOW - 20 * 864e5).toISOString()}#/home/progress`);
  await expect(band(page)).toContainText('4 points done');
  await expect(band(page)).toContainText('on that day');
  await expect(band(page).getByRole('radio')).toHaveCount(2);
  await pick(page, '7 days');
  await expect(band(page), 'it can be switched in the past too').toContainText('50 points done');
  await expect(page.getByTestId('sprint')).toContainText('No sprint with a promise runs now.');
});

test.describe('under trouble', () => {
  test('without an answer it says so and asks again', async ({ page }) => {
    api.of.plan.fails = 503;
    await open(page, '/app/', 'light', false);
    await expect(page.getByText('The numbers cannot be shown now')).toBeVisible();
    api.of.plan.fails = 0;
    await page.locator('#content').getByRole('button', { name: /again/i }).click();
    await expect(page.getByTestId('portfolio')).toBeVisible();
  });

  test('an answer after five seconds is waited for in words, and what was known stands at once the next time', async ({ page }) => {
    api.of.plan.late = 5000;
    await page.addInitScript(() => { if (window === top) { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', 'light'); } });
    await page.goto(api.url + '/app/');
    await expect(page.locator('#content').getByText(/how the work stands/).first()).toBeVisible();
    await expect(page.getByTestId('portfolio')).toBeVisible({ timeout: 9000 });
  });

  test('a project without a ticket says that, and one with a single ticket has all of its numbers', async ({ page }) => {
    works('reader');
    api.of.plan.projects = {};
    api.of.plan.top = {};
    api.course.reader = undefined as any;
    await open(page, ONE);
    await expect(page.locator('#content')).toContainText(/no ticket/i);
    for (const nothing of ['band', 'sprint', 'velocity', 'shrinks', 'came', 'finished']) await expect(page.getByTestId(nothing), 'one sentence says it').toHaveCount(0);
    await expect(page.locator('#content').getByRole('link', { name: 'Connectors' }), 'there it gets its Git server').toBeVisible();
    api.course.reader = { ...small(NOW - 7_200_000, [[0, 'ticket.created', 1, 'ready', 1, false]]) } as any;
    await page.reload();
    await expect(page.locator('#content')).toContainText('1 of 1 ticket left');
    await expect(page.getByTestId('one-project')).toBeVisible();
  });

  test('what the Git server has not told is no zero', async ({ page }) => {
    works('reader');
    api.of.plan.projects.reader = { name: 'reader', unit: 'points', trouble: 'unread' } as any;
    api.course.reader = { repo: 'https://git.example/a/reader', server: 'Gitea', error: 'Gitea does not answer. Try again in a few minutes.', cards: [], course: { at: [], lines: {}, ways: [] } } as any;
    await open(page, ONE);
    await expect(page.getByTestId('one-project')).toContainText('The tickets cannot be read now');
    await expect(page.locator('#content')).not.toContainText(/No tickets yet|0 of 0|0%/);
    await expect(page.getByTestId('band')).toHaveCount(0);
  });

  test('a young project has no tall empty panels, and says once that there is no date', async ({ page }) => {
    const p = api.of.plan.projects.reader as any;
    Object.assign(p, { sprint: undefined, velocity: { hours: 168, last: [], mean: 0 }, end: { is: 'early' }, moved: { ...p.moved, week: { ...p.moved.week, done: 0, came: 8, left: 8 } }, plans: [], came: undefined, first_plan: { is: 'few', tickets: 3, sized: 1, need: 5 } });
    api.course.reader = { ...small(NOW - 7_200_000, [[0, 'ticket.created', 1, 'ready', 1, false]]), when: { no: 'early', at: new Date(NOW).toISOString(), day: 24, hours: 2, need: 3, done: 0 } } as any;
    await page.setViewportSize({ width: 1440, height: 900 });
    await open(page, ONE);
    const box = async (id: string) => (await page.getByTestId(id).boundingBox())!, burn = (await page.locator('.large').boundingBox())!;
    for (const id of ['sprint', 'velocity', 'came']) {
      const b = await box(id);
      expect(b.x, `${id} stands beside the burn-down`).toBeGreaterThan(burn.x + burn.width);
      expect(b.height, `${id} has one sentence`).toBeLessThan(170);
    }
    expect((await page.getByTestId('one-project').innerText()).match(/No date yet/g) ?? []).toHaveLength(1);
    await expect(page.getByTestId('shrinks'), 'that its first tickets came in is no alarm').toContainText('Too early to say');
  });

  test('a project that is not there any more leads back to all of them', async ({ page }) => {
    await open(page, '/app/?project=gone#/home/progress');
    await expect(page.getByTestId('portfolio')).toBeVisible();
  });

  test('a very long name and a very long title stay in their place', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    const long = 'a-project-with-a-name-that-nobody-would-want-to-read-to-its-end-on-a-phone';
    works(long, 'website');
    api.of.plan.projects[long] = { ...api.of.plan.projects.website, name: long };
    await open(page);
    expect(await page.evaluate(() => document.querySelector('.page')!.scrollWidth)).toBeLessThanOrEqual(390);
    api.of.plan.top.finished = finished(3).map((f) => ({ ...f, title: `${long} ${long} ${long}` }));
    await row(page, long).getByRole('link').click();
    await pick(page, '7 days');
    await expect(page.getByTestId('finished')).toContainText(long);
    expect(await page.evaluate(() => document.querySelector('.page')!.scrollWidth)).toBeLessThanOrEqual(390);
  });

  test('a page with 300 finished tickets and 455 on its course is there as fast as one with six', async ({ page }) => {
    const takes = async () => { const from = Date.now(); await page.reload(); await expect(page.getByTestId('finished')).toBeVisible(); return Date.now() - from; };
    api.of.plan.top.finished = finished(6);
    await open(page, ONE);
    const few = Math.min(await takes(), await takes());
    api.of.plan.top.finished = finished(300);
    api.of.plan.top.many = { visit: 3, today: 5, week: 420 };
    const much = Math.min(await takes(), await takes());
    expect(much, `with six: ${few} ms`).toBeLessThan(few * 2 + 150);
    await pick(page, '7 days');
    await expect(page.getByTestId('finished').getByRole('heading')).toContainText('420 tickets');
  });
});

test('Quality shows the shape of every project, and leads to the one that says why', async ({ page }) => {
  await open(page, '/app/#/home/quality');
  const shapes = page.getByTestId('shapes');
  await expect(shapes.getByTestId('spider')).toHaveCount(3);
  await expect(shapes.getByRole('listitem').filter({ hasText: 'Security: 100' })).toHaveCount(1);
  await expect(shapes.getByRole('region', { name: 'notes' })).toContainText('Too little has happened');
  await shapes.getByRole('link', { name: 'reader' }).click();
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('reader');
});

test('Speed and cost says how fast, what a point took, how long each kind takes and whose subscription worked', async ({ page }) => {
  await open(page, '/app/#/home/cost');
  await expect(page.getByTestId('velocity')).toContainText('9 a sprint');
  await expect(page.getByTestId('velocity')).toContainText('1.5 a day');
  await expect(page.getByTestId('price')).toContainText(/reader.*400/s);
  await expect(page.getByTestId('took')).toContainText(/Research.*too few yet/s);
  await expect(page.getByTestId('whose')).toContainText('Claude, of Ada');
  await expect(page.getByTestId('whose')).toContainText('One that is not here any more');
  await expect(page.getByTestId('whose')).toContainText('Before Agenity noted whose it was');
  expect(await content(page).count()).toBeGreaterThan(0);
});
