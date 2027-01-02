// "My accounts": one row for each account of the person who looks, by its kind, and what one does with an account in the sheet beside it. What of an account
// belongs to everybody is on the page Connectors: connectors.spec.ts and people.spec.ts. How lean the rows are on every page: lean.spec.ts.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, own, tooSmall } from './page';
import { CABINET } from './sources-stand-in';
import { agent, standIn, type StandIn } from './stand-in';
import { brings } from './stand-in/connectors';

const DAY = 86_400_000, soon = (days: number) => new Date(Date.now() + days * DAY).toISOString();
let api: StandIn, wrong: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('ann', { team: 'shop' }), agent('ben', { team: 'shop' })];
  api.claude = [
    { id: 'work', label: 'ada@bakery.example', email: 'ada@bakery.example', plan: 'Max', five_hours: { used: 20, reset: soon(0.1) }, week: { used: 61, reset: soon(4) }, agents: ['ann', 'ben'] },
    { id: 'home', label: 'Home', email: 'ada@home.example', plan: 'Pro', week: { used: 7, reset: soon(5) } },
    { id: 'spare', label: 'Spare', maker: 'chatgpt', sign_in: true, plan: 'ChatGPT Plus', ended: true },
    { id: 'bobs', label: 'Of Bob' },
  ];
  api.owners = { bobs: 'Bob' };
  api.vault = [{ id: 'k1', label: 'My key', provider: 'openrouter', created_at: '2026-12-03T09:00:00Z' }, { id: 'v1', label: 'ada', provider: 'iogrid-api', there: 'login.iogrid.example', for_all: true }];
  api.providers = [{ id: 'github-ada', kind: 'github', repo_url: 'https://github.com', login: 'ada', display_name: 'ada at github.com', registered_at: '2026-01-01T00:00:00Z' }];
  api.of.connectors.all.push(structuredClone(CABINET));
  api.sources.connections = [{ id: 'd1', kind: 'cabinet', account: 'ada@bakery.example', places: [] }];
  wrong = [];
  page.on('pageerror', (e) => wrong.push(e.message));
});
test.afterEach(async () => { await api.close(); expect(wrong, 'errors on the page').toEqual([]); });

