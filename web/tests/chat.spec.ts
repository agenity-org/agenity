// The Chat: one conversation with one agent at a time, the first thing a person sees
// (docs/adr/0018). In a real browser with a stand-in for the daemon.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { arrangements, place, show } from './page';

let api: StandIn;
let pageErrors: string[];
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
let n = 0;
const from = (author: string, body: string, minutes = 0, more: object = {}) => ({ id: `t${++n}`, author, body, created_at: ago(minutes), ...more });

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [
    agent('shop-lead', { team: 'shop', plan: { goal: 'x' }, model: 'Opus 5.6' }), agent('tester', { team: 'shop' }), agent('writer', { team: 'shop' }),
    agent('blog-lead', { team: 'blog', plan: { goal: 'y' }, idle_seconds: 1, bytes_5m: 400 }),
  ];
  api.messages = [
    from('operator', 'Please make a page for the shop, with a list of all products.', 60 * 26, { delivered: ['shop-lead'] }),
    from('shop-lead', 'I begin with the list. Do you want prices in it?', 60 * 26 - 1),
    from('operator', 'Yes, in rial.', 50, { delivered: ['shop-lead'] }),
    from('shop-lead', 'tester, please try the page', 49, { delivered: ['tester'] }),
    from('tester', 'it works on a phone too', 45, { delivered: ['shop-lead'] }),
    from('shop-lead', 'The page is ready:\n\n| Part | State |\n|---|---|\n| List of products | done |\n| Prices in rial | done, see #12 |\n\n1. Open `shop.html`\n2. Tell me what you think\n\n```\nnpm start\n```\nMore is in **[the guide](https://example.org/guide)**.', 40, { team_github_url: 'https://git.example.org/ada/shop' }),
    from('shop-lead', 'Shall I put it online?', 39, { kind: 'alert:question' }),
    from('blog-lead', 'The first three posts are written.', 5),
    from('tester', 'Two tests are red, I tell the lead.', 30),
  ];
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const open = (page: Page, path = '/app/#/talk') => page.goto(api.url + path);
const row = (page: Page, text: string) => page.getByTestId('chat-row').filter({ hasText: text });
const messages = (page: Page) => page.getByTestId('message');
const box = (page: Page) => page.getByTestId('chat-box');

for (const theme of ['light', 'dark']) {
  test(`Talk shows with whom one speaks, and one look tells who said what, ${theme}`, async ({ page }, info) => {
    await page.addInitScript((t) => { if (!localStorage.getItem('ws-chat')) localStorage.setItem('ws-chat', 'shop-lead'); localStorage.setItem('chepherd-theme', t); localStorage.setItem('ws-theme', t); }, theme);
    await open(page);
    await expect(place(page, 'Agents')).toHaveAttribute('aria-current', 'page');
    await expect(place(page, 'Agents')).toHaveAccessibleName('Agents Something new'); // from two others, and the open one is read. The number is that of the Inbox
    await expect(page.getByRole('heading', { name: 'Tech Lead' })).toBeVisible();
    // Only what the person and this agent wrote each other.
    await expect(messages(page)).toHaveCount(5);
    await expect(page.getByTestId('conversation')).not.toContainText('please try the page');
    await expect(page.getByTestId('conversation')).not.toContainText('it works on a phone too');
    const mine = messages(page).filter({ hasText: 'Yes, in rial.' }).locator('.bubble'), theirs = messages(page).filter({ hasText: 'The page is ready' });
    const [m, t] = [await mine.boundingBox(), await theirs.boundingBox()];
    expect(m!.x + m!.width, 'the person stands on the right').toBeGreaterThan(t!.x + t!.width - 8);
    expect(m!.x, 'and the agent on the left').toBeGreaterThan(t!.x + 200);
    await expect(messages(page).last()).toContainText('A question for you');
    await expect(theirs.getByRole('table')).toContainText('Prices in rial');
    await expect(theirs.getByRole('link', { name: '#12' })).toHaveAttribute('href', 'https://git.example.org/ada/shop/issues/12');
    await expect(theirs.getByRole('link', { name: 'the guide' })).toHaveAttribute('href', 'https://example.org/guide');
    await expect(theirs.locator('pre')).toHaveText('npm start');
    await expect(theirs).not.toContainText('**');
    expect(await paleTexts(page, '[data-testid="chat"]'), 'texts that are hard to read').toEqual([]);
    await page.screenshot({ path: info.outputPath(`chat-${theme}.png`) });
  });
}

