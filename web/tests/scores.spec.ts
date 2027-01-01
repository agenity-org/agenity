// How good a project is (docs/adr/0047): the shape and the list at Home under Quality, the page of each score, and the one line on Home. The numbers come from
// scores.json, which the daemon's own counting writes; what is said here beside them was calculated by hand from the rules.
import { expect, test, type Page } from '@playwright/test';
import { AXES, changesOf, pieces, scoresAt, unpackScores, wayOf } from '../src/lib/scores.js';
import { w } from '../src/words/index.js';
import { paleTexts } from './contrast';
import { REPO, scoredNow, scoredOf, scoresOf } from './courses';
import { bar } from './page';
import { WORK, middle, speedOf } from './speed';
import { agent, standIn, type StandIn } from './stand-in';

test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
let api: StandIn;
let pageErrors: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

type Name = 'shop' | 'young' | 'long';
async function open(page: Page, name: Name, { to = '#/home/quality', theme = 'light', at = 0, answer = scoredOf(name) as any } = {}) {
  api.sessions = [agent('lea', { team: 'shop', repo_url: REPO, plan: { goal: 'A shop' } }), agent('ada', { team: 'shop', repo_url: REPO })];
  api.raci.shop = { team: 'shop', lead: 'lea', goal: 'Build the shop.', who: [{ name: 'person' }, { name: 'lea', leads: true }, { name: 'ada' }], rows: [] };
  api.progress.shop = { repo: REPO, server: 'GitHub', tickets: [], agents: [] };
  api.home.shop = { says: 'It goes on.', lead: 'lea', proven: 1, of: 2, work: [], news: [] };
  api.course.shop = answer;
  await page.clock.setFixedTime(scoredNow(name));
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/?project=shop${at ? `&at=${new Date(at).toISOString()}` : ''}${to}`);
  await expect(bar(page)).toBeVisible();
}
const part = (page: Page) => page.getByTestId('q-scores');
const row = (page: Page, axis: string) => part(page).getByTestId(`score-${axis}`);
const sheet = (page: Page) => page.getByTestId('score-sheet');
const made = (page: Page, id: string) => sheet(page).getByTestId(`part-${id}`);
const day = (d: number, h = 0, month = 0) => Date.UTC(2027, month, d, h - 4); // on the clock of Muscat

test('six scores stand there with what takes the most from each, and no number over all of them', async ({ page }) => {
  await open(page, 'shop');
  await expect(part(page).getByRole('listitem').getByRole('link')).toHaveCount(6);
  const names = await part(page).getByRole('listitem').getByRole('link').evaluateAll((all) => all.map((a) => a.getAttribute('aria-label')));
  expect(names).toEqual([
    'Plan: 69 of 100. Loses most through tickets that do not say when they are proven.',
    'Code: 79 of 100. Loses most through lines that stand there twice.',
    'Security: 71 of 100. Loses most through known weak spots in libraries.',
    'Pace: 62 of 100. Loses most through the time that a ticket takes.',
    'Tokens: 77 of 100. Loses most through the tokens for what is proven.',
    'Proof: 62 of 100. Loses most through work that was not right at the first try.',
  ]);
  await expect(part(page).getByRole('heading')).toHaveText(['How good is it?']);
  await expect(part(page)).toContainText('there is no number over all of them');
  // The table has the same numbers, for each day that is over.
  await part(page).getByText('The numbers as a table').click();
  const rows = part(page).getByRole('row');
  await expect(rows).toHaveCount(1 + 1 + 9);
  await expect(rows.nth(1)).toHaveText('Now697971627762');
  await expect(rows.nth(2)).toHaveText('Mon 18 Jan637695625067');
  await expect(rows.last()).toHaveText('Sun 10 Jan85no scoreno scoreno scoreno scoreno score');
});

/** Where the points of the shape are, as parts of the way from the middle to the edge. */
const shape = (page: Page) => page.getByTestId('spider').evaluate((e) => {
  const rings = [...e.querySelectorAll('path.ring')].map((p) => (p.getAttribute('d') ?? '').match(/-?[\d.]+/g)!.map(Number)), [cx, cy] = rings[4];
  const edge = Math.hypot(rings[4][2] - cx, rings[4][3] - cy);
  return {
    points: [...e.querySelectorAll('circle')].map((c) => [c.dataset.axis!, Math.round((Math.hypot(+c.getAttribute('cx')! - cx, +c.getAttribute('cy')! - cy) / edge) * 100)]),
    line: e.querySelector('path.line')!.getAttribute('d')!, area: e.querySelector('path.area')!.getAttribute('d')!, middle: `${cx} ${cy}`, hidden: e.querySelector('svg')!.getAttribute('aria-hidden'),
  };
});

test('each point of the shape is as far from the middle as its score says', async ({ page }) => {
  await open(page, 'shop');
  const is = await shape(page);
  expect(is.points).toEqual([['plan', 69], ['code', 79], ['security', 71], ['pace', 62], ['tokens', 77], ['proof', 62]]);
  expect(is.line).toMatch(/^M[^M]*Z$/); // one closed line
  expect(is.hidden).toBe('true');
});

test('what is not measured is a gap with its reason: no point, no line over it, no zero', async ({ page }) => {
  await open(page, 'young');
  await expect(row(page, 'plan')).toHaveAttribute('aria-label', /^Plan: 23 of 100\./); // 0 and 0 and 100 with the weights 30, 20 and 15
  for (const [axis, why] of Object.entries({ code: 'No check has measured it yet.', security: 'No check has measured it yet.', pace: 'It takes 3 days of work. So far: 0.', tokens: 'No agent has told how many tokens it used.', proof: 'It takes 5 proven tickets. So far: 0.' })) {
    await expect(row(page, axis), axis).toContainText(why);
    await expect(row(page, axis), axis).toHaveAttribute('aria-label', new RegExp(`^${w.scores.axis[axis as 'code']}: no score\\.`));
  }
  const is = await shape(page);
  expect(is.points).toEqual([['plan', 23]]);
  expect(is.line).toMatch(/^M[\d. ]+L[\d. ]+$/); // from the middle to the one point, and to no other
  expect(is.area).toBe('');
  await expect(part(page).locator('.way'), 'one day is no way').toHaveCount(0);

  // One gap between others: the line stops on both sides of it.
  const answer = scoredOf('shop'), code = answer.scores.now[1];
  Object.assign(code, { score: null, low: undefined, gap: 'quality.coverage' });
  Object.assign(code.parts[0], { score: null, why: 'no_tests' });
  api.course.shop = answer;
  await page.clock.setFixedTime(scoredNow('shop'));
  await page.reload();
  await expect(row(page, 'code')).toContainText('The project has no tests that a program can run.');
  const open_ = await shape(page);
  expect(open_.points.map(([axis]) => axis)).toEqual(['plan', 'security', 'pace', 'tokens', 'proof']);
  const lines = open_.line.split('M').filter(Boolean);
  expect(lines.filter((l) => !l.startsWith(open_.middle)).length, 'from Security over Pace, Tokens and Proof to Plan').toBe(4);
  expect(lines.filter((l) => l.startsWith(open_.middle)).length, 'and from the middle to the two beside the gap').toBe(2);
});

test('the page of a score has its numbers, the rule, its way and the tickets behind it', async ({ page }) => {
  await open(page, 'shop');
  await row(page, 'security').click();
  await expect(page).toHaveURL(/#\/score\/security$/);
  await expect(sheet(page).getByRole('heading', { level: 2 })).toHaveText('Security');
  await expect(sheet(page)).toContainText('71 of 100');
  await expect(sheet(page)).toContainText('A week before: no score.');
  await expect(sheet(page)).toContainText('One that is critical, or any secret, holds it at 40 or below.');
  await expect(sheet(page)).toContainText('100 does not mean that nobody can break in.');
  // 100 less 3 times 20, once 5 and twice 1 is 33; 100; 100 less 5 and twice 1 is 93. With the weights 40, 30 and 30 that is 71.
  await expect(made(page, 'security.known')).toContainText('33');
  await expect(made(page, 'security.known')).toContainText('3 high, 1 medium and 2 low, in 84 libraries');
  await expect(made(page, 'security.known')).toContainText('Weight 40 of 100. Takes away 40 for each critical one, 20 for each high one, 5 for each medium one, 1 for each low one and 5 for each one without a grade.');
  await expect(made(page, 'security.known')).toContainText('Counted Tue 19 Jan, 15:10 with osv. The list of weak spots is of Tue 19 Jan.');
  await expect(made(page, 'security.known')).toContainText('#21, in work');
  await expect(made(page, 'security.secrets')).toContainText('None');
  await expect(sheet(page)).toContainText('Made by version 1 of the rules.');
  await made(page, 'security.known').getByRole('button', { name: 'Piece 21' }).click();
  await expect(page).toHaveURL(/#\/ticket\/21$/);

  await page.goto(`${api.url}/app/?project=shop#/score/code`);
  // 3,020 of 4,200 lines are 71.9 of 100; between 20 and 80 that is 87. 22 places in 9,800 lines are 2.2 in 1,000; between 20 and none that is 89.
  await expect(made(page, 'quality.coverage')).toContainText('3,020 of 4,200 lines');
  await expect(made(page, 'quality.coverage').locator('.score')).toHaveText('87');
  await expect(made(page, 'quality.lint')).toContainText('22 places in 9,800 lines');
  await expect(made(page, 'quality.lint')).toContainText('None is 100, 20 in 1,000 lines or more is 0.');
  await expect(made(page, 'quality.lint').locator('.score')).toHaveText('89');
  await expect(sheet(page)).toContainText('In which files it is, the checks of the project say, not this page.');

  await page.goto(`${api.url}/app/?project=shop#/score/plan`);
  await expect(sheet(page)).toContainText('It does not say whether the plan is wise.');
  await expect(made(page, 'plan.needs')).toContainText('No ticket says yet what it needs.');
  await expect(made(page, 'plan.needs')).toContainText('No score');
  await expect(made(page, 'plan.proof').locator('.tickets li')).toHaveText([/^\s*Piece 22\s*#22$/, /^\s*Piece 23\s*#23$/]);
});

// The daemon has the worst first, and what is set aside where its grade is.
const FOUND = [
  { kind: 'secret', rule: 'aws-access-token', file: 'server/keys.ts', line: 12, level: 'high', words: 'A secret stands here (aws-access-token).', repair: 'Take it out and give it to the program from outside, as a setting.', ticket: 21 },
  { kind: 'library', rule: 'GHSA-1', file: 'package-lock.json', level: 'high', words: 'lodash 4.17.20 has a known vulnerability (GHSA-1): Command injection.', repair: 'Take lodash 4.17.21 or newer.', library: 'lodash', version: '4.17.20', until: '2027-02-28' },
  { kind: 'code', rule: 'sql', file: 'server/a/folder/with/a/long/name/that/goes/on/and/on/orders-of-the-customers.go', line: 208, level: 'medium', words: 'A value is written into the text of an SQL statement, so whoever chooses the value writes the statement.' },
  ...Array.from({ length: 10 }, (_, i) => ({ kind: 'library', rule: `GHSA-${i + 2}`, file: 'package-lock.json', level: i < 8 ? 'low' : 'unrated', words: `ms 0.${i}.0 has a known vulnerability (GHSA-${i + 2}): It is slow.` })),
];
for (const [width, theme] of [[390, 'light'], [390, 'dark'], [1360, 'light'], [1360, 'dark']] as const)
  test(`Security names each finding with its file and line, the worst first, ${width} ${theme}`, async ({ page }, info) => {
    await page.setViewportSize({ width, height: 900 });
    api.found.shop = { commit: 'c1', at: '2027-01-19T11:10:00Z', findings: FOUND };
    await open(page, 'shop', { to: '#/score/security', theme });
    const all = sheet(page).getByRole('list', { name: 'What was found' }), one = all.getByRole('listitem');
    await expect(sheet(page)).toContainText('In the main branch, the worst first. Programs looked last on Tue 19 Jan, 15:10.');
    await expect(one).toHaveCount(10);
    await expect(one.nth(0)).toContainText('High. A secret stands here (aws-access-token).');
    await expect(one.nth(0)).toContainText('server/keys.ts:12');
    await expect(one.nth(1)).toContainText('Medium. A value is written into the text of an SQL statement');
    await expect(one.nth(1)).toContainText('orders-of-the-customers.go:208');
    expect(await sheet(page).evaluate((e) => e.scrollWidth <= e.clientWidth), 'a long name breaks').toBe(true);
    await all.scrollIntoViewIfNeeded();
    await sheet(page).getByRole('heading', { name: 'What was found' }).scrollIntoViewIfNeeded();
    expect(await paleTexts(page, '[data-testid="score-sheet"]')).toEqual([]);
    await page.screenshot({ path: info.outputPath(`found-${width}-${theme}.png`) });
    await sheet(page).getByRole('button', { name: 'Show all 13' }).click();
    await expect(one).toHaveCount(13);
    await expect(one.nth(11)).toContainText('Without a grade. ms 0.9.0');
    await expect(one.nth(12)).toContainText('High, set aside until Sun 28 Feb. lodash 4.17.20'); // at the end, for somebody has decided about it
    await one.nth(0).getByRole('button', { name: 'Ticket 21' }).click();
    await expect(page).toHaveURL(/#\/ticket\/21$/);
  });

test('where nothing was found Security says so, and where nobody has looked it says nothing of it', async ({ page }) => {
  api.found.shop = { commit: 'c1', at: '2027-01-19T11:10:00Z', findings: [] };
  await open(page, 'shop', { to: '#/score/security' });
  await expect(sheet(page)).toContainText('Nothing was found.');
  api.found.shop = { ...api.found.shop, gaps: { code: 'took_too_long' } };
  await page.reload();
  await expect(sheet(page)).toContainText('Nothing was found where a program has looked.');
  api.found.shop = undefined;
  await page.reload();
  await expect(sheet(page)).toContainText('What it is made of');
  await expect(sheet(page)).not.toContainText('What was found');
});

test('a critical weak spot holds Security, and the page says so, also while the rest is not measured', async ({ page }) => {
  const answer = scoredOf('shop'), is = answer.scores.now[2];
  Object.assign(is, { score: 40, held: 'security.known', low: 'security.known' });
  Object.assign(is.parts[0], { score: 60, n: 1, by: { critical: 1 } });
  Object.assign(is.parts[2], { score: null, why: 'took_too_long' });
  await open(page, 'shop', { answer });
  await expect(row(page, 'security')).toContainText('Not over 40 because of a critical weak spot in a library');
  await row(page, 'security').click();
  await expect(sheet(page)).toContainText('Not over 40 because of a critical weak spot in a library.');
  await expect(made(page, 'security.code')).toContainText('It took too long and was ended.');
});

test('many tickets behind a number: the first ones, then all, and how many more there are', async ({ page }) => {
  await open(page, 'long', { to: '#/score/proof' });
  const first = made(page, 'proof.first');
  await expect(first.locator('.tickets li')).toHaveCount(6);
  await first.getByRole('button', { name: 'Show all 30' }).click();
  await expect(first.locator('.tickets li')).toHaveCount(30);
  await expect(first).toContainText('And 40 more.'); // 70 of the 270 came back
});

test('the way of a score: each day with the arrow keys, a dashed day where it is counted in another way, and as a table', async ({ page }) => {
  await open(page, 'long', { to: '#/score/code' });
  const way = sheet(page).getByRole('group', { name: /^Code on each day from Sat 23 Jan to Sat 20 Mar/ }), says = way.getByRole('status');
  await expect(way.locator('path.change')).toHaveCount(2);
  await expect(sheet(page)).toContainText('3 Mar: “Break the rules of the project” is counted in another way. What was before stays as it was.');
  await expect(sheet(page)).toContainText('11 Mar: new rules for the scores. What was before stays as it was.');
  await way.focus();
  await page.keyboard.press('ArrowLeft');
  await expect(says).toHaveText('70 of 100Now');
  await page.keyboard.press('ArrowLeft');
  await expect(says).toHaveText('68 of 100Fri 19 Mar');
  await page.keyboard.press('Home');
  await expect(says).toContainText('Sat 23 Jan');
  await page.keyboard.press('Escape');
  await expect(sheet(page)).toHaveCount(0);

  await page.goto(`${api.url}/app/?project=shop#/score/security`);
  await expect(sheet(page).locator('path.change')).toHaveCount(1); // the other linter does not count here
  await sheet(page).getByText('The numbers as a table').click();
  await expect(sheet(page).getByRole('row')).toHaveCount(1 + 1 + 56);
});

test('with the keyboard alone: to a score, into its page and back to where one was', async ({ page }) => {
  await open(page, 'shop');
  await row(page, 'pace').focus();
  await page.keyboard.press('Enter');
  await expect(sheet(page)).toBeVisible();
  expect(await sheet(page).evaluate((e) => e.contains(document.activeElement) || e.closest('dialog')?.contains(document.activeElement))).toBe(true);
  await page.keyboard.press('Escape');
  await expect(sheet(page)).toHaveCount(0);
  await expect(page).toHaveURL(/#\/home\/quality$/);
  await expect(row(page, 'pace')).toBeFocused();
  // The shape is for a pointer: it is no stop on the way.
  expect(await page.getByTestId('spider').locator('a, button, [tabindex]').count()).toBe(0);
  await page.getByTestId('spider').locator('[data-wedge="tokens"] .name').click();
  await expect(page).toHaveURL(/#\/score\/tokens$/);
});

test('at an earlier moment it has the scores of the last day that was over then, and nothing of now', async ({ page }) => {
  await open(page, 'shop', { at: day(16, 20) });
  await expect(part(page)).toContainText('As it was when Fri 15 Jan ended.');
  await expect(row(page, 'pace')).toHaveAttribute('aria-label', 'Pace: 75 of 100.');
  expect((await shape(page)).points).toEqual([['plan', 63], ['code', 68], ['security', 95], ['pace', 75], ['tokens', 94], ['proof', 89]]);
  await row(page, 'security').click();
  await expect(sheet(page)).toContainText('95 of 100');
  await expect(sheet(page)).toContainText('Which tickets are behind a number is said only for now.');
  await expect(sheet(page).locator('.tickets')).toHaveCount(0);
  await expect(sheet(page).getByRole('group', { name: 'Security on each day' })).toHaveAttribute('aria-label', /to Fri 15 Jan, from 0 to 100/);
  await expect(sheet(page)).not.toContainText(/19 Jan|71 of 100/);

  // A gap of then has its reason too, and no number that nobody noted.
  await page.goto(`${api.url}/app/?project=shop&at=${new Date(day(14, 20)).toISOString()}#/home/quality`);
  await page.reload();
  await expect(row(page, 'pace')).toHaveAttribute('aria-label', 'Pace: no score. Too early.');
  await expect(part(page)).not.toContainText(/NaN|undefined/);

  await page.goto(`${api.url}/app/?project=shop&at=${new Date(day(10, 21)).toISOString()}#/home/quality`);
  await page.reload();
  await expect(part(page)).toContainText('No day was over by then, so there is no score of it.');
  await expect(part(page).getByTestId('spider')).toHaveCount(0);
});

test('a moment that is older than the scores says so', async ({ page }) => {
  await open(page, 'long', { at: day(15, 20) });
  await expect(part(page)).toContainText('The scores go back 8 weeks, and this moment is older.');
});

test('Home has one line, and only when a score fell: which, why, and what is being done', async ({ page }) => {
  await open(page, 'shop', { to: '#/' });
  const line = page.getByTestId('home-fell');
  await expect(line).toHaveText('Security fell from 95 to 71 in 6 days, because of known weak spots in libraries. In work for it: #21. See why');
  await line.getByRole('link', { name: 'See why' }).click();
  await expect(sheet(page).getByRole('heading', { level: 2 })).toHaveText('Security');

  const calm = scoredOf('shop');
  delete calm.scores.fell;
  api.course.shop = calm;
  await page.goto(`${api.url}/app/?project=shop#/`);
  await page.reload();
  await expect(page.getByTestId('hero')).toContainText('points proven');
  await expect(line).toHaveCount(0);

  api.course.shop = scoredOf('shop');
  await page.goto(`${api.url}/app/?project=shop&at=${new Date(day(16, 20)).toISOString()}#/`);
  await page.reload();
  await expect(page.getByTestId('past')).toBeVisible();
  await expect(line).toHaveCount(0);
});

test('a project without a single ticket says how to begin, and shows no empty chart', async ({ page }, info) => {
  await open(page, 'shop', { answer: { cards: [], repo: REPO, server: 'GitHub', alone: [], course: { at: [], lines: {}, ways: [] } } });
  await expect(page.locator('#content')).toContainText('No tickets yet');
  await expect(part(page)).toHaveCount(0);
  await page.screenshot({ path: info.outputPath('scores-empty.png') });
  await page.goto(`${api.url}/app/?project=shop#/score/plan`);
  await expect(sheet(page)).toContainText('There is no score yet.');
  await page.waitForTimeout(350);
  await page.screenshot({ path: info.outputPath('score-empty.png') });
});

test('a project whose Agenity knows no scores has no such part, and an address that names none says so', async ({ page }) => {
  const { scores: _, ...older } = scoredOf('shop');
  await open(page, 'shop', { answer: older });
  await expect(page.getByTestId('questions')).toBeVisible();
  await expect(part(page)).toHaveCount(0);
  await page.goto(`${api.url}/app/?project=shop#/score/beauty`);
  await expect(sheet(page)).toContainText('There is no score of this name. Home has all of them, under Quality.');
  await page.goto(`${api.url}/app/?project=shop#/score/plan`);
  await expect(sheet(page)).toContainText('There is no score yet.');
});

test('a server that is slow, and one that does not answer: the page of a score waits, and says it', async ({ page }) => {
  // The page also asks by itself: 0.3 s after news, and 3 s after a miss. The first is over before the click and the second does not come here, so it is the click that brings the answer.
  await page.addInitScript(() => { const later = window.setTimeout; (window as any).setTimeout = (f: any, ms = 0, ...rest: any[]) => later(f, ms < 2500 ? ms : 1e9, ...rest); });
  const clicked = () => page.evaluate(() => (window as any).clicked === true);
  let asks = 0, missed = 0;
  await page.route('**/api/v1/teams/shop/course*', async (r) => { if (await clicked()) return r.continue(); asks++; await new Promise((go) => setTimeout(go, 1500)); await r.abort(); asks--; missed = Date.now(); });
  await open(page, 'shop', { to: '#/score/plan' });
  await expect(sheet(page).getByRole('heading', { level: 2 })).toHaveText('Plan');
  await expect(sheet(page)).not.toContainText(/of 100|There is no score/);
  const again = sheet(page).getByRole('button', { name: /again/i });
  await expect(again).toBeVisible();
  await expect.poll(() => asks === 0 && Date.now() - missed > 600).toBe(true);
  await page.evaluate(() => document.addEventListener('click', () => { (window as any).clicked = true; }, { capture: true }));
  await again.click();
  await expect(sheet(page)).toContainText('69 of 100');
});

test('the answer goes on: new days come behind the old ones, and an answer without scores changes none', () => {
  const all = scoresOf('long'), days = all.days;
  const first = unpackScores({ ...all, days: days.slice(0, 50) });
  const more = unpackScores({ ...all, days: days.slice(49), rules: undefined }, first);
  expect(more!.days.map((d: any) => d.day)).toEqual(days.map(([d]: [string]) => d));
  expect(unpackScores(undefined, more)).toBe(more);
  expect(unpackScores(undefined)).toBeNull();
  // Each day has the rules by which it was made.
  expect(more!.days.find((d: any) => d.day === '2027-03-10')!.version).toBe(2);
  expect(more!.days.find((d: any) => d.day === '2027-03-11')!.version).toBe(3);
  expect(scoresAt(more, day(5, 12, 2))!.rule.version).toBe(2);
  expect(changesOf(more, 'code', 0).map((c: any) => [c.day, c.parts, c.all])).toEqual([['2027-03-03', ['quality.lint'], false], ['2027-03-11', [], true]]);
  expect(changesOf(more, 'plan', day(5, 12, 2))).toEqual([]);
});

test('In one go is a score like the others: the number, what it is made of, the tickets behind it, and no colour while too few are finished', async ({ page }) => {
  await open(page, 'long');
  await expect(row(page, 'once')).toHaveAttribute('aria-label', 'In one go: 77 of 100. Loses most through work that went on after a red check or came back.');
  await expect(part(page).getByTestId('spider').locator('circle.few')).toHaveCount(0);
  await row(page, 'once').click();
  await expect(page).toHaveURL(/#\/score\/once$/);
  await expect(sheet(page).getByRole('heading', { level: 2 })).toHaveText('In one go');
  // 1,197,167 of 5,306,265 tokens are 22.6 of 100.
  await expect(made(page, 'once.again')).toContainText('1.2 million of 5.3 million tokens');
  await expect(made(page, 'once.again')).toContainText('Weight 100 of 100. None is 100, 100 % is 0.');
  await expect(made(page, 'once.again').locator('.tickets li')).toHaveCount(3);
  await expect(made(page, 'once.repairs')).toContainText('It explains the number and does not count itself.');
  await expect(made(page, 'once.repairs').locator('.score, .track')).toHaveCount(0);
  await expect(made(page, 'once.read')).toContainText('Not measured: no agent here has told which files it reads.');
  await expect(made(page, 'once.tickets')).toContainText('9. Of fewer than 5 it has no colour');

  // Two finished tickets are too few to judge by.
  const answer = scoredOf('long') as any, is = answer.scores.now[6].parts.find((p: any) => p.part === 'once.tickets');
  Object.assign(is, { n: 2, score: 40 });
  api.course.shop = answer;
  await page.goto(`${api.url}/app/?project=shop#/home/quality`);
  await page.reload();
  await expect(row(page, 'once')).toHaveAttribute('aria-label', /^In one go: 77 of 100, 2 tickets finished\./);
  await expect(row(page, 'once')).toContainText('In one go');
  await expect(part(page)).toContainText('of 2 tickets');
  await expect(part(page).getByTestId('spider').locator('circle.few')).toHaveAttribute('data-axis', 'once');
  await row(page, 'once').click();
  await expect(sheet(page).locator('.is')).toHaveText('77 of 100, of 2 tickets');
});

test('a day of before the score "In one go" says that it has none of it', async ({ page }) => {
  const answer = scoredOf('long') as any, rules = answer.scores.rules, older = structuredClone(rules[0]);
  Object.assign(older, { version: 1, axes: older.axes.slice(0, 6) });
  rules.unshift(older);
  const gone = rules[1].axes[6].parts.length;
  for (const day of answer.scores.days.slice(0, 10)) { day[1] = 1; day[2] = day[2].slice(0, 6); day[3] = day[3].slice(0, -gone); }
  await open(page, 'long', { answer });
  await part(page).getByText('The numbers as a table').click();
  await expect(part(page).getByRole('row').last().locator('td')).toHaveCount(7);
  await expect(part(page).getByRole('row').last().locator('td').last()).toHaveText('no score');
  await page.goto(`${api.url}/app/?project=shop#/score/once`);
  await expect(sheet(page).getByRole('group', { name: /^In one go on each day/ })).toBeVisible();
  await expect(sheet(page)).not.toContainText(/NaN|undefined/);
});

test('a line stops at a gap and begins behind it', () => {
  const p = (at: number, score: number | null) => ({ at, score });
  expect(pieces([p(1, 5), p(2, 6), p(3, null), p(4, null), p(5, 7), p(6, null)])).toEqual([[p(1, 5), p(2, 6)], [p(5, 7)]]);
  const scores = unpackScores(scoresOf('shop'));
  expect(wayOf(scores, 'security', 0, scoredNow('shop')).map((d: any) => d.score)).toEqual([null, null, null, 95, 95, 95, 95, 95, 95, 71]);
});

test('every part, every reason and every axis has its words', () => {
  const words = w.scores, rules = scoresOf('long').rules.at(-1);
  expect(rules.axes.map((a: any) => a.axis)).toEqual(AXES);
  for (const a of rules.axes) {
    for (const say of [words.axis, words.rule, words.not] as Record<string, string>[]) expect(say[a.axis], a.axis).toBeTruthy();
    for (const p of a.parts) {
      expect(words.part(p.part), p.part).not.toBe(p.part);
      expect(words.low(p.part), p.part).not.toContain('something else');
      expect(words.scale(p), p.part).not.toMatch(/undefined|NaN/);
    }
  }
  const whys = ['none_open', 'all_done', 'unsaid', 'few', 'young', 'no_usual', 'idle', 'too_far', 'no_tokens', 'no_cache', 'not_yet', 'nothing_here', 'no_tests', 'no_linter', 'no_coverage', 'no_report', 'not_run', 'no_program', 'no_data', 'old_data', 'took_too_long', 'too_little_space', 'broke', 'unread'];
  for (const why of whys) expect(words.why({ why, part: 'proof.first', need: 3, have: 1 }), why).not.toMatch(/Nobody has measured|undefined/);
});

for (const [width, height] of [[390, 844], [720, 1000], [1440, 900]]) {
  for (const theme of ['light', 'dark']) {
    test(`it fits and can be read, ${width} wide, ${theme}`, async ({ page }, info) => {
      await page.setViewportSize({ width, height });
      const shoot = async (name: string, root: string) => {
        await page.mouse.move(width - 1, 1);
        await page.waitForTimeout(350);
        expect(await paleTexts(page, root), name).toEqual([]);
        expect(await page.evaluate(() => document.documentElement.scrollWidth), name).toBeLessThanOrEqual(width);
        expect(await page.evaluate((r) => [...document.querySelectorAll(`${r} :is(a, button, summary)`)].filter((e) => { const b = e.getBoundingClientRect(); return b.width > 2 && b.height < 43.5; }).map((e) => e.textContent!.trim()), root), `${name}: too small to tap`).toEqual([]);
        // No word of the shape lies on another one or leaves the page.
        if (root === '[data-testid="q-scores"]') expect(await page.getByTestId('spider').evaluate((s) => {
          const all = [...s.querySelectorAll('.axis text')].map((e) => e.getBoundingClientRect()), wide = document.documentElement.clientWidth;
          return all.filter((a, i) => a.left < 0 || a.right > wide || all.some((b, j) => i < j && a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom)).length;
        }), name).toBe(0);
        await page.screenshot({ path: info.outputPath(`${name}-${width}-${theme}.png`) });
      };
      for (const name of ['long', 'young'] as const) {
        await open(page, name, { theme });
        await page.reload();
        await part(page).scrollIntoViewIfNeeded();
        await part(page).getByText('The numbers as a table').click();
        await shoot(`scores-${name}`, '[data-testid="q-scores"]');
        await page.goto(`${api.url}/app/?project=shop#/score/plan`);
        await expect(sheet(page)).toBeVisible();
        await shoot(`score-${name}`, 'dialog');
      }
      await page.evaluate(() => { document.documentElement.dir = 'rtl'; });
      await shoot('score-rtl', 'dialog');
      await page.keyboard.press('Escape');
      await shoot('scores-rtl', '[data-testid="q-scores"]');
      await open(page, 'shop', { to: '#/', theme });
      await page.reload();
      await expect(page.getByTestId('home-fell')).toBeVisible();
      await shoot('home-fell', '[data-testid="home-fell"]');
    });
  }
}

test('without colours the shape and the way can still be seen', async ({ page }, info) => {
  await page.emulateMedia({ forcedColors: 'active' });
  await open(page, 'shop');
  const [line, ground] = await page.getByTestId('spider').evaluate((e) => [getComputedStyle(e.querySelector('.line')!).stroke, getComputedStyle(document.body).backgroundColor]);
  expect(line).not.toBe(ground);
  await page.goto(`${api.url}/app/?project=shop#/score/code`);
  await expect(sheet(page).locator('path.line').first()).toBeVisible();
  await page.waitForTimeout(350); // it has come up
  await page.screenshot({ path: info.outputPath('score-forced.png') });
});

test('in a project of 300 tickets the page of a score is there at once', async ({ page }) => {
  test.setTimeout(60_000);
  const speed = await speedOf(page);
  await open(page, 'long');
  await expect(part(page)).toBeVisible();
  const go = (hash: string, there: string) => page.evaluate(async ([hash, there]) => { location.hash = hash; while (!document.querySelector(there)) await (window as any).picture(); }, [hash, there]);
  const all: number[] = [];
  for (let i = 0; i < 5; i++) {
    all.push((await speed.weighs(() => go('#/score/plan', '[data-testid="part-plan.proof"]'))).pieces);
    await go('#/home/quality', '[data-testid="q-scores"]');
    await page.waitForTimeout(400);
  }
  console.log(`MEASURED ${JSON.stringify({ score: all })}`);
  expect(middle(all), 'the work until it stands').toBeLessThan(0.95 * WORK); // 0.54 to 0.85; twice the page takes 1.1 to 1.3
});
