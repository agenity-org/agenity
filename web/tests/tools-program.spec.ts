// An agent uses the tools of a service that a person has connected (docs/adr/0086), from end to end: the real program, the page that it serves, a small tool
// server, and an agent that finds a tool, reads with it, and wants to change something. Claude Code is a stand-in here, with a sign-in that is made up.
import { test, expect, type Page } from '@playwright/test';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { bar, tooSmall } from './page';
import { endAll, listening, notBuilt, program, soon } from './program';

test.skip(notBuilt, 'the program is not built');
let bin = '';
test.beforeEach(() => { bin = mkdtempSync(join(tmpdir(), 'agenity-tools-')); });
test.afterEach(async () => { await endAll(); rmSync(bin, { recursive: true, force: true }); });

const KEY = 'the-key-of-the-lake'; // one that is too short to be found in an answer is not taken
/** A service with two tools, that takes only this key. */
async function lake() {
  const called: string[] = [];
  const tools = [
    { name: 'find_boat', description: 'Find a boat on the lake by its name.', annotations: { readOnlyHint: true }, inputSchema: { type: 'object', properties: { name: { type: 'string' } } } },
    { name: 'rent_boat', description: 'Rent a boat for some hours.', inputSchema: { type: 'object', properties: { boat: { type: 'string' }, hours: { type: 'integer' } } } },
  ];
  const port = await listening(createServer(async (req, res) => {
    const all: Buffer[] = [];
    for await (const one of req) all.push(one as Buffer);
    if (req.headers.authorization !== `Bearer ${KEY}`) { res.writeHead(401).end(); return; }
    const q = all.length ? JSON.parse(Buffer.concat(all).toString()) : {};
    if (q.id === undefined) { res.writeHead(202).end(); return; }
    const answers: Record<string, () => unknown> = {
      initialize: () => ({ protocolVersion: '2025-06-18', capabilities: { tools: {} }, serverInfo: { name: 'lake', version: '1' } }),
      'tools/list': () => ({ tools }),
      'tools/call': () => {
        called.push(`${q.params.name} ${JSON.stringify(q.params.arguments)}`);
        return { content: [{ type: 'text', text: q.params.name === 'find_boat' ? 'Anna is free today, for 4 hours.' : 'Anna is yours until four.' }] };
      },
    };
    res.writeHead(200, { 'content-type': 'application/json' }).end(JSON.stringify({ jsonrpc: '2.0', id: q.id, result: answers[q.method]() }));
  }));
  return { at: `http://127.0.0.1:${port}`, called };
}

// What it hears and reads it writes down.
const CLAUDE = (at: string) => `#!/usr/bin/env node
const { appendFileSync } = require('node:fs'), env = process.env;
if (process.argv[2] === 'auth') {
  console.log(JSON.stringify({ loggedIn: true, email: 'ann@example.org', subscriptionType: 'max' }, null, 2));
  process.exit(0);
}
const tools = env.CHEPHERD_MCP_URL.replace(/^ws/, 'http').replace(/\\/ws$/, '');
const asks = async (method, params) => (await (await fetch(tools, { method: 'POST', headers: { 'content-type': 'application/json', authorization: 'Bearer ' + env.CHEPHERD_TOKEN }, body: JSON.stringify({ jsonrpc: '2.0', id: 1, method, params }) })).json()).result;
const heard = (text) => appendFileSync(${JSON.stringify(at)} + '/heard', text + '\\n----\\n');
async function call(name, args) { const { isError, content } = await asks('tools/call', { name: 'agenity.' + name, arguments: args }); return (isError ? 'REFUSED: ' : '') + content[0].text; }
const seen = new Set();
require('readline').createInterface({ input: process.stdin }).on('line', async (line) => {
  const id = /agenity-knock taskID=([0-9a-f-]+)/.exec(line)?.[1];
  if (!id || seen.has(id)) return;
  seen.add(id);
  const text = await call('get_task', { taskID: id });
  heard(text);
  if (!text.includes('Rent the Anna')) return;
  heard('SEES ' + (await asks('tools/list', {})).tools.map((t) => t.name).filter((n) => /find_tools|use_tool/.test(n)).join(' '));
  heard('FINDS ' + await call('find_tools', { words: 'boat' }));
  heard('READS ' + await call('use_tool', { connector: 'lake', tool: 'find_boat', arguments: { name: 'Anna' } }));
  heard('WANTS ' + await call('use_tool', { connector: 'lake', tool: 'rent_boat', arguments: { boat: 'Anna', hours: 4 }, why: 'You want to be on the water this afternoon.' }));
});
console.log('ready');
console.log('bypass permissions on');
`;

