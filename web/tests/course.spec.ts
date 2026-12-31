// How far a project is, and going back in time with all of the page (docs/adr/0037).
import { test, expect, type Locator, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { countedOf, courseOf, datedOf, lastOf, long, nowOf, partsOfShop, small, type Counted } from './courses';
import { paleTexts } from './contrast';
import { bar, place, show } from './page';
import { ticksOfTime } from '../src/lib/time.js';
import { daysAt, drawing, last, linesAt, momentAt, tallyAt, thinned, ticketsAt, unpack } from '../src/lib/course.js';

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

const NOW = nowOf('shop');
const at = (day: number, h: number, m = 0) => Date.UTC(2027, 0, day, h - 4, m); // by the clock in Muscat

function project(answer: any) {
  const repo_url = 'https://github.com/example/app';
  api.sessions = [agent('lead', { team: 'shop', repo_url, plan: { goal: 'A shop' } })];
  api.raci.shop = { team: 'shop', lead: 'lead', goal: 'Build the shop.', who: [{ name: 'person' }, { name: 'lead', program: 'claude-code', leads: true }], rows: [] };
  api.progress.shop = { repo: repo_url, server: 'GitHub', tickets: [], agents: [] };
  api.course.shop = answer;
}
async function open(page: Page, { theme = 'light', now = NOW, to = '' } = {}) {
  await page.clock.setFixedTime(now);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}#agents`);
  await expect(bar(page)).toBeVisible();
  await show(page, 'State');
}
/** As somebody who got the address of a moment. */
async function openAt(page: Page, t: number) { const url = new URL(page.url()); url.searchParams.set('at', new Date(t).toISOString()); await page.goto(url.href); }
const hero = (page: Page) => page.getByTestId('hero');
const slider = (page: Page) => page.getByRole('slider', { name: 'Go to a moment of the project' });
const title = (page: Page) => hero(page).getByRole('heading');
const pastBar = (page: Page) => page.getByTestId('past');
const go = (page: Page, t: number) => slider(page).fill(String(t));

/** What a page says of a moment, against what Fold counted. */
const PLACES = ['wishes', 'ready', 'work', 'review', 'built', 'proven', 'parked'];
function missteps(moments: Counted[], look: (t: number) => { lines: any; tickets: any[] }) {
  return moments.filter((m) => {
    const { lines, tickets } = look(m.at);
    const where = Object.fromEntries(PLACES.map((p) => { const there = tickets.filter((t) => t.place === p); return [p, [there.length, there.reduce((n, t) => n + t.points, 0), there.reduce((n, t) => n + t.number, 0)]]; }).filter(([, [n]]: any) => n));
    return JSON.stringify(Object.entries(m.lines).sort()) !== JSON.stringify(Object.entries(lines).sort()) || JSON.stringify(Object.entries(m.where).sort()) !== JSON.stringify(Object.entries(where).sort());
  }).length;
}

for (const name of ['shop', 'year'] as const) {
  test(`200 moments of a project are as Fold counted them (${name})`, () => {
    const course = unpack(courseOf(name)), moments = countedOf(name);
    expect(moments).toHaveLength(200);
    const looks = (i: number) => ({ lines: linesAt(course, i), tickets: ticketsAt(course, i) });
    expect(missteps(moments, (t) => looks(momentAt(course, t)))).toBe(0);
    // Pages that would be wrong are found out: one that shows today at each moment, one whose board stays
    // behind its numbers, and one that is a moment late.
    expect(missteps(moments, () => looks(course.many - 1))).toBeGreaterThan(150);
    expect(missteps(moments, (t) => ({ ...looks(momentAt(course, t)), tickets: ticketsAt(course, course.many - 1) }))).toBeGreaterThan(150);
    expect(missteps(moments, (t) => looks(momentAt(course, t) - 1))).toBeGreaterThan(100);
  });
}

/** All that a page can look up in a course. */
const seen = (c: any) => structuredClone({
  at: [...c.at], lines: Object.entries<Float64Array>(c.lines).map(([name, list]) => [name, ...list]).sort(), happened: Array.from(c.at, (_, i) => c.event(i)), tickets: c.tickets, numbers: [...c.byNumber].sort(([a], [b]) => a - b),
  days: c.days, sums: [c.checks, c.cost, c.took].map((t) => [...t.at, 0].map((when: number) => tallyAt(t, when))), said: [c.many, c.error, c.server, c.repo, c.alone],
});

test('a course that came in parts is the same as all of it at once, and what the page had before stays as it was', () => {
  const parts = partsOfShop(), had: any[] = [], were: any[] = [];
  expect(parts.filter((p) => p.after).length).toBeGreaterThan(8);
  for (const part of parts) { had.push(unpack(part, had.at(-1))); were.push(seen(had.at(-1))); }
  expect(were.at(-1)).toEqual(seen(unpack({ ...courseOf('shop'), models: {} })));
  had.forEach((c, i) => expect(seen(c), `the course ${i} after the others`).toEqual(were[i]));
  parts.forEach((part, i) => expect(seen(unpack(part, had[i - 1])), `the course ${i} once more`).toEqual(were[i]));
  const c = had.at(-1), nothing = { ...parts.at(-1), after: c.mark, cards: [{ number: 1, title: 'Another title' }], days: c.days.slice(-1), course: { from: 0, at: [], ticket: [], kind: [], by: [], lines: {}, ways: [], begun: [], kinds: [], names: [['', ''], ['', '']], types: [], places: [] }, checks: { names: [], rows: [] }, cost: { names: [], rows: [] }, took: { names: [], rows: [] } };
  const same = unpack(nothing, c), end = c.at[c.many - 1];
  expect(drawing(same, end, 330), 'without a new moment the picture is the same').toBe(drawing(c, end, 330));
  expect([same.byNumber.get(1).title, c.byNumber.get(1).title, same.tickets[1]]).toEqual(['Another title', 'Piece 1', c.tickets[1]]);
  expect(seen(same)).toEqual({ ...were.at(-1), tickets: same.tickets, numbers: [...same.byNumber].sort(([a]: any, [b]: any) => a - b) });
  const steps: Parameters<typeof small>[1] = [[0, 'ticket.created', 1, 'ready', 5], [60, 'work.started', 1, 'work', 5]], one = { ...small(at(10, 9), steps.slice(0, 1)), mark: 'one' }, two = small(at(10, 9), steps) as any;
  two.course.late = [1, 1800]; // it was learned half an hour late
  const late = lastOf(two, 'one');
  late.course.late = [0, 1800];
  expect(seen(unpack(late, unpack(one))).happened).toEqual(seen(unpack(two)).happened);
  expect(unpack(two).event(1)).toMatchObject({ at: at(10, 10), happened: at(10, 9, 30), kind: 'work.started' });
  for (const other of [undefined, null, had[0], { ...c, mark: '' }]) expect(() => unpack(nothing, other)).toThrow(RangeError);
});

