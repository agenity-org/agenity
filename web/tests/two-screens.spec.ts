// One agent open on two screens of different size, in a real browser with the real program
// (program.ts). A terminal has one size for all who look at it: that of the screen in use.
import { test, expect, type Browser, type BrowserContextOptions, type Page } from '@playwright/test';
import { agenity, endAll, Gate, notBuilt, proxy, soon, type Agenity } from './program';

test.skip(notBuilt, 'the program is not built');
test.describe.configure({ timeout: 120_000 });
let pageErrors: string[];
test.beforeEach(() => { pageErrors = []; });
test.afterEach(async () => { await endAll(); expect(pageErrors, 'errors on the page').toEqual([]); });

// It draws as a coding agent does: a new screen when the size changed, and over its last
// lines, by counting them, whenever something happens. Here that is all the time.
const draws = `cat > "$HOME/draws" <<'END'
stty -echo -icanon
trap 'new=1' WINCH
new=1 text= n=0
while :; do
  now=$new new= # before it asks for the size: a signal after this line draws once more
  size=$(stty size); rows=\${size% *} cols=\${size#* }
  rule=$(printf '%*s' "$cols" '' | tr ' ' -)
  if [ "$now" ]; then
    printf '\\033[H\\033[2J\\033[3J'
    for i in {1..30}; do echo "long ago $i"; done
    echo "size $cols x $rows"
    for ((i = 5; i < rows; i++)); do echo "row $i"; done
  else printf '\\r\\033[1A\\033[J'
  fi
  printf '%s\\r\\n> %s\\r\\n%s\\r\\nat work %s\\033[2A\\r\\033[%dC' "$rule" "$text" "$rule" $((n++)) $((\${#text} + 2))
  key=; IFS= read -rsn1 -t 0.3 key; text+=$key # also when it says that it is too late: it can have the key and be too late
done
END
exec bash "$HOME/draws"
`;

type Screen = { page: Page; name: string; asked: string[] };
async function screen(browser: Browser, address: string, name: string, how: BrowserContextOptions, layout = ''): Promise<Screen> {
  const page = await (await browser.newContext(how)).newPage();
  const asked: string[] = [];
  page.on('pageerror', (e) => pageErrors.push(`${name}: ${e.message}`));
  page.on('websocket', (ws) => ws.on('framesent', (f) => { if (String(f.payload).startsWith('{"type":"resize"')) asked.push(String(f.payload)); }));
  await page.addInitScript((w) => {
    localStorage.setItem('chepherd-token', 'x');
    if (w) { localStorage.setItem('ws-workspaces-v6', w); localStorage.setItem('ws-chat-tab', 'added'); localStorage.setItem('ws-home-tab', 'added'); localStorage.setItem('ws-bar', 'sorted'); }
    const hidden = { get: () => (window as any).away === true };
    Object.defineProperty(document, 'hidden', hidden);
    Object.defineProperty(document, 'visibilityState', { get: () => (hidden.get() ? 'hidden' : 'visible') });
  }, layout);
  await page.goto(address + '/app/#agents');
  const tab = page.getByTestId('phone-tabs').getByRole('tab', { name: 'mine' });
  await expect(tab.or(page.locator('.xterm-rows')).first()).toBeVisible(soon);
  if (await tab.isVisible()) await tab.click();
  await expect(page.locator('.xterm-rows').first()).toBeVisible(soon);
  return { page, name, asked };
}
const desk = { viewport: { width: 1400, height: 900 } };
const phone = { viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true };

