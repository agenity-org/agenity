// How lean every page is, measured: where its content begins, how high a row of a list is, how many things there are to press in one row, whether a list
// stands under a heading, and whether a paragraph stands there that is read like a letter. Every tab of every place in lib/address.js is opened, with the made-up data of a full installation, so a new page is measured too.
// What a page holds and does is in the spec of that page.
import { readFileSync } from 'node:fs';
import { expect, test, type Page } from '@playwright/test';
import { PLACES } from '../src/lib/address.js';
import { courseOf } from './courses';
import { bar } from './page';
import { CABINET } from './sources-stand-in';
import { agent, standIn, type StandIn } from './stand-in';
import { MADE } from './stand-in/artifacts';
import { act, ago, gone, work } from './stand-in/history';
import { thing } from './stand-in/inbox';
import { pile } from './stand-in/loose';
import { ticket } from './tickets';

/** begins: where the first content below the title may begin at the latest, from the top of the screen. high: a row of a list. controls: things to press in it. lines: of a paragraph. An empty page says what
 *  to do, a row that is open says all of it, and what an agent or a person has written is no explanation: these are not measured. */
const LIMITS = { begins: 160, high: 56, controls: 1, headless: 0, lines: 2 };
type Measured = typeof LIMITS;

/** Pages that may be above a limit, up to this number, and why. "to repair" is a page that somebody still makes lean: then its line here goes. */
const EXCEPT: Record<string, Partial<Measured> & { why: string }> = {
  'agents/terminal': { high: 320, why: 'terminals, not rows' },
  'board/backlog': { headless: 1, why: 'the key of the bar with the points' },
  'board/pipeline': { headless: 1, why: 'stays: the four places at the top are a chain with its name, not a list' },
  'board/sprint': { high: 130, why: 'cards' },
  'library/artifacts': { high: 310, why: 'cards with a picture' },
  'me/appearance': { high: 112, why: 'the colours are pictures to choose from' },
  'me/tell': { controls: 3, why: 'a table: each cell is what one sets' },
  'rules/skills': { controls: 7, why: 'a table: each cell is what one sets' },
  'rules/who': { controls: 13, why: 'a table: each cell is what one sets' },
  'users/roles': { controls: 3, why: 'stays: a table, and each cell is what one sets' },
};

/** What a page is about, where it shows nothing without it. */
const OF: Record<string, string> = { 'agents/steps': 'builder', 'agents/results': 'builder', 'agents/record': 'builder' };

const SIZE = { width: 1410, height: 915 };
const DAY = 86_400_000, soon = (days: number) => new Date(Date.now() + days * DAY).toISOString(), SINCE = '2026-12-01T09:00:00Z';
const SHOP = 'https://github.com/example/shop', BLOG = 'https://github.com/example/blog';
const person = (id: string, name: string, more: object = {}) => ({ id, name, mail: `${name.toLowerCase()}@example.org`, shown: name, first: false, me: false, out: false, seen: new Date().toISOString(), since: SINCE, ...more });
const given = (id: string, who: string, role: string, project = '', more: object = {}): any => ({ id, kind: 'person', who, role, scope: project ? 'project' : 'all', ...(project && { project }), since: SINCE, by: 'Ada', ...more });
const wall = (minutes: number) => ({ wall: ago(minutes) });
const step = (repo: string, name: string, does: string, more: object = {}) => ({
  repo, name, does, program: { text: 'release "$APP_VERSION"\n' }, values: [{ name: 'APP_VERSION', about: 'Version', kind: 'version' }], keys: [{ name: 'TOKEN', from: { kind: 'vault', id: 'k1' } }], hosts: ['git.example.org'], minutes: 10, accepted: { person: '', at: wall(9000) }, ...more,
});

