// Whom the dashboard asks for a token: a person whose daemon takes one, and nobody
// where a sign-in gate stands in front of a daemon that takes none.
import type { IncomingMessage, ServerResponse } from 'node:http';
import { test, expect, type Locator, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { addAgent } from './start';
import { arrangement, bar, content, go, own, ownPages, show, signsOut } from './page';

type Answer = ServerResponse<IncomingMessage>;
let api: StandIn;
let pageErrors: string[];

test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('one')];
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const question = (page: Page) => page.locator('.login'); // whatever its words are
const dashboard = (page: Page) => bar(page);
const agents = (page: Page) => page.locator('.srow');
const token = (page: Page) => page.evaluate(() => localStorage.getItem('chepherd-token'));
const enter = async (page: Page, text: string) => {
  await question(page).locator('textarea').fill(text);
  await page.getByRole('button', { name: 'Enter' }).click();
};
const asked = (what: string) => api.asked.filter((a) => a.includes(what));
const SIGN_IN_AGAIN = 'You have to sign in again. Load this page again.';
const NO_ANSWER = 'Agenity does not answer. This page keeps asking. If you have to sign in first, load it again.';

const json = (res: Answer, code: number, what: object) => { res.writeHead(code, { 'content-type': 'application/json' }); res.end(JSON.stringify(what)); };
const refuse = (res: Answer) => json(res, 401, { error: 'no session' });
const badGateway = (res: Answer) => json(res, 502, { error: 'bad gateway' });
let sentOn: string[] = [];
/** A gate that answers 401 only to who asks for JSON. It sends the others to a page on another host. */
const sendOn = (res: Answer) => {
  if (res.req.headers.accept === 'application/json') return refuse(res);
  sentOn.push(res.req.url!);
  res.writeHead(302, { location: 'http://sign-in.invalid/' }).end();
};
test.beforeEach(() => { sentOn = []; });

/** Leaves in the browser what an earlier visit did. */
async function remember(page: Page, what: Record<string, string>) {
  await page.goto(api.url + '/favicon.svg');
  await page.evaluate((w) => { for (const [k, v] of Object.entries(w)) localStorage.setItem(k, v); }, what);
}

/** Uses everything that has a connection of its own, and returns their addresses, without
 *  how much of the terminal is on the screen. */
async function connections(page: Page) {
  const those = () => api.asked.filter((a) => /\/(attach|stream)\b/.test(a));
  await expect.poll(those).toHaveLength(2); // the terminal and the events
  await show(page, 'Team room');
  await expect.poll(() => new Set(those()).size).toBe(4); // the transcript of the team, and on the way there the steps of who works
  await show(page, 'Agents');
  return [...new Set(those())].map((a) => a.replace(/run=[^&]*&from=&?/, '').replace(/\?$/, '')).sort();
}
const ADDRESSES = ['/api-v08/v1/sessions/one/attach', '/api/v1/events/stream', '/api/v1/steps/stream', '/api/v1/teams/default/stream'];

