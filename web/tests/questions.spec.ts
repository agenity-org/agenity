// The page State answers what a person asks of a project: what stands still, when it is done, whether it is good, what it
// costs, and whether it waits for them (docs/adr/0037, points 11 and 12).
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { courseOf, datedOf, nowOf } from './courses';
import { paleTexts } from './contrast';
import { bar, show, tab } from './page';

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
const iso = (t: number) => new Date(t).toISOString();
const ALONE = at(16, 18); // three tickets are in work: 1 to 3 were proven, 4 waits for its proof

function project(answer: any) {
  const repo_url = 'https://github.com/example/app';
  api.sessions = [agent('lea', { team: 'shop', repo_url, plan: { goal: 'A shop' } }), agent('ada', { team: 'shop', repo_url }), agent('ben', { team: 'shop', repo_url })];
  api.raci.shop = { team: 'shop', lead: 'lea', goal: 'Build the shop.', who: [{ name: 'person' }, { name: 'lea', leads: true }, { name: 'ada' }, { name: 'ben' }], rows: [] };
  api.progress.shop = { repo: repo_url, server: 'GitHub', tickets: [], agents: [] };
  api.course.shop = answer;
}
async function open(page: Page, { theme = 'light', now = NOW, to = '' } = {}) {
  await page.clock.setFixedTime(now);
  api.of.plan.now = now;
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  const again = page.url().startsWith(api.url);
  await page.goto(`${api.url}/app/${to}#agents`);
  if (again) await page.reload(); // the same address does not begin anew
  await expect(bar(page)).toBeVisible();
  await show(page, 'State');
  await expect(questions(page)).toBeVisible();
}
const questions = (page: Page) => page.getByTestId('questions');
/** The questions stand on the three tabs of Home. */
const on = async (page: Page, name: 'Progress' | 'Quality' | 'Speed and cost') => { await tab(page, name).click(); await expect(tab(page, name)).toHaveAttribute('aria-current', 'page'); };
const q = (page: Page, id: string) => page.getByTestId(`q-${id}`);
const titles = (page: Page) => questions(page).getByRole('heading');
const line = (page: Page) => page.getByTestId('hero-alone');

