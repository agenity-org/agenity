// An open terminal and the sign-in behind which it was opened, in a real browser, with
// the real program (program.ts) behind a gate. The gate is asked only when a connection
// opens, so the program ends each one after a while and the page connects again.
import { test, expect, type Page } from '@playwright/test';
import { agenity, anotherPage, dashboard, endAll, Gate, notBuilt, proxy, soon, types } from './program';

test.skip(notBuilt, 'the program is not built');
test.describe.configure({ timeout: 120_000 });
let pageErrors: string[];
test.beforeEach(({ page }) => { pageErrors = []; page.on('pageerror', (e) => pageErrors.push(e.message)); });
test.afterEach(async () => { await endAll(); expect(pageErrors, 'errors on the page').toEqual([]); });

async function behindAGate(page: Page, mode: 'none' | 'local', after = '') {
  const a = await agenity(mode, after ? { AGENITY_RECONNECT_AFTER: after } : {});
  const gate = new Gate();
  const port = await proxy(a.port, (req) => ({ 'x-forwarded-host': req.headers.host! }), gate);
  await dashboard(page, a, `http://localhost:${port}`);
  await types(page, a, 'first');
  return { a, gate };
}
const closed = (page: Page) => page.locator('.term-pane [role=status]');
const lines = async (page: Page) => (await page.locator('.xterm-rows > div').allTextContents()).map((l) => l.trim()).filter((l) => /^line/.test(l));
const count = (n: number) => Array.from({ length: n }, (_, i) => `line ${i + 1}.`);
const writes = (n: number) => `clear; stty -echo; (for i in $(seq 1 ${n}); do echo "line $i."; sleep 0.3; done; echo all) & `;

for (const mode of ['none', 'local'] as const) {
  test(`a person who is signed in does not notice that the terminal connects again (${mode})`, async ({ page }) => {
    const { a, gate } = await behindAGate(page, mode, '1s');
    await page.keyboard.type(`${writes(25)}cat > ${a.work}/typed\n`);
    await expect(page.locator('.xterm-rows')).toContainText('line 2.', soon);
    const before = gate.count('/attach');
    await page.evaluate(() => { // looks at every picture that the browser draws
      const seen = Object.assign(window, { pictures: 0, without: 0, screen: document.querySelector('.xterm') });
      const look = () => {
        seen.pictures++;
        const now = document.querySelector('.xterm');
        if (now !== seen.screen || !now!.querySelector('.xterm-rows')!.textContent!.includes('line 1.')) seen.without++;
        requestAnimationFrame(look);
      };
      requestAnimationFrame(look);
    });
    const text = Array.from({ length: 30 }, (_, i) => `what is typed ${i}`).join('\n') + '\n';
    await page.keyboard.type(text, { delay: 12 });
    await expect(page.locator('.xterm-rows')).toContainText('all', soon);
    await page.keyboard.press('Control+d');
    await expect.poll(() => a.has('typed') && a.read('typed'), soon).toBe(text.trim());
    expect(await lines(page)).toEqual(count(25));
    expect(gate.count('/attach') - before, 'how often it connected again').toBeGreaterThan(4);
    const { pictures, without } = await page.evaluate(() => ({ ...(window as any), screen: null }) as { pictures: number; without: number });
    expect(pictures).toBeGreaterThan(50);
    expect(without, 'pictures without what was on the screen').toBe(0);
    await expect(closed(page)).toHaveCount(0);
  });
}

test('the streams connect again too, and no event is shown twice', async ({ page }) => {
  const pane = (widget: string) => ({ kind: 'leaf', id: widget, widget, config: {} });
  await page.addInitScript((w) => { localStorage.setItem('ws-workspaces-v6', w); localStorage.setItem('ws-chat-tab', 'added'); localStorage.setItem('ws-home-tab', 'added'); localStorage.setItem('ws-bar', 'sorted'); }, JSON.stringify([{ id: 'mine', name: 'Mine', layout:
    { kind: 'h', id: 's', ratio: 0.5, a: pane('terminal'), b: { kind: 'v', id: 't', ratio: 0.5, a: pane('events'), b: pane('transcript') } } }]));
  const { a, gate } = await behindAGate(page, 'none', '1s');
  const events = async () => (await (await fetch(`http://127.0.0.1:${a.port}/api/v1/events?limit=80`)).json()).events.length;
  await expect(page.locator('.ev-count')).toHaveText(String(await events()), soon);
  await page.evaluate(() => {
    const seen = Object.assign(window, { most: 0 });
    const look = () => { seen.most = Math.max(seen.most, +(document.querySelector('.ev-count')?.textContent ?? 0)); requestAnimationFrame(look); };
    look();
  });
  await expect.poll(() => Math.min(gate.count('/events/stream'), gate.count('/teams/default/stream')), { timeout: 40_000 }).toBeGreaterThan(3);
  expect(await page.evaluate(() => (window as any).most)).toBe(await events());
});

test('what is typed while the network is gone arrives, also when the time ends meanwhile', async ({ page }) => {
  const { a, gate } = await behindAGate(page, 'none', '20s');
  await page.keyboard.type(`stty -echo; cat > ${a.work}/typed\n`);
  await page.waitForTimeout(16_000);
  for (const socket of gate.open) socket.pause(); // what the page sends is under way
  await page.keyboard.type('meanwhile\n');
  await page.waitForTimeout(16_000);
  for (const socket of gate.open) socket.resume();
  await expect.poll(() => a.has('typed') && a.read('typed'), soon).toBe('meanwhile');
});

