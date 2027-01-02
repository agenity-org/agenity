// The Inbox from end to end (docs/adr/0065): the real program, the page that it serves, and an agent that really asks and hears the answers. Claude Code is a
// stand-in here, with a sign-in that is made up.
import { test, expect, type Page } from '@playwright/test';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { go } from './page';
import { endAll, notBuilt, program, soon } from './program';

test.skip(notBuilt, 'the program is not built');
let bin = '';
test.beforeEach(() => { bin = mkdtempSync(join(tmpdir(), 'agenity-claude-')); });
test.afterEach(async () => { await endAll(); rmSync(bin, { recursive: true, force: true }); });

// What it hears it writes down. The answer to the last question comes when somebody lets it: until then it works on it.
const CLAUDE = (at: string) => `#!/usr/bin/env node
const { appendFileSync, existsSync } = require('node:fs'), env = process.env, me = env.CHEPHERD_AGENT_NAME;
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
const heard = (text) => appendFileSync(${JSON.stringify(at)} + '/heard', text + '\\n----\\n');
async function say(more) { const { no, text } = await call('send_to_session', { name: 'operator', ...more }); if (no) heard('REFUSED: ' + text); }
const seen = new Set();
require('readline').createInterface({ input: process.stdin }).on('line', async (line) => {
  const id = /agenity-knock taskID=([0-9a-f-]+)/.exec(line)?.[1];
  if (!id || seen.has(id) || me !== 'lead') return;
  seen.add(id);
  const { text } = await call('get_task', { taskID: id });
  heard(text);
  if (text.includes('Ask me everything')) {
    await say({ kind: 'question', form: 'many', title: 'On which evenings is the kitchen open?', body: 'The page with the opening hours is ready but for this.', choices: ['Monday', 'Tuesday', 'Wednesday'], why: 'It stands in no file.' });
    await say({ kind: 'approval', title: 'Send the invitation to 214 readers?', body: 'The letter is written.', choices: ['Send it', 'Do not send it'], facts: [{ name: 'It reaches', text: '214 people' }, { name: 'The way back', text: 'There is none' }] });
    await say({ kind: 'task', form: 'date', title: 'Say by when the page is needed', body: 'So that the work is laid out for it.', why: 'Only you know when the shop opens.' });
  } else if (text.includes('Which page do you mean')) await say({ kind: 'answer', body: 'The one with the opening hours.' });
  else if (text.includes('When is the page ready')) {
    while (!existsSync(${JSON.stringify(at)} + '/go')) await new Promise((next) => setTimeout(next, 100));
    await say({ kind: 'answer', body: 'It is ready tomorrow at noon.' });
  }
});
console.log('ready');
console.log('bypass permissions on');
`;

const row = (page: Page, title: string) => page.getByTestId('in-row').filter({ hasText: title }), item = (page: Page) => page.getByTestId('in-item'), form = (page: Page) => page.getByTestId('in-form');
const bell = (page: Page, says: RegExp) => expect(page.getByTestId('bell')).toHaveAccessibleName(says, soon);

const heard = () => (existsSync(join(bin, 'heard')) ? readFileSync(join(bin, 'heard'), 'utf8') : '');
/** An agent that asks everything, and a person who wants to be asked, or has said nothing. */
async function starts(page: Page, size: { width: number; height: number }, asked: boolean) {
  test.setTimeout(180_000);
  writeFileSync(join(bin, 'claude'), CLAUDE(bin));
  chmodSync(join(bin, 'claude'), 0o755);
  const a = await program('none', { PATH: `${bin}:${process.env.PATH}` }), account = join(a.home, 'state', 'claude-accounts', 'claude-1');
  mkdirSync(join(account, '.claude'), { recursive: true });
  writeFileSync(join(account, '.claude', '.credentials.json'), 'made up');
  writeFileSync(join(account, 'account.json'), JSON.stringify({ id: 'claude-1', name: 'First', added: '2026-01-01T00:00:00Z' }));
  await page.setViewportSize(size);
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.goto(`http://localhost:${a.port}/app/#/board`);
  if (asked) expect((await fetch(`http://127.0.0.1:${a.port}/api/v1/rules/limits`, { method: 'PUT', body: JSON.stringify({ project: '', limit: 'agents-ask', value: 1, known: true }) })).status).toBe(200);
  const started = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'lead', team: 'shop', goal: 'Ask me everything', agent: 'claude-code', cwd: a.work, claude_token_id: 'claude-1' }) });
  expect(started.status, await started.text()).toBe(201);
  return a;
}