async function open(page: Page, to = '#/me/accounts', { width = 1410, height = 915, theme = 'light', asks = '' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${asks}${to}`);
  await bar(page).waitFor();
}
const list = (page: Page) => page.getByTestId('accounts'), row = (page: Page, id: string) => list(page).locator(`[data-account="${id}"]`);
const side = (page: Page, name: string) => page.getByRole('complementary', { name }).or(page.getByRole('dialog', { name }));
const ids = (page: Page) => list(page).locator('section').evaluateAll((all) => all.map((s) => [s.querySelector('h2')!.textContent, [...s.querySelectorAll('li')].map((li) => li.dataset.account)]));
/** A picture of it, once what slides in stands still. */
async function shot(page: Page, name: string) {
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => {}))));
  await page.screenshot({ path: test.info().outputPath(`acc-${name}.png`) });
}

test('each account has one row under its kind, and a row says only what one has to know', async ({ page }) => {
  await open(page, '#/');
  await own(page, 'My accounts');
  await expect(page).toHaveURL(/#\/me\/accounts$/);
  await expect(page.getByRole('heading', { name: 'My accounts', exact: true })).toBeVisible();
  await expect.poll(() => ids(page)).toEqual([['AI', ['work', 'home', 'spare', 'k1']], ['Code', ['github-ada']], ['Voice', ['v1']], ['Documents', ['d1']]]);

  await expect(row(page, 'work')).toContainText('ada@bakery.example');
  await expect(row(page, 'work')).toContainText('61 % of this week');
  await expect(row(page, 'work')).toContainText(/fresh \w{3} \d+ \w{3}, \d\d:\d\d/);
  await expect(row(page, 'work').locator('.works')).toHaveText('2 agents');
  await expect(row(page, 'work').locator('.works')).toHaveAttribute('title', 'ann, ben');
  await expect(row(page, 'spare').locator('.wrong')).toHaveText('Sign-in ended');
  await expect(list(page).locator('.wrong'), 'what is well says nothing').toHaveCount(1);
  await expect(list(page), 'what is normal is not said').not.toContainText(/Connected\b|signed in|Bob/);

  for (const li of await list(page).locator('li').all()) await expect(li.locator('a, button, select, input'), 'one thing to press in a row').toHaveCount(1);
  const high = await list(page).locator('li').evaluateAll((all) => all.map((li) => li.getBoundingClientRect().height));
  expect(Math.max(...high)).toBeLessThanOrEqual(44);
  expect((await list(page).boundingBox())!.y, 'the list begins near the top').toBeLessThan(200);
  await expect(page.getByTestId('not-yet')).toContainText('Not connected yet: Computers');
  await expect(page.getByText('They have nothing to do with how you sign in to Agenity.')).toBeVisible();
  expect(await paleTexts(page, '#content')).toEqual([]);
  await shot(page, 'list-1410-light');
});

test('an account with more than one kind stands once, and the way of the old page leads to this one', async ({ page }) => {
  api.of.connectors.all.push(brings('choir', 'Choir', 'voice', { gives: ['voice', 'tools'].map((kind) => ({ kind, id: kind, name: 'Choir', about: '', form: 'http', ask: 'choir.account', on: true })) }));
  api.vault.push({ id: 'c9', label: 'Singer', provider: 'choir.account' });
  await open(page, '#/me/subscriptions');
  await expect(page).toHaveURL(/#\/me\/accounts$/);
  await expect(row(page, 'c9')).toHaveCount(1);
  await expect(list(page).locator('[data-kind="voice"]').locator('[data-account="c9"]')).toContainText('also Tools');
  await expect(page.getByRole('navigation', { name: 'You' }).getByText('My subscriptions')).toHaveCount(0);
});

test('"Change" opens it beside the page, with what it is used for and who works on it', async ({ page }) => {
  await open(page);
  await row(page, 'work').getByRole('link', { name: 'Change ada@bakery.example' }).click();
  await expect(page).toHaveURL(/#\/me\/accounts\/work$/);
  const sheet = side(page, 'ada@bakery.example');
  await expect(sheet.getByRole('meter')).toHaveCount(2);
  await expect(sheet).toContainText('This week');
  await expect(sheet).toContainText('The five hours');
  await expect(row(page, 'work')).toBeVisible();
  await expect(sheet.getByRole('list', { name: 'Who works on it' }).getByRole('listitem')).toHaveText([/ann/, /ben/]);
  await shot(page, 'sheet-1410-light');

  await sheet.getByRole('combobox', { name: 'What ada@bakery.example is for' }).selectOption({ index: 1 });
  await expect.poll(() => api.claude[0].use).toBeTruthy();
  await sheet.getByRole('button', { name: /^Hand over/ }).click();
  await expect.poll(() => api.claude[0].moves).toBe(true);
  await expect(sheet.getByRole('button', { name: /^Hand over/ })).toHaveCount(0);
  await sheet.getByRole('checkbox').uncheck();
  await expect.poll(() => api.handOver).toBe(false);
  expect(await paleTexts(page, '#content')).toEqual([]);

  await page.keyboard.press('Escape');
  await expect(page).toHaveURL(/#\/me\/accounts$/);
  await expect(row(page, 'work').getByRole('link'), 'one is where one was').toBeFocused();
});

test('an ended sign-in says so in its row, and is renewed in its sheet', async ({ page }) => {
  await open(page, '#/me/accounts/spare');
  const sheet = side(page, 'Spare');
  await expect(sheet.getByTestId('account-wrong')).toContainText('ended');
  await sheet.getByRole('button', { name: 'Sign in to Spare again' }).click();
  await expect.poll(() => api.logins.length).toBe(1);
  expect(api.logins[0]).toMatchObject({ kind: 'chatgpt', account: 'spare' });
});

test('one is removed after the question, and its row goes', async ({ page }) => {
  await open(page, '#/me/accounts/k1');
  const sheet = side(page, 'My key');
  await expect(sheet).toContainText('since 3 December 2026');
  await sheet.getByRole('button', { name: /^Remove/ }).click();
  expect(api.calls.filter((c) => c.startsWith('DELETE'))).toEqual([]);
  await sheet.getByRole('button', { name: 'Yes, remove My key' }).click();
  await expect(row(page, 'k1')).toHaveCount(0);
  expect(api.calls.filter((c) => c.startsWith('DELETE'))).toEqual(['DELETE /api/v1/vault/k1']);
  await expect(page).toHaveURL(/#\/me\/accounts$/);
  await expect(page.getByTestId('me-accounts').getByRole('status').first()).toContainText('My key');
});

test('code and documents have the sheet of their own kind', async ({ page }) => {
  await open(page, '#/me/accounts/github-ada');
  await expect(side(page, 'GitHub')).toContainText('ada');
  await expect(side(page, 'GitHub').getByRole('button', { name: /^Remove/ })).toHaveCount(1);
  await shot(page, 'git-1410-light');
  await page.goto(`${api.url}/app/#/me/accounts/d1`);
  await expect(side(page, 'Cabinet')).toContainText('ada@bakery.example');
  await expect(side(page, 'Cabinet').getByRole('button', { name: /Remove|Disconnect/ })).toHaveCount(1);
});

