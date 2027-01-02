// Two projects in the real program (docs/adr/0054): the lead of the shop needs something of the bank and asks for it with its tool. The program brings
// it to the lead of the bank, the page shows who waits, the program begins again in between, and the answer comes to the one who asked, once.
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { expect, test } from '@playwright/test';
import { endAll, notBuilt, program, soon } from './program';

test.skip(notBuilt, 'the program is not built');
let dir = ''; // not in this folder, whose package.json would make the script a module
test.beforeEach(() => { dir = mkdtempSync(join(tmpdir(), 'agenity-waits-')); });
test.afterEach(async () => { await endAll(); rmSync(dir, { recursive: true, force: true }); });

const LEAD = (at: string) => `#!/usr/bin/env node
const fs = require('fs'), env = process.env, tools = env.CHEPHERD_MCP_URL.replace(/^ws/, 'http').replace(/\\/ws$/, ''), headers = { 'content-type': 'application/json', authorization: 'Bearer ' + env.CHEPHERD_TOKEN };
const call = async (name, args) => (await (await fetch(tools, { method: 'POST', headers, body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'agenity.' + name, arguments: args } }) })).json()).result?.content?.[0]?.text ?? '';
async function reads(id) {
  const task = await call('get_task', { taskID: id }), want = /WANT (\\w+): ([A-Za-z ]+)/.exec(task), asked = /ask-\\d+/.exec(task)?.[0];
  if (want) fs.appendFileSync('${at}/said', await call('ask', { do: 'ask', to: want[1], what: want[2], why: 'We cannot take money without it.' }) + '\\n');
  else if (task.includes('asks yours')) {
    fs.appendFileSync('${at}/heard', task + '\\n');
    fs.writeFileSync('${at}/took', await call('ask', { do: 'take', id: asked, hours: 2 }));
  } else if (task.includes('It is done: ')) {
    fs.appendFileSync('${at}/done', task + '\\n');
    await call('send_to_session', { name: 'operator', body: 'The bank is ready.' });
  }
}
require('readline').createInterface({ input: process.stdin }).on('line', async (line) => {
  const knock = /agenity-knock taskID=([0-9a-f-]+)/.exec(line);
  if (knock) await reads(knock[1]);
});
setInterval(async () => {
  if (!process.cwd().endsWith('bank') || !fs.existsSync('${at}/go')) return;
  fs.unlinkSync('${at}/go');
  fs.writeFileSync('${at}/answered', await call('ask', { do: 'answer', id: 'ask-1', text: 'Version 5 is out.', shown: 'commit 4f2a' }));
}, 200);
console.log('ready');
`;

test('one asks, the other one does it, and the page says who waits', async ({ page }) => {
  test.setTimeout(150_000);
  const register = join(dir, 'register'), read = (name: string) => (existsSync(join(dir, name)) ? readFileSync(join(dir, name), 'utf8') : '');
  mkdirSync(register);
  writeFileSync(join(dir, 'coder'), LEAD(dir));
  chmodSync(join(dir, 'coder'), 0o755);
  writeFileSync(join(register, 'coder.yaml'), `version: agenity.org/v1\nkind: program\nid: coder\nname: Coder\nspeaks: [openai-chat]\nany_source: true\ncommand: {binary: ${join(dir, 'coder')}}\n`);
  writeFileSync(join(dir, 'key'), 'made-up\n');
  writeFileSync(join(register, 'house.yaml'), `version: agenity.org/v1\nkind: provider\nid: house\nname: Our models\naccount: house\nkey_file: ${join(dir, 'key')}\noffers: {openai-chat: "http://127.0.0.1:9/v1"}\nmodels: [{id: big, name: Big, price: {in: 1, out: 1}}]\n`);
  const a = await program('none', { AGENITY_REGISTER_DIR: register });
  const starts = async (team: string, goal: string) => {
    const cwd = join(a.work, team);
    mkdirSync(cwd, { recursive: true });
    const r = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: `${team}-lead`, team, goal, agent: 'coder', cwd, stat_sheet: { model_tier: 'house/big' } }) });
    expect(r.status, await r.text()).toBe(201);
  };
  await starts('bank', 'Look after the money');
  await starts('shop', 'WANT bank: Release the version with payments');

  await page.addInitScript(() => { localStorage.setItem('chepherd-token', 'x'); });
  await page.goto(`http://localhost:${a.port}/app/#/waits`);
  const ask = page.getByTestId('ask');
  await expect(ask).toContainText('Release the version with payments', soon);
  const more = page.getByTestId('ask-more');
  await ask.click();
  await expect(more).toContainText('bank works on it, and wants to have done it by', { timeout: 40_000 });
  expect(read('said')).toContain('"id":"ask-1"');
  expect(read('heard')).toContain('no order of the person');

  await a.restart('SIGTERM');
  await expect(more).toContainText('bank works on it', soon);
  writeFileSync(join(dir, 'go'), '');
  await expect(ask).toHaveCount(0, soon);
  await expect.poll(() => read('done'), { timeout: 40_000 }).toContain('Version 5 is out.');
  await page.getByText('What is settled').click();
  await expect(page.getByRole('listitem').filter({ has: page.getByTestId('ask-over') })).toContainText('Version 5 is out.'); // in its row, or below it while it is open
  await page.goto(`http://localhost:${a.port}/app/?project=shop#/talk/shop-lead`);
  await expect(page.getByTestId('conversation')).toContainText('The bank is ready.', soon);
  await page.waitForTimeout(8000); // longer than the program waits after a turn
  expect(read('done').match(/It is done: ask-1/g), 'the one who asked hears it once').toHaveLength(1);
  // Its program forgets all at a restart, so it also reads its last order again. Agenity itself has asked it once, and nobody has asked twice.
  const heard = read('heard').split('\n').filter((line) => line.includes('asks yours') && !line.includes('was interrupted'));
  expect(heard, 'and the other one too').toHaveLength(1);
  expect(read('heard')).not.toContain('ask-2');
});
