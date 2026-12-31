// The frame of the page (docs/adr/0034): the places and their addresses, on a computer and on a phone, the arrangements side by side, More with the
// settings. The answers of the daemon are made up.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts, rgb } from './contrast';
import { arrange, arrangement, arrangements, at, bar, beside, go, inPane, more, openSettings, place, restsAt, settings, show, theRed } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { long } from './courses';
import { ticket } from './tickets';
import { on } from '../src/lib/look.js';

let api: StandIn;
let pageErrors: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('ann', { team: 'shop', repo_url: 'https://github.com/example/app' }), agent('ben', { team: 'shop' })];
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});
async function open(page: Page, { theme = 'light', phone = false, to = '' } = {}) {
  if (phone) await page.setViewportSize({ width: 390, height: 780 });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); if (!localStorage.getItem('chepherd-theme')) localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(api.url + '/app/' + to);
  await bar(page).waitFor();
}
const content = (page: Page) => page.locator('#content');
const lit = (page: Page) => bar(page).locator('[aria-current="page"]');

test('the places stand at the left, the way back and a reload lead where one was, and the keys go through them', async ({ page }) => {
  await open(page);
  await expect(bar(page).locator('a, button')).toHaveText(['Agenity', 'Home', 'State', 'Board', 'Team', 'Library', 'New work', 'Projects', 'More']);
  await expect(lit(page)).toHaveText('Home');
  await expect(beside(page)).toBeVisible(); // the conversation stands beside every place
  await place(page, 'State').focus();
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('project-page')).toBeVisible();
  await expect(page).toHaveTitle('State · shop · Agenity');
  await page.keyboard.press('Tab'); // the next name: nothing takes the keyboard away
  await expect(place(page, 'Board')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('board')).toBeVisible();
  await page.reload();
  await expect(page.getByTestId('board')).toBeVisible();
  await expect(lit(page)).toHaveText('Board');
  await page.goBack();
  await expect(page.getByTestId('project-page')).toBeVisible();
  await page.goBack();
  await expect(lit(page)).toHaveText('Home');
  for (const [key, name] of [['4', 'Team'], ['3', 'Board'], ['5', 'Library'], ['2', 'State'], ['1', 'Home']]) {
    await page.keyboard.press(`Control+${key}`);
    await expect(lit(page)).toHaveText(name);
  }
});

test('what stands in an empty box to write in is never cut off', async ({ page }) => {
  api.sessions = [agent('lead', { team: 'shop', plan: { goal: 'x' } })];
  await open(page, { to: '#/talk/lead' });
  for (const width of [320, 390, 760, 960, 1240, 1360]) {
    await page.setViewportSize({ width, height: 860 });
    const box = page.getByRole('textbox', { name: /^Message to/ });
    await expect(box).toBeVisible();
    // It is drawn anew when the page changes its shape: what is gone has no width.
    await expect(async () => {
      const [text, room] = await box.evaluate((e: HTMLTextAreaElement) => {
        const s = getComputedStyle(e), c = document.createElement('canvas').getContext('2d')!;
        c.font = s.font;
        return [c.measureText(e.placeholder).width, e.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight)];
      });
      expect(text, `${width} wide`).toBeGreaterThan(20);
      expect(text, `${width} wide`).toBeLessThanOrEqual(room);
    }).toPass({ timeout: 4000 });
  }
});

test('beside a project stands the conversation with its own lead, and the head says of which project', async ({ page }) => {
  const lead = (team: string) => agent(`${team}-lead`, { team, repo_url: `https://github.com/example/${team}`, plan: { goal: team } });
  api.sessions = [lead('shop'), lead('blog'), agent('ben', { team: 'shop', repo_url: 'https://github.com/example/shop' })];
  api.itself = { state: 'idle' };
  const at = new Date().toISOString();
  api.messages = ['shop', 'blog'].map((team) => ({ id: team, author: `${team}-lead`, body: `This is the ${team}.`, created_at: at }));
  await page.setViewportSize({ width: 1360, height: 860 });
  await page.addInitScript(() => { if (!localStorage.getItem('ws-chat')) localStorage.setItem('ws-chat', 'blog-lead'); });
  await open(page, { to: '?project=shop#/board' });
  const talk = beside(page), head = talk.getByRole('heading', { level: 2 }), box = talk.getByRole('textbox'), other = page.getByRole('combobox', { name: 'Project' });
  await expect(head, 'not the one of the blog, with whom they spoke last').toHaveText('Tech Lead of shop');
  await expect(talk).toContainText('This is the shop.');
  await expect(box).toHaveAccessibleName('Message to Tech Lead of shop');
  await page.reload();
  await expect(head).toHaveText('Tech Lead of shop');
  // What they have begun to write waits where they wrote it.
  await box.fill('stop that');
  await other.selectOption('blog');
  await expect(head).toHaveText('Tech Lead of blog');
  await expect(box).toHaveValue('');
  await other.selectOption('shop');
  await expect(box).toHaveValue('stop that');
  await box.press('Enter');
  await expect.poll(() => api.messages.at(-1)).toMatchObject({ body: 'stop that', delivered: ['shop-lead'] });
  // With Agenity itself one speaks about all of them, so it stays.
  await talk.getByRole('button', { name: /^All conversations/ }).click();
  await page.getByTestId('chat-row').first().click();
  await expect(head).toHaveText('Agenity');
  await place(page, 'State').click();
  await expect(head).toHaveText('Agenity');
  await other.selectOption('blog');
  await expect(page).toHaveTitle('State · blog · Agenity');
  await expect(head).toHaveText('Agenity');
});

for (const [width, height] of [[390, 844], [1360, 860]]) test(`who hears "that" knows what the person has in front of them, ${width} wide`, async ({ page }) => {
  const of = { team: 'shop', repo_url: 'https://github.com/example/shop' };
  api.sessions = [agent('ann', { ...of, plan: { goal: 'shop' } }), agent('ben', of), agent('kim', { team: 'band', plan: { goal: 'band' } })];
  api.itself = { state: 'idle' };
  await page.setViewportSize({ width, height });
  const box = page.getByTestId('chat-box'), wide = width > 1240;
  const says = async (words: string) => {
    if (!wide) { await go(page, 'Talk'); if (!(await box.count())) await page.getByTestId('chat-row').filter({ hasText: 'Agenity' }).first().click(); }
    await box.fill(words);
    await box.press('Enter');
    await expect.poll(() => api.sent.at(-1)?.body).toBe(words);
    return api.sent.at(-1).place;
  };
  const there = wide ? {} : { before: true }; // on a phone the conversation fills the page, and they came to it from there
  await open(page, { to: '?project=band#/board' });
  await expect(page.locator('[data-place="board"]')).toBeVisible();
  if (wide && await page.getByTestId('conversation').getByRole('heading', { level: 2 }).innerText() !== 'Agenity') { await page.getByRole('button', { name: /^All conversations/ }).click(); await page.getByTestId('chat-row').filter({ hasText: 'Agenity' }).first().click(); }
  expect(await says('Stop that, please')).toEqual({ place: 'board', project: 'band', ...there });
  await page.goto(`${api.url}/app/?project=shop#/agent/ben`);
  await expect(page.locator('[data-place="agent"]')).toBeVisible();
  if (wide) expect((await says('And him')).agent, 'it is his page').toBe('ben');
  await page.goto(`${api.url}/app/?project=shop&at=2026-01-01T09:00:00Z#/state`);
  await expect(page.locator('[data-place="state"]')).toBeVisible();
  expect(await says('What was this')).toEqual({ place: 'state', project: 'shop', at: '2026-01-01T09:00:00.000Z', ...there });
  await page.goto(`${api.url}/app/?project=shop#/settings/voice`);
  await expect(page.locator('[data-place="settings"]')).toBeVisible();
  expect(await says('How does this work'), 'the settings are of no project').toEqual({ place: 'settings', ...there });
});