test.describe('a daemon that takes no token', () => {
  test.beforeEach(() => { api.auth = 'none'; });

  for (const [from, stored, address] of [
    ['a fresh browser', '', '/app/'],
    ['a browser that has the one of an earlier daemon', 'old', '/app/'],
    ['an installation that adds a fixed word to the address', '', '/'],
    ['such an installation, in a browser that has one', 'old', '/'],
  ]) {
    test(`gets none from ${from}`, async ({ page }) => {
      if (stored) await remember(page, { 'chepherd-token': stored });
      await page.goto(api.url + address + '#agents');
      await expect(dashboard(page)).toBeVisible();
      await expect(question(page)).toHaveCount(0);
      expect(page.url()).toBe(api.url + '/app/#/watch/agents');
      await expect.poll(() => api.calls).toContain('GET /api/v1/workspaces/Default'); // the first view, when the server has one
      expect(await connections(page)).toEqual(ADDRESSES);
      api.sessions = [agent('one'), agent('two')];
      await expect(agents(page)).toHaveCount(2, { timeout: 6000 });
      const first = address === '/' ? ['/app/?token=word'] : []; // the installation's, not the page's
      expect(asked('token=')).toEqual(first);
      expect(api.tokens).toEqual(first.length ? ['word'] : []);
      expect(await token(page)).toBeNull();
    });
  }

  test('is asked for nothing before it has said so', async ({ page }) => {
    const pane = (widget: string) => ({ kind: 'leaf', id: widget, widget, config: {} });
    await remember(page, {
      'chepherd-token': 'old',
      'ws-workspaces-v6': JSON.stringify([{ id: 'mine', name: 'Mine', layout: { kind: 'h', id: 'split', ratio: 0.5, a: pane('mesh'), b: pane('tasks') } }]),
    });
    api.instead = (res) => res.destroy();
    await page.goto(api.url + '/app/#mine');
    await expect(page.getByText('does not answer')).toBeVisible();
    expect(new Set(api.calls)).toEqual(new Set(['GET /healthz']));
    api.instead = null;
    await expect.poll(() => api.calls, { timeout: 6000 }).toContain('GET /api/v1/teams/default/messages');
    expect(api.tokens).toEqual([]);
  });

  test('gives the view that a person starts with', async ({ page }) => {
    api.views = { mine: [{ id: 'mine', name: 'My own', layout: { kind: 'leaf', id: 'a', widget: 'sessions', config: {} } }] };
    await remember(page, { 'ws-default-view-v4': 'mine' });
    await page.goto(api.url + '/app/#agents');
    await expect(arrangement(page)).toContainText('My own');
  });

  for (const [screen, width] of [['wide', 1400], ['narrow', 600]] as const) {
    test(`signs nobody out on a ${screen} screen`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      await page.goto(api.url + '/app/#agents');
      await own(page);
      await expect(ownPages(page).getByRole('radio', { name: 'Light' })).toBeVisible();
      await expect(page.getByText(/sign out|signed in/i)).toHaveCount(0);
    });
  }

  for (const size of [{ width: 1280, height: 800 }, { width: 390, height: 844 }]) {
    for (const begun of [true, false]) test(`offers to load the page again when the gate refuses, ${size.width} wide, ${begun ? 'in the middle' : 'before it has begun'}`, async ({ page }, info) => {
      await page.setViewportSize(size);
      if (!begun) api.instead = refuse;
      await page.goto(api.url + '/app/#agents');
      if (begun) {
        await expect(agents(page)).toHaveCount(1);
        await expect(page.getByRole('button', { name: 'Load again' })).toHaveCount(0);
        api.instead = refuse;
      }
      const again = page.getByRole('button', { name: 'Load again' });
      await expect(again).toBeInViewport({ ratio: 1, timeout: 8000 });
      await expect(page.getByText(SIGN_IN_AGAIN)).toBeInViewport({ ratio: 1 });
      await page.screenshot({ path: info.outputPath('again.png') });
      const loaded = page.waitForEvent('load');
      await again.click();
      await loaded;
    });
  }

  for (const [how, answer] of [['refuses', refuse], ['sends on to another host', sendOn]] as const) {
    test(`is not mistaken for the gate in front that ${how}`, async ({ page }) => {
      test.slow();
      await page.goto(api.url + '/app/#agents');
      await expect.poll(() => asked('/attach')).toHaveLength(1);
      await expect.poll(() => asked('/events/stream')).toHaveLength(1);
      api.instead = answer;
      const again = page.getByText(SIGN_IN_AGAIN, { exact: true }); // a terminal that has ended says it too, in a sentence of its own
      await expect(again).toBeVisible({ timeout: 6000 });
      api.cut(); // the streams end too, and are not asked for while the gate refuses

      // The words lie over what a person is doing, and all of that asks the gate as it should.
      const onTop = (l: Locator) => l.evaluate((el) => { const b = el.getBoundingClientRect(); return document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2) === el; });
      await own(page);
      await expect(ownPages(page)).toBeVisible();
      expect(await onTop(again)).toBe(true);
      await page.keyboard.press('Escape');
      for (const name of ['Profile', 'My subscriptions', 'When to tell me', 'Appearance', 'Voice', 'My devices']) await own(page, name);
      await show(page, 'Agents');
      await addAgent(page);
      await expect(page.getByRole('dialog', { name: 'Add an agent' })).toBeVisible();
      expect(await onTop(again)).toBe(true);

      const polls = api.calls.length;
      await expect.poll(() => api.calls.length, { timeout: 9000 }).toBeGreaterThan(polls + 8); // two more rounds
      await expect(again).toBeVisible();
      await expect(question(page)).toHaveCount(0);
      await expect(agents(page)).toHaveCount(1);
      expect(asked('/attach')).toHaveLength(1);
      expect(asked('/events/stream')).toHaveLength(1);
      expect(sentOn).toEqual([]);

      // It lets in again, after a sign-in in another tab: the person goes on, also in an open sheet.
      api.instead = null;
      await expect(again).toHaveCount(0, { timeout: 6000 });
      await expect.poll(() => asked('/attach')).toHaveLength(2);
      await expect.poll(() => asked('/events/stream')).toHaveLength(2);
      await expect(page.getByRole('dialog', { name: 'Add an agent' })).toBeVisible();
    });
  }
});