test('a day that is not over ends at the moment that is shown', async ({ page }) => {
  project(courseOf('shop'));
  await open(page, { to: `?at=${new Date(at(13, 15)).toISOString()}` });
  await page.getByText('The numbers as a table').click();
  const row = (name: RegExp) => page.getByRole('row', { name }).getByRole('cell');
  await expect(row(/^Tue 12/)).toHaveText(['28', '5', '5', '23', '2']); // counted by hand for its evening, see the method
  await expect(row(/^Wed 13/)).toHaveText(['28', '5', '5', '23', '2']); // in the evening it is 10
  await expect(page.getByRole('row')).toHaveCount(5);
  await page.getByRole('button', { name: 'Back to now' }).click();
  await expect(row(/^Wed 13/)).toHaveText(['28', '10', '5', '18', '3']);
});

for (const [name, wide] of [['shop', 390], ['shop', 1360], ['year', 390], ['year', 1360]] as const)
  test(`a date stands under the middle of its day: ${name}, ${wide} wide`, async ({ page }) => {
    await page.setViewportSize({ width: wide, height: 860 });
    project(courseOf(name));
    await open(page);
    const chart = page.getByRole('group', { name: /The arrow keys/ });
    await expect(chart.locator('[data-date]').last()).toBeVisible();
    const is = await chart.evaluate((el) => {
      const mid = (e: Element) => { const r = e.getBoundingClientRect(); return r.x + r.width / 2; }, dates = [...el.querySelectorAll('[data-date]')];
      return {
        off: dates.map((d) => { const day = el.querySelector(`[data-day="${d.getAttribute('data-date')}"]`); return day ? Math.abs(mid(day) - mid(d)) : 0; }),
        all: [...el.querySelectorAll('[data-value]')].reduce((sum, e) => sum + Number(e.getAttribute('data-value')), 0),
        under: [...el.querySelectorAll('[data-value^="-"]')].length,
        bars: dates.filter((d) => el.querySelector(`[data-day="${d.getAttribute('data-date')}"]`)).length,
        gaps: dates.slice(1).map((d, i) => d.getBoundingClientRect().left - dates[i].getBoundingClientRect().right),
        over: dates.at(-1)!.getBoundingClientRect().right - el.getBoundingClientRect().right,
      };
    });
    expect(is.bars).toBeGreaterThan(0);
    expect(is.all, 'the days add up to what is proven').toBe(unpack(courseOf(name)).lines.proven.at(-1));
    if (name === 'shop') expect(is.under, 'on one day more came back than was proven').toBe(1);
    expect(Math.max(...is.off)).toBeLessThan(1);
    expect(Math.min(...is.gaps)).toBeGreaterThan(4);
    expect(is.over).toBeLessThanOrEqual(0);
    await page.screenshot({ path: test.info().outputPath('charts-days.png') });
  });

for (const wide of [320, 390, 720, 1360])
  test(`the words on the picture lie on no line, ${wide} wide`, async ({ page }, info) => {
    await page.setViewportSize({ width: wide, height: 860 });
    for (const [name, now] of [['shop', NOW], ['shop', at(17, 12)], ['shop', at(16, 18)], ['shop', at(14, 20)], ['year', nowOf('year')]] as const) {
      project(courseOf(name, now));
      await open(page, { now });
      await expect(title(page)).toContainText('proven');
      await page.evaluate(() => document.fonts.ready);
      const lies = await hero(page).getByRole('img').evaluate((svg) => {
        const words = svg.querySelector('text.scope')!.getBoundingClientRect(), box = svg.getBoundingClientRect(), all: string[] = [];
        for (const line of svg.querySelectorAll<SVGPathElement>('path.all, path.line'))
          for (let at = 0; at <= line.getTotalLength(); at += 1) {
            const p = line.getPointAtLength(at), x = p.x + box.left, y = p.y + box.top;
            if (x > words.left && x < words.right && y > words.top + 2 && y < words.bottom - 2) { all.push(`${line.getAttribute('class')} at ${Math.round(p.x)}, ${Math.round(p.y)}`); break; }
          }
        if (words.left < box.left || words.top < box.top - 1) all.push('they stand out of the picture');
        return all;
      });
      expect(lies, `${name}, ${new Date(now).toISOString()}`).toEqual([]);
      if (now === NOW) await page.screenshot({ path: info.outputPath('words.png') });
    }
  });

// A project of which nothing is proven for long: what is left and all there is are one line, and both have words.
const YOUNG = small(at(16, 9), [[0, 'ticket.created', 1, 'ready', 2], [40, 'ticket.created', 2, 'built', 4], [1, 'work.started', 3, 'work', 5], [90, 'proof.passed', 2, 'proven', 4], [20, 'work.started', 1, 'work', 2]]);
for (const wide of [320, 390, 1360])
  test(`no words of the picture lie on others, at no moment, ${wide} wide`, async ({ page }) => {
    await page.setViewportSize({ width: wide, height: 860 });
    for (const [name, course, begin, now] of [['young', YOUNG, at(16, 9), at(16, 13)], ['shop', courseOf('shop'), at(10, 20), NOW], ['year', courseOf('year'), +courseOf('year').course.from * 1000, nowOf('year')]] as const) {
      project(course);
      await open(page, { now });
      await page.evaluate(() => document.fonts.ready);
      for (let n = 1; n < 48; n++) {
        await go(page, Math.round(begin + ((now - begin) * n) / 48));
        await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)))); // what is measured then has its place
        const on = await hero(page).getByRole('img').evaluate((svg) => {
          const all = [...svg.querySelectorAll('text')].map((e) => ({ says: e.textContent, ...e.getBoundingClientRect().toJSON() }));
          return all.flatMap((a, i) => all.slice(i + 1).filter((b) => a.left < b.right - 1 && b.left < a.right - 1 && a.top < b.bottom - 4 && b.top < a.bottom - 4).map((b) => `"${a.says}" and "${b.says}"`));
        });
        expect.soft(on, `${name}, ${n} of 48`).toEqual([]);
      }
    }
  });

