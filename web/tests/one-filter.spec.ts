// What holds for every page (docs/adr/0074): what it is for begins right below its name, and the project that is chosen at the top is the only one it is
// about. A new page is in both tests by itself: the addresses come from lib/address.js. The answers of the daemon are made up.
import { expect, test, type Page } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { PLACES, write } from '../src/lib/address.js';
import { small } from './courses';
import { bar, chosen, filter, ofProject, opensFilter } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { made, version } from './stand-in/artifacts';
import { act, gone } from './stand-in/history';
import { thing } from './stand-in/inbox';
import { ticket } from './tickets';

const BAKERY = JSON.parse(readFileSync(new URL('./library.json', import.meta.url), 'utf8'));
const places = Object.entries(PLACES) as [string, { what?: true | 'must'; tabs?: string[] }][];
/** Every page that has an address of its own: the first one of a place, and each of its tabs. */
const ALL = places.flatMap(([place, is]) => (is.what === 'must' ? [] : (is.tabs ?? ['']).map((tab) => write(place, tab))));
/** What no name and no ticket of the bakery has in it. */
const OTHER = /zither|harp/i;

let api: StandIn;
let wrong: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  wrong = [];
  page.on('pageerror', (e) => wrong.push(`${new URL(page.url()).hash}: ${e.message}`));
  const at = (team: string) => ({ team, repo_url: `https://github.com/example/${team}` }), begun = Date.now() - 2 * 864e5;
  const step = (n: number): [number, string, number, string, number][] => [[0, 'ticket.created', n, 'ready', 5], [60, 'work.started', n, 'work', 5], [90, 'ticket.created', n + 1, 'ready', 3]];
  api.sessions = [
    agent('baker', { ...at('bakery'), plan: { goal: 'Sell bread' }, crew: { ticket: { number: 1, title: 'Order bread' } } }), agent('ann', { ...at('bakery'), idle_seconds: 2 }),
    agent('zither-lead', { ...at('zither'), plan: { goal: 'Sell a zither' } }), agent('harpist', { ...at('zither'), idle_seconds: 1, crew: { ticket: { number: 21, title: 'Tune the harp' } } }),
  ];
  api.board = { server: 'GitHub', cards: [ticket(1, 'Order bread', 'work', { agent: 'ann' }), ticket(2, 'Opening hours', 'ready'), ticket(3, 'Prices', 'wishes')] };
  api.course = { bakery: small(begun, step(1)), zither: small(begun, step(21)) };
  api.home = { '': { says: 'Two projects are at work.' }, bakery: { says: 'The bread is at work.', lead: 'baker', work: [{ agent: 'ann', number: 1, title: 'Order bread' }] }, zither: { says: 'The harp is out of tune.', lead: 'zither-lead', work: [{ agent: 'harpist', number: 21, title: 'Tune the harp' }] } };
  api.of.inbox.list = ['open', 'asked', 'done'].flatMap((is, i) => [['bakery', 'baker', 'How many loaves?'], ['zither', 'zither-lead', 'How many strings has the harp?']].map(([project, from, title]) => thing('question', title,
    { project, from, id: `${project}-${is}`, ago: 10 + i, ...(is === 'asked' ? { state: 'works', to: from } : is === 'done' ? { ended: new Date().toISOString(), how: 'answered', said: 'Ten' } : {}) })));
  api.of.history.past = [gone('p1', { name: 'dora', team: 'bakery', tickets: [{ number: 1, title: 'Order bread' }] }), gone('p2', { name: 'harp-maker', team: 'zither', says: 'The harp is in tune.', tickets: [{ number: 21, title: 'Tune the harp' }] })];
  api.of.history.records = [act(1, { team: 'bakery', does: 'has started the agent ann' }), act(2, { team: 'zither', does: 'has started the agent harpist' })];
  api.of.history.comes();
  const [clock, event, ...rest] = api.of.history.automations, own = (a: any) => ({ ...a, runs: (a.runs ?? []).map((r: any) => ({ ...r, id: `z-${r.id}` })) }); // each run is there once
  api.of.history.automations = [{ ...clock, team: 'bakery' }, { ...event, team: 'bakery' }, { ...own(clock), id: 'z1', team: 'zither', name: 'Tunes the harp' }, { ...own(event), id: 'z2', team: 'zither', name: 'Hears the zither' }, ...rest.map((a: any) => ({ ...a, team: 'bakery' }))];
  api.of.artifacts.has = [['bakery', 'The prices'], ['zither', 'A picture of the harp']].map(([team, title], i) => made(`a${i}`, title, 'document', [version(1, [{ name: 'a.md', content: title }], { at: new Date().toISOString() })], { team }));
  api.library = { bakery: BAKERY, zither: { ...structuredClone(BAKERY), library: { ...structuredClone(BAKERY.library), newest: [{ id: 'file:harp.md', title: 'How a harp is tuned', kind: 'document', when: '2026-03-01T08:00:00Z' }] } } };
  const person = (id: string, name: string, more: object = {}) => ({ id, name, shown: name, first: false, me: false, out: false, seen: new Date().toISOString(), ...more }), ada = person('p-1', 'Ada', { first: true, me: true }), ben = person('p-2', 'Harper');
  api.people = { how: 'link', me: ada, people: [ada, ben], links: [], address: '', found: false, token: true };
  const can = ['project.see', 'history.read', 'project.comment', 'work.order', 'project.change', 'people.change'], mine = { name: 'Ada', may: 'owns', you: true };
  api.rights = { bakery: { may: 'owns', can, people: [mine] }, zither: { may: 'owns', can, people: [mine, { name: 'Harper', may: 'orders' }] } };
  api.inProject.bakery = { may: 'owns', can, how: 'choose', asked: [], others: [], looks: [], changes: [], people: [{ ...ada, may: 'owns', since: '2026-12-01T00:00:00Z', by: '', you: true }] };
  api.skillFit = { checks: true, skills: [{ id: 'tdd', name: 'Tests first', asks: 'A test for each thing.', full: 'Write the test.', measurable: true }], models: [{ program: 'claude-code', model: 'claude-opus-5-6', fits: { tdd: { level: 'light', by: 'person' } } }] };
  await page.route('**/api/v1/roles', (r) => r.fulfill({ json: [{ id: 'qa', name: 'QA Engineer', category: 'quality', description: 'Finds what is wrong.', default_skills: [], sort_order: 1 }] }));
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
});
test.afterEach(async () => {
  await api.close();
  expect(wrong, 'errors on the page').toEqual([]);
});

