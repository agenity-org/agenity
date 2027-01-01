// The dashboard in a real browser (#770). It needs only the built
// page: `npm run build && npm run test:page`.
import { test, expect, type Page, type WebSocketRoute } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { addAgent } from './start';
import { claudeCode, LINK, signInWindow, signsIn, typesCode } from './claude';
import { bar, content, go, inPane, newArrangement, newWork, tells } from './page';
import { defaultLayout } from '../src/components/ws/layoutWs.js';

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

async function open(page: Page, theme: 'dark' | 'light' = 'dark') {
  await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
  await page.goto(api.url + '/app/#agents');
  await expect(bar(page)).toBeVisible();
}

test.describe('the window of a sign-in to Claude', () => {
  const ended = () => api.calls.filter((c) => c.startsWith('DELETE /api/v1/claude-logins/'));
  const connect = async (page: Page) => {
    await open(page);
    await page.getByRole('button', { name: 'Connect Claude account' }).click();
  };
  const asks = (page: Page) => expect(signInWindow(page).locator('.xterm-rows')).toContainText('Paste code here');
  const isEnded = () => expect.poll(ended).toEqual(['DELETE /api/v1/claude-logins/login-1']);

  test('shows Claude Code, and its link opens in a tab', async ({ page, context }) => {
    await connect(page);
    await asks(page);
    await context.route(LINK, (route) => route.fulfill({ body: 'the page of Anthropic' }));
    const opens = context.waitForEvent('page');
    await signInWindow(page).locator('.xterm-rows > div', { hasText: LINK.slice(0, 20) }).click({ position: { x: 60, y: 5 } });
    expect((await opens).url()).toBe(LINK);
  });
  test('ends when the person cancels, and the page of the lead stays', async ({ page }) => {
    await connect(page);
    await asks(page);
    await page.keyboard.press('Escape'); // a key of the program in it
    await expect(signInWindow(page)).toBeVisible();
    expect(ended()).toEqual([]);
    await signInWindow(page).getByRole('button', { name: 'Cancel' }).click();
    await isEnded();
    await expect(signInWindow(page)).toHaveCount(0);
    await expect(page.getByTestId('ws-start')).toContainText('First connect your account.');
  });
  test('ends when the person leaves the page', async ({ page }) => {
    await connect(page);
    await asks(page);
    await page.goto(api.url + '/favicon.svg');
    await isEnded();
  });
  test('ends when the person left before the daemon answered', async ({ page }) => {
    let answer = () => {};
    api.beginWaits = new Promise((done) => { answer = done; });
    await connect(page);
    await expect.poll(() => api.logins.length).toBe(1);
    await signInWindow(page).getByRole('button', { name: 'Cancel' }).click();
    await expect(signInWindow(page)).toHaveCount(0);
    expect(ended()).toEqual([]);
    answer();
    await isEnded();
  });
  test('closes by itself after a sign-in, and gives the account its name', async ({ page }) => {
    await connect(page);
    await asks(page);
    await page.getByLabel('Name (optional)').fill('For work');
    await signInWindow(page).locator('.xterm').click();
    await signsIn(page);
    await page.getByRole('button', { name: 'Change the lead' }).click();
    await expect(page.getByLabel('Account for lead')).toContainText('For work');
    await page.waitForTimeout(300);
    expect(ended()).toEqual([]);
    expect(api.asked.filter((a) => a.includes('good')), 'the code in a request').toEqual([]);
  });
  test('stays when nobody is signed in, and says so', async ({ page }) => {
    await connect(page);
    await typesCode(page, 'late');
    await expect(signInWindow(page).getByRole('alert')).toContainText('Nobody is signed in');
    await expect(signInWindow(page).locator('.xterm-rows')).toContainText("Couldn't log in");
    await page.getByRole('button', { name: 'Try again' }).click();
    await signsIn(page);
    expect(api.logins).toHaveLength(2);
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
    await page.getByRole('menuitemcheckbox', { name: /^three/ }).click();
    await expect.poll(connections).toEqual({ three: 2 });

    // Close a pane.
    await inPane(page.locator('.leaf', { has: page.locator('.term-pane') }).first(), 'Close pane');
    await expect.poll(connections).toEqual({ three: 1 });

    // An agent ends while its pane is open.
    api.sessions = [agent('one')];
    await expect(page.locator('.agent-pill .status')).toHaveCount(0, { timeout: 6000 });
  });

  test('a pane keeps one connection when the theme changes', async ({ page }) => {
    api.sessions = [agent('one')];
    await page.emulateMedia({ colorScheme: 'dark' });
    await open(page);
    await expect.poll(connections).toEqual({ one: 1 });
    const screen = page.locator('.xterm-viewport');
    await expect(screen).toHaveCSS('background-color', 'rgb(10, 10, 10)');
    // The device goes over to its light look while the person watches: nobody has chosen one here.
    await page.evaluate(() => localStorage.removeItem('chepherd-theme'));
    await page.emulateMedia({ colorScheme: 'light' });
    await expect(screen).toHaveCSS('background-color', 'rgb(250, 250, 250)');
    await page.waitForTimeout(1500); // a dropped connection is opened again after half a second
    // What is typed into a second one could overtake what the first still has to give.
    expect(opened).toBe(1);
  });

  test('a new pane takes the first agent that runs', async ({ page }) => {
    // Without agents nobody makes an arrangement: it is one of before, whose terminal nobody was given.
    await page.addInitScript((layout) => localStorage.setItem('ws-workspaces-v6', JSON.stringify([{ id: 'mine', name: 'Mine', layout }])), defaultLayout());
    await open(page);
    await page.goto(api.url + '/app/#/watch/mine');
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
      await newArrangement(page);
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
      await inPane(page.locator('.leaf', { has: page.locator('.agent-pill', { hasText: 'three' }) }), 'Close pane');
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
    await inPane(loading, 'Close pane'); // while its terminal still loads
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
    await addAgent(page);
  }

  for (const [what, row] of [
    ['a supervising agent', supervisor],
    ['a row of an agent from before the daemon was killed', { name: 'one-17', id: 'one-17', live: false, state: { name: 'one' } }],
  ] as const) {
    test(`${what} is alone`, async ({ page }) => {
      api.sessions = [row];
      await open(page);
      await expect(page.locator('.srow')).toHaveCount(1);
      await expect.poll(() => names(page)).toEqual(['Choose an agent']);
      expect(connected).toEqual([]);
      await goesOn(page, row);
    });
  }
  test('the last worker ends and the supervising agent stays', async ({ page }) => {
    api.sessions = [supervisor, agent('first')];
    await open(page);
    await expect.poll(() => names(page)).toEqual(['first']);
    api.sessions = [supervisor];
    await expect.poll(() => names(page), { timeout: 8000 }).toEqual(['Choose an agent']);
    await goesOn(page, supervisor);
  });
  test('in a workspace of the person too', async ({ page }) => {
    api.sessions = [supervisor];
    await open(page);
    await newArrangement(page);
    await expect(page.locator('.srow')).toHaveCount(1);
    await expect.poll(() => names(page)).toEqual(['Choose an agent']);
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
    await page.getByRole('menuitemcheckbox', { name: new RegExp(`^${name}`) }).click();
  };
  await newArrangement(page);
  await expect.poll(names).toEqual(['first']);
  await inPane(page.locator('.leaf', { has: page.locator('.agent-pill') }), 'Split right');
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
  await newArrangement(page);
  await expect(page.locator('.xterm')).toHaveCount(1);
  // Another agent makes the terminal anew. The observer runs before every timer, so the
  // new terminal is replaced before xterm.js has measured itself.
  await page.evaluate(() => new Promise<void>((done) => {
    const pick = (name: string) => [...document.querySelectorAll<HTMLElement>('.srow')].find((r) => r.textContent!.includes(name))!.querySelector('button')!.click();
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

test('About Agenity shows the version of the daemon', async ({ page }) => {
  api.sessions = [agent('lead')];
  await open(page);
  await tells(page, 'About');
  await expect(content(page).getByRole('definition').first()).toHaveText('1.2.3');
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
  for (const name of ['Pause', 'Restart', 'Hand over']) await expect(inspector.getByRole('button', { name })).toHaveCount(0);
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

test.describe('a lead decides', () => {
  const plan = { goal: 'Make the page fast', state: 'waits', at: '2026-01-01T00:00:00Z', how: 'One writes, I look at it.', together: 2, usd: 3, agents: [{ program: 'opencode', model: 'deepseek/deepseek-flash', does: 'writes the code', skills: ['tdd', 'debugging'] }] };

  for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 700 }]) {
    test(`work begins with a message to a lead, and the conversation goes on in the Chat, ${size.width} wide`, async ({ page }, info) => {
      await page.setViewportSize(size);
      api.claude = [{ id: 'c1', label: 'my account' }];
      api.vault = [{ id: 'k1', label: 'my key', provider: 'deepseek-api' }];
      api.chosen.git_account = 'embedded';
      await open(page, 'light');
      const start = page.getByTestId('ws-start'), send = start.getByRole('button', { name: 'Send' });
      // Nothing has to be chosen: the strongest model that is connected leads.
      await expect(start.locator('.runs')).toContainText('Your lead is Claude Code with Opus 5.6.');
      await expect(start.getByText('First connect your account')).toHaveCount(0);
      await expect(send).toBeDisabled();
      await start.getByRole('textbox').fill('Make a website for my coffee shop');
      await page.screenshot({ path: info.outputPath('start.png') });
      expect(await paleTexts(page, '[data-testid="ws-start"]')).toEqual([]);
      await expect(send).toBeInViewport({ ratio: 1 });
      await start.getByRole('textbox').press('Enter');
      await expect(page.getByTestId('message')).toContainText('Make a website for my coffee shop');
      await expect(page.getByTestId('conversation')).toContainText('Tech Lead');
      await expect(page.getByTestId('conversation')).toContainText('website-coffee-shop');
      await expect(page.getByTestId('chat-box')).toBeVisible();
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
    await start.getByRole('button', { name: 'Connect Claude account' }).click();
    await signsIn(page);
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
    await newWork(page);
    const start = page.getByTestId('ws-start');
    await start.getByRole('textbox').fill('Repair the login');
    await start.getByRole('textbox').press('Enter');
    await expect.poll(() => api.launched.length).toBe(1);
    expect(api.launched[0]).toMatchObject({ stat_sheet: { model_tier: 'house/opus' }, claude_token_id: 'h1' });
    api.claude = [{ id: 'c1', label: 'my account' }];
    await page.reload();
    await newWork(page);
    await expect(page.getByTestId('ws-start').locator('.runs')).toContainText('Your lead is Claude Code with Opus 5.6.');
  });

  // The accounts are slow to come, and the person is not.
  for (const account of [true, false]) {
    test(`who presses Enter before the page knows the accounts ${account ? 'is heard' : 'is asked for one, and keeps the words'}`, async ({ page }) => {
      api.installed = [HOUSE];
      if (account) api.vault = [{ id: 'h1', label: 'my key', provider: 'house-api' }];
      else api.installed = [];
      let go = () => {};
      const slow = new Promise<void>((done) => { go = done; });
      await page.route('**/api/v1/vault', async (route) => { await slow; await route.continue(); });
      await open(page);
      await newWork(page);
      const start = page.getByTestId('ws-start');
      await start.getByRole('textbox').fill('Repair the login');
      await start.getByRole('textbox').press('Enter');
      await expect(start.getByRole('button', { name: 'Your lead is starting…' })).toBeDisabled();
      expect(api.launched).toEqual([]);
      go();
      if (account) {
        await expect.poll(() => api.launched.length).toBe(1);
        expect(api.launched[0]).toMatchObject({ goal: 'Repair the login', claude_token_id: 'h1' });
      } else {
        await expect(start.getByRole('heading', { name: /First connect your account/ })).toBeVisible();
        await expect(start.getByRole('textbox').first()).toHaveValue('Repair the login');
        await expect(start.getByRole('textbox').first()).toBeEnabled();
        expect(api.launched).toEqual([]);
      }
    });
  }

  test('the person takes another model, code that is there, and allows its settings', async ({ page }) => {
    api.vault = [{ id: 'k1', label: 'my key', provider: 'deepseek-api' }];
    api.sessions = [agent('lead', { team: 'first', plan: { goal: 'x' } })];
    api.untrusted = '/work/shop';
    api.launchError = 'this folder has settings of its own';
    api.repos = { embedded: ['agenity/shop'] };
    api.chosen.git_account = 'embedded';
    await open(page);
    await newWork(page);
    const start = page.getByRole('dialog', { name: 'New work' });
    await expect(start.getByRole('button', { name: 'Go on with the Tech Lead of first' })).toBeVisible();
    await expect(start.locator('.runs')).toContainText('with DeepSeek V4.1 Flash'); // it did best at leading
    await start.getByRole('button', { name: 'Change the lead' }).click();
    await start.getByLabel('Model for lead').selectOption('deepseek/deepseek-v4-pro');
    await start.getByRole('textbox').first().fill('Repair the login');
    await expect(start.locator('.project')).toContainText('A new project, repair-login, on the built-in Git server.');
    await start.getByRole('button', { name: 'Change the project' }).click();
    await start.getByRole('radio', { name: 'agenity/shop' }).check();
    await expect(start.locator('.project')).toContainText('Project agenity/shop on the built-in Git server.');
    await start.getByRole('button', { name: 'Send' }).click();
    await expect(start.getByRole('alert')).toContainText('this folder has settings of its own');
    await start.getByRole('button', { name: 'Trust this folder and start' }).click();
    await expect(start).toHaveCount(0);
    expect(api.launched.at(-1)).toMatchObject({ name: 'lead-2', team: 'shop', agent: 'opencode', claude_token_id: 'k1', cwd: '/home/chepherd/repos/shop', stat_sheet: { model_tier: 'deepseek/deepseek-v4-pro' } });
  });

  test('the model that the person took stays while they look for the project and its name', async ({ page }) => {
    api.vault = [{ id: 'k0', label: 'another key', provider: 'deepseek-api' }, { id: 'k1', label: 'my key', provider: 'deepseek-api' }];
    api.git = 'http://127.0.0.1:3000';
    api.sessions = [agent('lead', { team: 'shop', repo_url: 'http://127.0.0.1:3000/agenity/shop', plan: { goal: 'x' } })];
    api.repos = { embedded: ['agenity/shop', 'agenity/login'] };
    api.chosen.git_account = 'embedded';
    await open(page);
    await newWork(page);
    const start = page.getByRole('dialog', { name: 'New work' }), is = start.locator('.runs');
    await start.getByRole('textbox').first().fill('Repair the login');
    if (await start.getByRole('button', { name: 'Change the project' }).count()) await start.getByRole('button', { name: 'Change the project' }).click();
    await start.getByRole('radio', { name: 'A new project' }).check();
    await start.getByRole('button', { name: 'Change the lead' }).click();
    await start.getByLabel('Model for lead').selectOption('deepseek/deepseek-v4-pro');
    await start.getByLabel('Account for lead').selectOption('k1');
    await start.getByRole('button', { name: 'Done with the lead' }).click();
    await expect(is).toContainText('with DeepSeek V4 Pro');
    await start.getByRole('radio', { name: 'agenity/shop' }).check();
    await expect(is, 'the project has a lead, and what it runs on is no question').toHaveCount(0);
    await start.getByRole('radio', { name: 'A new project' }).check();
    await expect(is).toContainText('with DeepSeek V4 Pro');
    await start.getByRole('textbox', { name: 'Name', exact: true }).fill('login');
    await start.getByRole('button', { name: 'Send' }).click();
    await expect(start.getByRole('alert')).toContainText('There is a project login already.');
    await expect(is).toContainText('with DeepSeek V4 Pro');
    await start.getByRole('textbox', { name: 'Name', exact: true }).fill('login-2');
    await start.getByRole('button', { name: 'Send' }).click();
    await expect(start).toHaveCount(0);
    expect(api.launched.at(-1)).toMatchObject({ agent: 'opencode', claude_token_id: 'k1', stat_sheet: { model_tier: 'deepseek/deepseek-v4-pro' } });
  });

  for (const width of [1280, 390]) {
    test(`the person reads the plan and answers in the conversation, ${width} wide`, async ({ page }, info) => {
      await page.setViewportSize({ width, height: 800 });
      api.sessions = [agent('lead', { plan: { ...plan, uncounted: ['Claude Code'] }, spent: { usd: 0.25 }, spent_below: { usd: 0 }, stat_sheet: { token_budget_usd: 2 } })];
      await open(page, 'light');
      await expect(page.getByTestId('plan-line')).toContainText('Tech Lead has a plan. Say yes in the conversation, or what should be different.');
      await page.getByRole('button', { name: 'Read the plan' }).click();
      const dialog = page.getByRole('dialog', { name: 'The plan of Tech Lead' });
      for (const text of ['Make the page fast', 'One writes, I look at it.', 'writes the code', 'OpenCode, DeepSeek V4.1 Flash, with the skills tdd, debugging', 'At most 2 helpers at the same time, and $3.00 in all.', '$0.25 are used so far', 'Claude Code works on your own account there.']) await expect(dialog).toContainText(text);
      await page.screenshot({ path: info.outputPath('plan.png') });
      expect(await paleTexts(page, 'dialog')).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      await expect(dialog.getByRole('button'), 'nothing is approved here').toHaveCount(1);
      await expect(dialog.getByRole('button')).toHaveAccessibleName('Close');
      // The lead proposes another one meanwhile, and then the person has said yes.
      api.sessions = [agent('lead', { plan: { ...plan, at: '2026-01-01T00:01:00Z', how: 'Ten write.' } })];
      await expect(dialog).toContainText('Ten write.');
      api.sessions = [agent('lead', { plan: { ...plan, state: 'approved', heard: '2026-01-01T00:01:00Z' } })];
      await expect(dialog).toHaveCount(0);
      await expect(page.getByTestId('plan-line')).toHaveCount(0);
      expect(api.answers).toEqual([]);
    });
  }

  for (const theme of ['light', 'dark'] as const) {
    test(`a plan holds at once: the person reads it, and the line is gone, ${theme}`, async ({ page }, info) => {
      const holds = { ...plan, state: 'approved' };
      api.sessions = [agent('lead', { plan: holds }), agent('second', { plan: { goal: 'x' } })];
      await open(page, theme);
      const line = page.getByTestId('plan-begun');
      await expect(line, 'the other places say who works on what themselves').toHaveCount(0);
      await go(page, 'Home');
      await expect(line).toHaveCount(1);
      await expect(line).toContainText('Tech Lead works by a plan.');
      await expect(page.getByTestId('plan-line')).toHaveCount(0);
      expect(await paleTexts(page, '[data-testid="plan-begun"]')).toEqual([]);
      await page.screenshot({ path: info.outputPath('begun.png') });
      await line.getByRole('button', { name: 'Read it' }).click();
      const dialog = page.getByRole('dialog', { name: 'The plan of Tech Lead' });
      for (const text of ['One writes, I look at it.', 'At most 2 helpers at the same time, and $3.00 in all.', 'If something should be different, say so in the conversation.']) await expect(dialog).toContainText(text);
      await dialog.getByRole('button', { name: 'Close' }).click();
      await expect(line).toHaveCount(0);
      await page.reload();
      await expect(bar(page)).toBeVisible();
      await expect(line).toHaveCount(0);
      api.sessions = [agent('lead', { plan: { ...holds, at: '2026-01-02T00:00:00Z', agents: [], together: 0, usd: 0 } })]; // the next one
      await expect(line).toContainText('Tech Lead works by a plan.');
      await line.getByRole('button', { name: 'Read it' }).click();
      await expect(dialog).toContainText('does it alone.');
      await page.keyboard.press('Escape');
      api.sessions = [agent('lead', { plan: { ...holds, at: '2026-01-02T00:00:30Z' } })];
      await expect(line).toHaveCount(1);
      api.sessions = [agent('lead', { plan: { ...holds, at: '2026-01-02T00:00:00Z', heard: '2026-01-02T00:01:00Z' } })]; // they have written to it
      await expect(line).toHaveCount(0);
    });
  }

  test('what is more than the person has set waits, and the lead works on', async ({ page }, info) => {
    api.sessions = [agent('lead', { plan: { ...plan, together: 5, usd: 40, before: { ...plan, state: 'approved', together: 2, usd: 20 } } })];
    await open(page, 'light');
    const line = page.getByTestId('plan-line');
    await expect(line).toContainText('Tech Lead works, and wants more than you have set: at most 5 helpers at the same time, and at most $40.00 in all. Say yes in the conversation');
    await line.getByRole('button', { name: 'Read the plan' }).click();
    await expect(page.getByTestId('until-yes')).toHaveText('Until you say yes it works on at most 2 helpers at the same time, and at most $20.00 in all.');
    await page.screenshot({ path: info.outputPath('until.png') });
  });

  test('who wants to be asked first says so in the settings', async ({ page }, info) => {
    await open(page, 'light');
    await tells(page, 'All agents');
    const box = page.getByLabel('Ask me before bigger work');
    await expect(box).not.toBeChecked();
    await page.screenshot({ path: info.outputPath('asks.png') });
    await box.check();
    await expect(page.getByText('Saved. A lead asks you before its next plan.')).toBeVisible();
    expect(api.chosen).toMatchObject({ ask_first: true });
    await page.reload();
    await tells(page, 'All agents');
    await expect(box).toBeChecked();
    await box.uncheck();
    await expect(page.getByText('Saved. The next plan of a lead holds at once.')).toBeVisible();
    expect(api.chosen).toMatchObject({ ask_first: false });
  });

  test('the person sets how many helpers one lead may have', async ({ page }) => {
    await open(page, 'light');
    await tells(page, 'All agents');
    const most = page.getByLabel('Helpers of one lead at the same time, at most');
    await expect(most).toHaveValue('5');
    await most.fill('60');
    await most.blur();
    await expect(page.getByText('Between 1 and 50 helpers can work at the same time.')).toBeVisible();
    await most.fill('12');
    await most.blur();
    await expect(page.getByText('Saved. It holds from the next start of a helper on.')).toBeVisible();
    expect(api.chosen).toMatchObject({ together: 12 });
  });

  test('an agent that has used its money goes on with more', async ({ page }) => {
    api.sessions = [agent('lead', { spent: { usd: 0.1 }, spent_below: { usd: 2 }, stat_sheet: { token_budget_usd: 2 } }), agent('other', { spent: { usd: 1 }, stat_sheet: { token_budget_usd: 2 } })];
    await open(page, 'light');
    const line = page.getByTestId('money-line');
    await expect(line).toHaveCount(1);
    await expect(line).toContainText('Tech Lead has used its $2.00 and waits.');
    expect(await paleTexts(page, '[data-testid="money-line"]')).toEqual([]);
    await line.getByLabel('Up to, in US dollars').fill('1');
    await line.getByRole('button', { name: 'Let it go on' }).click();
    await expect(line.getByRole('alert')).toContainText('$2.10 are used already');
    await line.getByLabel('Up to, in US dollars').fill('4.5');
    await line.getByRole('button', { name: 'Let it go on' }).click();
    await expect(line).toHaveCount(0);
    expect(api.answers).toEqual([{ usd: 1 }, { usd: 4.5 }]);
  });
});