test('the list has every agent by project, the lead first, and says what is new', async ({ page }) => {
  await page.addInitScript(() => { if (!localStorage.getItem('ws-chat')) localStorage.setItem('ws-chat', 'shop-lead'); });
  await open(page);
  const list = page.getByRole('navigation', { name: 'Your conversations' });
  await expect(list.getByRole('heading', { level: 2 })).toHaveText(['blog', 'shop']); // the newest message first
  await expect(list.getByRole('list', { name: 'shop', exact: true }).getByTestId('chat-row'), 'whoever hears the page knows which Tech Lead it is').toHaveText([/Tech Lead/, /tester/, /writer/]);
  await expect(list.getByRole('list', { name: 'blog', exact: true }).getByTestId('chat-row')).toHaveText([/Tech Lead/]);
  await expect(page.getByTestId('chat-row')).toHaveText([/Tech Lead.*working on it/s, /Tech Lead/, /tester.*Two tests are red/s, /writer.*No messages yet/s]);
  await expect(row(page, 'tester').getByLabel('1 new')).toBeVisible();
  await expect(row(page, 'blog').getByLabel('1 new').or(page.getByTestId('chat-row').first().getByLabel('1 new'))).toBeVisible();
  await row(page, 'tester').click();
  await expect(page.getByRole('heading', { name: 'tester' })).toBeVisible();
  await expect(messages(page)).toHaveCount(1);
  await expect.poll(() => api.seen.tester, 'it is read on every device').toBeTruthy();
  await expect(row(page, 'tester').getByLabel('1 new')).toHaveCount(0);
  await page.reload();
  await expect(page.getByRole('heading', { name: 'tester' })).toBeVisible(); // it stays where the person was
  // Something new in another conversation shows at once, at the tab too.
  api.messages.push(from('writer', '**The text** for #4 is ready, in order_form.'));
  api.news();
  await expect(row(page, 'writer').getByLabel('1 new')).toBeVisible();
  await expect(row(page, 'writer')).toContainText('The text for #4 is ready, in order_form.');
});

test('a message goes to this one agent, and what was begun is not lost', async ({ page }) => {
  await page.addInitScript(() => { if (!localStorage.getItem('ws-chat')) localStorage.setItem('ws-chat', 'shop-lead'); });
  await open(page);
  await expect(box(page)).toBeFocused();
  await box(page).fill('Tell @tester to look again');
  await box(page).press('Shift+Enter');
  await box(page).pressSequentially('today');
  await box(page).press('Enter');
  await expect(messages(page).last()).toContainText('Tell @tester to look again\ntoday');
  await expect(box(page)).toHaveValue('');
  expect(api.messages.at(-1)).toMatchObject({ body: 'Tell @tester to look again\ntoday', delivered: ['shop-lead'] });
  api.messages.push(from('shop-lead', 'I do.'));
  api.news();
  await expect(messages(page).last()).toContainText('I do.');
  await expect(row(page, 'I do.')).toBeVisible(); // until then the row of the lead names the tester too

  await box(page).fill('half a thought');
  await row(page, 'tester').click();
  await expect(box(page)).toHaveValue('');
  await page.getByTestId('chat-row').filter({ hasText: 'I do.' }).click();
  await expect(box(page)).toHaveValue('half a thought');
});

