// GitHub without a key: a person connects an account there with a few clicks, sees which repositories Agenity
// may work in, and hears what GitHub waits for.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { bar, openSettings } from './page';

let api: StandIn;
let pageErrors: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('one')];
  api.providers = [];
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const HUB = 'https://github.com';
const token = { id: 'github-ada', kind: 'github', repo_url: HUB, login: 'ada', display_name: 'ada at github.com', registered_at: '2026-01-01T00:00:00Z' };
const app = {
  id: 'app:https://github.com#agenity-acme-x1y2z', name: 'agenity-acme-x1y2z[bot]', owner: 'acme', server: 'github.com', organization: true, workflows: false, looked: '2026-01-02T10:00:00Z',
  choose: `${HUB}/organizations/acme/settings/installations/7`, settings: `${HUB}/organizations/acme/settings/apps/agenity-acme-x1y2z`, create: `${HUB}/new?owner=acme`,
  repositories: [{ path: 'acme/shop', page: `${HUB}/acme/shop`, private: true, project: true }, { path: 'acme/website', page: `${HUB}/acme/website` }] as any[],
  trouble: [] as any[], tokens: [] as any[],
};
const account = { ...token, id: app.id, login: app.name, display_name: 'acme at github.com', app: true };
const has = (a: any) => { api.apps = [a]; api.providers = [...api.providers, account]; };

async function open(page: Page, theme: 'dark' | 'light' = 'light') {
  await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
  await page.goto(api.url + '/app/');
  await expect(bar(page)).toBeVisible();
  await openSettings(page, 'Accounts');
}
const git = (page: Page) => page.getByTestId('setup-git');
const row = (page: Page) => git(page).getByRole('listitem').filter({ hasText: 'acme at github.com' }).first();
async function fits(page: Page) {
  expect(await paleTexts(page, '[data-testid="setup-git"]')).toEqual([]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), 'nothing is wider than the screen').toBeLessThanOrEqual(0);
  const small = await git(page).locator('a, button, label.tick, input:not([type=radio], [type=checkbox])').evaluateAll((all) => all.filter((e) => e.getClientRects().length && e.getBoundingClientRect().height < 43.5).map((e) => `${e.textContent} ${e.getBoundingClientRect().height}`));
  expect(small, 'what a finger does not hit').toEqual([]);
}

for (const [size, theme] of [[{ width: 1360, height: 900 }, 'light'], [{ width: 1360, height: 900 }, 'dark'], [{ width: 390, height: 780 }, 'light'], [{ width: 390, height: 780 }, 'dark']] as const) {
  test(`a person connects an organization at GitHub, ${size.width} wide, ${theme}`, async ({ page }, info) => {
    await page.setViewportSize(size);
    const look = async (what: string) => { await page.waitForTimeout(150); await page.screenshot({ path: info.outputPath(`github-${what}-${size.width}-${theme}.png`) }); };
    await open(page, theme);
    await git(page).getByRole('button', { name: 'Add a Git account' }).click();
    await git(page).getByRole('button', { name: 'GitHub' }).click();
    await expect(git(page).getByRole('button', { name: 'With a few clicks' })).toHaveAttribute('aria-pressed', 'true');
    await expect(git(page).getByLabel('Token', { exact: true })).toHaveCount(0);
    await fits(page);

    // From here on with the keyboard alone.
    await git(page).getByRole('radio', { name: 'Those of my own account' }).focus();
    await page.keyboard.press('ArrowDown');
    await expect(git(page).getByRole('radio', { name: 'Those of an organization' })).toBeChecked();
    await git(page).getByRole('button', { name: 'Go to GitHub' }).focus();
    await page.keyboard.press('Enter');
    await expect(git(page).getByRole('alert')).toHaveText('Type the name of the organization first.');
    await git(page).getByLabel('Name of the organization').scrollIntoViewIfNeeded();
    await look('form');
    await fits(page);
    await git(page).getByLabel('Name of the organization').focus();
    await page.keyboard.type('acme');
    api.appNext = { ...app, account };
    await page.keyboard.press('Enter');

    // At GitHub, and back: two clicks, and nothing to copy.
    expect(api.appAsked).toEqual({ server: '', organization: 'acme', from: 'settings' });
    await page.getByRole('link', { name: 'Create' }).click();
    await expect(row(page)).toBeVisible();
    await expect(git(page).getByRole('status')).toHaveText('GitHub is connected.');
    await expect(page).toHaveURL(api.url + '/app/#/settings/accounts');
    await expect(row(page)).toContainText('Agenity may work in 2 repositories of acme.');
    await expect(row(page).getByRole('list', { name: 'Repositories of acme' }).getByRole('listitem').filter({ hasText: 'acme/shop' })).toContainText('a project here');
    await expect(row(page).getByRole('link', { name: 'Add or take away at github.com' })).toHaveAttribute('href', app.choose);
    await expect(row(page).getByRole('button', { name: /token/i })).toHaveCount(0);
    await row(page).scrollIntoViewIfNeeded();
    await look('connected');
    await fits(page);
    await page.reload(); // it is said once
    await expect(row(page)).toContainText('Agenity may work in 2 repositories');
    await expect(git(page).getByText('GitHub is connected.')).toHaveCount(0);
  });
}