test('each question has its answer, and its numbers are those of the example, counted by hand', async ({ page }) => {
  project(courseOf('shop'));
  api.waited = () => ({ open: 1, days: ['13', '14', '15', '16', '17', '18', '19'].map((d, i) => ({ day: `2027-01-${d}`, asked: i === 5 ? 2 : 0, hours: i === 5 ? 3 : i === 6 ? 1.5 : 0 })) });
  await open(page);
  await expect(titles(page)).toHaveText(['How fast does it go?', 'What stands still?', 'Does it wait for me?', 'Where does work pile up?', 'Who worked on what?']);
  await expect(q(page, 'still')).toContainText('Nothing is in work.');
  await expect(q(page, 'me')).toContainText('One question waits for you. In the last 7 days you were asked 2 times. Something waited for you for 4.5 hours.');
  await expect(q(page, 'me').getByRole('listitem').nth(5)).toHaveText(/Mon 18\s*3 hours/);
  await expect(q(page, 'daily')).toContainText('34 points proven in 10 days.');
  await expect(q(page, 'pile')).toContainText('Nothing is begun and not proven.');
  await expect(q(page, 'pile').getByRole('listitem')).toHaveText(['Proven 34', 'Waits for proof 0', 'In work 0', 'Not begun 0']);
  await expect(q(page, 'who')).toContainText('A ticket went over to another agent once, because a subscription was used up.');
  await on(page, 'Speed and cost');
  await expect(titles(page)).toHaveText(['What does it cost?', 'How long does a ticket take?']); // everything is proven, so there is no date
  await expect(q(page, 'cost')).toContainText('A proven point took 333 thousand tokens. That is counted from 30 of 34 points, because of the others nobody knows it.');
  await expect(q(page, 'cost').getByRole('list', { name: /by the model/ }).getByRole('listitem')).toHaveText([/GLM 5.2\s*200 thousand\s*12 points/, /Opus 5.5\s*343 thousand\s*7 points/, /Kimi K2.5\s*367 thousand\s*6 points/, /Several models together\s*600 thousand\s*5 points/]);
  await expect(q(page, 'cost')).toContainText('In all it took 10.4 million tokens. Of these, 360 thousand into planning and talking. Of 100 tokens, 80 were only read again');
  await expect(q(page, 'cost').getByRole('list', { name: /used for/ }).getByRole('listitem')).toHaveText([/Building\s*7 million/, /Repairing\s*3 million/, /Planning and talking\s*360 thousand/]);
  await expect(q(page, 'long')).toContainText('counted from all 11 proven tickets.');
  await expect(q(page, 'long').getByRole('list', { name: /how long/ }).getByRole('listitem')).toHaveText([/Up to 1 hour\s*1/, /1 to 4 hours\s*1/, /4 to 8 hours\s*1/, /8 to 24 hours\s*0/, /1 to 2 days\s*5/, /2 to 3 days\s*2/, /3 to 7 days\s*1/]);
  await expect(q(page, 'long')).toContainText('Bigger tickets take longer here');
  await expect(q(page, 'long').getByRole('list', { name: /each size/ }).getByRole('listitem')).toHaveText([/2 points\s*25 hours\s*3 tickets/, /5 points\s*2 days\s*4 tickets/]); // of the sizes 1 and 3 there are only two
  await on(page, 'Quality');
  await expect(titles(page)).toHaveText(['Is it right at the first try?']);
  await expect(q(page, 'good')).toContainText('8 of 11 proven tickets were right at the first try. Each square is one of them, and a hollow one came back.');
  await expect(q(page, 'good').getByRole('list', { name: /The proven tickets/ }).getByRole('button')).toHaveCount(11);
  await expect(q(page, 'good').getByRole('button', { name: /came back/ })).toHaveText(['', '', '']);
  await expect(q(page, 'good')).toContainText('Agenity checks what the agents push: 9 of 13 were right at the first try. Where a check stopped a push:');
  await expect(q(page, 'good').getByRole('list', { name: /each step/ }).getByRole('listitem')).toHaveText([/Check\s*2/, /Walk\s*2/]);
  await q(page, 'good').getByRole('button').first().click(); // and each leads to its ticket
  await expect(page).toHaveURL(/#\/ticket\/3$/);
});

test('what waited is not said of another moment while the answer is on its way', async ({ page }) => {
  project(courseOf('shop'));
  api.waited = (when) => ({ open: when ? 0 : 1, days: [{ day: '2027-01-19', asked: 1, hours: 2 }] });
  await open(page);
  await expect(q(page, 'me')).toContainText('One question waits for you.');
  let comes = () => {};
  const held = new Promise<void>((done) => (comes = done));
  await page.route('**/teams/shop/waited?at=*', async (r) => { await held; await r.fallback(); });
  const asks = page.waitForRequest('**/teams/shop/waited?at=*');
  await page.getByRole('slider').fill(String(at(13, 15)));
  await expect(q(page, 'daily')).toContainText('in 4 days');
  await asks;
  await expect(q(page, 'me')).toHaveCount(0);
  comes();
  await expect(q(page, 'me')).toContainText('Nothing waited for you.');
});

test('where the hand rests the answers are those of that moment, and the picture has not moved under it', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  project(courseOf('shop'));
  await open(page);
  const picture = page.getByTestId('hero').getByRole('img').first();
  await picture.scrollIntoViewIfNeeded();
  const box = (await picture.boundingBox())!;
  const answers = async () => (await q(page, 'daily').locator('p').first().innerText()) + (await q(page, 'pile').innerText());
  await page.mouse.move(box.x + box.width * 0.6, box.y + 60);
  await page.mouse.down();
  for (let i = 1; i <= 12; i++) await page.mouse.move(box.x + box.width * (0.6 - i * 0.03), box.y + 60);
  await expect(q(page, 'daily')).toContainText('10 points proven in 5 days'); // the hand rests, and it still has the point
  const lies = (await picture.boundingBox())!;
  expect([lies.x, lies.width, lies.height]).toEqual([box.x, box.width, box.height]);
  expect(Math.abs(lies.y - box.y), 'less than a pixel').toBeLessThan(1);
  const rests = await answers();
  await page.mouse.up();
  await expect(page).toHaveURL(/[?&]at=/);
  expect(await answers()).toBe(rests);
});