for (const [width, height] of [[390, 844], [1360, 860]]) test(`an agent that only this person can help is seen from every place, ${width} wide`, async ({ page }) => {
  const until = new Date(Date.now() + 36e5).toISOString(), of = { team: 'shop', repo_url: 'https://github.com/example/shop' };
  api.sessions = [agent('ann', { ...of, plan: { goal: 'shop' } }), agent('ben', { ...of, halt: { kind: 'limit', until } }), agent('cem', { ...of, halt: { kind: 'model' } }), agent('max', { team: 'default' })];
  api.itself = { state: 'idle' };
  await page.setViewportSize({ width, height });
  await open(page, { to: '#/library' });
  const calls = place(page, 'Team').getByRole('img', { name: 'An agent needs you' }), red = page.locator('[data-testid="agent"] .needs');
  await expect(place(page, 'Team')).toBeVisible();
  await expect(calls, 'one waits for its limit and one has a lead that was told: the person can do nothing').toHaveCount(0);
  await go(page, 'Team');
  await expect(page.getByTestId('agent')).toHaveCount(4);
  await expect(red, 'and Team says it the same way').toHaveCount(0);
  await expect(page.locator('.team section h2').first()).toHaveText('shop'); // who has no project stands after the projects
  await expect(page.locator('.agents section h2').last()).toHaveText('Without a project');
  api.sessions[2].halt = { kind: 'sign_in' };
  api.news();
  await expect(red).toHaveText(/sign-in/i);
  for (const at of ['#/', '#/board', '#/library', '#/more', '#/team']) {
    await page.goto(`${api.url}/app/${at}`);
    await expect(calls, at).toBeInViewport({ ratio: 1 });
    expect(await calls.evaluate((e) => getComputedStyle(e).backgroundColor), 'it is red').toBe(await theRed(page));
  }
  await page.screenshot({ path: test.info().outputPath(`calls-${width}.png`) });
  (api.sessions[2] as any).chat = { needs: undefined }; // it is the subscription of somebody else, who alone can sign in to it
  api.news();
  await expect(calls, 'this person cannot do it').toHaveCount(0);
  await expect(page.locator('[data-testid="agent"]').filter({ hasText: /sign-in/i }), 'Team says it all the same').toHaveCount(1);
  await expect(red).toHaveCount(0);
  Object.assign(api.sessions[2], { chat: {}, halt: { kind: 'plan' } });
  api.news();
  await expect(calls, 'a refused subscription is theirs too').toBeVisible();
  delete api.sessions[2].halt;
  api.news();
  await expect(calls, 'it is over').toHaveCount(0);
});

test('a project in which nobody is does not have the lead of another one beside it', async ({ page }) => {
  const of = (team: string, name = `${team}-lead`, more = {}) => agent(name, { team, repo_url: `https://github.com/example/${team}`, ...more });
  api.sessions = [of('blog', 'blog-lead', { plan: { goal: 'blog' } }), of('blog', 'ben'), of('shop', 'shop-lead', { plan: { goal: 'shop' } })];
  api.itself = { state: 'idle' };
  await page.setViewportSize({ width: 1360, height: 860 });
  await page.addInitScript(() => { if (!localStorage.getItem('ws-chat')) localStorage.setItem('ws-chat', 'shop-lead'); });
  await page.route('**/api/v1/teams', async (route) => {
    const r = await route.fetch(), all = await r.json(), list = Array.isArray(all) ? all : all.teams;
    if (!list.some((t: any) => t.name === 'garden')) list.push({ ...list[0], name: 'garden' });
    await route.fulfill({ response: r, json: all });
  });
  await open(page, { to: '?project=garden#/room' });
  const talk = beside(page), head = talk.getByRole('heading', { level: 2 });
  await expect(head, 'Agenity itself speaks about all of them').toHaveText('Agenity');
  // Beside the terminal of an agent stands somebody of its project.
  await talk.getByRole('button', { name: /^All conversations/ }).click();
  await page.getByTestId('chat-row').filter({ hasText: 'Tech Lead' }).last().click();
  await page.goto(`${api.url}/app/#/agent/ben`);
  await expect(head).toHaveText('Tech Lead of blog');
  // Without Agenity itself there is nobody, and one tap leads to all the others.
  api.itself = null as any;
  await page.goto(`${api.url}/app/?project=garden#/room`);
  await page.reload();
  await expect(talk).toContainText('There is nobody to speak with yet.');
  await expect(talk.getByRole('textbox')).toHaveCount(0);
  await talk.getByRole('link', { name: 'All conversations' }).click();
  await page.getByTestId('chat-row').first().click();
  await expect(talk.getByRole('textbox')).toBeVisible();
});

test('with one project its lead is the Tech Lead, and the project stands below', async ({ page }) => {
  api.sessions = [agent('shop-lead', { team: 'shop', repo_url: 'https://github.com/example/shop', plan: { goal: 'shop' } })];
  await page.setViewportSize({ width: 1360, height: 860 });
  await open(page, { to: '#/board' });
  await expect(beside(page).getByRole('heading', { level: 2 })).toHaveText('Tech Lead');
  await expect(beside(page).getByText(/^shop/)).toBeVisible();
});

for (const phone of [true, false]) test(`whatever comes into sight, the page itself stays where it is, ${phone ? 'on a phone' : 'on a computer'}`, async ({ page }) => {
  const from = (id: string, author: string, body: string, minutes: number, more = {}) => ({ id, author, body, created_at: new Date(Date.now() - minutes * 60_000).toISOString(), ...more });
  api.sessions = [agent('ann', { team: 'shop', repo_url: 'https://github.com/example/app', plan: { goal: 'A shop' } })];
  api.messages = [...Array(30).keys()].map((i) => from(`m${i}`, i % 2 ? 'ann' : 'operator', `Line ${i} of what they wrote each other.`, 90 - i, i % 2 ? {} : { delivered: ['ann'] }));
  api.messages.push(from('late', 'ann', 'Here is the answer to the first line.', 1, { answers: 'm0' }));
  if (!phone) await page.setViewportSize({ width: 1360, height: 860 });
  await open(page, { phone, to: '#/talk/ann' });
  const stands = () => bar(page).evaluate((e) => Math.round(e.getBoundingClientRect().top)), top = await stands();
  await page.getByTestId('answered-above').getByRole('button').or(page.getByTestId('answered-above')).first().click();
  await expect(page.getByTestId('message').filter({ hasText: 'the answer to the first line' })).toBeInViewport();
  expect(await stands(), 'the names of the places').toBe(top);
  await page.getByTestId('message').last().evaluate((e) => e.scrollIntoView({ block: 'start' }));
  expect(await stands(), 'the names of the places').toBe(top);
});