test('as shipped nobody is asked: the agent goes on by itself, and only what needs their hands stands in the Inbox as a task', async ({ page }, info) => {
  await starts(page, { width: 1440, height: 900 }, false);
  await bell(page, /2 things/); // the task, and the first word about what they have ordered
  expect(heard()).not.toContain('REFUSED');
  await go(page, 'Home');
  const news = page.getByTestId('home-news').filter({ hasText: 'Send the invitation to 214 readers?' });
  await expect(news).toContainText('Decided: I go on with “Send it”: Send the invitation to 214 readers? The letter is written. It reaches: 214 people. The way back: There is none.', soon);
  await expect(page.getByRole('listitem').filter({ has: news }).getByRole('button', { name: 'Take back' })).toBeVisible();
  await expect(page.getByTestId('waits-for-you')).not.toContainText('invitation');
  await page.screenshot({ path: info.outputPath('asked-nobody-home-1440.png'), animations: 'disabled' });
  await go(page, 'Inbox');
  await expect(page.getByTestId('in-row')).toHaveCount(2, soon);
  await row(page, 'On which evenings').click();
  await expect(item(page)).toContainText('I go on with “Monday”: On which evenings is the kitchen open?', soon);
  await expect(form(page)).toHaveCount(0);
  await page.screenshot({ path: info.outputPath('asked-nobody-inbox-1440.png'), animations: 'disabled' });
  await row(page, 'Say by when').click();
  await expect(form(page)).toBeVisible();
});

for (const [screen, size] of [['phone', { width: 390, height: 844 }], ['computer', { width: 1440, height: 900 }]] as const) test(`an agent asks, the person answers in the Inbox, and it hears exactly that, ${screen}`, async ({ page }, info) => {
  const a = await starts(page, size, true), looks = (name: string) => page.screenshot({ path: info.outputPath(`real-${name}-${screen}.png`), animations: 'disabled' });
  const closes = async () => { if (screen === 'phone') { await page.getByRole('button', { name: 'Close' }).click(); await expect(item(page)).toHaveCount(0); } };

  // The person is elsewhere on the page: all three stand in the Inbox, and the numbers are the same everywhere.
  await bell(page, /3 things/);
  expect(heard()).not.toContain('REFUSED');
  await go(page, 'Home');
  await expect(page.getByTestId('waits-for-you')).toContainText('On which evenings is the kitchen open?', soon);
  await expect(page.getByTestId('waits-for-you')).toContainText('3 wait for you');
  await looks('home');
  await go(page, 'Inbox');
  await expect(page.getByTestId('in-row')).toHaveCount(3, soon);
  await looks('list');

  await row(page, 'On which evenings').click();
  await expect(item(page)).toContainText('It stands in no file.', soon);
  await form(page).getByLabel('Monday').check();
  await form(page).getByLabel('Wednesday').check();
  await looks('question');
  await form(page).getByRole('button', { name: 'Send the answer' }).click();
  await expect(page.getByTestId('in-said')).toContainText('You said: Monday, Wednesday', soon);
  await expect.poll(heard, soon).toContain('Monday, Wednesday');
  await closes();

  await row(page, 'Send the invitation').click();
  await expect(item(page)).toContainText('214 people', soon);
  await form(page).getByRole('button', { name: 'Send it', exact: true }).click();
  await expect(page.getByTestId('in-said')).toContainText('You said: Send it', soon);
  await expect.poll(() => heard().split('----').some((one) => one.includes('Send the invitation to 214 readers?') && one.includes('Send it')), soon).toBe(true);
  await closes();

  // Asked back it stays open, and what the agent says stands below it.
  await row(page, 'Say by when').click();
  await page.getByTestId('in-say-box').fill('Which page do you mean?');
  await page.keyboard.press('Enter');
  await expect(item(page)).toContainText('The one with the opening hours.', soon);
  await expect(form(page)).toBeVisible();
  await looks('asked-back');
  await form(page).getByLabel('Which day').fill('2027-03-08');
  await form(page).getByRole('button', { name: 'Send the answer' }).click();
  await expect(page.getByTestId('in-said')).toContainText('2027-03-08', soon);
  await expect.poll(heard, soon).toContain('2027-03-08');
  await closes();
  await bell(page, /^What is new$/);

  // They ask in the conversation, and leave it: the question stands under "I asked", and the answer comes into the Inbox, below it.
  await page.goto(`http://localhost:${a.port}/app/?project=shop#/talk/lead`);
  await page.getByTestId('chat-box').fill('When is the page ready?');
  await page.getByTestId('chat-box').press('Enter');
  await expect.poll(heard, soon).toContain('When is the page ready?');
  await go(page, 'Inbox');
  await page.getByRole('link', { name: /^I asked/ }).click();
  await expect(row(page, 'When is the page ready?')).toHaveCount(1, soon);
  await expect(row(page, 'When is the page ready?')).not.toContainText('tomorrow at noon');
  writeFileSync(join(bin, 'go'), '');
  await expect(row(page, 'When is the page ready?')).toContainText('It is ready tomorrow at noon.', soon);
  await bell(page, /1 thing/);
  await page.getByRole('link', { name: /^For me/ }).click();
  await row(page, 'When is the page ready?').click();
  await expect(item(page).getByText('It is ready tomorrow at noon.'), 'the answer stands there once').toHaveCount(1, soon);
  await looks('answer');
  await bell(page, /^What is new$/);
  await closes();

  // The program is another one: what is over stays over, with the answers.
  await a.restart('SIGTERM');
  await page.goto(`http://localhost:${a.port}/app/#/inbox/done`);
  await page.reload();
  for (const title of ['On which evenings', 'Send the invitation', 'Say by when']) await expect(row(page, title)).toHaveCount(1, soon);
  await looks('done');
  await bell(page, /^What is new$/);
});
