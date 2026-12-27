// What the page says when an agent runs and does not answer (its Claude sign-in has ended,
// the plan's limit is reached), and when the workspace itself does not answer.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { teamByHand } from './start';
import { paleTexts } from './contrast';
import { claudeCode, signInWindow, signsIn } from './claude';

let api: StandIn;
let pageErrors: string[];

// The person sits in Muscat, whatever the zone of the machine is.
test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });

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

const ENDED = 'The Claude sign-in has ended.';
const SILENT = 'The workspace does not answer, trying again';
const ADDRESS = 'person@example.com';
const work = (extra: object = {}) => ({ id: 'account-1', label: ADDRESS, email: ADDRESS, plan: 'max', ...extra });
const signIn = { claude_account: 'account-1', halt: { kind: 'sign_in', answered: '2026-06-01T07:30:00Z' } };

async function open(page: Page) {
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.goto(api.url + '/app/');
  await expect(page.locator('.topbar')).toBeVisible();
}
const row = (page: Page, name: string) => page.locator('.srow', { hasText: name });
const line = (page: Page) => page.locator('.top-line');
async function accounts(page: Page) {
  await page.getByLabel('Account menu').click();
  await page.getByRole('menuitem', { name: 'Settings' }).click();
  await page.getByRole('button', { name: 'Accounts & Providers' }).click();
}

test.describe('the Claude sign-in of an agent has ended', () => {
  test('the page says it, the person signs in again right there, and the words go away by themselves', async ({ page }) => {
    api.sessions = [agent('one', signIn), agent('three')];
    api.claude = [work({ ended: true })];
    await open(page);
    await expect(row(page, 'one')).toContainText('Sign-in ended');
    await expect(row(page, 'three')).not.toContainText('Sign-in ended');
    await expect(page.locator('.sess-count')).toContainText('1 live');
    await expect(line(page)).toContainText(ENDED);

    await line(page).getByRole('button', { name: 'Sign in again' }).click();
    await expect(signInWindow(page)).toContainText(`Sign in to the same account: ${ADDRESS}`);
    await signsIn(page);
    api.sessions = [agent('one'), agent('three')];
    await expect(line(page)).toHaveCount(0);
    await expect(page.getByText('Sign-in ended')).toHaveCount(0);
    await expect(page.locator('.sess-count')).toContainText('2 live');
    expect(api.logins).toMatchObject([{ account: 'account-1', signed_in: true }]);
  });

  test('Details says it and what to do', async ({ page }) => {
    api.sessions = [agent('one', signIn)];
    await open(page);
    await details(page, 'one');
    await expect(inspector(page)).toContainText('Sign-in ended');
    await expect(inspector(page)).toContainText('The agent goes on after you sign in again.');
    await expect(inspector(page).getByText('LIVE', { exact: true })).toHaveCount(0);
  });

  test('it is said about an agent that cannot start because of it, too', async ({ page }) => {
    const waits = { ...signIn, paused: true /* by a version before 0.13.0 */, live: false, coming_back: { state: 'waiting', reason: 'no Claude sign-in works here', next_try: '2099-01-01T00:00:00Z' } };
    api.sessions = [agent('one', waits), agent('two', { live: false, coming_back: { state: 'stopped' } })];
    api.messages = [{ id: 'm', author: 'operator', body: 'are you there?', kind: 'post', mentions: [], recipients: ['one'], team: 'default', created_at: '2026-06-01T07:45:00Z', delivered: ['one'] }];
    await open(page);
    await expect(line(page)).toContainText('The Claude sign-in has ended.');
    await expect(row(page, 'one')).toContainText('Sign-in ended');
    await expect(row(page, 'two')).toContainText('Stopped');
    await details(page, 'one');
    await expect(inspector(page)).toContainText('Sign in again, then it starts by itself.');
    await expect(inspector(page)).toContainText('Sign-in ended');
    await page.getByRole('tab', { name: 'Talk' }).click();
    await expect(page.getByText('No answer yet from one: the Claude sign-in has ended.')).toBeVisible();
    await line(page).getByRole('button', { name: 'Sign in again' }).click();
    await signsIn(page);
    expect(api.logins).toMatchObject([{ account: 'account-1' }]);
  });
});