test('an arrangement can be added, named, deleted, and the usual ones come back', async ({ page }) => {
  await open(page);
  await show(page, 'Agents');
  expect(await arrangements(page)).toEqual(['Agents', 'Terminal', 'Changes']);
  await arrangement(page).click();
  await page.getByRole('menuitem', { name: 'New one' }).click();
  await expect(arrangement(page)).toContainText('Arrangement 4');
  await page.getByRole('button', { name: 'More for Arrangement 4' }).click();
  await page.getByRole('menuitem', { name: 'Rename' }).click();
  const name = page.getByRole('textbox', { name: 'Name of the view' });
  await expect(name).toBeFocused();
  await name.fill('Mine');
  await name.press('Enter');
  await expect(arrangement(page)).toContainText('Mine');
  await expect(page).toHaveURL(/#\/watch\/mine$/);
  await arrange(page, 'Changes');
  await page.getByRole('button', { name: 'More for Changes' }).click();
  await page.getByRole('menuitem', { name: 'Delete' }).click();
  expect(await arrangements(page)).toEqual(['Agents', 'Terminal', 'Mine']);
  await arrangement(page).click();
  await page.getByRole('menuitem', { name: 'The usual views' }).click();
  const all = await arrangements(page);
  expect(all).toHaveLength(4);
  expect(all).toEqual(expect.arrayContaining(['Changes', 'Mine'])); // what a person made stays
});

test('what a person had before 0.32 is left as they changed it, and what is a place now is no arrangement', async ({ page }) => {
  const pane = (widget: string) => ({ kind: 'leaf', id: widget, widget, config: {} });
  const two = (kind: string, a: object, b: object) => ({ kind, id: kind + Math.random(), ratio: 0.3, a, b });
  const old = [
    { id: 'a', name: 'Chat', layout: pane('chat') }, { id: 'b', name: 'Work', layout: two('h', pane('sessions'), pane('inspector')) },
    { id: 'c', name: 'Team room', layout: two('h', pane('sessions'), pane('transcript')) }, { id: 'd', name: 'Board', layout: two('h', pane('kanban'), pane('sessions')) },
    { id: 'e', name: 'My corner', layout: pane('events') }, { id: 'f', name: 'Whom', layout: two('h', pane('mesh'), pane('tasks')) },
  ];
  await page.addInitScript((w) => { if (localStorage.getItem('ws-workspaces-v6')) return; for (const k of ['changes', 'project', 'chat']) localStorage.setItem(`ws-${k}-tab`, 'added'); localStorage.setItem('ws-workspaces-v6', w); }, JSON.stringify(old));
  await open(page);
  await show(page, 'Team room'); // nobody had changed it: it is the place of that name
  await expect(page.getByTestId('team-transcript')).toBeVisible();
  await show(page, 'My corner');
  expect(await arrangements(page)).toEqual(['Agents', 'Board', 'My corner', 'Whom']);
  await arrange(page, 'Board');
  await expect(page.locator('.leaf')).toHaveCount(2); // the person's own arrangement
  await arrange(page, 'Whom'); // two panes that are gone show the nearest to them
  await expect(page.locator('.srow')).toHaveCount(2);
  await expect(page.getByTestId('team-transcript')).toBeVisible();
});

test('on a phone the five places are below, and More holds the others', async ({ page }, info) => {
  await open(page, { phone: true });
  const places = bar(page).getByRole('link');
  await expect(places).toHaveText(['Home', 'Board', 'Talk', 'Team', 'Library']);
  const b = (await bar(page).boundingBox())!;
  expect(Math.round(b.y + b.height)).toBe(780);
  for (const t of await places.all()) expect((await t.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await more(page);
  await expect(settings(page).locator('.nav-item')).toHaveText(['New work', 'State', 'Projects', 'Team room', 'Appearance', 'Voice', 'Accounts', 'Phones', 'Clusters', 'Costs and limits', 'All agents', 'Roles', 'Skills', 'Project rules', 'Checks', 'About', 'Dark theme', 'Sign out']);
  for (const width of [360, 390]) {
    await page.setViewportSize({ width, height: 780 });
    const entry = settings(page).getByRole('link', { name: 'Clusters', exact: true });
    await entry.scrollIntoViewIfNeeded();
    expect((await entry.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
    await page.screenshot({ path: info.outputPath(`more-${width}.png`) });
  }
  await show(page, 'Agents');
  await expect(page.locator('.srow')).toHaveCount(2);
  await more(page, 'New work');
  await expect(page.getByTestId('ws-start')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
});

test('nothing moves in the list at the left when Talk comes and goes, and a choice of a project is as wide as its name', async ({ page }) => {
  api.sessions.push(agent('cem', { team: 'blog', plan: { goal: 'A blog' } }));
  await page.setViewportSize({ width: 1360, height: 860 });
  await open(page);
  const where = () => page.locator('nav.rail > a').evaluateAll((all) => Object.fromEntries(all.map((a) => [a.textContent!.trim(), a.getBoundingClientRect().top]).filter(([n]) => ['Home', 'State', 'Board', 'Team', 'Library'].includes(n as string))));
  const before = await where();
  expect(Object.keys(before)).toHaveLength(5);
  await expect(place(page, 'Talk')).toHaveCount(0);
  await go(page, 'Team');
  await content(page).getByRole('link', { name: 'Side by side' }).click();
  await expect(place(page, 'Talk')).toBeVisible();
  expect(await where()).toEqual(before);
  for (const to of ['#/board', '#/']) {
    await page.goto(`${api.url}/app/?project=shop${to}`);
    const choice = content(page).getByRole('combobox', { name: 'Project' });
    await expect(choice).toBeVisible();
    expect((await choice.boundingBox())!.width, to).toBeLessThan(110); // "All projects" needs 122
  }
});

test('on a phone each of the five is one tap away from anywhere, and shows what it is for', async ({ page }) => {
  api.itself = { state: 'works' };
  api.tells('ann', 'question', 'Which bank account gets the payments?', { choices: ['The one of the shop'], at: new Date().toISOString() });
  await open(page, { phone: true });
  const says: [string, () => Promise<unknown>][] = [
    ['Home', async () => { await expect(page.getByTestId('home-says')).toBeInViewport(); await expect(page.getByTestId('question').getByRole('button', { name: 'The one of the shop' })).toBeInViewport(); }], // how far it is, and what waits for the person
    ['Board', () => expect(page.getByText('The first issue')).toBeInViewport()],
    ['Talk', () => expect(page.getByTestId('chat-box')).toBeInViewport()],
    ['Team', () => expect(page.locator('.term-pane')).toBeInViewport()], // the terminal of the agent one looked at last
    ['Library', () => expect(content(page).getByRole('heading', { name: 'Library', exact: true })).toBeInViewport()],
  ];
  for (const from of ['#/', '#/state', '#/board', '#/talk/ann', '#/team', '#/agent/ben/files', '#/watch/terminal', '#/library', '#/settings/roles', '#/projects', '#/room']) {
    for (const [name, shows] of says) {
      await page.evaluate((h) => { location.hash = h; }, from);
      await expect(bar(page)).toBeVisible();
      const inside = from !== '#/' && !!(await place(page, name).getAttribute('aria-current')); // one is there already: then to its beginning
      await place(page, name).click();
      if (inside && name === 'Talk') await expect(page.getByTestId('chat-row')).toHaveCount(3);
      else if (inside && name === 'Team') await expect(page.getByTestId('agent')).toHaveCount(2);
      else await shows();
      if (name === 'Team' && !inside) for (const one of ['ben', 'ann']) { // each other terminal is one more tap away
        await page.getByTestId('agents-strip').getByRole('link', { name: one }).click();
        await expect(page.locator(`.term-pane[data-agent="${one}"]`)).toBeInViewport();
      }
    }
  }
});

// A computer that does something else as well takes twice the milliseconds for the same page. So each place is compared with a fixed piece of work that
// the same page does right before and right after it: 1 is what 200 cards by themselves take.
test('500 tickets, 20 agents and their talk on a phone: each place stands with the tap', async ({ browser }, info) => {
  test.setTimeout(180_000);
  const now = Date.UTC(2026, 2, 10, 12), url = 'https://github.com/example/shop', names = Array.from({ length: 20 }, (_, i) => `helper-${i + 1}`);
  api.sessions = names.map((name, i) => agent(name, { team: 'shop', repo_url: url, plan: i ? undefined : { goal: 'A shop' }, idle_seconds: i, crew: { ticket: { number: i + 1, title: `Piece ${i + 1}`, url: `${url}/issues/${i + 1}` } } }));
  api.board = { server: 'GitHub', cards: Array.from({ length: 500 }, (_, i) => ticket(i + 1, `Piece ${i + 1} of what the bakery wants to have`, ['wishes', 'ready', 'work', 'built', 'proven'][i % 5], { points: [1, 2, 3, 5, 8][i % 5] })) } as any;
  api.course = { shop: long(50_000, 500, now) } as any;
  api.messages = Array.from({ length: 2000 }, (_, i) => ({ id: `m${i}`, author: i % 2 ? names[i % 20] : 'operator', body: `Piece ${i} is **done**, see #${1 + (i % 500)}, and a longer line about what comes after it.`, created_at: new Date(now - (2000 - i) * 60_000).toISOString(), delivered: i % 2 ? undefined : [names[(i + 1) % 20]] })) as any;
  const SHOWS: Record<string, string> = { Board: '[data-testid=ticket-card]', Talk: '[data-testid=chat-row]', Team: '.term-pane', Library: '.library, [data-testid=library]', Home: '[data-testid=home] header' };
  const first: Record<string, number[]> = {}, then: Record<string, number[]> = {}, cards: number[] = [], pieces: number[] = [];
  for (let phone = 0; phone < 3; phone++) { // each one comes to every place the first time once
    const context = await browser.newContext({ hasTouch: true, isMobile: true, deviceScaleFactor: 3, viewport: { width: 390, height: 844 } }), page = await context.newPage(), cdp = await context.newCDPSession(page);
    await page.addInitScript(() => {
      localStorage.setItem('chepherd-token', 'x');
      // With `still` the page begins no other picture until it is taken away: so what is counted ends at the same moment each time.
      const w = window as any, next = w.requestAnimationFrame.bind(w), held: FrameRequestCallback[] = [];
      w.still = false;
      w.requestAnimationFrame = (draws: FrameRequestCallback) => next((t: number) => { if (w.still) held.push(draws); else draws(t); });
      w.goesOn = () => { w.still = false; for (const draws of held.splice(0)) w.requestAnimationFrame(draws); };
      w.picture = () => new Promise((goes) => next(() => setTimeout(goes))); // after the next one
    });
    await cdp.send('Performance.enable', { timeDomain: 'threadTicks' });
    await page.goto(`${api.url}/app/?project=shop`);
    await expect(page.getByTestId('home-says').or(page.getByRole('heading', { name: /points proven/ })).first()).toBeVisible({ timeout: 20_000 });
    await page.waitForTimeout(3000); // the pieces of the other places are fetched while the page rests
    const PARTS = ['ScriptDuration', 'RecalcStyleDuration', 'LayoutDuration'];
    const spent = async () => { const all = new Map((await cdp.send('Performance.getMetrics')).metrics.map((m) => [m.name, m.value * 1000])); return PARTS.reduce((sum, n) => sum + all.get(n)!, 0); };
    const takes = async (does: () => Promise<unknown>) => { const before = await spent(); await does(); return (await spent()) - before; };
    const piece = () => takes(() => page.evaluate(async () => {
      const all = document.body.appendChild(document.createElement('ul'));
      all.style.cssText = 'position: fixed; inset: 0 auto auto 0; width: 300px; visibility: hidden';
      for (let i = 0; i < 200; i++) {
        const card = document.createElement('li'), name = document.createElement('b'), line = document.createElement('span');
        card.style.cssText = 'display: block; padding: 11px 12px';
        name.textContent = `Piece ${i + 1} of what the bakery wants to have`;
        line.textContent = `Story #${i + 1}, ${i % 8} points`;
        card.append(name, line);
        all.append(card);
        card.getBoundingClientRect();
      }
      await (window as any).picture();
      all.remove();
      await (window as any).picture();
    }));
    for (let i = 0; i < 5; i++) await piece(); // until it takes the same each time
    let was = await piece();
    for (let round = 0; round < 3; round++) for (const name of ['Board', 'Talk', 'Team', 'Library', 'Home']) {
      const ms = await takes(async () => {
        const { stands, count } = await page.evaluate(async ([name, shows]) => {
          const w = window as any, from = performance.now(), there = () => [...document.querySelectorAll(shows)].some((e) => e.checkVisibility());
          [...document.querySelectorAll<HTMLElement>('nav.bar a')].find((a) => a.textContent!.trim().startsWith(name))!.click();
          do await w.picture(); while (!there() && performance.now() - from < 5000);
          w.still = true;
          return { stands: there(), count: document.querySelectorAll('[data-testid=ticket-card]').length };
        }, [name, SHOWS[name]]);
        expect(stands, `${name} stands`).toBe(true);
        if (name === 'Board') cards.push(count);
      });
      await page.evaluate(() => (window as any).goesOn());
      await expect(place(page, name)).toHaveAttribute('aria-current', 'page');
      await page.waitForTimeout(400);
      const is = await piece(), ratio = Math.round((ms / ((was + is) / 2)) * 100) / 100;
      ((round ? then : first)[name] ??= []).push(ratio);
      pieces.push(Math.round(was = is));
    }
    await context.close();
  }
  const middle = (all: number[]) => all.sort((a, b) => a - b)[all.length >> 1];
  const took = Object.fromEntries(Object.keys(first).map((name) => [name, { first: middle(first[name]), then: middle(then[name]) }]));
  console.log(`MEASURED places ${JSON.stringify(took)} all ${JSON.stringify({ first, then, cards, pieces })}`);
  await info.attach('measured', { body: JSON.stringify(took) });
  // By place: the first time, and later. A board that lays out all of its 500 cards at once takes 7 to 9.6, and 5.4 to 8.4.
  const MOST: Record<string, [number, number]> = { Board: [3.2, 2], Talk: [3.6, 2.6], Team: [1.8, 1.6], Library: [1.4, 1.1], Home: [1.4, 1.3] };
  for (const [name, [first, then]] of Object.entries(MOST)) { expect.soft(took[name].first, `${name}, the first time`).toBeLessThan(first); expect.soft(took[name].then, `${name}, later`).toBeLessThan(then); }
  expect(Math.max(...cards), 'cards that are laid out when the board stands').toBeLessThan(40);
});

// A lazy program would take the ID away and say nothing, or change one place: so each has to say the name, and none the ID.
test('a model has one name wherever it stands, and its ID is never seen', async ({ page }) => {
  test.slow();
  const url = 'https://github.com/example/shop', now = Date.UTC(2026, 2, 10, 12), opus = 'claude-opus-5-6';
  api.sessions = [
    agent('ada', { team: 'shop', repo_url: url, model: opus, plan: { goal: 'A shop', state: 'waits', at: '2026-01-01T00:00:00Z', how: 'One writes.', together: 2, agents: [{ program: 'claude-code', model: 'claude-sonnet-5-6', does: 'writes the code' }] } }),
    agent('ben', { team: 'shop', repo_url: url, stat_sheet: { model_tier: opus } }), agent('cem', { team: 'shop', repo_url: url, model: opus, stat_sheet: { model_tier: opus }, halt: { kind: 'model' } }),
  ];
  api.raci = { shop: { team: 'shop', lead: 'ada', goal: 'A shop', who: [{ name: 'person' }, { name: 'ada', program: 'claude-code', model: opus, leads: true }, { name: 'ben', program: 'claude-code' }], rows: [{ role: 'tech-lead', parts: { ada: 'A' } }] } };
  api.economy = { subscriptions: [], agents: [{ name: 'ada', roles: ['tech-lead'], program: 'claude-code', model: opus }, { name: 'ben', program: 'codex' }] };
  api.skillFit = { checks: true, skills: [{ id: 'tdd', name: 'Tests first', asks: 'A test for each thing.', full: 'Write the test.', measurable: true }], models: [{ program: 'claude-code', model: opus, fits: { tdd: { level: 'light', by: 'person' } } }] };
  api.course = { shop: long(200, 20, now) } as any;
  api.vault = [{ id: 'k', provider: 'claude-oauth', label: 'Work' }];
  api.providers = [];
  await page.setViewportSize({ width: 1360, height: 900 });
  await open(page, { to: '#/home' });
  const says = () => page.evaluate(() => {
    const all = [document.body.innerText];
    for (const e of document.querySelectorAll('[aria-label], [title], [placeholder], option')) all.push(e.getAttribute('aria-label') ?? '', e.getAttribute('title') ?? '', e.getAttribute('placeholder') ?? '', e.tagName === 'OPTION' ? e.textContent! : '');
    return all.join('\n');
  });
  const names: Record<string, string> = { '#/state': 'Opus 5.6', '#/team': 'Opus 5.6', '#/agent/ada/about': 'Opus 5.6', '#/agent/ben/about': 'Opus 5.6', '#/talk/ada': 'Opus 5.6', '#/talk/cem': 'Opus 5.6', '#/settings/costs': 'Claude Code, Opus 5.6', '#/settings/skills': 'Opus 5.6 on Claude Code', '#/new': 'Claude Code with Opus 5.6' };
  const seesNone = async (at: string) => expect((await says()).match(/\b(?:claude-(?:opus|sonnet|haiku|fable)|gpt|glm|kimi|gemini|deepseek)-[\w.\-]*\d[\w.\-]*/gi) ?? [], at).toEqual([]);
  for (const at of ['#/home', '#/board', '#/library', '#/room', '#/projects', '#/more', '#/settings/accounts', '#/settings/roles', '#/settings/runtime', ...Object.keys(names)]) {
    await page.evaluate((to) => { location.hash = to; }, at);
    if (names[at]) await expect.poll(says, `${at} says which model it is`).toContain(names[at]);
    else await page.waitForTimeout(500);
    await seesNone(at);
  }
  await page.evaluate(() => { location.hash = '#/talk/ada'; });
  await page.getByRole('button', { name: 'Read the plan' }).first().click();
  await expect(page.getByRole('dialog'), 'the plan').toContainText('Claude Code, Sonnet 5.6');
  await seesNone('the plan');
});

test('a phone opens where the person was, and with Agenity itself when it is alone', async ({ page }, info) => {
  const again = async (to: string) => { await page.goto(api.url + '/favicon.svg'); await page.goto(api.url + '/app/' + to); await bar(page).waitFor(); };
  await open(page, { phone: true });
  await expect(lit(page)).toHaveText('Home');
  await show(page, 'Board');
  await page.reload();
  await expect(page.getByText('The first issue')).toBeVisible();

  // The agents have stopped. What has its place in the address stays, says so, and there they are started again.
  api.sessions = api.sessions.map((s) => ({ ...s, live: false, coming_back: { state: 'stopped' } }));
  await again('#/team');
  await expect(page.getByTestId('agent')).toHaveCount(2);
  await expect(page.getByTestId('agent').first()).toContainText('Stopped');
  await page.getByRole('button', { name: 'More for ann' }).click();
  await page.getByRole('menuitem', { name: 'Start', exact: true }).click();
  await expect.poll(() => api.calls).toContain('POST /api/v1/sessions/ann/start');

  // Nobody is there any more but Agenity itself: one speaks with it.
  api.sessions = [];
  api.itself = {};
  await again('');
  await expect(page.getByTestId('chat-box')).toBeVisible();
  await page.screenshot({ path: info.outputPath('phone-opens.png') });
  // Who asks for a place by its address or in the bar gets it.
  await again('#project');
  await expect(content(page)).toHaveAttribute('data-place', 'state');
  await expect(content(page)).toContainText('There is no project yet');
  await go(page, 'Home');
  await expect(content(page)).toHaveAttribute('data-place', 'home');
  // A wide page stays where it was.
  await page.setViewportSize({ width: 1400, height: 900 });
  await again('');
  await expect(lit(page)).toHaveText('Home');
  await page.waitForTimeout(1000);
  await expect(lit(page)).toHaveText('Home');
});

test('an old address leads to where the same stands now', async ({ page }) => {
  await open(page);
  for (const [old, now, what] of [['#mesh', '#/team', 'team'], ['#tasks', '#/team', 'team'], ['#team-room', '#/room', 'room'], ['#chat', '#/talk', 'talk'], ['#terminal', '#/watch/terminal', 'watch'], ['#/board/7/x', '#/board', 'board'], ['?settings=roles', '#/settings/roles', 'settings']]) {
    await page.goto(api.url + '/favicon.svg');
    await page.goto(api.url + '/app/' + old);
    await expect(content(page), old).toHaveAttribute('data-place', what);
    expect(new URL(page.url()).hash, old).toBe(now);
  }
});

test('the project stands in the address, holds for each place, and the way back leads to the one before', async ({ page }) => {
  api.sessions.push(agent('cem', { team: 'blog', repo_url: 'https://github.com/example/blog' }));
  await open(page, { to: '?project=shop#/board' });
  const choice = content(page).getByLabel('Project', { exact: true });
  await expect(choice).toHaveValue('shop');
  await choice.selectOption('blog');
  await expect(page).toHaveURL(/\?project=blog#\/board$/);
  await place(page, 'State').click();
  await expect(content(page).getByLabel('Project', { exact: true })).toHaveValue('blog');
  await bar(page).getByRole('group', { name: 'Projects' }).getByRole('link', { name: 'shop' }).click();
  await expect(page).toHaveURL(/\?project=shop#\/state$/);
  await page.goBack();
  await expect(page).toHaveURL(/\?project=blog#\/state$/);
  await expect(content(page).getByLabel('Project', { exact: true })).toHaveValue('blog');
  await page.reload();
  await expect(content(page).getByLabel('Project', { exact: true })).toHaveValue('blog');
});

const LONG = 'Donaudampfschifffahrtsgesellschaftskapitän orders bread for the whole crew';
const BENS = [{ roles: ['Frontend Developer'], ticket: { number: 12, title: 'The order page' } }, { roles: ['Backend Developer', 'QA Engineer', 'Code Reviewer'], ticket: { number: 13, title: LONG } }] as any[];
for (const phone of [true, false]) test(`an agent is one row, its terminal one tap away, and what can be done with it in its menu, ${phone ? 'phone' : 'computer'}`, async ({ page }, info) => {
  api.sessions = [agent('ann', { team: 'shop', role: 'orchestrator', plan: { goal: 'x' }, model_name: 'Opus 5.6', idle_seconds: 400 }), ...Array.from({ length: 8 }, (_, i) => agent(`ben${i}`, { team: 'shop', role: 'qa-engineer', model_name: 'GPT-6.3 Astra', idle_seconds: 1, bytes_5m: 900, crew: BENS[i] })),
    agent('full', { team: 'shop', model_name: 'Opus 5.6', halt: { kind: 'limit', until: new Date(Date.now() + 36e5).toISOString() } })];
  await open(page, { phone, to: '#/team' });
  const one = (name: string) => page.locator(`[data-testid="agent"][data-agent="${name}"]`), menu = page.getByRole('menuitem');
  await expect(one('ann')).toContainText(/ann\s+Tech Lead · Opus 5.6\s*Quiet for 6 minutes/);
  // Each says what it is for in this project and which ticket it is on, as "Who does what" and Home do.
  await expect(one('ben0')).toHaveText(/ben0\s+Frontend Developer · GPT-6.3 Astra\s*Works now\s*#12 The order page\s*$/);
  await expect(one('ben1')).toHaveText(/ben1\s+Backend Developer, QA Engineer and 1 more · GPT-6.3 Astra\s*Works now\s*#13 Donau/);
  await expect(one('ben2')).toHaveText(/ben2\s+GPT-6.3 Astra\s*Works now\s*$/);
  for (const name of ['ann', 'ben2', 'ben7']) expect((await one(name).boundingBox())!.height, name).toBeLessThan(76);
  expect((await one('ben0').boundingBox())!.height, 'its role and its model under its name on a phone').toBeLessThan(phone ? 88 : 76);
  // Who can go on stands there with its way on; nobody else has a button beside its menu.
  await expect(one('full').getByRole('button', { name: 'Continue with …' })).toBeVisible();
  await expect(one('ben0').getByRole('button')).toHaveText(['']);
  await one('ben0').getByRole('button', { name: 'More for ben0' }).click();
  await expect(menu.first()).toHaveText('Watch');
  await expect(menu.nth(1)).toHaveText('Continue with …');
  await page.keyboard.press('Escape');
  expect(await paleTexts(page, '.team')).toEqual([]);
  await page.screenshot({ path: info.outputPath(`team-${phone ? 'phone' : 'computer'}.png`) });
  const ticket = one('ben1').getByRole('link', { name: /^#13/ }), row = (await one('ben1').boundingBox())!, size = (await ticket.boundingBox())!;
  expect(size.height, 'a finger hits it').toBeGreaterThanOrEqual(43.5);
  expect(size.x + size.width, 'a long title stays in its row').toBeLessThanOrEqual(row.x + row.width);
  await ticket.click();
  await expect(page).toHaveURL(/\?project=shop#\/ticket\/13$/);
  await page.goBack();
  // The next ticket shows by itself, and one finds an agent by what it is for and by its ticket.
  api.sessions[1].crew = { roles: ['Frontend Developer'], ticket: { number: 14, title: 'The menu' } };
  api.news();
  await expect(one('ben0')).toContainText('#14 The menu');
  for (const [words, name] of [['frontend', 'ben0'], ['donau', 'ben1']]) {
    await page.getByLabel('Find an agent').fill(words);
    await expect(page.getByTestId('agent')).toHaveCount(1);
    await expect(one(name)).toBeVisible();
  }
  const at = (await one('ben1').boundingBox())!;
  await page.mouse.click(at.x + at.width / 2, at.y + 14); // anywhere in the row but on the ticket
  await expect(page).toHaveURL(/#\/agent\/ben1$/);
});

for (const [theme, phone] of [['light', true], ['dark', false]] as const) test(`the settings of an agent and of a team: each row says how it is, opens alone, and can be read, ${theme}, ${phone ? 'phone' : 'computer'}`, async ({ page }, info) => {
  api.sessions = [agent('ann', { team: 'shop', role: 'orchestrator', roles: ['backend-developer'], model_name: 'Opus 5.6', system_prompt: 'You build the shop.' }), agent('ben', { team: 'shop' })];
  api.vault = [{ id: 'k1', label: 'mine', provider: 'deepseek-api' }];
  await open(page, { theme, phone, to: '#/team' });
  const over = page.getByRole('dialog'), heads = over.getByRole('heading', { level: 3 }).getByRole('button');
  const all = async (says: string, rows: RegExp[]) => {
    await page.getByRole('menuitem', { name: says }).click();
    await restsAt(over);
    await expect(heads).toHaveText(rows);
    for (let i = 0; i < rows.length; i++) {
      if (await heads.nth(i).getAttribute('aria-expanded') !== 'true') await heads.nth(i).click();
      await expect(over.getByRole('heading', { level: 3 }).getByRole('button', { expanded: true })).toHaveCount(1);
      await over.locator('button:disabled').evaluateAll((l) => l.forEach((e) => { (e as HTMLButtonElement).disabled = false; })); // what may be pressed has to be read
      expect(await paleTexts(page, 'dialog'), String(rows[i])).toEqual([]);
      if (phone) expect(await over.locator('button:visible, select:visible, input:visible, textarea:visible').evaluateAll((l) => l.map((e) => e.getBoundingClientRect()).filter((b) => b.height < 44 || b.width < 44 || b.right > innerWidth).length), String(rows[i])).toBe(0);
      await page.screenshot({ path: info.outputPath(`${says.replace(' ', '-')}-${i}-${theme}.png`) });
    }
  };
  await page.getByRole('button', { name: 'More for ann' }).click();
  await all('Agent settings', [/^\s*Its model and its limits\s+Opus 5.6/, /^\s*What it was told\s+You build the shop\./, /^\s*What it answers for\s+Backend developer/, /^\s*The rules of its team/, /^\s*Its teams/, /^\s*Its name\s+ann/, /^\s*Keys of this installation\s+1 key, for all agents/]);
  await over.getByRole('button', { name: 'Close' }).click();
  await expect(over).toHaveCount(0);
  await page.getByRole('button', { name: 'More for team shop' }).click();
  await all('Team settings', [/^\s*Its agents/, /^\s*Its rules/, /^\s*Its name and how its agents talk\s+Through the one who leads/, /^\s*Delete the team/]);
});

for (const [width, look] of [[390, 'light'], [1360, 'dark']] as const) test(`the door has the look of the page, ${width} wide, ${look}`, async ({ page }, info) => {
  await page.setViewportSize({ width, height: 700 });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.removeItem('chepherd-token'); }, look);
  await page.goto(`${api.url}/app/`);
  const door = page.locator('.login'), field = door.getByRole('textbox', { name: 'Sign-in token' });
  await expect(door.getByRole('heading', { level: 1, name: 'Welcome back' })).toBeVisible();
  expect(await door.locator('header').evaluate((e) => getComputedStyle(e).backgroundColor)).toBe(rgb(on('sun', look as 'light' | 'dark').ground));
  await door.getByRole('button', { name: 'Enter' }).click();
  await expect(door.getByRole('alert')).toHaveText('Paste the sign-in token first.');
  await field.fill('wrong');
  await door.getByRole('button', { name: 'Enter' }).click();
  await expect(door.getByRole('alert')).toHaveText('This is not the token of this Agenity, or it holds no more. Copy the whole of it again.');
  for (const part of [field, door.getByRole('button', { name: 'Enter' })]) await expect(part).toBeInViewport({ ratio: 1 });
  expect(await paleTexts(page, '.login')).toEqual([]);
  await page.screenshot({ path: info.outputPath(`door-${width}.png`) });
});

test('what is refused in the settings of an agent is said where it was asked', async ({ page }) => {
  api.sessions = [agent('ann', { team: 'shop' })];
  await open(page, { to: '#/team' });
  await page.getByRole('button', { name: 'More for ann' }).click();
  await page.getByRole('menuitem', { name: 'Agent settings' }).click();
  await page.route('**/api/v1/sessions/ann/stat-sheet', (r) => r.fulfill({ status: 400, json: { error: 'the model is not known here' } }));
  await page.getByRole('button', { name: 'Its model and its limits' }).click();
  await page.getByLabel('What one session may cost, in US dollars').fill('5');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('alert')).toHaveText('The model is not known here.');
  // What was written stays, and goes once it is taken.
  await expect(page.getByLabel('What one session may cost, in US dollars')).toHaveValue('5');
  await page.unroute('**/api/v1/sessions/ann/stat-sheet');
  const goes = page.waitForRequest((r) => r.url().endsWith('/sessions/ann/stat-sheet'));
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  expect((await goes).postDataJSON()).toEqual({ token_budget_usd: 5 });
  // A limit that is emptied is taken away, and what nothing goes by is not asked.
  api.sessions[0].stat_sheet = { model_tier: 'opus', token_budget_usd: 5, context_budget: 200000, velocity_expect: 'high' };
  await page.reload();
  await page.getByRole('button', { name: 'More for ann' }).click();
  await page.getByRole('menuitem', { name: 'Agent settings' }).click();
  await page.getByRole('button', { name: 'Its model and its limits' }).click();
  await expect(page.getByRole('dialog').locator('input:visible, select:visible')).toHaveCount(2);
  await page.getByLabel('What one session may cost, in US dollars').fill('');
  const gone = page.waitForRequest((r) => r.url().endsWith('/sessions/ann/stat-sheet'));
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  expect((await gone).postDataJSON()).toEqual({ model_tier: 'opus', token_budget_usd: 0 });
});

test('who goes back finds a long page as far down as they left it', async ({ page }) => {
  api.sessions = Array.from({ length: 60 }, (_, i) => agent(`a${String(i).padStart(2, '0')}`, { team: 'shop', repo_url: 'https://github.com/example/app' }));
  await open(page, { to: '#/team' });
  const one = page.getByTestId('agent').filter({ hasText: 'a40' }), list = page.locator('[data-place="team"] .team');
  await one.scrollIntoViewIfNeeded();
  const down = await list.evaluate((e) => Math.round(e.scrollTop));
  expect(down).toBeGreaterThan(500);
  await one.getByRole('link', { name: 'a40' }).click();
  await expect(page.locator('.term-pane[data-agent="a40"]')).toBeVisible();
  await page.goBack();
  await expect(one).toBeInViewport();
  expect(Math.abs(await list.evaluate((e) => Math.round(e.scrollTop)) - down)).toBeLessThan(3);
  await place(page, 'Board').click();
  await place(page, 'Team').click(); // not the way back: it begins at the top
  await expect(page.getByTestId('agent').first()).toBeInViewport();
});

test('under Team the chosen project stands first and in sight, however many there are', async ({ page }, info) => {
  const name = (i: number) => `team-${String(i).padStart(2, '0')}`, all = Array.from({ length: 14 }, (_, i) => name(i));
  api.sessions = all.map((team, i) => agent(`a${i}`, { team }));
  await open(page, { phone: true, to: '?project=team-13#/team' });
  const names = page.locator('[data-place="team"] .agents section h2');
  await expect(names).toHaveText(['team-13', ...all.slice(0, 13)]);
  await expect(names.first()).toBeInViewport();
  await page.screenshot({ path: info.outputPath('team-chosen-390.png') });
  await page.setViewportSize({ width: 1360, height: 860 });
  await page.screenshot({ path: info.outputPath('team-chosen-1360.png') });
});

test('new work is for the project that one is in, and never for another one', async ({ page }) => {
  const github = { id: 'github-ada', kind: 'github', repo_url: 'https://github.com', login: 'ada', display_name: 'ada at github.com', registered_at: '2026-01-01T00:00:00Z' };
  api.providers = [{ ...github, id: 'github-bob', login: 'bob', display_name: 'bob at github.com' }, github];
  const lead = (name: string, team: string, repo_url?: string) => agent(name, { team, plan: { goal: 'x' }, ...(repo_url && { repo_url }) });
  api.git = 'http://127.0.0.1:3000';
  api.sessions = [lead('bea', 'band', 'https://github.com/ada/band'), lead('cem', 'bakery', 'https://github.com/ada/bakery'), lead('dan', 'choir', 'https://github.com/ada/choir'), lead('eva', 'drums', `${api.git}/agenity/drums`), lead('fay', 'far', 'https://git.example.org/x/far'), lead('gil', 'talk')];
  api.earlier = [{ account: 'github-bob', address: 'https://github.com/ada/band.git', folder: 'band' }, { account: 'github-bob', address: 'https://github.com/ada/bakery.git', folder: 'bakery' }]; // the band was the last one
  await open(page);
  for (const [team, first, says] of [
    ['bakery', 'cem', 'Project ada/bakery on bob at github.com.'], // on the account of the last time
    ['band', 'bea', 'Project ada/band on bob at github.com.'],
    ['choir', 'dan', 'Project ada/choir on ada at github.com.'], // nobody has begun work there from here yet
    ['drums', 'eva', 'Project agenity/drums on the built-in Git server.'],
    ['far', 'fay', 'A new project on bob at github.com.'], // no account reaches it
    ['talk', 'gil', 'A new project on bob at github.com.'], // it has no repository
  ]) {
    await page.goto(`${api.url}/app/?project=${team}#/board`);
    await bar(page).getByRole('button', { name: 'New work' }).click();
    const sheet = page.getByRole('dialog', { name: 'New work' });
    await expect(sheet.locator('.project'), team).toContainText(says);
    await expect(sheet.getByRole('button', { name: /^Go on with/ }).first()).toHaveText(new RegExp(`Go on with ${first} in ${team}$`));
  }
  await page.goto(`${api.url}/app/?project=drums#/new`); // by its address
  await expect(page.getByRole('dialog', { name: 'New work' }).locator('.project')).toContainText('Project agenity/drums');
});

test('new work lies over the place, and Escape, the way back and its button lead there again', async ({ page }) => {
  await open(page, { to: '#/board' });
  const sheet = page.getByRole('dialog', { name: 'New work' }), button = bar(page).getByRole('button', { name: 'New work' });
  for (const away of [() => page.keyboard.press('Escape'), () => page.goBack(), () => sheet.getByRole('button', { name: 'Close' }).click()]) {
    await button.click();
    await expect(sheet).toBeVisible();
    await expect(sheet.getByRole('textbox', { name: 'What do you want to get done?' }), 'one writes at once').toBeFocused();
    await expect(page).toHaveURL(/#\/new$/);
    await away();
    await expect(sheet).toHaveCount(0);
    await expect(page).toHaveURL(/#\/board$/);
    await expect(page.getByTestId('board')).toBeVisible();
    await expect(button).toBeFocused();
  }
  await page.goto(api.url + '/favicon.svg');
  await page.goto(api.url + '/app/#/new'); // by its address: below it is Home
  await expect(sheet).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(lit(page)).toHaveText('Home');
});

test('at an agent stands what it is for, who asked it for what, and what it has not read yet', async ({ page }) => {
  const at = (min: number) => new Date(Date.now() - min * 60_000).toISOString();
  api.tasks = [
    { id: 't2', from: 'ann', to: 'ben', text: 'Please try the page <b>on a phone</b>.', answered: false, unread: true, createdAt: at(5) },
    { id: 't3', from: 'ann', to: 'ben', text: 'The menu is yours now.', answered: false, createdAt: at(3 * 1440) },
    { id: 't1', from: 'ann', to: 'ben', text: 'Is the price right?', answered: true, createdAt: at(90) },
    { id: 't0', from: 'ben', to: 'ann', text: 'Not for ben', answered: false, createdAt: at(95) },
  ];
  await open(page, { to: '#/agent/ben/about' });
  const asked = page.getByRole('region', { name: 'What other agents wrote to it' });
  await expect(asked.locator('details')).toHaveText([/ann.*Not read yet.*Please try the page <b>on a phone<\/b>\./s, /ann.*The menu is yours now\./s, /ann.*Answered.*Is the price right\?/s]);
  await expect(asked.locator('details').nth(1), 'nobody knows whether that one needs an answer').not.toContainText(/answer|read/i);
  await expect(asked).not.toContainText('Not for ben');
  // What it is for, its ticket, and its repository: with a link only where somebody can open it.
  const about = page.locator('.inspector'), repo = about.locator('.fact').filter({ hasText: 'Repository' });
  api.git = 'http://127.0.0.1:3000';
  for (const [address, name, opens] of [[`${api.git}/agenity/bread.git`, 'agenity/bread', false], ['http://127.0.0.1:7777/old/bread', 'old/bread', false], ['https://github.com/ada/bread', 'github.com/ada/bread', true]] as const) {
    api.sessions = [agent('ann', { team: 'shop' }), agent('ben', { team: 'shop', role: 'qa-engineer', repo_url: address, crew: { roles: ['QA Engineer'], ticket: { number: 7, title: 'The till' } } })];
    await page.reload();
    await expect(about).toContainText('QA Engineer · shop');
    await expect(repo).toHaveText(new RegExp(`^Repository\\s*${name}$`));
    await expect(repo.getByRole('link')).toHaveCount(opens ? 1 : 0);
  }
  await about.getByRole('link', { name: '#7 The till' }).click();
  await expect(page).toHaveURL(/\?project=shop#\/ticket\/7$/);
});

test('the messages that name a ticket are one tap from its sheet, wherever it lies', async ({ page }) => {
  api.board = { server: 'GitHub', cards: [ticket(7, 'The order page', 'work')] };
  await page.route('**/api/v1/teams/shop/ticket-mentions', (r) => r.fulfill({ json: { '#7': 2 } }));
  await open(page, { to: '#/team' });
  await page.evaluate(() => { location.href = '/app/?project=shop#/ticket/7'; });
  await page.getByRole('dialog', { name: 'The order page' }).getByRole('button', { name: '2 messages in the team room name it' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(page).toHaveURL(/#\/room\/7$/);
  await expect(page.getByTestId('transcript-filter-chip')).toContainText('Only what names #7');
  await page.getByRole('button', { name: 'Show all messages' }).click();
  await expect(page).toHaveURL(/#\/room$/);
  await expect(page.getByTestId('transcript-filter-chip')).toHaveCount(0);
});

test('on a phone the settings are a list, and each section has the whole screen', async ({ page }) => {
  await open(page, { theme: 'dark', phone: true });
  await openSettings(page);
  await expect(settings(page).getByRole('link', { name: 'Roles' })).toBeVisible();
  await expect(settings(page).getByRole('heading', { name: 'Appearance' })).toBeHidden();
  await settings(page).getByRole('link', { name: 'Appearance' }).click();
  await expect(settings(page).getByRole('heading', { name: 'Appearance' })).toBeVisible();
  await expect(settings(page).getByRole('link', { name: 'Roles' })).toBeHidden();
  await settings(page).getByRole('link', { name: 'More', exact: true }).click();
  await expect(settings(page).getByRole('link', { name: 'Roles' })).toBeVisible();
  await go(page, 'Home');
  await expect(settings(page)).toHaveCount(0);
});

test('the look and the size of the letters hold everywhere, also after a reload', async ({ page }) => {
  await open(page);
  await openSettings(page);
  await settings(page).getByRole('button', { name: 'Dark theme' }).click();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  const height = () => place(page, 'Board').locator('span').first().evaluate((e) => parseFloat(getComputedStyle(e).fontSize));
  const before = await height();
  await settings(page).getByRole('button', { name: 'Larger text', exact: true }).click();
  await settings(page).getByRole('button', { name: 'Larger text', exact: true }).click();
  await expect.poll(height).toBeCloseTo(before * 1.2, 1);
  await page.reload();
  await expect.poll(height).toBeCloseTo(before * 1.2, 1);
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
});

test('a role takes and gives up a skill, and a refusal is said', async ({ page }) => {
  let refuse = false; const saved: object[] = [];
  const skills = [{ id: 'tests', name: 'Tests first', description: 'x', sort_order: 1 }, { id: 'review', name: 'Review', description: 'y', sort_order: 2 }];
  await page.route('**/api/v1/skills', (r) => r.fulfill({ json: skills }));
  await page.route('**/api/v1/roles', (r) => r.fulfill({ json: [{ id: 'qa', name: 'QA Engineer', category: 'quality', description: 'Finds what is wrong.', default_skills: ['tests'], sort_order: 1 }] }));
  await page.route('**/api/v1/roles/qa', (r) => { if (refuse) return r.fulfill({ status: 409, json: { error: 'The role is in use.' } }); saved.push(r.request().postDataJSON()); return r.fulfill({ json: {} }); });
  await open(page);
  await openSettings(page, 'Roles');
  const role = settings(page).locator('.fold'), head = role.getByRole('heading').getByRole('button');
  await expect(role).toContainText('Tests first');
  await head.click();
  await role.getByLabel('Review').check();
  await expect(head).toContainText('Tests first, Review');
  await role.getByLabel('Tests first').uncheck();
  await expect.poll(() => saved).toEqual([{ default_skills: ['tests', 'review'] }, { default_skills: ['review'] }]);
  refuse = true;
  await role.getByLabel('Tests first').click();
  await expect(settings(page).getByRole('alert')).toContainText('The role is in use.');
  await expect(head).not.toContainText('Tests first');
});

test('the rules of a project are read, changed and saved', async ({ page }) => {
  let rules = 'Write tests first.';
  await page.route('**/api/v1/teams/shop/canon', (r) => { if (r.request().method() === 'PUT') rules = r.request().postDataJSON().body; return r.fulfill({ json: { body: rules } }); });
  api.teams = [{ name: 'shop' }] as any;
  await open(page);
  await openSettings(page, 'Project rules');
  const text = settings(page).getByRole('textbox', { name: 'Rules of shop' });
  await expect(text).toHaveValue('Write tests first.');
  await expect(settings(page).getByRole('button', { name: 'Save' })).toBeDisabled();
  await text.fill('Ask before you change a price.');
  await settings(page).getByRole('button', { name: 'Save' }).click();
  await expect(settings(page).getByRole('status')).toContainText('Saved.');
  expect(rules).toBe('Ask before you change a price.');
});

for (const theme of ['light', 'dark']) test(`every place and every section can be read, ${theme}`, async ({ page }) => {
  test.slow();
  api.itself = { state: 'works' };
  await open(page, { theme });
  const PLACES = ['#/', '#/state', '#/board', '#/team', '#/library', '#/mine', '#/projects', '#/talk', '#/talk/ann', '#/room', '#/agent/ann', '#/agent/ann/files', '#/agent/ann/about', '#/agent/Agenity', '#/agent/nobody', '#/watch/agents', '#/watch/terminal', '#/watch/changes'];
  for (const to of PLACES) {
    await page.evaluate((h) => { location.hash = h; }, to);
    await page.mouse.move(700, 5);
    await page.waitForTimeout(300);
    expect(await paleTexts(page, '.frame'), to).toEqual([]);
  }
  await openSettings(page);
  for (const part of await settings(page).locator('a.nav-item').all()) { await part.click(); await page.waitForTimeout(250); expect(await paleTexts(page, '.settings'), await part.innerText()).toEqual([]); }
});

for (const [theme, phone] of [['light', true], ['dark', true], ['light', false], ['dark', false]] as const) test(`the settings with something in them: read, tapped and nothing beside the page, ${theme}, ${phone ? 'phone' : 'computer'}`, async ({ page }, info) => {
  test.slow();
  const skills = [{ id: 'tests', name: 'Tests first', description: 'x', sort_order: 1 }, { id: 'review', name: 'Review', description: 'y', sort_order: 2 }];
  await page.route('**/api/v1/skills', (r) => r.fulfill({ json: skills }));
  await page.route('**/api/v1/roles', (r) => r.fulfill({ json: [{ id: 'lead', name: 'Tech Lead', category: 'leadership', description: 'Leads the team.', default_skills: [], sort_order: 1 }, { id: 'qa', name: 'QA Engineer', category: 'quality', description: 'Finds what is wrong.', default_skills: ['tests', 'review'], sort_order: 2 }] }));
  api.claude = [{ id: 'a', label: 'Work', email: 'ada@example.org', plan: 'max', agents: ['ann'], five_hours: { used: 93, reset: '2030-01-01T10:00:00Z' }, week: { used: 41, reset: '2030-01-03T10:00:00Z' } }, { id: 'b', label: 'Home', next: true }];
  api.providers = [{ id: 'g', kind: 'github', repo_url: 'https://github.com', login: 'ada', display_name: 'ada at github.com' }];
  api.clusters.clusters = [{ id: 'c-1', name: 'Our building', state: 'here', since: new Date().toISOString() }, { id: 'c-2', name: 'The branch in the north, with a name that is long', state: 'silent', since: '2029-12-01T10:00:00Z' }];
  api.phones = [{ id: 'p1', name: 'A phone with a name that goes on and on, as people like to give them', here: true, seen: new Date().toISOString() }, { id: 'p2', name: 'Old phone', here: false, seen: '2025-12-01T10:00:00Z' }];
  api.economy = { hands_over_by_itself: true, subscriptions: [{ id: 'a', name: 'Work', agents: ['ann'], five_hours: { used_per_cent: 93, fresh_again: '2030-01-01T10:00:00Z', lasts_minutes: 25 }, week: { used_per_cent: 41, fresh_again: '2030-01-03T10:00:00Z' } }, { id: 'b', name: 'Home', takes_over_next: true }], agents: [{ name: 'ann', roles: ['orchestrator'], program: 'Claude Code', model: 'claude-opus-5-6', worth_usd: 12.5 }] };
  api.skillFit = { checks: true, skills: [{ id: 'review', name: 'Review of a change', asks: 'Each finding names the file and the line.', light: 'Run the code in your head.', full: 'Read the ticket first.', everybody: false, measurable: true }, { id: 'thrift', name: 'Token economy', what: 'Reach the goal with little money.', full: 'Look before you spend.', everybody: true }], models: [{ program: 'claude-code', model: 'claude-opus-5-6', fits: { review: { level: 'light', by: 'person', on: '2026-03-09' } } }] };
  const now = new Date().toISOString(), ada = { id: 'p1', name: 'Ada', shown: 'Ada', me: true, first: true, mail: 'ada@example.org', seen: now };
  api.people = { how: 'link', me: ada, address: '', found: false, token: true, links: [{ id: 'l1', until: '2030-01-01T10:00:00Z' }], browsers: [{ id: 'b1', me: true, what: 'Firefox on Linux', since: now, seen: now }, { id: 'b2', what: 'Chrome on Windows', since: now, seen: now, by: 'Ada' }],
    people: [ada, { id: 'p2', name: 'Grace', shown: 'Grace with quite a long name that she wants the others to see', seen: now }, { id: 'p3', name: 'Eve', shown: 'Eve', out: true }] };
  await open(page, { theme, phone, to: '#/more' });
  const parts = settings(page).locator('a.nav-item[href*="settings"]');
  await expect(parts).toHaveCount(13);
  const names = await parts.allInnerTexts();
  for (const name of names) {
    if (phone) await page.evaluate(() => { location.hash = '#/more'; });
    await settings(page).getByRole('link', { name: name.trim(), exact: true }).click();
    await page.mouse.move(1, 1);
    const body = page.locator('.settings-body');
    await expect(body.locator('h2').first()).toBeVisible();
    await page.waitForTimeout(400);
    await body.locator('.fold h4 button, details:not([open]) > summary').evaluateAll((all) => all.forEach((e) => (e as HTMLElement).click()));
    await page.screenshot({ path: info.outputPath(`settings-${name.trim().toLowerCase().replaceAll(' ', '-')}-${phone ? 390 : 1360}-${theme}.png`), fullPage: false });
    expect(await paleTexts(page, '.settings-body'), name).toEqual([]);
    expect(await body.evaluate((e) => e.scrollWidth - e.clientWidth), `${name}: beside the page`).toBeLessThanOrEqual(0);
    if (phone) expect(await body.locator('button:visible, select:visible, summary:visible, label:has(input[type="checkbox"]):visible, label:has(input[type="radio"]):visible').evaluateAll((all) => all.map((e) => [e.textContent!.trim().slice(0, 40), Math.round(e.getBoundingClientRect().height)] as const).filter(([, h]) => h < 44)), `${name}: too small for a finger`).toEqual([]);
  }
});

test('a pane has one menu, and the last one of a view cannot be closed', async ({ page }) => {
  await open(page);
  await show(page, 'Terminal');
  await expect(page.locator('.leaf')).toHaveCount(2);
  await inPane(page.locator('.leaf').first(), 'Close pane');
  await expect(page.locator('.leaf')).toHaveCount(1);
  await page.locator('.leaf').getByRole('button', { name: /^More for the pane/ }).click();
  await expect(page.getByRole('menuitem', { name: 'Close pane' })).toBeDisabled();
});

test('while it is set up for the first time, the bar has no places', async ({ page }) => {
  api.sessions = [];
  api.isNew = true;
  api.providers = [];
  await open(page);
  await expect(page.getByTestId('setup')).toBeVisible();
  for (const name of ['Home', 'State', 'Board', 'Team', 'Library']) await expect(place(page, name)).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'New work' })).toHaveCount(0);
  await expect(page.getByText('nobody to speak with'), 'no empty column beside it').toHaveCount(0);
  await openSettings(page); // these are there from the beginning
  await expect(settings(page)).toBeVisible();
});
for (const phone of [false, true]) {
  test(`Agenity itself is there to speak with, also when the only Git account is gone, ${phone ? 'on a phone' : 'on a wide page'}`, async ({ page }) => {
    api.sessions = [];
    api.isNew = true;
    api.builtin = false;
    api.providers = [];
    api.claude = [{ id: 'c1', label: 'my account' }];
    api.chosen.finished = true;
    api.itself = { state: 'works' };
    await open(page, { phone });
    await expect(page.getByTestId('chat-box')).toBeVisible();
    // The place of the agents, of which there are none, asks for what is missing. The way back stays, also after a reload.
    await go(page, 'Team');
    await expect(page.getByTestId('setup')).toBeVisible();
    await page.reload();
    await expect(page.getByTestId('setup')).toBeVisible();
    if (phone) await go(page, 'Talk'); else await go(page, 'Home');
    await expect(page.getByTestId('chat-box')).toBeVisible();
    await expect(page.getByTestId('setup')).toHaveCount(0);
  });
}