/** What is on a terminal, and whether the line one writes in is in sight. */
const looks = (page: Page, pane = 0) => page.locator('.term-body').nth(pane).evaluate((body) => {
  const cell = (body.querySelector('.xterm-screen') as HTMLElement);
  const lines = [...body.querySelectorAll('.xterm-rows > div')];
  const shown = lines.map((l) => (l.textContent ?? '').trimEnd());
  while (shown.length > 1 && !shown.at(-1)) shown.pop(); // the rest of a bigger screen may stay empty
  const b = body.getBoundingClientRect();
  const writes = lines[shown.findIndex((l) => l.startsWith('>'))]?.getBoundingClientRect();
  const [cols, rows] = (shown[0].match(/^size (\d+) x (\d+)$/) ?? []).slice(1).map(Number);
  return {
    shown, cols, rows,
    lineInSight: !!writes && writes.left >= b.left - 1 && writes.top >= b.top - 1 && writes.bottom <= b.bottom + 1,
    // Nothing to scroll, and no room for some columns or rows more.
    fits: body.scrollWidth <= body.clientWidth && body.scrollHeight <= body.clientHeight && b.width - cell.offsetWidth < 40 && b.height - cell.offsetHeight < 40,
  };
});
/** All that has to be on it, line by line. */
const clean = (cols: number, rows: number, text: string) => [
  `size ${cols} x ${rows}`, ...Array.from({ length: rows - 5 }, (_, i) => `row ${i + 5}`), '-'.repeat(cols), `> ${text}`.trimEnd(), '-'.repeat(cols), 'at work',
];
async function reads(s: Screen, text = '', fits?: boolean, pane = 0) {
  let last: Awaited<ReturnType<typeof looks>> | undefined;
  await expect(async () => {
    last = await looks(s.page, pane);
    expect(last.shown.map((l) => l.replace(/^at work \d+$/, 'at work')), `what ${s.name} shows`).toEqual(clean(last.cols, last.rows, text));
    expect(last.lineInSight, `${s.name}: the line one writes in is in sight`).toBe(true);
    if (fits !== undefined) expect(last.fits, `${s.name} has the size that fits`).toBe(fits);
  }).toPass({ timeout: 10_000 });
  return last!;
}
const write = async (s: Screen, text: string, pane = 0) => {
  await s.page.locator('.xterm-helper-textarea').nth(pane).focus();
  await s.page.keyboard.type(text);
};
async function both(browser: Browser, settings: Record<string, string> = {}) {
  const a = await agenity('none', settings, draws);
  const opens = async (name: string, how: BrowserContextOptions, layout = '') => {
    const gate = new Gate(), port = await proxy(a.port, (req) => ({ 'x-forwarded-host': req.headers.host! }), gate);
    return { ...await screen(browser, `http://localhost:${port}`, name, how, layout), gate };
  };
  return { a, opens };
}

// Who says its size last is a matter of milliseconds. Here it is known.
for (const [last, signal] of [['the phone', 'SIGTERM'], ['the desk', 'SIGKILL']] as const) {
  test(`a desk and a phone read the same agent, also after a ${signal}, when ${last} opens last`, async ({ browser }) => {
    const { a, opens } = await both(browser);
    const two = [];
    for (const [name, how] of last === 'the desk' ? [['the phone', phone], ['the desk', desk]] as const : [['the desk', desk], ['the phone', phone]] as const) two.push(await opens(name, how));
    const [one, other] = two;
    const connected = async () => { for (const s of two) await expect.poll(() => s.gate.open.size, { timeout: 40_000 }).toBe(1); };
    one.gate.holds = 1000; // after a restart it is the other way round
    const read = async () => { await one.page.waitForTimeout(1500); await reads(one, '', false); await reads(other, '', true); };
    await read();
    for (const s of two) for (const socket of s.gate.open) socket.destroy();
    await connected();
    await read();
    await a.restart(signal);
    await connected();
    await read();
  });
}

