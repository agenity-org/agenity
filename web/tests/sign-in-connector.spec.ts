// What a person sees of the service with which people sign in (docs/adr/0084): the way in, and the connector with "Try it" and "Use it". With a real service
// and the real program it is walked through in sign-in-program.spec.ts.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, tooSmall } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { cameWith, inUse } from './stand-in/sign-in';

let api: StandIn, wrong: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('ann', { team: 'shop' })];
  wrong = [];
  page.on('pageerror', (e) => wrong.push(e.message));
});
test.afterEach(async () => { await api.close(); expect(wrong, 'errors on the page').toEqual([]); });

const is = () => api.of.signIn;
const side = (page: Page, name = 'OpenID Connect') => page.getByRole('complementary', { name }).or(page.getByRole('dialog', { name }));
const signs = (page: Page) => page.getByTestId('signs-in');
async function open(page: Page, { width = 1440, height = 900, theme = 'light', at = 'any-openid-connect' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { if (!sessionStorage.getItem('out')) localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/#/connectors/${at}`);
  await bar(page).waitFor();
}
/** Somebody comes to the page, and is not signed in. */
async function outside(page: Page, to = '') {
  api.auth = 'local';
  await page.goto(`${api.url}/app/${to}`);
  await expect(page.getByRole('heading', { name: 'Welcome' })).toBeVisible();
}
const withService = { name: 'Sign in with Our company' }, folded = { name: 'With the token of this Agenity' };

test('without a service there is the token, as ever', async ({ page }) => {
  await outside(page);
  await expect(page.locator('.login textarea')).toBeVisible();
  await expect(page.getByRole('button')).toHaveText(['Enter']);
});

test('one press leads to the service, and the page that somebody wanted opens when they are back', async ({ page }) => {
  Object.assign(is().about, inUse());
  await outside(page, '#/connectors');
  await expect(page.locator('.login textarea')).toBeHidden();
  await page.getByRole('button', withService).click();
  await expect(bar(page)).toBeVisible();
  expect(new URL(page.url()).hash).toBe('#/connectors');
  expect(page.url(), 'the word is out of the address').not.toContain('signed');
  expect(await page.evaluate(() => localStorage.getItem('chepherd-token'))).toBe(api.token);
});

for (const [word, says] of [
  ['unknown', 'nobody has added you here yet'], ['again', 'began in another browser, or too long ago'], ['refused', 'did not go through'], ['out', 'not in this Agenity any more'], ['other', 'another account of this service'],
  ['away', 'does not answer'], ['something new', 'The log of Agenity says why'],
]) test(`who comes back with "${word}" reads what it means, and is not in`, async ({ page }) => {
  Object.assign(is().about, inUse());
  is().back = word;
  await outside(page);
  await page.getByRole('button', withService).click();
  await expect(page.getByRole('alert')).toContainText(says);
  await expect(page.getByRole('button', withService)).toBeVisible();
  expect(page.url()).not.toContain('signed');
});

for (const [width, height, theme] of [[1440, 900, 'light'], [390, 844, 'dark']] as const) test(`whom nobody has let in yet reads why they cannot begin, and the first steps come when they can, ${width}`, async ({ page }, info) => {
  api.sessions = [];
  api.isNew = true;
  api.waits = 'Nobody here has given you a role yet, so you only read. You can begin or change something as soon as you have one. Ask the person whose Agenity this is.';
  await open(page, { width, height, theme, at: '' });
  await page.goto(`${api.url}/app/`);
  await expect(page.getByRole('heading', { name: 'You cannot begin yet' })).toBeVisible();
  await expect(page.getByText(api.waits)).toBeVisible();
  await expect(page.getByTestId('setup')).toHaveCount(0);
  expect(await paleTexts(page, '#content')).toEqual([]);
  await page.screenshot({ path: info.outputPath(`signin-not-yet-${width}-${theme}.png`) });
  api.waits = '';
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(page.getByTestId('setup')).toContainText('Four short steps.');
  await expect(page.getByRole('heading', { name: 'You cannot begin yet' })).toHaveCount(0);
});

test('the token of this Agenity lets in beside the service', async ({ page }) => {
  Object.assign(is().about, inUse());
  await outside(page);
  await page.getByRole('button', folded).click();
  await page.locator('.login textarea').fill('wrong');
  await page.getByRole('button', { name: 'Enter' }).click();
  await expect(page.getByRole('alert')).toBeVisible();
  await page.locator('.login textarea').fill(api.token);
  await page.getByRole('button', { name: 'Enter' }).click();
  await expect(bar(page)).toBeVisible();
});

test('the first person tries a service in a second tab, reads what came, and then uses it', async ({ page, context }) => {
  await open(page);
  await expect(page.locator('[data-job="sign-in"]').getByText('OpenID Connect'), 'nothing is connected yet').toHaveCount(0);
  await expect(signs(page).getByLabel('The service sends people back to', { exact: true })).toHaveValue(is().about.back);
  await expect(signs(page).getByText('What it gives')).toHaveCount(0);
  await signs(page).getByRole('button', { name: 'Try it' }).click();
  await expect(signs(page)).toContainText('What people read on the button is missing');
  expect(is().told).toEqual([]);

  await signs(page).getByLabel('What people read on the button').fill('Our company');
  await signs(page).getByLabel('Address of the service').fill('https://sign-in.example.com');
  await signs(page).getByLabel('Client ID').fill('agenity');
  const [second] = await Promise.all([context.waitForEvent('page'), signs(page).getByRole('button', { name: 'Try it' }).click()]);
  await expect(second.getByRole('heading', { name: 'Back from the sign-in service' })).toBeVisible();
  await expect(signs(page)).toContainText('Sign in in the other tab.');
  expect(is().told).toEqual([{ try: { connector: 'any-openid-connect', values: { name: 'Our company', address: 'https://sign-in.example.com', client: 'agenity', secret: '' } } }]);
  // While they sign in there, this tab shows nothing of it. Then it does, when somebody looks at it.
  Object.assign(is().about.trial, cameWith({ mail_checked: false }));
  await Promise.all([second.waitForEvent('close'), second.getByRole('button', { name: 'Close this tab' }).click().catch(() => {})]);
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  const came = signs(page).getByTestId('signs-in-came');
  await expect(came).toContainText('Ada Example');
  await expect(came).toContainText('ada@example.com');
  await expect(came).toContainText('the service does not say that it has checked it');
  await expect(came).toContainText('Bakers, Office');
  await expect(came).toContainText('It is in /state/auth.printed');
  await expect(came).toContainText('Whoever is taken out there is out here within 15 minutes. Somebody who uses only a phone is out within 3 days.');
  // Nothing is chosen for them, and each choice says what it means before.
  const may = came.getByRole('radiogroup', { name: 'Who may come in' });
  await expect(may.getByRole('radio', { checked: true })).toHaveCount(0);
  await expect(may).toContainText('Whoever can sign in there comes in.');
  await expect(may).toContainText('with the address that the service has checked');
  const told = is().told.length;
  await signs(page).getByRole('button', { name: 'Use it' }).click();
  await expect(came.getByRole('alert')).toHaveText('Choose first who may come in.');
  expect(is().told).toHaveLength(told);
  await may.getByRole('radio', { name: 'Only whom I add' }).check();
  await expect(came.getByRole('alert')).toHaveCount(0);
  await signs(page).getByRole('button', { name: 'Use it' }).click();
  await expect(signs(page)).toContainText('People sign in here with Our company.');
  expect(is().told.at(-1)).toEqual({ use: { trial: 'trial-1', anybody: false } });
});

test('who may come in can be changed later, and a change that fails shows what still holds', async ({ page }) => {
  Object.assign(is().about, inUse({ renews: false }), { phone: 36 });
  for (const c of api.of.connectors.all) for (const g of c.gives) if (g.signs) g.in_use = c.id === 'any-openid-connect';
  await open(page);
  await expect(signs(page)).toContainText('This service does not let it go on by itself. A phone goes on for 36 hours after the last sign-in.');
  const all = signs(page).getByRole('radio', { name: 'Everybody there' }), known = signs(page).getByRole('radio', { name: 'Only whom I add' });
  await expect(all).toBeChecked();
  await known.check();
  await expect.poll(() => is().told).toEqual([{ anybody: false }]);
  await expect(known).toBeChecked();
  is().no = 'The disk is full.';
  await all.click();
  await expect(signs(page).getByRole('alert')).toHaveText('The disk is full.');
  await expect(known).toBeChecked();
});

test('a yes holds for the service that the page shows, and when it is another one by now, the page shows that', async ({ page }) => {
  Object.assign(is().about, inUse({ anybody: false }));
  for (const c of api.of.connectors.all) for (const g of c.gives) if (g.signs) g.in_use = c.id === 'any-openid-connect';
  await open(page);
  await expect(signs(page)).toContainText('People sign in here with Our company.');
  Object.assign(is().about, { service: 'Another one', stands: 'changed' });
  await signs(page).getByRole('radio', { name: 'Everybody there' }).click();
  await expect(signs(page).getByRole('alert')).toContainText('has changed since this page was opened');
  await expect(signs(page)).toContainText('People sign in here with Another one.');
  await expect(signs(page).getByRole('radio', { name: 'Only whom I add' })).toBeChecked();
  await signs(page).getByRole('button', { name: 'Take it away' }).click();
  const asks = page.getByRole('dialog', { name: 'Take Another one away?' });
  Object.assign(is().about, { service: 'A third one', stands: 'changed again' });
  await page.evaluate(() => window.dispatchEvent(new Event('focus'))); // the page reads it while the question is open
  await expect(signs(page)).toContainText('People sign in here with A third one.');
  await asks.getByRole('button', { name: 'Take it away' }).click();
  await expect(signs(page).getByRole('alert')).toContainText('has changed since this page was opened');
  expect(is().told).toEqual([]);
});

test('the service gets a key to send its users: it is read once, and a new one and the end are asked first', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  Object.assign(is().about, inUse(), { come: { push: true, at: 'http://localhost:8083/scim/v2', hint: 'Give it the ID of the user.' } });
  for (const c of api.of.connectors.all) for (const g of c.gives) if (g.signs) g.in_use = c.id === 'any-openid-connect';
  await open(page);
  const row = signs(page).getByTestId('signs-in-sends'), key = row.getByLabel('Key to enter there', { exact: true }), copied = () => page.evaluate(() => navigator.clipboard.readText());
  await expect(signs(page)).toContainText('Users come over by themselves');
  await expect(row).toHaveText(/^\s*Not yet\. Each one appears when they first sign in\.\s*Make the key\s*$/);
  await row.getByRole('button', { name: 'Make the key' }).click();
  await expect(key).toHaveValue('a-made-up-key-1');
  await expect(row).toContainText('It can be read only now. Keep it like a password: whoever has it says who is in your groups');
  await expect(row).toContainText('Give it the ID of the user.');
  await expect(row).toContainText('The service has sent nobody yet');
  await row.getByRole('button', { name: 'Copy: Key to enter there' }).click();
  await expect.poll(copied).toBe('a-made-up-key-1');
  await row.getByRole('button', { name: 'Copy: Address to enter there' }).click();
  await expect.poll(copied).toBe('http://localhost:8083/scim/v2');
  await row.getByRole('button', { name: 'I have entered it' }).click();
  await expect(key).toHaveCount(0);
  await expect(row.getByLabel('Address to enter there', { exact: true })).toHaveValue('http://localhost:8083/scim/v2');

  Object.assign(is().about.come, { brought: true, heard: '2026-01-02T10:00:00Z' });
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(row).toContainText('Of those who are new, only whom it sends comes in.');
  await row.getByRole('button', { name: 'New key' }).click();
  const another = page.getByRole('dialog', { name: 'Make a new key?' });
  await expect(another).toContainText('Our company sends nobody any more until you have entered the new one there.');
  await another.getByRole('button', { name: 'Cancel' }).click();
  expect(is().told).toEqual(['POST push']);
  await row.getByRole('button', { name: 'New key' }).click();
  await another.getByRole('button', { name: 'New key' }).click();
  await expect(key).toHaveValue('a-made-up-key-2');

  await row.getByRole('button', { name: 'End it' }).click();
  const end = page.getByRole('dialog', { name: 'Let Our company send no users any more?' });
  await expect(end).toContainText('Each new one appears when they first sign in.');
  await end.getByRole('button', { name: 'Cancel' }).click();
  // Once it has sent somebody, only those came in of the new ones whom it sent. The end of its key opens the door to nobody else.
  Object.assign(is().about.come, { brought: true, heard: '2026-01-02T11:00:00Z' });
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(row).toContainText('only whom it sends comes in');
  await expect(signs(page).getByRole('radio', { name: 'Everybody there' })).toBeChecked();
  await row.getByRole('button', { name: 'End it' }).click();
  await expect(end).toContainText('Of those who are new only whom you add comes in, until you open it for everybody there.');
  await end.getByRole('button', { name: 'End it' }).click();
  await expect(row).toHaveText(/^\s*Not yet\./);
  await expect(signs(page).getByRole('radio', { name: 'Only whom I add' })).toBeChecked();
  expect(is().told).toEqual(['POST push', 'POST push', 'DELETE push']);
});

test('"Everybody there" says that whoever comes in needs a role, and where to give one, wherever agents run', async ({ page }) => {
  is().about.trial = { id: 't', connector: 'google-sign-in', service: 'Google', ...cameWith() };
  is().about.beside = true;
  await open(page, { at: 'google-sign-in' });
  const role = 'They begin nothing and see nothing of a project until they have a role. You give one under Users, to one of them or to a whole group of theirs.';
  const risk = 'Agents run on this computer, so give one only to whom you trust with all that is on it.';
  const everybody = signs(page).getByRole('radio', { name: 'Everybody there' });
  await expect(everybody).toHaveAccessibleDescription(new RegExp(`anybody in the world comes in. ${role} ${risk}$`));
  await expect(signs(page).getByRole('radio', { name: 'Only whom I add' })).not.toHaveAccessibleDescription(/this computer|a role/);
  is().about.beside = false;
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(signs(page).getByRole('radiogroup')).not.toContainText('Agents run on this computer');
  await expect(everybody).toHaveAccessibleDescription(new RegExp(`${role}$`));
});

test('a service that cannot send its users gets no key', async ({ page }) => {
  Object.assign(is().about, inUse({ come: {} }));
  for (const c of api.of.connectors.all) for (const g of c.gives) if (g.signs) g.in_use = c.id === 'any-openid-connect';
  await open(page);
  await expect(signs(page)).toContainText('Each one appears when they first sign in.');
  await expect(signs(page).getByTestId('signs-in-sends')).toHaveCount(0);
});

test('at a service for the whole world the choice says so', async ({ page }) => {
  is().about.trial = { id: 't', connector: 'google-sign-in', service: 'Google', ...cameWith() };
  await open(page, { at: 'google-sign-in' });
  await expect(signs(page).getByRole('radio', { checked: true })).toHaveCount(0);
  await expect(signs(page).getByRole('radiogroup')).toContainText('anybody in the world comes in');
});

test('a try that fails says why, and what was typed stays', async ({ page }) => {
  await open(page);
  await signs(page).getByLabel('What people read on the button').fill('Our company');
  await signs(page).getByLabel('Address of the service').fill('https://sign-in.example.com');
  await signs(page).getByLabel('Client ID').fill('agenity');
  is().no = 'Our company has nothing at this address.';
  await signs(page).getByRole('button', { name: 'Try it' }).click();
  await expect(signs(page).getByRole('alert')).toHaveText('Our company has nothing at this address.');
  await expect(signs(page).getByLabel('Client ID')).toHaveValue('agenity');
  is().no = '';
  is().about.trial = { id: 't', connector: 'any-openid-connect', service: 'Our company', done: true, no: 'The service does not know this client.' };
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(signs(page).getByRole('alert')).toHaveText('It did not work: The service does not know this client.');
  await expect(signs(page).getByRole('button', { name: 'Use it' })).toHaveCount(0);
});

test('taking it away names who is out, and who cancels changes nothing', async ({ page }) => {
  Object.assign(is().about, inUse(), { out: ['Ben', 'Cem'] });
  for (const c of api.of.connectors.all) for (const g of c.gives) if (g.signs) g.in_use = c.id === 'any-openid-connect';
  await open(page);
  await expect(page.locator('[data-job="sign-in"]')).toContainText('OpenID Connect');
  await expect(side(page).getByRole('button', { name: 'Take the whole connector away' })).toHaveCount(0);
  const asks = page.getByRole('dialog', { name: 'Take Our company away?' });
  await signs(page).getByRole('button', { name: 'Take it away' }).click();
  await expect(asks).toContainText('Out at once, because they have no other way in: Ben and Cem.');
  await expect(asks).toContainText('The token on the machine always lets you in');
  await asks.getByRole('button', { name: 'Cancel' }).click();
  expect(is().told).toEqual([]);
  await signs(page).getByRole('button', { name: 'Take it away' }).click();
  await asks.getByRole('button', { name: 'Take it away' }).click();
  await expect(signs(page).getByRole('button', { name: 'Try it' })).toBeVisible();
  expect(is().told).toEqual(['taken away']);
});

test('nobody but the first person can change it, and a sign-in that the installation has set only says so', async ({ page }) => {
  is().about = { may_change: false };
  await open(page);
  await expect(signs(page)).toContainText('Only the person whose Agenity this is can say how people sign in.');
  await expect(signs(page).getByRole('button')).toHaveCount(0);
  is().about = { may_change: false, gate: 'sign-in.example.com' };
  await page.reload();
  await expect(signs(page)).toContainText('Your installation has set how people sign in here: sign-in.example.com. It cannot be changed on this page.');
  await expect(signs(page).getByRole('button')).toHaveCount(0);
});

for (const [width, height] of [[1440, 900], [390, 844]] as const) for (const theme of ['light', 'dark']) test(`each state of it can be read and pressed, ${width}, ${theme}`, async ({ page }, info) => {
  await open(page, { width, height, theme });
  const looks = async (name: string, root = '[data-testid="signs-in"]') => {
    expect(await paleTexts(page, root), name).toEqual([]);
    if (width < 600) expect(await tooSmall(page.locator(root)), name).toEqual([]);
    await page.screenshot({ path: info.outputPath(`${name}-${width}-${theme}.png`) });
  };
  await expect(signs(page).getByRole('button', { name: 'Try it' })).toBeVisible();
  await looks('signin-form');
  is().about.beside = true;
  is().about.trial = { id: 't', connector: 'any-openid-connect', service: 'Our company', ...cameWith() };
  await page.evaluate(() => window.dispatchEvent(new Event('focus')));
  await expect(signs(page).getByRole('button', { name: 'Use it' })).toBeVisible();
  await looks('signin-came');
  await signs(page).getByRole('radio', { name: 'Everybody there' }).check();
  await signs(page).getByRole('button', { name: 'Use it' }).click();
  await expect(signs(page).getByRole('button', { name: 'Take it away' })).toBeVisible();
  await looks('signin-used');
  const sends = signs(page).getByTestId('signs-in-sends');
  await sends.getByRole('button', { name: 'Make the key' }).click();
  await sends.getByRole('button', { name: 'I have entered it' }).scrollIntoViewIfNeeded();
  await looks('signin-key');
  await page.evaluate(() => { sessionStorage.setItem('out', 'yes'); localStorage.removeItem('chepherd-token'); });
  api.auth = 'local';
  await page.reload();
  await expect(page.getByRole('button', withService)).toBeVisible();
  await looks('signin-door', '.login');
});
