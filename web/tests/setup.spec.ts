// The first steps of a person: subscriptions, Git accounts, places, voice, and then the lead
// with the choice of a project.
import { test, expect, type Locator, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { addAgent } from './start';
import { paleTexts } from './contrast';
import { claudeCode, codex, signInWindow, signsIn } from './claude';
import { bar, content, go, place, show, tells } from './page';

let api: StandIn;
let pageErrors: string[];

test.beforeEach(async ({ page }) => {
  api = await standIn();
  await claudeCode(page, api);
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

/** An installation on which nobody has done anything. */
function isNew() {
  api.isNew = true;
  api.builtin = false;
  api.providers = [];
}
const CLAUDE = { id: 'c1', label: 'my account' };
const GITHUB = 'https://github.com';
const ada = { id: 'github-ada', kind: 'github', repo_url: GITHUB, login: 'ada', display_name: 'ada at github.com', registered_at: '2026-01-01T00:00:00Z' };
const bob = { ...ada, id: 'github-bob', login: 'bob', display_name: 'bob at github.com' };

async function open(page: Page, theme: 'dark' | 'light' = 'dark', at = '/app/') {
  await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
  await page.goto(api.url + at);
  await expect(bar(page)).toBeVisible();
}
const setup = (page: Page) => page.getByTestId('setup');
const lead = (page: Page) => page.getByTestId('ws-start');
const step = (page: Page, name: string) => setup(page).getByRole('button', { name: new RegExp(`^${name}`) });
const part = (page: Page, name: string) => setup(page).getByRole('region', { name: new RegExp(`^${name}`) });
const press = (page: Page, name: string) => setup(page).getByRole('button', { name, exact: true }).click();
const isOpen = (page: Page, name: string) => expect(step(page, name)).toHaveAttribute('aria-expanded', 'true');

async function connectGit(where: Locator, kind: string, token = 'good') {
  await where.getByRole('group').getByRole('button', { name: kind }).click();
  if (kind === 'GitHub') await where.getByRole('button', { name: 'With a token' }).click();
  await where.getByLabel('Token', { exact: true }).fill(token);
  await where.getByRole('button', { name: 'Save + Connect' }).click();
}

// A click of a test scrolls by itself also where a person cannot. So the hand does it here, with the wheel.
for (const [width, height] of [[390, 480], [1280, 480]]) {
  test(`a hand reaches the end of the first steps and of new work, ${width} wide`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    const reaches = async (what: Locator, where: string) => {
      await expect(what, where).toBeVisible();
      await expect(what, `${where}: it lies below the screen, else this shows nothing`).not.toBeInViewport({ ratio: 1 });
      await page.mouse.move(width / 2, height / 2);
      await expect(async () => { await page.mouse.wheel(0, 400); await expect(what, where).toBeInViewport({ ratio: 1, timeout: 200 }); }).toPass({ timeout: 5000 });
    };
    let n = 0; // another address each time, so that the page begins anew
    isNew();
    await open(page);
    for (const at of ['#/', '#/team', '#/watch/mine', '#/talk']) {
      await page.goto(`${api.url}/app/?load=${++n}${at}`);
      await reaches(setup(page).getByRole('button', { name: /^Voice/ }), `the first steps at ${at}`);
    }
    api.isNew = false;
    api.providers = [ada];
    for (const at of ['#/', '#/team', '#/watch/mine', '#/talk']) {
      await page.goto(`${api.url}/app/?load=${++n}${at}`);
      await reaches(lead(page).getByRole('button', { name: 'Send' }), `new work at ${at}`);
    }
  });
}

for (const [size, theme] of [[{ width: 1280, height: 800 }, 'dark'], [{ width: 390, height: 700 }, 'light']] as const) {
  test(`a new installation, from the first page to the lead, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    isNew();
    await open(page, theme);
    const pale: string[] = [];
    const look = async (what: string) => {
      await page.mouse.move(0, 0);
      await page.waitForTimeout(150);
      await page.screenshot({ path: info.outputPath(`${what}.png`) });
      pale.push(...(await paleTexts(page, '[data-testid="setup"]')).map((t) => `${what}: ${t}`));
      expect(await setup(page).evaluate((e) => e.scrollWidth - e.clientWidth), `${what} is as wide as the screen`).toBeLessThanOrEqual(0);
    };

    await expect(setup(page)).toContainText('Set up Agenity');
    await expect(lead(page)).toHaveCount(0);
    await isOpen(page, 'Subscriptions');
    await press(page, 'Next');
    await expect(setup(page).getByRole('alert')).toHaveText('Connect a subscription first. Without one no agent can start.');
    await look('subscriptions');
    await part(page, 'Subscriptions').getByRole('button', { name: 'Claude' }).click();
    await signsIn(page);
    await expect(setup(page).getByRole('status').filter({ hasText: 'Claude is connected.' })).toBeVisible();
    await expect(step(page, 'Subscriptions')).toContainText('Claude subscription (work)');
    await look('connected');
    await press(page, 'Next');

    await isOpen(page, 'Git accounts');
    await expect(step(page, 'Git accounts')).toBeFocused();
    await expect(page).toHaveURL(/setup=git/);
    await press(page, 'Next');
    await expect(setup(page).getByRole('alert')).toContainText('Connect a Git account first.');
    await part(page, 'Git accounts').getByRole('button', { name: 'GitHub' }).click();
    await part(page, 'Git accounts').getByRole('button', { name: 'With a token' }).click();
    await expect(part(page, 'Git accounts').getByRole('link', { name: 'Make a token on github.com' })).toHaveAttribute('href', /^https:\/\/github\.com\/settings\/personal-access-tokens\/new\?name=Agenity&.*contents=write/);
    await part(page, 'Git accounts').getByLabel('Token', { exact: true }).fill('bad');
    await press(page, 'Save + Connect');
    await expect(part(page, 'Git accounts').getByRole('alert')).toHaveText('the token was refused');
    await look('git');
    await part(page, 'Git accounts').getByLabel('Token', { exact: true }).fill('good');
    await press(page, 'Save + Connect');
    await expect(step(page, 'Git accounts')).toContainText('ada at github.com');
    await press(page, 'Next');

    await isOpen(page, 'Where agents run');
    await expect(part(page, 'Where agents run').getByRole('checkbox', { name: 'This installation' })).toBeChecked();
    await expect(part(page, 'Where agents run')).not.toContainText('ioGrid'); // no agent of a person runs on somebody else's computer
    await look('places');
    await press(page, 'Next');
    await isOpen(page, 'Voice');
    await look('voice');
    // What is picked counts, also without "Switch it on".
    await part(page, 'Voice').getByText('More voices').click();
    await part(page, 'Voice').getByRole('radio', { name: /^Your own service/ }).check();
    await press(page, 'Begin');
    await expect(part(page, 'Voice').getByRole('alert')).toContainText('Fill in what is missing, or choose another voice.');
    await part(page, 'Voice').getByRole('radio', { name: /^Private voice/ }).check();
    await press(page, 'Begin');

    await expect(lead(page)).toBeVisible();
    await expect(page).not.toHaveURL(/setup=/);
    expect(api.voices).toEqual([{ listen: { voice: 'small', place: 'here' }, speak: { voice: 'small', place: 'here' } }]);
    expect(api.chosen.finished).toBe(true);
    await lead(page).getByRole('textbox').fill('Make a website for my coffee shop');
    await expect(lead(page).locator('.project')).toContainText('A new project, website-coffee-shop, on ada at github.com.');
    await expect(lead(page).getByRole('button', { name: 'Send' })).toBeInViewport({ ratio: 1 });
    await lead(page).getByRole('textbox').press('Enter');
    await expect.poll(() => api.launched.length).toBe(1);
    expect(api.launched[0]).toMatchObject({ team: 'website-coffee-shop', provider_id: 'github-2', clone_url: 'https://github.com/ada/website-coffee-shop.git', cwd: '/home/chepherd/repos/ada/website-coffee-shop' });
    expect(pale).toEqual([]);
  });
}

test('whoever goes on in the moment when a subscription is connected is not told to connect one', async ({ page }) => {
  isNew();
  await open(page);
  await isOpen(page, 'Subscriptions');
  let says = () => {};
  const later = new Promise<void>((done) => { says = done; });
  await page.route('**/api/v1/setup', async (route) => { await later; await route.continue(); });
  await part(page, 'Subscriptions').getByRole('button', { name: 'Claude' }).click();
  await signsIn(page);
  await expect(setup(page).getByRole('status').filter({ hasText: 'Claude is connected.' })).toBeVisible();
  await press(page, 'Next');
  says();
  await isOpen(page, 'Git accounts');
  await expect(setup(page).getByRole('alert')).toHaveCount(0);
});

test('a reload stays in the step, and the buttons of the browser go through them', async ({ page }) => {
  isNew();
  await open(page);
  await isOpen(page, 'Subscriptions');
  for (const [name, id] of [['Git accounts', 'git'], ['Where agents run', 'places'], ['Voice', 'voice'], ['Subscriptions', 'subscriptions']]) {
    await step(page, name).click(); // a person may look at any of them first
    await expect(page).toHaveURL(new RegExp(`setup=${id}`));
    await page.reload();
    await isOpen(page, name);
    await expect(setup(page).locator('[aria-expanded=true][aria-current=step]')).toHaveCount(1);
  }
  await page.goBack();
  await isOpen(page, 'Voice');
  await page.goBack();
  await isOpen(page, 'Where agents run');
  await page.goForward();
  await isOpen(page, 'Voice');
  await press(page, 'Begin'); // it says what is missing, and where
  await isOpen(page, 'Subscriptions');
  await expect(setup(page).getByRole('alert')).toContainText('Connect a subscription first.');
});

test('what was typed in a step is still there after a look at another one', async ({ page }) => {
  isNew();
  await open(page);
  await step(page, 'Git accounts').click();
  await part(page, 'Git accounts').getByRole('button', { name: 'Gitea' }).click();
  await part(page, 'Git accounts').getByLabel('Address of your server').fill('https://git.example.com');
  await part(page, 'Git accounts').getByLabel('Token', { exact: true }).fill('go');
  await press(page, 'Back');
  await isOpen(page, 'Subscriptions');
  await step(page, 'Git accounts').click();
  await expect(part(page, 'Git accounts').getByLabel('Address of your server')).toHaveValue('https://git.example.com');
  await expect(part(page, 'Git accounts').getByLabel('Token', { exact: true })).toHaveValue('go');
});

test('the setup goes on after a reload when all that a lead needs is there', async ({ page }) => {
  isNew();
  api.claude = [CLAUDE];
  api.providers = [ada];
  await open(page, 'dark', '/app/?setup=places');
  await isOpen(page, 'Where agents run');
  await press(page, 'Next');
  await press(page, 'Begin');
  await expect(lead(page)).toBeVisible();
  await page.reload();
  await expect(lead(page)).toBeVisible();
});

const HOUSE = { id: 'house', name: 'Our models', account: 'house-api', offers: { 'openai-chat': 'https://models.example.com/v1' }, models: [{ id: 'big', name: 'Big', leads: true, limits: {} }] };
const CLUSTER = { id: 'cluster', name: 'Our cluster', about: 'The Kubernetes of the company.', trust: 'own', ready: true };

test('an installation that brings everything asks nothing, and the settings say what it brings', async ({ page }) => {
  isNew();
  api.installed = [HOUSE];
  api.providers = [{ ...ada, id: 'installation:company', kind: 'gitea', repo_url: 'https://git.example.com', display_name: 'Our Gitea', installation: true }];
  api.ownPlaces = [CLUSTER];
  api.chosen.places = ['here', 'cluster'];
  await open(page);
  await expect(lead(page)).toBeVisible();
  await expect(setup(page)).toHaveCount(0);
  await expect(lead(page).locator('.runs')).toContainText('Your lead is OpenCode with Big.');
  for (const [at, name, what] of [['My subscriptions', 'Connected subscriptions', 'Our models'], ['Git accounts', '1 account', 'Our Gitea'], ['Places', '', 'Our cluster']]) {
    await tells(page, at, 'gitea');
    const row = (name ? page.getByRole('list', { name }) : at === 'Places' ? page.getByRole('region', { name: 'Agents' }) : content(page)).getByRole('listitem').filter({ hasText: what });
    await expect(row, at).toContainText('from your installation');
    await expect(row.getByRole('button', { name: /Remove/ }), at).toHaveCount(0);
  }
  expect(await paleTexts(page, '#content')).toEqual([]);
});

test('what an installation says beforehand is filled in, and the rest is asked', async ({ page }, info) => {
  isNew();
  api.installed = [HOUSE];
  api.gitServers = [{ id: 'company', kind: 'gitea', name: 'Our Gitea', address: 'https://git.example.com', installation: true, sign_in: true }];
  await open(page);
  await isOpen(page, 'Git accounts'); // the first step that is not done
  await expect(step(page, 'Subscriptions')).toContainText('Our models');
  const servers = part(page, 'Git accounts').getByRole('group', { name: 'Where is your Git account?' }).getByRole('button');
  await expect(servers.first()).toHaveAccessibleName(/^Our Gitea/);
  await expect(servers.first()).toHaveAttribute('aria-pressed', 'true');
  await part(page, 'Git accounts').getByRole('group', { name: 'How do you connect?' }).getByRole('button', { name: 'With a token' }).click();
  await page.screenshot({ path: info.outputPath('brought.png') });
  await expect(part(page, 'Git accounts').getByLabel('Address of your server')).toHaveValue('https://git.example.com');
  await expect(part(page, 'Git accounts').getByRole('link', { name: 'Make a token on git.example.com' })).toHaveAttribute('href', 'https://git.example.com/user/settings/applications');
  await part(page, 'Git accounts').getByLabel('Token', { exact: true }).fill('good');
  await press(page, 'Save + Connect');
  await expect(step(page, 'Git accounts')).toContainText('ada at git.example.com');
});

const COMPANY = { id: 'company', kind: 'gitea', name: 'Our Gitea', address: 'https://git.example.com', installation: true, sign_in: true };

for (const [size, theme] of [[{ width: 1280, height: 800 }, 'dark'], [{ width: 390, height: 700 }, 'light']] as const) {
  test(`a person signs in at the Git server of the installation, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    isNew();
    api.installed = [HOUSE];
    api.gitServers = [COMPANY];
    await open(page, theme);
    const git = part(page, 'Git accounts');
    await expect(git.getByRole('button', { name: 'Sign in there' })).toHaveAttribute('aria-pressed', 'true');
    await expect(git.getByText('git.example.com opens and asks whether Agenity may work with your account.')).toBeVisible();
    await expect(git.getByLabel('Token', { exact: true })).toHaveCount(0);
    expect(await paleTexts(page, '[data-testid="setup-git"]')).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
    await page.screenshot({ path: info.outputPath('sign-in-there.png') });

    // Not every time: another address, a no, a server that does not do it.
    api.signInNo = 'The Git server sends you back to another address.';
    await press(page, 'Connect');
    await expect(git.getByRole('alert')).toHaveText(api.signInNo);
    api.signInNo = '';
    await press(page, 'Connect');
    await page.getByRole('link', { name: 'Cancel' }).click();
    await isOpen(page, 'Git accounts');
    await expect(git.getByRole('alert')).toHaveText('You did not agree there, so nothing is connected.');
    await expect(page).toHaveURL(api.url + '/app/?setup=git#/');
    api.signInAs = '';
    await press(page, 'Connect');
    await page.getByRole('link', { name: 'Authorize' }).click();
    await expect(git.getByRole('alert')).toContainText('The sign-in did not work');
    expect(await paleTexts(page, '[data-testid="setup-git"]')).toEqual([]);
    await page.screenshot({ path: info.outputPath('it-did-not-work.png') });

    api.signInAs = 'ada';
    await git.getByRole('button', { name: 'Connect', exact: true }).focus(); // by keyboard
    await page.keyboard.press('Enter');
    await page.getByRole('link', { name: 'Authorize' }).click();
    await isOpen(page, 'Git accounts');
    await expect(git.getByRole('status').filter({ hasText: 'You signed in' })).toBeVisible();
    await expect(git.getByRole('listitem').filter({ hasText: 'ada at git.example.com' })).toBeVisible();
    await expect(git.getByRole('alert')).toHaveCount(0);
    await expect(page).toHaveURL(api.url + '/app/?setup=git#/');
    await page.screenshot({ path: info.outputPath('signed-in.png') });
    await page.reload(); // it is said once
    await expect(git.getByRole('listitem').filter({ hasText: 'ada at git.example.com' })).toBeVisible();
    await expect(git.getByText('You signed in')).toHaveCount(0);
  });
}

test('a sign-in that has ended is begun again in the settings', async ({ page }, info) => {
  await page.setViewportSize({ width: 1280, height: 420 });
  api.sessions = [agent('one')];
  api.gitServers = [COMPANY];
  api.providers = [ada, { ...ada, id: 'gitea-ada', kind: 'gitea', repo_url: COMPANY.address, display_name: 'ada at git.example.com', sign_in: true, ended: true }];
  await open(page, 'light');
  await tells(page, 'Git accounts', 'gitea');
  const row = page.getByTestId('setup-git').getByRole('listitem').filter({ hasText: 'ada at git.example.com' });
  await expect(row).toContainText('Sign-in ended');
  expect(await paleTexts(page, '[data-testid="setup-git"]')).toEqual([]);
  await page.screenshot({ path: info.outputPath('ended.png') });
  await row.getByRole('button', { name: 'Sign in again for ada at git.example.com' }).click();
  await page.getByRole('link', { name: 'Authorize' }).click();
  await expect(row).toBeVisible(); // the settings are open at the same place
  await expect(row).not.toContainText('Sign-in ended');
  await expect(page.getByTestId('setup-git').getByText('You signed in')).toBeInViewport();
  await expect(page).toHaveURL(api.url + '/app/#/connectors/gitea');
  await expect(page.getByTestId('kind-code').getByRole('link', { name: /^GitHub/ }), 'the account at another server stands there').toContainText('ada at github.com');
});

test('the settings say why the built-in Git server does not run, and where what it had lies', async ({ page }, info) => {
  api.sessions = [agent('one')];
  await open(page, 'light');
  await tells(page, 'Git accounts', 'embedded');
  const row = page.getByTestId('setup-git').getByRole('listitem').filter({ hasText: 'The built-in Git server' });
  await expect(row).toBeVisible();
  await expect(row).not.toContainText('Does not run');
  api.builtinTrouble = 'The built-in Git server does not run: Gitea 28.5.0 does not start: the disk is full. What it had before, as Gitea 1.21 left it, lies in /home/ada/.local/state/chepherd/embedded-gitea-1.21.';
  await page.reload();
  await tells(page, 'Git accounts', 'embedded');
  await expect(row).toContainText('Does not run');
  await expect(row).toContainText(api.builtinTrouble);
  expect(await paleTexts(page, '[data-testid="setup-git"]')).toEqual([]);
  await page.setViewportSize({ width: 375, height: 700 }); // the folder is one long word
  await expect(() => row.scrollIntoViewIfNeeded()).toPass(); // the page is built again for its new width
  expect(await row.evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);
  await page.screenshot({ path: info.outputPath('built-in-trouble.png') });
});

test('where nobody can sign in at the Git server, the token is the only way', async ({ page }) => {
  isNew();
  api.installed = [HOUSE];
  api.gitServers = [{ ...COMPANY, sign_in: undefined }];
  await open(page);
  await expect(part(page, 'Git accounts').getByLabel('Token', { exact: true })).toBeVisible();
  await expect(part(page, 'Git accounts').getByRole('group', { name: 'How do you connect?' })).toHaveCount(0);
});

test('of several subscriptions a person sees how full they are, who works on them and which one is next', async ({ page }, info) => {
  isNew();
  const at = (hours: number) => new Date(Date.now() + hours * 3600e3).toISOString();
  api.claude = [
    { id: 'c1', label: 'Work', use: '', five_hours: { used: 93.4, reset: at(2) }, week: { used: 41, reset: at(70) }, agents: ['helper', 'lead'] },
    { id: 'c2', label: 'Home', use: '', next: true },
  ];
  await open(page, 'dark', '/app/?setup=subscriptions');
  const row = (name: string) => part(page, 'Subscriptions').getByRole('listitem').filter({ hasText: name });
  await expect(row('Work')).toContainText(/93 % of the five hours used, fresh again .*at .+\. 41 % of the week used, fresh again on .+ at .+\./);
  await expect(row('Work')).toContainText('At work: helper, lead.');
  await expect(row('Home')).toContainText('It is next');
  await expect(row('Home').getByRole('button', { name: /Hand over/ })).toHaveCount(0);
  await page.screenshot({ path: info.outputPath('how-full.png') });
  expect(await paleTexts(page, '[data-testid="setup-models"]')).toEqual([]);

  await row('Home').getByLabel('What Home is for').selectOption({ label: 'helpers' });
  await expect.poll(() => api.claude[1].use).toBe('helpers');
  await row('Work').getByLabel('What Work is for').selectOption({ label: 'only what I start on it' });
  await expect.poll(() => api.claude[0].use).toBe('itself');
  await expect(row('Work')).toContainText('they pause until it is fresh again');
  await expect(row('Work').getByRole('button', { name: /Hand over/ })).toHaveCount(0);
  expect(await paleTexts(page, '[data-testid="setup-models"]')).toEqual([]);
  await page.screenshot({ path: info.outputPath('by-itself.png') });
  await row('Work').getByLabel('What Work is for').selectOption({ label: 'everything' });
  await expect(row('Work')).not.toContainText('they pause');
  const byItself = page.getByRole('checkbox', { name: /its agents hand their work over to the next one/ });
  await expect(byItself).toBeChecked();
  await byItself.uncheck();
  await expect.poll(() => api.handOver).toBe(false);
  api.accountInUse = 'none of your other subscriptions can take them over now';
  await page.getByRole('button', { name: 'Hand over the work on Work now' }).click();
  await expect(part(page, 'Subscriptions').getByRole('alert')).toHaveText(api.accountInUse);
  api.accountInUse = '';
  await page.getByRole('button', { name: 'Hand over the work on Work now' }).click();
  await expect(row('Work')).toContainText('Handing over: helper, lead.');
  await expect(part(page, 'Subscriptions').getByRole('alert')).toHaveCount(0);

  api.claude = [{ id: 'c1', label: 'Work' }]; // with one there is nothing to choose
  await page.reload();
  await expect(row('Work')).toBeVisible();
  await expect(part(page, 'Subscriptions').getByRole('checkbox')).toHaveCount(0);
  await expect(part(page, 'Subscriptions').getByRole('combobox')).toHaveCount(0);
});

test('a plan of another maker stands beside Claude, and hands over as Claude does', async ({ page }, info) => {
  isNew();
  api.claude = [{ id: 'c1', label: 'Work', use: '' }];
  await open(page, 'light', '/app/?setup=subscriptions');
  const here = part(page, 'Subscriptions');
  const row = (name: string) => here.getByRole('listitem').filter({ hasText: name });
  await here.getByRole('button', { name: 'Add a subscription' }).click();
  await here.getByRole('button', { name: 'GLM Coding Plan your subscription' }).click();
  await expect(here.getByRole('link', { name: 'The key of your plan is there' })).toHaveAttribute('href', /^https:\/\/z\.ai\//);
  await page.screenshot({ path: info.outputPath('plan-key.png') });
  expect(await paleTexts(page, '[data-testid="setup-models"]')).toEqual([]);
  await here.getByLabel('The key for GLM Coding Plan').fill('wrong');
  await here.getByRole('button', { name: 'Connect' }).click();
  await expect(here.getByRole('alert')).toHaveText('the key was refused');
  await here.getByLabel('The key for GLM Coding Plan').fill('good');
  await here.getByRole('button', { name: 'Connect' }).click();
  await expect(here.getByRole('status').filter({ hasText: 'is connected' })).toHaveText('GLM Coding Plan is connected.');

  api.claude.push({ id: 'key-glm-plan', label: 'My GLM', maker: 'glm-plan', plan: 'GLM Coding Plan', use: '', five_hours: { used: 12 }, week: { used: 3 }, agents: ['helper'] });
  await page.reload();
  await expect(row('My GLM')).toHaveCount(1);
  await expect(row('My GLM')).toContainText('12 % of the five hours used. 3 % of the week used.');
  await expect(row('My GLM')).toContainText('At work: helper.');
  await expect(row('My GLM').getByRole('button', { name: /Sign in/ })).toHaveCount(0);
  await row('My GLM').getByLabel('What My GLM is for').selectOption({ label: 'helpers' });
  await expect.poll(() => api.claude[1].use).toBe('helpers');
  await page.screenshot({ path: info.outputPath('plan-row.png') });
  api.claude[1].ended = true;
  await page.reload();
  await expect(row('My GLM')).toContainText('Its key is not accepted any more');
  await row('My GLM').getByRole('button', { name: 'Remove My GLM' }).click();
  await row('My GLM').getByRole('button', { name: 'Yes, remove My GLM' }).click();
  await expect.poll(() => api.vault.length).toBe(0);
});

test('a person signs in to ChatGPT in a window, as to Claude', async ({ page }, info) => {
  await codex(page, api);
  api.claude.push({ id: 'one', label: 'ann@example.org', email: 'ann@example.org', plan: 'max', use: '' });
  isNew();
  await open(page, 'light', '/app/?setup=subscriptions');
  const here = part(page, 'Subscriptions');
  await here.getByRole('button', { name: 'Add a subscription' }).click();
  await here.getByRole('button', { name: 'ChatGPT your subscription' }).click();
  const box = signInWindow(page);
  await expect(box).toContainText('This is Codex itself.');
  await expect(box.locator('.xterm-rows')).toContainText('ABCD-EFGHI');
  await expect(box.getByRole('button', { name: 'Paste the code' })).toHaveCount(0);
  await page.screenshot({ path: info.outputPath('chatgpt-window.png') });
  expect(api.logins).toMatchObject([{ kind: 'chatgpt', account: 'chatgpt-1' }]);
  api.ends(api.logins[0].id, true);
  await expect(box).toHaveCount(0);
  const row = here.getByRole('listitem').filter({ hasText: 'ChatGPT Plus' });
  await expect(row).toContainText('Connected');
  await expect(here).toContainText('ChatGPT is connected.');
  await page.screenshot({ path: info.outputPath('chatgpt-connected.png') });

  // With a second one, the page says what does not happen by itself.
  const apart = 'No work comes here by itself from the other subscription';
  await expect(row).not.toContainText(apart);
  api.claude.push({ ...api.claude[1], id: 'chatgpt-2', label: 'more@example.org' });
  await page.reload();
  await expect(row.first()).toContainText(apart);
  api.claude.pop();

  // It is signed in to again, and removed, as an account of Claude is.
  Object.assign(api.claude[1], { ended: true });
  await page.reload();
  await expect(row).toContainText('Sign-in ended');
  await row.getByRole('button', { name: 'Sign in to work again' }).click();
  await expect(box).toContainText('Sign in to ChatGPT again');
  await expect.poll(() => api.logins.length).toBe(2);
  api.ends(api.logins[1].id, true);
  await expect(row).toContainText('Connected');
  await row.getByRole('button', { name: 'Remove work' }).click();
  await row.getByRole('button', { name: 'Yes, remove work' }).click();
  await expect(row).toHaveCount(0);
  expect(api.calls.filter((c) => /^DELETE .*(claude-accounts|vault)/.test(c))).toEqual(['DELETE /api/v1/claude-accounts/chatgpt-1']);
});

test('a subscription that Claude does not let Agenity use says so, until somebody signs in to it again', async ({ page }, info) => {
  api.sessions = [agent('one')];
  api.claude = [CLAUDE, { ...CLAUDE, id: 'work', label: 'work@example.org', barred: true }];
  api.providers = [ada];
  await open(page);
  await tells(page, 'My subscriptions');
  const row = page.getByTestId('setup-models').getByRole('listitem').filter({ hasText: 'work@example.org' });
  await expect(row).toContainText('Claude does not let Agenity use it. Sign in to it again, or take it out.');
  await expect(row).not.toContainText('Connected');
  await expect(page.getByTestId('setup-models').getByRole('listitem').filter({ hasText: CLAUDE.label })).toContainText('Connected');
  await page.screenshot({ path: info.outputPath('itself-barred.png') });
  expect(await paleTexts(page, '[data-testid="setup-models"]'), 'texts that are hard to read').toEqual([]);
  await page.setViewportSize({ width: 390, height: 844 });
  await row.scrollIntoViewIfNeeded();
  const name = (await row.getByText('work@example.org', { exact: true }).boundingBox())!, remove = (await row.getByRole('button', { name: /^Remove/ }).boundingBox())!;
  expect(name.height, 'the name stands in one line').toBeLessThan(30);
  expect(Math.abs(name.y + name.height / 2 - remove.y - remove.height / 2), 'and the button in its row').toBeLessThan(30);
  await page.screenshot({ path: info.outputPath('itself-barred-phone.png') });
  await page.screenshot({ path: info.outputPath('used-barred-phone.png') });
  await row.getByRole('button', { name: /^Sign in to work@example.org/ }).click();
  await expect.poll(() => api.logins.length).toBe(1);
  api.ends(api.logins[0].id, true);
  await expect(row).toContainText('Connected');
});

test('an update never sees the setup', async ({ page }) => {
  isNew();
  api.claude = [CLAUDE];
  api.providers = [ada];
  await open(page);
  await expect(lead(page)).toBeVisible();
  await expect(setup(page)).toHaveCount(0);
  await expect.poll(() => api.chosen.finished, 'Agenity itself may run').toBe(true);
});

test('an installation with agents and no Git account is asked for one with the next work', async ({ page }) => {
  isNew();
  api.claude = [CLAUDE];
  api.sessions = [agent('one')];
  await open(page);
  await expect(page.getByTestId('home-page')).toBeVisible();
  await expect(setup(page)).toHaveCount(0);
  await page.getByRole('button', { name: 'New work', exact: true }).click();
  await isOpen(page, 'Git accounts');
  await page.reload();
  await isOpen(page, 'Git accounts');
  await page.getByRole('dialog', { name: 'New work' }).getByRole('button', { name: 'Close' }).first().click();
  await expect(setup(page)).toHaveCount(0);
  await expect(page).not.toHaveURL(/setup=/);
  await page.reload();
  await expect(page.getByTestId('home-page')).toBeVisible();
  await expect(setup(page)).toHaveCount(0);
  await show(page, 'Agents');
  await addAgent(page);
  await expect(setup(page)).toHaveCount(0);
});

test('two accounts of one server stand side by side, and a project is chosen from both', async ({ page }, info) => {
  isNew();
  api.claude = [CLAUDE];
  await open(page);
  const git = part(page, 'Git accounts');
  await connectGit(git, 'GitHub');
  await git.getByRole('button', { name: 'Add a Git account' }).click();
  await connectGit(git, 'GitHub', 'good of bob');
  await expect(git.getByRole('listitem')).toHaveCount(2);
  await expect(step(page, 'Git accounts')).toContainText('ada at github.com, bob at github.com');
  await git.getByRole('radio', { name: 'New projects on bob at github.com' }).check();
  await expect.poll(() => api.chosen.git_account).toBe('github-3');
  // The same person again is the same account with a new token.
  await git.getByRole('button', { name: 'New token for ada at github.com' }).click();
  await git.getByLabel('Token', { exact: true }).fill('good');
  await press(page, 'Save + Connect');
  await expect(setup(page).getByRole('status').filter({ hasText: 'ada at github.com is connected.' })).toBeVisible();
  await expect(git.getByRole('listitem')).toHaveCount(2);
  api.repos = { 'github-2': ['ada/private-shop', 'team/site'], 'github-3': ['bob/work-shop', 'team/site', 'bob/old'] };
  api.earlier = [{ account: 'github-3', address: 'https://github.com/bob/old.git', folder: 'x' }];
  await press(page, 'Next');
  await press(page, 'Next');
  await press(page, 'Begin');

  // The last one is chosen already.
  await expect(lead(page).locator('.project')).toContainText('Project bob/old on bob at github.com.');
  await lead(page).getByRole('button', { name: 'Change the project' }).click();
  const picker = page.getByTestId('project-picker');
  await expect(picker.getByRole('radio')).toHaveCount(6); // a new one, the last one, and four of both accounts
  await expect(picker.getByRole('radio', { name: 'bob/old' })).toBeChecked();
  await page.screenshot({ path: info.outputPath('picker.png') });
  expect(await paleTexts(page, '[data-testid="ws-start"]')).toEqual([]);
  await picker.getByLabel('Search your projects').fill('shop');
  await expect(picker.getByRole('radio')).toHaveCount(3);
  await picker.getByLabel('Search your projects').fill('team/');
  await picker.getByRole('radio', { name: 'team/site ada at github.com' }).check();
  await lead(page).getByRole('textbox').first().fill('Repair the menu');
  await lead(page).getByRole('button', { name: 'Send' }).click();
  await expect.poll(() => api.launched.length).toBe(1);
  expect(api.launched[0]).toMatchObject({ provider_id: 'github-2', clone_url: 'https://github.com/team/site.git', team: 'site' });
});

test('a new project is made on the account that the person chooses, once', async ({ page }) => {
  api.claude = [CLAUDE];
  api.builtin = false;
  api.providers = [ada, bob];
  api.repos = { 'github-ada': ['ada/repair-login'], 'github-bob': ['bob/shop'] };
  api.failLaunchOf = 'lead';
  await open(page);
  await lead(page).getByRole('textbox').fill('Repair the login');
  // A name that the page made up gives way to one that is there.
  await lead(page).getByRole('button', { name: 'Send' }).click();
  await expect(lead(page).getByRole('alert')).toContainText('the folder of this agent cannot be used');
  await expect(lead(page).locator('.project')).toContainText('Project ada/repair-login-2 on ada at github.com.');
  api.failLaunchOf = '';
  await lead(page).getByRole('button', { name: 'Change the project' }).click();
  const picker = page.getByTestId('project-picker');
  await picker.getByRole('radio', { name: 'A new project' }).check();
  await picker.getByLabel('Name').fill('Shop');
  await picker.getByLabel('On which account').selectOption({ label: 'bob at github.com' });
  await lead(page).getByRole('button', { name: 'Send' }).click();
  await expect(lead(page).getByRole('alert')).toContainText('bob at github.com has a project shop already.');
  await picker.getByLabel('Name').fill('x y');
  await expect(lead(page).locator('.project')).toContainText('x-y');
  await picker.getByLabel('Name').fill('é');
  await expect(lead(page).getByRole('button', { name: 'Send' })).toBeDisabled();
  await expect(lead(page)).toContainText('The name of a project has 3 to 40 letters, digits or hyphens.');
  await picker.getByLabel('Name').fill('Second shop');
  await lead(page).getByRole('button', { name: 'Send' }).click();
  await expect.poll(() => api.launched.length).toBe(2);
  expect(api.launched[1]).toMatchObject({ provider_id: 'github-bob', clone_url: 'https://github.com/bob/second-shop.git' });
  expect(api.repos).toEqual({ 'github-ada': ['ada/repair-login', 'ada/repair-login-2'], 'github-bob': ['bob/shop', 'bob/second-shop'] });
});

test('with an App at GitHub a new project is made there, and then it is in the list', async ({ page }) => {
  const app = { ...ada, id: 'app:https://github.com#agenity-x', login: 'agenity-x[bot]', display_name: 'acme at github.com', app: true };
  api.claude = [CLAUDE];
  api.builtin = false;
  api.providers = [app];
  api.repos = { [app.id]: ['acme/shop'] };
  await open(page);
  await lead(page).getByRole('textbox').fill('Repair the login');
  await lead(page).getByRole('button', { name: 'Send' }).click();
  await expect(lead(page).getByRole('alert')).toContainText('A new project at acme at github.com is made there');
  const picker = page.getByTestId('project-picker');
  await expect(picker.getByRole('link', { name: 'Make it at github.com' })).toHaveAttribute('href', 'https://github.com/new?name=repair-login');
  await expect(picker.getByRole('checkbox')).toHaveCount(0);
  await expect(picker.getByRole('radio', { name: 'acme/shop' })).toBeVisible();
  api.repos[app.id].push('acme/repair-login');
  await picker.getByRole('button', { name: 'Look again' }).click();
  await picker.getByRole('radio', { name: 'acme/repair-login' }).check();
  expect(api.calls).toContain('POST /api/v1/git-apps/look');
  await lead(page).getByRole('button', { name: 'Send' }).click();
  await expect.poll(() => api.launched.length).toBe(1);
  expect(api.launched[0]).toMatchObject({ provider_id: app.id, clone_url: 'https://github.com/acme/repair-login.git' });
});

test('an account that does not answer hides no other one, and an address needs an account', async ({ page }) => {
  api.claude = [CLAUDE];
  api.builtin = false;
  api.providers = [ada, bob];
  api.repos = { 'github-ada': ['ada/shop'] };
  api.addresses = { 'https://github.com/other/thing': { address: 'https://github.com/other/thing.git', provider_id: 'github-ada' } };
  await page.route(/discovery.*github-bob/, (r) => r.fulfill({ status: 422, contentType: 'application/json', body: '{"error":"GitHub does not accept this token."}' }));
  await open(page);
  await lead(page).getByRole('button', { name: 'Change the project' }).click();
  const picker = page.getByTestId('project-picker');
  await expect(picker.getByRole('radio', { name: 'ada/shop' })).toBeVisible();
  await expect(picker).toContainText('bob at github.com: GitHub does not accept this token.');
  await picker.getByRole('button', { name: 'Another project, by its address' }).click();
  await picker.getByLabel('Address of the project').fill('https://git.example.org/x/y');
  await picker.getByRole('button', { name: 'Use this address' }).click();
  await expect(picker).toContainText('No account on this server is connected');
  await expect(lead(page).locator('.project')).toContainText('A new project');
  await picker.getByLabel('Address of the project').fill('https://github.com/other/thing');
  await picker.getByRole('button', { name: 'Use this address' }).click();
  await expect(lead(page).locator('.project')).toContainText('Project other/thing on ada at github.com.');
});

test('the keyboard alone is enough', async ({ page }) => {
  isNew();
  await open(page);
  await isOpen(page, 'Subscriptions');
  const to = async (what: Locator) => {
    for (let n = 0; n < 80; n++) {
      if (await what.evaluate((e) => e === document.activeElement).catch(() => false)) return;
      await page.keyboard.press('Tab');
    }
    throw new Error('the keyboard does not get to ' + what);
  };
  const button = (name: string, where: Locator = setup(page)) => where.getByRole('button', { name, exact: true });
  await to(part(page, 'Subscriptions').getByRole('button', { name: 'Other model services' }));
  await page.keyboard.press('Enter');
  await to(part(page, 'Subscriptions').getByRole('button', { name: 'DeepSeek' }));
  await page.keyboard.press('Enter');
  await to(part(page, 'Subscriptions').getByLabel('The key for DeepSeek'));
  await page.keyboard.type('good');
  await page.keyboard.press('Enter');
  await expect(button('Add a subscription')).toBeFocused();
  await to(button('Next'));
  await page.keyboard.press('Enter');
  await expect(step(page, 'Git accounts')).toBeFocused();
  await to(part(page, 'Git accounts').getByRole('button', { name: 'GitHub' }));
  await page.keyboard.press('Space');
  await to(part(page, 'Git accounts').getByRole('button', { name: 'With a token' }));
  await page.keyboard.press('Space');
  await to(part(page, 'Git accounts').getByLabel('Token', { exact: true }));
  await page.keyboard.type('good');
  await page.keyboard.press('Enter');
  await expect(button('Add a Git account')).toBeFocused();
  // Removing asks first, and the cursor stays where the question is.
  await to(button('Remove ada at github.com'));
  await page.keyboard.press('Enter');
  await expect(button('Yes, remove ada at github.com')).toBeFocused();
  await to(button('Keep it'));
  await page.keyboard.press('Enter');
  await expect(button('Remove ada at github.com')).toBeFocused();
  await to(button('Next'));
  await page.keyboard.press('Enter');
  await to(button('Next'));
  await page.keyboard.press('Enter');
  await to(button('Begin'));
  await page.keyboard.press('Enter');
  await to(lead(page).getByRole('textbox'));
  await page.keyboard.type('Repair the login');
  await page.keyboard.press('Enter');
  await expect.poll(() => api.launched.length).toBe(1);
});

test('models at an address of one\'s own', async ({ page }) => {
  isNew();
  await open(page);
  const models = part(page, 'Subscriptions');
  await models.getByRole('button', { name: 'An address of your own' }).click();
  await models.getByLabel('Address').fill('https://nowhere.example.com/v1');
  await models.getByLabel('A name for it').fill('Our models');
  await press(page, 'Connect');
  await expect(models.getByRole('alert')).toContainText('This address does not answer.');
  await models.getByLabel('Address').fill('https://models.example.com/v1');
  await press(page, 'Connect');
  await models.getByLabel('Which model shall your lead use?').selectOption('big');
  await press(page, 'Connect');
  await expect(step(page, 'Subscriptions')).toContainText('Our models');
  await models.getByRole('button', { name: 'Remove Our models' }).click();
  await models.getByRole('button', { name: 'Yes, remove Our models' }).click();
  await expect(step(page, 'Subscriptions')).toContainText('to do');
  expect(api.ownModels).toEqual([]);
});

test('a GitHub of a company is connected at its own address', async ({ page }) => {
  isNew();
  await open(page);
  await step(page, 'Git accounts').click();
  const git = part(page, 'Git accounts');
  await git.getByRole('button', { name: 'GitHub' }).click();
  await git.getByRole('button', { name: 'With a token' }).click();
  await git.getByLabel('Address of your server, if it is not github.com').fill('https://github.example.com');
  await expect(git.getByRole('link', { name: 'Make a token on github.example.com' })).toHaveAttribute('href', /^https:\/\/github\.example\.com\/settings\/personal-access-tokens\/new\?name=Agenity&/);
  const sent = page.waitForRequest((r) => r.url().endsWith('/git-providers') && r.method() === 'POST');
  await git.getByLabel('Token', { exact: true }).fill('good');
  await press(page, 'Save + Connect');
  expect((await sent).postDataJSON()).toMatchObject({ kind: 'github', repo_url: 'https://github.example.com', token: 'good' });
  await expect(step(page, 'Git accounts')).toContainText('github.example.com');
});

test('a place says who can read what runs there, what it costs, and what it needs', async ({ page }, info) => {
  isNew();
  // Agents run in the second one, and there is no room for one more.
  api.ownPlaces = [{ ...CLUSTER, usd_per_hour: 0.0192, by_itself: 'New agents on OpenCode go there by themselves.' },
    { ...CLUSTER, id: 'second', name: 'Full cluster', ready: false, missing: 'Its share of the memory is used up.' }];
  await open(page, 'light');
  await step(page, 'Where agents run').click();
  const place = (name: string) => part(page, 'Where agents run').locator('.place', { has: page.getByRole('checkbox', { name }) });
  await expect(place('This installation')).toContainText('Nobody else can read what runs there. It costs nothing more.');
  await expect(place('This installation')).not.toContainText('No agent can start there now');
  await expect(place('Our cluster')).toContainText('About $0.02 for each hour.');
  await expect(place('Our cluster')).toContainText('New agents on OpenCode go there by themselves.');
  await expect(place('This installation')).not.toContainText('by themselves');
  await expect(place('Kubernetes')).toContainText('No agent can start there now. This installation has no way there. Whoever runs it can set one up.');
  await expect(place('Kubernetes').getByRole('checkbox')).toBeDisabled();
  await expect(place('Full cluster')).toContainText('No agent can start there now. Its share of the memory is used up.');
  await expect(place('Full cluster')).not.toContainText('No agent runs there');
  await page.screenshot({ path: info.outputPath('places.png'), fullPage: true });
  expect(await paleTexts(page, '[data-testid="setup"]')).toEqual([]);
});

test('a lead gets only the places that are ticked, and one stays', async ({ page }) => {
  isNew();
  api.ownPlaces = [{ ...CLUSTER, usd_per_hour: 0.5 }];
  await open(page);
  await step(page, 'Where agents run').click();
  const places = part(page, 'Where agents run');
  await expect(places).toContainText('About $0.5 for each hour.');
  await places.getByRole('checkbox', { name: 'Our cluster' }).click();
  await expect.poll(() => api.chosen.places).toEqual(['here', 'cluster']);
  await places.getByRole('checkbox', { name: 'This installation' }).click();
  await expect.poll(() => api.chosen.places).toEqual(['cluster']);
  await expect(step(page, 'Where agents run')).toContainText('Our cluster');
  await places.getByRole('checkbox', { name: 'Our cluster' }).click();
  await expect(places.getByRole('alert')).toContainText('One place has to stay ticked');
  await expect(places.getByRole('checkbox', { name: 'Our cluster' })).toBeChecked();
});

test('two ticks one right after the other both count', async ({ page }) => {
  isNew();
  api.ownPlaces = [CLUSTER];
  await open(page);
  await step(page, 'Where agents run').click();
  const tick = (name: string) => part(page, 'Where agents run').getByRole('checkbox', { name });
  await expect(tick('This installation')).toBeChecked();
  let says = () => {};
  const later = new Promise<void>((done) => { says = done; });
  await page.route('**/api/v1/setup', async (route) => { await later; await route.continue(); });
  await tick('Our cluster').click();
  await tick('This installation').click();
  says();
  await expect(tick('This installation')).not.toBeChecked();
  await expect(tick('Our cluster')).toBeChecked();
  expect(api.chosen.places).toEqual(['cluster']);
});

test('the settings have the same parts, and the page of the lead follows them', async ({ page }) => {
  api.claude = [CLAUDE];
  api.builtin = false;
  api.providers = [ada];
  await open(page);
  await expect(lead(page).locator('.project')).toContainText('A new project on ada at github.com.');
  await tells(page, 'Git accounts', 'gitlab');
  const git = page.getByTestId('setup-git');
  await git.getByLabel('Token', { exact: true }).fill('good of bob'); // the page of one connector asks nothing that it knows
  await git.getByRole('button', { name: 'Save + Connect' }).click();
  await expect(git.getByRole('listitem').filter({ hasText: 'bob at gitlab.com' })).toBeVisible();
  await tells(page, 'Git accounts');
  await git.getByRole('button', { name: 'Remove ada at github.com' }).click();
  await git.getByRole('button', { name: 'Yes, remove ada at github.com' }).click();
  await expect(git.getByRole('listitem')).toHaveCount(0);
  await go(page, 'Home');
  await expect(lead(page).locator('.project')).toContainText('A new project on bob at gitlab.com.');
});
