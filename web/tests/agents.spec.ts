// The page Agents (docs/adr/0078): the conversation in the middle and everybody else at its right, the terminals as tiles, and the Team room. The answers of
// the daemon are made up.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { agentsList, bar, chooses, chosen, field, filter, go, ofProject, place, tab, tooSmall } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { gone } from './stand-in/history';

let api: StandIn, wrong: string[];
const SHOP = { team: 'shop', repo_url: 'https://github.com/example/shop' }, BAND = { team: 'band', repo_url: 'https://github.com/example/band' };
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.itself = { state: 'idle' };
  api.sessions = [agent('lead', { ...SHOP, plan: { goal: 'Sell bread' } }), agent('ann', { ...SHOP, idle_seconds: 1, crew: { ticket: { number: 7, title: 'The order page' } } }), agent('ben', SHOP), agent('kim', { ...BAND, plan: { goal: 'Play' } }), agent('max', BAND)];
  api.messages = ['lead', 'ann', 'kim'].map((author, i) => ({ id: author, author, body: `This is ${author}.`, created_at: new Date(Date.now() - (9 - i) * 60_000).toISOString() }));
  wrong = [];
  page.on('pageerror', (e) => wrong.push(e.message));
});
test.afterEach(async () => { await api.close(); expect(wrong, 'errors on the page').toEqual([]); });

