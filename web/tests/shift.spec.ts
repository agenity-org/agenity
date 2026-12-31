// The lead changes to another subscription while a person talks with it, in a real browser with
// the real program (program.ts). Claude Code is a stand-in here, with sign-ins that are made up:
// it answers what it gets, tells its status line how full its subscription is, and hands over
// and takes over when it is told to.
import { test, expect, type Page } from '@playwright/test';
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { endAll, notBuilt, program, soon } from './program';
import { show } from './page';

test.skip(notBuilt, 'the program is not built');
let bin = ''; // not in this folder, whose package.json would make the script a module
test.beforeEach(() => { bin = mkdtempSync(join(tmpdir(), 'agenity-claude-')); });
test.afterEach(async () => { await endAll(); rmSync(bin, { recursive: true, force: true }); });

const CLAUDE = `#!/usr/bin/env node
const fs = require('fs'), path = require('path'), { spawnSync } = require('child_process');
const env = process.env, args = process.argv.slice(2);
const login = path.join(env.CLAUDE_SECURESTORAGE_CONFIG_DIR || env.CLAUDE_CONFIG_DIR || env.HOME + '/.claude', '.credentials.json');
if (args[0] === 'auth') {
  const loggedIn = fs.existsSync(login);
  console.log(JSON.stringify({ loggedIn, email: 'ann@example.org', subscriptionType: 'max' }, null, 2));
  process.exit(loggedIn ? 0 : 1);
}
const account = path.dirname(path.dirname(login)), me = path.basename(account), work = process.cwd();
const there = (file) => fs.existsSync(path.join(work, file));
const wait = async (file) => { while (!there(file)) await new Promise((on) => setTimeout(on, 50)); };
const note = (file, text) => fs.appendFileSync(path.join(work, file), text + '\\n');

const given = args[args.indexOf('--settings') + 1], settings = JSON.parse(given.startsWith('{') ? given : fs.readFileSync(given, 'utf8'));
setInterval(() => {
  if (!fs.existsSync(account + '/full')) return;
  const [used_percentage, resets_at] = fs.readFileSync(account + '/full', 'utf8').split(' ').map(Number);
  spawnSync('sh', ['-c', settings.statusLine.command], { input: JSON.stringify({ model: { id: 'x' }, rate_limits: { five_hour: { used_percentage, resets_at } } }) });
}, 300);

const tools = env.CHEPHERD_MCP_URL.replace(/^ws/, 'http').replace(/\\/ws$/, '');
async function call(name, args) {
  const r = await fetch(tools, { method: 'POST', headers: { 'content-type': 'application/json', authorization: 'Bearer ' + env.CHEPHERD_TOKEN },
    body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'agenity.' + name, arguments: args } }) });
  const said = JSON.stringify(await r.json());
  if (name !== 'get_task') note('calls', env.CHEPHERD_AGENT_NAME + ' ' + name + ' ' + said);
  return said;
}
let over = false;
const answered = new Set();
async function answer(id) {
  if (over || answered.has(id)) return; // its turn is over
  answered.add(id);
  const text = /MESSAGE: [a-z ]+/.exec(await call('get_task', { taskID: id }));
  if (text) await call('send_to_session', { name: 'operator', body: me + ' answers ' + text[0].slice(9) });
}
require('readline').createInterface({ input: process.stdin }).on('line', async (line) => {
  const knock = /agenity-knock taskID=([0-9a-f-]+)/.exec(line);
  if (knock) return answer(knock[1]);
  if (line.includes('agenity.hand_over')) {
    over = true;
    await call('hand_over', { note: 'Ann wants it in blue. The next step is the title.' });
    await wait('talk'); // it has not understood that another one leads now
    await call('send_to_session', { name: 'operator', body: 'the one of before goes on talking' });
    await call('alert_human', { kind: 'question', body: 'the one of before goes on talking' });
    await call('spawn', { name: 'more', agent: 'claude-code' });
    note('talked', '');
  } else if (line.includes('You take over the lead')) {
    note('reads', '');
    await wait('go');
    for (const [, id] of (await call('take_over', {})).matchAll(/([0-9a-f-]{36}) \\(from operator\\)/g)) await answer(id);
  }
});
console.log('ready');
console.log('bypass permissions on');
`;

