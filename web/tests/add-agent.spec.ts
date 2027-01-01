// One more agent in a team, started by the person: what it answers for, its name, and the
// program, model and account that it runs on. The lead's page has the same part for those three.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { claudeCode, LINK, signInWindow, signsIn, typesCode } from './claude';
import { addAgent, sheet } from './start';
import { paleTexts } from './contrast';
import { bar, tells } from './page';

let api: StandIn;
let pageErrors: string[];
const claude = [{ id: 'a', label: 'A' }, { id: 'b', label: 'B' }];

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('lead', { team: 'shop', plan: { goal: 'The shop' } }), agent('helper', { team: 'shop' }), agent('other', { team: 'blog' })];
  await claudeCode(page, api);
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

async function open(page: Page, theme: 'dark' | 'light' = 'dark') {
  await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
  await page.goto(api.url + '/app/#agents');
  await expect(bar(page)).toBeVisible();
}
const start = (page: Page) => sheet(page).getByRole('button', { name: 'Start it' });
const role = (page: Page, name: string) => sheet(page).getByRole('checkbox', { name });
const account = (page: Page) => sheet(page).getByLabel('Account for this agent');
const options = (page: Page) => sheet(page).getByRole('button', { name: 'Change the program and the model' });
const program = (page: Page) => sheet(page).getByLabel('Program for this agent');
const model = (page: Page) => sheet(page).getByLabel('Model for this agent');
const starts = async (page: Page) => { await start(page).click(); await expect(sheet(page)).toHaveCount(0); return api.launched.at(-1); };

test('it answers for what the person ticks, and works on the project of the team', async ({ page }) => {
  api.claude = [claude[0]];
  await open(page);
  await addAgent(page, 'shop');
  await expect(sheet(page).getByRole('heading', { name: 'Add an agent to shop' })).toBeVisible();
  await expect(sheet(page)).toContainText('It is Claude Code with Opus 5.6.');
  await expect(sheet(page)).toContainText('It works on the same project as lead.');
  await expect(start(page)).toBeDisabled();
  await expect(sheet(page)).toContainText('Choose what it answers for first.');
  await role(page, 'QA engineer').check();
  await expect(sheet(page).getByLabel('Its name')).toHaveValue('qa');
  await role(page, 'Frontend developer').check();
  await expect(sheet(page).getByLabel('Its name')).toHaveValue('qa'); // the first one gives the name
  expect(await starts(page)).toMatchObject({ name: 'qa', team: 'shop', roles: ['qa-engineer', 'frontend-developer'], beside: 'lead', agent: 'claude-code', account_id: 'a', claude_token_id: 'a', stat_sheet: { model_tier: 'claude-opus-5-6' } });
  // The next sheet begins anew, and for the team that it was opened for.
  await addAgent(page, 'blog');
  await expect(sheet(page)).toContainText('Add an agent to blog');
  await expect(role(page, 'QA engineer')).not.toBeChecked();
  await role(page, 'Backend developer').check();
  expect(await starts(page)).toMatchObject({ name: 'backend', team: 'blog', beside: 'other' });
});

test('what a person has chosen for its role is where it begins, and another choice counts', async ({ page }) => {
  api.claude = [claude[0]];
  api.of.roles.set = { '': { 'qa-engineer/model': { is: 'claude-code claude-haiku-5-5', was: 'size' }, 'tech-lead/model': { is: 'claude-code claude-sonnet-5-6', was: 'size' } } };
  await open(page);
  await addAgent(page, 'shop');
  await expect(sheet(page), 'what leads is not what helps').toContainText('It is Claude Code with Opus 5.6.');
  await role(page, 'QA engineer').check();
  await expect(sheet(page)).toContainText('It is Claude Code with Haiku 5.5.');
  await role(page, 'QA engineer').uncheck();
  await expect(sheet(page)).toContainText('It is Claude Code with Opus 5.6.');
  await role(page, 'QA engineer').check();
  await options(page).click();
  await model(page).selectOption('claude-sonnet-5-6');
  expect(await starts(page)).toMatchObject({ roles: ['qa-engineer'], stat_sheet: { model_tier: 'claude-sonnet-5-6' } });
});