test('the axis has dates, however long the project is and whenever it began', () => {
  const HOUR = 3_600_000;
  for (const span of [2, 5, 9, 26, 50, 110, 144, 150, 190, 24 * 12, 24 * 20, 24 * 45, 24 * 100, 24 * 400, 24 * 1500])
    for (let shift = 0; shift < 40; shift++)
      for (const most of [3, 6, 13]) {
        const begin = at(10, 9) + shift * 17.3 * HOUR, end = begin + span * HOUR, all = ticksOfTime(begin, end, most), what = `${span} hours, begun ${new Date(begin).toISOString()}, room for ${most}`;
        expect(all.length, what).toBeLessThanOrEqual(most);
        expect(all.length, what).toBeGreaterThanOrEqual(span >= 24 * 400 || span < 4 ? 1 : 2);
        if (span > 24) expect(all.some((t) => t.says !== 'hour'), what).toBe(true);
        for (const t of all) {
          expect(t.at >= begin && t.at <= end, what).toBe(true);
          const d = new Date(t.at);
          expect([d.getMinutes(), t.says === 'hour' ? 0 : d.getHours(), t.says === 'month' ? d.getDate() : 1], what).toEqual([0, 0, 1]);
        }
      }
});

test('a line with a few points for each pixel is the same line, and is made once', () => {
  const course = unpack(long(50_000, 500, NOW)), end = course.at[course.many - 1], begin = course.at[0], left = course.lines.left as Float64Array;
  const px = Array.from(course.at as Float64Array, (t) => Math.round(((t - begin) / (end - begin)) * 330)), few = thinned(px, left) as [number, number][];
  expect(few.length).toBeLessThan(4 * 331);
  // At each pixel it has the lowest and the highest that there is, and ends as the line ends.
  const reach = (all: [number, number][]) => { const by = new Map<number, [number, number]>(); for (const [at, v] of all) { const r = by.get(at) ?? [v, v]; by.set(at, [Math.min(r[0], v), Math.max(r[1], v)]); } return by; };
  expect(reach(few)).toEqual(reach(px.map((at, i) => [at, left[i]])));
  expect(few.at(-1)).toEqual([330, left[course.many - 1]]);

  const is = drawing(course, end, 330);
  expect(is.left.at(-1)).toEqual([330, left[course.many - 1]]);
  expect(is.most).toBe(Math.max(...course.lines.scope));
  expect(drawing(course, end + 60_000, 330), 'a minute of a long project is no new picture').toBe(is);
  expect(drawing(course, end + (end - begin) / 100, 330)).not.toBe(is);
  expect(drawing(course, end, 331)).not.toBe(is);
  expect(last([1, 3, 3, 7], 3)).toBe(2);
  expect(last([1, 3], 0)).toBe(-1);
});


test('Home says how far it is, and the numbers of now and of each moment are those of Fold', async ({ page }) => {
  project(courseOf('shop'));
  await open(page);
  await expect(title(page)).toHaveText('All 34 points proven');
  await expect(hero(page)).toContainText('Nothing is left.');
  await expect(pastBar(page)).toHaveCount(0);
  for (const m of countedOf('shop').slice(0, 25)) {
    await go(page, m.at);
    await expect(title(page)).toHaveText(`${m.lines.proven === m.lines.scope ? 'All' : `${m.lines.proven} of`} ${m.lines.scope} points proven`);
    await expect(hero(page).getByRole('img')).toContainText(`${m.lines.left} left`);
  }
  await show(page, 'Board'); // the board goes there with it
  const column = (name: string) => page.getByTestId('past-board').getByRole('region', { name, exact: true });
  const course = countedOf('shop');
  for (const m of course.slice(25, 40)) {
    await openAt(page, m.at);
    await expect(pastBar(page)).toBeVisible();
    const many = (p: string) => m.where[p]?.[0] ?? 0;
    await expect(column('Ready').locator('.many')).toHaveText(m.where.ready?.[1] === 1 ? '1 point' : `${m.where.ready?.[1] ?? 0} points`); // as on the board of today
    await expect(column('Wishes').getByRole('article')).toHaveCount(many('wishes'));
    await expect(column('In work').getByRole('article')).toHaveCount(many('work') + many('review'));
    await expect(column('Waits for proof').getByRole('article')).toHaveCount(many('built'));
    await expect(column('Proven').getByRole('article')).toHaveCount(many('proven'));
  }
});

test('the point goes back in time with a hand, and all of the page with it', async ({ page }, info) => {
  project(courseOf('shop', at(17, 12)));
  await open(page, { now: at(17, 12) });
  const now = (await title(page).textContent())!;
  const chart = hero(page).getByRole('img');
  const box = (await chart.boundingBox())!, width = box.width - 116;
  await page.mouse.move(box.x + width - 1, box.y + 80);
  await page.mouse.down();
  for (let i = 1; i <= 20; i++) await page.mouse.move(box.x + width - (i * width) / 40, box.y + 80);
  await expect(title(page)).not.toHaveText(now);
  expect(new URL(page.url()).searchParams.has('at'), 'nothing is written down while it moves').toBe(false);
  expect(await chart.boundingBox(), 'the picture stays where the hand is').toEqual(box);
  await expect(chart).toContainText(/(Mon|Tue|Wed|Thu|Fri|Sat|Sun) 1\d Jan,? \d\d:\d\d/);
  await page.mouse.up();
  await expect(pastBar(page)).toBeVisible();
  await expect(title(page)).not.toHaveText(now);
  expect(new URL(page.url()).searchParams.get('at')).toMatch(/^2027-01-1\dT\d\d:\d\d:\d\dZ$/);
  await expect(pastBar(page)).toContainText('Nothing changes in it.');
  await expect(page.getByTestId('q-still')).toBeVisible();
  await expect(page.getByTestId('raci')).toHaveCount(0); // who does what is only known of now
  const then = await title(page).textContent(), place = page.url();
  await page.screenshot({ path: info.outputPath('past.png') });

  await page.reload(); // the address has the moment
  await expect(title(page)).toHaveText(then!);
  await page.getByRole('button', { name: 'Back to now' }).click();
  await expect(title(page)).toHaveText(now);
  await expect(pastBar(page)).toHaveCount(0);
  expect(new URL(page.url()).searchParams.has('at')).toBe(false);

  await go(page, at(12, 12)); // and the way back of the browser leads to now
  await slider(page).dispatchEvent('change');
  await expect(pastBar(page)).toBeVisible();
  expect(page.url()).not.toBe(place);
  await page.goBack();
  await expect(pastBar(page)).toHaveCount(0);
  await expect(title(page)).toHaveText(now);
});

