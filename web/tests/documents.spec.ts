// A place of documents at which each person signs in for what is theirs (docs/adr/0050, 0097): it is connected under Connectors as every other one, and there its
// accounts stand. Which folders are read is chosen in the Library: elsewhere.spec.ts.
import { readFileSync } from 'node:fs';
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar } from './page';
import { CABINET, type Connection } from './sources-stand-in';
import { agent, standIn, type StandIn } from './stand-in';

const BAKERY = JSON.parse(readFileSync(new URL('./library.json', import.meta.url), 'utf8'));
const NOW = '2027-01-06T09:12:00Z', AT = '?project=shop#/connectors/cabinet';
const WIDTHS = [[390, 844], [1440, 900]] as const;

let api: StandIn;
let pageErrors: string[];
test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('lead', { team: 'shop', repo_url: BAKERY.library.repo, plan: { goal: 'A bakery' } })];
  api.library.shop = structuredClone(BAKERY);
  api.of.connectors.all.push(structuredClone(CABINET));
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  await page.route('https://login.example.com/**', (r) => r.fulfill({ contentType: 'text/html', body: 'a page of the Cabinet' }));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const folder = { id: 'p1', title: 'Suppliers', url: 'https://files.example.com/own/f1', files: 41, unread: 3 };
const ann = (more: Partial<Connection> = {}): Connection => ({ id: 'k1', kind: 'cabinet', at: 'Cabinet', account: 'ann@bakery.example', read: '2027-01-06T09:10:00Z', places: [folder], ...more });
const side = (page: Page, name = 'Cabinet') => page.getByRole('complementary', { name }).or(page.getByRole('dialog', { name, exact: true }));
const form = (page: Page) => page.getByTestId('source-connect');
const press = (within: { getByRole: Page['getByRole'] }, name: string) => within.getByRole('button', { name, exact: true }).click();
const said = (page: Page) => page.getByTestId('source-said');

async function open(page: Page, { to = AT, size = WIDTHS[1] as readonly [number, number], look = 'light' } = {}) {
  await page.setViewportSize({ width: size[0], height: size[1] });
  await page.clock.setFixedTime(NOW);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, look);
  const there = page.url() === `${api.url}/app/${to}`;
  await page.goto(`${api.url}/app/${to}`);
  if (there) await page.reload();
  await expect(bar(page)).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}

test('a person connects it under Documents as every other one, in their own browser, and goes on to its folders', async ({ page }) => {
  await open(page, { to: '?project=shop#/connectors/job/documents' });
  const documents = side(page, 'Documents'), its = documents.getByRole('link', { name: /^Cabinet/ });
  await expect(its).toHaveCount(0);
  await documents.getByRole('link', { name: 'Connect another' }).or(documents.getByRole('link', { name: 'Connect one' })).click();
  await expect(side(page, 'Add to Documents').getByRole('link', { name: /^Cabinet/ })).toContainText('with an account');
  await side(page, 'Add to Documents').getByRole('link', { name: /^Cabinet/ }).click();
  await expect(side(page).getByTestId('connector-state')).toHaveText('not connected');
  await expect(side(page).getByRole('heading', { name: '0 accounts' })).toBeVisible();
  await expect(form(page)).toContainText('reads the folders that you choose, and nothing else');
  await expect(side(page).getByRole('button', { name: 'Try it' }), 'nobody else tries what is theirs').toHaveCount(0);
  await form(page).getByText('Cabinet and its sites').click();
  await expect(form(page)).toContainText('sites that your administrator has opened');
  await press(form(page), 'Sign in at Cabinet');
  await expect(page.getByText('a page of the Cabinet')).toBeVisible();
  expect(page.url()).toContain('/authorize');
  expect(api.sources.asked).toEqual([{ what: 'POST /sign-in', body: { kind: 'cabinet', sites: true, again: '', from: '?project=shop' } }]);

  api.sources.connections = [ann({ read: undefined, places: [] })];
  await page.goto(`${api.url}/app/?project=shop&source=connected#/connectors/cabinet`);
  await expect(said(page)).toHaveText('You are signed in at Cabinet. Now choose its folders in the Library.');
  expect(new URL(page.url()).search, 'it says it once').toBe('?project=shop');
  await expect(side(page).getByTestId('connector-state')).toHaveText('connected');
  await expect(side(page).getByRole('list', { name: '1 account' }).getByRole('listitem')).toContainText('Connected. Choose what Agenity reads there.');
  await expect(form(page)).toHaveCount(0);
  await side(page).getByRole('link', { name: 'Choose folders of ann@bakery.example' }).click();
  await expect(page.getByTestId('library-elsewhere').getByRole('button', { name: 'Add a folder of ann@bakery.example' })).toBeVisible();

  // It stands among those that are connected, with how many accounts it has.
  await page.goto(`${api.url}/app/?project=shop#/connectors/job/documents`);
  await expect(its).toContainText('1 account');
});