/** Goes there, and waits until what it shows is there. */
async function opens(page: Page, hash: string, project = 'bakery') {
  await page.goto(`${api.url}/app/?project=${project}&n=${encodeURIComponent(hash)}${hash}`);
  await bar(page).waitFor();
  await expect(page.locator('#content [aria-busy="true"], #content .waiting')).toHaveCount(0);
  await page.waitForTimeout(250);
}

// What a page is for is one of these. Its name, tabs, choices, fields to search in and sentences about it are not.
const THINGS = ['li', 'tr', 'article', 'canvas', 'textarea', '.xterm', '[role="img"]', '[role="listitem"]', '[role="row"]', '.empty', '.tile', '.row', 'dt', 'h2', 'h3', 'summary'].join(', ');
// Two still begin lower, and must not go lower: the terminals, below their arrangement, and the skills, below the model that they are for.
const LOWER: Record<string, number> = { '#/watch': 190, '#/places/skills': 200 };
test('on every page what it is for begins right below its name', async ({ page }) => {
  test.slow();
  const far: Record<string, number> = {};
  for (const hash of ALL) {
    await opens(page, hash);
    const begins = () => page.evaluate(([things, settings]) => {
      const top = document.querySelector('.top')!.getBoundingClientRect().bottom;
      const all = [...document.querySelectorAll<HTMLElement>(settings || things)].filter((e) => settings || (e.closest('#content, dialog[open]') && !e.closest('nav, fieldset, [role="radiogroup"], [role="search"], [role="toolbar"]')));
      return Math.round(Math.min(...all.map((e) => e.getBoundingClientRect()).filter((r) => r.width > 0 && r.height > 0 && r.bottom > top).map((r) => r.top)) - top);
    }, [THINGS, hash.startsWith('#/me') || hash === '#/places/agents' ? '#content .body :is(input, label, select, button, li, h2, strong)' : '']); // these pages are there for their settings
    await expect.configure({ soft: true }).poll(begins, { message: `${hash}: there is something` }).toBeLessThan(5000);
    far[hash] = await begins();
  }
  console.log(`LOOK begins: ${JSON.stringify(far)}`);
  expect(Object.entries(far).filter(([hash, px]) => px > (LOWER[hash] ?? 130)), 'pixels below the bar at the top').toEqual([]);
});