test('a finger that moves the page up does not go back in time, and one that goes sideways does', async ({ browser }) => {
  project(courseOf('shop'));
  const context = await browser.newContext({ hasTouch: true, isMobile: true, viewport: { width: 390, height: 844 }, timezoneId: 'Asia/Muscat', locale: 'en-GB' });
  const page = await context.newPage();
  await open(page);
  const chart = (await hero(page).getByRole('img').boundingBox())!, cdp = await context.newCDPSession(page);
  const touch = async (type: string, x: number, y: number) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y }] } as any);
  await touch('touchStart', chart.x + 100, chart.y + 120);
  for (let i = 1; i <= 10; i++) await touch('touchMove', chart.x + 100, chart.y + 120 - i * 12);
  await touch('touchEnd', 0, 0);
  await expect(pastBar(page)).toHaveCount(0);
  const again = (await hero(page).getByRole('img').boundingBox())!;
  await touch('touchStart', again.x + 200, again.y + 120);
  for (let i = 1; i <= 10; i++) await touch('touchMove', again.x + 200 - i * 10, again.y + 120);
  await touch('touchEnd', 0, 0);
  await expect(pastBar(page)).toBeVisible();
  await context.close();
});

test('the keyboard goes from one thing that happened to the next', async ({ page }) => {
  project(courseOf('shop'));
  await open(page);
  const course = unpack(courseOf('shop')), end = course.many - 1;
  await slider(page).focus();
  await expect(slider(page)).toHaveAttribute('aria-valuetext', 'Now: 34 of 34 points proven, 0 left');
  const says = async (i: number) => { const l = linesAt(course, i); await expect(slider(page)).toHaveAttribute('aria-valuetext', new RegExp(`: ${l.proven} of ${l.scope} points proven, ${l.left} left$`)); };
  await page.keyboard.press('ArrowLeft');
  await page.keyboard.press('ArrowLeft');
  const before = last(course.at, course.at[end] - 1); // two at the same second are one step
  await says(last(course.at, course.at[before] - 1));
  await page.keyboard.press('ArrowRight');
  await says(before);
  await page.keyboard.press('Home');
  await says(last(course.at, course.at[0]));
  await page.keyboard.press('PageDown');
  await says(last(course.at, course.at[0] + 86_400_000));
  await page.keyboard.press('End');
  await expect(pastBar(page)).toHaveCount(0);
});

test('what happened there has a name and leads to its ticket on the board of that time', async ({ page }) => {
  project(courseOf('shop'));
  await open(page);
  const course = unpack(courseOf('shop')), i = Array.from({ length: course.many }, (_, n) => n).find((n) => course.event(n).kind === 'review.returned')!, e = course.event(i);
  await openAt(page, course.at[i]);
  const what = page.getByTestId('happened');
  await expect(what).toContainText('What happened here');
  await expect(what).toContainText(`“Piece ${e.ticket}” came back from its review`);
  await what.click();
  const card = page.getByTestId('past-board').locator(`[data-ticket="${e.ticket}"]`);
  await expect(card).toBeInViewport();
  await expect(card).toHaveClass(/meant/);
  await expect(card).toContainText('came back once');
  await expect(page.locator('#content [draggable=true]')).toHaveCount(0); // nothing moves there
  await expect(page.getByRole('button', { name: 'Load the tickets again' })).toHaveCount(0);
  await show(page, 'Board'); // the view of that name goes there too
  await expect(page.getByTestId('past-board').getByRole('article')).not.toHaveCount(0);
  await expect(page.locator('#content [draggable=true]')).toHaveCount(0);
  api.sessions[0].team = 'default'; // agents without a project have no course
  await expect(page.getByTestId('past-board')).toContainText('These agents belong to no project');
  await expect(page.locator('#content [draggable=true]')).toHaveCount(0);
  await page.getByRole('button', { name: 'Back to now' }).click();
  await expect(page.getByTestId('board')).toBeVisible();
});

test('the film of the project runs to now, can be stopped, and has twelve pictures for who wants less motion', async ({ page }) => {
  project(courseOf('shop'));
  await open(page);
  const seen = async () => { const all = new Set<string>(); for (let i = 0; i < 12; i++) { all.add((await title(page).textContent())!); await page.waitForTimeout(60); } return all.size; };
  await page.getByRole('button', { name: 'Replay' }).click();
  await page.waitForTimeout(1500);
  expect(await seen()).toBeGreaterThan(1);
  await page.getByRole('button', { name: 'Stop' }).click();
  const stands = await title(page).textContent();
  await page.waitForTimeout(400);
  await expect(title(page)).toHaveText(stands!);
  expect(new URL(page.url()).searchParams.has('at')).toBe(true);

  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.getByRole('button', { name: 'Replay' }).click();
  const texts = new Set<string>(), time = hero(page).locator('text.time');
  for (const until = Date.now() + 11_000; Date.now() < until && await page.getByRole('button', { name: 'Stop' }).count(); ) { texts.add((await time.textContent({ timeout: 300 }).catch(() => '')) || ''); await page.waitForTimeout(80); }
  texts.delete('');
  expect(texts.size).toBeLessThanOrEqual(13);
  expect(texts.size).toBeGreaterThanOrEqual(10);
  await expect(pastBar(page)).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Replay' })).toBeVisible();
});

test('what happens between the first answer and the open stream of events is not lost', async ({ page }) => {
  project(courseOf('shop', at(15, 12)));
  let asked = 0, go = () => {};
  const held = new Promise<void>((r) => (go = r));
  await page.route('**/api/v1/events/stream*', async (route) => { await held; await route.continue(); });
  await page.route('**/api/v1/teams/shop/course*', async (route) => { asked++; await route.continue(); });
  await open(page, { now: at(15, 12) });
  await expect(title(page)).toContainText('points proven');
  const before = await title(page).textContent();
  api.course.shop = { ...courseOf('shop', at(15, 12)), error: 'dial tcp: refused', as_of: new Date(at(15, 11)).toISOString() };
  api.courseNews(); // nobody hears it yet
  expect(asked).toBe(1);
  go();
  await expect(hero(page).getByRole('status')).toContainText('GitHub does not answer now.');
  await expect(title(page)).toHaveText(before!);
});

test('from one place to the next the course is not read again, and news of that time is not lost', async ({ page }) => {
  project(courseOf('shop', at(15, 12)));
  let asked = 0;
  await page.route('**/api/v1/teams/shop/course*', async (route) => { asked++; await route.continue(); });
  await open(page, { now: at(15, 12) });
  await expect(title(page)).toContainText('points proven');
  const before = asked;
  for (const name of ['Board', 'Home', 'Board', 'State']) await place(page, name).click();
  await expect(title(page)).toContainText('points proven');
  expect(asked, 'what is known is enough').toBe(before);
  // Where nobody shows it, news is remembered.
  await place(page, 'Library').click();
  await expect(hero(page)).toHaveCount(0);
  api.course.shop = { ...courseOf('shop', at(15, 12)), error: 'dial tcp: refused', as_of: new Date(at(15, 11)).toISOString() };
  api.courseNews();
  await page.waitForTimeout(600);
  expect(asked, 'nobody looks at it').toBe(before);
  await place(page, 'State').click();
  await expect(hero(page).getByRole('status')).toContainText('GitHub does not answer now.');
});