for (const [width, height] of [[390, 844], [1360, 860]]) test(`what one would say often is one tap away, ${width} wide`, async ({ page }) => {
  await page.setViewportSize({ width, height });
  await page.addInitScript(() => localStorage.setItem('ws-chat', 'shop-lead'));
  api.messages = [from('shop-lead', 'The page is ready.')];
  await page.goto(`${api.url}/app/#/talk/shop-lead`);
  const offers = page.getByRole('group', { name: 'What you could say' }), all = () => offers.getByRole('button').allTextContents();
  await expect(offers).toBeVisible();
  expect(await all()).toEqual(['How is it going?', 'What comes next?', 'What is new since yesterday?']);
  for (const b of await offers.getByRole('button').all()) expect((await b.boundingBox())!.height).toBeGreaterThanOrEqual(43.5);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'they move by themselves, and the page does not').toBe(true);
  await box(page).fill('half a thought');
  await offers.getByRole('button', { name: 'What comes next?' }).click();
  await expect.poll(() => api.messages.at(-1)).toMatchObject({ body: 'What comes next?', delivered: ['shop-lead'] });
  await expect(box(page), 'what stands in the box stays').toHaveValue('half a thought');
  await expect(messages(page).last(), 'the row does not lie over it').toBeInViewport({ ratio: 1 });
  expect(await all(), 'what was said is not offered again').toEqual(['How is it going?', 'What is new since yesterday?']);
  await box(page).fill('Can we print receipts?');
  await box(page).press('Enter');
  await expect.poll(() => api.messages.at(-1)!.body).toBe('Can we print receipts?');
  api.messages.push(from('shop-lead', 'Not yet. It would be a day of work.'));
  api.news();
  await expect(offers.getByRole('button').first(), 'an answer to a question of theirs can go on the board').toHaveText('Make it a ticket');
  expect(await paleTexts(page, '[data-testid="conversation"]')).toEqual([]);
  // Where a question waits, its answers are what one could say.
  api.tells('shop-lead', 'question', 'Which bank account gets the payments?', { choices: ['The one of the shop', 'A new one'] });
  api.news();
  await expect(page.getByTestId('conversation')).toContainText('Which bank account gets the payments?');
  await expect.poll(all).toEqual(['The one of the shop', 'A new one']);
});

test('a message that the news brings before its own answer is there once', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('ws-chat', 'tester'));
  await open(page);
  await expect(messages(page)).toHaveCount(1);
  await page.route('**/api/v1/chats/tester/messages', async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const answer = await route.fetch();
    const read = page.waitForResponse((r) => r.url().endsWith('/chats/tester/messages') && r.request().method() === 'GET');
    api.news();
    await read;
    await page.waitForTimeout(300); // it is on the page, and the answer to the sending is not
    await expect(messages(page)).toHaveCount(2);
    await route.fulfill({ response: answer });
  });
  await box(page).fill('Which ones?');
  await box(page).press('Enter');
  await expect(messages(page).last()).toContainText('Which ones?');
  await page.waitForTimeout(1000);
  await expect(messages(page)).toHaveCount(2);
  api.messages.push(from('tester', 'The two of the basket.'));
  api.news();
  await expect(messages(page).last()).toContainText('The two of the basket.'); // the page goes on
});

test('a message that did not go out stays, and goes by itself', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('ws-chat', 'tester'));
  await open(page);
  await expect(messages(page)).toHaveCount(1);
  let down = true;
  await page.route('**/api/v1/chats/tester/messages', (route) => (down && route.request().method() === 'POST' ? route.abort() : route.fallback()));
  await box(page).fill('Which ones?');
  await box(page).press('Enter');
  await expect(messages(page).last()).toContainText('Which ones?');
  await expect(messages(page).last()).toContainText('It waits for the line');
  down = false;
  await expect(messages(page).last()).not.toContainText('It waits for the line', { timeout: 20_000 });
  await expect(messages(page)).toHaveCount(2);
  api.messages.push(from('operator', 'Are you there?', 0, { undelivered: ['tester'] }));
  api.news();
  await expect(messages(page).last()).toContainText('It did not get this message.');
});