test('whoever writes has the size that fits, and who only looks takes it from nobody', async ({ browser }) => {
  const { opens } = await both(browser);
  const big = await opens('the desk', desk), small = await opens('the phone', phone);
  await write(small, 'a');
  await reads(small, 'a', true);
  await reads(big, 'a', false);
  await small.page.setViewportSize({ width: 390, height: 500 }); // as with the keyboard of the phone
  await expect.poll(async () => (await looks(small.page)).rows).toBeLessThan(30);
  const { rows } = await reads(small, 'a', true);
  expect((await reads(big, 'a', false)).rows, 'the desk follows').toBe(rows);
  await write(big, 'b');
  await reads(big, 'ab', true);
  await reads(small, 'ab', false);

  small.asked.length = 0;
  const pane = small.page.locator('.term-body'), finger = await small.page.context().newCDPSession(small.page);
  // Nobody draws a straight line with a finger.
  const touch = (type: string, ...at: { x: number; y: number }[]) => finger.send('Input.dispatchTouchEvent', { type: type as 'touchMove', touchPoints: at });
  await touch('touchStart', { x: 300, y: 300 });
  for (let i = 1; i <= 20; i++) await touch('touchMove', { x: 300 - 10 * i, y: 300 + i });
  await touch('touchEnd');
  await expect.poll(() => pane.evaluate((e) => e.scrollLeft), { message: 'the phone scrolls sideways' }).toBeGreaterThan(100);
  await pane.evaluate((e) => { e.scrollTop = 0; });
  await small.page.waitForTimeout(1000); // the agent goes on
  expect(await pane.evaluate((e) => e.scrollTop), 'and stays where the person put it').toBe(0);
  await reads(big, 'ab', true);
  expect(small.asked).toEqual([]);
  await small.page.touchscreen.tap(150, 300);
  await reads(small, 'ab', true);
  await reads(big, 'ab', false);
  expect(big.asked.length + small.asked.length, 'no more than one question for each act').toBeLessThan(8);
});

test('a page in the background connects again and again, and takes the size from nobody', async ({ browser }) => {
  const { opens } = await both(browser, { AGENITY_RECONNECT_AFTER: '1s' });
  const shows = (s: Screen, away: boolean) => s.page.evaluate((v) => { (window as any).away = v; document.dispatchEvent(new Event('visibilitychange')); }, away);
  const back = await opens('the page in the background', { viewport: { width: 900, height: 600 } });
  await reads(back, '', true);
  await shows(back, true);
  const front = await opens('the page in front', desk);
  await write(front, 'a');
  back.asked.length = 0;
  let sockets = 0;
  back.page.on('websocket', () => { sockets++; });
  await expect.poll(() => sockets, { timeout: 20_000 }).toBeGreaterThan(3);
  await reads(front, 'a', true);
  await reads(back, 'a', false);
  expect(back.asked).toEqual([]);
  await shows(back, false);
  await reads(back, 'a', true);
  await reads(front, 'a', false);
});

test('two panes of one agent on one page', async ({ browser }) => {
  const { opens } = await both(browser);
  const leaf = (id: string) => ({ kind: 'leaf', id, widget: 'terminal', config: { agent: 'mine' } });
  const s = await opens('the page', desk, JSON.stringify([{ id: 'w', name: 'Both', layout: { kind: 'h', id: 'h', ratio: 0.3, a: leaf('a'), b: leaf('b') } }]));
  await expect(s.page.locator('.xterm-rows')).toHaveCount(2);
  await expect.poll(() => s.asked.length, { message: 'both are open: each has asked for its size', ...soon }).toBeGreaterThan(1);
  for (const [pane, text] of [[0, 'a'], [1, 'ab'], [0, 'abc']] as const) {
    await write(s, text.at(-1)!, pane);
    await reads(s, text, true, pane);
    await reads(s, text, false, 1 - pane);
  }
  expect(s.asked.length, 'no more than one question for each act').toBeLessThan(8);

  // The person comes to a pane and writes before the daemon has answered.
  s.asked.length = 0;
  await s.page.locator('.xterm-helper-textarea').nth(1).evaluate((e: HTMLElement) => {
    e.focus();
    for (let i = 0; i < 3; i++) e.dispatchEvent(new KeyboardEvent('keydown', { key: 'Shift', bubbles: true }));
  });
  await reads(s, 'abc', true, 1);
  expect(s.asked, 'the same is asked for once').toHaveLength(1);
});