test('news that comes while an answer is on its way is not lost', async ({ page }) => {
  const away = { ...courseOf('shop', at(15, 12)), error: 'dial tcp: refused', as_of: new Date(at(15, 11)).toISOString() };
  project(courseOf('shop', at(15, 12)));
  let asked = 0, go = () => {}, comes = () => {};
  const held = new Promise<void>((r) => (go = r)), first = new Promise<void>((r) => (comes = r));
  await page.route('**/api/v1/teams/shop/course*', async (route) => {
    if (++asked > 1) return route.continue();
    const old = await route.fetch(); // as it was before the news
    comes();
    await held;
    await route.fulfill({ response: old });
  });
  const opened = open(page, { now: at(15, 12) });
  await first;
  await page.waitForTimeout(300); // the stream is open by now
  api.course.shop = away;
  api.courseNews();
  await page.waitForTimeout(50);
  go();
  await opened;
  await expect(hero(page).getByRole('status')).toContainText('GitHub does not answer now.');
  expect(asked).toBe(2);
});

const iso = (t: number) => new Date(t).toISOString();
for (const [name, when, says] of [
  ['tomorrow', { likely: iso(at(16, 5)), safe: iso(at(18, 22)), held: 17, of: 20 }, 'Likely done tomorrow, 05:00, safely by Monday, 22:00. The safe date held 17 of the last 20 times.'],
  ['today, and none of the earlier dates was wrong', { likely: iso(at(15, 20)), safe: iso(at(16, 1)), held: 9, of: 9 }, 'Likely done today, 20:00, safely by tomorrow, 01:00. The safe date held each of the last 9 times.'],
  ['in weeks, and no date came due yet', { likely: iso(at(24, 5)), safe: iso(at(40, 5)) }, 'Likely done Sun 24 Jan, safely by Tue 9 Feb. How often such a safe date holds here is not known yet.'],
  ['on one day', { likely: iso(at(18, 5)), safe: iso(at(18, 22)), held: 17, of: 20 }, 'Likely done Monday, 05:00, safely by 22:00 that day. The safe date held 17 of the last 20 times.'],
  ['far away, and all courses are the same', { likely: iso(at(40, 5)), safe: iso(at(40, 5)), held: 0, of: 1 }, 'Likely done Tue 9 Feb, safely at that time too. How often such a safe date holds here is not known yet.'],
  ['too early', { no: 'early', hours: 9, day: 24, done: 1, need: 5 }, 'No date yet: that takes 15 more hours and 4 more proven tickets.'],
  ['too few tickets', { no: 'early', hours: 143, done: 2, need: 5 }, 'No date yet: that takes 3 more proven tickets.'],
  ['not a day yet', { no: 'early', hours: 1, day: 24, done: 8 }, 'No date yet: that takes 23 more hours.'],
  ['quiet', { no: 'quiet', since: iso(at(14, 9)) }, 'Nothing was proven since Thu 14 Jan, 09:00, so nobody can say when it is done.'],
  ['no date came due', { no: 'untested', of: 3, need: 8 }, 'There is a date once 8 earlier ones could be compared with what really happened. So far: 3.'],
  ['the earlier dates were wrong', { no: 'uneven', held: 10, of: 15 }, 'This project is hard to foresee, so there is no date: of its last 15 safe dates only 10 held.'],
  ['the end is too far away', { no: 'uneven' }, 'This project is hard to foresee, so there is no date: at the pace of its last days it is not done within 90 days.'],
] as const)
  test(`when it is done: ${name}`, async ({ page }) => {
    project({ ...courseOf('shop', at(15, 12)), when });
    await open(page, { now: at(15, 12) });
    await expect(hero(page).locator('.when')).toHaveText(says);
    await expect(hero(page).locator('.when'), 'only a date is bold').toHaveCSS('font-weight', 'likely' in when ? '600' : '400');
    await expect(hero(page).getByTestId('end')).toHaveCount('likely' in when ? 1 : 0);
    // A date is said from now on. Whoever looks at an earlier moment gets none, and nothing on the page jumps.
    const top = async () => (await hero(page).getByRole('img').boundingBox())!.y - (await title(page).boundingBox())!.y, before = await top();
    await go(page, at(13, 15));
    await expect(hero(page).locator('.when')).toHaveText('When it is done is counted from now, and not from an earlier moment.');
    await expect(hero(page).getByTestId('end')).toHaveCount(0);
    expect(await top()).toBe(before);
  });

for (const [wide, theme] of [[390, 'light'], [390, 'dark'], [1360, 'light'], [1360, 'dark']] as const)
  test(`on its first day Home says in one short sentence why there is no date, ${wide} wide, ${theme}`, async ({ page }, info) => {
    project({ ...courseOf('shop', at(15, 12)), when: { no: 'early', hours: 9, day: 24, done: 1, need: 5 } });
    await page.setViewportSize({ width: wide, height: 860 });
    await open(page, { now: at(15, 12), theme });
    await page.goto(`${api.url}/app/?project=shop#/`);
    await expect(page.getByTestId('home')).toBeVisible();
    const says = hero(page).locator('.when');
    await expect(says).toHaveText('No date yet: that takes 15 more hours and 4 more proven tickets.');
    expect((await says.boundingBox())!.height, 'two lines on a phone at most').toBeLessThan(wide > 400 ? 30 : 56);
    await page.screenshot({ path: info.outputPath(`first-day-${wide}-${theme}.png`) });
  });

for (const [name, wide] of [['shop', 320], ['shop', 390], ['shop', 1360], ['year', 320], ['year', 390], ['year', 1360]] as const)
  test(`the picture stays where the hand is, whatever is said above it: ${name}, ${wide} wide`, async ({ page }) => {
    await page.setViewportSize({ width: wide, height: 860 });
    const { now, answer } = datedOf(name, 0);
    answer.course.lines.guessed[0] += 2; // two of the points are a guess
    if (name === 'year') answer.course.lines.guessed[0] -= answer.course.lines.guessed.reduce((a: number, b: number) => a + b, 0) - 5;
    project(answer);
    await open(page, { now });
    await expect(hero(page)).toContainText('guess');
    await page.evaluate(() => document.fonts.ready);
    const under = async () => (await hero(page).getByRole('img').boundingBox())!.y - (await hero(page).boundingBox())!.y; // the red bar comes over both
    const is = await under(), begin = answer.course.from * 1000;
    for (let n = 0; n < 24; n++) {
      await go(page, Math.round(begin + ((now - begin) * n) / 24));
      expect(await under(), `at ${n} of 24`).toBe(is);
    }
  });

