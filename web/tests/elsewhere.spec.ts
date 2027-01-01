// Documents that lie elsewhere, in the Library (docs/adr/0050, 0086): somebody connects, chooses a folder, is told how it is, and takes it
// away again. First with a stand-in for the daemon, which can be in every state, then the program itself with a stand-in for Microsoft.
import { spawn } from 'node:child_process';
import { chmodSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, tab } from './page';
import { endAll, notBuilt, program, soon } from './program';
import { GITEA, ownGit } from './own-git';
import type { Connection, Place } from './sources-stand-in';
import { agent, standIn, type StandIn } from './stand-in';

const BAKERY = JSON.parse(readFileSync(new URL('./library.json', import.meta.url), 'utf8'));
const NOW = '2027-01-06T09:12:00Z';
const WIDTHS = [[390, 844], [1440, 900]] as const;

let api: StandIn;
let pageErrors: string[];
test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('lead', { team: 'shop', repo_url: BAKERY.library.repo, plan: { goal: 'A bakery' } })];
  api.library.shop = structuredClone(BAKERY);
  api.sources.drives['https://bakery.sharepoint.example/sites/legal'] = [{ id: 'legal', title: 'Contracts' }];
  api.sources.folders = {
    'own/': [{ id: 'f1', title: 'Suppliers', url: 'https://files.example.com/own/f1', holds: 41 }, { id: 'f2', title: 'Private', holds: 1 }],
    'own/f1': [{ id: 'f3', title: 'Flour', url: 'https://files.example.com/own/f3', holds: 0 }],
  };
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const folder = (more: Partial<Place> = {}): Place => ({ id: 'p1', title: 'Suppliers', url: 'https://files.example.com/own/f1', files: 41, unread: 3, ...more });
const ann = (more: Partial<Connection> = {}): Connection => ({ id: 'k1', kind: 'microsoft', account: 'ann@bakery.example', read: '2027-01-06T09:10:00Z', places: [folder()], ...more });
const section = (page: Page) => page.getByTestId('library-elsewhere');
const connect = (page: Page) => page.getByTestId('source-connect');
const choose = (page: Page) => page.getByTestId('source-choose');
const press = (within: { getByRole: Page['getByRole'] }, name: string) => within.getByRole('button', { name, exact: true }).click();

async function open(page: Page, { to = '?project=shop#/library/sources', size = WIDTHS[1] as readonly [number, number], look = 'light' } = {}) {
  await page.setViewportSize({ width: size[0], height: size[1] });
  await page.clock.setFixedTime(NOW);
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, look);
  const there = page.url() === `${api.url}/app/${to}`;
  await page.goto(`${api.url}/app/${to}`);
  if (there) await page.reload();
  await expect(bar(page)).toBeVisible();
  await expect(section(page).getByRole('button', { name: /^Connect/ }).first()).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}

test('somebody signs in at Microsoft in their own browser, comes back to the Library, and chooses a folder', async ({ page }) => {
  let at = '';
  await page.route('https://login.example.com/**', (r) => { at = r.request().url(); return r.fulfill({ contentType: 'text/html', body: 'a page of Microsoft' }); });
  await open(page);
  await expect(section(page)).toContainText('No account is connected.');
  await press(section(page), 'Connect OneDrive or SharePoint');
  await expect(connect(page)).toContainText('reads the folders that you choose, and nothing else');
  await press(connect(page), 'Sign in at Microsoft');
  await expect(page.getByText('a page of Microsoft')).toBeVisible();
  expect(at).toContain('/authorize');
  expect(api.sources.asked).toEqual([{ what: 'POST /sign-in', body: { sites: false, again: '', from: '?project=shop' } }]);

  api.sources.connections = [ann({ read: undefined, places: [] })];
  await page.goto(`${api.url}/app/?project=shop&source=connected#/library/sources`);
  await expect(choose(page).getByRole('heading', { name: 'Choose a folder' }).or(choose(page).getByRole('heading', { name: 'OneDrive' }))).toBeVisible();
  expect(new URL(page.url()).search, 'it says it once').toBe('?project=shop');
  // All that is their own cannot be taken, only a folder of it.
  await expect(choose(page).getByRole('button', { name: /Suppliers/ })).toContainText('41 files and folders');
  await expect(choose(page).getByRole('button', { name: /^Take/ })).toHaveCount(0);
  await choose(page).getByRole('button', { name: /Suppliers/ }).click();
  await choose(page).getByRole('button', { name: /Flour/ }).click();
  await expect(choose(page)).toContainText('There is no folder in it.');
  await expect(choose(page)).toContainText('ann@bakery.example / OneDrive / Suppliers');
  await press(choose(page), 'Back to Suppliers');
  await press(choose(page), 'Take “Suppliers”');
  await expect(choose(page)).toBeHidden();
  expect(api.sources.asked.at(-1)).toEqual({ what: 'POST /k1/places', body: { team: 'shop', drive: 'own', folder: 'f1', title: 'Suppliers', url: 'https://files.example.com/own/f1' } });
  await expect(section(page).getByRole('status')).toHaveText('Suppliers is connected. Its documents come into the Library one after the other.');
  await expect(section(page).getByRole('listitem')).toContainText('Is read for the first time.');
  Object.assign(api.sources.connections[0].places[0], { files: 41, unread: 29 });
  await expect(section(page).getByRole('listitem')).toContainText('Is read for the first time: 12 of 41 so far.');
  // What is read stands there without a hand.
  Object.assign(api.sources.connections[0].places[0], { new: false, files: 41, unread: 3 });
  await expect(section(page).getByRole('listitem')).toContainText('41 documents, 3 of them still to be read');
  await expect(section(page).getByRole('link', { name: 'Open Suppliers at Microsoft' })).toHaveAttribute('href', 'https://files.example.com/own/f1');
});