test('another account: first the kind, then the service, then the sign-in', async ({ page }) => {
  await open(page);
  await page.getByRole('link', { name: 'Add an account' }).click();
  await expect(page).toHaveURL(/#\/me\/accounts\/add$/);
  const kinds = side(page, 'Add an account').getByRole('list', { name: 'Add an account' });
  await expect(kinds.getByRole('listitem')).toHaveText([/AI/, /Code/, /Voice/, /Computers/, /Agents of others/, /Documents/]);
  await shot(page, 'add-1410-light');
  await kinds.getByRole('link', { name: /^AI/ }).click();
  await expect(page).toHaveURL(/#\/me\/accounts\/add\.models$/);
  const which = side(page, 'Which service?');
  await expect(which.getByRole('link', { name: /^Okta/ }), 'with what one signs in to Agenity is none of these').toHaveCount(0);
  await shot(page, 'which-1410-light');
  await which.getByRole('link', { name: /^Groq/ }).click();
  await expect(page).toHaveURL(/#\/me\/accounts\/add\.models\.groq$/);
  const form = side(page, 'Groq');
  await shot(page, 'sign-in-1410-light');
  await form.getByLabel('Key').fill('good');
  await form.getByRole('button', { name: /^Connect/ }).click();
  await expect(page).toHaveURL(/#\/me\/accounts\/key-groq/);
  await expect(list(page).locator('[data-kind="models"] li')).toHaveCount(5);
});

test('what is not connected yet leads to adding it, and models at an own address are added here too', async ({ page }) => {
  api.providers = [];
  await open(page);
  await page.getByTestId('not-yet').getByRole('link', { name: 'Code' }).click();
  await expect(page).toHaveURL(/#\/me\/accounts\/add\.code$/);
  await page.goto(`${api.url}/app/#/me/accounts/add.models`);
  await side(page, 'Which service?').getByRole('link', { name: /address of your own/ }).click();
  await expect(page).toHaveURL(/#\/me\/accounts\/add\.models\.own$/);
  const form = side(page, 'Models at your own address');
  await form.getByLabel('Name').fill('Workshop');
  await form.getByLabel('Address').fill('https://models.bakery.example/v1');
  await form.getByRole('button', { name: /^Connect/ }).click();
  await form.getByRole('button', { name: /^(Connect|Use)/ }).last().click();
  await expect(row(page, 'key-own-workshop')).toContainText('Workshop');
  await expect(side(page, 'Workshop')).toBeVisible();
});

test('who comes back from a service lands where they were', async ({ page }) => {
  api.of.connectors.all.push(brings('lake', 'Lake', 'tools', { asks: [{ id: 'lake.account', name: 'Lake', with: 'there' }], stands: 's1' }));
  await open(page, '#/me/accounts/add.tools.lake');
  await expect(side(page, 'Lake')).toBeVisible();
  await expect.poll(() => page.evaluate(() => sessionStorage.getItem('my-accounts'))).toContain('add.tools.lake');
  api.vault.push({ id: 'l1', label: 'ada in Lake', provider: 'lake.account', there: 'login.lake.example' });
  await page.goto(`${api.url}/app/?there=yes#/connectors/lake`);
  await expect(page).toHaveURL(/#\/me\/accounts\/l1$/);
  await expect(side(page, 'ada in Lake')).toBeVisible();
  await expect(page.getByTestId('me-accounts').getByRole('status').first()).toContainText('ada in Lake is connected');
  // Did they say no there, the page says it where they go on.
  await page.goto(`${api.url}/app/#/me/accounts/add.tools.lake`);
  await page.reload();
  await expect.poll(() => page.evaluate(() => sessionStorage.getItem('my-accounts'))).toContain('add.tools.lake');
  await page.goto(`${api.url}/app/?there=no#/connectors/lake`);
  await expect(page).toHaveURL(/#\/me\/accounts\/add\.tools\.lake$/);
  await expect(page.getByTestId('came-back')).toContainText('You did not say yes there');
});

test('with nothing connected the page says so and how one begins', async ({ page }) => {
  api.claude = []; api.vault = []; api.providers = []; api.sources.connections = []; api.owners = {};
  await open(page);
  await expect(list(page)).toContainText('You have no account yet.');
  await expect(page.getByTestId('not-yet').getByRole('link')).toHaveText([/AI/, /Code/, /Voice/, /Computers/, /Agents of others/, /Documents/]);
  await expect(page.getByRole('link', { name: 'Add an account' })).toBeVisible();
});

for (const theme of ['light', 'dark']) test(`on a phone each account has two short rows, ${theme}`, async ({ page }) => {
  await open(page, '#/me/accounts', { width: 390, height: 844, theme });
  await expect(row(page, 'work')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  const high = await list(page).locator('li').evaluateAll((all) => all.map((li) => li.getBoundingClientRect().height));
  expect(Math.max(...high)).toBeLessThanOrEqual(60);
  expect(Math.min(...high)).toBeGreaterThanOrEqual(44);
  expect(await tooSmall(page.getByTestId('me-accounts'))).toEqual([]);
  expect(await paleTexts(page, '#content')).toEqual([]);
  await shot(page, `list-390-${theme}`);
  await row(page, 'work').getByRole('link').click();
  await expect(side(page, 'ada@bakery.example').getByRole('combobox')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect(await tooSmall(side(page, 'ada@bakery.example'))).toEqual([]);
  await shot(page, `sheet-390-${theme}`);
  await page.goto(`${api.url}/app/#/me/accounts/spare`);
  await expect(side(page, 'Spare').getByTestId('account-wrong')).toBeVisible();
  await shot(page, `ended-390-${theme}`);
});

test('in the dark it can be read too', async ({ page }) => {
  await open(page, '#/me/accounts', { theme: 'dark' });
  await expect(row(page, 'work')).toBeVisible();
  expect(await paleTexts(page, '#content')).toEqual([]);
  await shot(page, 'list-1410-dark');
  await row(page, 'work').getByRole('link').click();
  await expect(side(page, 'ada@bakery.example').getByRole('combobox')).toBeVisible();
  expect(await paleTexts(page, '#content')).toEqual([]);
  await shot(page, 'sheet-1410-dark');
});