for (const [name, wide] of [['shop', 390], ['shop', 1360], ['year', 390], ['year', 1360]] as const)
  for (const days of [0.2, 1, 6, 40, 90])
    test(`the likely and the safe end stand on the picture: ${name}, ${wide} wide, in ${days} days`, async ({ page }, info) => {
      await page.setViewportSize({ width: wide, height: 860 });
      const now = name === 'shop' ? at(15, 12) : nowOf(name) - 3_600_000, likely = now + days * 86_400_000, safe = now + 1.6 * days * 86_400_000;
      project({ ...courseOf(name, now), when: { at: iso(now), likely: iso(likely), safe: iso(safe), held: 17, of: 20 } });
      await open(page, { now });
      const picture = hero(page).getByRole('img');
      await expect(picture).toHaveAccessibleName(/Likely done on .*, safely by /);
      const is = await picture.evaluate((svg) => {
        const box = svg.getBoundingClientRect(), of = (e: Element) => { const r = e.getBoundingClientRect(); return { left: r.left - box.left, right: r.right - box.left, top: r.top, bottom: r.bottom, says: e.textContent }; };
        const texts = [...svg.querySelectorAll('text')].map(of), way = svg.querySelector<SVGPathElement>('.way')!, on = new Set<string>();
        for (let at = 0; at <= way.getTotalLength(); at++) {
          const p = way.getPointAtLength(at), y = p.y + box.top;
          if (p.x <= box.width) for (const t of texts) if (p.x > t.left && p.x < t.right && y > t.top + 3 && y < t.bottom - 3) on.add(t.says!);
        }
        return { wide: box.width, texts, on: [...on], now: Number(svg.querySelector('.point')!.getAttribute('cx')) };
      });
      for (const t of is.texts) { expect(t.left, t.says!).toBeGreaterThanOrEqual(-1); expect(t.right, t.says!).toBeLessThanOrEqual(is.wide + 1); }
      for (const [i, a] of is.texts.entries()) for (const b of is.texts.slice(i + 1)) expect(a.right <= b.left + 1 || b.right <= a.left + 1 || a.bottom <= b.top + 3 || b.bottom <= a.top + 3, `"${a.says}" and "${b.says}"`).toBe(true);
      expect(is.on, 'words on the way').toEqual([]);
      expect(is.now, 'what was has at least half of the picture').toBeGreaterThanOrEqual(is.wide / 2 - 1);
      await page.screenshot({ path: info.outputPath('end.png') });
    });

test('a project in which nobody has sized a ticket is counted in tickets', async ({ page }) => {
  project(courseOf('year'));
  await open(page, { now: nowOf('year') });
  await expect(title(page)).toHaveText('447 of 449 tickets proven');
  await expect(hero(page)).toContainText('2 left: 2 wait for their proof.');
  await expect(hero(page)).not.toContainText(/points|guess/);
});

test('news reaches an open page, and who is in the past stays there', async ({ page }) => {
  project(courseOf('shop', at(15, 12)));
  await open(page, { now: at(15, 12) });
  const before = await title(page).textContent();
  api.course.shop = courseOf('shop', at(17, 23));
  await page.clock.setFixedTime(at(17, 23));
  api.courseNews();
  await expect(title(page)).not.toHaveText(before!);
  await go(page, at(12, 12));
  const then = await title(page).textContent();
  api.course.shop = courseOf('shop');
  api.courseNews();
  await expect.poll(() => api.calls.filter((c) => c.endsWith('/teams/shop/course')).length).toBeGreaterThan(2);
  await page.waitForTimeout(300);
  await expect(title(page)).toHaveText(then!);
});

test('after news the page asks for what is new behind what it has, and for all of it when that does not fit', async ({ page }) => {
  const parts = partsOfShop(), from = parts.findLastIndex((p) => !p.after), asked: string[] = [], codes: number[] = [];
  let next = from;
  project((since: string) => { asked.push(since); return parts[next]; });
  page.on('response', (r) => { if (r.url().includes('/teams/shop/course')) codes.push(r.status()); });
  await open(page, { now: NOW });
  await expect(title(page)).toContainText('proven');
  expect(asked).toEqual(['']);
  while (next < parts.length - 1) {
    next++;
    api.courseNews();
    await expect.poll(() => asked.at(-1)).toBe(parts[next - 1].mark);
  }
  await expect(title(page)).toHaveText('All 34 points proven');
  expect(asked).toEqual(['', ...parts.slice(from, -1).map((p) => p.mark)]);

  // Nothing is new: the answer is empty, and the page is as it was.
  api.courseNews();
  await expect.poll(() => codes.at(-1)).toBe(304);
  await expect(title(page)).toHaveText('All 34 points proven');
  await expect(hero(page).getByRole('status')).toHaveCount(0);

  // It goes on from something that the page does not have: it says nothing false, and asks for all.
  const other = { ...courseOf('shop', at(15, 12)), mark: 'another.1' };
  api.course.shop = (since: string) => { asked.push(since); return since ? { ...lastOf(other, 'a third.1'), mark: 'a third.2' } : other; };
  api.courseNews();
  const status = hero(page).getByRole('status'), said: string[] = [];
  await expect.poll(async () => { said.push(...(await status.allTextContents())); return asked.at(-1); }).toBe('');
  const then = unpack(other), is = linesAt(then, then.many - 1) as any;
  expect(is.proven).toBeLessThan(34);
  expect(said, 'and nobody hears of it').toEqual([]);
  await expect(title(page)).toHaveText(`${is.proven} of ${is.scope} points proven`);
});

