// A terminal in every place that shows one: whoever works with the keyboard gets out of it and into it again, and at every
// width it is wide enough to be read. The first part needs only the built page, the second the real program (program.ts).
import { test, expect, type Locator, type Page } from '@playwright/test';
import { claudeCode, signInWindow } from './claude';
import { paleTexts } from './contrast';
import { agent, standIn, type StandIn } from './stand-in';
import { agenity, endAll, notBuilt, soon } from './program';
import { arrange, opensFilter } from './page';

const pane = (page: Page, name: string) => page.locator(`.term-pane[data-agent="${name}"]`);
const inside = (of: Locator) => of.locator('.xterm-helper-textarea');
const door = (of: Locator) => of.getByRole('button', { name: /^Enter goes into the terminal/ });
const wayOut = (of: Locator) => of.getByText('Ctrl+M leaves the terminal');

test('an agent whose words not everybody may read says so in place of its screen', async ({ page }) => {
  const api = await standIn(), says = 'This agent has read documents that not everybody here may open. Only Grace reads it.';
  api.sessions = [agent('one'), agent('two')];
  await page.route(/sessions\/one\/peer-status/, (r) => r.fulfill({ status: 409, json: { error: says, name: 'one', state: 'theirs' } }));
  await page.route(/sessions\/two\/peer-status/, (r) => r.fulfill({ json: {} }));
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.setViewportSize({ width: 1400, height: 900 });
  await page.goto(`${api.url}/app/#/agent/one`);
  await expect.poll(async () => (await pane(page, 'one').locator('.xterm-rows > div').allTextContents()).join('').replaceAll('\u00a0', ' ')).toContain('Only Grace reads it.');
  await page.goto(`${api.url}/app/#/agent/two`);
  await expect(pane(page, 'two').locator('.xterm-rows')).toContainText('no connection to this terminal');
  await api.close();
});

test('the terminals are those of the project that is chosen, and the program has the name that a person knows', async ({ page }) => {
  const api = await standIn();
  api.sessions = [agent('ann', { team: 'shop' }), agent('ben', { team: 'shop' }), agent('rita', { team: 'reader' })];
  await page.route(/sessions\/\w+\/peer-status/, (r) => r.fulfill({ json: {} }));
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.setViewportSize({ width: 2400, height: 1400 }); // room for three
  const shows = (...names: string[]) => expect.poll(() => page.locator('.term-pane').evaluateAll((all) => all.map((e) => (e as HTMLElement).dataset.agent).sort())).toEqual(names);
  await page.goto(`${api.url}/app/#/watch/mine`);
  await shows('ann', 'ben', 'rita');
  await page.goto(`${api.url}/app/?project=reader#/watch/mine`);
  await shows('rita');
  await page.goto(`${api.url}/app/?project=shop#/watch/mine`);
  await shows('ann', 'ben');
  // On a phone "Terminals" is a terminal, not one more list of the agents. The list is a tap away.
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(`${api.url}/app/?project=shop#/team/agents`);
  await page.goto(`${api.url}/app/?project=shop#/watch/mine`);
  await expect(page.locator('.term-pane')).toHaveCount(1);
  await page.getByRole('tab', { name: 'Agents' }).click();
  await expect(page.locator('.term-pane')).toHaveCount(0);
  await page.setViewportSize({ width: 1600, height: 1000 });
  await page.goto(`${api.url}/app/#/agents/record/ann`);
  await page.locator('#content').getByRole('link', { name: 'About' }).or(page.locator('#content').getByRole('tab', { name: 'About' })).or(page.locator('#content').getByRole('button', { name: 'About' })).first().click();
  await expect(page.locator('.inspector .fact').filter({ hasText: 'Program' })).toHaveText(/Program\s*Claude Code/);
  await api.close();
});