/** All that a page can hold, of each kind more than one. */
function fills(api: StandIn) {
  api.sessions = [
    agent('shop-lead', { team: 'shop', repo_url: SHOP, plan: { goal: 'A shop' }, model: 'claude-opus-5-6', idle_seconds: 400 }), agent('builder', { team: 'shop', repo_url: SHOP, model: 'claude-opus-5-6', idle_seconds: 1, bytes_5m: 4000 }),
    agent('tester', { team: 'shop', repo_url: SHOP, idle_seconds: 90 }), agent('blog-lead', { team: 'blog', repo_url: BLOG, plan: { goal: 'A blog' }, model: 'claude-opus-5-6', idle_seconds: 2000 }),
  ];
  api.itself = { state: 'idle' } as any;
  api.claude = [
    { id: 'work', label: 'ada@example.org', email: 'ada@example.org', plan: 'Max', five_hours: { used: 20, reset: soon(0.1) }, week: { used: 61, reset: soon(4) }, agents: ['shop-lead', 'builder'] },
    { id: 'home', label: 'Home', email: 'ada@home.example', plan: 'Pro', week: { used: 7, reset: soon(5) } }, { id: 'spare', label: 'Spare', maker: 'chatgpt', sign_in: true, plan: 'ChatGPT Plus', ended: true },
  ];
  api.vault = [{ id: 'k1', label: 'My key', provider: 'openrouter', created_at: SINCE }, { id: 'v1', label: 'ada', provider: 'iogrid-api', there: 'login.iogrid.example', for_all: true }];
  api.providers = [{ id: 'github-ada', kind: 'github', repo_url: 'https://github.com', login: 'ada', display_name: 'ada at github.com', registered_at: SINCE }];
  api.of.connectors.all.push(structuredClone(CABINET));
  api.sources.connections = [{ id: 'd1', kind: 'cabinet', account: 'ada@example.org', places: [] }];
  const cards: [number, string, number, string, string?][] = [
    [1, 'Order bread and choose a time', 8, 'proven'], [2, 'The list of all products', 3, 'proven'], [3, 'Noon is shown as midnight', 2, 'proven', 'bug'], [5, 'Allergens before one pays', 3, 'work'], [6, 'The orders of the day for the baker', 5, 'work'],
    [8, 'The menu in Arabic and English', 5, 'built'], [9, 'Pay by card', 5, 'parked'], [10, 'A reminder before pick-up', 3, 'ready'], [11, 'One place for all prices', 2, 'ready', 'debt'], [12, 'Order again with one tap', 3, 'wishes', 'guess'],
  ];
  api.board = { server: 'GitHub', cards: cards.map(([number, title, points, column, type = 'story']) => ticket(number, title, column, { type: type === 'guess' ? 'story' : type, guessed: type === 'guess', points, epic: number < 9 ? 1 : 2, ...(column === 'work' && { agent: number === 5 ? 'builder' : 'tester' }), ...(number === 8 && { asked: 'person' }) })), epics: [{ number: 1, name: 'Ordering', text: 'One orders.' }, { number: 2, name: 'Paying', text: 'One pays.' }] };
  api.home[''] = { says: 'Two agents are at work, and one question waits for you.' };
  api.home.shop = { says: '16 of 42 points are proven, two agents are at work.', lead: 'shop-lead', proven: 16, of: 42, work: [{ name: 'builder', team: 'shop', model: 'Opus 5.6', ticket: { number: 5, title: 'Allergens before one pays', url: `${SHOP}/issues/5` }, step: 'The list is there.', at: ago(4) }], waited: [{ day: '2026-12-30', asked: 2, hours: 3 }] };
  api.home.blog = { says: 'Finished: all 9 points are proven.', lead: 'blog-lead', proven: 9, of: 9 };
  api.of.inbox.list = [
    thing('question', 'Which bank account gets the payments?', { from: 'shop-lead', form: 'choice', choices: ['The one of the shop', 'A new one'] }), thing('approval', 'Put version 1.4 live?', { from: 'shop-lead' }), thing('task', 'Read the menu in Arabic', { from: 'builder' }),
    thing('look', 'The new order page', { from: 'builder' }), thing('news', 'The shop is live', { from: 'shop-lead' }), thing('question', 'How many loaves a day?', { from: 'shop-lead', state: 'works', to: 'shop-lead' }),
    thing('question', 'Which colour for the button?', { from: 'builder', ended: ago(200), how: 'answered', said: 'Blue' }), thing('approval', 'Order the domain?', { from: 'shop-lead', ended: ago(900), how: 'answered', said: 'yes' }),
  ];
  api.messages = [{ id: 'm1', author: 'operator', body: 'How far is the shop?', created_at: ago(31), delivered: ['Agenity'] }, { id: 'm2', author: 'Agenity', body: '16 of 42 points are proven.', created_at: ago(30) }];
  Object.assign(api.of.history, { past: [gone('p1', { name: 'dev-9' }), gone('p2', { name: 'dev-8' })], steps: Object.fromEntries(api.sessions.map((s: any) => [s.agent_id || s.id, work(5)])), records: [1, 2, 3, 4, 5, 6].map((n) => act(n, n % 2 ? {} : { who: 'builder', side: 'agent', does: `has merged ticket #${n}`, kind: 'work', ticket: n })) });
  Object.assign(api.of.artifacts, { has: MADE(), code: { shop: ['src/pay.ts', 'src/order/list.ts', 'src/order/one.ts', 'tests/pay.ts'] } });
  api.library.shop = JSON.parse(readFileSync(new URL('./library.json', import.meta.url), 'utf8'));
  api.of.loose.things = [...pile({ why: 'old' }, ['Old list 1', 'Old list 2', 'Old list 3'], 40), ...pile({ why: 'name', project: 'shop' }, ['Shop hours in winter', 'Prices of the shop']), ...pile({ why: 'rest' }, ['A letter'])];
  const ada = person('p-1', 'Ada', { first: true, me: true });
  api.people = { how: 'link', browsers: [{ id: 'b1', what: 'Firefox on Linux', me: true, since: SINCE }, { id: 'b2', what: 'Chrome on Windows', since: SINCE, by: 'Ada' }], me: ada, people: [ada, person('p-2', 'Grace'), person('p-3', 'Tim')], links: [], address: '', found: false, token: true, lets_in: true };
  const can = ['project.see', 'history.read', 'project.comment', 'work.order', 'project.change', 'people.change'];
  api.rights = Object.fromEntries(['shop', 'blog'].map((name) => [name, { may: 'owns', can, people: [{ name: 'Ada', may: 'owns', you: true }] }]));
  api.inProject.shop = { may: 'owns', can, how: 'choose', asked: [], others: [], looks: [], changes: [], people: api.people.people.map((p: any, n: number) => ({ ...p, may: ['owns', 'orders', 'looks'][n], by: n ? 'Ada' : '', you: !n })) };
  Object.assign(api.of.users, {
    grants: [given('g1', 'p-1', 'owns', 'shop'), given('g2', 'p-2', 'orders', 'shop'), given('g3', 'group-a', 'looks', 'blog', { kind: 'group' })],
    groups: [{ id: 'group-a', name: 'Testers', source: 'here', members: ['p-3'] }, { id: 'group-b', name: 'platform', source: 'sign-in', members: ['p-2'] }], devices: { 'p-1': [{ what: 'Firefox on Linux', since: SINCE, seen: ago(1) }] },
  });
  Object.assign(api.steps, {
    keys: [{ id: 'k1', label: 'web-deploy' }], steps: [step(SHOP, 'put-live', 'Puts the site live.', { each: true }), step(SHOP, 'fill-test-shop', 'Fills the test shop.', { starts: 'lead' }), step(BLOG, 'send-letter', 'Sends the letter.', { never: true })],
    runs: [{ id: 'r1', repo: SHOP, step: 'put-live', values: { APP_VERSION: '1.4.1' }, agent: 'shop-lead', state: 'failed', words: 'It ended with 4.', asked: wall(70), began: wall(66), over: wall(65) }],
  });
  const round = (id: string, branch: string, state: string, more: object = {}) => ({ id, repo: SHOP, branch, commit: id.repeat(40), agent: 'builder', tickets: [5], state, asked: ago(20), ...more });
  api.progress.shop = { repo: SHOP, server: 'GitHub', tickets: [], agents: [], checks: { where: { place: 'box', kind: 'computer', words: '' }, rounds: [
    round('5', 'feat/allergens', 'runs', { step: 'check' }), round('4', 'feat/menu', 'red', { step: 'check', first_error: 'menu.test.ts:14: expected 3, got 2', help: 'Look at the test.' }),
    round('3', 'feat/orders', 'broke', { step: 'merge', words: 'The commit could not be fetched.', help: 'Look whether the Git server answers.' }), round('2', 'main', 'green') ] } };
  api.course.shop = courseOf('shop') as any;
  const said = (id: string, text: string, more: object = {}) => ({ id, kind: 'said', text, team: 'shop', project: SHOP, message: 'm1', by: 'shop-lead-1', from: 'shop-lead', chat: 'shop-lead', at: ago(90), noted: ago(90), ...more });
  Object.assign(api, { mine: [said('c1', 'No cents, please.'), said('c2', 'Write short sentences.')], kept: [said('c3', 'The new order page for small phones.', { kind: 'kept' })] });
  const ask = (n: number, from: string, to: string, what: string, more: object = {}) => ({ id: `ask-${n}`, from, to, what, at: ago(n * 900), state: 'asked', lead: `${to}-lead`, told: [{ by: 'x', at: ago(n * 900) }], repo: `https://github.com/example/${from}`, ...more });
  const open = [ask(3, 'shop', 'blog', 'A page about the new prices', { ticket: 9, title: 'Pay by card', why: 'Nobody knows them yet.' }), ask(1, 'blog', 'shop', 'The list of all prices, as a file')];
  api.asks = { open, over: [{ ...ask(5, 'blog', 'shop', 'May we use your logo?'), state: 'answered', said: 'Yes.', ended: ago(400) }], offers: [], circles: [], for: [{ project: 'blog', asks: 1, tickets: 1, since: open[0].at }, { project: 'shop', asks: 1, tickets: 0, since: open[1].at }], short: { open: 2, tickets: 1, for: 'blog', since: open[0].at } } as any;
  api.phones = [{ id: 'a', name: 'The phone of Ada', added: SINCE, seen: ago(2), here: true }, { id: 'b', name: 'Old phone', added: SINCE, seen: SINCE, here: false }];
}