const ONE = small(at(10, 9), [[0, 'ticket.created', 1, 'ready', 1, false]]);
const TITLE = 'Whoever orders for a closed day hears at once which day is the next one, and can take it with one tap, '.repeat(4);
const cases: [string, any, RegExp[]][] = [
  ['one ticket that nobody has sized', ONE, [/^0 of 1 ticket proven$/, /1 left: 1 not begun\./]],
  ['no ticket has a size', small(at(10, 9), [[0, 'ticket.created', 1, 'ready', 1, false], [60, 'ticket.created', 2, 'ready', 1, false], [60, 'work.started', 1, 'work', 1, false], [60, 'proof.passed', 1, 'proven', 1, false]]), [/^1 of 2 tickets proven$/, /1 left: 1 not begun/]],
  ['one of them has no size', small(at(10, 9), [[0, 'ticket.created', 1, 'ready', 5], [60, 'ticket.created', 2, 'ready', 5, false], [60, 'work.built', 1, 'built', 5]]), [/^0 of 10 points proven$/, /10 left: 5 wait for their proof, 5 not begun\./, /5 of these points are a guess: a ticket without a size counts like the usual one\./]],
  ['only those without a size are left', small(at(10, 9), [[0, 'ticket.created', 1, 'ready', 1, false], [60, 'ticket.created', 2, 'ready', 1, false], [60, 'ticket.dropped', 1, '', 1, false]]), [/^0 of 1 ticket proven$/, /1 left: 1 not begun\.\s/, /“Piece 1” was dropped/]],
  ['everything is parked', small(at(10, 9), [[0, 'ticket.created', 1, 'ready', 5], [60, 'ticket.parked', 1, 'parked', 5]]), [/^Nothing is open$/, /Each ticket is parked or dropped\./, /“Piece 1” was parked/]],
  ['a new project, in which only the ticket of Agenity itself stands', small(at(10, 9), [[0, 'ticket.own', 1, 'ready', 2]], {}, [1]), [/^Nothing is planned yet$/, /Agenity’s own work for the project stands apart: 2 points, not proven yet\./, /“Piece 1” counts apart/]],
  ['the first wish is done, and that ticket is open', small(at(10, 9), [[0, 'ticket.own', 1, 'ready', 2], [60, 'ticket.created', 2, 'ready', 3], [60, 'proof.passed', 2, 'proven', 3]], {}, [1]), [/^All 3 points proven$/, /Nothing is left\. Agenity’s own work for the project stands apart: 2 points, not proven yet\./]],
  ['a title without an end', { ...ONE, cards: [{ number: 1, title: TITLE, url: '' }] }, [/^0 of 1 ticket proven$/, /Whoever orders for a closed day/]],
  ['the titles are not known yet', { ...ONE, cards: [] }, [/^0 of 1 ticket proven$/, /Ticket 1 came on the board/]],
  ['its server does not answer', { ...ONE, error: 'dial tcp: refused', as_of: new Date(at(10, 10)).toISOString() }, [/^0 of 1 ticket proven$/, /GitHub does not answer now\. The tickets are as they were on Sun,? 10 Jan,? 10:00\./]],
];
for (const [name, answer, says] of cases) {
  test(`it says the truth: ${name}`, async ({ page }, info) => {
    await page.setViewportSize({ width: 390, height: 844 });
    project(answer);
    await open(page, { now: at(11, 9) });
    await expect(title(page)).toHaveText(says[0]);
    for (const s of says.slice(1)) await expect(hero(page)).toContainText(s);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
    expect((await hero(page).boundingBox())!.width).toBeLessThanOrEqual(390);
    await page.screenshot({ path: info.outputPath('truth.png') });
  });
}

for (const [width, height] of [[390, 844], [720, 1000], [1360, 860]])
  for (const theme of ['light', 'dark'])
    test(`what nobody asked for stands apart, ${width} wide, ${theme}`, async ({ page }, info) => {
      await page.setViewportSize({ width, height });
      project(small(at(10, 9), [[0, 'ticket.own', 1, 'ready', 2]], {}, [1]));
      await open(page, { theme, now: at(10, 10) });
      await expect(title(page)).toHaveText('Nothing is planned yet');
      await expect(slider(page), 'there is no way to go back on yet').toHaveCount(0);
      expect(await paleTexts(page, '.project')).toEqual([]);
      await page.screenshot({ path: info.outputPath(`own-new-${width}-${theme}.png`) });
      project(small(at(10, 9), [[0, 'ticket.own', 1, 'ready', 2], [60, 'ticket.created', 2, 'ready', 3], [60, 'work.started', 1, 'work', 2], [60, 'ticket.created', 3, 'ready', 5], [90, 'proof.passed', 2, 'proven', 3]], {}, [1]));
      await page.clock.setFixedTime(at(10, 15));
      await page.reload();
      await expect(title(page)).toHaveText('3 of 8 points proven');
      await expect(hero(page)).toContainText('5 left: 5 not begun. Agenity’s own work for the project stands apart: 2 points, not proven yet.');
      await page.screenshot({ path: info.outputPath(`own-state-${width}-${theme}.png`) });
      await go(page, at(10, 13));
      await show(page, 'Board');
      const past = page.getByTestId('past-board');
      await expect(past.locator('[data-ticket="1"]')).toContainText('Agenity’s own');
      await expect(past.getByRole('region', { name: 'In work' }).locator('.many')).toHaveText('0 points');
      await page.screenshot({ path: info.outputPath(`own-past-${width}-${theme}.png`) });
    });

test('a project without tickets, and one without a repository, say what is missing', async ({ page }) => {
  project({ repo: 'https://github.com/example/app', server: 'GitHub', cards: [], course: { at: [], lines: {}, ways: [] } });
  await open(page);
  await expect(hero(page)).toContainText('No tickets yet');
  await expect(slider(page)).toHaveCount(0);
  api.course.shop = { cards: [], course: { at: [], lines: {}, ways: [] } };
  await page.reload();
  await expect(hero(page)).toContainText('This project is not on GitHub, GitLab or another Git server');
});

test('an answer that takes long, one that does not come, and one that comes again', async ({ page }) => {
  project(courseOf('shop'));
  let mode: 'holds' | 'fails' | '' = 'holds';
  const held: (() => void)[] = [];
  await page.route('**/api/v1/teams/shop/course*', async (route) => {
    if (mode === 'holds') await new Promise<void>((go) => held.push(go));
    if (mode === 'fails') return route.fulfill({ status: 502, contentType: 'text/html', body: '<h1>Bad gateway</h1>' });
    return route.continue();
  });
  await open(page);
  await expect(hero(page)).toContainText('Looking up how far the project is');
  await expect(hero(page)).toContainText('This takes longer than usual.', { timeout: 7000 });
  mode = 'fails';
  held.splice(0).forEach((go) => go());
  await expect(title(page)).toHaveText('The state of the project could not be shown');
  await expect(hero(page).getByRole('alert')).toContainText('Agenity does not answer.');
  mode = '';
  await hero(page).getByRole('button', { name: 'Try again' }).click();
  await expect(title(page)).toHaveText('All 34 points proven');
  mode = 'fails'; // what was known stays, and says from when it is
  api.courseNews();
  await expect(hero(page).getByRole('status')).toContainText('This is from');
  await expect(title(page)).toHaveText('All 34 points proven');
  mode = '';
  await expect(hero(page).getByRole('status')).toHaveCount(0, { timeout: 12_000 });
});