test('an agent on another computer shows its place, and what it waits for', async ({ page }) => {
  const at = (state: string, says = '') => ({ where: 'kubernetes', branch: 'agenity/one', far: { place: 'Kubernetes', state, says } });
  const says = 'Somebody has to sign in to Claude in its terminal.';
  api.sessions = [agent('one', at('sign_in', says)), agent('two')];
  await open(page);
  await expect(row(page, 'one')).toContainText('Sign in to Claude');
  await expect(row(page, 'two')).not.toContainText('Kubernetes');
  await details(page, 'one');
  await expect(inspector(page)).toContainText(says);
  api.sessions = [agent('one', at('runs')), agent('two')];
  await expect(row(page, 'one')).toContainText('· Kubernetes');
  await expect(inspector(page)).toContainText('Runs on');
  await expect(inspector(page)).not.toContainText(says);
});

test('the limit of the plan is told in the time of the person, until the agent goes on', async ({ page }) => {
  await page.clock.setFixedTime(new Date('2026-06-01T08:00:00Z'));
  const limit = (until: string) => ({ halt: { kind: 'limit', until, answered: '2026-06-01T07:30:00Z' } });
  api.sessions = [agent('one', limit('2026-06-01T11:08:00Z')), agent('three', limit('2026-06-02T11:08:00Z'))];
  await open(page);
  await expect(row(page, 'one')).toContainText('Limit reached, free again at 15:08');
  await expect(row(page, 'three')).toContainText('Limit reached, free again on Tue');
  await expect(line(page), 'nothing to connect').toHaveCount(0);
  await details(page, 'one');
  await expect(inspector(page)).toContainText('Limit reached, free again at 15:08. The agent goes on by itself then.');
  api.sessions = [agent('one'), agent('three')];
  await expect(page.getByText('Limit reached')).toHaveCount(0);
});

for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 700 }]) {
  test(`a workspace without agents says how to begin, ${size.width} wide`, async ({ page }, info) => {
    await page.setViewportSize(size);
    api.sessions = [];
    await open(page);
    const start = page.getByTestId('ws-start');
    await expect(start).toContainText('What do you want to get done?');
    await expect(page.getByText('pick agent')).toHaveCount(0);
    await page.screenshot({ path: info.outputPath('start.png') });
    expect(await paleTexts(page, '[data-testid="ws-start"]')).toEqual([]);
    await expect(start.getByRole('textbox')).toBeInViewport({ ratio: 1 });
    await start.getByRole('button', { name: 'Put a team together yourself' }).click();
    await expect(page.getByText('What kind of workspace?')).toBeVisible();
    await page.getByRole('button', { name: 'close', exact: true }).click();
    api.sessions = [agent('one')];
    await expect(start).toHaveCount(0, { timeout: 15_000 });
    await expect(page.locator('.srow, .term-pane').first()).toBeVisible();
  });
}

test('the first page comes back when the last agent is gone for good, not while one starts again', async ({ page }) => {
  test.slow();
  api.sessions = [agent('one')];
  await open(page);
  await expect(page.locator('.term-pane')).toHaveCount(1);
  api.sessions = [];
  await expect(page.locator('.srow')).toHaveCount(0, { timeout: 10_000 });
  await page.waitForTimeout(6000);
  await expect(page.getByTestId('ws-start')).toHaveCount(0);
  await expect(page.getByTestId('ws-start')).toBeVisible({ timeout: 20_000 });
});

