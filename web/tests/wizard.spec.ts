// The dashboard and its wizard in a real browser (#770). It needs only the built
// page: `npm run build && npm run test:page`.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';

let api: StandIn;
let pageErrors: string[];

test.beforeEach(async ({ page }) => {
  api = await standIn();
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

async function open(page: Page, theme: 'dark' | 'light' = 'dark') {
  await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
  await page.goto(api.url + '/app/');
  await expect(page.locator('.topbar')).toBeVisible();
}
const next = (page: Page) => page.getByRole('button', { name: 'Next →' }).click();

/** Opens the wizard and goes to the step with the accounts. */
async function toAccounts(page: Page, shape = 'Solo') {
  await page.getByTitle('Spawn agents').click();
  await page.locator('.card', { hasText: shape }).click();
  await next(page);
  await page.locator('.card', { hasText: 'Built-in' }).click();
  await page.locator('#new-sb').fill('my-sandbox');
  await next(page);
  await expect(page.locator('.skills-grid')).toBeVisible();
  await next(page);
  await next(page);
  await expect(page.locator('.stage4 .state')).toBeVisible();
}

for (const theme of ['dark', 'light'] as const) {
  test(`every step of the wizard can be read in the ${theme} theme`, async ({ page }, info) => {
    test.slow();
    const pale: string[] = [];
    let n = 0;
    const look = async (what: string) => {
      await page.mouse.move(0, 0);
      await page.waitForTimeout(150); // colours change with a short transition
      n += 1;
      await page.screenshot({ path: info.outputPath(`${theme}-${String(n).padStart(2, '0')}-${what}.png`) });
      pale.push(...(await paleTexts(page, '.wiz')).map((t) => `${what}: ${t}`));
    };
    api.sessions = [agent('qa')]; // one name of the team is taken
    api.failLaunchOf = 'frontend';
    api.launchTakes = 700;
    await open(page, theme);

    await page.getByTitle('Spawn agents').click();
    await page.locator('.card', { hasText: 'Trio' }).click();
    await look('1-shape');

    await next(page);
    await look('2-repo');
    await page.locator('.card', { hasText: 'GitLab' }).click();
    await page.getByPlaceholder('paste here').fill('x');
    await page.getByRole('button', { name: 'Save + Connect' }).click();
    await expect(page.locator('.connect-error')).toBeVisible();
    await look('2-repo-token-refused');
    await page.locator('.card', { hasText: 'GitHub' }).click();
    await page.locator('.repo', { hasText: 'two' }).click();
    await look('2-repo-tree');
    await page.locator('.card', { hasText: 'Built-in' }).click();
    await page.locator('#new-sb').fill('A');
    await look('2-repo-bad-name');
    await page.locator('#new-sb').fill('my-sandbox');
    await look('2-repo-sandbox');

    await next(page);
    await expect(page.locator('.skills-grid')).toBeVisible();
    await look('3-skills');

    await next(page);
    await page.getByLabel('Agent type for qa').selectOption('qwen-code');
    await look('4-agents');

    await next(page);
    await page.getByRole('button', { name: '+ Add key' }).click();
    await page.locator('.keyfield').fill('x');
    await page.getByRole('button', { name: 'Save key' }).click();
    await expect(page.locator('.stage4 .err')).toBeVisible();
    await look('5-accounts-missing');
    await page.getByRole('button', { name: '+ Connect Claude account' }).click();
    await page.getByPlaceholder('e.g. abc123#xyz789').fill('bad');
    await page.getByRole('button', { name: 'Save + Connect' }).click();
    await expect(page.locator('.connect-error')).toBeVisible();
    await look('5-accounts-sign-in-failed');
    await page.getByPlaceholder('e.g. abc123#xyz789').fill('good');
    await page.getByRole('button', { name: 'Save + Connect' }).click();
    await expect(page.locator('.claude-connect')).toHaveCount(0);
    // A type with one agent and a type with two: back to one type for all.
    await page.getByRole('button', { name: '← Back' }).click();
    await page.getByLabel('Agent type for qa').selectOption('claude-code');
    await next(page);
    await expect(page.locator('.state.ok')).toBeVisible();
    await look('5-accounts-ready');

    await next(page);
    await expect(page.locator('.collision-banner')).toBeVisible();
    await expect(page.locator('.coverage-note')).toBeVisible();
    await page.locator('.preflight-details summary').click();
    await look('6-launch');
    await page.locator('.next.launch').click();
    await expect(page.locator('.status-spawning')).toBeVisible();
    await look('6-launch-under-way');
    await expect(page.locator('.status-failed')).toBeVisible();
    await expect(page.locator('.next.launch')).toHaveText(/Retry 1 failed/);
    await look('6-launch-one-failed');

    expect(pale, 'text with a contrast under 4.5 to 1').toEqual([]);
  });
}

test.describe('the sign-in helper ends when the person leaves', () => {
  const cancels = () => api.calls.filter((c) => c.includes('/login-cancel/'));
  const connect = async (page: Page) => {
    await open(page);
    await toAccounts(page);
    await page.getByRole('button', { name: '+ Connect Claude account' }).click();
  };
  const cancelled = (name: string) => expect.poll(cancels).toEqual(['POST /api/v1/claude-tokens/login-cancel/' + name]);

  test('by closing the wizard', async ({ page }) => {
    await connect(page);
    await expect(page.locator('.url-block a')).toBeVisible();
    await page.getByLabel('close', { exact: true }).click();
    await cancelled('helper-1');
  });
  test('by going back a step', async ({ page }) => {
    await connect(page);
    await expect(page.locator('.url-block a')).toBeVisible();
    await page.getByRole('button', { name: '← Back' }).click();
    await cancelled('helper-1');
  });
  test('by leaving the page', async ({ page }) => {
    await connect(page);
    await expect(page.locator('.url-block a')).toBeVisible();
    await page.goto(api.url + '/favicon.svg');
    await cancelled('helper-1');
  });
  test('before the daemon answered', async ({ page }) => {
    api.beginTakes = 500;
    await connect(page);
    await page.getByLabel('close', { exact: true }).click();
    expect(cancels()).toEqual([]);
    await cancelled('helper-1');
  });
  test('but a finished sign-in is left alone', async ({ page }) => {
    await connect(page);
    await page.getByPlaceholder('e.g. abc123#xyz789').fill('good');
    await page.getByRole('button', { name: 'Save + Connect' }).click();
    await expect(page.locator('.state.ok')).toBeVisible();
    await page.getByLabel('close', { exact: true }).click();
    await page.waitForTimeout(300);
    expect(cancels()).toEqual([]);
  });
});

test.describe('terminals', () => {
  let connected: Map<object, string>; // open connection → name of its agent
  test.beforeEach(async ({ page }) => {
    connected = new Map();
    await page.routeWebSocket(/\/attach/, (ws) => {
      const name = ws.url().split('/').at(-2)!;
      connected.set(ws, name);
      ws.send(`I am ${name}\r\n`);
      ws.onClose(() => { connected.delete(ws); ws.close(); }); // the page hears of the end only from here
    });
  });
  const connections = () => [...connected.values()].reduce<Record<string, number>>((n, name) => ({ ...n, [name]: (n[name] || 0) + 1 }), {});

  test('an agent is opened, changed and closed without an error', async ({ page }) => {
    api.sessions = [agent('one'), agent('three')];
    await open(page);
    await expect(page.locator('.term-pane .xterm')).toHaveCount(2);
    await expect.poll(connections).toEqual({ one: 1, three: 1 });

    // Change the agent of a pane.
    await page.locator('.agent-pill', { hasText: 'one' }).click();
    await page.locator('.agent-menu .menu-item', { hasText: 'three' }).click();
    await expect.poll(connections).toEqual({ three: 2 });

    // Close a pane.
    await page.locator('.leaf', { has: page.locator('.term-pane') }).first().getByLabel('Close pane').click();
    await expect.poll(connections).toEqual({ three: 1 });

    // An agent ends while its pane is open.
    api.sessions = [agent('one')];
    await expect(page.locator('.agent-pill .status')).toHaveCount(0, { timeout: 6000 });
  });

  test('a pane keeps one connection when the theme changes', async ({ page }) => {
    api.sessions = [agent('one')];
    await open(page);
    await expect.poll(connections).toEqual({ one: 1 });
    await page.getByLabel('Toggle theme').click();
    await page.waitForTimeout(1500); // a dropped connection is opened again after half a second
    expect(connections()).toEqual({ one: 1 });
  });

  test('a new pane takes the first agent that runs', async ({ page }) => {
    await open(page);
    await page.getByLabel('Add workspace').click();
    await expect(page.locator('.term-pane')).toHaveCount(1);
    api.sessions = [agent('one')];
    await expect.poll(connections, { timeout: 6000 }).toEqual({ one: 1 });
    await expect(page.locator('.term-pane .xterm')).toHaveCount(1);
    await expect(page.locator('.agent-pill .aname')).toHaveText('one');
    // It stays with that agent when others come.
    api.sessions = [agent('a'), agent('one')];
    await expect(page.locator('.srow')).toHaveCount(2, { timeout: 6000 });
    expect(connections()).toEqual({ one: 1 });
  });

  test('a pane that is gone opens no terminal', async ({ page }) => {
    const release = api.holdFile('xterm');
    api.sessions = [agent('one'), agent('three')];
    await open(page);
    await expect(page.locator('.term-pane')).toHaveCount(2);
    const loading = page.locator('.leaf', { has: page.locator('.term-pane') }).first();
    await loading.getByLabel('Close pane').click(); // while its terminal still loads
    await expect(page.locator('.term-pane')).toHaveCount(1);
    release();
    await expect(page.locator('.term-pane .xterm')).toHaveCount(1);
    await page.waitForTimeout(1500);
    expect(connections()).toEqual({ three: 1 });
  });
});

for (const [runtime, says] of [['bare', /git repository on this machine/], ['podman', /Gitea container/]] as const) {
  test(`the wizard says what the sandbox is with the runtime ${runtime}`, async ({ page }) => {
    api.runtime = runtime;
    api.vault = [{ id: 'account-1', label: 'work', provider: 'claude-oauth' }];
    await open(page);
    await toAccounts(page);
    await next(page);
    await expect(page.locator('.th-meta')).toContainText('my-sandbox');
    await expect(page.locator('.th-meta')).not.toContainText('chepherd');
    await page.locator('.preflight-details summary').click();
    await expect(page.locator('.preflight-details .check', { hasText: 'sandbox' })).toContainText(says);
    if (runtime === 'bare') await expect(page.locator('.wiz')).not.toContainText('Gitea');
    await page.locator('.next.launch').click();
    await expect.poll(() => api.launched.length).toBe(1);
    expect(api.launched[0].provider_id).toBe('embedded');
    expect(api.launched[0].cwd).toMatch(/\/my-sandbox$/);
  });
}

test('the header shows the version of the daemon', async ({ page }) => {
  await open(page);
  await expect(page.locator('.brand-ver')).toHaveText('v1.2.3');
});

test('on a phone every pane is on the screen', async ({ page }, info) => {
  await page.setViewportSize({ width: 390, height: 844 });
  api.sessions = [agent('one')];
  await open(page);
  await expect(page.locator('.leaf')).toHaveCount(3);
  await page.screenshot({ path: info.outputPath('dashboard-phone.png') });
  for (const leaf of await page.locator('.leaf').all()) {
    const box = (await leaf.boundingBox())!;
    expect(box.x).toBeGreaterThanOrEqual(0);
    expect(box.width).toBeGreaterThan(300);
    expect(box.x + box.width).toBeLessThanOrEqual(390);
    expect(box.height).toBeGreaterThan(100);
    expect(box.y + box.height).toBeLessThanOrEqual(844);
  }
});