const ends: Record<string, RegExp> = {
  refused: /you said no\. Nothing is connected/, late: /took too long/, other: /another account than before/, silent: /did not answer/, busy: /too much to do/,
  registration: /does not take this application/, admin: /only an administrator allow this/, 'a word that nobody knows': /did not answer/,
};
for (const [how, says] of Object.entries(ends)) test(`each end of a sign-in is said in words, and once: ${how}`, async ({ page }) => {
  await open(page, { to: `?project=shop&source=${how}#/connectors/cabinet` });
  await expect(said(page)).toHaveText(says);
  await expect(said(page)).toHaveRole('alert');
  if (how === 'admin') await expect(said(page)).toContainText(api.sources.registration.client); // what the administrator has to look for
  await expect(form(page).getByRole('button', { name: 'Sign in at Cabinet' }), 'the way to begin again').toBeVisible();
  await page.reload();
  await expect(form(page)).toBeVisible();
  await expect(said(page)).toHaveCount(0);
});

test('who comes back and not to where they were reads that it did not go', async ({ page }) => {
  await open(page, { to: '?source=late#/connectors' });
  await expect(page.getByTestId('connectors').getByRole('alert')).toContainText('This sign-in took too long, or did not begin in this browser.');
});

test('where the browser cannot come back there is a code, and the page goes on by itself', async ({ page }) => {
  api.sources.registration.browser = false;
  await open(page);
  await expect(form(page).getByRole('button', { name: 'Get a code' })).toBeVisible();
  await expect(form(page).getByRole('button', { name: 'Sign in at Cabinet' })).toHaveCount(0);
  await press(form(page), 'Get a code');
  await expect(form(page).getByTestId('source-code')).toHaveText('KTR4 9QXZ');
  await expect(form(page)).toContainText('It counts until 13:27.');
  await expect(form(page)).toContainText('only when you have asked for it yourself');
  await expect(form(page).getByRole('link', { name: 'Open the page of Cabinet' })).toHaveAttribute('href', 'https://login.example.com/device');
  expect(api.sources.asked.at(-1)!.body).toEqual({ kind: 'cabinet', sites: false, again: '' });

  api.sources.code.how = 'late';
  await expect(form(page).getByRole('alert')).toContainText('took too long', { timeout: 8000 });
  api.sources.code.how = '';
  await press(form(page), 'Begin again');
  await press(form(page), 'Get a code');
  await expect(form(page).getByTestId('source-code')).toBeVisible();
  api.sources.connections = [ann({ places: [] })];
  api.sources.code.how = 'connected';
  await expect(said(page)).toContainText('You are signed in at Cabinet.', { timeout: 8000 });
  await expect(form(page)).toHaveCount(0);
  await expect(side(page).getByTestId('connector-state')).toHaveText('connected');
});

test('who has set up this Agenity makes it known there, and nobody else can', async ({ page }) => {
  Object.assign(api.sources.registration, { client: '', tenant: '', may: false });
  await open(page);
  await expect(form(page)).toContainText('The person who has set it up can enter it here, once.');
  await expect(form(page).getByRole('textbox')).toHaveCount(0);

  api.sources.registration.may = true;
  await open(page);
  await expect(form(page)).toContainText('http://localhost:9090/api/v1/sources/callback');
  await expect(form(page)).toContainText('Sites.Opened');
  await form(page).getByText('Every site').click();
  await expect(form(page)).toContainText('Sites.All');
  await expect(form(page).getByRole('link', { name: 'Open the application registrations of Cabinet' })).toHaveAttribute('href', 'https://cabinet.example.com/applications');
  expect((await form(page).innerText()).toLowerCase()).not.toContain('password');
  api.sources.refuses['PUT /registration'] = [422, { error: 'The ID of the application has 32 letters and digits.', field: 'client' }];
  await form(page).getByLabel('Application ID').fill('wrong');
  await form(page).getByLabel('Application ID').press('Enter');
  await expect(form(page).getByLabel('Application ID')).toHaveAttribute('aria-invalid', 'true');
  await expect(form(page).getByRole('alert')).toContainText('32 letters and digits');
  api.sources.refuses = {};
  const client = '99999999-2222-3333-4444-555555555555';
  await form(page).getByLabel('Application ID').fill(client);
  await form(page).getByLabel('House ID').fill('bakery.example');
  await press(form(page), 'Save and go on');
  await expect.poll(() => api.sources.asked.at(-1)).toEqual({ what: 'PUT /registration', body: { kind: 'cabinet', client, tenant: 'bakery.example', all: true } });
  await expect(form(page).getByRole('button', { name: 'Sign in at Cabinet' })).toBeVisible();
  await press(form(page), 'Change the application');
  await expect(form(page).getByLabel('Application ID')).toHaveValue(client);
  await press(form(page), 'Cancel');
  await expect(form(page).getByRole('button', { name: 'Sign in at Cabinet' })).toBeVisible();
});

