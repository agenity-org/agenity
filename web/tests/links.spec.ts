// What a link of an agent leads to. The built-in Git server has an address that no person reaches, so
// the page opens the same thing itself: the file under "Changes", the ticket on the Board.
import { test, expect, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, menu, view } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { ticket } from './tickets';

const GIT = 'http://127.0.0.1:23480', SHOP = `${GIT}/agenity/shop`;
let api: StandIn;
let pageErrors: string[];
let n = 0;
const says = (body: string, author = 'lead') => api.messages.push({ id: `m${++n}`, author, body, created_at: new Date(Date.now() - 60_000 + n).toISOString() });
const id = (path: string) => Buffer.from(path).toString('base64url');
/** What lies in the folder of an agent. */
const lies = (name: string, files: Record<string, string>, agents = [name]) => {
  const lying = Object.keys(files).map((path) => ({ id: id(path), path })), by = (what: (text: string) => unknown) => Object.fromEntries(Object.entries(files).map(([path, text]) => [id(path), what(text)]));
  api.changes[name] = { list: { repository: true, branch: 'main', files: [], remote: true, unsent: 0, commits: [], agents, lying }, whole: by((t) => ({ parts: [{ from: 1, lines: ['+' + t] }] })), saved: by((t) => t) as Record<string, string> };
};

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.git = GIT;
  api.sessions = [
    agent('other', { team: 'blog', plan: { goal: 'y' }, repo_url: 'https://git.example.org/ada/blog' }),
    agent('lead', { team: 'shop', plan: { goal: 'x' }, repo_url: SHOP }), agent('helper', { team: 'shop', repo_url: SHOP }), agent('beside', { team: 'shop', repo_url: SHOP }),
  ];
  lies('lead', { 'index.html': '<h1>Good morning</h1>', 'docs/guide.md': '# The guide' }, ['beside', 'lead']);
  lies('helper', { 'index.html': '<h1>Good evening</h1>', 'pages/prices.html': '<h1>Prices</h1>' });
  api.board.cards = [ticket(3, 'Something else', 'ready'), ticket(4, 'The page says good morning', 'built')];
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  await page.addInitScript(() => { if (window !== top) return; localStorage.setItem('chepherd-token', 'x'); if (!localStorage.getItem('ws-chat')) localStorage.setItem('ws-chat', 'lead'); });
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const open = async (page: Page) => { await page.goto(api.url + '/app/#chat'); await expect(page.getByTestId('message').first()).toBeVisible(); };
const words = (page: Page) => page.locator('[data-testid="message"] .words');
const link = (page: Page, name: string) => words(page).getByRole('link', { name, exact: true });
const one = (page: Page) => page.locator('.changes .one');
const shown = (page: Page) => one(page).frameLocator('iframe').getByRole('heading');
const tab = async (page: Page, name: string) => { if (await view(page, name).count()) await view(page, name).click(); else await menu(page, name); };

for (const [how, address] of [
  ['its address at the built-in Git server', `${SHOP}/src/branch/main/index.html`], ['the same as localhost', `${SHOP.replace('127.0.0.1', 'localhost')}/raw/branch/main/index.html#L3`],
  ['a branch with a "/" in its name', `${SHOP}/src/branch/ticket/4/index.html`],
]) {
  test(`a link to a file opens it under Changes: ${how}`, async ({ page }, info) => {
    says(`It is finished: ${address}`);
    says(`Look at [the page](${address}).`);
    await open(page);
    // An address that nobody can open is not shown either: the name of the file is.
    await expect(words(page).first()).toHaveText('It is finished: index.html');
    await expect(words(page)).not.toContainText(['127.0.0.1']);
    if (how.startsWith('its')) await page.screenshot({ path: info.outputPath('chat.png') });
    await link(page, 'index.html').click();
    await expect(view(page, 'Changes')).toHaveAttribute('aria-selected', 'true');
    await expect(shown(page)).toHaveText('Good morning');
    expect(page.context().pages()).toHaveLength(1);
    // The same again, from a view that was open meanwhile.
    await tab(page, 'Chat');
    await link(page, 'the page').click();
    await expect(shown(page)).toHaveText('Good morning');
  });
}

