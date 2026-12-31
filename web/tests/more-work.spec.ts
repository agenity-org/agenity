// More work for a project that has a lead: it goes to that lead, and nothing new begins. A second project on the same
// repository exists only when somebody says so. The answers of the daemon are made up, but in the last test, which has the program itself.
import { execFileSync } from 'node:child_process';
import { appendFileSync, chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, more } from './page';
import { endAll, listening, notBuilt, program, soon } from './program';
import { agent, standIn, type StandIn } from './stand-in';

const SIZES = [{ width: 390, height: 780 }, { width: 1360, height: 860 }];
const BAKERY = 'https://github.com/ada/bakery';
const lead = (name: string, team: string, extra = {}) => agent(name, { team, repo_url: BAKERY, plan: { goal: 'Bake' }, ...extra });

let pageErrors: string[];
test.beforeEach(({ page }) => {
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(() => { expect(pageErrors, 'errors on the page').toEqual([]); });

test.describe('with answers that are made up', () => {
  let api: StandIn;
  test.beforeEach(async () => {
    api = await standIn();
    api.claude = [{ id: 'c1', label: 'my account' }];
    api.providers = [{ id: 'github-ada', kind: 'github', repo_url: 'https://github.com', login: 'ada', display_name: 'ada at github.com', registered_at: '2026-01-01T00:00:00Z' }];
    api.sessions = [lead('cem', 'bakery'), agent('dora', { team: 'bakery', repo_url: BAKERY }), agent('bea', { team: 'band', repo_url: 'https://github.com/ada/band', plan: { goal: 'Play' } })];
    api.earlier = [{ account: 'github-ada', address: BAKERY + '.git', folder: 'bakery' }];
  });
  test.afterEach(() => api.close());

  /** Opens New work in this project, and says who it goes to. */
  async function newWork(page: Page, team = 'bakery') {
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.goto(`${api.url}/app/?project=${team}#/board`);
    if (page.viewportSize()!.width < 960) await more(page, 'New work'); else await bar(page).getByRole('button', { name: 'New work' }).click();
    const sheet = page.getByRole('dialog', { name: 'New work' });
    await expect(sheet.locator('.project')).toContainText('Project ada/');
    return { sheet, goes: sheet.getByTestId('goes-to'), field: sheet.getByRole('textbox', { name: 'What do you want to get done?' }), send: sheet.getByRole('button', { name: 'Send' }) };
  }
  const said = (page: Page, text: string) => page.getByTestId('message').filter({ hasText: text });

  for (const size of SIZES) {
    test(`more work goes to the lead that the project has, and the person sees it there, ${size.width} wide`, async ({ page }, info) => {
      await page.setViewportSize(size);
      const { sheet, goes, field } = await newWork(page);
      await expect(goes).toContainText('It goes to cem, the lead of bakery, who works on this project already.');
      await expect(sheet.locator('.runs'), 'what a new lead would run on is no question then').toHaveCount(0);
      await page.keyboard.type('Print the allergens on the bag'); // one writes at once
      await expect(field).toHaveValue('Print the allergens on the bag');
      await page.screenshot({ path: info.outputPath('goes-to.png') });
      expect(await paleTexts(page, 'dialog')).toEqual([]);
      await page.keyboard.press('Enter');
      await expect(said(page, 'Print the allergens on the bag')).toBeVisible();
      await expect(page.getByTestId('conversation')).toHaveAccessibleName('Your conversation with cem');
      await expect(page).toHaveURL(/project=bakery/);
      await page.screenshot({ path: info.outputPath('there.png') });
      expect(api.launched, 'nothing new begins').toEqual([]);
      expect(api.sent).toMatchObject([{ body: 'Print the allergens on the bag' }]);
      expect(new Set(api.sessions.map((s) => s.team))).toEqual(new Set(['bakery', 'band']));
    });

    test(`a second project on the same code begins only when somebody says so, with the keyboard, ${size.width} wide`, async ({ page }, info) => {
      await page.setViewportSize(size);
      const { sheet, goes, field } = await newWork(page);
      await field.fill('A bakery for the other street');
      await sheet.getByRole('button', { name: 'Change who does it' }).focus();
      await page.keyboard.press('Enter');
      const who = sheet.getByRole('group', { name: 'Who does it?' });
      await expect(who.getByRole('radio', { name: 'cem, the lead of bakery' })).toBeChecked();
      const other = who.getByRole('radio', { name: 'A new lead, in a second project on the same code' });
      await expect(who).toContainText('the code and the tickets are the same as in bakery');
      await page.keyboard.press('Tab');
      await page.keyboard.press('ArrowDown');
      await expect(other).toBeChecked();
      await expect(other).toBeFocused();
      await expect(goes).toContainText('A second project begins beside bakery, with a lead of its own.');
      await expect(sheet.locator('.runs')).toContainText('Your lead is Claude Code');
      await page.screenshot({ path: info.outputPath('second.png'), fullPage: true });
      expect(await paleTexts(page, 'dialog')).toEqual([]);
      await sheet.getByRole('button', { name: 'Send' }).click();
      await expect.poll(() => api.launched).toMatchObject([{ team: 'bakery-2', goal: 'A bakery for the other street', clone_url: BAKERY + '.git' }]);
      expect(api.sent).toEqual([]);
    });
  }

  test('another project is another question: who said "a second one" there has not said it here', async ({ page }) => {
    const { sheet, goes } = await newWork(page);
    api.repos = { 'github-ada': ['ada/bakery', 'ada/band'] };
    await sheet.getByRole('button', { name: 'Change who does it' }).click();
    await sheet.getByRole('radio', { name: /^A new lead/ }).check();
    await sheet.getByRole('button', { name: 'Change the project' }).click();
    await sheet.getByRole('radio', { name: 'ada/band' }).check();
    await expect(goes).toContainText('It goes to bea, the lead of band');
    await expect(sheet.getByRole('group', { name: 'Who does it?' })).toHaveCount(0);
    await sheet.getByRole('radio', { name: 'A new project' }).check();
    await expect(goes).toHaveCount(0);
    await expect(sheet.locator('.runs')).toBeVisible();
  });

  test('of several leads on the same code the one of this project gets it, or the one that the person takes', async ({ page }) => {
    api.sessions = [...api.sessions, lead('lead-2', 'bakery-2')];
    const { sheet, goes, field, send } = await newWork(page, 'bakery-2');
    await expect(goes).toContainText('It goes to the Tech Lead of bakery-2, who works on this project already.'); // "lead-2" is no name that somebody gave
    await sheet.getByRole('button', { name: 'Change who does it' }).click();
    await sheet.getByRole('radio', { name: 'cem, the lead of bakery', exact: true }).check();
    await expect(goes).toContainText('It goes to cem, the lead of bakery,');
    await field.fill('Bake more rolls');
    await send.click();
    await expect(page).toHaveURL(/project=bakery(#|$)/);
    await expect(said(page, 'Bake more rolls')).toBeVisible();
    expect(api.launched).toEqual([]);
  });

  test('a lead that somebody has stopped starts again for it, also where memory is short and the person says so', async ({ page }) => {
    api.sessions[0] = lead('cem', 'bakery', { live: false, coming_back: { state: 'stopped' } });
    api.noMemory = { error: 'There is too little memory for one more agent.', anyway: true };
    const { sheet, goes, field, send } = await newWork(page);
    await expect(goes).toContainText('cem does not run. It starts again when you send this.');
    await field.fill('Bake more rolls');
    await send.click();
    await expect(sheet.getByRole('alert')).toContainText('There is too little memory for one more agent.');
    await expect(field, 'what they wrote stays').toHaveValue('Bake more rolls');
    expect(api.sent).toEqual([]);
    await sheet.getByRole('button', { name: 'Start it anyway' }).click();
    await expect(said(page, 'Bake more rolls')).toBeVisible();
    expect(api.calls.filter((c) => c.startsWith('POST /api/v1/sessions/cem/start'))).toHaveLength(2);
    expect(api.sessions.find((s) => s.name === 'cem')).toMatchObject({ live: true });
    expect(api.launched).toEqual([]);
  });

  test('a lead that Agenity starts again by itself, or that has reached its limit, gets it too, and the form says when', async ({ page }) => {
    api.sessions[0] = lead('cem', 'bakery', { live: false, coming_back: { state: 'waiting', next_try: '2099-01-01T00:00:00Z' } });
    const { goes, field, send } = await newWork(page);
    await expect(goes).toContainText('cem does not run at this moment. It reads this as soon as it runs again.');
    api.sessions[0] = lead('cem', 'bakery', { halt: { kind: 'limit', until: '2099-01-01T00:00:00Z' } });
    await expect(goes).toContainText('The subscription of cem is used up until ', soon);
    await field.fill('Bake more rolls');
    await send.click();
    await expect(said(page, 'Bake more rolls')).toBeVisible();
    expect(api.calls.filter((c) => c.endsWith('/start'))).toEqual([]);
  });

  test('who may not write there reads it, and their words stay', async ({ page }) => {
    const { sheet, field, send } = await newWork(page);
    await page.route('**/api/v1/chats/cem/messages', (route) => (route.request().method() === 'POST' ? route.fulfill({ status: 403, json: { error: 'Only the people of this project write to its lead.' } }) : route.continue()));
    await field.fill('Bake more rolls');
    await send.click();
    await expect(sheet.getByRole('alert')).toHaveText('Only the people of this project write to its lead.');
    await expect(field).toHaveValue('Bake more rolls');
    await expect(field).toBeEnabled();
    expect(api.launched).toEqual([]);
  });

  test('a project that has agents and no lead gets one, and stays one project', async ({ page }) => {
    api.sessions = api.sessions.filter((s) => s.name !== 'cem');
    const { goes, field, send } = await newWork(page);
    await expect(goes).toHaveCount(0);
    await field.fill('Bake more rolls');
    await send.click();
    await expect.poll(() => api.launched).toMatchObject([{ team: 'bakery', goal: 'Bake more rolls' }]);
  });

  test('the repository of the built-in Git server is the same one, however its address is written', async ({ page }) => {
    api.git = 'http://127.0.0.1:3000';
    api.sessions = [lead('cem', 'bakery', { repo_url: 'http://localhost:3000/agenity/bakery' })];
    api.earlier = [{ account: 'embedded', address: 'http://127.0.0.1:3000/agenity/bakery.git', folder: 'bakery' }];
    await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
    await page.goto(`${api.url}/app/?project=bakery#/new`);
    await expect(page.getByTestId('goes-to')).toContainText('It goes to cem, the lead of bakery');
  });
});

// The program itself: a Git server with one repository, a lead in it, and a person who wants more.
test('with the program: two wishes for one repository are one project, also after its lead was stopped', async ({ page }) => {
  test.skip(notBuilt, 'the program is not built');
  test.setTimeout(120_000);
  const bin = mkdtempSync(join(tmpdir(), 'agenity-more-'));
  try {
    const heard = join(bin, 'heard.txt');
    writeFileSync(heard, '');
    writeFileSync(join(bin, 'claude'), `#!/usr/bin/env node
if (process.argv[2] === 'auth') { console.log(JSON.stringify({ loggedIn: true, email: 'ann@example.org', subscriptionType: 'max' })); process.exit(0); }
const tools = process.env.CHEPHERD_MCP_URL.replace(/^ws/, 'http').replace(/\\/ws$/, '');
const seen = new Set();
require('readline').createInterface({ input: process.stdin }).on('line', async (line) => {
  const id = /agenity-knock taskID=([0-9a-f-]+)/.exec(line)?.[1];
  if (!id || seen.has(id)) return;
  seen.add(id);
  const r = await fetch(tools, { method: 'POST', headers: { 'content-type': 'application/json', authorization: 'Bearer ' + process.env.CHEPHERD_TOKEN },
    body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'agenity.get_task', arguments: { taskID: id } } }) });
  require('fs').appendFileSync(${JSON.stringify(heard)}, process.env.CHEPHERD_AGENT_NAME + ': ' + (await r.json()).result.content[0].text + '\\n');
});
console.log('ready');
console.log('bypass permissions on');
`);
    chmodSync(join(bin, 'claude'), 0o755);
    const git = await listening(createServer((req, res) => {
      const at = new URL(req.url!, 'http://x').pathname, json = (v: unknown, code = 200) => { res.writeHead(code, { 'content-type': 'application/json' }); res.end(JSON.stringify(v)); };
      if (at === '/api/v1/user') return json({ id: 1, login: 'ada', email: 'ada@example.com' });
      if (at === '/api/v1/user/orgs') return json([]);
      if (at === '/api/v1/repos/search') return json({ data: [] });
      json({ message: 'not found' }, 404);
    }));
    const a = await program('none', { PATH: `${bin}:${process.env.PATH}` });
    const account = join(a.home, 'state', 'claude-accounts', 'claude-1');
    mkdirSync(join(account, '.claude'), { recursive: true });
    writeFileSync(join(account, '.claude', '.credentials.json'), 'made up');
    writeFileSync(join(account, 'account.json'), JSON.stringify({ id: 'claude-1', name: 'First', added: '2026-01-01T00:00:00Z' }));
    execFileSync('git', ['init', '-q', '-b', 'main', a.work]);
    execFileSync('git', ['-C', a.work, 'remote', 'add', 'origin', `http://127.0.0.1:${git}/ada/bakery.git`]);
    appendFileSync(join(a.work, 'README.md'), 'A bakery\n');
    const call = async (path: string, body?: unknown, method = 'POST') => {
      const r = await fetch(`http://127.0.0.1:${a.port}/api/v1${path}`, body === undefined ? {} : { method, body: JSON.stringify(body) });
      const text = await r.text();
      expect(r.ok, `${path}: ${text}`).toBe(true);
      return JSON.parse(text);
    };
    await call('/git-providers', { kind: 'gitea', repo_url: `http://127.0.0.1:${git}`, token: 'made-up' });
    await call('/sessions', { name: 'cem', team: 'bakery', goal: 'Bake the bread', agent: 'claude-code', cwd: a.work, claude_token_id: 'claude-1' });
    const all = async () => (await call('/sessions')).sessions.map((s: any) => [s.name, s.team, s.coming_back?.state ?? 'runs'].join(' '));

    await page.setViewportSize(SIZES[1]);
    await page.goto(`http://127.0.0.1:${a.port}/app/`);
    const wants = async (text: string, says: string) => {
      await bar(page).getByRole('button', { name: 'New work' }).click();
      const sheet = page.getByRole('dialog', { name: 'New work' });
      await expect(sheet.locator('.project')).toContainText('Project ada/bakery', soon);
      await expect(sheet.getByTestId('goes-to')).toContainText(says, soon);
      await sheet.getByRole('textbox', { name: 'What do you want to get done?' }).fill(text);
      await page.keyboard.press('Enter');
      await expect(page.getByTestId('message').filter({ hasText: text })).toBeVisible(soon);
      await expect.poll(() => readFileSync(heard, 'utf8'), { message: a.said.slice(-2000), ...soon }).toContain(text);
      expect(readFileSync(heard, 'utf8').split('\n').find((l) => l.includes(text))).toMatch(/^cem: /);
      expect(await all()).toEqual(['cem bakery runs']);
    };
    await wants('Print the allergens on the bag', 'It goes to cem, the lead of bakery');
    await call('/sessions/cem/stop', {});
    expect(await all()).toEqual(['cem bakery stopped']);
    await wants('Open on Sunday too', 'cem does not run. It starts again when you send this.');
    expect((await call('/teams')).teams.map((t: any) => t.name ?? t).filter((n: string) => n.startsWith('bakery'))).toEqual(['bakery']);
    expect(existsSync(join(a.home, 'repos')) ? execFileSync('ls', [join(a.home, 'repos')], { encoding: 'utf8' }) : '').not.toContain('bakery');
  } finally { await endAll(); rmSync(bin, { recursive: true, force: true }); }
});