test('nothing that an agent writes runs in the page', async ({ page }) => {
  api.messages = [from('writer', '<img src=x onerror="window.bad=1"> <script>window.bad=2</script> [press](javascript:window.bad=3) ![p](https://example.org/p.png) <b>not bold</b> &lt;')];
  await page.addInitScript(() => localStorage.setItem('ws-chat', 'writer'));
  await open(page);
  await expect(messages(page)).toContainText('<b>not bold</b>');
  await expect(messages(page).locator('img, script, b')).toHaveCount(0);
  await expect(messages(page).getByRole('link', { name: 'press' })).toHaveCount(0);
  expect(await page.evaluate(() => (window as any).bad)).toBeUndefined();
});

test('the quiet line leads to the terminal of the agent, and a stopped one can be started', async ({ page }) => {
  api.sessions[2] = agent('writer', { team: 'shop', live: false, coming_back: { state: 'stopped' } });
  await page.addInitScript(() => localStorage.setItem('ws-chat', 'blog-lead'));
  await open(page);
  await expect(page.getByTestId('at-work')).toContainText('Working on it');
  await page.getByTestId('at-work').click();
  await expect(page).toHaveURL(/#\/agent\/blog-lead$/);
  await expect(page.locator('.term-pane[data-agent="blog-lead"]')).toBeVisible();
  await page.goBack();
  await row(page, 'writer').click();
  await expect(page.getByTestId('conversation')).toContainText('writer is stopped and gets no messages.');
  await page.getByRole('button', { name: 'Start it' }).click();
  await expect.poll(() => api.calls).toContain('POST /api/v1/sessions/writer/start');
});

test('whoever had the older page finds the Team room where it is now, and what they arranged', async ({ page }) => {
  const pane = (id: string, widget: string) => ({ kind: 'leaf', id, widget, config: {} });
  const old = [{ id: 'w1', name: 'Work', layout: pane('l1', 'terminal') }, { id: 'w2', name: 'Talk', layout: pane('l2', 'transcript') }];
  await page.addInitScript((w) => { if (localStorage.getItem('ws-workspaces-v6')) return; localStorage.setItem('ws-workspaces-v6', w); localStorage.setItem('ws-active-v6', 'w2'); localStorage.setItem('ws-changes-tab', 'added'); localStorage.setItem('ws-project-tab', 'added'); }, JSON.stringify(old));
  await open(page);
  await show(page, 'Team room');
  await expect(page.getByTestId('team-transcript')).toBeVisible();
  await page.reload();
  await expect(page.getByTestId('team-transcript')).toBeVisible();
  await show(page, 'Work'); // what they arranged themselves is still there, and alone: Talk was the Team room
  expect(await arrangements(page)).toEqual(['Work']);
  await page.goto(api.url + '/app/#talk'); // the address that it had
  await page.reload();
  await expect(page.getByTestId('team-transcript')).toBeVisible();
});

test('the chat with a lead whose program ended says why, and starts it again', async ({ page }, info) => {
  const why = 'Its program ended soon after it was started. It said: “No room is left on this disk”', talk = page.getByTestId('conversation');
  api.sessions = [agent('shop-lead', { team: 'shop', plan: { goal: 'x' }, exited: true, chat: { state: 'ended', why } })];
  api.messages = [from('operator', 'Make a page that says good morning.', 1, { undelivered: ['shop-lead'], later: true })];
  // Agenity gives it what it has missed before it answers.
  await page.route('**/api/v1/sessions/shop-lead/start', (r) => { api.messages = [{ ...api.messages[0], undelivered: undefined, later: undefined, delivered: ['shop-lead'] }]; return r.continue(); });
  await open(page);
  await expect(row(page, 'Tech Lead')).toContainText('cannot answer now');
  await expect(talk.getByRole('status')).toContainText(why);
  await expect(messages(page)).toContainText('It gets this message as soon as it runs again.');
  await page.screenshot({ path: info.outputPath('lead-ended.png') });
  await page.setViewportSize({ width: 390, height: 780 });
  await expect(talk.getByRole('button', { name: 'Start it again' })).toBeInViewport();
  expect(await page.evaluate(() => document.documentElement.scrollWidth), 'nothing stands out of the screen').toBeLessThanOrEqual(390);
  await page.screenshot({ path: info.outputPath('lead-ended-phone.png') });
  await talk.getByRole('button', { name: 'Start it again' }).click();
  await expect(talk).not.toContainText('Its program ended');
  await expect(messages(page)).toHaveCount(1);
  await expect(messages(page)).not.toContainText('It gets this message');
  await page.screenshot({ path: info.outputPath('lead-started-phone.png') });
  expect(api.calls.filter((c) => c.startsWith('POST') && !c.endsWith('/read') && !c.endsWith('/here'))).toEqual(['POST /api/v1/sessions/shop-lead/start']);

  api.sessions = [agent('shop-lead', { team: 'shop', live: false, coming_back: { state: 'stopped' }, chat: { state: 'stopped', why: 'Its program has ended.' } })];
  api.news();
  await expect(talk.getByRole('status')).toContainText('Its program has ended. Start it again');
});

test('while helpers work and the lead waits, its chat says so', async ({ page }, info) => {
  const works = { team: 'shop', idle_seconds: 1, bytes_5m: 400 }, line = page.getByTestId('helpers-at-work');
  await page.addInitScript(() => localStorage.setItem('ws-chat', 'shop-lead'));
  await open(page);
  await expect(messages(page).last()).toBeVisible();
  await expect(line).toHaveCount(0); // the lead of another project works, and nobody here
  api.sessions[1] = agent('tester', works);
  api.news();
  await expect(line).toHaveText('A helper is working on it.');
  await expect(line).toBeInViewport();
  await page.screenshot({ path: info.outputPath('lead-helper.png') });
  await page.setViewportSize({ width: 390, height: 780 });
  await row(page, 'Shall I put it online?').click();
  await expect(line).toBeInViewport();
  await page.screenshot({ path: info.outputPath('lead-helper-phone.png') });
  await page.setViewportSize({ width: 1400, height: 900 });
  api.sessions[2] = agent('writer', works);
  api.news();
  await expect(line).toHaveText('2 helpers are working on it.');
  api.sessions[0] = agent('shop-lead', { ...works, plan: { goal: 'x' } });
  api.news();
  await expect(page.getByTestId('at-work')).toHaveText('Working on it');
  await expect(line).toHaveCount(0);
  api.sessions[0] = agent('shop-lead', { team: 'shop', plan: { goal: 'x' } });
  api.news();
  await line.click();
  await expect(page).toHaveURL(/#\/agent\/tester$/);
  await expect(page.locator('.term-pane[data-agent="tester"]')).toBeVisible();
});

test('a phone shows the list or one conversation', async ({ page }, info) => {
  await page.setViewportSize({ width: 390, height: 780 });
  await open(page);
  await expect(page.getByTestId('chat-row')).toHaveCount(4);
  await expect(page.getByTestId('conversation')).toHaveCount(0);
  await page.screenshot({ path: info.outputPath('chat-phone-list.png') });
  await row(page, 'tester').click();
  await expect(page.getByTestId('conversation')).toContainText('Two tests are red');
  await expect(page.getByTestId('chat-row')).toHaveCount(0);
  await page.reload();
  await expect(page.getByTestId('conversation')).toContainText('Two tests are red'); // it stays there
  await page.getByRole('button', { name: 'All conversations' }).click();
  await page.getByTestId('chat-row').nth(1).click();
  await expect(messages(page).last()).toBeInViewport();
  await box(page).fill('Yes, put it online.');
  await page.getByTestId('chat-send').click();
  await expect(messages(page).last()).toContainText('Yes, put it online.');
  for (const b of await page.getByTestId('conversation').getByRole('button').all()) {
    const at = await b.boundingBox();
    expect(at!.height, await b.innerText()).toBeGreaterThanOrEqual(40);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth), 'nothing stands out of the screen').toBeLessThanOrEqual(390);
  await page.screenshot({ path: info.outputPath('chat-phone.png') });
});

test('on a phone an empty message box has one line, also when the page opens in a chat', async ({ page }, info) => {
  api.itself = {}; api.sessions = []; api.messages = [];
  await open(page);
  await page.getByTestId('chat-row').first().click();
  await box(page).waitFor();
  await page.setViewportSize({ width: 390, height: 780 });
  await page.goto(api.url + '/app/');
  await box(page).waitFor();
  await page.waitForTimeout(500);
  await page.screenshot({ path: info.outputPath('box-phone.png') });
  expect((await box(page).boundingBox())!.height).toBeLessThan(60);
});

// Agenity itself, the agent above the projects (docs/adr/0019).
test('the page opens on Agenity itself, which stands above the projects', async ({ page }, info) => {
  api.itself = { state: 'works' };
  await open(page);
  await expect(page.getByRole('navigation', { name: 'Your conversations' }).getByRole('heading', { level: 2 })).toHaveText(['blog', 'shop']);
  await expect(page.getByRole('heading', { name: 'What shall we do?' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'See its work' })).toBeVisible(); // its terminal, as with every agent (itself-seen.spec.ts)
  // Nobody has said anything yet, so nobody writes and nothing moves.
  await expect(page.getByTestId('chat-row').first()).toHaveText(/Agenity.*Speak with me about all your projects/s);
  await expect(page.getByText('Agenity writes')).toHaveCount(0);
  await expect(page.getByTestId('at-work')).toHaveCount(0);
  await page.screenshot({ path: info.outputPath('agenity-itself.png') });
  await page.getByRole('button', { name: 'Start a new project', exact: true }).click();
  await expect(box(page)).toHaveValue('Start a new project: ');
  await box(page).pressSequentially('a shop for socks');
  await box(page).press('Enter');
  await expect.poll(() => api.messages.at(-1)).toMatchObject({ body: 'Start a new project: a shop for socks', delivered: ['Agenity'] });
  await expect(page.getByText('Agenity writes')).toBeAttached();
  await expect(page.getByTestId('chat-row').first()).toHaveText(/Agenity.*writing/s);
  api.itself = {};
  api.messages.push(from('Agenity', 'I have begun the project socks. Its lead starts now.'));
  api.news();
  await expect(messages(page).last()).toContainText('I have begun the project socks.');
  await expect(page.getByTestId('at-work')).toHaveCount(0);
  expect(await paleTexts(page, '[data-testid="chat"]'), 'texts that are hard to read').toEqual([]);
});

test('Agenity opens the chat with the one that the person asked for', async ({ page }) => {
  api.itself = {};
  await open(page);
  await expect(page.getByRole('heading', { name: 'Agenity' })).toBeVisible();
  api.opensChat('blog-lead');
  await expect(messages(page).last()).toContainText('The first three posts are written.');
  api.opensChat('tester'); // it was somebody else who asked: this page shows another chat now
  await row(page, 'Agenity').click();
  await expect(page.getByRole('heading', { name: 'What shall we do?' })).toBeVisible();
});

test('Agenity is there without any project, and says why it cannot answer', async ({ page }) => {
  api.sessions = [];
  api.messages = [];
  api.itself = { state: 'starts' };
  await page.setViewportSize({ width: 390, height: 844 });
  await open(page);
  await expect(page.getByText('Agenity is starting. You can write already.')).toBeVisible();
  await expect(box(page)).toBeVisible();
  // Where it cannot run, the page begins with a lead, as before.
  api.itself = { state: 'off', why: 'The Claude Code of this computer is older than 2.1.118. Update it.' };
  api.news();
  await expect(page.getByTestId('ws-start')).toBeVisible({ timeout: 20_000 });
  api.sessions = [agent('shop-lead', { team: 'shop', plan: { goal: 'x' } })];
  await page.setViewportSize({ width: 1200, height: 800 });
  await page.reload();
  await expect(page.getByRole('heading', { name: 'Tech Lead' })).toBeVisible();
  await row(page, 'Agenity').click();
  await expect(page.getByTestId('conversation').getByRole('status')).toHaveText('Agenity cannot answer now: The Claude Code of this computer is older than 2.1.118. Update it.');
});
