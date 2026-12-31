// The course of a project comes once as a whole, and after that only what is new behind it (docs/adr/0037). The parts are those
// that the daemon's own tests have written (web/tests/course-in-parts.json).
import { linesAt, unpack } from '../../../web/src/lib/course.js';
import type { Page } from '@playwright/test';
import { expect, test } from './agenity';
import { courseOf, long, newsOf, partsOfShop } from './projects';

const slider = (page: Page) => page.getByTestId('burn-slider');
const goesAway = (page: Page) => page.evaluate(() => { for (const v of ['hidden', 'visible']) { Object.defineProperty(document, 'visibilityState', { value: v, configurable: true }); document.dispatchEvent(new Event('visibilitychange')); } });
const kept = (page: Page): Promise<{ after: string; mark: string }[]> => page.evaluate(() => JSON.parse(localStorage.getItem('last courses') ?? '{}').bookshop?.parts ?? []);
const nowOf = (answer: any) => { const c = unpack(answer), is = linesAt(c, c.many - 1) as Record<string, number>; return `Now: ${is.proven} of ${is.scope} points proven, ${is.left} left`; };

test('after news the app asks for what is new behind what it has, and puts it together again at the next start', async ({ app, agenity, page }) => {
  const parts = partsOfShop(), from = parts.findLastIndex((p) => !p.after), asked: string[] = [];
  let next = from;
  agenity.state.courses.bookshop = (since: string) => { asked.push(since); return since === parts[next].mark ? { ...parts[next], after: since, as_of: new Date().toISOString(), cards: [], course: {}, checks: undefined, cost: undefined, took: undefined, days: parts[next].days.slice(-1) } : parts[next]; };
  await app('/state');
  await expect(slider(page)).toHaveAttribute('aria-valuetext', /^Now: /);
  expect(asked).toEqual(['']);
  while (next < parts.length - 1) {
    next++;
    agenity.news('course');
    await expect.poll(() => asked.at(-1)).toBe(parts[next - 1].mark);
  }
  expect(asked, 'all of it came once').toEqual(['', ...parts.slice(from, -1).map((p) => p.mark)]);
  const stands = nowOf({ ...courseOf('shop').answer, models: {} });
  await expect(slider(page)).toHaveAttribute('aria-valuetext', stands);

  // Nothing is new, twice: that says how it stands now, and is no part for ever.
  for (let n = 1; n < 3; n++) { agenity.news('course'); await expect.poll(() => asked.filter((x) => x === parts.at(-1).mark).length).toBe(n); }
  await expect(slider(page)).toHaveAttribute('aria-valuetext', stands);
  await page.waitForTimeout(300);
  await goesAway(page);
  expect((await kept(page)).filter((p) => p.after === p.mark)).toHaveLength(1);

  // The app starts without a network, and stands where it was; then it goes on from there.
  asked.length = 0;
  agenity.away(true);
  await page.reload();
  await expect(slider(page)).toHaveAttribute('aria-valuetext', stands);
  agenity.away(false);
  await expect.poll(() => asked.at(0), { timeout: 20_000 }).toBe(parts.at(-1).mark);
  expect(asked).not.toContain('');
});

test('news that comes while an answer is on its way is not lost', async ({ app, agenity, page }) => {
  const before = long(300, 20), after = long(420, 20);
  agenity.state.courses.bookshop = before;
  await app('/state');
  await expect(slider(page)).toHaveAttribute('aria-valuetext', nowOf(before));
  let go = () => {}, comes = () => {};
  const held = new Promise<void>((r) => (go = r)), first = new Promise<void>((r) => (comes = r));
  await page.route('**/teams/bookshop/course?*', async (route) => {
    const old = await route.fetch(); // as it was before the news
    comes();
    await held;
    await route.fulfill({ response: old });
  }, { times: 1 });
  agenity.news('course');
  await first;
  agenity.state.courses.bookshop = after;
  agenity.news('course');
  await page.waitForTimeout(50);
  go();
  await expect(slider(page)).toHaveAttribute('aria-valuetext', nowOf(after));
});

test('what does not go on from what the app has is not shown: it asks for all of it, and says nothing false', async ({ app, agenity, page }) => {
  const one = { ...long(300, 20), mark: 'one.1' }, other = { ...long(420, 20), mark: 'other.1' }, asked: string[] = [];
  agenity.state.courses.bookshop = one;
  await app('/state');
  await expect(slider(page)).toHaveAttribute('aria-valuetext', nowOf(one));
  agenity.state.courses.bookshop = (since: string) => { asked.push(since); return since ? newsOf(other, 419, 'a third.1') : other; };
  agenity.news('course');
  await expect(slider(page)).toHaveAttribute('aria-valuetext', nowOf(other));
  expect(asked.slice(0, 2)).toEqual(['one.1', '']);
  await expect(page.getByRole('alert')).toHaveCount(0);
});

test('the parts on the phone stay few, and all of it does not come again for that', async ({ app, agenity, page }) => {
  test.slow();
  const at = (n: number) => ({ ...long(3000 + n, 40), mark: `m.${n}` }), asked: string[] = [];
  let now = 0;
  agenity.state.courses.bookshop = (since: string) => { asked.push(since); return since ? newsOf(at(now), 3000 + Number(since.slice(2)), since) : at(now); };
  await app('/state');
  await expect(slider(page)).toHaveAttribute('aria-valuetext', /^Now: /);
  while (now < 26) { now++; const before = asked.length; agenity.news('course'); await expect.poll(() => asked.length).toBeGreaterThan(before); await page.waitForTimeout(30); }
  expect(asked.filter((x) => !x), 'all of it').toHaveLength(1);
  expect(asked.filter((x) => x === 'm.0'), 'once for what was new first, and once for all that is new since').toHaveLength(2);
  await expect(slider(page)).toHaveAttribute('aria-valuetext', nowOf(at(26)));
  await goesAway(page);
  expect((await kept(page)).length).toBeLessThan(6);
});

test('an Agenity that gives no marks is asked for all of it each time, and what an older app has written down is no trouble', async ({ app, agenity, page }) => {
  const asked: string[] = [], one = long(300, 20), two = long(301, 20);
  let is = one;
  agenity.state.courses.bookshop = (since: string) => { asked.push(since); return is; };
  await app('/state');
  await expect(slider(page)).toHaveAttribute('aria-valuetext', nowOf(one));
  is = two;
  agenity.news('course');
  await expect(slider(page)).toHaveAttribute('aria-valuetext', nowOf(two));
  await page.addInitScript((text) => { localStorage.setItem('last courses', JSON.stringify({ bookshop: { text, at: Date.now() } })); }, JSON.stringify(one));
  await page.reload();
  await expect(slider(page)).toHaveAttribute('aria-valuetext', nowOf(two));
  expect(new Set(asked)).toEqual(new Set(['']));
});

test('each project on Home has the small line of what is left, as Agenity counted it', async ({ app, agenity, page }) => {
  agenity.state.homes!.all.projects[0].left = [0, 10, 10, 5];
  await app('/');
  const rows = page.getByTestId('project-row'), line = rows.filter({ hasText: 'bookshop' }).getByTestId('small');
  await expect(line.locator('path').nth(1)).toHaveAttribute('d', 'M0 26.0H22.7V4.0H45.3V4.0H68.0V15.0');
  await expect(rows.filter({ hasText: 'garden' }).getByTestId('small'), 'where nothing has been counted there is no line').toHaveCount(0);
  await expect(line, 'the words beside it say how far it is').toHaveAttribute('aria-hidden', 'true');
});