test('a number in Talk leads to the repository of the team, and only an address of the web is a link', async ({ page }) => {
  const web = 'https://github.com/example/one', at = '2026-06-01T07:00:00Z';
  api.sessions = [agent('one')];
  const says = (id: string, repo?: string) =>
    ({ id, author: 'one', body: `${id} sees #12`, kind: 'post', mentions: [], recipients: [], team: 'default', created_at: at, team_github_url: repo });
  api.messages = [says('good', web), says('none'), says('quote', web + '" onmouseover="window.hit=1" x="'), says('tag', web + '"><img src=x onerror="window.hit=1">'), says('script', 'javascript:window.hit=1//')];
  await open(page);
  await page.getByRole('tab', { name: 'Talk' }).click();
  const row = (id: string) => page.getByTestId('transcript-row').filter({ hasText: `${id} sees #12` });
  await expect(row('good').locator('a.ticket')).toHaveAttribute('href', web + '/issues/12');
  for (const id of ['none', 'quote', 'tag', 'script']) {
    await expect(row(id), id).toBeVisible();
    await expect(row(id).locator('a.ticket, img, [onmouseover]'), id).toHaveCount(0);
    await row(id).hover();
  }
  expect(await page.evaluate(() => (window as any).hit)).toBeUndefined();
});

test('Talk says at a message that it is not answered, and why', async ({ page }) => {
  await page.clock.setFixedTime(new Date('2026-06-01T08:00:00Z'));
  const said = (id: string, created_at: string, delivered: string[]) =>
    ({ id, author: 'operator', body: `message ${id}`, kind: 'post', mentions: [], recipients: delivered, team: 'default', created_at, delivered });
  api.sessions = [agent('one', signIn), agent('two', signIn), agent('three'), agent('seven77', { halt: { kind: 'limit', until: '2026-06-01T11:08:00Z' } })];
  api.messages = [said('early', '2026-06-01T07:00:00Z', ['one']), said('late', '2026-06-01T07:45:00Z', ['one', 'two', 'three', 'seven77'])];
  await open(page);
  await page.getByRole('tab', { name: 'Talk' }).click();
  const became = (id: string) => page.getByTestId('transcript-row').filter({ hasText: `message ${id}` }).getByTestId('became');
  await expect(became('early')).toHaveText(['delivered to one']);
  await expect(became('late')).toHaveText([
    'delivered to one, two, three, seven77',
    'No answer yet from one, two: the Claude sign-in has ended. Sign in again to get it.',
    'No answer yet from seven77: the limit of the Claude plan is reached, free again at 15:08.',
  ]);
  api.sessions = [agent('one'), agent('two'), agent('three'), agent('seven77')];
  await expect(became('late')).toHaveText(['delivered to one, two, three, seven77']);
});