test('the person gives the name, and a taken one is said', async ({ page }) => {
  api.claude = [claude[0]];
  api.sessions.push(agent('qa', { team: 'blog', live: false, coming_back: { state: 'stopped' } }));
  await open(page);
  await addAgent(page, 'shop');
  await role(page, 'QA engineer').check();
  const name = sheet(page).getByLabel('Its name');
  await expect(name).toHaveValue('qa-2');
  for (const [typed, says] of [
    ['qa', 'The name "qa" is taken. Choose another one.'],
    ['my agent', 'A name cannot have a space in it. Try "my-agent".'],
    ['web/api', 'A name cannot have / or \\ in it.'],
    [' ', 'Give it a name.'],
  ]) {
    await name.fill(typed);
    await expect(sheet(page).getByRole('alert')).toHaveText(says);
    await expect(start(page)).toBeDisabled();
  }
  await name.fill('anna');
  await expect(sheet(page).getByRole('alert')).toHaveCount(0);
  await role(page, 'Frontend developer').check();
  await expect(name).toHaveValue('anna');
  expect(await starts(page)).toMatchObject({ name: 'anna' });
});

test('a refused start is told to the end, and the person can try again', async ({ page }) => {
  api.claude = [claude[0]];
  api.failLaunchOf = 'qa';
  api.launchError = 'the account has expired: ' + 'the service gives no answer. '.repeat(8) + 'Remove this account under Settings.';
  await open(page);
  await addAgent(page, 'shop');
  await role(page, 'QA engineer').check();
  await start(page).click();
  await expect(sheet(page).getByRole('alert')).toContainText('Remove this account under Settings.');
  await sheet(page).getByLabel('Its name').fill('tester');
  expect(await starts(page)).toMatchObject({ name: 'tester' });
});

test('a folder whose settings start programs is asked about', async ({ page }) => {
  api.claude = [claude[0]];
  api.untrusted = '/work/repo';
  api.launchError = 'the settings in this folder start programs: hooks (/work/repo/.claude/settings.json, line 4).';
  await open(page);
  await addAgent(page, 'shop');
  await role(page, 'QA engineer').check();
  await start(page).click();
  await expect(sheet(page).getByRole('alert')).toContainText('hooks (/work/repo/.claude/settings.json, line 4)');
  expect(api.sessions).toHaveLength(3);
  await sheet(page).getByRole('button', { name: 'Trust this folder and start' }).click();
  await expect(sheet(page)).toHaveCount(0);
  expect(api.calls.filter((c) => c === 'POST /api/v1/folders/trusted')).toHaveLength(1);
});

const noMemory = 'This installation is too small for one more agent, because all its agents share one memory. Six agents run, and 210 MB of memory are left beside what they need. One more needs 370 MB.';

test('without memory for one more the person reads what holds, and is not offered what would end the others', async ({ page }) => {
  api.claude = [claude[0]];
  api.noMemory = { error: `${noMemory} Until then, stop one that has finished and start this one.`, anyway: false };
  await open(page);
  await addAgent(page, 'shop');
  await role(page, 'QA engineer').check();
  await start(page).click();
  await expect(sheet(page).getByRole('alert')).toContainText(noMemory);
  await expect(sheet(page).getByRole('button', { name: 'Start it anyway' })).toHaveCount(0);
  expect(api.sessions).toHaveLength(3);
  api.noMemory = null;
  await start(page).click();
  await expect(sheet(page)).toHaveCount(0);
});

test('where nobody would be ended for it, it can be started all the same', async ({ page }) => {
  api.claude = [claude[0]];
  api.noMemory = { error: `${noMemory} Until then, stop one that has finished, or start this one all the same: then all of them get slower.`, anyway: true };
  await open(page);
  await addAgent(page, 'shop');
  await role(page, 'QA engineer').check();
  await start(page).click();
  await expect(sheet(page).getByRole('alert')).toContainText('then all of them get slower');
  expect(api.sessions).toHaveLength(3);
  await sheet(page).getByRole('button', { name: 'Start it anyway' }).click();
  await expect(sheet(page)).toHaveCount(0);
  expect(api.sessions).toHaveLength(4);
});

test('one that could read what no agent may starts only after a person has read that', async ({ page }) => {
  api.claude = [claude[0]];
  api.noMemory = { error: 'This agent would run in the container of Agenity itself, and it could read the keys of steps. You can start it here all the same.', anyway: 'reads' };
  await open(page);
  await addAgent(page, 'shop');
  await role(page, 'QA engineer').check();
  await start(page).click();
  await expect(sheet(page).getByRole('alert')).toContainText('it could read the keys of steps');
  expect(api.sessions).toHaveLength(3);
  await sheet(page).getByRole('button', { name: 'Start it anyway' }).click();
  await expect(sheet(page)).toHaveCount(0);
  expect(api.launched.map((l) => l.anyway)).toEqual([undefined, 'reads']);
});