test.describe('with the keyboard alone', () => {
  let api: StandIn;
  let typed: Record<string, string>; // what arrived, by agent
  let pageErrors: string[];
  test.beforeEach(async ({ page }) => {
    api = await standIn();
    api.sessions = [agent('one'), agent('three')];
    typed = {};
    pageErrors = [];
    page.on('pageerror', (e) => pageErrors.push(e.message));
    await page.routeWebSocket(/\/attach/, (ws) => {
      const url = new URL(ws.url()), name = url.pathname.split('/').at(-2)!;
      ws.send(JSON.stringify({ type: 'from', run: url.searchParams.get('run'), at: 0 }));
      ws.send(Buffer.from(`I am ${name}\r\n`));
      ws.onMessage((m) => { if (!String(m).startsWith('{')) typed[name] = (typed[name] || '') + m; });
      ws.onClose(() => ws.close());
    });
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  });
  test.afterEach(async () => {
    await api.close();
    expect(pageErrors, 'errors on the page').toEqual([]);
  });

  /** Goes on with one key until this has the keyboard. */
  async function until(page: Page, key: string, there: Locator) {
    for (let i = 0; i < 90; i++) {
      if (await there.evaluate((e) => e === document.activeElement)) return;
      await page.keyboard.press(key);
    }
    throw new Error(`${key} does not lead there`);
  }
  /** Where the keyboard is, seen from this terminal. From the last thing on a page it goes to the browser, which a test does not see. */
  const isBeyond = (of: Locator) => of.evaluate((e) => {
    const follows = (it: Element) => !!(e.compareDocumentPosition(it) & Node.DOCUMENT_POSITION_FOLLOWING) && !e.contains(it);
    const at = document.activeElement!, isLast = ![...document.querySelectorAll<HTMLElement>('a[href], button, input, textarea, [tabindex]')].some((it) => it.tabIndex >= 0 && follows(it) && it.checkVisibility());
    return e.contains(at) ? (at.matches('.term-door') && isLast ? 'behind it' : `in it, at ${at.tagName}.${at.className}`) : follows(at) || at === document.body ? 'behind it' : 'before it';
  });

  for (const [where, address, width] of [
    ['alone on the page', '#/agent/one', 900],
    ['beside the conversation', '#/agent/one', 1400],
    ['side by side', '#/watch/agents', 1400],
    ['side by side, one at a time', '#/watch/agents', 1024],
    ['side by side, as wide as a phone', '#/watch/agents', 390],
  ] as const) {
    test(`into a terminal and out of it: ${where}`, async ({ page }, info) => {
      await page.setViewportSize({ width, height: 900 });
      await page.goto(`${api.url}/app/${address}`);
      if (width === 390) await page.getByRole('tab', { name: 'one' }).click();
      const of = pane(page, 'one');
      await expect(of.locator('.xterm-rows')).toContainText('I am one');
      // The first Tab from the top of the page, and on.
      await page.evaluate(() => { (document.activeElement as HTMLElement | null)?.blur(); });
      await expect(wayOut(of)).toBeHidden();
      await until(page, 'Tab', door(of));
      await expect(door(of), 'the keyboard is seen on it').toBeVisible();
      await page.screenshot({ path: info.outputPath(`t-door-${width}.png`) });
      expect(typed).toEqual({});

      await page.keyboard.press('Enter');
      await expect(inside(of)).toBeFocused();
      await expect(inside(of)).toHaveAccessibleName('Terminal of one');
      await expect(inside(of)).toHaveAccessibleDescription('Ctrl+M leaves the terminal');
      await expect(wayOut(of), 'the way out is named where the keyboard is').toBeVisible();
      await expect(door(of)).not.toBeInViewport({ ratio: 1 });
      await page.screenshot({ path: info.outputPath(`t-in-${width}.png`) });
      for (const theme of ['dark', 'light']) {
        await page.evaluate((t) => { document.documentElement.dataset.theme = t; }, theme);
        expect(await paleTexts(page, '.way'), theme).toEqual([]);
        if (theme === 'dark') await page.screenshot({ path: info.outputPath(`t-dark-${width}.png`) });
      }
      // What Claude Code and shells need goes to them, Enter too; the key that leads out does not.
      for (const key of ['Tab', 'Shift+Tab', 'Escape', 'F6', 'Enter', 'Control+l', 'm']) await page.keyboard.press(key);
      await expect.poll(() => typed.one).toBe('\t\x1b[Z\x1b\x1b[17~\r\fm');
      await expect(inside(of)).toBeFocused();
      await page.keyboard.press('Control+m');
      await expect(door(of)).toBeFocused();
      await expect(wayOut(of)).toBeHidden();
      await page.waitForTimeout(200);
      expect(typed, 'nothing of it reaches a terminal').toEqual({ one: '\t\x1b[Z\x1b\x1b[17~\r\fm' });

      // One stop for the keyboard, forwards and back.
      await page.keyboard.press('Tab');
      expect(await isBeyond(of)).toBe('behind it');
      await until(page, 'Shift+Tab', door(of));
      await page.keyboard.press('Shift+Tab');
      expect(await isBeyond(of)).toBe('before it');
      await page.keyboard.press('Tab');
      await page.keyboard.press('Space'); // the other key of a button
      await expect(inside(of)).toBeFocused();
      await page.waitForTimeout(200);
      expect(typed).toEqual({ one: '\t\x1b[Z\x1b\x1b[17~\r\fm' });
    });
  }

  test('from one terminal to the one beside it, and where one types is marked', async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 900 });
    await page.goto(`${api.url}/app/#/watch/agents`);
    const one = pane(page, 'one'), three = pane(page, 'three');
    await expect(three.locator('.xterm-rows')).toContainText('I am three');
    await one.locator('.xterm').click();
    await page.keyboard.press('Control+m');
    await page.keyboard.press('Control+Alt+ArrowRight');
    await expect(door(three)).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(inside(three)).toBeFocused();
    await expect(page.locator('.leaf.is-focused')).toHaveCount(1);
    await expect(page.locator('.leaf.is-focused .term-pane')).toHaveAttribute('data-agent', 'three');
    // Without the way over the panes: Tab goes to the first one, Enter into it, and the mark goes along.
    await page.keyboard.press('Control+m');
    await until(page, 'Shift+Tab', door(one));
    await page.keyboard.press('Enter');
    await expect(page.locator('.leaf.is-focused .term-pane')).toHaveAttribute('data-agent', 'one');
    await page.keyboard.type('x');
    await expect.poll(() => typed).toEqual({ one: 'x' });
  });

  test('the screen of Agenity itself takes no key, so Tab goes on by itself', async ({ page }) => {
    api.itself = { program: 'Claude Code', model: 'Sonnet 5.6', account: 'my plan' };
    await page.goto(`${api.url}/app/#/agent/Agenity`);
    const of = pane(page, 'Agenity'), line = page.getByTestId('itself-work').getByRole('textbox', { name: 'Write to Agenity' });
    await expect(of.locator('.xterm-rows')).toContainText('I am Agenity');
    await of.locator('.xterm-screen').click();
    await expect(inside(of)).toBeFocused();
    await page.keyboard.press('Tab');
    expect(await isBeyond(of)).not.toBe('in it');
    await of.locator('.xterm-screen').click();
    await page.keyboard.press('Control+m');
    await expect(door(of)).toBeFocused();
    await page.keyboard.press('Space');
    await expect(inside(of)).toBeFocused();
    await page.keyboard.type('hello');
    await expect(line).toHaveValue('hello');
    expect(typed).toEqual({});
  });

  test('the window of a sign-in: out of its terminal, to what stands around it, and in again', async ({ page }) => {
    api.sessions = [];
    await claudeCode(page, api);
    await page.goto(`${api.url}/app/#/watch/agents`);
    await page.getByRole('button', { name: 'Connect Claude account' }).click();
    const of = signInWindow(page).locator('.term-pane');
    await expect(of.locator('.xterm-rows')).toContainText('Paste code here if prompted >');
    await expect(inside(of)).toBeFocused();
    await expect(wayOut(of)).toBeVisible();
    await page.keyboard.press('Tab');
    await expect(inside(of), 'a key of the program in it').toBeFocused();
    await page.keyboard.press('Control+m');
    await expect(door(of)).toBeFocused();
    await until(page, 'Tab', signInWindow(page).getByRole('button', { name: 'Cancel' }));
    await until(page, 'Shift+Tab', door(of));
    await page.keyboard.press('Enter');
    await expect(inside(of)).toBeFocused();
  });

  test.describe('on a phone', () => {
    test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });
    test('the line comes only when somebody types with real keys', async ({ page }) => {
      await page.goto(`${api.url}/app/#/agent/one`);
      const of = pane(page, 'one');
      await expect(of.locator('.xterm-rows')).toContainText('I am one');
      await of.locator('.xterm-screen').tap();
      await expect(inside(of)).toBeFocused();
      await page.keyboard.insertText('hello');
      await expect(wayOut(of)).toBeHidden();
      await expect(door(of)).toHaveCount(0);
      await page.keyboard.press('Control+m');
      await expect(door(of)).toBeFocused();
      await page.keyboard.press('Enter');
      await expect(wayOut(of)).toBeVisible();
      await expect.poll(() => typed.one).toBe('hello');
    });
  });
});