test.describe('Settings, Accounts & Providers', () => {
  test('an agent gets another model of its program', async ({ page }) => {
    api.sessions = [agent('one'), agent('three', { agent: 'opencode', stat_sheet: { model_tier: 'groq/an-older-one' } })];
    api.vault = [{ id: 'd', label: 'mine', provider: 'deepseek-api' }];
    await open(page);
    const settings = async (name: string) => {
      await page.getByLabel(`More for ${name}`).click();
      await page.getByRole('menuitem', { name: 'Agent settings' }).click();
      await page.getByRole('button', { name: '🎮 Skills' }).click();
    };
    const model = page.locator('label', { hasText: /^Model/ }).locator('select');
    await settings('three');
    await expect(model).toHaveValue('groq/an-older-one'); // the register does not know it, and it stays
    await model.selectOption('deepseek/deepseek-flash');
    const saved = page.waitForRequest((r) => r.url().endsWith('/sessions/three/stat-sheet'));
    const again = page.waitForRequest((r) => r.url().endsWith('/sessions/three/restart')); // it reads its model when it starts
    await page.getByRole('button', { name: 'Save and restart' }).click();
    expect((await saved).postDataJSON().model_tier).toBe('deepseek/deepseek-flash');
    await again;
    await page.locator('.modal').getByRole('button', { name: '×' }).click();

    await settings('one'); // Claude Code has other ones
    await model.selectOption('claude-sonnet-5-6');
    await expect(model.locator('option', { hasText: 'DeepSeek' })).toHaveCount(0);
  });

  test('a key for a source of models and an ioGrid account are stored here', async ({ page }) => {
    await open(page);
    await accounts(page);
    const models = page.getByRole('region', { name: 'Subscriptions' }), places = page.getByRole('region', { name: 'Where agents run' });
    await models.getByRole('button', { name: 'Other model services' }).click();
    await models.getByRole('button', { name: 'DeepSeek' }).click();
    await models.getByLabel('The key for DeepSeek').fill('bad');
    await models.getByRole('button', { name: 'Save key' }).click();
    await expect(models.getByRole('alert')).toContainText('the key was refused');
    await models.getByLabel('The key for DeepSeek').fill('good');
    await models.getByRole('button', { name: 'Save key' }).click();
    await expect(entry(page, 'DeepSeek')).toBeVisible();
    await expect(places).toContainText('No agent runs there yet');
    await places.getByRole('button', { name: 'Connect your ioGrid account' }).click();
    await places.getByLabel('The key for ioGrid').fill('good');
    await places.getByRole('button', { name: 'Save key' }).click();
    await expect(places.locator('.entry', { hasText: 'ioGrid' })).toContainText('Connected');
    expect(api.vault.map((v) => v.provider)).toEqual(['deepseek-api', 'iogrid-api']);
  });

  const entry = (page: Page, text: string) => page.locator('.entry', { hasText: text });

  test('has each Claude account, and says which one needs a new sign-in', async ({ page }) => {
    api.claude = [work(), { id: 'account-2', label: 'home', name: 'home', email: 'home@example.com', ended: true }, { id: 'host', label: 'This computer' }];
    await open(page);
    await accounts(page);
    await expect(entry(page, ADDRESS)).toContainText('Connected');
    await expect(entry(page, ADDRESS)).toContainText('max plan');
    await expect(entry(page, 'This computer')).toContainText('Connected');
    await expect(entry(page, 'home')).toContainText('home@example.com');
    await expect(entry(page, 'home')).toContainText('Sign-in ended');
    await entry(page, 'home').getByRole('button', { name: 'Sign in to home again' }).click();
    await expect(signInWindow(page)).toContainText('Sign in to the same account: home (home@example.com)');
    await signsIn(page);
    expect(api.logins).toMatchObject([{ account: 'account-2' }]);
    await expect(entry(page, 'home')).toContainText('Connected');
  });

  test('has a way to connect a first one, and one more', async ({ page }) => {
    await open(page);
    await accounts(page);
    const models = page.getByRole('region', { name: 'Subscriptions' });
    await models.getByRole('button', { name: 'Claude' }).click();
    await signsIn(page);
    await expect(entry(page, 'work')).toContainText('Connected');
    await models.getByRole('button', { name: 'Add a subscription' }).click();
    await models.getByRole('button', { name: 'Claude' }).click();
    await expect(signInWindow(page)).toBeVisible();
  });

  test('removes one, but not that of this computer, and says why one cannot go', async ({ page }) => {
    api.claude = [work(), { id: 'host', label: 'This computer' }];
    api.accountInUse = 'The agent anna works with it.';
    await open(page);
    await accounts(page);
    await expect(entry(page, 'This computer').getByRole('button')).toHaveText(['Sign in again']);
    const remove = async () => {
      await entry(page, ADDRESS).getByRole('button', { name: `Remove ${ADDRESS}` }).click();
      await entry(page, ADDRESS).getByRole('button', { name: `Yes, remove ${ADDRESS}` }).click();
    };
    await remove();
    await expect(entry(page, ADDRESS).getByRole('alert')).toHaveText('The agent anna works with it.');
    api.accountInUse = '';
    await remove();
    await expect(entry(page, ADDRESS)).toHaveCount(0);
  });
});