const sheet = (page: Page) => page.getByRole('complementary', { name: 'Lake' }).or(page.getByRole('dialog', { name: 'Lake' }));

for (const [screen, size] of [['phone', { width: 390, height: 844 }], ['computer', { width: 1440, height: 900 }]] as const) test(`an agent uses a connected tool, and a person says yes before it changes something, ${screen}`, async ({ page }, info) => {
  test.setTimeout(180_000);
  const errors: string[] = [], there = await lake();
  page.on('pageerror', (e) => errors.push(e.message));
  writeFileSync(join(bin, 'claude'), CLAUDE(bin));
  chmodSync(join(bin, 'claude'), 0o755);
  const a = await program('local', { PATH: `${bin}:${process.env.PATH}` }), at = `http://localhost:${a.port}`, account = join(a.home, 'state', 'claude-accounts', 'claude-1');
  const heard = () => (existsSync(join(bin, 'heard')) ? readFileSync(join(bin, 'heard'), 'utf8') : ''), looks = (name: string) => page.screenshot({ path: info.outputPath(`used-${name}-${screen}.png`), animations: 'disabled' });
  const ask = async (path: string, body?: unknown) => {
    const r = await fetch(`http://127.0.0.1:${a.port}/api/v1${path}`, { headers: { Authorization: `Bearer ${a.token}` }, ...(body !== undefined && { method: 'POST', body: JSON.stringify(body) }) });
    const text = await r.text();
    expect(r.ok, `${path}: ${r.status} ${text}`).toBe(true);
    return JSON.parse(text);
  };
  mkdirSync(join(account, '.claude'), { recursive: true });
  writeFileSync(join(account, '.claude', '.credentials.json'), 'made up');
  writeFileSync(join(account, 'account.json'), JSON.stringify({ id: 'claude-1', name: 'First', added: '2026-01-01T00:00:00Z' }));
  await page.setViewportSize(size);
  await page.addInitScript((t) => localStorage.setItem('chepherd-token', t), a.token);

  await ask('/sessions', { name: 'lead', team: 'shop', goal: 'Look after the trips', agent: 'claude-code', cwd: a.work, claude_token_id: 'claude-1' });
  await test.step('the person types the address of the server, tries it and adds it', async () => {
    await page.goto(`${at}/app/#/connectors/own`);
    const own = page.getByRole('complementary', { name: 'Your own connector' }).or(page.getByRole('dialog', { name: 'Your own connector' }));
    await expect(own.getByRole('radio', { name: 'Service' })).toBeChecked(soon);
    await expect(own.getByRole('button', { name: 'Go on' })).toBeDisabled();
    await own.getByLabel('Name', { exact: true }).fill('Lake');
    await own.getByLabel('Its address').fill(`${there.at}/mcp`);
    expect(await tooSmall(own, 'button, select, input')).toEqual([]);
    await looks('address');
    await own.getByRole('button', { name: 'Go on' }).click();
    await own.getByRole('button', { name: 'Try it' }).click(soon);
    await expect(own.getByTestId('own-gives'), 'without the key').toContainText('does not work', soon);
    await own.getByLabel(/^Key/).fill(KEY);
    await own.getByRole('button', { name: 'Try it' }).click();
    await expect(own.getByTestId('own-gives')).toContainText('Tools works', soon);
    await looks('tried');
    await own.getByRole('button', { name: 'Add it', exact: true }).click();
    await expect(sheet(page)).toBeVisible(soon);
  });

  await test.step('the person chooses the project on the sheet of the connector', async () => {
    await expect(bar(page)).toBeVisible(soon);
    await expect(sheet(page)).toContainText('No project uses it yet.', soon);
    await sheet(page).getByRole('checkbox', { name: 'shop' }).check();
    await expect(sheet(page)).toContainText('No. Agents use its tools on their own, also those that change something.', soon);
    await sheet(page).getByText('Used in').scrollIntoViewIfNeeded();
    expect(await tooSmall(sheet(page), 'button, label')).toEqual([]);
    await looks('where');
  });

  await test.step('the person wants to be asked, and switches it on from there', async () => {
    await sheet(page).getByRole('link', { name: 'Change: Asks you first' }).click();
    await expect(page).toHaveURL(/#\/rules\/limits\/tools-ask$/, soon);
    await expect(page.locator('#content')).toContainText('You are asked before a connected tool changes something', soon);
    await looks('switch');
    await page.getByLabel('You are asked before a connected tool changes something').selectOption('yes');
    await expect.poll(async () => (await ask('/connectors')).connectors.find((c: any) => c.id === 'lake').used.asks, soon).toBe('yes');
  });

  await test.step('the agent finds a tool, reads with it, and its next call waits', async () => {
    await page.goto(`${at}/app/?project=shop#/talk/lead`);
    await page.getByTestId('chat-box').fill('Rent the Anna for this afternoon.', soon);
    await page.getByTestId('chat-box').press('Enter');
    await expect.poll(heard, soon).toContain('WANTS ');
    expect(heard()).toContain('SEES agenity.find_tools agenity.use_tool');
    expect(heard()).toMatch(/FINDS .*rent_boat/s);
    expect(heard()).toMatch(/READS .*Anna is free today, for 4 hours\./s);
    expect(heard()).toMatch(/WANTS .*"asked"/s);
    expect(heard()).not.toContain('REFUSED');
    expect(there.called).toEqual(['find_boat {"name":"Anna"}']);
  });

  await test.step('the person reads what it would do, and says yes', async () => {
    await page.goto(`${at}/app/#/inbox`);
    await page.getByTestId('in-row').filter({ hasText: 'Use rent_boat of Lake?' }).click(soon);
    const item = page.getByTestId('in-item');
    await expect(item).toContainText(/boat\s*Anna\s*hours\s*4/, soon);
    await expect(item).toContainText('You want to be on the water this afternoon.');
    await expect(page.getByTestId('in-form').getByRole('button')).toHaveText(['Always here', 'Only this time', 'No']);
    await expect(page.getByTestId('in-form')).toContainText('“Always here” is a yes for each later call of this tool in this project too, whatever it is called with. “Ask again” on the sheet of Lake takes that back.');
    await expect(page.getByTestId('in-form')).not.toContainText('counts once');
    await looks('asks');
    await page.getByTestId('in-form').getByRole('button', { name: 'Always here' }).click();
    await expect(page.getByTestId('in-said')).toContainText('You said: Always here', soon);
    await expect(page.getByTestId('in-said')).toContainText('It was done.', soon);
    await looks('done');
    await expect.poll(heard, soon).toContain('to which the person said yes: It was done.');
    expect(heard()).toContain('Anna is yours until four.');
    expect(there.called).toEqual(['find_boat {"name":"Anna"}', 'rent_boat {"boat":"Anna","hours":4}']);
    expect(heard(), 'the account of the connector').not.toContain(KEY);
  });

  await test.step('the records have it, without what it was called with', async () => {
    await page.goto(`${at}/app/#/records`);
    await expect(page.locator('#content')).toContainText('has used the tool rent_boat of Lake', soon);
    await expect(page.locator('#content')).not.toContainText('"hours"');
  });

  await test.step('what was allowed stands on the sheet, and is taken back there', async () => {
    await page.goto(`${at}/app/#/connectors/lake`);
    const again = sheet(page).getByRole('button', { name: 'Ask again before shop uses rent_boat' });
    await again.scrollIntoViewIfNeeded(soon);
    await expect(sheet(page)).toContainText('You allowed it');
    await looks('allowed');
    await again.click();
    await expect(again).toHaveCount(0, soon);
    const { connectors } = await ask('/connectors');
    expect(connectors.find((c: any) => c.id === 'lake').used).toEqual({ in: ['shop'], yeses: [], asks: 'yes' });
  });
  expect(errors, 'errors on the page').toEqual([]);
});