test('GitHub does not answer when the person comes back, and nothing is lost', async ({ page }, info) => {
  await open(page);
  await git(page).getByRole('button', { name: 'Add a Git account' }).click();
  await git(page).getByRole('button', { name: 'GitHub' }).click();
  api.appSilent = true;
  api.appNext = { ...app, account };
  await git(page).getByRole('button', { name: 'Go to GitHub' }).click();
  await page.getByRole('link', { name: 'Create' }).click();
  await expect(git(page).getByRole('alert')).toContainText('What you made there is not lost');
  await page.screenshot({ path: info.outputPath('github-silent-back.png') });
  api.appSilent = false;
  await git(page).getByRole('alert').getByRole('link', { name: 'Try again' }).click();
  await expect(row(page)).toContainText('Agenity may work in 2 repositories');
});

test('an address over http is refused beside the form', async ({ page }) => {
  await open(page);
  await git(page).getByRole('button', { name: 'Add a Git account' }).click();
  await git(page).getByRole('button', { name: 'GitHub' }).click();
  await git(page).getByLabel('Address of your server, if it is not github.com').fill('http://git.example.com');
  await git(page).getByRole('button', { name: 'Go to GitHub' }).click();
  await expect(git(page).getByRole('alert')).toContainText('over https://');
  await expect(git(page).getByRole('button', { name: 'Go to GitHub' })).toBeEnabled();
});