const ends: Record<string, RegExp> = {
  refused: /you said no\. Nothing is connected/, late: /took too long/, other: /another account than before/, silent: /did not answer/, busy: /too much to do/,
  registration: /does not take this application/, admin: /only an administrator allow this/, 'a word that nobody knows': /did not answer/,
};
for (const [how, says] of Object.entries(ends)) test(`each end of a sign-in is said in words, and once: ${how}`, async ({ page }) => {
  await open(page, { to: `?project=shop&source=${how}#/library/sources` });
  await expect(section(page).getByRole('status')).toHaveText(says);
  await expect(section(page).getByRole('heading', { name: 'Folders elsewhere' })).toBeFocused();
  if (how === 'admin') await expect(section(page).getByRole('status')).toContainText(api.sources.registration.client); // what the administrator has to look for
  await expect(choose(page)).toHaveCount(0);
  await page.reload();
  await expect(section(page).getByRole('button', { name: 'Connect OneDrive or SharePoint' })).toBeVisible();
  await expect(section(page).getByRole('status')).toBeEmpty();
});

test('where the browser cannot come back there is a code, and the page goes on by itself', async ({ page }) => {
  api.sources.registration.browser = false;
  await open(page);
  await press(section(page), 'Connect OneDrive or SharePoint');
  await expect(connect(page).getByRole('button', { name: 'Sign in at Microsoft' })).toHaveCount(0);
  await connect(page).getByText('SharePoint too').click();
  await expect(connect(page)).toContainText('sites that your administrator has opened');
  await press(connect(page), 'Get a code');
  await expect(connect(page).getByTestId('source-code')).toHaveText('KTR4 9QXZ');
  await expect(connect(page)).toContainText('It counts until 13:27.');
  await expect(connect(page)).toContainText('only when you have asked for it yourself');
  await expect(connect(page).getByRole('link', { name: 'Open the page of Microsoft' })).toHaveAttribute('href', 'https://login.example.com/device');
  expect(api.sources.asked.at(-1)!.body).toEqual({ sites: true, again: '' });

  api.sources.code.how = 'late';
  await expect(connect(page).getByRole('alert')).toContainText('took too long', { timeout: 8000 });
  api.sources.code.how = '';
  await press(connect(page), 'Begin again');
  await press(connect(page), 'Get a code');
  await expect(connect(page).getByTestId('source-code')).toBeVisible();
  api.sources.connections = [ann({ sites: true, places: [] })];
  api.sources.code.how = 'connected';
  await expect(choose(page)).toBeVisible({ timeout: 8000 });

  // A library of a site, by any address in it.
  await choose(page).getByLabel('The address of a SharePoint site').fill('https://elsewhere.example/sites/none');
  await press(choose(page), 'Show its libraries');
  await expect(choose(page).getByRole('alert')).toContainText('nothing at this address, or you may not open it');
  await choose(page).getByLabel('The address of a SharePoint site').fill('https://bakery.sharepoint.example/sites/legal');
  await press(choose(page), 'Show its libraries');
  await choose(page).getByRole('button', { name: /^Contracts/ }).click();
  await press(choose(page), 'Take all of “Contracts”');
  await expect(choose(page)).toBeHidden();
  expect(api.sources.asked.at(-1)!.body).toMatchObject({ drive: 'legal', folder: '', title: 'Contracts' });
});