test.describe('a daemon that takes a token', () => {
  const WITH_TOKEN = ADDRESSES.map((a) => a + '?token=x');

  test('asks a fresh browser for it', async ({ page }) => {
    await page.goto(api.url + '/app/#agents');
    await expect(question(page)).toBeVisible();
    await expect(dashboard(page)).toHaveCount(0);
    expect(asked('stream')).toEqual([]);
    await enter(page, 'x');
    await expect(agents(page)).toHaveCount(1);
    expect(await connections(page)).toEqual(WITH_TOKEN);
    expect(await token(page)).toBe('x');
  });

  test('asks also when it names a way that this page does not know', async ({ page }) => {
    api.auth = 'another';
    await page.goto(api.url + '/app/#agents');
    await expect(question(page)).toBeVisible();
  });

  test('gets the one of the first address', async ({ page }) => {
    await page.goto(api.url + '/app/?token=x#agents');
    await expect(agents(page)).toHaveCount(1);
    await expect(question(page)).toHaveCount(0);
    expect(page.url()).toBe(api.url + '/app/#/watch/agents');
    expect(await connections(page)).toEqual(WITH_TOKEN);
    await page.reload();
    await expect(agents(page)).toHaveCount(1);
  });

  for (const wrong of ['wrong', '%E2%82%AC']) { // the second cannot be sent in a header
    test(`drops a wrong one of the address (${wrong})`, async ({ page }) => {
      await page.goto(api.url + '/app/?token=' + wrong + '#agents');
      await expect(question(page)).toContainText('This is not the token of this Agenity');
      expect(page.url()).toBe(api.url + '/app/#/watch/agents');
      expect(await token(page)).toBeNull();

      await remember(page, { 'chepherd-token': 'x' });
      await page.goto(api.url + '/app/?token=' + wrong + '#agents');
      await expect(agents(page)).toHaveCount(1);
      await expect(question(page)).toHaveCount(0);
      expect(page.url()).toBe(api.url + '/app/#/watch/agents');
      expect(await token(page)).toBe('x');
    });
  }

  test('asks again after "Sign out"', async ({ page }) => {
    await remember(page, { 'chepherd-token': 'x' });
    await page.goto(api.url + '/app/#agents');
    await signsOut(page);
    await expect(question(page)).toBeVisible();
    expect(await token(page)).toBeNull();
    await page.reload();
    await expect(question(page)).toBeVisible();
  });

  test('asks again when it refuses the token in the middle, and once', async ({ page }) => {
    await remember(page, { 'chepherd-token': 'x' });
    await page.goto(api.url + '/app/#agents');
    await expect(agents(page)).toHaveCount(1);
    api.token = 'new'; // it was replaced
    await expect(question(page)).toBeVisible({ timeout: 6000 });
    await page.waitForTimeout(300); // the rest of that round
    const calls = api.calls.length;
    await page.waitForTimeout(3000);
    expect(api.calls.slice(calls), 'calls behind the question').toEqual([]);
    await enter(page, 'new');
    await expect(agents(page)).toHaveCount(1);
    expect(await token(page)).toBe('new');
    await expect.poll(() => asked('/events/stream?token=new')).toHaveLength(1);
  });

  test('does not ask again because of what an old token was answered', async ({ page }) => {
    await remember(page, { 'chepherd-token': 'x' });
    await page.goto(api.url + '/app/#agents');
    await expect(agents(page)).toHaveCount(1);
    await page.route('**/api/v1/**', async (r) => { // a slow line
      if (r.request().headers().authorization === 'Bearer x') await new Promise((go) => setTimeout(go, 4000));
      await r.continue().catch(() => {});
    });
    api.token = 'new';
    await expect(question(page)).toBeVisible({ timeout: 9000 });
    await enter(page, 'new');
    await expect(agents(page)).toHaveCount(1);
    await page.waitForTimeout(4500); // the last answer to the old one is there
    await expect(question(page)).toHaveCount(0);
    await expect(agents(page)).toHaveCount(1);
  });

  for (const stored of ['', 'old']) {
    test(`leaves no wrong token in a browser that had ${stored ? 'an old one' : 'none'}`, async ({ page }) => {
      if (stored) await remember(page, { 'chepherd-token': stored });
      await page.goto(api.url + '/app/#agents');
      await expect(question(page)).toBeVisible();
      await enter(page, 'wrong');
      await expect(page.getByText('This is not the token of this Agenity')).toBeVisible();
      expect(await token(page)).toBeNull();
      await enter(page, 'x');
      await expect(agents(page)).toHaveCount(1);
      await expect(question(page)).toHaveCount(0);
    });
  }

  test('gets none that it has not seen', async ({ page }) => {
    await page.goto(api.url + '/app/#agents');
    await expect(question(page)).toBeVisible();
    api.instead = (res) => (res.req.url === '/healthz' ? false : badGateway(res));
    await enter(page, 'x');
    await expect(question(page)).toContainText('Agenity does not answer. Try again.');
    expect(await token(page)).toBeNull();
    api.instead = refuse; // a gate, not the daemon
    await enter(page, 'x');
    await expect(question(page)).toContainText(SIGN_IN_AGAIN);
    api.instead = null;
    await enter(page, 'x');
    await expect(agents(page)).toHaveCount(1);
  });

  test('cannot be used from a browser that keeps nothing, and the page says so', async ({ page }) => {
    await page.addInitScript(() => { Storage.prototype.setItem = () => { throw new DOMException('full', 'QuotaExceededError'); }; });
    await page.goto(api.url + '/app/#agents');
    await enter(page, 'x');
    await expect(question(page)).toContainText('This browser keeps no data for this page, so you cannot sign in.');
    await page.goto(api.url + '/app/?token=x#agents');
    await expect(question(page)).toContainText('This browser keeps no data for this page, so you cannot sign in.');
  });

  test('is started again without one while the question is open', async ({ page }) => {
    await remember(page, { 'chepherd-token': 'old' });
    await page.goto(api.url + '/app/#agents');
    await expect(question(page)).toBeVisible();
    await page.waitForTimeout(300); // the rest of the round that the old one was refused in
    api.auth = 'none';
    api.asked = [];
    api.tokens = [];
    await enter(page, 'anything');
    await expect(agents(page)).toHaveCount(1);
    expect(await connections(page)).toEqual(ADDRESSES);
    expect(api.tokens).toEqual([]);
    expect(await token(page)).toBeNull();
  });
});