const TROUBLES: Record<string, { app: any; says: string; link?: string; to?: string }> = {
  gone: { app: { trouble: [{ kind: 'gone' }] }, says: 'does not know Agenity\'s App of acme any more' },
  away: { app: { repositories: [], trouble: [{ kind: 'away', page: `${HUB}/apps/x/installations/new` }] }, says: 'One step is missing', link: 'Choose the repositories', to: `${HUB}/apps/x/installations/new` },
  suspended: { app: { trouble: [{ kind: 'suspended', page: app.choose }] }, says: 'Agenity is switched off for acme', link: 'Switch it on at GitHub', to: app.choose },
  waits: { app: { trouble: [{ kind: 'waits', lacks: ['workflows', 'issues'], page: app.choose }] }, says: 'has not agreed yet to all that Agenity asks for: tickets, workflows.', link: 'Agree at GitHub', to: app.choose },
  limit: { app: { trouble: [{ kind: 'limit', until: '2026-01-02T11:30:00Z' }] }, says: 'answers no more questions until' },
  silent: { app: { trouble: [{ kind: 'silent' }] }, says: 'does not answer. Your agents go on with the logins that they have' },
  clock: { app: { clock_off: 1500 }, says: 'is 25 minutes behind that of github.com. Agenity goes on all the same.' },
  taken: { app: { repositories: [{ path: 'acme/bank', page: `${HUB}/acme/bank`, project: true, away: true }, ...app.repositories] }, says: 'taken away at GitHub, so its agents have no login' },
};
for (const [name, t] of Object.entries(TROUBLES)) {
  test(`what a person sees when GitHub has trouble: ${name}`, async ({ page }, info) => {
    const narrow = ['gone', 'waits', 'taken'].includes(name);
    await page.setViewportSize(narrow ? { width: 390, height: 780 } : { width: 1360, height: 900 });
    has({ ...app, ...t.app });
    await open(page, narrow ? 'dark' : 'light');
    await expect(row(page)).toContainText(t.says);
    if (t.link) await expect(row(page).getByRole('link', { name: t.link })).toHaveAttribute('href', t.to!);
    await expect(row(page).getByText('Agenity may work in')).toHaveCount(['gone', 'away'].includes(name) ? 0 : 1);
    if (name === 'taken') await expect(row(page)).toContainText('Agenity may work in 2 repositories'); // not in the one that went
    await fits(page);
    await row(page).scrollIntoViewIfNeeded();
    await page.screenshot({ path: info.outputPath(`github-trouble-${name}.png`) });
    if (name === 'gone') {
      await row(page).getByRole('button', { name: 'Connect acme again' }).click();
      await expect(git(page).getByLabel('Name of the organization')).toHaveValue('acme');
    }
  });
}

test('without a container an agent can read the key, and the page says so before GitHub makes one', async ({ page }, info) => {
  await open(page);
  await git(page).getByRole('button', { name: 'Add a Git account' }).click();
  await git(page).getByRole('button', { name: 'GitHub' }).click();
  await expect(git(page).getByText('no container of their own')).toHaveCount(0);
  api.beside = true;
  await page.setViewportSize({ width: 390, height: 780 });
  await page.reload();
  await git(page).getByRole('button', { name: 'Add a Git account' }).click();
  await git(page).getByRole('button', { name: 'GitHub' }).click();
  await expect(git(page)).toContainText('each of them can read the files of Agenity, also the key that GitHub makes now');
  await fits(page);
  await git(page).getByRole('button', { name: 'Go to GitHub' }).scrollIntoViewIfNeeded();
  await page.screenshot({ path: info.outputPath('github-beside.png') });
  await git(page).getByRole('button', { name: 'With a token' }).click();
  await expect(git(page).getByText('no container of their own')).toHaveCount(0);
});

test('what an agent can do although a check is red, and the rule that stops it', async ({ page }) => {
  has(app);
  await open(page);
  await expect(row(page)).toContainText('they can also push to the main branch, merge and approve, although a check is red.');
  await expect(row(page)).toContainText('require the check “Agenity: check” with agenity-acme-x1y2z as its source');
  await expect(row(page)).toContainText('On its free plan GitHub has no such rules for a private repository. Agenity looks itself, too');
  const rules = row(page).getByRole('list', { name: 'Rules of your projects' }).getByRole('link');
  await expect(rules).toHaveText(['Make the rule for acme/shop']); // the other repository is no project
  await expect(rules).toHaveAttribute('href', `${HUB}/acme/shop/settings/rules`);
  api.apps = [{ ...app, repositories: app.repositories.map((r) => ({ ...r, private: false })) }];
  await page.reload();
  await expect(row(page)).toContainText('Agenity looks itself, too');
  await expect(row(page)).not.toContainText('On its free plan');
});

test('the App of somebody else: whose it is, and nothing to change', async ({ page }, info) => {
  has({ ...app, person: 'Bob', mine: false });
  await open(page);
  await expect(row(page)).toContainText('Connected by Bob.');
  await expect(row(page).getByRole('checkbox', { name: /Agents may change workflows/ })).toBeDisabled();
  await expect(row(page)).toContainText('Only Bob and the person whose Agenity this is can change that.');
  await expect(row(page).getByRole('button', { name: /Remove/ })).toHaveCount(0);
  await fits(page);
  await page.screenshot({ path: info.outputPath('github-of-bob.png') });
  api.apps = [{ ...app, person: 'Bob', mine: true }];
  await page.reload();
  await expect(row(page).getByRole('checkbox', { name: /Agents may change workflows/ })).toBeEnabled();
  await expect(row(page).getByRole('button', { name: /Remove/ }).first()).toBeVisible();
});