/** What the page shows now. Rows: the innermost ones of each list and table, and each line on which something is set. What opens the whole row is the row itself, and a group with a name
 *  (a choice, a slider with its steps) or a number with its steps is one thing. */
const measures = (page: Page) => page.evaluate(() => {
  const content = document.querySelector('#content'), title = content?.querySelector('header h1, h1');
  if (!content || !title) return { begins: Infinity, high: 0, controls: 0, headless: 0, lines: 0, rows: 0, highest: '', fullest: '', bare: '', longest: '' }; // it is not there yet
  const head = (title.closest('header') ?? title).getBoundingClientRect();
  const drawn = (e: Element) => { const r = e.getBoundingClientRect(), s = getComputedStyle(e); return r.width > 1 && r.height > 1 && s.visibility !== 'hidden' && s.opacity !== '0' && !e.closest('.heard'); };
  const seen = (e: Element) => drawn(e) && !e.closest('[inert], [aria-hidden="true"]');
  const CONTROL = 'a[href], button, input, select, textarea, summary, [role=button], [role=switch], [role=slider], [role=combobox]', ONE = '[role=radiogroup], [role=group][aria-label], [role=group][aria-labelledby], [role=tablist], fieldset';
  const ROW = 'li, tbody > tr, [role=listitem], [role=row], .setting, .set > .field, [data-testid=voice-rows] > div, [data-testid=setup-voice] .card', says = (e: Element) => (e.textContent ?? '').replace(/\s+/g, ' ').trim().slice(0, 48);

  // Where the first word, picture or control below the title begins.
  let begins = Infinity;
  for (const e of content.querySelectorAll('*')) {
    if (title.closest('header')?.contains(e) || !drawn(e)) continue;
    const own = [...e.childNodes].some((n) => n.nodeType === 3 && n.textContent!.trim()) || e.matches('svg, img, canvas, iframe, label, input, select, textarea, button');
    const top = e.getBoundingClientRect().top;
    if (own && top >= head.bottom - 1) begins = Math.min(begins, top);
  }

  const rows = [...content.querySelectorAll(ROW)].filter((e) => seen(e) && ![...e.querySelectorAll(ROW)].some(seen) && !e.closest('nav, [role=tablist], [role=log], svg'));
  const of = rows.map((e) => {
    const r = e.getBoundingClientRect(), open = e.matches('.card.on') || !!e.querySelector('[aria-expanded=true], details[open]');
    const all = [...e.querySelectorAll(CONTROL)].filter(seen), one = new Set(all.map((c) => { const g = c.closest(ONE) ?? (c.parentElement!.querySelector(':scope > input[type=number]') && c.parentElement); return g && e.contains(g) && g !== e ? g : c; }));
    const whole = [...one].filter((c) => { const b = c.getBoundingClientRect(); return b.height >= r.height * 0.6 && b.width >= r.width * 0.5; });
    return { says: says(e), high: Math.round(r.height), controls: one.size - (whole.length ? 1 : 0), open };
  }).filter((r) => !r.open);

  // A list whose kind nobody can read: no heading stands above it in its part of the page, and it is not the one list of a page whose title says what it is.
  const lists = [...new Set(rows.map((e) => e.closest('ul, ol, table, [role=list], [role=table], [role=grid]')))].filter((l): l is Element => !!l && seen(l)), HEAD = 'h2, h3, h4, legend, summary, caption, th, [role=heading]';
  const heads = [...content.querySelectorAll(HEAD)].filter(seen), headed = (l: Element) => !!l.querySelector(HEAD) || heads.some((h) => h.compareDocumentPosition(l) & Node.DOCUMENT_POSITION_FOLLOWING);
  const headless = lists.length > 1 ? lists.filter((l) => !headed(l)) : [];

  // The paragraph with the most lines, counted by where its words stand.
  const LEFT = '.empty, [role=dialog], [role=log], li:has([aria-expanded=true])';
  const long = [...content.querySelectorAll('p')].filter((e) => seen(e) && !e.closest(LEFT)).map((e) => {
    const all = document.createRange(); all.selectNodeContents(e);
    const ends = [...all.getClientRects()].filter((r) => r.width > 1).map((r) => r.bottom).sort((a, b) => a - b);
    return { says: says(e), lines: ends.filter((y, n) => !n || y - ends[n - 1] > 8).length };
  }).sort((a, b) => b.lines - a.lines)[0];
  const worst = (by: 'high' | 'controls') => [...of].sort((a, b) => b[by] - a[by])[0];
  return {
    begins: Math.round(begins), high: worst('high')?.high ?? 0, controls: worst('controls')?.controls ?? 0, headless: headless.length, lines: long?.lines ?? 0,
    rows: of.length, highest: worst('high')?.says ?? '', fullest: worst('controls')?.says ?? '', bare: headless.map(says).join(' | '), longest: long?.says ?? '',
  };
});