test('who has set up this Agenity makes it known to Microsoft, and nobody else can', async ({ page }) => {
  Object.assign(api.sources.registration, { client: '', tenant: '', may: false });
  await open(page);
  await press(section(page), 'Connect OneDrive or SharePoint');
  await expect(connect(page)).toContainText('The person who has set it up can enter it here, once.');
  await expect(connect(page).getByRole('textbox')).toHaveCount(0);

  api.sources.registration.may = true;
  await open(page);
  await press(section(page), 'Connect OneDrive or SharePoint');
  await expect(connect(page)).toContainText('http://localhost:9090/api/v1/sources/callback');
  await expect(connect(page)).toContainText('Sites.Selected');
  await connect(page).getByText('Every site').click();
  await expect(connect(page)).toContainText('Sites.Read.All');
  expect((await connect(page).innerText()).toLowerCase()).not.toContain('password');
  api.sources.refuses['PUT /registration'] = [422, { error: 'The ID of the application has 32 letters and digits with four dashes between them.', field: 'client' }];
  await connect(page).getByLabel('Application (client) ID').fill('wrong');
  await connect(page).getByLabel('Application (client) ID').press('Enter');
  await expect(connect(page).getByLabel('Application (client) ID')).toHaveAttribute('aria-invalid', 'true');
  await expect(connect(page).getByRole('alert')).toContainText('32 letters and digits');
  api.sources.refuses = {};
  const client = '99999999-2222-3333-4444-555555555555';
  await connect(page).getByLabel('Application (client) ID').fill(client);
  await connect(page).getByLabel('Directory (tenant) ID').fill('bakery.example');
  await press(connect(page), 'Save and go on');
  await expect.poll(() => api.sources.asked.at(-1)).toEqual({ what: 'PUT /registration', body: { client, tenant: 'bakery.example', all: true } });
  await expect(connect(page).getByRole('button', { name: 'Sign in at Microsoft' })).toBeVisible();
});

test('every state of a connection says what it means, and what one can do', async ({ page }) => {
  const states: [string, RegExp, string[]][] = [
    ['signed_out', /wants you to sign in again\. Until then nothing from here is found/, ['Sign in again as ann@bakery.example']],
    ['admin', /An administrator of your organization has to allow this/, ['Sign in again as ann@bakery.example']],
    ['refused', /does not let Agenity in/, ['Sign in again as ann@bakery.example']],
    ['busy', /asks to wait until 13:40\. Then it goes on by itself/, ['Add a folder of ann@bakery.example', 'Look now at what ann@bakery.example has connected']],
    ['silent', /does not answer\. It is asked again by itself/, ['Add a folder of ann@bakery.example']],
    ['registration', /does not know this Agenity any more/, ['Sign in again as ann@bakery.example']],
    ['', /Read .*What changes there changes here by itself/, ['Add a folder of ann@bakery.example']],
  ];
  for (const [state, says, can] of states) {
    api.sources.connections = [ann({ state, until: state === 'busy' ? '2027-01-06T09:40:00Z' : undefined })];
    await open(page);
    const one = page.getByTestId('connection');
    await expect(one, state).toContainText(says);
    for (const name of can) await expect(one.getByRole('button', { name, exact: true }), state).toBeVisible();
    await expect(one.getByRole('button', { name: /^Sign in again/ })).toHaveCount(can.some((c) => c.startsWith('Sign')) ? 1 : 0);
    await expect(one.getByRole('button', { name: /^(Add a folder|Look now)/ })).toHaveCount(can.some((c) => c.startsWith('Sign')) ? 0 : 2); // only what can work
    await expect(one.getByRole('button', { name: 'Disconnect ann@bakery.example' })).toBeVisible();
  }
  // The sign-in again is for the same connection.
  api.sources.connections = [ann({ state: 'signed_out', sites: true })];
  await page.route('https://login.example.com/**', (r) => r.fulfill({ contentType: 'text/html', body: 'a page of Microsoft' }));
  await open(page);
  await press(section(page), 'Sign in again as ann@bakery.example');
  await press(connect(page), 'Sign in at Microsoft');
  await expect.poll(() => api.sources.asked.at(-1)?.body).toEqual({ sites: true, again: 'k1', from: '?project=shop' });
});

test('when much has gone at once nothing goes before the person has answered', async ({ page }) => {
  api.sources.connections = [ann({ places: [folder({ state: 'many', goes: 30, of: 41 }), folder({ id: 'p2', title: 'Rent', state: 'gone' }), folder({ id: 'p3', title: 'All', state: 'too_large' })] })];
  await open(page);
  const [much, away, large] = [0, 1, 2].map((n) => section(page).getByRole('listitem').nth(n));
  await expect(much).toContainText('30 of 41 documents are not there any more. That is much at once, so nothing was taken away yet.');
  await expect(away).toContainText('stays until you say what holds');
  await expect(large).toContainText('Choose folders inside of it');
  await expect(large.getByRole('button', { name: /gone|again/ })).toHaveCount(0);
  await press(much, 'Look again');
  await expect.poll(() => api.sources.asked.at(-1)).toEqual({ what: 'POST /k1/places/p1/answer', body: { gone: false } });
  await press(away, 'It is gone');
  await expect.poll(() => api.sources.asked.at(-1)).toEqual({ what: 'POST /k1/places/p2/answer', body: { gone: true } });
});