// These two are about how projects stand to each other.
const BETWEEN = ['#/projects', '#/waits'];
test('with a project chosen no page has a name or a ticket of another one', async ({ page }) => {
  test.slow();
  // The Team room has a choice of its own until it is a part of the page Agents; what else stands there is of the one project.
  const reads = () => page.evaluate(() => {
    for (const own of document.querySelectorAll<HTMLElement>('[data-testid=team-picker]')) own.style.display = 'none';
    const all = [...document.querySelectorAll<HTMLElement>('body *')].filter((e) => e.checkVisibility());
    return [document.body.innerText, ...all.flatMap((e) => [e.getAttribute('aria-label'), e.getAttribute('title'), e instanceof HTMLSelectElement ? e.innerText : ''])].filter(Boolean).join('\n');
  });
  const found: Record<string, string[]> = {}, without: string[] = [];
  for (const hash of ALL.filter((one) => !BETWEEN.includes(one))) {
    await opens(page, hash);
    await expect(chosen(page), hash).toHaveAccessibleName(/bakery/);
    const lines = (await reads()).split('\n').filter((line) => OTHER.test(line));
    if (lines.length) found[hash] = [...new Set(lines)].slice(0, 6);
  }
  expect(found, 'of the zither, where the bakery is chosen').toEqual({});
  // And there is something of it where none is chosen: else the test above says nothing.
  for (const hash of ['#/', '#/inbox', '#/team', '#/team/agents', '#/team/scheduled', '#/team/finished', '#/watch', '#/library', '#/people', '#/records']) {
    await opens(page, hash, '');
    if (!OTHER.test(await reads())) without.push(hash);
  }
  expect(without, 'pages with nothing of the zither').toEqual([]);
});

test('what is chosen stays while one goes through the pages, and the address says it', async ({ page }) => {
  await opens(page, '#/', '');
  await ofProject(page, 'bakery');
  for (const name of ['Inbox', 'Board', 'Team', 'Library', 'People', 'Records']) {
    await bar(page).getByRole('link', { name: new RegExp(`^${name}`) }).first().click();
    await expect(chosen(page), name).toHaveAccessibleName(/bakery/);
    await expect(page, name).toHaveURL(/[?&]project=bakery/);
  }
  // A page about one project says which one, also while none is chosen, and there is another one for it, but not none.
  await opens(page, '#/places/rules', '');
  await expect(chosen(page)).toBeVisible();
  await expect(filter(page).getByRole('button', { name: /^Take .* out of the filter$/ })).toHaveCount(0);
  await expect((await opensFilter(page, 'Project')).getByRole('link', { name: 'zither' })).toBeVisible();
});

test('on a phone the filter says in full how many more things are chosen', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await opens(page, '#/library', 'bakery&of=organization');
  const rest = page.getByTestId('filter-by').getByText('+1');
  await expect(rest).toBeVisible();
  expect(await rest.evaluate((b) => b.scrollWidth - b.clientWidth), 'pixels cut off').toBeLessThanOrEqual(0);
});
