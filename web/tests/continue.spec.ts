// "Continue with ...": a person gives the work of an agent to another model or program, sees where that
// stands, and reads in its chat what it runs on now. The first part needs only the built page, the last
// test the real program (program.ts).
import { test, expect, type Page } from '@playwright/test';
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { endAll, notBuilt, program, soon } from './program';
import { agentsList, restsAt, show } from './page';

const row = (page: Page, name: string) => page.locator('.srow', { has: page.getByText(name, { exact: true }) });
const pane = (page: Page, name: string) => page.locator('.leaf', { has: page.locator(`.term-pane[data-agent="${name}"]`) });
const above = (page: Page, name: string) => pane(page, name).getByTestId('runs-on');
const question = (page: Page, name: string) => page.getByRole('dialog', { name: `Continue ${name} with …` });

test.describe('with a stand-in for the daemon', () => {
  let api: StandIn;
  let pageErrors: string[];
  const sonnet = { program: 'claude-code', model: 'claude-sonnet-5-6', account: 'work', name: 'Sonnet 5.6', runs: 'Claude Code', from: 'ann@example.org' };
  const kimi = { program: 'opencode', model: 'kimi-plan/k3.1-pro', account: 'kimi', name: 'Kimi K3.1 Pro', runs: 'OpenCode', from: 'Kimi plan', untried: true };
  const fresh = new Date(Date.now() + 90 * 60_000).toISOString().replace(/\.\d+Z/, 'Z');
  const there = () => [
    { ...sonnet, now: true },
    { ...sonnet, model: 'claude-opus-5-6', name: 'Opus 5.6' },
    { ...sonnet, account: 'second', from: 'bob@example.org', why: `It is nearly used up, and is fresh again at ${fresh}.` },
    kimi,
    { program: 'opencode', model: 'deepseek/deepseek-flash', name: 'DeepSeek V4.1 Flash', runs: 'OpenCode', from: 'DeepSeek', paid: true },
  ];
  const changes = (name: string, to: object) => { api.sessions = api.sessions.map((s) => (s.name === name ? { ...s, ...to } : s)); api.news(); };

  test.use({ timezoneId: 'Asia/Muscat', locale: 'en-GB' });
  test.beforeEach(async ({ page }) => {
    api = await standIn();
    pageErrors = [];
    page.on('pageerror', (e) => pageErrors.push(e.message));
    await page.routeWebSocket(/\/attach/, (ws) => {
      const url = new URL(ws.url()), run = url.searchParams.get('run');
      ws.send(JSON.stringify({ type: 'from', run, at: 0 }));
      ws.send(Buffer.from(`I am ${url.pathname.split('/').at(-2)}, ${run}\r\n`));
      ws.onClose(() => ws.close());
    });
    api.sessions = [agent('ann', { team: 'shop', role: 'orchestrator', plan: { goal: 'a shop' } }), agent('tara', { team: 'shop', model: 'claude-sonnet-5-6' })];
    for (const name of ['ann', 'tara']) api.onto[name] = { now: there()[0], options: there() };
  });
  test.afterEach(async () => {
    await api.close();
    expect(pageErrors, 'errors on the page').toEqual([]);
  });
  async function open(page: Page, theme = 'dark') {
    await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
    await page.goto(api.url + '/app/#agents');
    await expect(row(page, 'tara')).toBeVisible();
  }

  test('from the menu of an agent: what there is, what happens, and where it stands', async ({ page }, info) => {
    await open(page);
    await page.getByRole('button', { name: 'More for tara', exact: true }).click();
    await expect(page.getByRole('menuitem').first()).toHaveText('Continue with …');
    await page.screenshot({ path: info.outputPath('continue-menu.png') });
    await page.getByRole('menuitem', { name: 'Continue with …' }).click();

    const ask = question(page, 'tara');
    await expect(ask.getByRole('group', { name: 'On your subscription ann@example.org, with Claude Code' }).getByRole('radio')).toHaveCount(2);
    await expect(ask.getByRole('radio', { name: 'Sonnet 5.6 it runs on this now', exact: true })).toBeChecked();
    await expect(ask.getByRole('button', { name: 'Stay on Sonnet 5.6' }), 'nothing would change').toBeDisabled();
    const full = ask.getByRole('group', { name: 'On your subscription bob@example.org, with Claude Code' });
    await expect(full.getByRole('radio')).toBeDisabled();
    await expect(full).toContainText(/It is nearly used up, and is fresh again (at|on .* at) \d\d:\d\d\./);
    await expect(ask.getByRole('radio', { name: 'Kimi K3.1 Pro not tried yet for this' })).toBeEnabled();
    const perUse = ask.getByRole('group', { name: 'Models that cost per use' });
    await expect(perUse).toContainText('You pay for each answer.');
    await expect(perUse).toContainText('DeepSeek, with OpenCode');
    await expect(ask).not.toContainText(/API key/i);

    await ask.getByRole('radio', { name: /Kimi/ }).check();
    await expect(ask).toContainText('tara finishes what it is doing, writes down where it is, and goes on as Kimi K3.1 Pro on the same branch with the same tickets. If Kimi K3.1 Pro does not start, tara stays as it is.');
    await page.screenshot({ path: info.outputPath('continue-choice.png') });
    api.continueNo = 'Kimi K3.1 Pro cannot be used now. It is nearly used up.';
    await ask.getByRole('button', { name: 'Continue with Kimi K3.1 Pro' }).click();
    await expect(ask.getByRole('alert')).toHaveText(api.continueNo);
    api.continueNo = '';
    await ask.getByRole('button', { name: 'Continue with Kimi K3.1 Pro' }).click();
    await expect(ask).toHaveCount(0);
    await expect(page.getByText('tara goes on as Kimi K3.1 Pro soon.')).toBeVisible();
    expect(api.continued.at(-1)).toEqual(['tara', { program: 'opencode', model: 'kimi-plan/k3.1-pro', account: 'kimi' }]);

    for (const [step, words] of [['waits', 'Goes on as Kimi K3.1 Pro soon'], ['note', 'Writes its note, then goes on as Kimi K3.1 Pro'], ['starts', 'Kimi K3.1 Pro starts']]) {
      changes('tara', { continues: { step, with: 'Kimi K3.1 Pro' } });
      await expect(row(page, 'tara')).toContainText(words);
      await expect(above(page, 'tara')).toContainText(words);
      if (step === 'note') await page.screenshot({ path: info.outputPath('continue-note.png') });
    }
    await row(page, 'tara').click();
    await expect(page.locator('.inspector')).toContainText('Kimi K3.1 Pro starts.');
    api.onto.tara = { now: { ...kimi, now: true, chosen: true }, options: there() };
    changes('tara', { id: 'tara-2', continues: undefined, chosen: true, model: 'k3.1-pro', agent: 'opencode' });
    await expect(above(page, 'tara')).toContainText('OpenCode · Kimi K3.1 Pro · on Kimi plan');
    await expect(row(page, 'tara')).not.toContainText('starts');
    await expect(pane(page, 'tara')).toContainText('I am tara, tara-2');
  });

  test('a choice that lets it read what no agent may begins only after a second yes', async ({ page }) => {
    api.continueReads = 'This agent would run in the container of Agenity itself, and it could read the keys of steps. You can start it here all the same.';
    await open(page);
    await above(page, 'ann').getByRole('button', { name: 'Continue with …' }).click();
    const ask = question(page, 'ann');
    await ask.getByRole('radio', { name: /Sonnet.*now/ }).focus();
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Enter');
    await expect(ask.getByRole('alert')).toContainText('it could read the keys of steps');
    await ask.getByRole('button', { name: 'Do it anyway' }).click();
    await expect(ask).toHaveCount(0);
    expect(api.continued.map(([, to]: any) => to.anyway)).toEqual([undefined, 'reads']);
  });

  test('above its terminal, for a lead, and nothing happens on Cancel', async ({ page }) => {
    await open(page);
    await expect(above(page, 'ann')).toContainText('Claude Code · Sonnet 5.6 · on ann@example.org');
    const button = above(page, 'ann').getByRole('button', { name: 'Continue with …' });
    await button.focus();
    await page.keyboard.press('Enter');
    const ask = question(page, 'ann');
    await expect(ask.getByRole('radio', { name: /Sonnet.*now/ })).toBeChecked();
    await ask.getByRole('radio', { name: /Sonnet.*now/ }).focus();
    await page.keyboard.press('ArrowDown');
    await expect(ask).toContainText('ann writes down where everything stands. Opus 5.6 reads that, and then leads in its place, with the same name, plan and helpers.');
    await page.keyboard.press('Escape');
    await expect(ask).toHaveCount(0);
    await expect(button, 'the keyboard is where it was').toBeFocused();
    expect(api.continued).toEqual([]);

    await page.keyboard.press('Enter');
    await ask.getByRole('radio', { name: /Sonnet.*now/ }).focus();
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Enter');
    await expect(ask).toHaveCount(0);
    expect(api.continued).toEqual([['ann', { program: 'claude-code', model: 'claude-opus-5-6', account: 'work' }]]);
    changes('ann', { continues: { step: 'reads', with: 'Opus 5.6' } });
    await expect(above(page, 'ann')).toContainText('Opus 5.6 reads the note, then takes over');

    // On its way it can be taken back.
    await button.click();
    await ask.getByRole('button', { name: 'Stay on Sonnet 5.6' }).click();
    await expect(page.getByText('ann stays on Sonnet 5.6.')).toBeVisible();
    expect(api.continued.at(-1)).toEqual(['ann', { program: 'claude-code', model: 'claude-sonnet-5-6', account: 'work' }]);
  });

  test('what its role says, one that is stopped, one at its limit, and one on another computer', async ({ page }) => {
    const chosen = { ...sonnet, model: 'claude-opus-5-6', name: 'Opus 5.6', now: true, chosen: true };
    api.onto.tara = { now: chosen, options: there().map((o) => ({ ...o, now: o.model === chosen.model })), role: sonnet };
    api.sessions = [...api.sessions,
      agent('off', { team: 'shop', live: false, coming_back: { state: 'stopped' } }),
      agent('full', { team: 'shop', halt: { kind: 'limit', until: fresh } }),
      agent('away', { team: 'shop', where: 'kubernetes', far: { place: 'Kubernetes', state: 'runs' } }),
      agent('shell', { team: 'shop', agent: 'sovereign-shell' })];
    for (const name of ['off', 'full', 'away']) api.onto[name] = { now: there()[0], options: there() };
    await open(page);
    const asks = async (name: string) => {
      await page.getByRole('button', { name: `More for ${name}`, exact: true }).click();
      await page.getByRole('menuitem', { name: 'Continue with …' }).click();
      return question(page, name);
    };
    let ask = await asks('tara');
    await ask.getByRole('radio', { name: 'As its role says Sonnet 5.6 · on ann@example.org' }).check();
    await ask.getByRole('button', { name: 'Continue with Sonnet 5.6' }).click();
    await expect(ask).toHaveCount(0);
    expect(api.continued).toEqual([['tara', { as_role: true }]]);

    for (const [name, words] of [
      ['off', 'off starts on Kimi K3.1 Pro, and goes on from its tickets and its commits.'],
      ['full', 'full cannot write a note now. So it goes on as Kimi K3.1 Pro from its tickets and its commits.'],
      ['away', 'It gets a new container there. Its files come along, also those in no commit, and only what programs make again, as node_modules, does not.'],
    ]) {
      ask = await asks(name);
      await ask.getByRole('radio', { name: /Kimi/ }).check();
      await expect(ask).toContainText(words);
      await ask.getByRole('button', { name: 'Cancel' }).click();
    }
    await page.getByRole('button', { name: 'More for shell', exact: true }).click();
    await expect(page.getByRole('menuitem', { name: 'Continue with …' })).toBeDisabled();
  });

  test('its chat says where it stands, and then what it runs on now', async ({ page }, info) => {
    api.sessions[1].continues = { step: 'note', with: 'Kimi K3.1 Pro' };
    const at = (s: number) => new Date(Date.now() - 60_000 + s * 1000).toISOString();
    api.messages = [{ id: 'm1', author: 'operator', body: 'Make the cart.', created_at: at(0), delivered: ['tara'] }];
    await open(page);
    await show(page, 'Chat');
    await (await agentsList(page)).locator('[data-agent="tara"]').click();
    const talk = page.getByTestId('conversation');
    await expect(talk).toContainText('Writes its note, then goes on as Kimi K3.1 Pro.');
    api.messages.push(
      { id: 'm2', author: 'tara', kind: 'alert:shift', body: 'Goes on as Kimi K3.1 Pro now, with OpenCode, on "Kimi plan".', created_at: at(20) },
      { id: 'm3', author: 'tara', body: 'The cart is there and tested. Next is the payment page.', created_at: at(30) });
    changes('tara', { id: 'tara-2', continues: undefined, agent: 'opencode', model: undefined, stat_sheet: { model_tier: kimi.model }, model_name: 'Kimi K3.1 Pro' });
    await expect(talk.getByTestId('shift-line')).toHaveText('Goes on as Kimi K3.1 Pro now, with OpenCode, on "Kimi plan".');
    await expect(talk).toContainText('Next is the payment page.');
    await expect(talk).not.toContainText('Writes its note');
    await expect((await agentsList(page)).locator('[data-agent="tara"]'), 'on what it runs').toHaveAttribute('title', /Kimi K3.1 Pro/);
    await page.screenshot({ path: info.outputPath('continue-chat.png') });
    await show(page, 'Agents');
    await row(page, 'tara').click();
    await expect(row(page, 'tara')).toContainText('Kimi K3.1 Pro');
    await expect(page.locator('.fact', { hasText: 'Model' })).toHaveText('ModelKimi K3.1 Pro');
    await page.screenshot({ path: info.outputPath('continue-after.png') });
  });

  for (const theme of ['dark', 'light']) for (const [size, width, height] of [['wide', 1400, 900], ['phone', 390, 844]] as const) {
    test(`it can be read and fits, ${size}, ${theme}`, async ({ page }, info) => {
      await page.setViewportSize({ width, height });
      api.sessions[1].continues = { step: 'note', with: 'Kimi K3.1 Pro' };
      api.onto.tara.role = { ...sonnet, model: 'claude-haiku-5-5', name: 'Haiku 5.5' };
      await open(page, theme);
      expect(await paleTexts(page, '.srow:has(.srow-role)'), 'in the list').toEqual([]);
      await row(page, 'tara').click();
      await expect(above(page, 'tara')).toContainText('Writes its note');
      expect(await paleTexts(page, '[data-testid="runs-on"]'), 'above the terminal').toEqual([]);
      await expect(pane(page, 'tara'), 'the terminal has its room below').toContainText('I am tara');
      await page.screenshot({ path: info.outputPath(`continue-terminal-${size}-${theme}.png`) });
      await above(page, 'tara').getByRole('button').click();
      const ask = question(page, 'tara');
      await ask.getByRole('radio', { name: /Kimi/ }).check();
      const box = await restsAt(ask);
      expect(await paleTexts(page, 'dialog'), 'in the question').toEqual([]);
      const yes = (await ask.getByRole('button', { name: /^Continue/ }).boundingBox())!;
      expect(box.x).toBeGreaterThanOrEqual(0);
      expect(box.x + box.width).toBeLessThanOrEqual(width);
      expect(box.y + box.height).toBeLessThanOrEqual(height);
      expect(yes.y + yes.height, 'the button is in sight').toBeLessThanOrEqual(box.y + box.height);
      await page.screenshot({ path: info.outputPath(`continue-choice-${size}-${theme}.png`) });
      if (size === 'wide') return;
      const small = await ask.locator('button, label').evaluateAll((all) => all.map((e) => e.getBoundingClientRect()).filter((b) => b.width < 40 || b.height < 40).length);
      expect(small, 'what one taps is 40 px').toBe(0);
      expect(await ask.getByRole('button', { name: 'Cancel' }).locator('span').evaluate((e) => { const r = document.createRange(); r.selectNodeContents(e); return r.getClientRects().length; }), 'the word stands in one line').toBe(1);
      expect(await page.evaluate(() => document.documentElement.scrollWidth), 'nothing stands out of the screen').toBeLessThanOrEqual(390);
    });
  }
});