test.describe('the wizard', () => {
  const next = (page: Page) => page.getByRole('button', { name: 'Next →' }).click();
  async function toAccounts(page: Page, type = 'claude-code') {
    await teamByHand(page);
    await page.locator('.card', { hasText: 'Solo' }).click();
    await next(page);
    await page.locator('.card', { hasText: 'Built-in' }).click();
    await page.locator('#new-sb').fill('my-sandbox');
    await next(page);
    await expect(page.locator('.skills-grid')).toBeVisible();
    await next(page);
    await page.getByLabel('Agent type for generalist').selectOption(type);
    await next(page);
  }
  const checks = async (page: Page) => {
    await next(page);
    return page.locator('.preflight-details');
  };

  test('says that the sign-in has ended, before the team starts', async ({ page }) => {
    api.claude = [work({ ended: true })];
    await open(page);
    await toAccounts(page);
    await expect(page.getByRole('button', { name: 'The Claude sign-in has ended. Sign in again' })).toBeVisible();
    await expect(page.locator('.state.miss')).toContainText('Sign in again before you start the team');
    await expect(page.getByText('have an account selected')).toHaveCount(0);
    const said = await checks(page);
    await expect(said.getByText('The Claude sign-in has ended'), 'seen without a click').toBeVisible();
    await expect(said).not.toContainText('Claude account connected');
    await expect(page.locator('.next.launch')).toBeDisabled();
  });

  test('takes the account that works, and signs in to one again right there', async ({ page }) => {
    api.claude = [work({ ended: true }), { id: 'account-2', label: 'home' }];
    await open(page);
    await toAccounts(page);
    const select = page.locator('.row', { hasText: 'claude-code' }).locator('select');
    await expect(select).toHaveValue('account-2');
    await select.selectOption('account-1');
    await page.getByRole('button', { name: 'The Claude sign-in has ended. Sign in again' }).click();
    await signsIn(page);
    expect(api.logins).toMatchObject([{ account: 'account-1' }]);
    await expect(page.locator('.state.ok')).toBeVisible();
    await expect(select).toHaveValue('account-1');
  });

  test('says that an account is connected only when it is', async ({ page }) => {
    api.claude = [work()];
    await open(page);
    await toAccounts(page);
    await expect(await checks(page)).toContainText('Claude account connected');
    await expect(page.locator('.next.launch')).toBeEnabled();
  });

  test('says nothing about a key, which nobody has tried', async ({ page }) => {
    api.vault = [{ id: 'k', label: 'a key', provider: 'dashscope-api' }];
    await open(page);
    await toAccounts(page, 'qwen-code');
    const said = await checks(page);
    await expect(said).toContainText('agent slots ready');
    await expect(said).not.toContainText(/account/i);
  });
});

test.describe('while the workspace does not answer', () => {
  const away = { 'is gone': (res: any) => res.destroy(), 'has a gate in front that finds nobody': (res: any) => { res.writeHead(502); res.end(); } };
  for (const [how, answer] of Object.entries(away)) {
    test(`no agent is live, and that ends by itself (it ${how})`, async ({ page }) => {
      api.sessions = [agent('one'), agent('three')];
      await open(page);
      await expect(page.locator('.sess-count')).toContainText('2 live');
      await expect(page.locator('.srow-dot.live')).toHaveCount(2);
      api.instead = answer;
      await expect(line(page)).toHaveText(SILENT, { timeout: 15_000 });
      await expect(page.locator('.sess-count')).toContainText('0 live');
      await expect(page.locator('.srow-dot.live')).toHaveCount(0);
      await expect(page.locator('.srow'), 'the agents stay in the list').toHaveCount(2);
      api.instead = null;
      await expect(line(page)).toHaveCount(0, { timeout: 15_000 });
      await expect(page.locator('.sess-count')).toContainText('2 live');
      await expect(page.locator('.srow-dot.live')).toHaveCount(2);
    });
  }

  test('a gate that ends the session of the person is not that', async ({ page }) => {
    api.auth = 'none';
    api.sessions = [agent('one', signIn)];
    await page.goto(api.url + '/app/');
    await expect(line(page)).toContainText(ENDED);
    api.instead = (res) => { res.writeHead(401); res.end(); };
    await expect(page.getByText(/sign in again/i).first()).toBeVisible({ timeout: 15_000 });
    await expect(page.getByText(SILENT)).toHaveCount(0);
  });
});

const inspector = (page: Page) => page.locator('.inspector');
async function details(page: Page, name: string) {
  await row(page, name).click();
}