async function open(page: Page, to = '#/agents', { width = 1440, height = 900, theme = 'light' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await bar(page).waitFor();
}
const list = (page: Page) => page.getByTestId('agents-list');
const rows = (page: Page) => list(page).getByTestId('chat-row').evaluateAll((all) => all.map((e) => (e as HTMLElement).dataset.agent));
const tiles = (page: Page) => page.getByTestId('agent-tile').evaluateAll((all) => all.map((e) => (e as HTMLElement).dataset.agent));
const row = (page: Page, name: string) => list(page).locator(`[data-agent="${name}"]`);
const talk = (page: Page) => page.getByTestId('conversation');
const screen = (page: Page, name: string) => page.locator(`.term-pane[data-agent="${name}"]`);

test('a conversation that is left before its messages are there: nobody has read them, and nothing breaks', async ({ page }) => {
  await open(page, '?project=shop#/agents/steps/ann');
  await expect(row(page, 'ann')).toHaveAttribute('aria-current', 'true');
  let lets = () => {}, asked = () => {};
  const held = new Promise<void>((done) => { lets = done; }), asks = new Promise<void>((done) => { asked = done; }), reads: string[] = [];
  page.on('request', (r) => { if (/\/chats\/ann\/read/.test(r.url())) reads.push(r.url()); });
  await page.route(/\/chats\/ann\/messages/, async (way) => { asked(); await held; await way.continue(); });
  await tab(page, 'Chat').click();
  await asks;
  await tab(page, 'Steps').click();
  await expect(talk(page)).toHaveCount(0);
  const comes = page.waitForResponse(/\/chats\/ann\/messages/);
  lets();
  await (await comes).finished();
  await page.evaluate(() => new Promise((done) => setTimeout(done, 50))); // the page has worked on the answer
  expect(reads, 'the person has not seen them').toEqual([]);
});

test('the conversation is in the middle and the agents at its right, and nothing stands between it and the menu', async ({ page }) => {
  await open(page, '?project=shop#/agents/chat/lead');
  await expect(talk(page)).toContainText('This is lead.');
  await expect(list(page)).toBeVisible();
  const [menu, middle, right, writesAt] = await Promise.all([bar(page), talk(page), list(page), page.getByTestId('chat-box')].map(async (one) => (await one.boundingBox())!));
  expect(middle.x - (menu.x + menu.width), 'it begins where the menu ends').toBeLessThan(2);
  expect(right.x, 'the agents are at its right').toBeGreaterThanOrEqual(middle.x + middle.width - 2);
  expect(right.x + right.width, 'and reach the edge').toBeGreaterThan(1438);
  expect(middle.width, 'it has most of the room').toBeGreaterThan(right.width * 2);
  expect(writesAt.y, 'one writes at the bottom').toBeGreaterThan(700);
  await expect(page.getByRole('complementary', { name: 'Conversation' }), 'not a second time beside it').toHaveCount(0);
  await expect(page.getByTestId('chat-box')).toHaveCount(1);
  // Another one takes its place, and what one saw of the first is there again.
  await row(page, 'ann').click();
  await expect(page).toHaveURL(/#\/agents\/chat\/ann$/);
  await expect(talk(page)).toContainText('This is ann.');
  await expect(row(page, 'ann')).toHaveAttribute('aria-current', 'true');
  await page.goBack();
  await expect(talk(page)).toContainText('This is lead.');
});

test('on a phone the conversation is alone, and the list opens from the name in the head', async ({ page }) => {
  await open(page, '?project=shop#/agents/chat/lead', { width: 390, height: 844 });
  await expect(talk(page)).toContainText('This is lead.');
  await expect(list(page)).toHaveCount(0);
  const middle = (await talk(page).boundingBox())!;
  expect([Math.round(middle.x), Math.round(middle.width)], 'from one edge to the other').toEqual([0, 390]);
  const head = page.getByRole('button', { name: /Choose somebody else$/ });
  await head.click();
  await expect(page.getByRole('dialog').getByTestId('agents-list')).toBeVisible();
  expect(await rows(page)).toEqual(['Agenity', 'lead', 'ann', 'ben']);
  expect(await tooSmall(page.getByRole('dialog')), 'a finger hits each of them').toEqual([]);
  await row(page, 'ann').click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(head).toContainText('ann');
  const [whom, makes] = await Promise.all([head, page.locator('#content header').getByRole('button', { name: 'New agent' })].map(async (one) => (await one.boundingBox())!));
  expect(Math.abs(whom.y + whom.height / 2 - makes.y - makes.height / 2), 'the main button stands in the row of the name').toBeLessThan(4);
  await expect(talk(page)).toContainText('This is ann.');
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
});

test('a project that is chosen holds for the list and for the tiles', async ({ page }) => {
  await open(page);
  await expect.poll(() => rows(page)).toHaveLength(6);
  await expect(list(page).getByRole('heading')).toHaveText(['band', 'shop'], { ignoreCase: true });
  await ofProject(page, 'band');
  await expect.poll(() => rows(page)).toEqual(['Agenity', 'kim', 'max']);
  await tab(page, 'Terminal').click();
  await expect.poll(() => tiles(page)).toEqual(['kim', 'max']);
  await ofProject(page, 'shop');
  await expect.poll(async () => (await tiles(page)).sort()).toEqual(['ann', 'ben', 'lead']);
  await expect(chosen(page)).toHaveText('shop');
  await ofProject(page);
  await expect.poll(() => tiles(page)).toHaveLength(6);
});

test('the list folds to its signs, says who each of them is, and stays as one left it', async ({ page }) => {
  await open(page, '?project=shop#/agents/chat/lead');
  const wide = (await list(page).boundingBox())!.width;
  await page.getByRole('button', { name: 'Fold the list' }).click();
  await expect.poll(async () => (await list(page).boundingBox())!.width).toBeLessThan(80);
  await page.reload();
  await expect.poll(async () => (await list(page).boundingBox())!.width, 'also after a reload').toBeLessThan(80);
  await expect(list(page).getByRole('link', { name: /^ann/ })).toHaveAttribute('title', /^ann: /);
  await list(page).getByRole('link', { name: /^ann/ }).click();
  await expect(talk(page)).toContainText('This is ann.');
  await page.getByRole('button', { name: 'Open the list' }).click();
  await expect.poll(async () => (await list(page).boundingBox())!.width).toBe(wide);
});

for (const width of [1440, 390]) test(`the terminals are tiles first, a tap makes one large, and one tap leads back, ${width} wide`, async ({ page }) => {
  await open(page, '?project=shop#/agents', { width, height: width > 400 ? 900 : 844 });
  await tab(page, 'Terminal').click();
  await expect(page).toHaveURL(/#\/agents\/terminal$/);
  await expect(page.getByTestId('agent-tile')).toHaveCount(3);
  await expect(list(page), 'the tiles are the list').toHaveCount(0);
  await expect(page.locator('[data-testid="agent-tile"][data-agent="ann"]')).toContainText('#7 The order page');
  const under = (await page.locator('header.top').boundingBox())!;
  expect((await page.getByTestId('agent-tile').first().boundingBox())!.y - under.y - under.height, 'the first one begins near the top').toBeLessThan(140);
  await page.locator('[data-testid="agent-tile"][data-agent="ann"]').getByRole('link').click();
  await expect(page).toHaveURL(/#\/agents\/terminal\/ann$/);
  await expect(screen(page, 'ann')).toBeVisible();
  const ben = (await agentsList(page)).locator('[data-agent="ben"]');
  await ben.click();
  await expect(screen(page, 'ben'), 'another one is one tap away').toBeVisible();
  await expect(screen(page, 'ann')).toHaveCount(0);
  await page.locator('#content').getByRole('link', { name: 'All as tiles' }).first().click();
  await expect(page.getByTestId('agent-tile')).toHaveCount(3);
});

test('what one says under a large terminal goes to the one who is there', async ({ page }) => {
  await open(page, '?project=shop#/agents/terminal/ben');
  await expect(screen(page, 'ben')).toBeVisible();
  await expect(field(page).getByTestId('field-whom')).toContainText('ben');
});

test('who is stopped, has finished or comes by itself is a value of the filter', async ({ page }) => {
  api.sessions = api.sessions.map((s: any) => (s.name === 'ben' ? { ...s, live: false, exited: true, coming_back: { state: 'stopped' } } : s));
  api.of.history.comes();
  api.of.history.past = [gone('dev-4')];
  await open(page, '?project=shop#/agents/terminal');
  await expect.poll(async () => (await tiles(page)).includes('ben')).toBe(false);
  await chooses(page, 'State', 'Stopped');
  await expect.poll(() => tiles(page)).toEqual(['ben']);
  await chooses(page, 'State', 'On a schedule');
  await expect(page).toHaveURL(/state=scheduled.*#\/agents\/list$/);
  await expect(page.getByTestId('automations')).toBeVisible();
  await chooses(page, 'State', 'Finished');
  await expect(page.getByTestId('finished')).toBeVisible();
  // Taken out of the filter, all of them stand there again.
  await filter(page).getByRole('button', { name: 'Take Finished out of the filter' }).click();
  await expect(page.getByTestId('agent')).toHaveCount(3);
  await expect(page.locator('#content').getByRole('navigation').getByRole('link'), 'they are no tabs').toHaveText(['Chat', 'Terminal']);
});

const OLD: [string, RegExp, (page: Page) => Promise<unknown>][] = [
  ['#/chat', /#\/agents$/, (page) => expect(talk(page)).toBeVisible()],
  ['#/chat/ann', /#\/agents\/chat\/ann$/, (page) => expect(talk(page)).toContainText('This is ann.')],
  ['#/talk/ann', /#\/agents\/chat\/ann$/, (page) => expect(talk(page)).toContainText('This is ann.')],
  ['#/team', /#\/agents\/terminal$/, (page) => expect(page.getByTestId('agent-tile').first()).toBeVisible()],
  ['#/team/now/ann-1', /#\/agents\/steps\/ann-1$/, (page) => expect(page.getByTestId('one-agent')).toHaveAttribute('data-agent', 'ann-1')],
  ['#/team/agents', /#\/agents\/list$/, (page) => expect(page.getByTestId('agent')).toHaveCount(5)],
  ['#/room', /#\/agents\/room$/, (page) => expect(page.getByTestId('team-transcript')).toBeVisible()],
  ['#/room/7', /#\/agents\/room\/7$/, (page) => expect(page.getByTestId('transcript-filter-chip')).toContainText('#7')],
  ['#/watch', /#\/agents\/terminal$/, (page) => expect(page.getByTestId('agent-tile').first()).toBeVisible()],
  ['#/agent/ann', /#\/agents\/terminal\/ann$/, (page) => expect(screen(page, 'ann')).toBeVisible()],
  ['#/agent/ann/files', /#\/agents\/results\/ann$/, (page) => expect(tab(page, 'Results')).toHaveAttribute('aria-current', 'page')],
  ['#/agent/ann/about', /#\/agents\/record\/ann$/, (page) => expect(tab(page, 'Record')).toHaveAttribute('aria-current', 'page')],
  ['#/team/scheduled', /state=scheduled#\/agents\/list$/, (page) => expect(page.getByTestId('automations')).toBeVisible()], // the state stays in the filter from here on
  ['#/team/finished', /state=finished#\/agents\/list$/, (page) => expect(page.getByTestId('finished')).toBeVisible()],
];
test('every address of the two pages before arrives at the same thing, as a saved one and inside the page', async ({ page }) => {
  api.of.history.comes();
  api.of.history.past = [gone('dev-4')];
  await open(page, '#/home');
  for (const [old, now, shows] of OLD) {
    await page.evaluate((to) => { location.hash = to; }, old);
    await expect(page, old).toHaveURL(now);
    await shows(page);
    await expect(place(page, 'Agents'), old).toHaveAttribute('aria-current', 'page');
  }
  for (const [old, now, shows] of OLD.filter(([old]) => ['#/chat/ann', '#/team', '#/agent/ann'].includes(old))) {
    await page.goto(`${api.url}/favicon.svg`);
    await page.goto(`${api.url}/app/${old}`);
    await expect(page, old).toHaveURL(now);
    await shows(page);
  }
});

test('the Team room says who waits for whom and since when, and the filter chooses one of them', async ({ page }) => {
  const at = new Date(Date.now() - 42 * 60_000).toISOString();
  api.asksOf.shop = { ...api.asks, open: [{ id: 'w1', from: 'shop', to: 'band', what: 'The times at which the band plays', at }] };
  api.messages = [
    { id: 'm1', team: 'shop', author: 'lead', body: 'Ann takes the order page.', created_at: at, delivered: ['ann'] }, { id: 'm2', team: 'shop', author: 'ann', body: 'The order page is ready.', created_at: new Date().toISOString(), delivered: ['lead'] },
    { id: 'm3', team: 'shop', author: 'ben', body: 'The door is painted.', created_at: new Date().toISOString(), delivered: ['lead'] },
  ];
  await open(page, '?project=shop#/agents');
  await list(page).getByTestId('room-row').click();
  await expect(page).toHaveURL(/#\/agents\/room$/);
  await expect(page.getByTestId('room-waits')).toContainText('shop waits for band');
  await expect(page.getByTestId('room-waits')).toContainText('42 minutes');
  await expect(tab(page, 'Chat'), 'it is a conversation too').toHaveAttribute('aria-current', 'page');
  const room = page.getByTestId('team-transcript');
  await expect(room).toContainText('The door is painted.');
  await chooses(page, 'Agent', 'ben');
  await expect(room).toContainText('The door is painted.');
  await expect(room).not.toContainText('The order page is ready.');
  await expect(chosen(page, 'from')).toContainText('ben');
});

for (const [width, height] of [[1440, 900], [390, 844]]) test(`the last message of the Team room stays in sight when something comes above it, ${width} wide`, async ({ page }) => {
  const at = new Date(Date.now() - 42 * 60_000).toISOString();
  api.messages = Array.from({ length: 40 }, (_, i) => ({ id: `m${i}`, team: 'shop', author: 'ann', body: `Cake number ${i} is baked.`, created_at: new Date(Date.now() - (41 - i) * 60_000).toISOString(), delivered: ['lead'] }));
  api.asksOf.shop = { ...api.asks, open: ['The times', 'The songs', 'The poster'].map((what, i) => ({ id: `w${i}`, from: 'shop', to: 'band', what, at })) };
  let lets = () => {};
  const held = new Promise<void>((done) => { lets = done; });
  await page.route(/\/api\/v1\/asks/, async (way) => { await held; await way.continue(); });
  await open(page, '?project=shop#/agents/room', { width, height });
  const room = page.getByTestId('team-transcript'), last = room.getByText('Cake number 39 is baked.'), box = room.locator('.messages');
  await expect(last).toBeInViewport({ ratio: 1 });
  await page.waitForTimeout(200); // the room has gone to its end by now
  const high = (await box.boundingBox())!.height;
  lets();
  await expect(page.getByTestId('room-waits')).toContainText('The poster');
  expect((await box.boundingBox())!.height, 'there is less room for the messages').toBeLessThan(high - 60);
  await expect(last).toBeInViewport({ ratio: 1 });
  await page.setViewportSize({ width, height: height - 200 });
  await expect(last, 'also with less height').toBeInViewport({ ratio: 1 });
  // Who reads further up stays there.
  await box.evaluate((e) => { e.scrollTop = 0; });
  await expect(last).not.toBeInViewport();
  await page.setViewportSize({ width, height });
  await page.waitForTimeout(300);
  expect(await box.evaluate((e) => e.scrollTop)).toBe(0);
});

test('Record says nothing twice: what stands above the list is not in it', async ({ page }) => {
  const ticket = { number: 7, title: 'The order page' };
  api.sessions[1] = agent('ann', { ...SHOP, model: 'claude-opus-5-6', idle_seconds: 1, bytes_5m: 9, branch: 'ticket-7', crew: { roles: ['Frontend Developer'], ticket } });
  await open(page, '#/agents/record/ann');
  const one = page.getByTestId('one-agent'), facts = one.locator('dt');
  await expect(facts.filter({ hasText: 'Branch' })).toBeVisible();
  for (const says of ['The order page', 'Works now', 'Frontend Developer', 'Claude Code', 'ticket-7']) await expect(one.getByText(says), says).toHaveCount(1);
  await expect(one.getByText('live', { exact: true })).toHaveCount(0);
  const names = await facts.allTextContents();
  expect(new Set(names).size, names.join(', ')).toBe(names.length);
  expect(names).toEqual(expect.arrayContaining(['Ordered by', 'Program', 'Works as', 'Runs on', 'Branch', 'Repository']));
  await expect(one.getByRole('button', { name: 'Hand over' })).toBeVisible();
  await expect(one.getByRole('button', { name: /^(Continue with|Change)/ }), 'one button for another program or model').toHaveCount(1);
  // At rest it says since when, once.
  api.sessions[1] = agent('ann', { ...SHOP, idle_seconds: 600, live: false, coming_back: { state: 'stopped' } });
  await expect(one.getByText('Stopped', { exact: true })).toBeVisible();
  await expect(facts.filter({ hasText: 'Last active' })).toHaveCount(1);
  await expect(one).toContainText('10m ago');
});

for (const [width, height, theme] of [[1440, 900, 'light'], [1440, 900, 'dark'], [390, 844, 'light'], [390, 844, 'dark']] as const) test(`the files under Results are rows of the page, which alone scrolls, ${width} wide, ${theme}, with the keyboard alone`, async ({ page }) => {
  const lying = Array.from({ length: 45 }, (_, i) => ({ id: `f${i}`, path: `notes/${i}.txt` }));
  api.changes.ann = {
    list: { repository: true, branch: 'main', files: [], remote: true, unsent: 0, commits: [], agents: ['ann'], lying },
    whole: { f30: { parts: [{ from: 1, lines: Array.from({ length: 200 }, (_, i) => `+This is line ${i}`) }] } },
  };
  await open(page, '#/agents/results/ann', { width, height, theme });
  const files = page.locator('.changes'), all = files.locator('button.file'), at30 = files.getByRole('button', { name: 'notes/30.txt' });
  const scrolls = () => files.evaluate((top) => [top, ...top.querySelectorAll('*')].filter((e) => /auto|scroll/.test(getComputedStyle(e).overflowY) && e.scrollHeight > e.clientHeight + 1).map((e) => e.className));
  const reads = async (what: string) => {
    expect(await scrolls(), what).toEqual([]);
    expect(await paleTexts(page, '.changes'), what).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), what).toBeLessThanOrEqual(0);
    if (width < 720) expect(await tooSmall(files), what).toEqual([]);
  };
  await expect(all, 'a long list begins with its first rows').toHaveCount(20);
  await expect(page.getByRole('heading', { name: 'What it used' })).toHaveCount(1);
  await reads('the list');
  await files.getByRole('button', { name: 'Show all 45 files' }).focus();
  await page.keyboard.press('Enter');
  await expect(all).toHaveCount(45);
  await expect(files.getByRole('button', { name: 'notes/20.txt' }), 'on with the next row').toBeFocused();
  for (let i = 0; i < 10; i++) await page.keyboard.press('Tab');
  await expect(at30).toBeFocused();
  await page.keyboard.press('Enter');
  const back = files.getByRole('button', { name: 'All files' });
  await expect(back, 'the file stands in the place of the list').toBeFocused();
  await expect(all.first()).toBeHidden();
  await expect(files.getByText('This is line 199')).toBeAttached();
  await expect(files.getByRole('heading', { name: 'notes/30.txt' })).toBeInViewport();
  await reads('a file');
  await page.keyboard.press('Enter');
  await expect(at30, 'back to the row it came from').toBeFocused();
  await expect(at30).toBeInViewport();
});

test('a file that somebody reads under Results stays open while the list of the agents comes anew', async ({ page }) => {
  const lying = Array.from({ length: 45 }, (_, i) => ({ id: `f${i}`, path: `notes/${i}.txt` }));
  api.changes.ann = {
    list: { repository: true, branch: 'main', files: [], remote: true, unsent: 0, commits: [], agents: ['ann'], lying },
    whole: { f30: { parts: [{ from: 1, lines: ['+This is the line'] }] } },
  };
  await open(page, '#/agents/results/ann');
  const files = page.locator('.changes'), all = files.locator('button.file');
  const comesAnew = async () => { for (let i = 0; i < 2; i++) await page.waitForResponse((r) => new URL(r.url()).pathname === '/api/v1/sessions'); await page.waitForTimeout(300); };
  await files.getByRole('button', { name: 'Show all 45 files' }).click();
  await comesAnew();
  await expect(all, 'all of them stay').toHaveCount(45);
  await files.getByRole('button', { name: 'notes/30.txt' }).click();
  await expect(files.getByText('This is the line')).toBeVisible();
  await comesAnew();
  await expect(files.getByText('This is the line'), 'the file stays').toBeVisible();
  // What did change is asked anew: the agent stops.
  const asked = page.waitForRequest((r) => r.url().endsWith('/sessions/ann/changes'));
  api.sessions[1] = agent('ann', { ...SHOP, idle_seconds: 600, live: false, coming_back: { state: 'stopped' } });
  await asked;
});

for (const theme of ['light', 'dark']) test(`what is read and hit on the page, at every width, ${theme}`, async ({ page }) => {
  test.slow();
  for (const [width, height] of [[1440, 900], [1000, 760], [390, 844], [320, 640]]) for (const to of ['#/agents/chat/ann', '#/agents/terminal', '#/agents/terminal/ann', '#/agents/steps/ann', '#/agents/record/ann', '#/agents/room', '#/agents/list']) {
    await open(page, to, { width, height, theme });
    await expect(page.getByTestId('agents')).toBeVisible();
    await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => 0))));
    expect(await paleTexts(page, '#content'), `${to} ${width} wide`).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), `${to} ${width} wide`).toBeLessThanOrEqual(0);
    if (width < 720) expect(await tooSmall(page.locator('#content'), 'header button, header a, .list a, .list button, .strip a, .strip button, .tile a'), `${to} ${width} wide`).toEqual([]);
  }
});

test('with the keyboard alone: to somebody in the list, to their terminal and back to all of them', async ({ page }) => {
  await open(page, '?project=shop#/agents/chat/lead');
  await row(page, 'ann').focus();
  await page.keyboard.press('Enter');
  await expect(talk(page)).toContainText('This is ann.');
  await tab(page, 'Terminal').focus();
  await page.keyboard.press('Enter');
  const tile = page.locator('[data-testid="agent-tile"][data-agent="ann"]').getByRole('link');
  await tile.focus();
  await page.keyboard.press('Enter');
  await expect(screen(page, 'ann')).toBeVisible();
  await go(page, 'Agents');
  await expect(talk(page), 'it begins with the chat again').toBeVisible();
});