test('an account says how it is, and the sign-in again is for that account', async ({ page }) => {
  for (const [state, says, badge] of [['signed_out', /wants you to sign in again/, 'signed out'], ['admin', /An administrator of your organization has to allow this/, 'signed out'], ['', /What changes there changes here by itself/, 'connected']] as const) {
    api.sources.connections = [ann({ state, sites: true })];
    await open(page);
    const one = side(page).getByRole('list', { name: '1 account' }).getByRole('listitem');
    await expect(one, state).toContainText(says);
    await expect(side(page).getByTestId('connector-state'), state).toHaveText(badge);
    await expect(one.getByRole('button', { name: 'Sign in again as ann@bakery.example' })).toHaveCount(state ? 1 : 0);
    await expect(one.getByRole('link', { name: 'Choose folders of ann@bakery.example' })).toHaveCount(state ? 0 : 1);
    await expect(form(page), 'only who asks for it signs in').toHaveCount(0);
  }
  api.sources.connections = [ann({ state: 'signed_out', sites: true })];
  await open(page);
  await press(side(page), 'Sign in again as ann@bakery.example');
  await expect(form(page).getByRole('radio', { name: 'Cabinet and its sites' })).toBeChecked();
  await press(form(page), 'Sign in at Cabinet');
  await expect.poll(() => api.sources.asked.at(-1)?.body).toEqual({ kind: 'cabinet', sites: true, again: 'k1', from: '?project=shop' });
});

test('a sign-in ends where it was begun, and the person reads before what goes with it', async ({ page }) => {
  api.sources.connections = [ann({ beside: [{ ...folder, id: 'p4', title: 'Signs', project: 'https://git.example/ann/kiosk', files: 9, unread: 0 }] })];
  await open(page);
  await press(side(page), 'Disconnect ann@bakery.example');
  const asks = page.getByRole('dialog', { name: 'Disconnect ann@bakery.example' });
  await expect(asks).toContainText('The sign-in is destroyed, and what was read is deleted here: 50 documents, also in other projects. At Cabinet nothing changes.');
  await press(asks, 'Cancel');
  expect(api.sources.asked).toEqual([]);
  await press(side(page), 'Disconnect ann@bakery.example');
  await press(asks, 'Disconnect');
  await expect(said(page)).toContainText('50 documents and the sign-in are deleted here. Cabinet keeps your permission until you remove it there:');
  await expect(said(page).getByRole('link', { name: 'Your permissions at Cabinet' })).toHaveAttribute('href', 'https://cabinet.example.com/allowed');
  await expect(side(page).getByTestId('connector-state')).toHaveText('not connected');
  expect(api.sources.asked.map((a) => a.what)).toEqual(['DELETE /k1']);

  api.sources.connections = [ann()];
  api.sources.kept = false;
  await page.reload();
  await press(side(page), 'Disconnect ann@bakery.example');
  await press(asks, 'Disconnect');
  await expect(said(page)).toContainText('the sign-in could not be destroyed. Remove the permission at Cabinet now:');
  await expect(said(page)).toHaveRole('alert');
});

test('what is switched off is not offered, and what was connected with it says so', async ({ page }) => {
  api.sources.on = { 'cabinet-shared': false };
  await open(page);
  await expect(form(page).getByRole('button', { name: 'Sign in at Cabinet' })).toBeVisible();
  await expect(form(page).getByRole('radio')).toHaveCount(0);
  api.sources.on = { 'cabinet-shared': false, 'cabinet-own': false };
  for (const g of api.of.connectors.all.find((c: any) => c.id === 'cabinet').gives) g.on = false;
  api.sources.connections = [ann({ state: 'off' })];
  await page.reload();
  await expect(side(page).getByTestId('connector-state')).toHaveText('switched off');
  await expect(side(page).getByRole('listitem').filter({ hasText: 'ann@bakery.example' })).toContainText('It is switched off, and nothing from here is found.');
  await expect(side(page).getByRole('button', { name: 'Another account' })).toHaveCount(0);
  await expect(side(page).getByRole('button', { name: 'Disconnect ann@bakery.example' })).toBeVisible();
});