/** Once it has come and stands still. */
async function settled(page: Page) {
  await bar(page).waitFor();
  await expect(page.locator('#content [aria-busy="true"], #content .waiting')).toHaveCount(0);
  await page.evaluate(() => document.fonts.ready);
  let before = '', now = await measures(page);
  for (let same = 0, n = 0; same < 3 && n < 40; n++) {
    await page.waitForTimeout(120);
    now = await measures(page);
    const is = JSON.stringify(now);
    same = is === before && Number.isFinite(now.begins) ? same + 1 : 0;
    before = is;
  }
  return now;
}

const MENU = Object.entries(PLACES as Record<string, { tabs?: string[]; what?: unknown }>).filter(([place, is]) => is.what !== 'must' && place !== 'more');
for (const [place, { tabs = [''] }] of MENU) test(`${place}: content near the top, one thing to press in a row, rows that are not high, and no long explanation`, async ({ page }, info) => {
  const api = await standIn(), wrong: string[] = [];
  page.on('pageerror', (e) => wrong.push(e.message));
  try {
    fills(api);
    await page.setViewportSize(SIZE);
    await page.addInitScript(() => { if (self.origin === 'null') return; localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', 'light'); });
    for (const tab of tabs) {
      const at = [place, tab].filter(Boolean).join('/'), { why, ...may } = EXCEPT[at] ?? { why: '' };
      await page.goto(`${api.url}/app/?project=shop&at=${at}#/${[at, OF[at]].filter(Boolean).join('/')}`);
      const is = await settled(page);
      await page.screenshot({ path: info.outputPath(`lean-${at.replaceAll('/', '-')}.png`), animations: 'disabled' });
      const over = (Object.keys(LIMITS) as (keyof Measured)[]).filter((what) => is[what] > (may[what] ?? LIMITS[what])).map((what) => `${what} ${is[what]}, at most ${may[what] ?? LIMITS[what]}: ${{ begins: 'the content', high: is.highest, controls: is.fullest, headless: is.bare, lines: is.longest }[what]}`);
      expect.soft(over, `#/${at}`).toEqual([]);
      const spare = (Object.keys(may) as (keyof Measured)[]).filter((what) => is[what] <= LIMITS[what]);
      expect.soft(spare, `#/${at} is lean now: take its exception away (${why})`).toEqual([]);
    }
    expect(wrong, 'errors on the page').toEqual([]);
  } finally { await api.close(); }
});