/** In the room; the conversation beside it says it too. */
const shifts = (page: Page) => page.locator('#content').getByTestId('shift-line');
const rows = (page: Page, text: string) => page.getByTestId('transcript-row').filter({ hasText: text });
async function writes(page: Page, text: string) {
  await page.getByTestId('transcript-compose').fill('MESSAGE: ' + text);
  await page.getByTestId('transcript-compose').press('Enter');
}

test('a person writes before, while and after the lead changes, and each message is answered once', async ({ page }) => {
  test.setTimeout(150_000);
  writeFileSync(join(bin, 'claude'), CLAUDE);
  chmodSync(join(bin, 'claude'), 0o755);
  const a = await program('none', { PATH: `${bin}:${process.env.PATH}` });
  const account = (id: string, name: string, added: string) => {
    const dir = join(a.home, 'state', 'claude-accounts', id);
    mkdirSync(join(dir, '.claude'), { recursive: true });
    writeFileSync(join(dir, '.claude', '.credentials.json'), 'made up');
    writeFileSync(join(dir, 'account.json'), JSON.stringify({ id, name, added }));
    return dir;
  };
  const first = account('claude-1', 'First', '2026-01-01T00:00:00Z');
  account('claude-2', 'Second', '2026-01-02T00:00:00Z');
  const api = (path: string, body?: unknown) => fetch(`http://127.0.0.1:${a.port}/api/v1${path}`, body ? { method: 'POST', body: JSON.stringify(body) } : {});
  const started = await api('/sessions', { name: 'lead', team: 'shop', goal: 'MESSAGE: make a page for the shop', agent: 'claude-code', cwd: a.work, claude_token_id: 'claude-1' });
  expect(started.status, await started.text()).toBe(201);

  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.goto(`http://localhost:${a.port}/app/#agents`);
  await show(page, 'Team room');
  await expect(rows(page, 'claude-1 answers make a page for the shop')).toHaveCount(1, soon);
  await writes(page, 'before the switch');
  await expect(rows(page, 'claude-1 answers before the switch')).toHaveCount(1, soon);

  const fresh = Math.floor(Date.now() / 1000) + 2 * 3600;
  writeFileSync(join(first, 'full'), `97 ${fresh}`);
  await expect.poll(() => a.has('reads'), { message: 'the next lead reads', timeout: 60_000 }).toBe(true);
  await writes(page, 'during the switch');
  await expect(rows(page, 'during the switch').getByTestId('became')).toHaveText('delivered to Tech Lead', soon);
  await expect(shifts(page)).toHaveCount(0);

  writeFileSync(join(a.work, 'go'), '');
  const at = new Date(fresh * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
  await expect(shifts(page)).toHaveText(new RegExp(`^A new lead goes on with this, on "Second"\\. "First" is fresh again .*at ${at}\\.$`), soon);
  await expect(rows(page, 'claude-2 answers during the switch')).toHaveCount(1, soon);
  await writes(page, 'after the switch');
  await expect(rows(page, 'claude-2 answers after the switch')).toHaveCount(1, soon);

  writeFileSync(join(a.work, 'talk'), '');
  await expect.poll(() => a.has('talked'), soon).toBe(true);
  const refused = readFileSync(join(a.work, 'calls'), 'utf8').split('\n').filter((l) => l.includes('leads this work now'));
  expect(refused.map((l) => l.split(' ')[1])).toEqual(['send_to_session', 'alert_human', 'spawn']);

  await page.reload();
  await show(page, 'Team room');
  await expect(rows(page, 'after the switch')).toHaveCount(2, soon); // the question and its answer
  for (const [who, text] of [['claude-1', 'before the switch'], ['claude-2', 'during the switch'], ['claude-2', 'after the switch']]) {
    await expect(rows(page, text)).toHaveCount(2);
    await expect(rows(page, `${who} answers ${text}`).locator('.who')).toContainText('Tech Lead @lead');
    await expect(rows(page, `${who} answers ${text}`).locator('.who')).not.toContainText('-'); // it is the lead, before and after
  }
  await expect(rows(page, 'goes on talking')).toHaveCount(0);
  await expect(shifts(page)).toHaveCount(1);
  const sessions = (await (await api('/sessions')).json()).sessions;
  expect(sessions.map((s: any) => s.name)).not.toContain('more');
  expect(sessions.filter((s: any) => s.plan).map((s: any) => [s.name, s.claude_account])).toEqual([['lead', 'claude-2']]);
});