for (const auth of ['none', 'local']) {
  for (const [what, instead, words] of [
    ['is gone', (res) => res.destroy(), NO_ANSWER],
    ['says nothing', () => {}, NO_ANSWER],
    ['has a proxy in front that answers', badGateway, NO_ANSWER],
    ['has a page to sign in in front', (res) => { res.writeHead(200, { 'content-type': 'text/html' }).end('<h1>Sign in</h1>'); }, NO_ANSWER],
    ['has a gate in front that refuses', refuse, SIGN_IN_AGAIN],
    ['has a gate in front that sends on to another host', sendOn, SIGN_IN_AGAIN],
  ] as [string, (res: Answer) => unknown, string][]) {
    test(`a daemon that ${what} is waited for (${auth})`, async ({ page }) => {
      api.auth = auth;
      api.instead = instead;
      await page.goto(api.url + '/app/?token=x#agents');
      const waits = page.getByText(words, { exact: true });
      await expect(waits).toBeVisible({ timeout: 8000 });
      await expect(question(page)).toHaveCount(0);
      await page.reload(); // the token of the address is not lost
      await expect(waits).toBeVisible({ timeout: 8000 });
      api.instead = null;
      await expect(agents(page)).toHaveCount(1, { timeout: 10_000 });
      await expect(question(page)).toHaveCount(0);
      expect(await token(page)).toBe(auth === 'local' ? 'x' : null);
      expect(api.referers.filter((r) => r.includes('token=')), 'calls that name the page with its token').toEqual([]);
    });
  }
}