test('at an earlier moment the page answers as it did when that was now', async ({ page }) => {
  // The bands go over the whole time of the project, as the picture above, so that nothing moves while one goes back.
  const read = () => questions(page).evaluate((el) => { const all = el.cloneNode(true) as HTMLElement; for (const e of all.querySelectorAll('.flow svg, .flow .when')) e.remove(); el.after(all); const text = all.innerText; all.remove(); return text; }).then((text) => text.split('\n').map((line) => line.trim()).filter(Boolean));
  const all = async () => {
    await expect(q(page, 'me')).toBeVisible();
    const lines = await read();
    for (const [name, id] of [['Quality', 'good'], ['Speed and cost', 'cost']] as const) { await on(page, name); await expect(q(page, id)).toBeVisible(); lines.push(...(await read())); }
    return lines;
  };
  for (const then of [at(12, 13), at(14, 18), ALONE, at(18, 17)]) {
    project(courseOf('shop', then));
    api.waited = (when) => ({ open: 0, days: [{ day: '2027-01-12', asked: when ? 1 : 1, hours: 2 }] });
    await open(page, { now: then });
    const was = await all();
    project(courseOf('shop'));
    await open(page, { to: `?at=${iso(then)}` });
    expect(await all(), iso(then)).toEqual(was.map((line) => line.replace('Nothing waits for you', 'Nothing waited for you')));
  }
});

const REASONS: [string, object, string, boolean][] = [
  ['it asked the person', { who: 'ben', why: 'waits', since: iso(ALONE - 3 * 3_600_000), needs: true }, 'ben asked you 3 hours ago and waits for your answer.', false],
  ['it asked somebody else', { who: 'ben', why: 'waits', for: 'Grace', since: iso(ALONE - 3 * 3_600_000) }, 'ben asked Grace 3 hours ago and waits for the answer.', false],
  ['nobody has it', { why: 'nobody' }, 'No agent has it.', false],
  ['whoever had it is gone', { who: 'eve', why: 'gone' }, 'eve had it and is not here any more.', false],
  ['its agent is stopped', { who: 'ben', why: 'stopped' }, 'ben is stopped.', true],
  ['it is paused', { who: 'ben', why: 'paused' }, 'ben is paused.', true],
  ['its sign-in has ended', { who: 'ben', why: 'halted', halt: 'sign_in', needs: true }, 'The sign-in of ben has ended. It goes on after a new one.', true],
  ['its model is not there', { who: 'ben', why: 'halted', halt: 'model', needs: true }, 'The model of ben is not there. It goes on with another one.', true],
  ['its subscription is refused', { who: 'ben', why: 'halted', halt: 'plan', needs: true }, 'The subscription of ben is refused: it has ended, or a payment is due. It goes on with another one.', true],
  ['its subscription is used up', { who: 'ben', why: 'rests', until: iso(at(17, 2, 30)) }, 'The subscription of ben is used up until tomorrow, 02:30. It goes on by itself then.', true],
  ['the day of its models is used up', { who: 'ben', why: 'rests', halt: 'day', of: 'Open models', most: 5, until: iso(at(17, 4)) }, 'The daily limit of Open models is used up, so ben rests until tomorrow, 04:00. It goes on by itself then.', true],
  ['its money is used up', { who: 'ben', why: 'halted', halt: 'money', of: 'ben', most: 2, needs: true }, 'ben has used its $2.00 and waits. It goes on when you give it more.', true],
  ['it did not start', { who: 'ben', why: 'again', until: iso(at(16, 18, 5)) }, 'ben did not start. Agenity tries again today, 18:05.', true],
  ['it does nothing', { who: 'ben', why: 'quiet', since: iso(ALONE - 40 * 60_000) }, 'ben has done nothing for 40 minutes.', true],
];
test('a ticket in work on which nobody works stands above everything, with the reason', async ({ page }) => {
  await page.clock.setFixedTime(ALONE);
  for (const [name, is, says, shows] of REASONS) {
    project({ ...courseOf('shop', ALONE), alone: [{ ticket: 7, ...is }] });
    await open(page, { now: ALONE });
    await expect(titles(page).first(), name).toHaveText('What stands still?');
    await expect(line(page), name).toHaveText(`Nobody works on 1 ticket that is in work.${['rests', 'halted'].includes((is as any).why) ? '' : ` ${says}`}`); // why an agent rests stands once, under the picture: rests.spec.ts
    const row = q(page, 'still').getByRole('listitem').first();
    await expect(row, name).toContainText('Piece 7');
    await expect(row, name).toContainText(says);
    await expect(row.getByRole('button', { name: 'Show ben' }), name).toHaveCount(shows ? 1 : 0);
    const red = await row.evaluate((li) => [...li.querySelectorAll('i, .more')].map((e) => (e.tagName === 'I' ? getComputedStyle(e).backgroundColor : getComputedStyle(e).color)).filter((c) => { const [r, g, b] = c.match(/\d+(\.\d+)?/g)!.map(Number); return r > g + 60 && r > b + 60; }).length);
    expect(red, `${name}: red is only what needs the person`).toBe((is as any).needs ? 2 : 0);
  }
});