test('it starts once, however often one presses', async ({ page }) => {
  api.claude = [claude[0]];
  api.launchTakes = 700;
  await open(page);
  await addAgent(page, 'shop');
  await role(page, 'QA engineer').check();
  await start(page).click();
  await expect(sheet(page).getByRole('button', { name: 'It is starting…' })).toBeDisabled();
  await sheet(page).getByLabel('Its name').press('Enter');
  await expect(sheet(page)).toHaveCount(0);
  expect(api.launched).toHaveLength(1);
});

test('what cannot be read is said, and read again', async ({ page }) => {
  api.claude = [claude[0]];
  await open(page);
  let broken = true;
  await page.route('**/api/v1/roles', (r) => (broken ? r.fulfill({ status: 500, json: { error: 'the library cannot be read' } }) : r.continue()));
  await addAgent(page, 'shop');
  await expect(sheet(page).getByRole('alert')).toContainText('the library cannot be read');
  broken = false;
  await sheet(page).getByRole('button', { name: 'Try again' }).click();
  await expect(role(page, 'QA engineer')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(sheet(page)).toHaveCount(0);
  expect(api.launched).toEqual([]);
});

// What it runs on has to fit together, whatever the person changes.
test.describe('a changed choice', () => {
  test('of the program drops the account, and the account on the screen is the one that is used', async ({ page }) => {
    api.claude = [...claude];
    await open(page);
    await addAgent(page, 'shop');
    await role(page, 'QA engineer').check();
    await options(page).click();
    await account(page).selectOption('b');
    await program(page).selectOption('aider');
    await expect(start(page)).toBeDisabled();
    await expect(sheet(page)).toContainText('First connect your account.');
    await program(page).selectOption('claude-code');
    await expect(account(page)).toHaveValue(''); // two would do, so the person says which one
    await expect(start(page)).toBeDisabled();
    await account(page).selectOption('b');
    expect(await starts(page)).toMatchObject({ agent: 'claude-code', account_id: 'b' });
  });

  test('of the model drops an account of another provider', async ({ page }) => {
    api.vault = [{ id: 'g1', label: 'first', provider: 'groq-api' }, { id: 'g2', label: 'second', provider: 'groq-api' }];
    await open(page);
    await addAgent(page, 'shop');
    await role(page, 'QA engineer').check();
    await options(page).click();
    await program(page).selectOption('opencode');
    await model(page).selectOption('groq/llama-3.3-70b-versatile');
    await expect(account(page)).toHaveValue('g1'); // the model names the provider
    await model(page).selectOption('cerebras/gpt-oss-120b');
    await expect(account(page)).toHaveCount(0);
    await expect(start(page)).toBeDisabled();
    await model(page).selectOption('groq/llama-3.3-70b-versatile');
    await account(page).selectOption('g2');
    expect(await starts(page)).toMatchObject({ agent: 'opencode', account_id: 'g2', stat_sheet: { model_tier: 'groq/llama-3.3-70b-versatile' } });
  });

  test('of a key for DeepSeek lets OpenCode work with its models', async ({ page }) => {
    await open(page);
    await addAgent(page, 'shop');
    await role(page, 'QA engineer').check();
    await options(page).click();
    await program(page).selectOption('opencode');
    await model(page).selectOption('deepseek/deepseek-flash');
    await expect(start(page)).toBeDisabled();
    await sheet(page).getByRole('button', { name: 'Add a key' }).click();
    await expect(sheet(page).getByRole('link', { name: 'Get a key' })).toHaveAttribute('href', /deepseek\.com/);
    await sheet(page).getByLabel(/^The key for/).fill('bad');
    await sheet(page).getByRole('button', { name: 'Save key' }).click();
    await expect(sheet(page)).toContainText('the key was refused');
    await sheet(page).getByLabel(/^The key for/).fill('good');
    await sheet(page).getByRole('button', { name: 'Save key' }).click();
    expect(await starts(page)).toMatchObject({ agent: 'opencode', account_id: 'key-deepseek-api', stat_sheet: { model_tier: 'deepseek/deepseek-flash' } });
    // The next one begins with it.
    await addAgent(page, 'shop');
    await expect(sheet(page)).toContainText('It is OpenCode with DeepSeek');
  });

  test('of no account is possible where the program uses the sign-in of the machine', async ({ page }) => {
    api.vault = [{ id: 'k', label: 'a key', provider: 'google-api' }];
    await open(page);
    await addAgent(page, 'shop');
    await role(page, 'QA engineer').check();
    await options(page).click();
    await program(page).selectOption('gemini-cli');
    await expect(account(page)).toHaveValue('k'); // the only one there is
    await account(page).selectOption('');
    expect(await starts(page)).toMatchObject({ agent: 'gemini-cli', account_id: '' });
  });

  test('of the account by a new sign-in is used at once', async ({ page }) => {
    api.claude = [claude[0]]; // used up, or the wrong one
    await open(page);
    await addAgent(page, 'shop');
    await role(page, 'QA engineer').check();
    await options(page).click();
    await expect(account(page)).toHaveValue('a');
    await sheet(page).getByRole('button', { name: 'Connect Claude account' }).click();
    await signsIn(page);
    await expect(account(page)).toHaveValue('account-1');
    expect(await starts(page)).toMatchObject({ account_id: 'account-1' });
  });

  test('takes the account that works, and signs in to an ended one again right there', async ({ page }) => {
    api.claude = [{ id: 'account-1', label: 'work', ended: true }, { id: 'account-2', label: 'home' }];
    await open(page);
    await addAgent(page, 'shop');
    await role(page, 'QA engineer').check();
    await options(page).click();
    await expect(account(page)).toHaveValue('account-2');
    await account(page).selectOption('account-1');
    await expect(sheet(page)).toContainText('The Claude sign-in has ended.');
    await expect(start(page)).toBeDisabled();
    await sheet(page).getByRole('button', { name: 'The Claude sign-in has ended. Sign in again' }).click();
    await signsIn(page);
    expect(api.logins).toMatchObject([{ account: 'account-1' }]);
    await expect(account(page)).toHaveValue('account-1');
    expect(await starts(page)).toMatchObject({ account_id: 'account-1' });
  });
});

test('an account whose sign-in has ended is said without a click', async ({ page }) => {
  api.claude = [{ id: 'account-1', label: 'work', ended: true }];
  await open(page);
  await addAgent(page, 'shop');
  await role(page, 'QA engineer').check();
  await expect(sheet(page).getByRole('button', { name: 'The Claude sign-in has ended. Sign in again' })).toBeVisible();
  await expect(start(page)).toBeDisabled();
  await sheet(page).getByRole('button', { name: 'The Claude sign-in has ended. Sign in again' }).click();
  await signsIn(page);
  await expect(start(page)).toBeEnabled();
});

for (const theme of ['dark', 'light'] as const) {
  test(`all of it can be read in the ${theme} theme`, async ({ page }, info) => {
    const pale: string[] = [];
    const look = async (what: string) => {
      await page.mouse.move(0, 0);
      await page.waitForTimeout(150); // colours change with a short transition
      await page.screenshot({ path: info.outputPath(`${theme}-${what}.png`) });
      pale.push(...(await paleTexts(page, '[data-testid="add-agent"]')).map((t) => `${what}: ${t}`));
    };
    api.failLaunchOf = 'qa';
    await open(page, theme);
    await addAgent(page, 'shop');
    await look('add-no-account');
    await sheet(page).getByRole('button', { name: 'Connect Claude account' }).click();
    await typesCode(page, 'bad');
    await expect(signInWindow(page).getByRole('alert')).toBeVisible();
    await page.getByRole('button', { name: 'Try again' }).click();
    await signsIn(page);
    await role(page, 'QA engineer').check();
    await look('add-agent');
    await options(page).click();
    await program(page).selectOption('qwen-code');
    await sheet(page).getByRole('button', { name: 'Add a key' }).click();
    await look('add-options');
    await program(page).selectOption('claude-code');
    await sheet(page).getByLabel('Its name').fill('my agent');
    await look('add-bad-name');
    await sheet(page).getByLabel('Its name').fill('qa');
    await start(page).click();
    await expect(sheet(page).getByRole('alert')).toBeVisible();
    await look('add-refused');
    expect(pale, 'text with a contrast under 4.5 to 1').toEqual([]);
  });
}

test('the costs and the limits stand in the settings', async ({ page }, info) => {
  api.economy = {
    now: '2026-01-01T10:00:00Z', hands_over_by_itself: true,
    subscriptions: [
      { id: 'a', name: 'work', five_hours: { used_per_cent: 62.4, fresh_again: '2026-01-01T13:00:00Z', lasts_minutes: 40 }, week: { used_per_cent: 30, fresh_again: '2026-01-04T13:00:00Z' }, agents: ['lead'] },
      { id: 'b', name: 'home', takes_over_next: true },
    ],
    agents: [{ name: 'lead', roles: ['tech-lead'], program: 'claude-code', model: 'claude-opus-5-6', runs: true, worth_usd: 3.5 }, { name: 'helper', program: 'opencode', model: 'deepseek/deepseek-flash', runs: true, usd_used: 0.4, usd_most: 2 }],
  };
  await open(page, 'light');
  await tells(page, 'Costs and limits');
  await expect(page.getByRole('region', { name: 'work', exact: true })).toContainText('62 % used');
  await expect(page.getByRole('region', { name: 'work', exact: true })).toContainText('lasts about 40 minutes at this speed');
  await expect(page.getByRole('region', { name: 'home' })).toContainText('takes over next');
  await expect(page.getByRole('row', { name: /^helper/ })).toContainText('$0.40 of $2.00');
  await expect(page.getByRole('row', { name: /^Tech Lead/ })).toContainText(/Tech lead.*\$3\.50/);
  await page.screenshot({ path: info.outputPath('costs.png') });
  expect(await paleTexts(page, '#content')).toEqual([]);
});

test.describe('on a phone', () => {
  test.use({ viewport: { width: 360, height: 640 }, hasTouch: true, isMobile: true });

  // Safari and Chrome make only the visible part of the page smaller, an app's page is itself smaller.
  for (const kind of ['over the page', 'beside the page']) {
    test(`the field one writes in is seen, with the keyboard ${kind}, and it ends at the agent it started`, async ({ page }, info) => {
      api.claude = [claude[0]];
      await page.addInitScript(() => {
        const v = Object.assign(new EventTarget(), { height: 640, width: 360, offsetTop: 0, offsetLeft: 0, scale: 1 });
        Object.defineProperty(window, 'visualViewport', { value: v });
        Object.assign(window, { sees: (height: number) => { v.height = height; v.dispatchEvent(new Event('resize')); } });
      });
      const sees = async (height: number) => {
        if (kind === 'beside the page') await page.setViewportSize({ width: 360, height });
        await page.evaluate((h) => (window as any).sees(h), height);
      };
      await open(page);
      await addAgent(page, 'shop');
      await role(page, 'QA engineer').tap();
      await page.screenshot({ path: info.outputPath('add-phone.png') });
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      const name = sheet(page).getByLabel('Its name');
      await name.tap();
      await sees(260);
      await expect.poll(async () => { const b = (await name.boundingBox())!; return b.y >= 0 && b.y + b.height <= 260; }).toBe(true);
      await name.fill('tester');
      await sees(640);
      await start(page).tap();
      await expect(sheet(page)).toHaveCount(0);
      await expect(page.getByRole('button', { name: /^tester\b.*Choose somebody else$/ }), 'it stands in the head').toBeVisible();
      await expect(page.locator('.xterm')).toBeVisible();
    });
  }

  test('shows the whole window of a sign-in to Claude, and a finger opens the link', async ({ page, context }, info) => {
    await open(page);
    await addAgent(page, 'shop');
    await sheet(page).getByRole('button', { name: 'Connect Claude account' }).click();
    await expect(signInWindow(page).locator('.xterm-rows')).toContainText('Paste code here');
    await page.screenshot({ path: info.outputPath('claude.png') });
    for (const name of ['Cancel', 'Paste the code']) await expect(signInWindow(page).getByRole('button', { name })).toBeInViewport({ ratio: 1 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await context.route(LINK, (route) => route.fulfill({ body: 'the page of Anthropic' }));
    const opens = context.waitForEvent('page');
    const line = (await signInWindow(page).locator('.xterm-rows > div', { hasText: LINK.slice(0, 20) }).boundingBox())!;
    await page.touchscreen.tap(line.x + 60, line.y + line.height / 2);
    expect((await opens).url()).toBe(LINK);
  });
});