const DOCUMENT = { id: 'document:microsoft/own/x1', kind: 'text', title: 'Agreement for flour', url: 'https://files.example.com/own/x1', when: '2027-01-05T09:00:00Z' };
const CLAUSE = { ...DOCUMENT, id: DOCUMENT.id + '#4', head: 'Agreement for flour > 4. Price', text: 'The heliotrope flour costs 41 dirhams.', parts: [{ text: 'The ' }, { text: 'heliotrope', hit: true }, { text: ' flour costs 41 dirhams.' }] };

test('a document is found with its place, opens at the clause, and leads to the file at Microsoft', async ({ page }) => {
  api.sources.connections = [ann()];
  api.library.shop.search.heliotrope = { results: [CLAUSE], read: NOW };
  api.library.shop.open[CLAUSE.id] = { ...DOCUMENT, place: '4', text: '', passages: [{ place: '3', text: '## 3. Delivery\n\nEvery Monday.' }, { place: '4', text: '## 4. Price\n\nThe heliotrope flour costs 41 dirhams.', asked: true }] };
  api.library.shop.search.oleander = { results: [], unknown: [], not_asked: [{ source: 'documents', why: 'The sign-in at Microsoft does not count any more.' }] };
  await open(page);
  await tab(page, 'Files').click();
  await page.getByTestId('library-box').fill('heliotrope');
  await page.getByTestId('library-box').press('Enter');
  await page.getByTestId('library-answer').locator('.text').first().click();
  const sheet = page.getByTestId('library-source');
  await expect(sheet.locator('.place')).toContainText('The heliotrope flour costs 41 dirhams.');
  await expect(sheet.locator('.text')).toContainText('Every Monday.');
  await expect(sheet.getByRole('link', { name: 'Open at Microsoft' })).toHaveAttribute('href', DOCUMENT.url);
  await page.keyboard.press('Escape');
  await page.getByTestId('library-box').fill('oleander');
  await page.getByTestId('library-box').press('Enter');
  await expect(page.getByTestId('library-answer')).toContainText('Not everything was looked through: what you have connected. The sign-in at Microsoft does not count any more.');
});

test('what is taken away is gone here, also out of what the page kept, and the page says what stays at Microsoft', async ({ page }) => {
  api.sources.connections = [ann({ places: [folder(), folder({ id: 'p2', title: 'Rent', files: 1, unread: 0 })], beside: [folder({ id: 'p3', title: 'Awnings', project: 'https://git.example/ann/kiosk', files: 2, unread: 0 })] })];
  api.library.shop.search.heliotrope = { results: [CLAUSE], read: NOW };
  await open(page);
  await tab(page, 'Files').click();
  await page.getByTestId('library-box').fill('heliotrope');
  await page.getByTestId('library-box').press('Enter');
  await expect(page.getByTestId('library-answer')).toContainText('costs 41 dirhams');
  await tab(page, 'Sources').click();
  // A folder of another project stands there by its name, also when that project is gone, and one can take it away here.
  const beside = section(page).getByRole('list', { name: 'What ann@bakery.example has in other projects' });
  await expect(beside.getByRole('listitem')).toContainText('git.example/ann/kiosk');
  await press(beside, 'Take Awnings away');
  await press(beside.getByRole('group', { name: 'Take Awnings away' }), 'Take Awnings away');
  await expect(section(page).getByRole('status')).toHaveText('Awnings is taken away, with 2 documents.');
  await expect(beside).toHaveCount(0);
  expect(api.sources.asked.splice(0).map((a) => a.what)).toEqual(['DELETE /k1/places/p3']);
  api.sources.connections[0].beside = [folder({ id: 'p4', title: 'Signs', project: 'https://git.example/ann/kiosk', files: 9, unread: 0 })];
  // It is asked first, and one can keep it.
  await press(section(page), 'Take Rent away');
  await expect(section(page)).toContainText('1 document goes out of this library. At Microsoft nothing changes.');
  await press(section(page), 'Keep');
  expect(api.sources.asked).toEqual([]);
  await press(section(page), 'Take Rent away');
  await press(section(page).getByRole('group', { name: 'Take Rent away' }), 'Take Rent away');
  await expect(section(page).getByRole('status')).toHaveText('Rent is taken away, with 1 document.');

  api.library.shop.search.heliotrope = { results: [], unknown: ['heliotrope'] };
  await press(section(page), 'Disconnect ann@bakery.example');
  await expect(section(page)).toContainText('deleted here: 50 documents, also in other projects.');
  await press(section(page).getByRole('group', { name: 'Disconnect ann@bakery.example' }), 'Disconnect ann@bakery.example');
  await expect(section(page).getByRole('status')).toContainText('50 documents and the sign-in are deleted here. Microsoft keeps your permission until you remove it there:');
  await expect(section(page).getByRole('link', { name: 'My Apps at Microsoft' })).toHaveAttribute('href', 'https://myapps.microsoft.com');
  await expect(section(page)).toContainText('No account is connected.');
  await page.goBack(); // to the answer, which this browser had kept
  await expect(page.getByTestId('library-answer')).toContainText('heliotrope');
  await expect(page.getByTestId('library-answer')).not.toContainText('costs 41 dirhams');
  await tab(page, 'Sources').click();

  api.sources.connections = [ann()];
  api.sources.kept = false;
  await page.reload();
  await press(section(page), 'Disconnect ann@bakery.example');
  await press(section(page).getByRole('group', { name: 'Disconnect ann@bakery.example' }), 'Disconnect ann@bakery.example');
  await expect(section(page).getByRole('status')).toContainText('the sign-in could not be destroyed. Remove the permission at Microsoft now:');
});

