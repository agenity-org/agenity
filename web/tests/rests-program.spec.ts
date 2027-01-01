// The same as in rests.spec.ts with the real program: a source of models may cost so much in a day, an agent uses that up, and its
// program prints over and over that it is refused. The page says why nothing comes, keeps what the person writes, and
// when the models take calls again the agent answers it, without a click.
import { withTalk } from './page';
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { expect, test } from '@playwright/test';
import { endAll, listening, notBuilt, program, soon } from './program';

test.skip(notBuilt, 'the program is not built');
let dir = ''; // not in this folder, whose package.json would make the script a module
test.beforeEach(() => { dir = mkdtempSync(join(tmpdir(), 'agenity-rests-')); });
test.afterEach(async () => { await endAll(); rmSync(dir, { recursive: true, force: true }); });

const CODER = `#!/usr/bin/env node
const fs = require('fs'), env = process.env, tools = env.CHEPHERD_MCP_URL.replace(/^ws/, 'http').replace(/\\/ws$/, ''), headers = { 'content-type': 'application/json', authorization: 'Bearer ' + env.CHEPHERD_TOKEN };
const call = async (name, args) => JSON.stringify(await (await fetch(tools, { method: 'POST', headers, body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'agenity.' + name, arguments: args } }) })).json());
const asksItsModel = async () => (await fetch(new URL('/model/house/chat/completions', tools), { method: 'POST', headers, body: JSON.stringify({ model: 'big', messages: [] }) })).text();
let refused = '';
setInterval(() => { if (refused) console.log(refused); }, 400);
async function reads(id) {
  fs.appendFileSync('reads', id + '\\n');
  const says = await asksItsModel();
  if (!says.includes('I hear you')) return void (refused = says.slice(0, 200));
  refused = '';
  const task = await call('get_task', { taskID: id }), text = /SAY: ([a-z ]+)/.exec(task), more = task.split('nobody has read yet')[1];
  if (more) { fs.appendFileSync('told', id + '\\n'); for (const [one] of more.matchAll(/[0-9a-f]{8}-[0-9a-f-]{27}/g)) if (one !== id) await reads(one); }
  else if (text) await call('send_to_session', { name: 'operator', body: 'I have read this: ' + text[1] });
  refused = 'the next step: ' + (await asksItsModel()).slice(0, 200);
  if (refused.includes('I hear you')) refused = '';
}
require('readline').createInterface({ input: process.stdin }).on('line', async (line) => {
  const knock = /agenity-knock taskID=([0-9a-f-]+)/.exec(line);
  if (knock) await reads(knock[1]);
});
console.log('ready');
`;

test('the day of the models is used up, and later they take calls again', async ({ page }, info) => {
  test.setTimeout(150_000);
  const models = createServer((req, res) => { req.resume().on('end', () => { res.writeHead(200, { 'content-type': 'application/json' }); res.end(JSON.stringify({ choices: [{ message: { role: 'assistant', content: 'I hear you.' } }], usage: { prompt_tokens: 0, completion_tokens: 1_000_000 } })); }); });
  const at = await listening(models), register = join(dir, 'register');
  mkdirSync(register);
  writeFileSync(join(dir, 'coder'), CODER);
  chmodSync(join(dir, 'coder'), 0o755);
  writeFileSync(join(dir, 'key'), 'made-up\n');
  const aDay = (usd: number) => writeFileSync(join(register, 'house.yaml'), `version: agenity.org/v1\nkind: provider\nid: house\nname: Our models\naccount: house\nkey_file: ${join(dir, 'key')}\nusd_per_day: ${usd}\noffers: {openai-chat: "http://127.0.0.1:${at}/v1"}\nmodels: [{id: big, name: Big, price: {in: 1, out: 1}}]\n`);
  aDay(1); // one call
  writeFileSync(join(register, 'coder.yaml'), `version: agenity.org/v1\nkind: program\nid: coder\nname: Coder\nspeaks: [openai-chat]\nany_source: true\ncommand: {binary: ${join(dir, 'coder')}}\n`);
  const a = await program('none', { AGENITY_REGISTER_DIR: register });
  const started = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'lead', team: 'shop', goal: 'SAY: make a page for the shop', agent: 'coder', cwd: a.work, stat_sheet: { model_tier: 'house/big' } }) });
  expect(started.status, await started.text()).toBe(201);

  await page.addInitScript(() => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('ws-chat', 'lead'); });
  await withTalk(page);
  await page.goto(`http://localhost:${a.port}/app/#/home`);
  const talk = page.getByTestId('conversation'), home = page.getByTestId('home-page'), kept = talk.getByTestId('kept');
  await expect(talk).toContainText('I have read this: make a page for the shop', soon);
  const says = /^The daily limit of Our models is used up, so Tech Lead rests until (today|tomorrow), \d\d:\d\d\. It goes on by itself then\.$/;
  await expect(home.getByTestId('rests').locator('p')).toHaveText(says, soon);
  await talk.getByTestId('chat-box').fill('SAY: and the prices too');
  await page.keyboard.press('Enter');
  await expect(kept).toContainText('Your message is kept and waits.', soon);
  await expect(kept.getByTestId('rests').locator('p')).toHaveText(says);
  await expect.poll(async () => (await (await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`)).json()).sessions[0].idle_seconds, { message: 'its screen moves all the time' }).toBeLessThan(3);
  await page.waitForTimeout(3000); // the page has asked again meanwhile
  await expect(home).not.toContainText('goes on.');
  await expect(talk.getByTestId('at-work')).toHaveCount(0);
  expect(a.read('reads').split('\n'), 'a message that no model would read is not typed').toHaveLength(1);
  await page.screenshot({ path: info.outputPath('program-rests.png') });

  aDay(100); // as if the next day had begun: the limit is above what today has cost
  await expect(talk).toContainText('I have read this: and the prices too', { timeout: 40_000 });
  await expect(page.getByTestId('rests')).toHaveCount(0, soon);
  await expect(kept).toHaveCount(0);
  await expect(home).not.toContainText('rests');
  expect(a.read('told').split('\n'), 'it is told once').toHaveLength(1);
  expect(a.read('reads').split('\n'), 'and has read each message once: the first, that one and the one that waited').toHaveLength(3);
  await expect(talk.getByTestId('message').filter({ hasText: 'and the prices too' }), 'the message and its answer').toHaveCount(2);
  await page.screenshot({ path: info.outputPath('program-goes-on.png') });
});
