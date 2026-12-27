// The dashboard and its wizard in a real browser (#770). It needs only the built
// page: `npm run build && npm run test:page`.
import { test, expect, type Locator, type Page, type WebSocketRoute } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { teamByHand } from './start';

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
  await teamByHand(page);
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

    await teamByHand(page);
    await page.locator('.card', { hasText: 'Trio' }).click();
    await look('1-shape');

    await next(page);
    await look('2-repo');
    await page.locator('.card', { hasText: 'GitLab' }).click();
    await page.getByPlaceholder('paste here').fill('x');
    await page.getByRole('button', { name: 'Save + Connect' }).click();
    await expect(page.locator('.git-account').getByRole('alert')).toBeVisible();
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
    await expect(page.locator('.name-hint')).toBeVisible();
    await page.getByLabel('Name of the backend agent').fill('my agent');
    await look('6-launch-bad-name');
    await page.getByLabel('Name of the backend agent').fill('backend');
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
    let answer = () => {};
    api.beginWaits = new Promise((done) => { answer = done; });
    await connect(page);
    await expect.poll(() => api.calls).toContain('POST /api/v1/claude-tokens/login-begin');
    await page.getByLabel('close', { exact: true }).click();
    await expect(page.getByLabel('close', { exact: true })).toHaveCount(0);
    expect(cancels()).toEqual([]);
    answer();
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
  let connected: Map<WebSocketRoute, string>; // open connection → name of its agent
  let away: boolean; // no daemon answers
  let opened: number; // connections, those that ended too
  test.beforeEach(async ({ page }) => {
    connected = new Map();
    opened = 0;
    away = false;
    await page.routeWebSocket(/\/attach/, (ws) => {
      if (away) return void ws.close();
      const name = ws.url().split('/').at(-2)!;
      connected.set(ws, name);
      opened++;
      // As the daemon does it: where the output begins, and the output.
      ws.send(JSON.stringify({ type: 'from', run: new URL(ws.url()).searchParams.get('run'), at: 0 }));
      ws.send(Buffer.from(`I am ${name}\r\n`));
      ws.onClose(() => { connected.delete(ws); ws.close(); }); // the page hears of the end only from here
    });
  });
  const connections = () => [...connected.values()].reduce<Record<string, number>>((n, name) => ({ ...n, [name]: (n[name] || 0) + 1 }), {});

  test('an agent is opened, changed and closed without an error', async ({ page }) => {
    api.sessions = [agent('one'), agent('three')];
    await open(page);
    await expect(page.locator('.term-pane .xterm')).toHaveCount(2);
    await expect.poll(connections).toEqual({ one: 1, three: 1 });

    // Change the agent of a pane. What an agent writes meanwhile does not close the menu.
    await page.locator('.agent-pill', { hasText: 'one' }).click();
    for (const ws of connected.keys()) ws.send(Buffer.from('a line\r\n'.repeat(200)));
    await expect(page.locator('.term-pane').first()).toContainText('a line');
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
    const screen = page.locator('.xterm-viewport');
    await expect(screen).toHaveCSS('background-color', 'rgb(10, 10, 10)');
    await page.getByLabel('Toggle theme').click();
    await expect(screen).toHaveCSS('background-color', 'rgb(250, 250, 250)');
    await page.waitForTimeout(1500); // a dropped connection is opened again after half a second
    // What is typed into a second one could overtake what the first still has to give.
    expect(opened).toBe(1);
  });

  test('a new pane takes the first agent that runs', async ({ page }) => {
    await open(page);
    await page.getByLabel('Add workspace').click();
    await expect(page.getByTestId('ws-start')).toBeVisible();
    api.sessions = [agent('one')];
    await expect.poll(connections, { timeout: 6000 }).toEqual({ one: 1 });
    await expect(page.locator('.term-pane .xterm')).toHaveCount(1);
    await expect(page.locator('.agent-pill .aname')).toHaveText('one');
    // It stays with that agent when others come.
    api.sessions = [agent('a'), agent('one')];
    await expect(page.locator('.srow')).toHaveCount(2, { timeout: 6000 });
    expect(connections()).toEqual({ one: 1 });
  });

  // The daemon ends and its agents with it, or a person restarts one: the connection
  // ends, the agent is not among those that run for a while, and then it is a new run.
  test.describe('of an agent that comes back', () => {
    const waits = agent('one', { id: 'agent', live: false, coming_back: { state: 'queued' } });
    const back = agent('one', { id: 'one-2', came_back: true });
    const looks = () => api.calls.filter((c) => c === 'GET /api/v1/sessions').length;
    /** The page has asked for the agents again, and has the answer. */
    const seen = async () => { const n = looks(); await expect.poll(looks, { timeout: 15000 }).toBeGreaterThan(n + 1); };
    const ends = (now: object[]) => {
      away = true;
      api.sessions = now;
      for (const ws of connected.keys()) ws.close();
      connected.clear();
    };
    const runsAgain = async () => { away = false; api.sessions = [back]; await seen(); };
    /** One connection for each pane, to the new run, and it stays. */
    const isBack = async (page: Page) => {
      await expect.poll(connections, { timeout: 3000 }).toEqual({ one: 1 });
      await expect(page.locator('.term-pane .xterm')).toHaveCount(1);
      await expect(page.locator('.term-pane')).toContainText('I am one');
      await page.waitForTimeout(6000); // longer than the longest pause before it connects again
      expect(connections()).toEqual({ one: 1 });
    };
    const ownWorkspace = async (page: Page) => {
      api.sessions = [agent('one')];
      await open(page);
      await page.getByLabel('Add workspace').click();
      await expect(page.locator('.term-pane')).toHaveCount(1);
      await expect.poll(connections, { timeout: 6000 }).toEqual({ one: 1 });
    };
    test.beforeEach(() => test.slow());

    test('in a workspace of the person', async ({ page }) => {
      await ownWorkspace(page);
      ends([waits]);
      await page.waitForTimeout(6000);
      await runsAgain();
      await isBack(page);
    });
    test('in a workspace that is opened while it waits', async ({ page }) => {
      await ownWorkspace(page);
      await page.waitForTimeout(700); // the layout is saved
      ends([waits]);
      await page.reload();
      await expect(page.locator('.term-pane')).toContainText('It starts when it is its turn.');
      await runsAgain();
      await isBack(page);
      await expect(page.locator('.term-pane')).not.toContainText('when it is its turn');
    });
    test('in the Work view when a person has closed a pane', async ({ page }) => {
      api.sessions = [agent('one'), agent('three')];
      await open(page);
      await expect.poll(connections).toEqual({ one: 1, three: 1 });
      await page.locator('.leaf', { has: page.locator('.agent-pill', { hasText: 'three' }) }).getByLabel('Close pane').click();
      await expect.poll(connections).toEqual({ one: 1 });
      ends([waits]);
      await page.waitForTimeout(6000);
      await runsAgain();
      await isBack(page);
    });
    test('when a person restarts it, and the cursor stays in the terminal', async ({ page }) => {
      await ownWorkspace(page);
      await page.locator('.term-pane .xterm').click();
      await expect(page.locator('.xterm-helper-textarea')).toBeFocused();
      ends([]); // a container needs some seconds to stop
      await page.waitForTimeout(6000);
      await runsAgain();
      await isBack(page);
      await expect(page.locator('.xterm-helper-textarea')).toBeFocused();
    });
    test('so soon that the list never lacks it', async ({ page }) => {
      await ownWorkspace(page);
      ends([back]);
      away = false;
      await seen();
      await isBack(page);
    });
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

// Which agents a pane may be given without a person: only workers that run.
test.describe('an agent that no pane is given', () => {
  let connected: string[];
  test.beforeEach(async ({ page }) => {
    connected = [];
    await page.routeWebSocket(/\/attach/, (ws) => { connected.push(ws.url().split('/').at(-2)!); });
  });
  const supervisor = agent('shepherd', { role: 'shepherd' });
  const names = (page: Page) => page.locator('.agent-pill .aname').allInnerTexts();
  /** A worker that starts later gets its terminal, and the page still reacts. */
  async function goesOn(page: Page, other: object) {
    api.sessions = [other, agent('worker')];
    await expect.poll(() => names(page), { timeout: 8000 }).toEqual(['worker']);
    await expect(page.locator('.term-pane .xterm')).toHaveCount(1);
    expect(connected.at(-1)).toBe('worker');
    await teamByHand(page);
    await expect(page.locator('.wiz')).toBeVisible();
  }

  for (const [what, row] of [
    ['a supervising agent', supervisor],
    ['a row of an agent from before the daemon was killed', { name: 'one-17', id: 'one-17', live: false, state: { name: 'one' } }],
  ] as const) {
    test(`${what} is alone`, async ({ page }) => {
      api.sessions = [row];
      await open(page);
      await expect(page.locator('.srow')).toHaveCount(1);
      await expect.poll(() => names(page)).toEqual(['pick agent']);
      expect(connected).toEqual([]);
      await goesOn(page, row);
    });
  }
  test('the last worker ends and the supervising agent stays', async ({ page }) => {
    api.sessions = [supervisor, agent('first')];
    await open(page);
    await expect.poll(() => names(page)).toEqual(['first']);
    api.sessions = [supervisor];
    await expect.poll(() => names(page), { timeout: 8000 }).toEqual(['pick agent']);
    await goesOn(page, supervisor);
  });
  test('in a workspace of the person too', async ({ page }) => {
    api.sessions = [supervisor];
    await open(page);
    await page.getByLabel('Add workspace').click();
    await expect(page.locator('.srow')).toHaveCount(1);
    await expect.poll(() => names(page)).toEqual(['pick agent']);
    await goesOn(page, supervisor);
  });
});

test('the panes a person filled keep their agents over a reload', async ({ page }) => {
  await page.routeWebSocket(/\/attach/, () => {});
  api.sessions = [agent('first'), agent('second'), agent('third')];
  await open(page);
  const names = () => page.locator('.agent-pill .aname').allInnerTexts();
  const give = async (pane: number, name: string) => {
    await page.locator('.agent-pill').nth(pane).click();
    await page.locator('.agent-menu .menu-item', { hasText: name }).click();
  };
  await page.getByLabel('Add workspace').click();
  await expect.poll(names).toEqual(['first']);
  await page.locator('.leaf', { has: page.locator('.agent-pill') }).getByLabel('Split right').click();
  await expect(page.locator('.agent-pill')).toHaveCount(2);
  await give(0, 'second');
  await give(1, 'third');
  await expect.poll(names).toEqual(['second', 'third']);
  await page.waitForTimeout(700); // the layout is saved
  await page.reload();
  await expect(page.locator('.srow')).toHaveCount(3);
  await page.waitForTimeout(3000); // more than one refresh
  expect(await names()).toEqual(['second', 'third']);
});

test('a terminal that is replaced in the moment it opens makes no error', async ({ page }) => {
  await page.routeWebSocket(/\/attach/, () => {});
  api.sessions = [agent('first'), agent('second')];
  await open(page);
  await page.getByLabel('Add workspace').click();
  await expect(page.locator('.xterm')).toHaveCount(1);
  // Another agent makes the terminal anew. The observer runs before every timer, so the
  // new terminal is replaced before xterm.js has measured itself.
  await page.evaluate(() => new Promise<void>((done) => {
    const pick = (name: string) => [...document.querySelectorAll<HTMLElement>('.srow')].find((r) => r.textContent!.includes(name))!.click();
    const seen = new Set(document.querySelectorAll('.xterm'));
    new MutationObserver((_, observer) => {
      if (![...document.querySelectorAll('.xterm')].some((x) => !seen.has(x))) return;
      observer.disconnect();
      pick('first');
      done();
    }).observe(document.body, { childList: true, subtree: true });
    pick('second');
  }));
  await page.waitForTimeout(500);
  await expect(page.locator('.xterm')).toHaveCount(1);
  await expect(page.locator('.agent-pill .aname')).toHaveText('first');
});

// What a person chose in a step must fit what the steps before it say now.
test.describe('a changed choice', () => {
  const back = (page: Page) => page.getByRole('button', { name: '← Back' }).click();
  const nextButton = (page: Page) => page.getByRole('button', { name: 'Next →' });
  const card = (page: Page, name: string) => page.locator('.card', { hasText: name });
  const skill = (page: Page, row: number, column: number) => page.locator('.skills-grid tbody tr').nth(row).locator('td').nth(column);
  const teamName = (page: Page) => page.getByLabel('Team name');
  const account = (page: Page, label: string) => page.locator('.pa-row', { has: page.getByText(label, { exact: true }) }).locator('select');
  const toRepo = async (page: Page, shape: string) => { await open(page); await teamByHand(page); await card(page, shape).click(); await next(page); };
  const toSkills = async (page: Page, shape: string) => {
    await toRepo(page, shape);
    await card(page, 'Built-in').click();
    await page.locator('#new-sb').fill('my-sandbox');
    await next(page);
    await expect(page.locator('.skills-grid')).toBeVisible();
  };
  const claude = [{ id: 'a', label: 'A', provider: 'claude-oauth' }, { id: 'b', label: 'B', provider: 'claude-oauth' }];
  const launch = async (page: Page, n: number) => {
    await page.locator('.next.launch').click();
    await expect.poll(() => api.launched.length).toBe(n);
    await expect(page.locator('.wiz')).toHaveCount(0);
  };
  const started = (key: string) => Object.fromEntries(api.launched.map((b) => [b.name, b[key]]));

  test('of the shape starts the agents of the new shape', async ({ page }) => {
    api.vault = [claude[0]];
    await toSkills(page, 'Trio');
    await expect(teamName(page)).toHaveValue('trio');
    await back(page); await back(page);
    await card(page, 'Solo').click();
    await next(page); await next(page);
    await expect(teamName(page)).toHaveValue('solo');
    await next(page); await next(page);
    await expect(page.locator('.state.ok')).toBeVisible();
    await next(page);
    await launch(page, 1);
    expect(started('team')).toEqual({ generalist: 'solo' });
  });

  test('of the shape resets the skills, the type, the model and the account of a member that both shapes have', async ({ page }) => {
    api.vault = [...claude, { id: 'q', label: 'Q', provider: 'dashscope-api' }];
    await toSkills(page, 'Trio');
    await skill(page, 0, 2).click();
    await expect(skill(page, 0, 2)).toHaveText('✓');
    await teamName(page).fill('my-team');
    await next(page);
    await page.getByLabel('Agent type for qa').selectOption('qwen-code');
    await page.getByLabel('Model for backend').selectOption('claude-haiku-4-5');
    await next(page);
    await account(page, 'backend').selectOption('b');
    // The same shape once more is no change.
    await page.getByRole('button', { name: 'Team', exact: true }).click();
    await card(page, 'Trio').click();
    await next(page); await next(page);
    await expect(skill(page, 0, 2)).toHaveText('✓');
    await next(page);
    await expect(page.getByLabel('Agent type for qa')).toHaveValue('qwen-code');
    // Another one is.
    await page.getByRole('button', { name: 'Team', exact: true }).click();
    await card(page, 'Duo').click();
    await next(page); await next(page);
    await expect(skill(page, 0, 1)).toHaveText('·');
    await expect(teamName(page)).toHaveValue('my-team'); // the person wrote it
    await next(page);
    await expect(page.getByLabel('Agent type for qa')).toHaveValue('claude-code');
    await expect(page.getByLabel('Model for backend')).toHaveValue('claude-opus-5-6');
    await next(page);
    await expect(account(page, 'backend')).toHaveValue('');
    await expect(nextButton(page)).toBeDisabled();
  });

  test('of the provider drops the repo of the other one', async ({ page }) => {
    await toRepo(page, 'Solo');
    await expect(page.getByText('Choose where the code is to go on.')).toBeVisible();
    await expect(nextButton(page)).toBeDisabled();
    await card(page, 'GitHub').click();
    await page.locator('.repo', { hasText: 'two' }).click();
    await expect(nextButton(page)).toBeEnabled();
    for (const [other, needs] of [['Built-in', 'Give the repo a name'], ['GitLab', 'Connect the account'], ['Bitbucket', 'Connect the account'],
      ['Gitea', 'Connect the account'], ['By address', 'Give the address of the repository'], ['GitHub', 'Choose a repository']]) {
      await card(page, other).click();
      await expect(nextButton(page), other).toBeDisabled();
      await expect(page.locator('.why-not')).toHaveText(`${needs} to go on.`);
    }
  });

  test('of the name counts only while the name is valid', async ({ page }) => {
    await toRepo(page, 'Solo');
    await card(page, 'GitHub').click();
    await page.locator('.repo', { hasText: 'two' }).click();
    await card(page, 'Built-in').click();
    const name = page.locator('#new-sb');
    for (const [typed, valid] of [['My Repo!', false], ['my-repo', true], ['my', false], ['my-repo', true], ['', false]] as const) {
      await name.fill(typed);
      await (valid ? expect(nextButton(page), typed).toBeEnabled() : expect(nextButton(page), typed).toBeDisabled());
      await expect(page.locator('.picked')).toHaveCount(valid ? 1 : 0);
    }
    for (const [typed, name2] of [['First', 'first'], ['My Repo ', 'my-repo'], ['my_repo', 'my-repo']]) { // as a phone writes it
      await name.fill(typed);
      await expect(page.locator('.picked')).toHaveText(`Selected: ${name2}`);
    }
    await name.fill('');
    await name.pressSequentially('my-repo.v2');
    await expect(nextButton(page)).toBeDisabled();
  });

  test('is shown again when a person comes back to the step', async ({ page }) => {
    await toSkills(page, 'Solo');
    await back(page);
    await expect(page.locator('.card.selected .name')).toHaveText('Built-in');
    await expect(page.locator('#new-sb')).toHaveValue('my-sandbox');
    await card(page, 'GitHub').click();
    await page.locator('.repo', { hasText: 'two' }).click();
    await next(page);
    await expect(page.locator('.skills-grid')).toBeVisible();
    await back(page);
    await expect(page.locator('.card.selected .name')).toHaveText('GitHub');
    await expect(page.locator('.repo.selected')).toContainText('two');
    await expect(page.locator('.picked')).toContainText('example/two');
    await expect(nextButton(page)).toBeEnabled();
  });

  test('of the token drops the repo that the old token found', async ({ page }) => {
    api.vault = [claude[0]];
    await toRepo(page, 'Solo');
    await card(page, 'GitHub').click();
    await page.locator('.repo', { hasText: 'two' }).click();
    await page.getByRole('button', { name: 'Another account, or a new token' }).click();
    await page.getByPlaceholder('paste here').fill('good');
    await page.getByRole('button', { name: 'Save + Connect' }).click();
    await expect(page.locator('.repo', { hasText: 'one' })).toBeVisible();
    await expect(nextButton(page)).toBeDisabled();
    await page.locator('.repo', { hasText: 'one' }).click();
    await next(page);
    await expect(page.locator('.skills-grid')).toBeVisible();
    await next(page); await next(page);
    await expect(page.locator('.state.ok')).toBeVisible();
    await next(page);
    await launch(page, 1);
    expect(api.launched[0]).toMatchObject({ provider_id: 'github-2', clone_url: 'https://git.example.org/one.git' });
  });

  test('of the type drops the account, and the account on the screen is the one that is used', async ({ page }) => {
    api.vault = [...claude];
    await toSkills(page, 'Trio');
    await next(page); await next(page);
    for (const label of ['backend', 'frontend', 'qa']) await account(page, label).selectOption('b');
    await expect(page.locator('.state.ok')).toBeVisible();
    await back(page);
    await page.getByLabel('Agent type for frontend').selectOption('aider');
    await page.getByLabel('Agent type for qa').selectOption('gemini-cli');
    await next(page);
    await expect(page.locator('.stage4 .state')).toContainText('1 of 3 agents still need an account');
    await expect(nextButton(page)).toBeDisabled();
    await back(page);
    await page.getByLabel('Agent type for frontend').selectOption('qwen-code');
    await next(page);
    // One agent of claude-code is left. Its choice is on the screen and can be changed.
    const only = page.locator('.row', { hasText: 'claude-code' }).locator('select');
    await expect(only).toHaveValue('b'); // not simply the first one of the list
    await only.selectOption('a');
    await next(page);
    // gemini-cli and qwen-code use the sign-in of the machine: step 5 says so, and the last step lets them go.
    await launch(page, 3);
    expect(started('account_id')).toEqual({ backend: 'a', frontend: '', qa: '' });
    expect(started('agent')).toEqual({ backend: 'claude-code', frontend: 'qwen-code', qa: 'gemini-cli' });
  });

  test('of the account by a new sign-in reaches every agent, unless there was a choice', async ({ page }) => {
    const connect = async () => {
      await page.getByRole('button', { name: '+ Connect Claude account' }).click();
      await page.getByPlaceholder('e.g. abc123#xyz789').fill('good');
      await page.getByRole('button', { name: 'Save + Connect' }).click();
      await expect(page.locator('.claude-connect')).toHaveCount(0);
    };
    const labels = ['backend', 'frontend', 'qa'];
    api.vault = [claude[0]]; // used up, or the wrong one
    await toSkills(page, 'Trio');
    await next(page); await next(page);
    for (const label of labels) await expect(account(page, label)).toHaveValue('a');
    await connect();
    for (const label of labels) await expect(account(page, label)).toHaveValue('account-1');

    api.vault = [...claude];
    await page.reload();
    await toSkills(page, 'Trio');
    await next(page); await next(page);
    await account(page, 'backend').selectOption('a');
    await account(page, 'frontend').selectOption('b');
    await connect();
    for (const [i, id] of ['a', 'b', 'account-1'].entries()) await expect(account(page, labels[i])).toHaveValue(id);
  });

  test('of the model drops an account of another provider', async ({ page }) => {
    api.vault = [{ id: 'g1', label: 'first', provider: 'groq-api' }, { id: 'g2', label: 'second', provider: 'groq-api' }];
    await toSkills(page, 'Solo');
    await next(page);
    await page.getByLabel('Agent type for generalist').selectOption('opencode');
    await next(page);
    const only = page.locator('.row', { hasText: 'opencode' }).locator('select');
    await expect(only).toHaveValue('g1'); // the model names the provider
    await only.selectOption('g2');
    await back(page);
    await page.getByLabel('Model for generalist').selectOption('cerebras/gpt-oss-120b');
    await next(page);
    await expect(only).toHaveValue('');
    await expect(nextButton(page)).toBeDisabled();
    await back(page);
    await page.getByLabel('Model for generalist').selectOption('groq/llama-3.3-70b-versatile');
    await next(page);
    await only.selectOption('g2');
    await next(page);
    await launch(page, 1);
    expect(started('account_id')).toEqual({ generalist: 'g2' });
  });

  test('of a key for DeepSeek lets OpenCode work with its models', async ({ page }) => {
    await toSkills(page, 'Solo');
    await next(page);
    await page.getByLabel('Agent type for generalist').selectOption('opencode');
    await page.getByLabel('Model for generalist').selectOption('deepseek/deepseek-flash');
    await next(page);
    await expect(nextButton(page)).toBeDisabled();
    await page.getByRole('button', { name: '+ Add key' }).click();
    await expect(page.getByRole('link', { name: 'Get a key →' })).toHaveAttribute('href', /deepseek\.com/);
    await page.locator('.keyfield').fill('good');
    await page.getByRole('button', { name: 'Save key' }).click();
    await expect(page.locator('.stage4 .state.ok')).toBeVisible();
    await next(page);
    await launch(page, 1);
    expect(started('agent')).toEqual({ generalist: 'opencode' });
    expect(started('account_id')).toEqual({ generalist: 'key-deepseek-api' });
    expect(api.launched[0].stat_sheet.model_tier).toBe('deepseek/deepseek-flash');

    // The next time its models come first.
    await page.reload();
    await toSkills(page, 'Solo');
    await next(page);
    await page.getByLabel('Agent type for generalist').selectOption('opencode');
    await expect(page.getByLabel('Model for generalist')).toHaveValue('deepseek/deepseek-flash');
  });

  test('of no account, for a type with the sign-in of the machine, is kept when a person goes back', async ({ page }) => {
    api.vault = [{ id: 'k', label: 'a key', provider: 'google-api' }];
    await toSkills(page, 'Solo');
    await next(page);
    await page.getByLabel('Agent type for generalist').selectOption('gemini-cli');
    await next(page);
    const only = page.locator('.row', { hasText: 'gemini-cli' }).locator('select');
    await expect(only).toHaveValue('k'); // the only one there is
    await only.selectOption('');
    await next(page);
    await back(page);
    await expect(page.locator('.stage4 .state')).toBeVisible();
    await expect(only).toHaveValue('');
    await next(page);
    await launch(page, 1);
    expect(started('account_id')).toEqual({ generalist: '' });
  });

  test('of the last step is kept when a person goes back', async ({ page }) => {
    api.vault = [claude[0]];
    await open(page);
    await toAccounts(page);
    await next(page);
    await page.getByLabel(/Graphify/).uncheck();
    await back(page);
    await expect(page.locator('.state.ok')).toBeVisible();
    await next(page);
    await expect(page.getByLabel(/Graphify/)).not.toBeChecked();
    await launch(page, 1);
    expect(started('disable_graphify')).toEqual({ generalist: true });
  });

  test('is not possible while the agents start', async ({ page }) => {
    api.vault = [claude[0]];
    api.launchTakes = 700;
    await open(page);
    await toAccounts(page);
    await next(page);
    await page.locator('.next.launch').click();
    await expect(page.locator('.status-spawning')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Repo' })).toBeDisabled();
    await expect(page.locator('.wiz')).toHaveCount(0);
  });
});

test('a key that is saved during a sign-in leaves the sign-in alone', async ({ page }) => {
  await open(page);
  await toAccounts(page, 'Trio');
  await page.getByRole('button', { name: '← Back' }).click();
  await page.getByLabel('Agent type for qa').selectOption('qwen-code');
  await next(page);
  await page.getByRole('button', { name: '+ Connect Claude account' }).click();
  const code = page.getByPlaceholder('e.g. abc123#xyz789');
  await code.fill('half');
  await page.getByRole('button', { name: '+ Add key' }).click();
  await page.locator('.keyfield').fill('good');
  await page.getByRole('button', { name: 'Save key' }).click();
  await expect(page.locator('.row', { hasText: 'qwen-code' }).locator('select')).toHaveValue('key-dashscope-api');
  await expect(code).toHaveValue('half');
  expect(api.calls.filter((c) => /login-(begin|cancel)/.test(c))).toEqual(['POST /api/v1/claude-tokens/login-begin']);
});

test('a sign-in that ended by itself can be started again', async ({ page }) => {
  await open(page);
  await toAccounts(page);
  await page.getByRole('button', { name: '+ Connect Claude account' }).click();
  await page.getByPlaceholder('e.g. abc123#xyz789').fill('late');
  await page.getByRole('button', { name: 'Save + Connect' }).click();
  await expect(page.locator('.claude-connect .connect-error')).toContainText('this sign-in has ended');
  await expect(page.locator('.claude-connect')).not.toContainText('Submitting');
  await page.getByRole('button', { name: 'Try again' }).click();
  await expect(page.locator('.url-block a')).toContainText('helper-2');
});

for (const [runtime, says] of [['bare', /git repository on this machine/], ['podman', /Gitea container, started with podman/]] as const) {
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

test('a refused start is told to the end', async ({ page }) => {
  api.vault = [{ id: 'a', label: 'A', provider: 'claude-oauth' }];
  api.failLaunchOf = 'generalist';
  api.launchError = 'the account has expired: ' + 'the service gives no answer. '.repeat(8) + 'Remove this account under Settings.';
  await open(page);
  await toAccounts(page);
  await next(page);
  await page.locator('.next.launch').click();
  await expect(page.locator('.status-failed')).toContainText('Remove this account under Settings.');
});

test('a folder whose settings start programs is asked about once, for all agents', async ({ page }) => {
  api.vault = [{ id: 'a', label: 'A', provider: 'claude-oauth' }];
  api.untrusted = '/work/repo';
  api.launchError = 'the settings in this folder start programs: hooks (/work/repo/.claude/settings.json, line 4). Such a program can read your sign-in for Claude and send it away.';
  await open(page);
  await toAccounts(page, 'Trio');
  await next(page);
  await page.locator('.next.launch').click();
  await expect(page.locator('.status-failed')).toHaveCount(3);
  await expect(page.locator('.status-failed').first()).toContainText('hooks (/work/repo/.claude/settings.json, line 4)');
  expect(api.sessions).toHaveLength(0);
  await page.getByRole('button', { name: 'Trust this folder and start' }).first().click();
  await expect.poll(() => api.sessions.length).toBe(3);
  expect(api.calls.filter((c) => c === 'POST /api/v1/folders/trusted')).toHaveLength(1);
});

test('the header shows the version of the daemon', async ({ page }) => {
  await open(page);
  await expect(page.locator('.brand-ver')).toHaveText('v1.2.3');
});

test('on a phone every pane has a tab and the whole screen', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  api.sessions = [agent('one')];
  await open(page);
  const tabs = page.getByTestId('phone-tabs').getByRole('tab');
  await expect(tabs).toHaveCount(3);
  for (const tab of await tabs.all()) {
    await tab.click();
    await expect(tab).toHaveAttribute('aria-selected', 'true');
    await expect(page.locator('.leaf')).toHaveCount(1);
    const box = (await page.locator('.leaf').boundingBox())!;
    expect(box.x).toBeGreaterThanOrEqual(0);
    expect(box.width).toBeGreaterThan(370);
    expect(box.x + box.width).toBeLessThanOrEqual(390);
    expect(box.height).toBeGreaterThan(600);
    expect(box.y + box.height).toBeLessThanOrEqual(844);
  }
});

test('an agent that did not come back is shown with the reason, and can be started or deleted', async ({ page }) => {
  const waits = (name: string, coming_back: object) => agent(name, { live: false, coming_back });
  api.sessions = [
    waits('failed', { state: 'failed', reason: 'the process ended with code 1: no such model', attempts: 3 }),
    waits('low', { state: 'waiting', reason: 'not enough memory', next_try: new Date(Date.now() + 3600_000).toISOString() }),
    waits('late', { state: 'waiting', reason: 'not enough memory', next_try: '2026-01-01T10:00:00Z' }),
    waits('unsaved', { state: 'stopped', reason: 'it comes back at the next start' }),
    waits('queued', { state: 'queued' }),
    waits('off', { state: 'off' }),
    agent('anew', { came_back: true, note: 'Its conversation was not found, so it began anew.' }),
  ];
  await open(page);
  const inspector = page.locator('.inspector');
  const pick = (name: string) => page.locator('.srow', { hasText: name }).click();
  await pick('failed');
  await expect(inspector).toContainText('It did not come back: the process ended with code 1: no such model');
  for (const name of ['Pause', 'Restart', 'Handoff']) await expect(inspector.getByRole('button', { name })).toHaveCount(0);
  await pick('late'); // another one is being started
  await expect(inspector).toContainText('It is started again when it is its turn. Now it does not run: not enough memory');
  await pick('unsaved');
  await expect(inspector).toContainText('It is stopped: it comes back at the next start');
  await pick('queued');
  await expect(inspector).toContainText('It starts when it is its turn.');
  await pick('off');
  await expect(inspector).toContainText('It does not run. Agents do not come back by themselves here.');
  await pick('low');
  await expect(inspector).toContainText(/It is started again at .*\d\d.*not enough memory/);
  await inspector.getByRole('button', { name: 'Delete' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click();
  await expect(page.locator('.srow', { hasText: 'low' })).toHaveCount(0);
  await pick('failed');
  await inspector.getByRole('button', { name: 'Start', exact: true }).click();
  await expect(inspector.getByRole('button', { name: 'Restart' })).toBeVisible();
  await expect(inspector).not.toContainText('It did not come back');
  await pick('anew');
  await expect(inspector).toContainText('so it began anew');
  expect(api.calls).toContain('POST /api/v1/sessions/failed/start');
  expect(api.calls).toContain('DELETE /api/v1/sessions/low');
});

// Found on a real phone: the keyboard left the name of the repo a strip of a few pixels, and
// what the step waited for stood below the screen.
test.describe('the wizard on a phone', () => {
  test.use({ viewport: { width: 360, height: 640 }, hasTouch: true, isMobile: true });
  const box = async (l: Locator) => (await l.boundingBox())!;
  const inside = async (l: Locator, frame: Locator) => {
    const a = await box(l), b = await box(frame);
    return a.y >= b.y && a.y + a.height <= b.y + b.height;
  };
  // Safari and Chrome make only the visible part of the page smaller, an app's page is itself smaller.
  for (const kind of ['over the page', 'beside the page']) {
    test(`shows the field one writes in, with the keyboard ${kind}`, async ({ page }) => {
      await page.addInitScript(() => {
        const v = Object.assign(new EventTarget(), { height: 640, width: 360, offsetTop: 0, offsetLeft: 0, scale: 1 });
        Object.defineProperty(window, 'visualViewport', { value: v });
        Object.assign(window, { sees: (height: number) => { v.height = height; v.dispatchEvent(new Event('resize')); } });
      });
      const sees = async (height: number) => {
        if (kind === 'beside the page') await page.setViewportSize({ width: 360, height });
        await page.evaluate((h) => (window as any).sees(h), height);
      };
      const body = page.locator('.wiz .body'), name = page.locator('#new-sb');
      await open(page);
      await teamByHand(page);
      await page.locator('.card', { hasText: 'Solo' }).click();
      await next(page);
      await page.locator('.card', { hasText: 'Built-in' }).click();
      await expect.poll(() => inside(name, body)).toBe(true);
      await expect(page.locator('.why-not')).toHaveText('Give the repo a name to go on.');
      await name.click();
      await sees(233);
      await expect.poll(() => inside(name, body)).toBe(true);
      expect((await box(page.locator('.foot'))).y + (await box(page.locator('.foot'))).height).toBeLessThanOrEqual(233);
      await name.pressSequentially('First');
      await expect(page.locator('.picked')).toHaveText('Selected: first');
      await sees(640);
      await next(page);
      await expect(page.locator('.skills-grid')).toBeVisible();
      expect(await body.evaluate((b) => b.scrollTop)).toBe(0); // a step begins at its top
      const lead = await box(page.locator('.stage3 .lead'));
      expect(lead.width).toBeGreaterThan(220);
      expect(await inside(page.getByLabel('Team name'), body)).toBe(true);
    });
  }

  test('brings the link to Claude and the field for the code into sight', async ({ page }) => {
    await open(page);
    await toAccounts(page);
    await page.getByRole('button', { name: '+ Connect Claude account' }).click();
    const body = page.locator('.wiz .body');
    for (const l of [page.locator('.url-block a'), page.getByLabel('Step 2')]) await expect.poll(() => inside(l, body)).toBe(true);
  });

  test('says in which step one is, and why an agent did not start', async ({ page }) => {
    api.vault = [{ id: 'a', label: 'A', provider: 'claude-oauth' }];
    api.failLaunchOf = 'generalist';
    api.launchError = 'the account has expired. Remove this account under Settings.';
    await open(page);
    await toAccounts(page);
    const step = page.locator('.stepper .current .label');
    await expect(step).toHaveText('Accounts');
    const s = await box(step), all = await box(page.locator('.stepper'));
    expect(s.width).toBeGreaterThan(40);
    expect(s.x + s.width).toBeLessThanOrEqual(all.x + all.width);
    await next(page);
    const oneLine = async () => new Set((await page.locator('.foot button').evaluateAll((all) => all.map((b) => Math.round(b.getBoundingClientRect().y))))).size;
    expect(await oneLine()).toBe(1);
    await page.locator('.next.launch').click();
    await expect(page.locator('.status-failed')).toContainText('Remove this account under Settings.');
    expect((await box(page.locator('.status-failed'))).width).toBeGreaterThan(140);
    expect(await oneLine()).toBe(1);
  });

  test('ends at the agent it started', async ({ page }) => {
    api.vault = [{ id: 'a', label: 'A', provider: 'claude-oauth' }];
    await open(page);
    await toAccounts(page);
    await next(page);
    await page.locator('.next.launch').click();
    await expect(page.locator('.wiz')).toHaveCount(0);
    await expect(page.getByTestId('phone-tabs').getByRole('tab', { name: 'generalist' })).toHaveAttribute('aria-selected', 'true');
    await expect(page.locator('.xterm')).toBeVisible();
  });
});

test.describe('a lead decides', () => {
  const plan = { goal: 'Make the page fast', state: 'waits', at: '2026-01-01T00:00:00Z', how: 'One writes, I look at it.', together: 2, usd: 3, agents: [{ program: 'opencode', model: 'deepseek/deepseek-flash', does: 'writes the code', skills: ['tdd', 'debugging'] }] };

  for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 700 }]) {
    test(`work begins with a message to a lead, and the conversation goes on in Talk, ${size.width} wide`, async ({ page }, info) => {
      await page.setViewportSize(size);
      api.vault = [{ id: 'c1', label: 'my account', provider: 'claude-oauth' }, { id: 'k1', label: 'my key', provider: 'deepseek-api' }];
      await open(page, 'light');
      const start = page.getByTestId('ws-start'), send = start.getByRole('button', { name: 'Send' });
      // Nothing has to be chosen: the strongest model that is connected leads.
      await expect(start.locator('.runs')).toContainText('Your lead is Claude Code with claude-opus-5-6.');
      await expect(start.getByText('First connect your account')).toHaveCount(0);
      await expect(send).toBeDisabled();
      await start.getByRole('textbox').fill('Make a website for my coffee shop');
      await page.screenshot({ path: info.outputPath('start.png') });
      expect(await paleTexts(page, '[data-testid="ws-start"]')).toEqual([]);
      await expect(send).toBeInViewport({ ratio: 1 });
      await start.getByRole('textbox').press('Enter');
      await expect(page.getByTestId('transcript-row')).toContainText('Make a website for my coffee shop');
      await expect(page.getByTestId('team-picker')).toHaveValue('website-coffee-shop');
      await expect(page.getByTestId('transcript-compose')).toBeVisible();
      await page.screenshot({ path: info.outputPath('talk.png') });
      expect(api.launched).toHaveLength(1);
      expect(api.launched[0]).toMatchObject({ name: 'lead', team: 'website-coffee-shop', goal: 'Make a website for my coffee shop', agent: 'claude-code', claude_token_id: 'c1', provider_id: 'embedded', cwd: '/home/chepherd/repos/website-coffee-shop', stat_sheet: { model_tier: 'claude-opus-5-6' } });
    });
  }

  test('without an account the person connects one first, and what was written stays', async ({ page }, info) => {
    await open(page);
    const start = page.getByTestId('ws-start');
    await start.getByRole('textbox').fill('Repair the login');
    await expect(start.getByText('First connect your account. You need to do that only once.')).toBeVisible();
    await expect(start.getByRole('button', { name: 'Send' })).toBeDisabled();
    await page.screenshot({ path: info.outputPath('connect.png') });
    expect(await paleTexts(page, '[data-testid="ws-start"]')).toEqual([]);
    await start.getByRole('button', { name: '+ Connect Claude account' }).click();
    await expect(start.locator('.url-block a')).toBeVisible();
    await start.getByLabel('Step 2').fill('good');
    await start.getByRole('button', { name: 'Save + Connect' }).click();
    await expect(start.getByText('First connect your account')).toHaveCount(0);
    await start.getByRole('button', { name: 'Send' }).click();
    await expect.poll(() => api.launched.length).toBe(1);
    expect(api.launched[0]).toMatchObject({ goal: 'Repair the login', team: 'repair-login' });
  });

  const HOUSE = { id: 'house', name: 'Our models', account: 'house-api', offers: { 'openai-chat': 'https://models.example.com/v1' }, models: [{ id: 'opus', name: 'Claude Opus 5.6', leads: true, limits: {} }, { id: 'sonnet', name: 'Claude Sonnet 5.6', limits: {} }] };
  test('with a key of the installation the first person only writes', async ({ page }, info) => {
    api.installed = [HOUSE];
    await open(page);
    const start = page.getByTestId('ws-start');
    await expect(start.locator('.runs')).toContainText('Your lead is OpenCode with Claude Opus 5.6.');
    await start.getByRole('textbox').fill('Repair the login');
    await expect(start.getByText('First connect your account')).toHaveCount(0);
    await page.screenshot({ path: info.outputPath('installed.png') });
    await start.getByRole('textbox').press('Enter');
    await expect.poll(() => api.launched.length).toBe(1);
    expect(api.launched[0]).toMatchObject({ goal: 'Repair the login', agent: 'opencode', stat_sheet: { model_tier: 'house/opus' }, claude_token_id: 'installation:house-api' });
  });

  test('an account of the person goes before the key of the installation', async ({ page }) => {
    api.installed = [HOUSE];
    api.vault = [{ id: 'h1', label: 'my key', provider: 'house-api' }];
    await open(page);
    const start = page.getByTestId('ws-start');
    await start.getByRole('textbox').fill('Repair the login');
    await start.getByRole('textbox').press('Enter');
    await expect.poll(() => api.launched.length).toBe(1);
    expect(api.launched[0]).toMatchObject({ stat_sheet: { model_tier: 'house/opus' }, claude_token_id: 'h1' });
    api.vault = [{ id: 'c1', label: 'my account', provider: 'claude-oauth' }];
    await page.reload();
    await page.getByRole('button', { name: '✦ New work' }).click();
    await expect(page.getByTestId('ws-start').locator('.runs')).toContainText('Your lead is Claude Code with claude-opus-5-6.');
  });

  test('the person takes another model, code that is there, and allows its settings', async ({ page }) => {
    api.vault = [{ id: 'k1', label: 'my key', provider: 'deepseek-api' }];
    api.sessions = [agent('lead', { team: 'first', plan: { goal: 'x' } })];
    api.untrusted = '/work/shop';
    api.launchError = 'this folder has settings of its own';
    api.repos = { embedded: ['agenity/shop'] };
    await open(page);
    await page.getByRole('button', { name: '✦ New work' }).click();
    const start = page.getByRole('dialog', { name: 'New work' });
    await expect(start.getByRole('button', { name: 'Go on with lead in first' })).toBeVisible();
    await expect(start.locator('.runs')).toContainText('with DeepSeek V4.1 Flash'); // it did best at leading
    await start.getByRole('button', { name: 'Change the lead' }).click();
    await start.getByLabel('Model for lead').selectOption('deepseek/deepseek-v4-pro');
    await start.getByRole('textbox').first().fill('Repair the login');
    await expect(start.locator('.project')).toContainText('A new project, repair-login, on The built-in Git server.');
    await start.getByRole('button', { name: 'Change the project' }).click();
    await start.getByRole('radio', { name: 'agenity/shop' }).check();
    await expect(start.locator('.project')).toContainText('Project agenity/shop on The built-in Git server.');
    await start.getByRole('button', { name: 'Send' }).click();
    await expect(start.getByRole('alert')).toContainText('this folder has settings of its own');
    await start.getByRole('button', { name: 'Trust this folder and start' }).click();
    await expect(start).toHaveCount(0);
    expect(api.launched.at(-1)).toMatchObject({ name: 'lead-2', team: 'shop', agent: 'opencode', claude_token_id: 'k1', cwd: '/home/chepherd/repos/shop', stat_sheet: { model_tier: 'deepseek/deepseek-v4-pro' } });
  });

  test('the person reads the plan, changes the limits and says yes', async ({ page }, info) => {
    api.sessions = [agent('lead', { plan: { ...plan, uncounted: ['Claude Code'] }, spent: { usd: 0.25 }, spent_below: { usd: 0 }, stat_sheet: { token_budget_usd: 2 } })];
    await open(page, 'light');
    await expect(page.locator('.cost')).toHaveText('$0.25 of $2.00');
    await page.getByRole('button', { name: 'Read the plan' }).click();
    const dialog = page.getByRole('dialog', { name: 'The plan of lead' });
    for (const text of ['Make the page fast', 'One writes, I look at it.', 'writes the code', 'opencode, deepseek/deepseek-flash, with the skills tdd, debugging', '$0.25 are used so far', 'Claude Code works on your own account there.']) await expect(dialog).toContainText(text);
    await page.screenshot({ path: info.outputPath('plan.png') });
    expect(await paleTexts(page, 'dialog')).toEqual([]);
    await expect(dialog.getByRole('button', { name: 'Ask for a change' })).toBeDisabled();
    await dialog.getByLabel('Helpers at the same time').fill('4');
    await dialog.getByLabel('At most, in US dollars').fill('99');
    await dialog.getByRole('button', { name: 'Approve' }).click();
    await expect(dialog.getByRole('alert')).toHaveText('that is too much');
    await page.waitForTimeout(3000); // the list is read again meanwhile, and what the person wrote stays
    await expect(dialog.getByLabel('Helpers at the same time')).toHaveValue('4');
    await dialog.getByLabel('At most, in US dollars').fill('5');
    await dialog.getByRole('button', { name: 'Approve' }).click();
    await expect(dialog).toHaveCount(0);
    await expect(page.getByTestId('plan-line')).toHaveCount(0);
    expect(api.answers.at(-1)).toEqual({ at: plan.at, yes: true, together: 4, usd: 5, says: '' });
  });

  test('a plan that changes while it is read is read again', async ({ page }) => {
    api.sessions = [agent('lead', { plan })];
    await open(page, 'light');
    await page.getByRole('button', { name: 'Read the plan' }).click();
    await expect(page.getByRole('dialog')).toContainText('One writes, I look at it.');
    api.sessions = [agent('lead', { plan: { ...plan, at: '2026-01-01T00:01:00Z', how: 'Ten write.' } })];
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await expect(page.getByTestId('plan-line')).toContainText('lead has changed its plan and waits for you.');
    await page.getByRole('button', { name: 'Read the plan' }).click();
    await expect(page.getByRole('dialog')).toContainText('Ten write.');
  });

  test('an agent that has used its money goes on with more', async ({ page }) => {
    api.sessions = [agent('lead', { spent: { usd: 0.1 }, spent_below: { usd: 2 }, stat_sheet: { token_budget_usd: 2 } }), agent('other', { spent: { usd: 1 }, stat_sheet: { token_budget_usd: 2 } })];
    await open(page, 'light');
    const line = page.getByTestId('money-line');
    await expect(line).toHaveCount(1);
    await expect(line).toContainText('lead has used its $2.00 and waits.');
    expect(await paleTexts(page, '[data-testid="money-line"]')).toEqual([]);
    await line.getByLabel('Up to, in US dollars').fill('1');
    await line.getByRole('button', { name: 'Let it go on' }).click();
    await expect(line.getByRole('alert')).toContainText('$2.10 are used already');
    await line.getByLabel('Up to, in US dollars').fill('4.5');
    await line.getByRole('button', { name: 'Let it go on' }).click();
    await expect(line).toHaveCount(0);
    expect(api.answers).toEqual([{ usd: 1 }, { usd: 4.5 }]);
  });

  test('on a phone the person asks for a change', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 700 });
    api.sessions = [agent('lead', { plan })];
    await open(page);
    await page.getByRole('button', { name: 'Read the plan' }).click();
    await page.getByLabel(/What should be different/).fill('Only one helper');
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.getByRole('button', { name: 'Ask for a change' }).click();
    await expect(page.getByRole('dialog')).toHaveCount(0);
    expect(api.answers).toEqual([{ at: plan.at, yes: false, together: 2, usd: 3, says: 'Only one helper' }]);
  });
});