for (const auth of ['none', 'local']) {
  test(`a daemon that is gone in the middle has refused nobody (${auth})`, async ({ page }) => {
    api.auth = auth;
    await page.goto(api.url + '/app/?token=x#agents');
    await expect(agents(page)).toHaveCount(1);
    api.instead = (res) => res.destroy();
    const calls = api.calls.length;
    await expect.poll(() => api.calls.length, { timeout: 9000 }).toBeGreaterThan(calls + 8); // two more rounds
    await expect(question(page)).toHaveCount(0);
    await expect(page.getByText(SIGN_IN_AGAIN)).toHaveCount(0);
    await expect(agents(page)).toHaveCount(1);
    expect(await token(page)).toBe(auth === 'local' ? 'x' : null);
  });
}

test('a daemon that says how it checks and then nothing is waited for', async ({ page }) => {
  api.instead = (res) => (res.req.url === '/healthz' ? false : undefined);
  await page.goto(api.url + '/app/?token=x#agents');
  await expect(page.getByText(NO_ANSWER)).toBeVisible({ timeout: 8000 });
  await expect(question(page)).toHaveCount(0);
  api.instead = null;
  await expect(agents(page)).toHaveCount(1, { timeout: 15_000 });
  expect(await token(page)).toBe('x');
});

for (const [what, instead] of [['an error', badGateway], ['a good answer that does not say how it checks', (res: Answer) => json(res, 200, { ok: true })]] as const) {
  test(`${what} of a proxy in its place does not bring the question`, async ({ page }) => {
    api.auth = 'none';
    api.instead = instead;
    await page.goto(api.url + '/app/#agents'); // no token in the address, none in the browser
    await expect(page.getByText(NO_ANSWER)).toBeVisible();
    await expect(question(page)).toHaveCount(0);
    api.instead = null;
    await expect(agents(page)).toHaveCount(1, { timeout: 6000 });
  });
}

test('a daemon that takes six seconds for its first answer is waited for', async ({ page }) => {
  test.slow();
  api.healthTakes = 6000;
  await page.goto(api.url + '/app/?token=x#agents');
  await expect(page.getByText(NO_ANSWER)).toBeVisible({ timeout: 8000 });
  await expect(agents(page)).toHaveCount(1, { timeout: 20_000 });
});

for (const [what, instead] of [['answers', null], ['is gone', (res: Answer) => res.destroy()]] as const) {
  test(`a browser of 2021 opens the page of a daemon that ${what}`, async ({ page }) => {
    // Safari 15, the oldest that can read the code of the page, has none of these.
    await page.addInitScript(() => {
      for (const [of, names] of [[AbortSignal, ['timeout', 'any']], [Object, ['hasOwn', 'groupBy']], [Promise, ['withResolvers']], [window, ['structuredClone', 'requestIdleCallback']],
        [Array.prototype, ['at', 'findLast', 'findLastIndex', 'toSorted', 'toReversed', 'toSpliced', 'with']], [String.prototype, ['at']], [Crypto.prototype, ['randomUUID']]] as [any, string[]][]) {
        for (const name of names) delete of[name];
      }
    });
    api.instead = instead;
    await page.goto(api.url + '/app/?token=x#agents');
    if (instead) await expect(page.getByText(NO_ANSWER)).toBeVisible();
    api.instead = null;
    await expect(agents(page)).toHaveCount(1, { timeout: 6000 });
    await go(page, 'Board');
    await expect(content(page).getByRole('heading', { name: 'Board', level: 1 })).toBeVisible();
    await expect(page.getByRole('textbox', { name: /^Message to / })).toBeVisible();
  });
}