test('who worked on what: a bar lies where the agent had the ticket, and none covers another', async ({ page }) => {
  project(courseOf('shop', ALONE));
  await open(page, { now: ALONE });
  const lanes = q(page, 'who').getByRole('list', { name: /Which agent/ });
  const all = await lanes.evaluate((ul) => [...ul.querySelectorAll('li:not(.axis)')].map((li) => {
    const lane = li.querySelector('.lane')!.getBoundingClientRect();
    return { name: li.querySelector('.name')!.firstChild!.textContent!.trim(), bars: [...li.querySelectorAll('button')].map((b) => { const r = b.getBoundingClientRect(); return { says: b.getAttribute('aria-label')!, open: b.classList.contains('open'), from: (r.left - lane.left) / lane.width, to: (r.right + 2 - lane.left) / lane.width, top: r.top, bottom: r.bottom }; }) };
  }));
  const at0 = Date.UTC(2027, 0, 10, 16), part = (t: number) => (t - at0) / (ALONE - at0); // the first ticket came at 16:00 UTC on the 10th
  const of = (name: string) => all.find((l) => l.name === name)!.bars;
  // Of the example, in UTC: ada had 3 on the 11th from 9:00 to 11:20, 1 from 11:40 until eli took it on the 12th at 12:00, 5 on the 14th from 9:00 to 15:00, and 9 on the 16th from 9:30.
  const near = (is: { from: number; to: number }, from: number, to: number) => { expect(Math.abs(is.from - part(from))).toBeLessThan(0.01); expect(Math.abs(is.to - part(to))).toBeLessThan(0.012); };
  const [three, one, five, nine] = of('ada');
  near(three, Date.UTC(2027, 0, 11, 9), Date.UTC(2027, 0, 11, 11, 20));
  near(one, Date.UTC(2027, 0, 11, 11, 40), Date.UTC(2027, 0, 12, 12));
  near(five, Date.UTC(2027, 0, 14, 9), Date.UTC(2027, 0, 14, 15));
  near(nine, Date.UTC(2027, 0, 16, 9, 30), ALONE);
  expect([three, one, five, nine].map((b) => b.says.split(',')[0])).toEqual(['“Piece 3”', '“Piece 1”', '“Piece 5”', '“Piece 9”']);
  expect(of('ada').map((b) => b.open)).toEqual([false, false, false, true]);
  expect(of('eli')[0].says).toContain('Piece 1');
  for (const { name, bars } of all) for (const [i, a] of bars.entries()) for (const b of bars.slice(i + 1)) expect(a.to <= b.from + 0.012 || b.to <= a.from + 0.012 || a.bottom <= b.top || b.bottom <= a.top, `${name}: ${a.says} covers ${b.says}`).toBe(true);
  const small = lanes.getByRole('button', { name: /Piece 3/ });
  await small.scrollIntoViewIfNeeded();
  const box = (await small.boundingBox())!; // two hours of six days
  expect(box.width).toBeLessThan(20);
  await page.mouse.click(box.x - 10, box.y - 4);
  await expect(page).toHaveURL(/#\/ticket\/3$/);
  await page.goBack();
  await lanes.getByRole('button', { name: /Piece 9/ }).click();
  await expect(page).toHaveURL(/#\/ticket\/9$/);
});

test('a moment can be sent: the link leads another person to it', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  project(courseOf('shop'));
  await open(page, { to: `?at=${iso(at(13, 15))}` });
  await page.getByTestId('past').getByRole('button', { name: 'Copy the link' }).click();
  await expect(page.getByTestId('past').getByRole('status')).toHaveText('Copied');
  const link = await page.evaluate(() => navigator.clipboard.readText());
  await open(page);
  await expect(page.getByTestId('past')).toHaveCount(0);
  await page.goto(link);
  await expect(page.getByTestId('past')).toContainText('Wed 13 Jan, 15:00');
  await expect(questions(page)).toBeVisible();
  await page.evaluate(() => { navigator.clipboard.writeText = () => Promise.reject(new Error('no')); });
  await page.getByTestId('past').getByRole('button', { name: 'Copy the link' }).click();
  await expect(page.getByTestId('past').getByRole('status')).toHaveText('Take it from the address of this page');
});

test('several of them: the count is said at the top, on Home too, and in the past it is not said', async ({ page }) => {
  const now = at(14, 22); // 4 and 10 are in work, and 5 waits for its proof
  project({ ...courseOf('shop', now), alone: [{ ticket: 4, who: 'eli', why: 'stopped' }, { ticket: 10, who: 'ben', why: 'waits', since: iso(now - 60_000), needs: true }] });
  await open(page, { now });
  await expect(line(page)).toHaveText('Nobody works on 2 tickets that are in work.');
  await expect(q(page, 'still').getByRole('listitem').locator('.name')).toHaveText(['Piece 10', 'Piece 4', 'Piece 5']); // what waits for the person is the first, however short
  const before = await page.getByTestId('hero').getByRole('img').boundingBox();
  await page.getByRole('slider').fill(String(at(13, 15)));
  await expect(page.getByTestId('past')).toBeVisible();
  await expect(line(page)).toBeHidden();
  await expect(questions(page)).not.toContainText('Nobody works');
  await page.getByRole('button', { name: 'Back to now' }).click();
  expect((await page.getByTestId('hero').getByRole('img').boundingBox())!.y, 'the picture is where it was').toBe(before!.y);
  await show(page, 'Home');
  await expect(line(page)).toHaveText('Nobody works on 2 tickets that are in work.');
});

test('one length means one amount in all rows of a chart, whatever stands beside it', async ({ page }) => {
  for (const wide of [390, 1360]) {
    await page.setViewportSize({ width: wide, height: 860 });
    project({ ...courseOf('shop', ALONE), alone: [{ ticket: 7, who: 'ben', why: 'stopped' }] });
    api.waited = () => ({ open: 0, days: [{ day: '2027-01-15', asked: 1, hours: 3 }, { day: '2027-01-16', asked: 0, hours: 0 }] });
    await open(page, { now: ALONE });
    await expect(q(page, 'me')).toBeVisible();
    const read = () => questions(page).evaluate((el) => [...el.querySelectorAll('ul:not(.squares, .lanes, .flow ul)')].map((ul) => [...ul.querySelectorAll('li')].map((li) => {
      const track = li.querySelector('.track')!.getBoundingClientRect(), bar = li.querySelector('i'), line = li.querySelector('em');
      return { from: track.x, wide: track.width, bar: bar ? bar.getBoundingClientRect().width : 0, line: line?.getBoundingClientRect().x, says: li.querySelector('.says')!.textContent };
    })));
    const [still, me, ...none] = await read();
    await on(page, 'Quality');
    const [stops] = await read();
    await on(page, 'Speed and cost');
    const [models, used, long, ...more] = await read();
    expect([none, more], 'no other chart').toEqual([[], []]);
    const charts = [still, me, stops, models, used, long];
    for (const rows of charts) for (const key of ['from', 'wide', 'line'] as const) expect(new Set(rows.map((r) => (r[key] === undefined ? '' : Math.round(r[key]!)))).size, `${wide}: ${key} of ${JSON.stringify(rows)}`).toBe(1);
    const tokens = models.map((r) => r.bar / Number(r.says!.match(/\d+/)![0]));
    expect(Math.max(...tokens) / Math.min(...tokens)).toBeLessThan(1.02);
    expect(me.map((r) => r.bar > 0), 'nothing has no bar').toEqual([true, false]);
  }
});

test('when an agent stops, the page asks at once what nobody works on', async ({ page }) => {
  project(courseOf('shop', ALONE));
  await open(page, { now: ALONE });
  await expect(line(page)).toHaveCount(0);
  api.course.shop = { ...api.course.shop, alone: [{ ticket: 7, who: 'ben', why: 'stopped' }] };
  api.sessions = api.sessions.map((s: any) => (s.name === 'ben' ? { ...s, exited: true } : s));
  await expect(line(page)).toHaveText('Nobody works on 1 ticket that is in work. ben is stopped.', { timeout: 10_000 }); // and not after a minute
});

test('what the project does not know is said so', async ({ page }) => {
  const { checks, cost, ...rest } = courseOf('shop', at(11, 17)) as any;
  project({ ...rest, checks: { names: [], rows: [] }, cost: { names: [], rows: [] } });
  api.waited = () => ({ open: 0, days: Array.from({ length: 7 }, (_, i) => ({ day: `2027-01-0${5 + i}`, asked: 0, hours: 0 })) });
  await open(page, { now: at(11, 17) });
  await expect(q(page, 'still')).toContainText('How long a ticket usually takes here can be said after five');
  await expect(q(page, 'me')).toContainText('Nothing waits for you. In the last 7 days no agent asked you anything.');
  await on(page, 'Speed and cost');
  await expect(q(page, 'cost')).toContainText('No agent has told how many tokens it used, so nobody knows.');
  await expect(q(page, 'cost').getByRole('list')).toHaveCount(0);
  await on(page, 'Quality');
  await expect(q(page, 'good')).toBeVisible();
  await expect(q(page, 'good')).not.toContainText('push');
  await on(page, 'Progress');
  project({ ...courseOf('shop', at(11, 17)), alone: undefined, models: undefined, checks: undefined, cost: undefined }); // an Agenity from before
  await page.reload();
  await expect(q(page, 'still')).toBeVisible();
});

for (const [width, height] of [[390, 844], [720, 1000], [1360, 860]])
  for (const theme of ['light', 'dark'])
    test(`the questions can be read and tapped, ${width} wide, ${theme}`, async ({ page }, info) => {
      await page.setViewportSize({ width, height });
      const shoot = async (name: string) => {
        expect(await paleTexts(page, '.project'), name).toEqual([]);
        expect(await page.evaluate(() => document.documentElement.scrollWidth), name).toBeLessThanOrEqual(width);
        const [wideTap, highTap] = await questions(page).locator('.lanes button').evaluateAll((all) => ['width', 'height'].map((side) => Math.min(...all.map((b) => Math.round(parseFloat(getComputedStyle(b, '::after')[side as 'width']))))));
        expect(Math.min(wideTap, highTap), `${name}: what belongs to a bar of a lane for a finger`).toBeGreaterThanOrEqual(44);
        for (const b of await questions(page).locator('button:not(.lanes button)').all()) { const box = (await b.boundingBox())!; expect(Math.min(box.height, box.width), `${name}: ${await b.innerText()}`).toBeGreaterThanOrEqual(44); }
        const all = (await page.getByTestId('project-page').boundingBox())!;
        await page.setViewportSize({ width, height: Math.ceil(all.height) + 400 });
        await page.screenshot({ path: info.outputPath(`${name}.png`) });
        await page.setViewportSize({ width, height });
      };
      api.waited = () => ({ open: 1, days: Array.from({ length: 7 }, (_, i) => ({ day: `2027-01-${10 + i}`, asked: [0, 2, 1, 0, 4, 0, 1][i], hours: [0, 3, 0.4, 0, 11, 0, 1.5][i] })) });
      project({ ...courseOf('shop', ALONE), when: { at: iso(ALONE), likely: iso(at(18, 5)), safe: iso(at(18, 22)), held: 17, of: 20, ends: Array.from({ length: 200 }, (_, i) => Math.round(20 + 18 * Math.sqrt(i / 60) + (i > 185 ? (i - 185) * 5 : 0))) },
        alone: [{ ticket: 9, who: 'ada', why: 'waits', since: iso(ALONE - 3 * 3_600_000), needs: true }, { ticket: 7, who: 'ben', why: 'rests', until: iso(at(17, 2, 30)) }] });
      await open(page, { theme, now: ALONE });
      await expect(q(page, 'me')).toBeVisible();
      await shoot('questions');
      await on(page, 'Quality');
      await shoot('questions-quality');
      await on(page, 'Speed and cost');
      await shoot('questions-cost');
      await on(page, 'Progress');
      const { now, answer } = datedOf('year', -1);
      project(answer);
      await page.clock.setFixedTime(now);
      await page.reload();
      await expect(q(page, 'when')).toBeVisible();
      await shoot('questions-year');
      await on(page, 'Speed and cost');
      await shoot('questions-year-cost');
    });