// Each agent writes down which size its terminal has, whenever that changes. They share one home, so each has a file of its own: one that is
// written anew while another one starts from it is empty for a moment, and that one ends at once.
const saysItsSize = `cat > "$HOME/says-$$" <<'END'
stty -echo
trap 'new=1' WINCH
new=1
while :; do
  if [ "$new" ]; then
    new= # before it asks for the size: a signal after this line says it once more
    printf '\\033[H\\033[2J\\033[3Jsize %s\\r\\n' "$(stty size)"
  fi
  sleep 0.2
done
END
exec bash "$HOME/says-$$"
`;

test.describe('at every width, with the real program', () => {
  test.skip(notBuilt, 'the program is not built');
  test.describe.configure({ timeout: 240_000 });
  test.afterEach(endAll);

  /** Each terminal on the page: what its program believes, what is shown, and whether that fills its pane. */
  const terminals = (page: Page) => page.locator('.term-pane').evaluateAll((all) => all.map((e) => {
    const body = e.querySelector('.term-body') as HTMLElement, screen = e.querySelector('.xterm-screen') as HTMLElement;
    const [, rows, cols] = (e.querySelector('.xterm-rows')?.textContent ?? '').match(/size (\d+) (\d+)/)?.map(Number) ?? [];
    const letter = (e.querySelector('.xterm-char-measure-element') as HTMLElement).getBoundingClientRect().width / 32;
    return {
      name: (e as HTMLElement).dataset.agent, rows, cols, shown: Math.round(screen.offsetWidth / letter), width: Math.round(e.getBoundingClientRect().width),
      room: [body.clientWidth, body.clientHeight, screen.offsetWidth, screen.offsetHeight], fills: body.scrollWidth <= body.clientWidth && body.scrollHeight <= body.clientHeight && body.clientWidth - screen.offsetWidth < 40 && body.clientHeight - screen.offsetHeight < 40,
    };
  }));

  test('each terminal is wide enough to be read, has the size that is shown, and keeps it', async ({ page }, info) => {
    const a = await agenity('none', {}, saysItsSize);
    for (const name of ['tester', 'writer', 'reviewer', 'keeper']) {
      const r = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name, team: 'default', agent: 'sovereign-shell', cwd: a.work }) });
      expect(r.status, await r.text()).toBe(201);
    }
    const names = ['keeper', 'mine', 'reviewer', 'tester', 'writer'];
    const asked: string[] = [];
    page.on('websocket', (ws) => ws.on('framesent', (f) => { if (String(f.payload).startsWith('{"type":"resize"')) asked.push(ws.url().split('/').at(-2) + String(f.payload)); }));
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.goto(`http://127.0.0.1:${a.port}/app/#/watch/agents`);

    const kept = () => page.evaluate(() => localStorage.getItem('ws-workspaces-v6'));
    const shape = (text: string | null) => JSON.stringify(JSON.parse(text!), (key, value) => (['id', 'config'].includes(key) ? undefined : value));
    let made = '';
    for (const arrangement of ['Agents', 'Terminal']) {
      for (const [width, height] of [[1920, 1080], [1400, 900], [1360, 768], [1024, 768], [768, 1024], [720, 900], [390, 844], [320, 640], [1024, 768], [1920, 1080]]) {
        const at = `${arrangement}, ${width} x ${height}`;
        await page.setViewportSize({ width, height });
        await arrange(page, arrangement);
        const tabs = page.getByTestId('phone-tabs').getByRole('tab');
        await expect(page.locator('.term-pane').or(tabs).first()).toBeVisible(soon);
        if (!(await page.locator('.term-pane').count())) await tabs.filter({ hasText: 'mine' }).click();
        await expect(page.locator('.term-pane').first()).toBeVisible(soon);
        const screen = await page.evaluate(() => (document.querySelector('.stage-grid') as HTMLElement).clientWidth);
        await expect(async () => {
          const all = await terminals(page);
          expect(all.length).toBeGreaterThan(0);
          expect(all.map((t) => t.name), `${at}: nobody stands there twice`).toEqual([...new Set(all.map((t) => t.name))]);
          for (const t of all) {
            expect(t.shown, `${at}: ${t.name} is told what is shown`).toBe(t.cols);
            expect(t.fills, `${at}: ${t.name} fills its pane, ${JSON.stringify(t)}`).toBe(true);
            // Where not even one of that width has room, it takes all that there is.
            if (t.cols < 60) expect(t.width, `${at}: ${t.name} has ${t.cols} columns`).toBeGreaterThanOrEqual(screen - 2);
            if (height >= 768) expect(t.rows, `${at}: ${t.name} has lines enough`).toBeGreaterThanOrEqual(10);
          }
        }).toPass({ timeout: 15_000 });
        // Nothing goes back and forth.
        await page.waitForTimeout(700);
        asked.length = 0;
        const before = await terminals(page);
        await page.waitForTimeout(1500);
        expect(asked, `${at}: nobody asks for another size`).toEqual([]);
        expect(await terminals(page)).toEqual(before);
        console.log(`LOOK ${at}: ${before.map((t) => `${t.name} ${t.cols}x${t.rows}`).join(', ')}`);
        await page.screenshot({ path: info.outputPath(`t-${arrangement.toLowerCase()}-${width}.png`) });
        // Every agent is in sight, or one tap away under its name, or in the filter.
        for (const name of names) {
          if (await pane(page, name).or(page.getByRole('tab', { name })).first().isVisible()) continue;
          await expect((await opensFilter(page, 'Agent')).getByRole('button', { name }), `${at}: ${name}`).toBeVisible(soon);
          await page.keyboard.press('Escape');
        }
        const now = shape(await kept());
        made ||= now;
        expect(now, `${at}: the arrangement that was made stays as it was`).toBe(made);
      }
    }
  });
});
