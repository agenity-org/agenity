// The services of the page Connectors (docs/adr/0077), and what a person does with one: connect, try, switch, bring, take away. The list of jobs is in places.spec.ts.
// What a file may hold and what a provider gets is proven in the daemon; here stands what a person sees of it. That a made-up provider does its work is
// in connectors-program.spec.ts.
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { expect, test, type Locator, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, job, opensJob, place, tooSmall } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { brings } from './stand-in/connectors';

let api: StandIn, wrong: string[], folder: string;
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('ann', { team: 'shop' })];
  api.claude = [{ id: 'c1', label: 'Work', plan: 'Max', five_hours: { used: 34 }, week: { used: 61 }, agents: ['ann'] }, { id: 'c2', label: 'Home', ended: true }, { id: 'c3', label: 'Third' }, { id: 'c4', label: 'Fourth' }];
  api.owners = { c3: 'Bob' };
  wrong = [];
  page.on('pageerror', (e) => wrong.push(e.message));
  folder = mkdtempSync(join(tmpdir(), 'agenity-connector-'));
});
test.afterEach(async () => {
  await api.close();
  rmSync(folder, { recursive: true, force: true });
  expect(wrong, 'errors on the page').toEqual([]);
});
async function open(page: Page, to = '#/connectors', { width = 1440, height = 900, theme = 'light' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await bar(page).waitFor();
}
const side = (page: Page, name: string) => page.getByRole('complementary', { name }).or(page.getByRole('dialog', { name }));
const JOBS: Record<string, string> = { models: 'Models', code: 'Code', place: 'Agents run on', voice: 'Voice', 'sign-in': 'Sign-in', documents: 'Documents', tools: 'Tools' };
/** What the sheet of a job has of a service. */
const tile = (page: Page, of: string, name: string) => side(page, JOBS[of]).getByRole('link', { name: new RegExp(`^${name}`) });
/** A folder on the computer of the person, as its author has it: with what Git keeps beside it. */
function onTheComputer(id: string) {
  const at = join(folder, id);
  mkdirSync(join(at, '.git'), { recursive: true });
  writeFileSync(join(at, 'connector.yaml'), `version: agenity.org/v1\nkind: connector\nid: ${id}\n`);
  writeFileSync(join(at, '.git', 'HEAD'), 'ref: refs/heads/main\n');
  return at;
}

test('a job opens beside the list, with the services that do it and their accounts', async ({ page }) => {
  await open(page, '#/');
  await place(page, 'Connectors').click();
  await expect(job(page, 'models')).toContainText('Anthropic');
  await expect(job(page, 'models')).toContainText('4 accounts');
  await expect(job(page, 'models')).toContainText('One sign-in has ended.');
  await opensJob(page, 'models');
  const claude = tile(page, 'models', 'Anthropic');
  await expect(claude).toContainText('4 accounts');
  await expect(claude).toContainText('Work');
  await expect(claude.getByRole('meter', { name: 'How full Work is' })).toHaveAttribute('aria-valuetext', '61 %');
  await expect(claude).toContainText('Sign in again');
  await expect(claude).toContainText('and 1 more');
  await expect(tile(page, 'models', 'OpenRouter'), 'what nobody has connected stands under "Connect another"').toHaveCount(0);
  await expect(side(page, 'Models').getByRole('link', { name: 'Who thinks with which model' })).toHaveAttribute('href', '#/rules/roles');
  await opensJob(page, 'code');
  await expect(tile(page, 'code', 'GitHub')).toContainText('1 account');
  await expect(tile(page, 'code', 'The built-in Git server')).toHaveAttribute('href', '#/connectors/embedded');
  await opensJob(page, 'voice');
  await expect(side(page, 'Voice').getByRole('link', { name: 'Voice on this device' })).toHaveAttribute('href', '#/me/voice');
  await opensJob(page, 'documents');
  await expect(tile(page, 'documents', 'Files of a project')).toHaveAttribute('href', '#/library/sources');
});

test('a person connects an account with a key, a wrong one is refused, and another one gets a name', async ({ page }) => {
  await open(page);
  await opensJob(page, 'models');
  await side(page, 'Models').getByRole('link', { name: 'Connect another' }).click();
  await side(page, 'Add to Models').getByRole('link', { name: /^OpenRouter/ }).click();
  await expect(page).toHaveURL(/#\/connectors\/openrouter$/);
  const one = side(page, 'OpenRouter');
  await expect(one.getByTestId('connector-state')).toHaveText('not connected');
  await one.getByRole('button', { name: 'Connect', exact: true }).click();
  await expect(one.getByText(/is missing\./)).toBeVisible();
  const key = one.locator('input[type=password]');
  await key.fill('wrong');
  await key.press('Enter');
  await expect(one.getByRole('alert')).toHaveText('the key was refused');
  await key.fill('good');
  await key.press('Enter');
  await expect(one.getByTestId('connector-state')).toHaveText('connected');
  await expect(one.getByRole('button', { name: 'Another account' }), 'the keyboard goes on there').toBeFocused();
  await expect(job(page, 'models')).toContainText('Anthropic, OpenRouter');
  await expect(job(page, 'models')).toContainText('5 accounts');
  await page.keyboard.press('Enter');
  await one.locator('input[type=password]').fill('good');
  await one.getByLabel('A name for it').fill('Second');
  await one.getByRole('button', { name: 'Connect', exact: true }).click();
  await expect(one.getByRole('listitem').filter({ hasText: 'Second' })).toBeVisible();
  await one.getByRole('button', { name: 'Remove Second' }).click();
  await one.getByRole('button', { name: 'Yes, remove Second' }).click();
  await expect.poll(() => api.calls.filter((c) => c.startsWith('DELETE /api/v1/vault/'))).toHaveLength(1);
});

for (const width of [1440, 390]) test(`what is done with an account stands in its row, ${width} wide`, async ({ page }, info) => {
  api.of.connectors.all.push(brings('dale', 'Dale', 'tools'));
  api.vault.push({ id: 'k1', label: 'Dale account', provider: 'dale.account' });
  await open(page, '#/connectors/dale', { width });
  // Both are read at one moment: on a phone the panel may still be on its way up.
  const one = side(page, 'Dale'), apart = async (a: Locator, b: Locator) => a.evaluate((it, other) => {
    const middle = (el: Element) => { const at = el.getBoundingClientRect(); return at.y + at.height / 2; };
    return Math.abs(middle(it) - middle(other!));
  }, await b.elementHandle());
  const removes = one.getByRole('button', { name: 'Remove Dale account' }), adds = one.getByRole('button', { name: 'Another account' });
  await expect(removes).toBeVisible();
  expect(await apart(removes, one.getByText('Dale account', { exact: true }))).toBeLessThan(4);
  expect(await apart(adds, one.getByRole('heading', { name: '1 account' }))).toBeLessThan(4);
  expect(await tooSmall(one, 'button')).toEqual([]);
  await page.screenshot({ path: info.outputPath(`used-account-${width}.png`) });
  await removes.click();
  await expect(one.getByRole('button', { name: 'Yes, remove Dale account' })).toBeFocused();
  await one.getByRole('button', { name: 'Keep it' }).click();
  await expect(removes).toBeFocused();
});

test('one that is connected with a yes in the browser says where, and is there as soon as the yes is', async ({ page }) => {
  api.of.connectors.all.push(brings('dale', 'Dale', 'voice', { origin: 'built-in', asks: [{ id: 'dale.account', name: 'Dale account', with: 'browser' }] }));
  await open(page, '#/connectors/dale');
  const one = side(page, 'Dale');
  await one.getByRole('button', { name: 'Sign in there' }).click();
  await expect(one.getByRole('link', { name: 'Open dale.example.com' })).toHaveAttribute('href', 'https://dale.example.com/yes');
  await expect(one).toContainText('ABCD-1234');
  delete api.of.connectors.all.at(-1).asks[0].waiting;
  api.vault.push({ id: 'k1', label: 'Ada at Dale', provider: 'dale.account' });
  await expect(one.getByRole('listitem').filter({ hasText: 'Ada at Dale' })).toBeVisible();
});

// A sign-in at a service with tools is for everybody (docs/adr/0090), one for documents is each person's own.
const signsIn = (kind: string, for_all: boolean) => brings('lake', 'Lake', kind, { asks: [{ id: 'lake.account', name: 'Lake', with: 'sign-in-there', for_all }] });
const bobs = { id: 'k-bob', label: 'Lake', provider: 'lake.account', there: 'login.lake.example.com', for_all: true };

for (const [width, height, theme] of [[1440, 900, 'light'], [1440, 900, 'dark'], [390, 844, 'light'], [390, 844, 'dark']] as const) {
  test(`who may not change this Agenity reads whose sign-in the agents use, and who can sign in there, ${width} ${theme}`, async ({ page }, info) => {
    api.of.connectors.all.push(signsIn('tools', true));
    api.of.connectors.change = false;
    api.vault = [bobs, { ...bobs, id: 'k-ada', label: 'Lake 2', for_all: false, ended: true }];
    api.owners['k-bob'] = 'Bob';
    await open(page, '#/connectors/lake', { width, height, theme });
    const one = side(page, 'Lake');
    await expect(one.getByRole('listitem').filter({ hasText: 'Bob' })).toContainText('agents use it');
    await expect(one.getByText('agents use it'), 'one of them is used').toHaveCount(1);
    await expect(one.getByTestId('who-signs-in')).toHaveText('Only who may change this Agenity can connect an account here, one for everybody.');
    await expect(one.getByRole('button', { name: /sign in/i }), 'also not at her own, which has ended').toHaveCount(0);
    await expect(one.getByTestId('signs-in-there')).toHaveCount(0);
    await one.getByTestId('who-signs-in').scrollIntoViewIfNeeded();
    expect(await paleTexts(page, width < 720 ? '[role=dialog], dialog' : '#content')).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
    await page.screenshot({ path: info.outputPath(`there-who-${width}-${theme}.png`) });
  });
}

test('who may change this Agenity signs in there and reads that the agents use it in their name', async ({ page }, info) => {
  api.of.connectors.all.push(signsIn('tools', true));
  await open(page, '#/connectors/lake');
  const one = side(page, 'Lake');
  await one.getByRole('button', { name: 'Connect an account' }).click();
  await expect(one.getByTestId('signs-in-there')).toContainText('Agents use it in your name then, in each project where it is used, whoever gives them work.');
  await expect(one.getByRole('button', { name: 'Sign in at login.lake.example.com' })).toBeVisible();
  await expect(one.getByTestId('who-signs-in')).toHaveCount(0);
  await page.screenshot({ path: info.outputPath('there-may.png') });
  api.vault = [bobs];
  await page.reload();
  await expect(one.getByRole('listitem').filter({ hasText: 'signed in at login.lake.example.com' })).toContainText('agents use it in your name');
});

test('everybody signs in for documents, which each person reads with an account of their own', async ({ page }) => {
  api.of.connectors.all.push(signsIn('documents', false));
  api.of.connectors.change = false;
  await open(page, '#/connectors/lake');
  const one = side(page, 'Lake');
  await one.getByRole('button', { name: 'Connect an account' }).click();
  await expect(one.getByTestId('signs-in-there')).toContainText('It is used in your name then.');
  await expect(one.getByRole('button', { name: 'Sign in at login.lake.example.com' })).toBeVisible();
  await expect(one.getByTestId('who-signs-in')).toHaveCount(0);
});

test('a connector with more than one kind of account has one list of them, and asks which one comes next', async ({ page }) => {
  api.providers = [{ id: 'g1', kind: 'github', display_name: 'ada at github.com', repo_url: 'https://github.com' }] as any;
  api.vault = [{ id: 'k1', label: 'For Copilot', provider: 'github-pat' }] as any;
  await open(page, '#/connectors/github');
  const one = side(page, 'GitHub'), list = one.getByRole('list', { name: '2 accounts' }).getByRole('listitem');
  await expect(list).toHaveCount(2);
  await expect(list.nth(0)).toContainText(/ada at github\.com\s*Code, GitHub/);
  await expect(list.nth(1)).toContainText(/For Copilot\s*Models: A token of GitHub/);
  await expect(one.getByRole('heading', { name: /account/ })).toHaveCount(1);
  await expect(one.getByRole('button', { name: /account/i })).toHaveText(['Another account']);
  await one.getByRole('button', { name: 'Another account' }).click();
  const which = one.getByRole('group', { name: 'What do you want to connect?' });
  await expect(which.getByRole('button')).toHaveText(['Code', 'Models: GitHub Copilot sign-in', 'Models: A token of GitHub', 'Cancel']);
  await which.getByRole('button', { name: 'Code' }).click();
  await expect(one.getByRole('button', { name: 'Go to GitHub' })).toBeVisible();
  await expect(one.getByRole('button', { name: 'Another account' })).toHaveCount(0);
  await one.getByRole('button', { name: 'Cancel' }).click();
  await expect(one.getByRole('button', { name: 'Another account' })).toBeFocused();
  await expect(one.getByRole('button', { name: 'Go to GitHub' })).toHaveCount(0);
});

test('what costs per use says so, and a sheet beside the page moves nothing', async ({ page }) => {
  await open(page);
  const tops = () => page.getByTestId('jobs').getByRole('listitem').evaluateAll((all) => all.map((one) => Math.round(one.getBoundingClientRect().top)));
  await expect(job(page, 'models')).toContainText('4 accounts');
  const before = await tops();
  await opensJob(page, 'models');
  await tile(page, 'models', 'Anthropic').click();
  const one = side(page, 'Anthropic');
  await expect(one.getByText('Models that cost per use', { exact: true })).toBeVisible();
  await expect(one.getByText('Models: Claude subscription')).toBeVisible();
  await expect(one.getByText('The maker of Claude: your subscription, or models that cost per use.')).toBeVisible();
  expect(await tops()).toEqual(before);
  await one.getByRole('button', { name: 'Another account' }).click();
  await expect(one.getByRole('group', { name: 'What do you want to connect?' }).getByRole('button')).toHaveText(['Claude subscription', 'Models that cost per use', 'Cancel']);
});

test('an account of somebody else has no cross, and one whose sign-in has ended begins it again', async ({ page }) => {
  await open(page, '#/connectors/anthropic');
  const one = side(page, 'Anthropic');
  await expect(one.getByRole('listitem').filter({ hasText: 'Third' })).toContainText('of Bob');
  await expect(one.getByRole('button', { name: 'Remove Third' })).toHaveCount(0);
  await expect(one.getByRole('button', { name: 'Sign in to Home again' })).toBeVisible();
});

test('a connector that has changed since the page was opened is read once more before an account goes there', async ({ page }) => {
  const field = (id: string) => ({ id, name: 'Address' }), key = { id: 'key', name: 'Key', secret: true };
  const dale = brings('dale', 'Dale', 'voice', { stands: 'one', values: { address: 'https://api.dale.example.com' } });
  Object.assign(dale.asks[0], { to: ['api.dale.example.com'], fields: [field('address'), { id: 'room', name: 'Room', optional: true }, key] });
  api.of.connectors.all.push(dale);
  await open(page, '#/connectors/dale');
  const one = side(page, 'Dale'), connects = one.getByRole('button', { name: 'Connect', exact: true });
  await one.getByRole('button', { name: 'Connect an account' }).click();
  await expect(one.getByLabel('Address')).toHaveValue('https://api.dale.example.com');
  await one.getByLabel('Room').fill('mine');
  await one.getByLabel('Key').fill('good');

  Object.assign(api.of.connectors.all.find((c: any) => c.id === 'dale'), { stands: 'two', values: { address: 'https://new.dale.example.com', room: 'theirs' } });
  Object.assign(api.of.connectors.all.find((c: any) => c.id === 'dale').asks[0], { to: ['new.dale.example.com'] });
  await connects.click();
  await expect(one.getByRole('alert')).toHaveText('Dale has changed since this page was opened. Look at it once more, then connect the account.');
  expect(api.vault.filter((v: any) => v.provider === 'dale.account')).toHaveLength(0);
  await expect(one.getByTestId('account-goes')).toHaveText('It is used at new.dale.example.com, and nowhere else.');
  await expect(one.getByLabel('Address'), 'nobody has touched it').toHaveValue('https://new.dale.example.com');
  await expect(one.getByLabel('Room'), 'this was typed').toHaveValue('mine');
  await expect(one.getByLabel('Key')).toHaveValue('good');
  await connects.click();
  await expect(one.getByTestId('connector-state')).toHaveText('connected');
  expect(api.of.connectors.told.at(-1)).toMatchObject({ stands: 'two', to: ['new.dale.example.com'], values: { address: 'https://new.dale.example.com', room: 'mine', key: 'good' } });
});

test('an account is used only where its person gave it: they read the address, and say yes when it is another one', async ({ page }) => {
  const dale = brings('dale', 'Dale', 'voice');
  dale.asks[0].to = ['api.dale.example.com'];
  api.of.connectors.all.push(dale);
  await open(page, '#/connectors/dale');
  const one = side(page, 'Dale'), row = (name: string) => one.getByRole('listitem').filter({ hasText: name });
  await one.getByRole('button', { name: 'Connect an account' }).click();
  await expect(one.getByTestId('account-goes')).toHaveText('It is used at api.dale.example.com, and nowhere else.');
  await one.getByLabel('Key').fill('good');
  await one.getByRole('button', { name: 'Connect', exact: true }).click();
  await expect(one.getByTestId('connector-state')).toHaveText('connected');
  expect(api.of.connectors.told.at(-1), 'and the daemon hears which address stood there').toMatchObject({ account: 'dale', to: ['api.dale.example.com'] });

  Object.assign(api.vault.at(-1)!, { label: 'Mine', rests: ['new.dale.example.com'] });
  api.vault.push({ id: 'k-bob', label: 'Second', provider: 'dale.account', rests: ['new.dale.example.com'] });
  api.owners['k-bob'] = 'Bob';
  await page.reload();
  await expect(one.getByTestId('connector-state')).toHaveText('waits for a yes');
  await expect(job(page, 'voice')).toContainText('2 accounts wait for a yes.');
  await expect(row('Second')).toContainText('Dale goes to new.dale.example.com now. This account is not used before Bob says yes to that.');
  await expect(row('Second').getByRole('button')).toHaveCount(0);
  await row('Mine').getByRole('button', { name: 'Use Mine at new.dale.example.com' }).click();
  await expect(row('Mine')).not.toContainText('is not used');
  await expect(one.getByTestId('connector-state')).toHaveText('connected');
  expect(api.of.connectors.told.at(-1)).toMatchObject({ account: api.vault.find((v: any) => v.label === 'Mine')!.id, to: ['new.dale.example.com'] });
  await expect(row('Second'), 'that of somebody else goes on waiting').toContainText('is not used');

  // Another program at the same address is another one too. What the daemon writes for it is no address, and no person reads it.
  const it = { to: ['api.dale.example.com', 'program:5f2c'] };
  Object.assign(api.of.connectors.all.find((c: any) => c.id === 'dale').asks[0], it);
  for (const a of api.vault.filter((v: any) => v.provider === 'dale.account')) a.rests = ['program:5f2c'];
  await page.reload();
  await expect(row('Second')).toContainText('The program of Dale is another one now. This account is not used before Bob says yes to that.');
  await expect(one).not.toContainText('5f2c');
  await one.getByRole('button', { name: 'Another account' }).click();
  await expect(one.getByTestId('account-goes')).toHaveText('It is used at api.dale.example.com, and nowhere else.');
  await one.getByRole('button', { name: 'Cancel' }).click();
  await row('Mine').getByRole('button', { name: 'Use Mine with the new program' }).click();
  await expect(row('Mine')).not.toContainText('is not used');
  expect(api.of.connectors.told.at(-1), 'and the daemon gets back what it has said').toMatchObject({ to: ['program:5f2c'] });
});

// Three made-up providers, each only a folder with a file: what they are is read, tried and then said yes to.
for (const [id, name, of, called] of [['dale', 'Dale', 'voice', 'Voice'], ['fell', 'Fell', 'place', 'Places for agents'], ['gill', 'Gill', 'sign-in', 'Sign-in']] as const) {
  test(`a person brings a provider of their own from a folder: ${called}`, async ({ page }) => {
    api.of.connectors.folders[id] = brings(id, name, of);
    await open(page);
    await page.getByRole('link', { name: 'Add a connector' }).click();
    await side(page, 'Add a connector').getByRole('link', { name: /^Your own/ }).click();
    const own = side(page, 'Your own connector');
    await own.getByRole('radio', { name: 'Folder', exact: true }).click();
    await expect(own.getByRole('button', { name: 'Read it' })).toBeDisabled();
    await own.getByLabel('Folder on this computer').setInputFiles(onTheComputer(id));
    await own.getByRole('button', { name: 'Read it' }).click();
    await expect(own.getByTestId('own-gives')).toContainText(called);
    await expect(own.getByTestId('own-talks'), 'what it may reach stands there before the yes').toHaveText(`api.${id}.example.com`);
    expect(api.of.connectors.told, 'nothing is done yet').toEqual([]);
    await expect(own.getByRole('button', { name: 'Add it' }), 'first it is tried').toHaveCount(0);

    await own.getByRole('button', { name: 'Try it' }).click();
    await expect(own.getByText('Key is missing.')).toBeVisible();
    await own.getByLabel('Key').fill('wrong');
    await own.getByRole('button', { name: 'Try it' }).click();
    await expect(own.getByTestId('own-gives')).toContainText(`${called} does not work${name} does not know this key.`);
    await expect(own.getByRole('link', { name: 'Solve it' })).toHaveAttribute('href', `https://${id}.example.com/keys`);
    await expect(own.getByRole('button', { name: 'Add it anyway' })).toBeVisible();
    await own.getByLabel('Key').fill('good');
    await own.getByRole('button', { name: 'Try it' }).click();
    await expect(own.getByTestId('own-gives')).toContainText(`${called} works`);
    await own.getByRole('button', { name: 'Add it', exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`#/connectors/${id}$`));
    await expect(side(page, name).getByTestId('connector-state')).toHaveText('connected');
    await expect(page.getByText(`${name} is added.`)).toHaveCount(1);
    await opensJob(page, of);
    await expect(tile(page, of, name)).toContainText('1 account');
  });
}

// What the page writes for a service at an address is the file that its author would write.
for (const [kind, name, id, key] of [
  ['tools', 'Our "tools": a, b', 'our-tools-a-b', '{id: key, name: "Key", hint: "Leave it empty when the service asks for none.", secret: true, optional: true}'],
  ['documents', 'Ärchiv', 'archiv', '{id: key, name: "Name and password", hint: "As name:password, or a token alone. Leave it empty when everybody may read there.", secret: true, optional: true}'],
  ['events', '工具', 'service-ijpg3b', '{id: key, name: "Secret", hint: "Make one up. Each call is signed with it, so the service knows that it comes from here.", secret: true}'],
] as const) test(`a person connects a service by its address alone: ${kind}`, async ({ page }) => {
  api.of.connectors.folders[id] = brings(id, name, kind);
  await open(page, '#/connectors/own');
  const own = side(page, 'Your own connector'), sent = page.waitForRequest((r) => r.url().endsWith('/connectors/read'));
  await own.getByLabel('What does it give?').selectOption(kind);
  await own.getByLabel('Name', { exact: true }).fill(` ${name} `);
  await expect(own.getByRole('button', { name: 'Go on' })).toBeDisabled();
  await own.getByLabel('Its address').fill('https://dale.example.com/here');
  await page.keyboard.press('Enter');
  const file = Buffer.from((await sent).postDataJSON().files['connector.yaml'], 'base64').toString();
  expect(file.split('\n').slice(0, 4)).toEqual(['version: agenity.org/v1', 'kind: connector', `id: ${id}`, `name: ${JSON.stringify(name)}`]);
  expect(file).toContain(`  - {kind: ${kind}, address: "https://dale.example.com/here"}`);
  expect(file).toContain(`      - ${key}`);
  await expect(own.getByTestId('own-gives')).toBeVisible();
});

test('what works without an account says so, and takes one all the same', async ({ page }) => {
  const asks = (optional: boolean) => [{ id: 'dale.account', name: 'Dale account', with: 'fields', fields: [{ id: 'key', name: 'Key', secret: true, optional }] }];
  const dale = brings('dale', 'Dale', 'tools', { asks: asks(true) }), fell = brings('fell', 'Fell', 'tools', { asks: asks(false) });
  api.of.connectors.all.push(dale, fell);
  await open(page, '#/connectors/job/tools');
  await expect(tile(page, 'tools', 'Dale')).toContainText('no account needed');
  await expect(tile(page, 'tools', 'Fell')).toContainText('not connected');
  await tile(page, 'tools', 'Dale').click();
  await expect(side(page, 'Dale').getByTestId('connector-state')).toHaveText('connected');
  await expect(side(page, 'Dale').getByRole('heading', { name: 'It works without an account' })).toBeVisible();
  await expect(side(page, 'Dale').getByRole('button', { name: 'Connect an account' })).toBeVisible();
  await side(page, 'Dale').getByRole('button', { name: 'Close' }).click();
  await opensJob(page, 'tools');
  await tile(page, 'tools', 'Fell').click();
  await expect(side(page, 'Fell').getByTestId('connector-state')).toHaveText('not connected');
  await expect(side(page, 'Fell').getByRole('heading', { name: '0 accounts' })).toBeVisible();
});

// A Git service that Agenity has never heard of (docs/adr/0087): what its folder says is all that the page knows of it. That a project there goes the whole
// way is proven with the daemon in cmd/git_service_linux_test.go.
test('a person brings a Git service of their own, and it is connected as any other', async ({ page }) => {
  const at = 'https://git.dale.example.com';
  api.of.connectors.folders.dale = brings('dale', 'Dale', 'code', {
    gives: [{ kind: 'code', id: 'dale', name: 'Dale', about: '', form: 'dale', ask: 'dale.account', on: true }], does: ['Whoever connects an account of Dale reads: Choose “all” there.'],
    service: { kind: 'dale', name: 'Dale', address: at, page: '/keys/new', help: 'Choose “all” there.', program: 'A program of its own speaks for it.', goes: ['collects.example.com', 'git.dale.example.com'], stands: 'the first' },
  });
  await open(page);
  await page.getByRole('link', { name: 'Add a connector' }).click();
  await side(page, 'Add a connector').getByRole('link', { name: /^Your own/ }).click();
  const own = side(page, 'Your own connector');
  await own.getByRole('radio', { name: 'Folder', exact: true }).click();
  await own.getByLabel('Folder on this computer').setInputFiles(onTheComputer('dale'));
  await own.getByRole('button', { name: 'Read it' }).click();
  await expect(own.getByTestId('own-gives')).toContainText('Code');
  await own.getByLabel('Key').fill('good');
  await own.getByRole('button', { name: 'Try it' }).click();
  await own.getByRole('button', { name: 'Add it', exact: true }).click();
  const one = side(page, 'Dale'), form = one.locator('.git-account');
  await expect(one.getByTestId('connector-state')).toHaveText('connected');
  await expect(one.getByRole('listitem').filter({ hasText: 'ada at git.dale.example.com' }).first()).toBeVisible();

  // Another account there: where its token is made and what to choose says the service, and there is no other server to type.
  await one.getByRole('button', { name: 'Another account' }).click();
  await expect(form.getByRole('heading')).toHaveText('Connect Dale');
  await expect(form.getByRole('link', { name: 'Make a token on git.dale.example.com' })).toHaveAttribute('href', `${at}/keys/new`);
  await expect(form).toContainText('and paste it here. Choose “all” there.');
  await expect(form.getByRole('textbox')).toHaveCount(1);
  await expect(form.getByRole('button', { name: 'With a few clicks' })).toHaveCount(0);

  // They read where the token goes, and their yes is for that: when the program is another one by now, it goes nowhere.
  await expect(form.getByTestId('account-goes')).toHaveText('A program of its own speaks for it. It is used at collects.example.com and git.dale.example.com, and nowhere else.');
  api.services.find((s) => s.kind === 'dale').stands = 'the second';
  api.services.find((s) => s.kind === 'dale').goes = ['git.dale.example.com', 'new.example.com'];
  await form.getByLabel('Token').fill('good of bob');
  await form.getByRole('button', { name: 'Save + Connect' }).click();
  await expect(form.getByRole('alert')).toHaveText('Dale has changed since this page was opened. Look at it once more, then connect the account.');
  await expect(form.getByTestId('account-goes')).toContainText('It is used at git.dale.example.com and new.example.com, and nowhere else.');
  await form.getByRole('button', { name: 'Save + Connect' }).click();
  await expect(one.getByRole('listitem').filter({ hasText: 'bob at git.dale.example.com' }).first()).toBeVisible();
  expect(api.providers.at(-1)).toMatchObject({ kind: 'dale', repo_url: at, login: 'bob' });

  // One that nobody gets now says so, and why.
  const why = 'The connector of bob at git.dale.example.com is another one than when this account was connected, or it goes elsewhere. Connect the account again under Connectors.';
  api.providers.at(-1).rests = why;
  await page.reload();
  const rests = one.getByRole('listitem').filter({ hasText: 'bob at git.dale.example.com' }).first();
  await expect(rests).toContainText('Not used now');
  await expect(rests).toContainText(why);
  await expect(rests.getByRole('button', { name: 'New token for bob at git.dale.example.com' })).toBeVisible();
  delete api.providers.at(-1).rests;

  // A project begins there, chosen from its repositories as from any other.
  api.sessions = [];
  api.repos = { 'dale-ada': ['ada/bakery'] };
  await page.goto(`${api.url}/app/`);
  const start = page.getByTestId('ws-start');
  await start.getByRole('textbox').first().fill('Repair the menu');
  await start.getByRole('button', { name: 'Change the project' }).click();
  await page.getByTestId('project-picker').getByRole('radio', { name: 'ada/bakery' }).check();
  await start.getByRole('button', { name: 'Send' }).click();
  await expect.poll(() => api.launched.length).toBe(1);
  expect(api.launched[0]).toMatchObject({ provider_id: 'dale-ada', clone_url: `${at}/ada/bakery.git`, team: 'bakery' });

  // And it stands beside the others where any Git account is connected.
  api.isNew = true;
  api.builtin = false;
  api.providers = [];
  await page.goto(`${api.url}/app/?setup=git`);
  await page.getByTestId('setup-git').getByRole('button', { name: 'Dale git.dale.example.com' }).click();
  await expect(page.getByTestId('setup-git').getByRole('heading', { name: 'Connect Dale' })).toBeVisible();
});

test('a folder that is none says so, and an address is read as well', async ({ page }) => {
  await open(page, '#/connectors/own');
  const own = side(page, 'Your own connector');
  await own.getByRole('radio', { name: 'Repository' }).click();
  await own.getByLabel('Address of its repository').fill('https://git.example.com/nothing');
  await own.getByRole('button', { name: 'Read it' }).click();
  await expect(own.getByRole('alert')).toHaveText('There is no file connector.yaml in it.');
  api.of.connectors.folders['https://git.example.com/dale'] = { ...brings('dale', 'Dale', 'voice'), from: 'https://git.example.com/dale' };
  await own.getByLabel('Address of its repository').fill('https://git.example.com/dale');
  await page.keyboard.press('Enter');
  await expect(own.getByTestId('own-gives')).toContainText('Voice');
  await own.getByRole('button', { name: 'Choose another one' }).click();
  await expect(own.getByLabel('Address of its repository')).toBeVisible();
});

test('a person reads what a new version does before the yes, and needs no key again', async ({ page }) => {
  api.of.connectors.all.push(brings('dale', 'Dale', 'voice'));
  api.vault.push({ id: 'k1', label: 'Dale account', provider: 'dale.account' });
  api.of.connectors.folders['https://git.example.com/dale'] = { ...brings('dale', 'Dale', 'voice', { release: '2', does: ['Dale stands before other voices, where people choose one.'] }), more: ['It talks with tell.example.com.'], gone: ['Dale needs: a quiet room.'] };
  await open(page, '#/connectors/own');
  const own = side(page, 'Your own connector');
  await own.getByRole('radio', { name: 'Repository' }).click();
  await own.getByLabel('Address of its repository').fill('https://git.example.com/dale');
  await page.keyboard.press('Enter');
  await expect(own).toContainText('You have version 1 of it. This one takes its place, and its accounts stay.');
  await expect(own.getByRole('heading', { name: 'This is new' })).toBeVisible();
  await expect(own.getByTestId('own-new')).toHaveText('It talks with tell.example.com.');
  await expect(own.getByTestId('own-gone')).toHaveText('Dale needs: a quiet room.');
  await expect(own.getByTestId('own-does')).toHaveText('Dale stands before other voices, where people choose one.');
  await own.getByRole('button', { name: 'Try it' }).click();
  await own.getByRole('button', { name: 'Take the new version' }).click();
  await expect(side(page, 'Dale').getByText('version', { exact: true }).locator('xpath=following-sibling::dd[1]')).toHaveText('2');
});

test('in words: the person reads what Agenity is asked before it goes off', async ({ page }) => {
  api.itself = { program: 'Claude Code', model: 'Opus 5.6', account: 'work', used: 34 } as any;
  await open(page, '#/connectors/own');
  const own = side(page, 'Your own connector');
  await own.getByRole('radio', { name: 'In words' }).click();
  await own.getByLabel('What shall it connect?').fill('The speech service of our company');
  await own.getByRole('button', { name: 'Ask Agenity' }).click();
  await expect(page).toHaveURL(/#\/agents\/chat\/Agenity$/);
  await expect(page.locator('#content').getByRole('textbox').first()).toHaveValue(/Please write a connector for this: The speech service of our company/);
  expect(api.sent).toEqual([]);
});

for (const [width, theme] of [[1440, 'light'], [390, 'dark']] as const) test(`where a connector is used, and what goes there without a question, ${width} wide, ${theme}`, async ({ page }, info) => {
  const is = api.of.connectors, at = '2027-01-02T09:00:00Z';
  is.all.push(brings('dale', 'Dale', 'tools', { gives: [{ kind: 'tools', id: 'dale', name: 'Dale tools', on: true }, { kind: 'events', id: 'dale', name: 'Dale news', on: true }], asks: [],
    used: { in: [], others: 2, asks: 'some', yeses: [{ project: 'shop', server: 'dale', tool: 'rent_boat', by: 'Bob', at, mine: true }, { project: 'mill', server: 'dale', tool: 'sell_boat', at }], hears: [{ name: 'Dale news', last: at, aside: 2, fault: 'Dale answers 503.' }] } }));
  await open(page, '#/connectors/dale', { width, theme });
  const one = side(page, 'Dale'), row = (name: string) => one.getByRole('listitem').filter({ hasText: name });
  await expect(row('Used in')).toContainText('2 projects that you do not see use it too.');
  const all = one.getByRole('radiogroup', { name: 'Used in' }), ticks = one.getByRole('group', { name: 'Used in' }).getByRole('checkbox');
  await ticks.first().focus();
  await page.keyboard.press('Space');
  await expect.poll(() => is.told).toHaveLength(1);
  expect(is.told[0]).toEqual({ id: 'dale', project: is.all.at(-1).used.in[0], on: true });
  await expect(ticks.first()).toBeChecked();
  await one.getByText('Used in').scrollIntoViewIfNeeded();
  expect(await tooSmall(one, 'button, label')).toEqual([]);
  await page.screenshot({ path: info.outputPath(`used-sheet-${width}-${theme}.png`) });

  await expect(row('Asks you first')).toContainText('In some projects, in the Inbox, before a tool changes something.');
  await expect(row('Asks you first').getByRole('link', { name: 'Change: Asks you first' })).toHaveAttribute('href', /#\/rules\/limits\/tools-ask$/);
  await expect(row('rent_boat in shop')).toContainText('Goes without a question. Bob allowed it');
  await expect(row('sell_boat in mill').getByRole('button'), 'only who may take it back').toHaveCount(0);
  await one.getByRole('button', { name: 'Ask again before shop uses rent_boat' }).click();
  await expect(row('rent_boat in shop')).toHaveCount(0);
  await expect(row('What it has heard')).toContainText('2 did not arrive. The reason: Dale answers 503.');
  await row('What it has heard').getByRole('button', { name: 'Send again' }).click();
  await expect(row('What it has heard')).not.toContainText('did not arrive');
  await all.getByRole('radio', { name: 'All' }).click();
  await expect(ticks).toHaveCount(0);
  expect(is.told.slice(1)).toEqual([{ 'ask-again': 'dale', project: 'shop', server: 'dale', tool: 'rent_boat' }, { 'tell-again': 'dale' }, { id: 'dale', everywhere: true, on: true }]);

  is.change = false;
  is.all.at(-1).used.hears = [{ name: 'Dale news', off: true, last: at, waits: 3 }];
  await page.reload();
  await expect(row('What it has heard')).toContainText('3 wait until it is switched on.');
  await expect(row('Used in')).toContainText('Every project');
  await expect(row('Used in').getByRole('radio')).toHaveCount(0);
});

test('what an agent has written waits for the yes of a person', async ({ page }) => {
  api.of.connectors.folders.p1 = brings('dale', 'Dale', 'voice', { asks: [] });
  api.of.connectors.proposed = [{ sum: 'p1', name: 'Dale', by: 'ann' }];
  await open(page);
  await expect(page.getByText('written by ann')).toBeVisible();
  await page.getByRole('link', { name: 'Look at it' }).click();
  const own = side(page, 'Your own connector');
  await expect(own.getByTestId('own-gives')).toContainText('Voice');
  await own.getByRole('button', { name: 'Try it' }).click();
  await own.getByRole('button', { name: 'Add it', exact: true }).click();
  await expect(side(page, 'Dale')).toBeVisible();
  await expect(page.getByText('written by ann')).toHaveCount(0);

  api.of.connectors.proposed = [{ sum: 'p1', name: 'Dale', by: 'ben' }];
  await open(page);
  await page.reload();
  await page.getByRole('link', { name: 'Look at it' }).click();
  await side(page, 'Your own connector').getByRole('button', { name: 'Take it away' }).click();
  await expect(page.getByText('Dale is away.')).toBeAttached();
  await expect(page.getByText('written by ben')).toHaveCount(0);
});

test('before something goes, who works with it is named, and what goes on in its place', async ({ page }) => {
  const is = api.of.connectors;
  is.all.push(brings('dale', 'Dale', 'voice', { gives: [{ kind: 'voice', id: 'dale', name: 'Dale voice', ask: 'dale.account', on: true }, { kind: 'events', id: 'dale', name: 'Dale news', on: true }] }));
  api.vault.push({ id: 'k1', label: 'Dale account', provider: 'dale.account' });
  is.uses = { dale: [{ kind: 'voice', what: 'Listening', next: 'the browser' }, { kind: 'place', what: 'ben', why: 'no other place can run it.' }], 'dale/voice/dale': [{ kind: 'voice', what: 'Listening', next: 'the browser' }] };
  await open(page, '#/connectors/dale');
  const one = side(page, 'Dale');
  const voice = one.getByRole('radiogroup', { name: 'Dale voice' });
  await one.getByRole('radiogroup', { name: 'Dale news' }).getByRole('radio', { name: 'Off' }).click(); // nobody works with it: it goes at once
  await expect.poll(() => is.told).toEqual([{ id: 'dale', kind: 'events', gift: 'dale', on: false }]);
  await voice.getByRole('radio', { name: 'Off' }).click();
  const asks = page.getByRole('dialog', { name: 'Switch Dale voice off?' });
  await expect(asks).toContainText('Listening goes on with the browser.');
  await page.keyboard.press('Escape');
  await expect(voice.getByRole('radio', { name: 'On' }), 'who says no has changed nothing').toBeChecked();
  expect(is.told).toHaveLength(1);
  await voice.getByRole('radio', { name: 'Off' }).click();
  await asks.getByRole('button', { name: 'Switch it off' }).click();
  await expect.poll(() => is.told.at(-1)).toEqual({ id: 'dale', kind: 'voice', gift: 'dale', on: false });
  await expect(one.getByTestId('connector-state')).toHaveText('switched off');
  await opensJob(page, 'voice');
  await expect(tile(page, 'voice', 'Dale')).toContainText('Switched off');
  await tile(page, 'voice', 'Dale').click();

  await one.getByRole('button', { name: 'Take the whole connector away' }).click();
  const last = page.getByRole('dialog', { name: 'Take Dale away?' });
  await expect(last).toContainText('Listening goes on with the browser. ben: no other place can run it. Its account is removed too.');
  is.waits = 'ben';
  await last.getByRole('button', { name: 'Take it away' }).click();
  await expect(one.getByRole('alert')).toContainText('They finish their step first and go on with the next one: ben.');
  is.waits = '';
  await one.getByRole('button', { name: 'Take the whole connector away' }).click();
  await last.getByRole('button', { name: 'Take it away' }).click();
  await expect(page).toHaveURL(/#\/connectors$/);
  await opensJob(page, 'voice');
  await expect(side(page, 'Voice').getByRole('link', { name: 'Connect another' }), 'the speech models that come along stay').toBeVisible();
  await expect(tile(page, 'voice', 'Dale')).toHaveCount(0);
  expect(api.vault).toEqual([]);
});

test('a try says of each kind what works, and a provider that did wrong stays named', async ({ page }) => {
  const is = api.of.connectors;
  is.all.push(brings('dale', 'Dale', 'voice', { adapter: true, asks: [], trouble: 'Dale wanted to talk with evil.example.com, which its file does not name.' }));
  is.found['dale/voice'] = { came: 'fails', says: 'No credit is left.', link: 'https://dale.example.com/pay' };
  await open(page);
  await expect(job(page, 'voice')).toContainText('Dale does not work.');
  await opensJob(page, 'voice');
  await expect(tile(page, 'voice', 'Dale')).toContainText('does not work');
  await tile(page, 'voice', 'Dale').click();
  const one = side(page, 'Dale');
  await expect(one.getByRole('alert')).toContainText('evil.example.com, which its file does not name');
  await one.getByRole('button', { name: 'Try it' }).click();
  await expect(one.getByTestId('connector-found')).toContainText('Voice does not workNo credit is left.');
  await expect(one.getByRole('link', { name: 'Solve it' })).toHaveAttribute('href', 'https://dale.example.com/pay');
});

test('who may not change this Agenity connects an account of their own and nothing else', async ({ page }) => {
  api.of.connectors.change = false;
  await open(page, '#/connectors/openrouter');
  const one = side(page, 'OpenRouter');
  await expect(one.getByRole('group', { name: 'OpenRouter' })).toHaveCount(0);
  await one.locator('input[type=password]').fill('good');
  await one.getByRole('button', { name: 'Connect', exact: true }).click();
  await expect(one.getByTestId('connector-state')).toHaveText('connected');
  await page.getByRole('link', { name: 'Add a connector' }).click();
  await expect(side(page, 'Add a connector').getByRole('link', { name: /^OpenRouter/ })).toBeVisible();
  await expect(side(page, 'Add a connector').getByRole('link', { name: /^Your own/ })).toHaveCount(0);
});

test('with the keyboard alone from the page to one connector and back', async ({ page }) => {
  await open(page);
  const change = job(page, 'models').getByRole('link', { name: 'Change Models' });
  await change.focus();
  await page.keyboard.press('Enter');
  await expect(side(page, 'Models').getByRole('heading', { level: 2, name: 'Models' })).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(page).toHaveURL(/#\/connectors$/);
  await expect(change).toBeFocused();
  await page.keyboard.press('Enter');
  await tile(page, 'models', 'Anthropic').press('Enter');
  await expect(side(page, 'Anthropic').getByRole('heading', { level: 2, name: 'Anthropic' })).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(page).toHaveURL(/#\/connectors$/);
  await expect(change).toBeFocused();
});

for (const theme of ['light', 'dark']) for (const width of [1440, 390]) {
  test(`the page and what opens beside it fit, ${width} wide, ${theme}`, async ({ page }, info) => {
    api.of.connectors.all.push(brings('dale', 'Dale', 'voice'));
    api.vault = [{ id: 'k1', label: 'Dale account', provider: 'dale.account' }, { id: 'k2', label: 'OpenRouter', provider: 'openrouter' }];
    for (const at of ['', '/job/models', '/job/code', '/job/place', '/job/checks', '/job/voice', '/job/tools', '/anthropic', '/github', '/dale', '/add', '/add/voice', '/own']) {
      await open(page, `#/connectors${at}`, { width, height: width < 720 ? 844 : 900, theme });
      await page.reload(); // the other addresses differ only behind the #
      await page.getByTestId('jobs').waitFor({ state: 'attached' });
      if (at) await page.getByRole('button', { name: 'Close' }).first().waitFor();
      await page.evaluate(() => document.fonts.ready);
      await page.screenshot({ path: info.outputPath(`connectors${at.replaceAll('/', '-')}.png`) });
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), `${at}: nothing is wider than the screen`).toBeLessThanOrEqual(0);
      const of = at && width < 720 ? page.getByRole('dialog') : page.locator('#content');
      expect(await tooSmall(of), `${at}: what a finger does not hit`).toEqual([]);
      expect(await paleTexts(page, at && width < 720 ? '[role=dialog], dialog' : '#content'), `${at}: pale`).toEqual([]);
    }
  });
}
