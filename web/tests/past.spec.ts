// An earlier moment on Home and on State (docs/adr/0037): each part of the page is of that moment, or it is not there.
import { test, expect, type Page } from '@playwright/test';
import { courseOf, scoresOf } from './courses';
import { bar, show } from './page';
import { endAll, notBuilt, program, soon } from './program';
import { agent, standIn, type StandIn } from './stand-in';

let api: StandIn;
let pageErrors: string[];
test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
test.beforeEach(async ({ page }) => {
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await endAll();
  await api?.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const at = (day: number, hour: number, minute = 0) => Date.UTC(2027, 0, day, hour - 4, minute); // on the clock of Muscat
const NOW = at(16, 16), THEN = at(14, 22), OTHER = at(12, 9), DAY = 86_400_000;
const DATE = /2027-01-1\dT\d\d:\d\d:\d\d/;
const iso = (t: number) => new Date(t).toISOString();
const repo_url = 'https://github.com/example/app';

/** A project in which every part of both pages has something to say, now and at each moment before. What is of now has the word TODAY in it. */
async function shop(page: Page, others = false) {
  api = await standIn();
  const [lead, bob] = api.sessions = [agent('ann', { team: 'shop', repo_url, plan: { goal: 'x' } }), agent('bob', { team: 'shop', repo_url })];
  Object.assign(lead, { idle_seconds: 1, bytes_5m: 4000 });
  Object.assign(bob, { idle_seconds: 1, bytes_5m: 4000 });
  api.sessions.push(agent('cem', { team: 'shop', repo_url, halt: { kind: 'day', of: 'Models TODAY', most: 5, until: iso(NOW + DAY) } }));
  if (others) api.sessions.push(agent('eve', { team: 'bakery', plan: { goal: 'y' } }));
  api.home[''] = { says: 'Says TODAY', tickets: 'old', tickets_read: iso(NOW - 3 * 3_600_000), waited: [{ day: '2027-01-16', asked: 2, hours: 3 }], news: [{ id: 'n', kind: 'finished', team: 'shop', by: 'bob', text: 'Finished TODAY', at: iso(NOW - 600_000) }] };
  api.home.shop = {
    says: 'Says TODAY',    lead: 'ann', proven: 24, of: 32, tickets: 'old', tickets_read: iso(NOW - 3 * 3_600_000),
    work: [{ name: 'bob', team: 'shop', model: 'Model TODAY', ticket: { number: 12, title: 'Order page TODAY' }, step: 'Step TODAY', at: iso(NOW - 240_000) }],
    waited: [{ day: '2027-01-16', asked: 2, hours: 3 }], news: [{ id: 'n', kind: 'finished', team: 'shop', by: 'bob', text: 'Finished TODAY', at: iso(NOW - 600_000) }],
  };
  api.waited = (then) => ({ open: then ? 1 : 2, days: Array.from({ length: 7 }, (_, i) => ({ day: iso((Date.parse(then ?? '') || NOW) + (i - 6) * DAY).slice(0, 10), asked: i === 6 ? 3 : 0, hours: i === 6 ? 2 : 0 })) });
  api.kept = [{ id: 'k', text: 'Kept TODAY', files: [], kept: iso(NOW - DAY) }];
  api.tells('ann', 'question', 'Question TODAY', { why: 'Why TODAY', choices: ['Choice TODAY'], at: iso(NOW - 1_200_000) });
  api.tells('ann', 'decision', 'Decision TODAY', { at: iso(NOW - 1_200_000) });
  const drawing = api.tells('ann', 'look', 'Drawing TODAY', { at: iso(NOW - 1_200_000), files: [{ name: 'order.html', size: 9 }] });
  api.shown[drawing.id] = { 'order.html': '<p>x</p>' };
  const lasts = (t: number) => iso(t - 3_600_000);
  api.homeThen = (t) => ({
    lead: 'ann', proven: 5, of: 32, tickets: '', waited: [], for_you: 1, to_look_at: 1, at_work: 1,
    says: `Stood so at ${iso(t)}.`,
    questions: [{ id: 'q', kind: 'question', team: 'shop', from: 'ann', text: `Question of ${iso(t)}`, why: 'Why then', choices: ['Choice then'], at: lasts(t) }],
    look: [{ id: 'l', kind: 'look', team: 'shop', from: 'bob', text: `Drawing of ${iso(t)}`, at: lasts(t) }],
    work: [{ name: 'bob', team: 'shop', ticket: { number: 9, title: `Work of ${iso(t)}` }, since: lasts(t) }],
    news: [{ id: 'd', kind: 'decision', team: 'shop', by: 'ann', text: `Decision of ${iso(t)}`, at: lasts(t) }],
    ...(others ? { projects: [{ name: 'shop', lead: 'ann', says: `Project of ${iso(t)}`, for_you: 1, at_work: 1, to_look_at: 1, proven: 5, of: 32, unit: 'points' }] } : {}),
  });
  api.raci.shop = { team: 'shop', lead: 'ann', goal: 'Goal TODAY', who: [{ name: 'person' }, { name: 'ann', program: 'claude-code', leads: true }, { name: 'bob', program: 'opencode' }], rows: [{ role: 'tech-lead', name: 'Tech Lead TODAY', parts: { ann: 'AR', bob: 'I', person: 'I' } }] };
  api.progress.shop = {
    repo: repo_url, server: 'GitHub', tickets: [], undone: ['sent'], agents: [{ name: 'ann', program: 'claude-code', runs: true, worth_usd: 9.6 }],
    checks: { rounds: [{ id: 'r', branch: 'TODAY', commit: '0123456789', agent: 'bob', state: 'red', step: 'check TODAY', first_error: 'x', at: iso(NOW) }] },
  };
  api.economy = { now: iso(NOW), hands_over_by_itself: true, subscriptions: [{ id: 's', name: 'Subscription TODAY', agents: ['ann'], five_hours: { used_per_cent: 30 } }], agents: [{ name: 'ann', program: 'claude-code', runs: true, worth_usd: 9.6 }] };
  const when = { at: iso(NOW), likely: iso(NOW + 86_400_000), safe: iso(NOW + 2 * 86_400_000), held: 17, of: 20, ends: Array.from({ length: 200 }, (_, i) => 60_000 + 500 * i) };
  api.course.shop = { ...courseOf('shop', NOW), when, alone: [{ ticket: 9, who: 'ben', why: 'stopped' }], error: 'no', as_of: iso(NOW - 3 * 3_600_000), scores: scoresOf('shop', NOW) };
  await page.clock.setFixedTime(NOW);
  await page.addInitScript(() => { if (window === top) localStorage.setItem('chepherd-token', 'x'); });
}

/** Each part of the page with the words that one reads in it and in no smaller part. A part is what has a test ID, or a section. */
const parts = (page: Page) => page.locator('#content').evaluate((content) => {
  const keyOf = (e: Element) => (e as HTMLElement).dataset.testid ?? (e.tagName === 'SECTION' ? e.getAttribute('aria-labelledby') ?? e.getAttribute('aria-label') ?? 'a section without a name' : '');
  const seen = (e: Element) => e.checkVisibility({ visibilityProperty: true, opacityProperty: true });
  const partOf = (e: Element | null) => { while (e && e !== content && !keyOf(e)) e = e.parentElement; return e && e !== content ? keyOf(e) : 'the page'; };
  const all: Record<string, string[]> = {};
  const says = (e: Element, words: string | null) => { if (words?.trim()) (all[partOf(e)] ??= []).push(words.trim().replace(/\s+/g, ' ')); };
  for (const e of content.querySelectorAll('*')) {
    if (!seen(e)) continue;
    if (keyOf(e)) all[keyOf(e)] ??= [];
    for (const n of e.childNodes) if (n.nodeType === Node.TEXT_NODE) says(e, n.textContent);
    for (const name of ['aria-label', 'aria-valuetext', 'title', 'alt', 'placeholder']) says(e, e.getAttribute(name));
  }
  return Object.fromEntries(Object.entries(all).map(([k, words]) => [k, words.join(' ')]));
});
/** What a hand or the keyboard reaches. */
const reached = (page: Page) => page.locator('#content').evaluate((content) => [...content.querySelectorAll<HTMLElement>('button, a[href], input, select, textarea, summary, [tabindex="0"]')]
  .filter((e) => e.checkVisibility({ visibilityProperty: true }) && !(e as HTMLButtonElement).disabled && !e.closest('[inert]')).map((e) => (e.getAttribute('aria-label') ?? e.innerText).trim().replace(/\s+/g, ' ')));


/** Each part of these pages, and what it says at THEN. null: it is of now alone, so at an earlier moment it is not there.
 *  A new part is not in this list, and the test says so: write here what one reads in it at an earlier moment. */
const T = iso(THEN);
const HERO = {
  hero: /^How far the project is 15 of 30 points proven When it is done is counted from now, and not from an earlier moment\. 15 left: 7 in work, 3 wait for their proof, 5 not begun\. Burn-down since .*: 15 points left of 30, 3 of them built/,
  happened: /^What happened here .* Thu 14 Jan, 19:20$/,
  'hero-alone': null, end: null,
};
const HOME = {
  'home-you': 'Waited for you then 1 Only what nobody else can answer.',
  question: `ann · 21:00 Question of ${T} Why then`,
  'home-waited': null, 'home-old': null, rests: null,
  'home-look': 'To look at 1',
  look: `Drawing of ${T} · 21:00 bob`,
  'home-work': 'In work then 1',
  'home-works': 'B bob',
  'home-does': `#9 Work of ${T} since 21:00`,
  'home-is-new': 'What was new then What was new then',
  'home-fell': null,
  'home-news': `Decided: Decision of ${T} ann · 21:00`,
};
const PAGES: Record<string, { place: string; others?: boolean; says: Record<string, string | RegExp | null>; leads: string[] }> = {
  'Home of a project': {
    place: 'Home', says: { home: 'shop', ...HERO, ...HOME },
    leads: ['Go to a moment of the project', 'Replay', 'bob', 'B bob', `#9 Work of ${T}`, `Decided: Decision of ${T} ann · 21:00`],
  },
  'Home of all projects': {
    place: 'Home', others: true, says: {
      home: 'All projects Project How it was: Thursday, 22:00', 'home-says': `Stood so at ${T}.`, ...HOME, 'home-news': `Decided: Decision of ${T} ann · shop · 21:00`,
      question: `ann · shop · 21:00 Question of ${T} Why then`, look: `Drawing of ${T} · 21:00 bob · shop`, 'home-works': 'B bob · shop', 'home-projects': 'Your projects', 'home-project': `S shop Project of ${T}`,
    },
    leads: ['Project', 'bob · shop', `S shop Project of ${T}`, 'B bob · shop', `#9 Work of ${T}`, `Decided: Decision of ${T} ann · shop · 21:00`],
  },
  State: {
    place: 'State', says: {
      'the page': 'State shop', ...HERO, 'project-page': '', questions: '',
      'q-daily': /^How fast does it go\? 15 points proven in 5 days\. .* 0 2 4 6 5 10 Jan 11 Jan 12 Jan 13 Jan 14 Jan The numbers as a table$/,
      'q-still': /^What stands still\? .* Piece 5 9 hours ada, 3 points\. Waits for its proof\. Piece 4 7\.5 hours eli, 5 points\. Piece 10 3\.5 hours ben, 2 points\.$/,
      'q-scores': /^How good is it\? Six scores .* As it was when Wed 13 Jan ended\. The six scores\. .* 77 63 95 no score 87 no score The numbers as a table$/, spider: /^(Plan|Code|Security|Pace|Tokens|Proof|no score|[\d ])+$/,
      'score-plan': 'Plan: 77 of 100. Plan', 'score-code': 'Code: 63 of 100. Code', 'score-security': 'Security: 95 of 100. Security', 'score-tokens': 'Tokens: 87 of 100. Tokens',
      'score-pace': 'Pace: no score. Too early. Pace Too early.', 'score-proof': 'Proof: no score. Too few yet. Proof Too few yet.',
      'q-good': /^Is it right at the first try\? 3 of 4 proven tickets were right at the first try\. .* 5 of 6 were right at the first try\. .* Check 1$/,
      'q-cost': /^What does it cost\? A proven point took 333 thousand tokens\. .* In all it took 5\.2 million tokens\. .* Planning and talking 210 thousand$/,
      'q-me': /^Does it wait for me\? One question waited for you\. In the last 7 days you were asked 3 times\. Something waited for you for 2 hours\. .* Fri 8 nothing .* Thu 14 2 hours$/,
      'q-pile': /^Where does work pile up\? 10 points are begun and not proven: 7 in work and 3 wait for their proof\. .* Proven 15 Waits for proof 3 In work 7 Not begun 5 Thu 14 Jan, 22:00$/,
      'q-who': /^Who worked on what\? .* “Piece 10”, 3\.5 hours, still in work .* “Piece 5”, 6 hours /,
      'q-long': /^How long does a ticket take\? .* counted from all 4 proven tickets\. /,
      rests: null, 'q-when': null, checks: null, who: null, raci: null, Costs: null, 'Subscription TODAY': null,
    },
    leads: ['Go to a moment of the project', 'Replay', 'Plan: 77 of 100.', 'Code: 63 of 100.', 'Security: 95 of 100.', 'Pace: no score. Too early.', 'Tokens: 87 of 100.', 'Proof: no score. Too few yet.', 'The numbers as a table', 'What was proven on each day, in points. The arrow keys go from one day to the next.', 'The numbers as a table', 'Piece 5 9 hours', 'Piece 4 7.5 hours', 'Piece 10 3.5 hours', 'Piece 3', 'Piece 2', 'Piece 8',
      'Piece 1, came back once', '“Piece 2”, 8.5 hours', '“Piece 8”, 7 hours', '“Piece 10”, 3.5 hours, still in work', '“Piece 1”, 28 hours', '“Piece 4”, 7.5 hours, still in work', '“Piece 3”, 2.5 hours', '“Piece 1”, 24 hours', '“Piece 5”, 6 hours'],
  },
};

for (const [name, { place, others, says, leads }] of Object.entries(PAGES)) {
  test(`at an earlier moment each part of it is of that moment, or it is not there: ${name}`, async ({ page }, info) => {
    await shop(page, others);
    await page.goto(`${api.url}/app/`);
    await expect(bar(page)).toBeVisible();
    await show(page, place);
    let now: Record<string, string> = {};
    await expect.poll(async () => { now = await parts(page); return Object.keys(says).filter((k) => says[k] === null && !(k in now) && !(k === 'home-old' && !others) && !(k === 'home-fell' && others)); }, { message: 'what is of now alone stands there now' }).toEqual([]);
    expect(Object.values(now).filter((words) => words.includes('TODAY')).length, 'now it says much that is of now').toBeGreaterThan(3);
    const url = new URL(page.url());
    url.searchParams.set('at', T);
    await page.goto(url.href);
    await expect(page.getByTestId('past')).toBeVisible();
    const known = Object.keys(says).filter((k) => says[k] !== null);
    await expect.poll(async () => { const then = await parts(page); return known.filter((k) => !(k in then)); }, { message: 'these parts are of every moment' }).toEqual([]);
    const then = await parts(page);
    expect([...new Set([...Object.keys(now), ...Object.keys(then)])].filter((k) => !(k in says)), 'a part that is not in the list above: say there what one reads in it at an earlier moment').toEqual([]);
    expect(Object.keys(says).filter((k) => !(k in now) && !(k in then) && !(k === 'home-old' && !others) && !(k === 'home-fell' && others)), 'the list has parts that are never there').toEqual([]);
    for (const [part, words] of Object.entries(then)) {
      const right = says[part];
      if (right instanceof RegExp) expect.soft(words, part).toMatch(right); else expect.soft(words, right === null ? `${part} is of now alone` : part).toBe(right);
    }
    expect(Object.entries(then).filter(([, words]) => words.includes('TODAY')), 'nothing of today').toEqual([]);
    expect(await reached(page), 'what can be pressed leads somewhere, and changes nothing').toEqual(leads);
    await page.screenshot({ path: info.outputPath(`past-${place.toLowerCase()}${others ? '-all' : ''}.png`), fullPage: true });
  });
}

/** What goes out of the page to change something. */
function changes(page: Page) {
  const all: string[] = [];
  page.on('request', (r) => { if (r.method() !== 'GET') all.push(`${r.method()} ${new URL(r.url()).pathname}`); });
  return all;
}
const held = (page: Page) => page.getByText('Nothing can be changed at an earlier moment');

for (const [name, { place, others, leads }] of Object.entries(PAGES)) {
  test(`at an earlier moment what can be pressed leads somewhere, and nothing goes out: ${name}`, async ({ page }) => {
    await shop(page, others);
    await page.goto(`${api.url}/app/`);
    await expect(bar(page)).toBeVisible();
    await show(page, place);
    const url = new URL(page.url());
    url.searchParams.set('at', T);
    for (const [n, lead] of leads.entries()) {
      await page.evaluate(() => localStorage.clear()); // which project was chosen last
      await page.goto(url.href);
      await page.reload();
      await expect.poll(() => reached(page)).toEqual(leads);
      const it = page.locator('#content').locator('button, a[href], input, select, textarea, summary, [tabindex="0"]').filter({ visible: true }).nth(n), out = changes(page);
      const is = await it.evaluate((e) => [e.tagName, (e as HTMLInputElement).type]);
      if (is[0] === 'SELECT') await it.selectOption({ index: 1 });
      else if (is[1] === 'range') await it.press('ArrowLeft');
      else if (is[0] === 'BUTTON') await it.press('Enter');
      else if (await it.getAttribute('target') !== '_blank') await it.click();
      await expect(held(page), lead).toHaveCount(0);
      expect(out.filter((o) => !/(\/seen|\/read|\/visit)$/.test(o)), lead).toEqual([]);
    }
  });
}

test('a part that does not think of the past can do nothing there, on Home, State and Board', async ({ page }) => {
  await shop(page);
  await page.goto(`${api.url}/app/`);
  await expect(bar(page)).toBeVisible();
  for (const place of ['Home', 'State', 'Board']) {
    await show(page, place);
    await expect(page.locator('[data-one-moment]')).toHaveCount(1);
    await page.evaluate(() => {
      const w = window as any, part = document.createElement('form');
      w.did = [];
      part.dataset.testid = 'new-part';
      part.style.cssText = 'position: fixed; inset: 120px auto auto 300px; z-index: 9; background: #fff';
      part.innerHTML = '<button type="button">Keep it</button><input aria-label="Own words"><label><input type="checkbox">All of it</label><a href="#/state">Go on</a>';
      for (const on of ['click', 'submit', 'input', 'change', 'keydown']) part.addEventListener(on, (e) => { e.preventDefault(); if (on !== 'keydown' || (e as KeyboardEvent).key === 'Enter') w.did.push(on); });
      document.querySelector('[data-one-moment] > *')!.append(part);
    });
    const part = page.getByTestId('new-part'), did = () => page.evaluate(() => (window as any).did.splice(0).join(' '));
    const presses = async () => { await part.getByRole('button').click(); await part.getByRole('button').press('Enter'); await part.getByLabel('Own words').pressSequentially('no'); await part.getByLabel('Own words').press('Enter'); await part.getByText('All of it').click(); };
    await presses();
    expect((await did()).split(' ').length, 'now it works').toBeGreaterThan(3);
    const go = (at: string) => page.evaluate((at) => { const url = new URL(location.href); if (at) url.searchParams.set('at', at); else url.searchParams.delete('at'); history.replaceState(history.state, '', url); dispatchEvent(new PopStateEvent('popstate')); }, at);
    await go(T);
    await expect(page.getByTestId('past')).toBeVisible();
    if (!await part.count()) { await go(''); continue; } // the board of an earlier moment is another component
    await presses();
    // The click on the words reaches the part, and changes nothing: the field that it is meant for is held.
    expect((await did()).replace(/^click$/, ''), place).toBe('');
    expect(await part.getByRole('checkbox').isChecked()).toBe(false);
    await expect(held(page)).toBeVisible();
    await go('');
  }
});

test('what cannot be drawn of an earlier moment goes, and the page says so', async ({ page }, info) => {
  await shop(page);
  const good = api.homeThen!;
  await page.goto(`${api.url}/app/`);
  await expect(question(page)).toContainText('Question TODAY');
  api.homeThen = (t) => (t === THEN ? { ...good(t), questions: null } : good(t));
  const slider = page.getByRole('slider', { name: 'Go to a moment of the project' });
  await slider.fill(String(THEN));
  await expect(page.getByText('This moment could not be shown')).toBeVisible();
  await expect(page.getByTestId('past')).toBeVisible();
  expect(Object.values(await parts(page)).filter((words) => words.includes('TODAY'))).toEqual([]);
  expect(await reached(page)).toEqual(['Try again']);
  expect(pageErrors.splice(0).length, 'the error is not kept quiet').toBeGreaterThan(0);
  await page.screenshot({ path: info.outputPath('past-not-drawn.png') });
  api.homeThen = good;
  await page.getByRole('button', { name: 'Try again' }).click();
  await expect(question(page)).toContainText(`Question of ${T}`);
  api.homeThen = (t) => ({ ...good(t), questions: null });
  await page.evaluate((at) => { const url = new URL(location.href); url.searchParams.set('at', at); history.replaceState(history.state, '', url); dispatchEvent(new PopStateEvent('popstate')); }, iso(OTHER));
  await expect(page.getByText('This moment could not be shown')).toBeVisible();
  await page.getByRole('button', { name: 'Back to now' }).click();
  await expect(question(page)).toContainText('Question TODAY');
  expect(pageErrors.splice(0).length).toBeGreaterThan(0);
});

test('the sheet of a ticket says what is now, and the way back leads to the earlier moment', async ({ page }) => {
  await shop(page);
  await page.goto(`${api.url}/app/?project=shop&at=${T}#/ticket/12`);
  await expect(bar(page)).toBeAttached();
  await expect(page.getByTestId('past')).toHaveCount(0);
  await page.goto(`${api.url}/app/?project=shop&at=${T}`);
  await expect(page.getByTestId('past')).toBeVisible();
  const links = page.getByTestId('home').locator('a[href*="/ticket/"]');
  await expect(links.first()).toBeVisible();
  expect(await links.evaluateAll((all) => all.map((a) => new URL((a as HTMLAnchorElement).href).searchParams.get('at')).filter(Boolean)), 'also in a new tab').toEqual([]);
});

/** On the page. In the conversation beside it stands what is of now, and the red bar says so. */
const question = (page: Page) => page.getByTestId('home').getByTestId('question');

test('while the answer for a moment is on its way or does not come, nothing of another moment stands under it', async ({ page }, info) => {
  await shop(page);
  let answers = () => {}, fails = false, waits: Promise<void> | null = null;
  const holds = () => { waits = new Promise((done) => { answers = () => { waits = null; done(); }; }); };
  await page.route('**/api/v1/home*', async (r) => { await waits; if (fails) await r.fulfill({ status: 500, json: { error: 'The disk is full.' } }); else await r.fallback(); });
  await page.goto(`${api.url}/app/`);
  await expect(question(page)).toContainText('Question TODAY');
  const slider = page.getByRole('slider', { name: 'Go to a moment of the project' }), chart = page.getByTestId('hero').getByRole('img').first();
  const place = await chart.boundingBox(), high = () => page.getByTestId('home').evaluate((e) => e.scrollHeight), was = await high();
  /** What stands there of the answer, and what can be pressed. */
  const left = async () => ({ parts: Object.keys(await parts(page)).filter((k) => !['home', 'hero', 'hero-alone', 'end', 'happened'].includes(k)), leads: (await reached(page)).filter((lead) => !/^(What happened here|Last) /.test(lead)) }); // the picture and what stands under it are counted on the page
  const NONE = { parts: [], leads: ['Go to a moment of the project', 'Replay'] };
  const says = page.getByTestId('home').getByText('Looking up your project');

  holds();
  await slider.fill(String(THEN));
  await expect(page.getByTestId('past')).toBeVisible();
  expect(await left(), 'at once, and not only when the answer is late').toEqual(NONE);
  await expect(says).toBeVisible();
  expect(await high(), 'the page keeps its height, so that nothing moves').toBeGreaterThanOrEqual(was - 80); // the bar above it
  await page.screenshot({ path: info.outputPath('past-waits.png') });
  answers();
  await expect(question(page)).toContainText(`Question of ${T}`);
  await expect(says).toHaveCount(0);

  // From one moment to the next one what stands there may be of the one before for a blink, and no longer.
  holds();
  await slider.fill(String(OTHER));
  await expect.poll(left).toEqual(NONE);
  answers();
  await expect(question(page)).toContainText(`Question of ${iso(OTHER)}`);

  fails = true;
  await slider.fill(String(THEN));
  await expect(page.getByText('Your project cannot be shown now')).toBeVisible();
  expect((await left()).parts).toEqual([]);
  expect((await left()).leads).toEqual([...NONE.leads, 'Try again']);
  await page.screenshot({ path: info.outputPath('past-fails.png') });
  fails = false;
  await page.getByRole('button', { name: 'Try again' }).click();
  await expect(question(page)).toContainText(`Question of ${T}`);
  await expect(page.getByText('Your project cannot be shown now')).toHaveCount(0);

  // And the other way round: nothing of the past under now. What was known of now stands there at once.
  holds();
  await page.getByRole('button', { name: 'Back to now' }).click();
  expect(await question(page).textContent()).toContain('Question TODAY');
  answers();
  await expect(question(page)).toContainText('Question TODAY');
  expect(await chart.boundingBox(), 'the picture stands where it stood').toEqual(place);
});

test('while a hand draws through the past, what stands there goes with it', async ({ page }) => {
  await shop(page);
  await page.route('**/api/v1/home*', async (r) => { await new Promise((done) => setTimeout(done, 40)); await r.fallback(); });
  // A machine with much to do can need longer than a blink for an answer. The test before this one says what is so then.
  await page.addInitScript(() => { const sets = window.setTimeout; window.setTimeout = ((what: TimerHandler, ms?: number, ...more: any[]) => sets(what, ms === 300 ? 30_000 : ms, ...more)) as typeof setTimeout; });
  await page.goto(`${api.url}/app/`);
  await expect(question(page)).toContainText('Question TODAY');
  const chart = page.getByTestId('hero').getByRole('img').first(), box = (await chart.boundingBox())!;
  await page.mouse.move(box.x + box.width * 0.55, box.y + 60); // now is at two thirds: the picture goes on to the day at which it is likely done
  await page.mouse.down();
  await page.mouse.move(box.x + box.width * 0.5, box.y + 60);
  await expect(question(page)).toContainText(DATE);
  let gone = 0, today = 0;
  const seen = new Set<string>();
  for (let i = 0; i < 60; i++) {
    await page.mouse.move(box.x + box.width * (0.5 - i / 150), box.y + 60);
    const { question = '' } = await parts(page);
    if (!question) gone++; else seen.add(question);
    if (question.includes('TODAY')) today++;
  }
  expect({ gone, today }, 'it neither goes nor shows today').toEqual({ gone: 0, today: 0 });
  expect(seen.size, 'and it moves with the hand').toBeGreaterThan(2);
  await page.mouse.up();
  await expect(page).toHaveURL(/[?&]at=/);
  const stops = new URL(page.url()).searchParams.get('at')!;
  await expect(question(page)).toContainText(new Date(stops).toISOString());
});

// The answers of a stand-in are as somebody wrote them. These are those of the program itself.
test('the program itself: Home and State through the past', async ({ page }) => {
  test.skip(notBuilt, 'go build -tags dashboard first');
  const a = await program('none');
  for (const [name, team] of [['ada', 'shop'], ['ben', 'bakery']]) expect((await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name, team, agent: 'sovereign-shell', cwd: a.work }) })).status).toBe(201);
  await page.addInitScript(() => { if (window === top) localStorage.setItem('chepherd-token', 'x'); });
  for (const project of ['', 'project=shop&']) for (const place of ['Home', 'State']) {
    if (!project && place === 'State') continue; // that is always of one
    await page.goto(`http://127.0.0.1:${a.port}/app/?${project.slice(0, -1)}`);
    await expect(bar(page)).toBeVisible(soon);
    await show(page, place);
    await expect(place === 'Home' ? page.locator('#home-you') : page.getByTestId('project-page')).toBeVisible(soon);
    for (const hours of [1, 30, 2000]) {
      const then = new Date(Date.now() - hours * 3_600_000), url = new URL(page.url());
      url.searchParams.set('at', then.toISOString());
      await page.evaluate((to) => { history.replaceState(null, '', to); dispatchEvent(new PopStateEvent('popstate')); }, url.href);
      await expect(page.getByTestId('past')).toBeVisible();
      if (place === 'Home') await expect(page.locator('#home-you')).toHaveText('Waited for you then');
      else await expect(page.getByTestId('raci')).toHaveCount(0);
    }
    await page.reload();
    await expect(page.getByTestId('past')).toBeVisible(soon);
    if (place === 'Home') await expect(page.locator('#home-you')).toHaveText('Waited for you then', soon);
    await page.getByRole('button', { name: 'Back to now' }).click();
    if (place === 'Home') await expect(page.locator('#home-you')).toHaveText('For you');
  }
});