// Claude Code is a stand-in here, with sign-ins that are made up. It says on what it runs, hands over
// when it is told to, and tells the person what its briefing asks it to tell them.
const CLAUDE = `#!/usr/bin/env node
const fs = require('fs'), path = require('path');
const env = process.env, args = process.argv.slice(2);
const login = path.join(env.CLAUDE_SECURESTORAGE_CONFIG_DIR || env.CLAUDE_CONFIG_DIR || env.HOME + '/.claude', '.credentials.json');
if (args[0] === 'auth') {
  const loggedIn = fs.existsSync(login);
  console.log(JSON.stringify({ loggedIn, email: 'ann@example.org', subscriptionType: 'max' }, null, 2));
  process.exit(loggedIn ? 0 : 1);
}
const model = args[args.indexOf('--model') + 1], account = path.basename(path.dirname(path.dirname(login)));
if (fs.existsSync(path.join(process.cwd(), 'ends-' + model))) { console.log('no such model'); process.exit(3); }
const tools = env.CHEPHERD_MCP_URL.replace(/^ws/, 'http').replace(/\\/ws$/, '');
const call = (name, args) => fetch(tools, { method: 'POST', headers: { 'content-type': 'application/json', authorization: 'Bearer ' + env.CHEPHERD_TOKEN },
  body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'agenity.' + name, arguments: args } }) });
require('readline').createInterface({ input: process.stdin }).on('line', async (line) => {
  if (line.includes('agenity.hand_over')) await call('hand_over', { note: 'The cart is there. Next is the payment page.' });
  else if (line.includes('You take over the lead') || line.includes('Begin with it now')) {
    if (line.includes('lead')) await call('take_over', {});
    await call('send_to_session', { name: 'operator', body: 'On ' + account + ': the cart is there, next is the payment page.' });
  }
});
console.log('I am ' + model + ' on ' + account);
console.log('bypass permissions on');
`;