test('a link to a ticket opens its sheet over the chat, and so does its number', async ({ page }, info) => {
  says(`I made [a ticket](${SHOP}/issues/4) for it, and #3 waits. All of them: ${SHOP}/issues/3`);
  await open(page);
  await link(page, 'a ticket').click();
  await expect(page.getByRole('dialog', { name: 'The page says good morning' })).toBeVisible();
  await expect(view(page, 'Chat')).toHaveAttribute('aria-selected', 'true');
  await page.screenshot({ path: info.outputPath('ticket.png') });
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await link(page, '#3').first().click();
  await expect(page.getByRole('dialog', { name: 'Something else' })).toBeVisible();
  await page.goBack(); // to where one was
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(link(page, 'a ticket')).toBeVisible();
});

test('where there is nothing to open it is no link, and links to elsewhere are as before', async ({ page }) => {
  says(`At [one commit](${SHOP}/commit/abc), ${SHOP}/pulls/2 and [another project](${GIT}/agenity/gone/src/branch/main/a.html). It runs at http://127.0.0.1:5173/ and [the guide](https://example.org/guide) is there. [press](javascript:window.ran=1) [away](//example.org/x) [up](#top)`);
  await open(page);
  await expect(words(page)).toContainText('At one commit');
  await expect(words(page).getByRole('link')).toHaveText(['http://127.0.0.1:5173/', 'the guide']);
  for (const one of await words(page).getByRole('link').all()) await expect(one).toHaveAttribute('target', '_blank');
});

test('the path of a file is a link too, as agents are told to write it', async ({ page }) => {
  says('Read [the guide](docs/guide.md), it is **new**.');
  await open(page);
  await link(page, 'the guide').click();
  await expect(one(page).getByRole('heading', { name: 'The guide' })).toHaveCount(1);
  // The Changes stay with this agent, and its folder alone is a link without a file.
  says(`All of it: ${SHOP}`);
  api.news();
  await tab(page, 'Chat');
  await link(page, 'shop').click();
  await expect(page.locator('button.file', { hasText: 'docs/guide.md' })).toBeVisible();
  await expect(one(page)).toContainText('Choose a file to read it.');
});

test('Agenity itself passes a link on, and it opens the folder of the lead', async ({ page }) => {
  api.itself = { program: 'Claude Code' };
  says(`The lead says: ${SHOP}/src/branch/main/index.html. The path [alone](index.html) says nothing here.`, 'Agenity');
  await page.addInitScript(() => { if (window === top) localStorage.setItem('ws-chat', 'Agenity'); });
  await open(page);
  await expect(link(page, 'alone')).toHaveCount(0);
  await link(page, 'index.html').click();
  await expect(page.locator('.agent-pill')).toContainText('lead');
  await expect(shown(page)).toHaveText('Good morning');
});

test('a file that lies in the copy of a helper is found there', async ({ page }, info) => {
  says(`The prices are done: ${SHOP}/src/branch/ticket-9/pages/prices.html`);
  await open(page);
  await link(page, 'prices.html').click();
  await expect(page.locator('.changes').getByRole('alert')).toHaveText('“prices.html” does not lie in the folder of lead. It can still lie with somebody else of this project.');
  await expect(page.locator('.changes')).toContainText('What others of this project make lies in a copy of their own until they hand it over: helper');
  await page.screenshot({ path: info.outputPath('helper.png') });
  expect(await paleTexts(page, '.changes')).toEqual([]);
  await page.locator('.changes').getByRole('button', { name: 'helper', exact: true }).click();
  await expect(shown(page)).toHaveText('Prices');
  await expect(page.locator('.changes').getByRole('alert')).toHaveCount(0);
  await expect(page.locator('.agent-pill')).toContainText('helper');
});

test('on a phone, and where the person has deleted the view', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  says(`It is finished: ${SHOP}/src/branch/main/index.html, see #4.`);
  await page.goto(api.url + '/app/#chat');
  await bar(page).waitFor();
  await page.getByTestId('chat-row').filter({ hasText: 'lead' }).first().click();
  await link(page, 'index.html').click();
  await expect(shown(page)).toHaveText('Good morning');
  await page.evaluate(() => { const key = 'ws-workspaces-v6'; localStorage.setItem(key, JSON.stringify(JSON.parse(localStorage.getItem(key)!).filter((w: any) => !['Changes', 'Board'].includes(w.name)))); localStorage.removeItem('ws-active-v6'); });
  await page.goto(api.url + '/app/#chat');
  await page.reload();
  await link(page, '#4').click();
  await expect(page.getByRole('dialog', { name: 'The page says good morning' })).toBeVisible(); // it needs no view
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await tab(page, 'Chat');
  await link(page, 'index.html').click();
  await expect(shown(page)).toHaveText('Good morning');
});