for (const [width, height] of [[390, 844], [720, 1000], [1360, 860]]) {
  for (const theme of ['light', 'dark']) {
    test(`it fits and can be read, ${width} wide, ${theme}`, async ({ page }, info) => {
      await page.setViewportSize({ width, height });
      const { now: dated, answer } = datedOf('year', 0);
      project(answer);
      await open(page, { theme, now: dated });
      await expect(hero(page).locator('.when')).toHaveText(/^Likely done .*, safely by /);
      await page.screenshot({ path: info.outputPath('home-long.png') });
      project({ ...courseOf('shop', at(16, 18)), when: { likely: iso(at(18, 5)), safe: iso(at(18, 22)), held: 17, of: 20 } });
      await page.clock.setFixedTime(at(16, 18));
      await page.reload();
      await expect(title(page)).toContainText('points proven');
      const shoot = async (name: string, root: string) => {
        expect(await paleTexts(page, root), name).toEqual([]);
        expect(await page.evaluate(() => document.documentElement.scrollWidth), name).toBeLessThanOrEqual(width);
        await page.screenshot({ path: info.outputPath(`${name}.png`) });
      };
      await shoot('home', '.project');
      for (const b of await hero(page).getByRole('button').all()) expect((await b.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      await go(page, at(13, 15));
      await expect(pastBar(page)).toBeVisible();
      await shoot('home-then', '.frame');
      await show(page, 'Board');
      await shoot('board-then', '.frame');
      await show(page, 'State');
      await expect(page.getByTestId('q-daily')).toBeVisible();
    });
  }
}

// What is counted is the time that the processor gave to the page, not what a clock on the wall says: that
// one also counts the other tests of the same machine. The clock is written down beside it.
test('50,000 events on a phone four times slower: what a change of the view costs, and each picture while the point moves', async ({ browser }, info) => {
  test.setTimeout(120_000);
  const one = { ...long(50_000, 500, NOW), mark: 'm.1' }, two = { ...long(50_001, 500, NOW + 300_000), mark: 'm.2' };
  let news: any = one;
  project(() => news);
  const context = await browser.newContext({ hasTouch: true, isMobile: true, deviceScaleFactor: 3, viewport: { width: 390, height: 844 }, timezoneId: 'Asia/Muscat', locale: 'en-GB' });
  const page = await context.newPage(), cdp = await context.newCDPSession(page);
  await cdp.send('Performance.enable', { timeDomain: 'threadTicks' });
  await cdp.send('Emulation.setCPUThrottlingRate', { rate: 4 });
  await open(page);
  await expect(title(page)).toContainText('points proven', { timeout: 20_000 });
  const PARTS = { all: 'TaskDuration', script: 'ScriptDuration', style: 'RecalcStyleDuration', layout: 'LayoutDuration' };
  const work = async (what: () => Promise<unknown>) => {
    const read = async () => new Map((await cdp.send('Performance.getMetrics')).metrics.map((m) => [m.name, m.value * 1000]));
    const before = await read();
    await what();
    const after = await read();
    return Object.fromEntries(Object.entries(PARTS).map(([name, of]) => [name, Math.round(after.get(of)! - before.get(of)!)]));
  };

  // News: one ticket is a step further. It comes as what is new, and then once more in all of a course.
  const hears = async (answer: any) => {
    const before = await title(page).textContent();
    news = answer;
    return work(async () => { api.courseNews(); await expect(title(page)).not.toHaveText(before!, { timeout: 20_000 }); await page.waitForTimeout(300); });
  };
  const heard = { new: await hears(lastOf(two, 'm.1')), all: await hears({ ...one, mark: 'm.3' }) };

  // A finger goes to and fro on the picture.
  const box = (await hero(page).getByRole('img').boundingBox())!, PICTURES = 240;
  const touch = (type: string, x: number) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y: box.y + box.height / 2 }] } as any);
  let gaps: number[] = [], moves = 0;
  const dragging = await work(async () => {
    const pictures = page.evaluate((many) => new Promise<number[]>((done) => { const all: number[] = []; let before = performance.now(); const tick = (t: number) => { all.push(t - before); before = t; if (all.length < many) requestAnimationFrame(tick); else done(all.slice(5)); }; requestAnimationFrame(tick); }), PICTURES);
    await touch('touchStart', box.x + 260);
    let on = true;
    const going = (async () => { while (on) { moves++; await touch('touchMove', box.x + 150 + 110 * Math.cos(moves / 25)); } await touch('touchEnd', 0); })();
    gaps = (await pictures).sort((a, b) => a - b);
    on = false;
    await going;
  });
  const drag = { a_second: Math.round((1000 * gaps.length) / gaps.reduce((a, b) => a + b, 0)), slowest_of_20: Math.round(gaps[Math.floor(gaps.length * 0.95)]), moves, work: +(dragging.all / PICTURES).toFixed(1) };

  // From a tap until the other view stands: the first time, and the middle one of five after it.
  const goes: Record<string, any[]> = { Board: [], Home: [] };
  for (let n = 0; n < 12; n++) {
    const name = n % 2 ? 'Home' : 'Board';
    let clock = 0;
    const is = await work(async () => {
      clock = await page.evaluate(async (name) => {
        const from = performance.now();
        [...document.querySelectorAll<HTMLElement>('nav.bar a')].find((a) => a.textContent!.trim() === name)!.click();
        await new Promise((go) => requestAnimationFrame(() => setTimeout(go)));
        return Math.round(performance.now() - from);
      }, name);
    });
    goes[name].push({ ...is, clock });
  }
  const taps = Object.fromEntries(Object.entries(goes).map(([name, [first, ...then]]) => [name, { first, then: then.sort((a, b) => a.all - b.all)[2] }]));
  console.log(`MEASURED ${JSON.stringify({ drag, taps, heard })}`);
  await info.attach('measured', { body: JSON.stringify({ drag, taps, heard }) });
  expect(drag.work, 'milliseconds for each picture while the point moves').toBeLessThan(20); // 50 pictures a second have room for that
  for (const [name, { first, then }] of Object.entries(taps)) {
    expect(first.all, `${name}, the first time`).toBeLessThan(140); // a board that lays out all of its cards takes 175 to 215,
    expect(then.all, `${name}, later`).toBeLessThan(100); // and later 134 to 158
  }
  await context.close();
});