test('folders of a service that a connector brings are chosen with an account of this person', async ({ page }) => {
  api.sources.connections = [ann()];
  api.sources.services = [{ id: 'meadow', connector: 'meadow', name: 'Meadow', account: true }, { id: 'lake/files', connector: 'lake', name: 'Lake', account: false }];
  api.sources.folders['given/'] = [{ id: '/plans/', title: 'plans', holds: -1 }, { id: '/private/', title: 'private', holds: -1 }];
  await open(page);
  await expect(section(page).getByRole('link', { name: 'Give your account for Lake' })).toHaveAttribute('href', /#\/connectors\/lake$/);
  api.sources.refuses['POST /services'] = [502, { error: 'It did not work at the service where the documents lie.', state: 'account' }];
  await press(section(page), 'Connect Meadow');
  await expect(section(page).getByRole('alert')).toHaveText('That was not done. Meadow does not open with an account of yours. Give it under Connectors.');
  api.sources.refuses = {};
  await press(section(page), 'Connect Meadow');
  await expect(choose(page).getByRole('button', { name: 'Take all of “Meadow”' })).toBeVisible();
  await expect(choose(page).getByRole('button', { name: /plans/ })).toHaveText('plans'); // it does not say how much lies in it
  await choose(page).getByRole('button', { name: /plans/ }).click();
  await press(choose(page), 'Take “plans”');
  await expect(choose(page)).toBeHidden();
  expect(api.sources.asked.slice(-2)).toEqual([{ what: 'POST /services', body: { service: 'meadow' } }, { what: 'POST /given/places', body: { team: 'shop', drive: 'given', folder: '/plans/', title: 'plans', url: '' } }]);
  const its = section(page).getByRole('article', { name: 'Meadow' });
  await expect(its.getByRole('listitem')).toContainText('Is read for the first time.');
  await expect(section(page).getByRole('button', { name: 'Connect Meadow', exact: true })).toHaveCount(0);

  // How it is, in words that name this service.
  const c = api.sources.connections[1], places = [folder({ id: 'p7', title: 'plans', url: undefined, unread: 0 })];
  for (const [state, says] of Object.entries({ off: 'Meadow is switched off or not there any more', account: 'Meadow does not open with an account of yours', busy: 'Meadow asks to wait until 13:20.', silent: 'Meadow does not answer.', resting: 'It rests, and nothing from here is found' })) {
    Object.assign(c, { state, until: state === 'busy' ? '2027-01-06T09:20:00Z' : undefined, places });
    await page.reload();
    await expect(its, state).toContainText(says);
    await expect(its, state).not.toContainText('Microsoft');
    await expect(its.getByRole('link'), state).toHaveCount(state === 'off' || state === 'account' ? 1 : 0);
    if (state === 'account') await expect(its.getByRole('link', { name: 'Give your account for Meadow' })).toHaveAttribute('href', /#\/connectors\/meadow$/);
  }
  Object.assign(c, { state: undefined, places: [{ ...places[0], state: 'gone' }] });
  await page.reload();
  await expect(its).toContainText('This folder is not at Meadow any more, or you may not open it any more.');
  await press(its, 'Disconnect Meadow');
  await expect(its).toContainText('What was read is deleted here: 41 documents. At Meadow nothing changes, and your account for it stays under Connectors.');
  await press(its.getByRole('group', { name: 'Disconnect Meadow' }), 'Disconnect Meadow');
  await expect(section(page).getByRole('status')).toHaveText('Disconnected. 41 documents are deleted here.');
  await expect(section(page).getByRole('button', { name: 'Connect Meadow', exact: true })).toBeVisible();
});

test('what holds is said before a folder is chosen: who reads it, and what an agent could do with the sign-in', async ({ page }) => {
  api.sources.contained = false;
  api.sources.connections = [ann({ places: [] })];
  await open(page);
  await expect(section(page)).toContainText('is read only by the people who may open it');
  await press(section(page), 'Connect another Microsoft account');
  await expect(connect(page)).toContainText('an agent could take this sign-in');
  await page.keyboard.press('Escape');
  await press(section(page), 'Add a folder of ann@bakery.example');
  await expect(choose(page)).toContainText('The files, commits, tickets and plans that it writes are read by everybody here.');
  await page.keyboard.press('Escape');
  api.sources.contained = true;
  await page.reload();
  await press(section(page), 'Connect another Microsoft account');
  await expect(connect(page)).toContainText('You sign in at Microsoft');
  await expect(connect(page)).not.toContainText('could take this sign-in');
});

test('where agents are not kept apart and several people are here, a connection rests and says why', async ({ page }) => {
  Object.assign(api.sources, { contained: false, rests: true });
  api.sources.connections = [ann({ state: 'resting' })];
  await page.setViewportSize({ width: 390, height: 844 });
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.goto(`${api.url}/app/?project=shop&source=resting#/library/sources`);
  await expect(section(page).getByRole('status')).toHaveText('Nothing is connected. Several people use this Agenity now, and its agents are not kept apart from it.');
  await expect(section(page)).toContainText('It rests, and nothing from here is found');
  await expect(section(page)).toContainText('No account can be connected here now.');
  for (const name of [/^Connect/, /^Add a folder/, /^Look now/, /^Sign in/]) await expect(section(page).getByRole('button', { name }), String(name)).toHaveCount(0);
  await press(section(page), 'Disconnect ann@bakery.example');
  await press(section(page).getByRole('group', { name: 'Disconnect ann@bakery.example' }), 'Disconnect ann@bakery.example');
  await expect(section(page)).toContainText('No account is connected.');
});

test('what does not work says so where it was pressed', async ({ page }) => {
  api.sources.connections = [ann()];
  api.sources.refuses['DELETE /k1/places/p1'] = [500, { error: 'That could not be done now.' }];
  api.sources.refuses['GET /k1/drives'] = [502, { error: 'Microsoft did not do it.', state: 'silent' }];
  api.sources.refuses['POST /sign-in'] = [502, { error: 'Microsoft did not do it.', state: 'registration' }];
  await open(page);
  await press(section(page), 'Take Suppliers away');
  await press(section(page).getByRole('group', { name: 'Take Suppliers away' }), 'Take Suppliers away');
  await expect(section(page).getByRole('listitem').getByRole('alert')).toContainText('That was not done. That could not be done now.');
  await press(section(page), 'Add a folder of ann@bakery.example');
  await expect(choose(page)).toContainText('Microsoft does not answer.');
  api.sources.refuses = { 'POST /sign-in': api.sources.refuses['POST /sign-in'] };
  await press(choose(page), 'Try again');
  await expect(choose(page).getByRole('button', { name: /Suppliers/ })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(section(page).getByRole('button', { name: 'Add a folder of ann@bakery.example' })).toBeFocused();
  await press(section(page), 'Connect another Microsoft account');
  await press(connect(page), 'Sign in at Microsoft');
  await expect(connect(page).getByRole('alert')).toContainText('does not take this application');
  await page.keyboard.press('Escape');

  // Without an answer the rest of the Library stays.
  api.sources.refuses[`GET `] = [503, { error: 'This Agenity cannot keep a sign-in, so nothing can be connected.' }];
  await page.reload();
  await expect(section(page)).toContainText('This Agenity cannot keep a sign-in, so nothing can be connected.');
  await expect(page.getByTestId('library').getByRole('heading', { name: 'Sources' })).toBeVisible();
});

for (const look of ['light', 'dark'] as const) for (const size of WIDTHS) {
  test(`it can be read and used, ${size[0]} wide, ${look}`, async ({ page }, info) => {
    api.sources.connections = [
      ann({ places: [folder(), folder({ id: 'p2', title: 'Rent and insurance of the shop', state: 'many', goes: 30, of: 41 })], beside: [folder({ id: 'p3', title: 'Awnings', project: 'https://git.example/ann/a-kiosk-with-a-rather-long-name-at-the-harbour', files: 2, unread: 0 })] }),
      ann({ id: 'k2', account: 'a-rather-long-name-of-somebody@another-bakery.example', state: 'signed_out', places: [folder({ id: 'p9', title: 'Contracts', files: 1204, unread: 0 })] }),
      { id: 'k3', kind: 'connector', service: 'meadow', account: 'Meadow', state: 'account', places: [folder({ id: 'p7', title: 'plans', url: undefined, unread: 0 })] },
    ];
    api.sources.services = [{ id: 'meadow', connector: 'meadow', name: 'Meadow', account: false }, { id: 'pond', connector: 'pond', name: 'Pond', account: true }, { id: 'lake', connector: 'lake', name: 'Lake', account: false }];
    let n = 0;
    const shot = async (name: string) => { await page.mouse.move(1, 1); await page.waitForTimeout(250); await page.screenshot({ path: info.outputPath(`${size[0]}-${look}-${++n}-${name}.png`) }); };
    const fits = async (root: string) => {
      expect(await paleTexts(page, root)).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(size[0]);
      expect(await page.locator(root).evaluate((e) => [...e.querySelectorAll('button, a, label:has(input[type=radio])')].map((x) => [x, x.getBoundingClientRect()] as const).filter(([x, b]) => b.height && b.height < 44 && !x.closest('p')).map(([x, b]) => `${x.textContent?.slice(0, 40)}: ${b.height}`)), 'too small to tap').toEqual([]);
    };
    await open(page, { size, look });
    await section(page).evaluate((e) => e.scrollIntoView({ block: 'start' }));
    await shot('connected');
    await fits('[data-testid=library-elsewhere]');
    await section(page).getByRole('button', { name: 'Connect Pond' }).scrollIntoViewIfNeeded();
    await shot('services');
    await press(section(page), 'Disconnect ann@bakery.example');
    await section(page).getByRole('group', { name: 'Disconnect ann@bakery.example' }).scrollIntoViewIfNeeded();
    await shot('sure');
    await fits('[data-testid=library-elsewhere]');
    await press(section(page), 'Keep');
    await press(section(page), 'Add a folder of ann@bakery.example');
    await choose(page).getByRole('button', { name: /Suppliers/ }).click();
    await expect(choose(page).getByRole('button', { name: 'Take “Suppliers”' })).toBeVisible();
    await shot('choose');
    await fits('[data-testid=source-choose]');
    await page.keyboard.press('Escape');
    await press(section(page), 'Connect another Microsoft account');
    await shot('sign-in');
    await fits('[data-testid=source-connect]');
    await press(connect(page), 'Use a code instead');
    await expect(connect(page).getByTestId('source-code')).toBeVisible();
    await shot('code');
    await fits('[data-testid=source-connect]');
    await page.keyboard.press('Escape');
    api.sources.connections = [];
    api.sources.registration.client = '';
    await page.reload();
    await press(section(page), 'Connect OneDrive or SharePoint');
    await expect(connect(page).getByLabel('Application (client) ID')).toBeAttached();
    await shot('register');
    await fits('[data-testid=source-connect]');
  });
}

test.describe('with the real program and a stand-in of Microsoft', () => {
  test.skip(notBuilt, 'the program is not built');
  let bin = '', ends = () => {};
  test.beforeEach(() => { bin = mkdtempSync(join(tmpdir(), 'agenity-elsewhere-')); writeFileSync(join(bin, 'gitea'), GITEA); chmodSync(join(bin, 'gitea'), 0o755); });
  test.afterEach(async () => { ends(); await endAll(); rmSync(bin, { recursive: true, force: true }); });

  for (const size of WIDTHS) test(`the whole way: connect, choose, ask, open, change, gone, ${size[0]} wide`, async ({ page }, info) => {
    test.setTimeout(240_000);
    const at = await microsoft(), a = await program('none', { PATH: `${bin}:${process.env.PATH}`, AGENITY_MICROSOFT_LOGIN: at.login, AGENITY_MICROSOFT_GRAPH: at.graph });
    ends = at.ends;
    await at.goesBackTo(a.port);
    const shop = await ownGit(a, { 'docs/adr/0001-orders.md': '# 0001: Orders close at 18:00\n\nWhy do orders close at 18:00? The oven needs the night for the sourdough.\n' });
    const started = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'mine', agent: 'sovereign-shell', cwd: shop }) });
    expect(started.status, await started.text()).toBe(201);
    let n = 0;
    const shot = async (name: string) => { await page.mouse.move(1, 1); await page.waitForTimeout(300); await page.screenshot({ path: info.outputPath(`${size[0]}-walk-${++n}-${name}.png`) }); };
    const sources = () => tab(page, 'Sources').click();
    const find = async (words: string) => { await tab(page, 'Files').click(); await page.getByTestId('library-box').fill(words); await page.getByTestId('library-box').press('Enter'); };
    const answer = page.getByTestId('library-answer');

    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.setViewportSize({ width: size[0], height: size[1] });
    await page.goto(`http://localhost:${a.port}/app/#/library/sources`);
    await expect(section(page)).toContainText('No account is connected.', soon);
    await section(page).evaluate((e) => e.scrollIntoView({ block: 'start' }));
    await shot('nothing');

    // Once: as whom it comes to Microsoft. Then the sign-in there, and back.
    await press(section(page), 'Connect OneDrive or SharePoint');
    await expect(connect(page)).toContainText(`http://localhost:${a.port}/api/v1/sources/callback`);
    await connect(page).getByLabel('Application (client) ID').fill(at.client);
    await press(connect(page), 'Save and go on');
    await press(connect(page), 'Sign in at Microsoft');
    await expect(page.getByRole('heading', { name: 'This is a stand-in, and not Microsoft' })).toBeVisible(soon);
    await page.getByRole('link', { name: 'nobody' }).click();
    await expect(section(page).getByRole('status')).toContainText('you said no', soon);
    await press(section(page), 'Connect OneDrive or SharePoint');
    await press(connect(page), 'Sign in at Microsoft');
    await page.getByRole('link', { name: 'ann' }).click();
    await expect(choose(page).getByRole('button', { name: /Suppliers/ })).toBeVisible(soon);
    expect(page.url()).not.toMatch(/code=|state=|source=/);
    await choose(page).getByRole('button', { name: /Suppliers/ }).click();
    await shot('choose');
    await press(choose(page), 'Take “Suppliers”');
    await expect(section(page).getByRole('listitem')).toContainText('Suppliers2 documents', soon);
    await shot('read');

    // What lies in the folder is found, and what lies beside it is not.
    await find('What does the heliotrope flour cost?');
    await expect(answer).toContainText('costs 41 dirhams', soon);
    await shot('answer');
    await answer.locator('.text').first().click();
    const sheet = page.getByTestId('library-source');
    await expect(sheet.locator('.place')).toContainText('The heliotrope flour costs 41 dirhams');
    await expect(sheet).toContainText('a notice of ninety days');
    await expect(sheet.getByRole('link', { name: 'Open at Microsoft' })).toHaveAttribute('href', 'https://files.example.com/own/flour');
    await shot('opened');
    await page.keyboard.press('Escape');
    await find('wisteria');
    await expect(answer).toContainText('“wisteria” stands nowhere in this project.');

    // What changes there changes here.
    await at.does('put', 'own', 'flour', 'suppliers', 'Flour agreement.md', '# Agreement for flour\n\n## 4. Price\n\nThe heliotrope flour costs 55 dirhams.\n');
    await sources();
    await press(section(page), 'Look now at what ann@example.com has connected');
    await find('What does the heliotrope flour cost?');
    await expect(async () => { await page.reload(); await expect(answer).toContainText('costs 55 dirhams', { timeout: 2000 }); }).toPass(soon);
    await expect(answer).not.toContainText('41 dirhams');

    // Microsoft does not take the sign-in any more: nothing is found, and the page says why.
    await sources();
    await expect(section(page)).toContainText('What changes there changes here by itself.', soon); // what was asked for before is read
    await at.does('out', 'ann');
    await press(section(page), 'Look now at what ann@example.com has connected');
    await expect(section(page)).toContainText('Microsoft wants you to sign in again.', soon);
    await find('What does the heliotrope flour cost?');
    await expect(answer).toContainText('Not everything was looked through: what you have connected.', soon);
    await expect(answer).not.toContainText('55 dirhams');
    await sources();
    await section(page).evaluate((e) => e.scrollIntoView({ block: 'start' }));
    await shot('signed-out');

    // With a code, and what nobody may read here any more.
    await at.does('out', 'ann', 'back');
    await press(section(page), 'Sign in again as ann@example.com');
    await press(connect(page), 'Use a code instead');
    const code = await connect(page).getByTestId('source-code').innerText();
    await at.does('entered', code, 'ann');
    await expect(section(page).getByRole('status')).toContainText('You are signed in at Microsoft.', soon);
    await find('What does the heliotrope flour cost?');
    await expect(async () => { await page.reload(); await expect(answer).toContainText('costs 55 dirhams', { timeout: 2000 }); }).toPass(soon);

    await sources();
    await press(section(page), 'Disconnect ann@example.com');
    await press(section(page).getByRole('group', { name: 'Disconnect ann@example.com' }), 'Disconnect ann@example.com');
    await expect(section(page).getByRole('status')).toContainText('2 documents and the sign-in are deleted here.', soon);
    await find('What does the heliotrope flour cost?');
    await expect(answer).toContainText('I find nothing about this', soon);
    await expect(answer).toContainText('“heliotrope”');
    await shot('taken-away');
    expect(a.said).not.toMatch(/heliotrope|Suppliers|Flour agreement|ann@example|eyJ|renewal-/); // its log has no name and no key
  });
});

/** The stand-in of Microsoft that the tests of the daemon use, as a program. */
async function microsoft() {
  const root = fileURLToPath(new URL('../..', import.meta.url));
  const runs = spawn('go', ['run', './internal/sources/microsoft/standin/serve'], { cwd: root, stdio: ['ignore', 'pipe', 'pipe'], detached: true });
  let said = '';
  const first = await new Promise<string>((done, no) => { runs.stdout.on('data', (d) => { said += d; if (said.includes('\n')) done(said.split('\n')[0]); }); runs.stderr.on('data', (d) => { said += d; }); runs.on('exit', () => no(new Error(said))); });
  const is = JSON.parse(first) as { url: string; login: string; graph: string; client: string };
  const does = async (what: string, ...of: string[]) => { const r = await fetch(`${is.url}/does`, { method: 'POST', body: JSON.stringify({ do: what, of }) }); expect(r.status, await r.text()).toBe(200); };
  return { ...is, does, goesBackTo: (port: number) => does('back', `http://localhost:${port}/api/v1/sources/callback`), ends: () => { try { process.kill(-runs.pid!); } catch {} } };
}