test('somebody else is signed in when GitHub sends the browser back', async ({ page }) => {
  await open(page);
  await page.goto(api.url + '/app/?settings=accounts&git=other');
  await expect(git(page).getByRole('alert')).toContainText('Somebody else is signed in here than the person who began');
  await expect(git(page).getByRole('alert').getByRole('link', { name: 'Try again' })).toHaveAttribute('href', '/api/v1/git-apps/made');
});

test('many repositories, and what the person allows', async ({ page }) => {
  has({ ...app, all: true, repositories: [...app.repositories, ...Array.from({ length: 10 }, (_, i) => ({ path: `acme/more-${i}`, page: `${HUB}/acme/more-${i}` }))] });
  await open(page);
  await expect(row(page)).toContainText('Agenity may work in all repositories of acme, also in those to come. Now there are 12.');
  const list = row(page).getByRole('list', { name: 'Repositories of acme' }).getByRole('listitem');
  await expect(list).toHaveCount(5);
  await row(page).getByRole('button', { name: 'Show all 12' }).click();
  await expect(list).toHaveCount(12);
  const tick = row(page).getByRole('checkbox', { name: /Agents may change workflows/ });
  await expect(tick).not.toBeChecked();
  await tick.focus();
  await page.keyboard.press('Space');
  await expect.poll(() => api.apps[0].workflows).toBe(true);
  await expect(tick).toBeChecked();
  api.apps = [{ ...api.apps[0], all: false, repositories: [] }];
  await row(page).getByRole('button', { name: 'Look again at acme' }).click();
  await expect(row(page)).toContainText('Agenity may work in no repository of acme now.');
});

test('a token at GitHub: something better is said once, and what still needs it', async ({ page }, info) => {
  api.providers = [token];
  await open(page);
  const better = git(page).getByText('At GitHub your agents can get a login for their own project alone');
  await expect(better).toBeVisible();
  await fits(page);
  await page.screenshot({ path: info.outputPath('github-better.png') });
  await git(page).getByRole('button', { name: 'Change over' }).click();
  await expect(git(page).getByRole('button', { name: 'With a few clicks' })).toHaveAttribute('aria-pressed', 'true');
  await git(page).getByRole('button', { name: 'Close' }).click();
  await git(page).getByRole('button', { name: 'Not now' }).click();
  await expect(better).toHaveCount(0);
  await page.reload();
  await expect(git(page).getByRole('listitem').filter({ hasText: 'ada at github.com' })).toBeVisible();
  await expect(better).toHaveCount(0);

  has({ ...app, tokens: [{ id: token.id, name: token.display_name, projects: ['ada/notes', 'acme/bank'] }] });
  await page.reload();
  await expect(row(page)).toContainText('With the token of ada at github.com still work: ada/notes, acme/bank.');
  // The token is in the environment of agents that run: nobody is led to end it before they have started again.
  api.apps = [{ ...app, tokens: [{ id: token.id, name: token.display_name, projects: [], agents: ['tom', 'eve'] }] }];
  await page.reload();
  await expect(row(page)).toContainText('Some agents have it until they start again: tom, eve.');
  await expect(row(page).getByRole('link', { name: 'End it at github.com' })).toHaveCount(0);
  api.apps = [{ ...app, tokens: [{ id: token.id, name: token.display_name, projects: [] }] }];
  await page.reload();
  await expect(row(page)).toContainText('No project needs the token of ada at github.com any more.');
  await expect(row(page).getByRole('link', { name: 'End it at github.com' })).toHaveAttribute('href', `${HUB}/settings/tokens`);
  await row(page).scrollIntoViewIfNeeded();
  await page.screenshot({ path: info.outputPath('github-token-left.png') });
});
