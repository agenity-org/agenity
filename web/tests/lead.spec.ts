// A lead starts helpers, in a real browser with the real program (program.ts). Claude Code is a
// stand-in here, with a sign-in that is made up: it does what the messages of the person name.
import { test, expect, type Page } from '@playwright/test';
import { chmodSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { endAll, notBuilt, program, soon } from './program';
import { show } from './page';

test.skip(notBuilt, 'the program is not built');
let bin = ''; // not in this folder, whose package.json would make the script a module
test.beforeEach(() => { bin = mkdtempSync(join(tmpdir(), 'agenity-claude-')); });
test.afterEach(async () => { await endAll(); rmSync(bin, { recursive: true, force: true }); });

const CLAUDE = `#!/usr/bin/env node
const env = process.env, me = env.CHEPHERD_AGENT_NAME;
if (process.argv[2] === 'auth') {
  console.log(JSON.stringify({ loggedIn: true, email: 'ann@example.org', subscriptionType: 'max' }, null, 2));
  process.exit(0);
}
const tools = env.CHEPHERD_MCP_URL.replace(/^ws/, 'http').replace(/\\/ws$/, '');
async function call(name, args) {
  const r = await fetch(tools, { method: 'POST', headers: { 'content-type': 'application/json', authorization: 'Bearer ' + env.CHEPHERD_TOKEN },
    body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'agenity.' + name, arguments: args } }) });
  const { isError, content } = (await r.json()).result;
  return { no: isError, text: content[0].text };
}
const say = (body) => call('send_to_session', { name: 'operator', body });
let next = 1;
async function start(many) {
  for (; many > 0; many--) {
    const { no, text } = await call('spawn', { name: 'helper-' + next, agent: 'claude-code' });
    if (no) return say('No more: ' + text);
    next++;
  }
  await say('There are ' + (next - 1) + ' helpers.');
}
async function answered(said, more = {}) {
  const { no, text } = await call('plan_answered', { yes: true, said, ...more });
  await say(no ? 'No yes: ' + text : 'I have your word. ' + JSON.parse(text).next);
  return !no;
}
const seen = new Set();
require('readline').createInterface({ input: process.stdin }).on('line', async (line) => {
  const id = /agenity-knock taskID=([0-9a-f-]+)/.exec(line)?.[1];
  if (!id || seen.has(id) || me !== 'lead') return;
  seen.add(id);
  const { text } = await call('get_task', { taskID: id });
  if (text.includes('Make a small page')) await start(4);
  else if (text.includes('Make a big page')) {
    const { no, text } = await call('propose_plan', { how: 'Five write at the same time.', together: 5, agents: [{ program: 'claude-code', does: 'writes' }] });
    if (JSON.parse(text).state === 'approved') { // it holds: tell them, and go on in the same turn
      await say('Five write at the same time.');
      return start(3);
    }
    await answered('I believe so'); // the person has not said a word yet
    if (no) await say(text);
  } else if (text.includes('Only three') && await answered('Only three', { together: 3 })) {
    for (const name of ['helper-4', 'helper-5']) await call('stop_session', { name });
    await start(1);
  } else if (text.includes('Agenity has noted it')) await start(3);
  else if (text.includes('Yes, go') && await answered('Yes, go')) await start(3);
});
console.log('ready');
console.log('bypass permissions on');
`;

const says = (page: Page, text: string | RegExp) => page.getByTestId('message').filter({ hasText: text });
async function writes(page: Page, text: string) {
  await page.getByTestId('chat-box').fill(text);
  await page.getByTestId('chat-box').press('Enter');
}

async function smallWork(page: Page) {
  writeFileSync(join(bin, 'claude'), CLAUDE);
  chmodSync(join(bin, 'claude'), 0o755);
  const a = await program('none', { PATH: `${bin}:${process.env.PATH}` });
  const account = join(a.home, 'state', 'claude-accounts', 'claude-1');
  mkdirSync(join(account, '.claude'), { recursive: true });
  writeFileSync(join(account, '.claude', '.credentials.json'), 'made up');
  writeFileSync(join(account, 'account.json'), JSON.stringify({ id: 'claude-1', name: 'First', added: '2026-01-01T00:00:00Z' }));
  const started = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'lead', team: 'shop', goal: 'Make a small page', agent: 'claude-code', cwd: a.work, claude_token_id: 'claude-1' }) });
  expect(started.status, await started.text()).toBe(201);
  const helpers = async () => (await (await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`)).json()).sessions.map((s: any) => s.name).filter((n: string) => n !== 'lead').sort();

  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.goto(`http://localhost:${a.port}/app/`);
  await show(page, 'Chat');
  await expect(says(page, 'No more:'), 'the fourth is bigger work').toContainText('propose_plan', soon);
  expect(await helpers()).toEqual(['helper-1', 'helper-2', 'helper-3']);
  // The log says why.
  await expect.poll(() => a.said, soon).toMatch(/lead: tools\/call agenity\.spawn → REFUSED: .*3 helpers of "lead" are there/);

  return { a, helpers };
}

test('small work begins at once, and a plan for more holds at once', async ({ page }) => {
  test.setTimeout(120_000);
  const { helpers } = await smallWork(page);
  await writes(page, 'Make a big page');
  await expect(says(page, 'Five write at the same time.')).toHaveCount(1, soon);
  await expect(says(page, 'No more:').last(), 'the plan is for five').toContainText('at most 5', soon); // and nobody has said yes
  expect(await helpers()).toHaveLength(5);
  await expect(page.getByTestId('plan-line')).toHaveCount(0);
  await show(page, 'Home');
  await expect(page.getByTestId('plan-begun')).toContainText('works by a plan.', soon);
  await page.getByTestId('plan-begun').getByRole('button', { name: 'Read it' }).click();
  await expect(page.getByRole('dialog')).toContainText('At most 5 helpers at the same time', soon);
  await page.reload(); // it is not read before it is closed
  await expect(page.getByTestId('plan-begun')).toHaveCount(1, soon);
  await show(page, 'Chat');

  await writes(page, 'Only three');
  await expect(says(page, 'I have your word.')).toContainText('allows 3 at the same time now, and 5 work', soon);
  await show(page, 'Home');
  await expect(page.getByTestId('plan-begun')).toHaveCount(0, soon);
  await show(page, 'Chat');
  await expect(says(page, 'No more:').last()).toContainText('at most 3 may work', soon);
  expect(await helpers()).toEqual(['helper-1', 'helper-2', 'helper-3']);
});

// Whether the lead asks in the right form makes no difference: what waits for a yes stands before the person by itself.
for (const way of ['a tap on yes', 'a yes in the conversation']) test(`who wants to be asked first is asked, and ${way} is enough`, async ({ page }) => {
  test.setTimeout(120_000);
  const { a, helpers } = await smallWork(page);
  const waits = page.getByLabel(/waits? for you/), talk = page.getByTestId('conversation'), yes = talk.getByRole('button', { name: 'Yes', exact: true });
  await expect(waits).toHaveCount(0);
  expect((await fetch(`http://127.0.0.1:${a.port}/api/v1/rules/limits`, { method: 'PUT', body: JSON.stringify({ project: '', limit: 'ask-first', value: 1, known: true }) })).status).toBe(200);
  await writes(page, 'Make a big page');
  await expect(says(page, 'No yes:'), 'the lead cannot say yes for the person').toContainText('written nothing', soon);
  await expect(says(page, 'Do you say yes to this plan? At most 5 helpers at the same time.')).toContainText('Five write at the same time.', soon);
  await expect(yes, 'its answers stand above the box').toBeVisible(soon);
  await expect(talk.getByRole('button', { name: 'No', exact: true })).toBeVisible();
  await expect(talk.getByRole('link', { name: 'Answer it in the Inbox' }), 'the whole plan is read there').toBeVisible();
  await expect(waits, 'they talk with it: it is asked here, and not a second time in the Inbox').toHaveCount(0);
  await expect(page.getByTestId('plan-line'), 'said once').toHaveCount(0);
  expect(await helpers()).toHaveLength(3);

  if (way === 'a tap on yes') {
    await yes.click();
  } else {
    await writes(page, 'Yes, go');
    await expect(says(page, 'I have your word.')).toHaveCount(1, soon);
  }
  await expect(yes).toHaveCount(0, soon);
  await expect(waits).toHaveCount(0, soon);
  await expect(says(page, 'No more:').last(), 'the plan is for five').toContainText('at most 5', soon);
  expect(await helpers()).toHaveLength(5);
});