test.describe('with the real program', () => {
  test.skip(notBuilt, 'the program is not built');
  let bin = ''; // not in this folder, whose package.json would make the script a module
  test.beforeEach(() => { bin = mkdtempSync(join(tmpdir(), 'agenity-claude-')); });
  test.afterEach(async () => { await endAll(); rmSync(bin, { recursive: true, force: true }); });

  /** Tara works on one of two subscriptions, and her terminal is open. */
  async function tara(page: Page) {
    writeFileSync(join(bin, 'claude'), CLAUDE);
    chmodSync(join(bin, 'claude'), 0o755);
    const a = await program('none', { PATH: `${bin}:${process.env.PATH}` });
    for (const [id, name, day] of [['claude-1', 'First', 1], ['claude-2', 'Second', 2]]) {
      const dir = join(a.home, 'state', 'claude-accounts', String(id));
      mkdirSync(join(dir, '.claude'), { recursive: true });
      writeFileSync(join(dir, '.claude', '.credentials.json'), 'made up');
      writeFileSync(join(dir, 'account.json'), JSON.stringify({ id, name, added: `2026-01-0${day}T00:00:00Z` }));
    }
    const started = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'tara', agent: 'claude-code', cwd: a.work, claude_token_id: 'claude-1', stat_sheet: { model_tier: 'claude-sonnet-5-6' } }) });
    expect(started.status, await started.text()).toBe(201);
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.goto(`http://localhost:${a.port}/app/#agents`);
    await expect(pane(page, 'tara')).toContainText('I am claude-sonnet-5-6 on claude-1', soon);
    await expect(above(page, 'tara')).toContainText('Sonnet 5.6 · on First');
    const goesOn = async (subscription: string, model: string) => {
      await above(page, 'tara').getByRole('button', { name: 'Continue with …' }).click();
      const ask = question(page, 'tara');
      await ask.getByRole('group', { name: `On your subscription ${subscription}, with Claude Code` }).getByRole('radio', { name: model }).check();
      await ask.getByRole('button', { name: `Continue with ${model}` }).click();
      await expect(ask).toHaveCount(0);
    };
    const chat = async (): Promise<string[]> => (await (await fetch(`http://127.0.0.1:${a.port}/api/v1/chats/tara/messages`)).json()).messages.map((m: any) => m.body);
    return { a, goesOn, chat };
  }

  test('the next one goes on, says so in the same chat, and is still there after a restart', async ({ page }) => {
    test.setTimeout(120_000);
    const { a, goesOn, chat } = await tara(page);
    await goesOn('Second', 'Opus 5.6');
    await expect(pane(page, 'tara')).toContainText('I am claude-opus-5-6 on claude-2', { timeout: 60_000 });
    await expect(above(page, 'tara')).toContainText('Opus 5.6 · on Second', soon);
    await expect.poll(chat, soon).toEqual(['Goes on as Opus 5.6 now, on "Second".', 'On claude-2: the cart is there, next is the payment page.']);
    await a.restart('SIGKILL');
    await page.reload();
    await expect(pane(page, 'tara')).toContainText('I am claude-opus-5-6 on claude-2', soon);
    expect((await chat()).filter((m) => m.startsWith('Goes on as')), 'the person reads it once').toHaveLength(1);
    await show(page, 'Chat'); // the only conversation is open
    const talk = page.getByTestId('conversation');
    await expect(talk.getByTestId('shift-line')).toHaveText('Goes on as Opus 5.6 now, on "Second".', soon);
    await expect((await agentsList(page)).locator('[data-agent="tara"]'), 'on what it runs').toHaveAttribute('title', /Opus 5.6/);
  });

  test('when the next one does not start, the one before goes on, and the chat says why', async ({ page }) => {
    test.setTimeout(120_000);
    const { a, goesOn, chat } = await tara(page);
    writeFileSync(join(a.work, 'ends-claude-haiku-5-5'), '');
    await goesOn('Second', 'Haiku 5.5');
    await expect.poll(async () => (await chat()).at(-1), { timeout: 60_000 }).toMatch(/^Haiku 5.5 did not start: .*no such model.*It goes on as before, on Sonnet 5.6\.$/s);
    await expect(pane(page, 'tara')).toContainText('I am claude-sonnet-5-6 on claude-1', soon);
    await expect(above(page, 'tara')).toContainText('Sonnet 5.6 · on First', soon);
    await expect(row(page, 'tara')).not.toContainText('Goes on');
  });
});