test('what an agent could do with a sign-in is said before it, and where it rests nobody can begin one', async ({ page }) => {
  api.sources.contained = false;
  api.sources.connections = [ann()];
  await open(page);
  await press(side(page), 'Another account');
  await expect(form(page)).toContainText('an agent could take this sign-in');
  await press(form(page), 'Cancel');
  await expect(side(page).getByRole('button', { name: 'Another account' })).toBeFocused();
  api.sources.contained = true;
  await page.reload();
  await press(side(page), 'Another account');
  await expect(form(page)).toContainText('You sign in at Cabinet');
  await expect(form(page)).not.toContainText('could take this sign-in');

  Object.assign(api.sources, { contained: false, rests: true });
  api.sources.connections = [ann({ state: 'resting' })];
  await open(page, { to: '?project=shop&source=resting#/connectors/cabinet', size: WIDTHS[0] });
  await expect(said(page)).toHaveText('Nothing is connected. Several people use this Agenity now, and its agents are not kept apart from it.');
  await expect(side(page)).toContainText('It rests, and nothing from here is found');
  await expect(side(page)).toContainText('No account can be connected here now.');
  await expect(form(page)).toHaveCount(0);
  for (const name of ['Another account', /^Sign in/]) await expect(side(page).getByRole('button', { name }), String(name)).toHaveCount(0);
  await expect(side(page).getByRole('button', { name: 'Disconnect ann@bakery.example' })).toBeVisible();
});

test('what does not work says so where it was pressed', async ({ page }) => {
  api.sources.connections = [ann()];
  api.sources.refuses['POST /sign-in'] = [502, { error: 'It did not work.', state: 'registration' }];
  api.sources.refuses['DELETE /k1'] = [500, { error: 'That could not be done now.' }];
  await open(page);
  await press(side(page), 'Another account');
  await press(form(page), 'Sign in at Cabinet');
  await expect(form(page).getByRole('alert')).toContainText('does not take this application');
  await press(side(page), 'Disconnect ann@bakery.example');
  await press(page.getByRole('dialog', { name: 'Disconnect ann@bakery.example' }), 'Disconnect');
  await expect(side(page).getByRole('listitem').getByRole('alert')).toContainText('That was not done. That could not be done now.');
  api.sources.refuses['GET '] = [503, { error: 'This Agenity cannot keep a sign-in, so nothing can be connected.' }];
  await page.reload();
  await expect(side(page)).toContainText('This Agenity cannot keep a sign-in, so nothing can be connected.');
});

for (const look of ['light', 'dark'] as const) for (const size of WIDTHS) {
  test(`it can be read and used, ${size[0]} wide, ${look}`, async ({ page }, info) => {
    api.sources.connections = [ann(), ann({ id: 'k2', account: 'a-rather-long-name-of-somebody@another-bakery.example', state: 'signed_out' }), ann({ id: 'k3', account: 'bea@bakery.example', places: [], read: undefined })];
    let n = 0;
    const shot = async (name: string) => { await page.mouse.move(1, 1); await page.waitForTimeout(250); await page.screenshot({ path: info.outputPath(`${size[0]}-${look}-${++n}-${name}.png`) }); };
    const fits = async (root: string) => {
      expect(await paleTexts(page, root)).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(size[0]);
      expect(await page.locator(root).evaluate((e) => [...e.querySelectorAll('button:not(header *), a, label:has(input[type=radio])')].map((x) => [x, x.getBoundingClientRect()] as const).filter(([x, b]) => b.height && b.height < 44 && !x.closest('p')).map(([x, b]) => `${x.textContent?.slice(0, 40)}: ${b.height}`)), 'too small to tap').toEqual([]);
    };
    await open(page, { size, look });
    await expect(side(page).getByRole('list', { name: '3 accounts' })).toBeVisible();
    await shot('accounts');
    await fits(size[0] < 960 ? 'dialog[open]' : 'aside.side');
    await press(side(page), 'Another account');
    await form(page).scrollIntoViewIfNeeded();
    await shot('sign-in');
    await fits('[data-testid=source-connect]');
    await press(form(page), 'Use a code instead');
    await expect(form(page).getByTestId('source-code')).toBeVisible();
    await shot('code');
    await fits('[data-testid=source-connect]');
    api.sources.connections = [];
    api.sources.registration.client = '';
    await page.reload();
    await expect(form(page).getByLabel('Application ID')).toBeAttached();
    await form(page).scrollIntoViewIfNeeded();
    await shot('register');
    await fits('[data-testid=source-connect]');
  });
}