test('after the laptop slept, the first key arrives', async ({ page }) => {
  const { a, gate } = await behindAGate(page, 'none');
  for (const socket of gate.open) socket.pause(); // it looks open and leads nowhere
  await page.evaluate(() => { const now = Date.now; Date.now = () => now() + 3_600_000; });
  await types(page, a, 'awake');
  expect(gate.count('/attach')).toBe(2);
});

test('after the laptop slept, the screen goes on by itself', async ({ page }) => {
  const { gate } = await behindAGate(page, 'none');
  await page.keyboard.type("(sleep 4; echo wo''ke) &\n");
  await expect(page.locator('.xterm-rows')).toContainText('sleep 4');
  for (const socket of gate.open) { socket.pause(); socket.cork(); } // it looks open and leads nowhere
  await page.evaluate(() => { const now = Date.now; Date.now = () => now() + 300_000; });
  await expect(page.locator('.xterm-rows')).toContainText('woke', soon);
  expect(gate.count('/attach')).toBe(2);
});

test('a gate that renews the sign-in on the way closes nothing', async ({ page }) => {
  const { a, gate } = await behindAGate(page, 'none');
  gate.renews = true;
  await expect.poll(() => gate.count('/renew'), { timeout: 8000 }).toBeGreaterThan(0);
  await page.waitForTimeout(4000);
  await expect(closed(page)).toHaveCount(0);
  await types(page, a, 'again');
  expect(gate.count('/attach')).toBe(1);
});

test('a gate that sends on to its sign-in page refuses too', async ({ page }) => {
  const { gate } = await behindAGate(page, 'none');
  gate.sendsOn = `http://localhost:${await anotherPage()}/`;
  await expect(closed(page)).toHaveText('This terminal is closed. You have to sign in again. Load this page again.', { timeout: 8000 });
  gate.sendsOn = '';
  await expect(closed(page)).toHaveCount(0, { timeout: 8000 });
});

test('when the sign-in is over, the terminal closes, says so, and opens after a new sign-in', async ({ page }) => {
  const { a, gate } = await behindAGate(page, 'none');
  gate.refuses = () => 401;
  await expect(closed(page)).toHaveText('This terminal is closed. You have to sign in again. Load this page again.', { timeout: 8000 });
  await expect.poll(() => gate.open.size).toBe(0);
  await page.locator('.xterm-helper-textarea').focus();
  await page.keyboard.type(`echo late > ${a.work}/late\n`);
  await page.waitForTimeout(3000);
  expect({ typed: a.has('late'), connected: gate.count('/attach') }).toEqual({ typed: false, connected: 1 });

  gate.refuses = () => 0; // after a sign-in in another tab
  await expect(closed(page)).toHaveCount(0, { timeout: 8000 });
  await types(page, a, 'again');
  expect(a.has('late')).toBe(false);
});

test('who has no access any more reads that, and the agents stay in the list', async ({ page }) => {
  const { gate } = await behindAGate(page, 'none');
  gate.refuses = () => 403;
  const words = 'You have no access any more. Load this page again; if that does not help, ask whoever gave you access.';
  await expect(closed(page)).toHaveText('This terminal is closed. ' + words, { timeout: 8000 });
  await expect(page.getByText(words, { exact: true })).toBeVisible();
  await expect(page.locator('.srow')).toHaveCount(1);
});

test('a terminal that is let in no more ends when its time is over, and does not try for ever', async ({ page }) => {
  const { a, gate } = await behindAGate(page, 'none', '2s');
  gate.refuses = (path) => (path.includes('/attach') ? 401 : 0);
  const before = gate.count('/attach');
  await expect.poll(() => gate.open.size, { timeout: 6000 }).toBe(0);
  await page.keyboard.type(`echo late > ${a.work}/late\n`);
  await expect(closed(page)).toHaveText('No connection to this terminal any more. Load this page again. What you typed last was not sent.', { timeout: 60_000 });
  const tries = gate.count('/attach') - before;
  expect(tries).toBeLessThan(12);
  await page.waitForTimeout(6000);
  expect(gate.count('/attach') - before).toBe(tries);
  expect(a.has('late')).toBe(false);
});

test('a connection that breaks goes on where it was', async ({ page }) => {
  const { a, gate } = await behindAGate(page, 'none');
  await page.keyboard.type(`${writes(20)}cat > ${a.work}/typed\n`);
  for (const line of ['line 4.', 'line 9.', 'line 14.']) {
    await expect(page.locator('.xterm-rows')).toContainText(line, soon);
    for (const socket of gate.open) socket.destroy();
    await expect.poll(() => gate.open.size).toBe(0);
    await page.keyboard.type('meanwhile\n');
  }
  await expect(page.locator('.xterm-rows')).toContainText('all', soon);
  await page.keyboard.press('Control+d');
  expect(await lines(page)).toEqual(count(20));
  await expect.poll(() => a.has('typed') && a.read('typed'), soon).toBe('meanwhile\n'.repeat(3).trim());
  expect(gate.count('/attach')).toBe(4);
});
