// The first hour of a person with the real program (program.ts): an empty state folder, the
// setup, a new project on a Git server with two people, and a restart. Claude Code is a script
// that takes any code, and as an agent makes one commit and sends it.
import { execFileSync, spawn } from 'node:child_process';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test, expect, type Page } from '@playwright/test';
import { signsIn } from './claude';
import { content, go, newWork, show, tab } from './page';
import { endAll, listening, notBuilt, program, soon } from './program';

test.skip(notBuilt, 'the program is not built');

let dir: string;
let pageErrors: string[];
test.beforeEach(async ({ page }) => {
  dir = mkdtempSync(join(tmpdir(), 'agenity-first-'));
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await endAll();
  rmSync(dir, { recursive: true, force: true });
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const CLAUDE = `#!/bin/bash
at="\${CLAUDE_SECURESTORAGE_CONFIG_DIR:-\${CLAUDE_CONFIG_DIR:-$HOME/.claude}}/.credentials.json"
[ "$1" = --version ] && { echo '2.1.357 (Claude Code)'; exit; }
case "$1 $2" in
'auth status')
  [ -s "$at" ] && { echo '{"loggedIn": true, "email": "person@example.com"}'; exit; }
  echo '{"loggedIn": false}'
  exit 1;;
'auth login')
  echo 'https://claude.ai/oauth/authorize?code=true&client_id=x&state=abc'
  read -r -p 'Paste code here if prompted > ' code
  printf '{"claudeAiOauth":{"accessToken":"made-up-%s","expiresAt":9999999999999}}' "$code" > "$at"
  exit;;
'auth logout') rm -f "$at"; exit;;
esac
case "$*" in *--disable-slash-commands*) exec node "$(dirname "$0")/itself.mjs" "$@";; esac
{ git commit -q --allow-empty -m "the lead was here" && git push -q origin HEAD:refs/heads/from-the-lead; } >> "$HOME/said.txt" 2>&1
exec cat
`;

// Agenity itself: it reads what is typed to it, uses its tools with its own credential, and ends each
// turn with its last words, as the real one does by the hook.
const ITSELF = `import { createInterface } from 'node:readline';
const at = process.env.CHEPHERD_MCP_URL.replace(/^ws/, 'http').replace(/[/]ws$/, '');
const call = async (name, args) => {
  const answer = await (await fetch(at, { method: 'POST', headers: { 'content-type': 'application/json', authorization: 'Bearer ' + process.env.CHEPHERD_TOKEN }, body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'agenity.' + name, arguments: args } }) })).json();
  console.log(name, JSON.stringify(answer));
  return answer.result?.isError ? 'It did not work: ' + answer.result.content[0].text : '';
};
// It is not one of those that may do everything.
const has = process.argv;
if (has.includes('--dangerously-skip-permissions') || has[has.indexOf('--permission-mode') + 1] !== 'dontAsk' || has[has.indexOf('--allowedTools') + 1] !== 'mcp__agenity__*') throw new Error('it may do too much: ' + has.join(' '));
console.log('I run on ' + has[has.indexOf('--model') + 1]);
console.log('bypass permissions on (shift+tab to cycle)');
for await (const line of createInterface({ input: process.stdin })) {
  const [, by, text] = line.match(/^\\[([^\\]]+)\\] (.*)/) ?? [];
  if (!by) continue;
  let answer = by.startsWith('the person,') ? 'I hear you.' : '-';
  if (text.includes('new project')) answer = (await call('new_project', { name: 'coffee-shop', goal: 'A website for the coffee shop' })) || 'I have begun the project coffee-shop.';
  if (text.includes('speak with')) answer = (await call('connect', { agent: 'lead' })) || 'Its chat is open.';
  await call('said', { text: answer });
}
`;

/** A Gitea with two people. Each may write only into what is theirs. */
async function gitea() {
  const people: Record<string, string> = { 'token-of-ada': 'ada', 'token-of-bob': 'bob' };
  const root = join(dir, 'git'), git = (...args: string[]) => execFileSync('git', args, { encoding: 'utf8', input: '', stdio: ['pipe', 'pipe', 'ignore'] }).trim();
  const make = (full: string) => {
    const at = join(root, full + '.git');
    git('init', '-q', '--bare', '-b', 'main', at);
    const first = git('-C', at, '-c', 'user.name=x', '-c', 'user.email=x@example.com', 'commit-tree', git('-C', at, 'hash-object', '-t', 'tree', '-w', '--stdin'), '-m', 'first');
    git('-C', at, 'update-ref', 'refs/heads/main', first);
  };
  const made: string[] = [];
  make('bob/shop');
  made.push('bob/shop');
  const server = createServer(async (req, res) => {
    const url = new URL(req.url!, 'http://x'), sent = req.headers.authorization ?? '';
    const token = sent.startsWith('Basic ') ? Buffer.from(sent.slice(6), 'base64').toString().split(':').slice(1).join(':') : sent.replace(/^token /, '');
    const who = people[token];
    const json = (v: unknown, code = 200) => { res.writeHead(code, { 'content-type': 'application/json' }); res.end(JSON.stringify(v)); };
    const parts: Buffer[] = [];
    for await (const part of req) parts.push(part as Buffer);
    const body = Buffer.concat(parts);
    if (!who) { res.writeHead(401, { 'www-authenticate': 'Basic realm="git"' }); return res.end(); }
    const at = (full: string) => ({ name: full.split('/')[1], full_name: full, owner: { login: full.split('/')[0] }, private: true, default_branch: 'main', clone_url: `http://127.0.0.1:${port}/${full}.git` });
    if (url.pathname === '/api/v1/user') return json({ id: who.length, login: who, email: who + '@example.com' });
    if (url.pathname === '/api/v1/user/orgs') return json([]);
    if (url.pathname === '/api/v1/repos/search') return json({ data: made.filter((r) => r.startsWith(who + '/')).map(at) });
    if (url.pathname === '/api/v1/user/repos' && req.method === 'POST') {
      const full = `${who}/${JSON.parse(body.toString()).name}`;
      if (made.includes(full)) return json({ message: 'The repository with the same name already exists.' }, 409);
      make(full);
      made.push(full);
      return json(at(full), 201);
    }
    if (!url.pathname.startsWith(`/${who}/`)) return json({ message: 'not yours' }, 403);
    const cgi = spawn('git', ['http-backend'], { env: { PATH: process.env.PATH, GIT_PROJECT_ROOT: root, GIT_HTTP_EXPORT_ALL: '1', REMOTE_USER: who, PATH_INFO: url.pathname, QUERY_STRING: url.search.slice(1), REQUEST_METHOD: req.method!, CONTENT_TYPE: req.headers['content-type'] ?? '', CONTENT_LENGTH: String(body.length), HTTP_CONTENT_ENCODING: (req.headers['content-encoding'] as string) ?? '', GIT_PROTOCOL: (req.headers['git-protocol'] as string) ?? '' } });
    const out: Buffer[] = [];
    cgi.stdout.on('data', (d) => out.push(d));
    cgi.on('close', () => {
      const all = Buffer.concat(out), end = all.indexOf('\r\n\r\n');
      const heads = Object.fromEntries(all.subarray(0, end).toString().split('\r\n').map((l) => [l.slice(0, l.indexOf(':')).toLowerCase(), l.slice(l.indexOf(':') + 1).trim()]));
      const { status = '200', ...rest } = heads;
      res.writeHead(parseInt(status), rest);
      res.end(all.subarray(end + 4));
    });
    cgi.stdin.on('error', () => {}); // it may end without reading what it does not need
    cgi.stdin.end(body);
  });
  const port = await listening(server);
  return {
    address: `http://127.0.0.1:${port}`, made,
    pushed: (full: string) => { try { return git('-C', join(root, full + '.git'), 'log', '-1', '--format=%s by %an', 'from-the-lead'); } catch { return ''; } },
  };
}

test('a person sets it up, works with two accounts of one server, and never sees the setup again', async ({ page }, info) => {
  test.slow();
  const bin = join(dir, 'bin');
  mkdirSync(bin);
  writeFileSync(join(bin, 'claude'), CLAUDE);
  chmodSync(join(bin, 'claude'), 0o755);
  writeFileSync(join(bin, 'itself.mjs'), ITSELF);
  const host = await gitea();
  const a = await program('none', { PATH: `${bin}:${process.env.PATH}` });
  const setup = page.getByTestId('setup'), lead = page.getByTestId('ws-start');
  const press = (name: string) => setup.getByRole('button', { name, exact: true }).click();

  await page.goto(`http://127.0.0.1:${a.port}/app/`);
  await expect(setup).toBeVisible(soon);
  await setup.getByRole('group').getByRole('button', { name: 'Claude' }).click();
  await signsIn(page);
  await expect(setup.getByText('Claude is connected.')).toBeVisible(soon);
  await press('Next');
  await setup.getByRole('group').getByRole('button', { name: 'Gitea' }).click();
  await setup.getByLabel('Address of your server').fill(host.address);
  await setup.getByLabel('Token', { exact: true }).fill('token-of-ada');
  await press('Save + Connect');
  const server = host.address.replace('http://', '');
  await expect(setup.getByText(`ada at ${server} is connected.`)).toBeVisible(soon);
  await page.reload();
  await expect(setup.getByRole('button', { name: /^Git accounts/ })).toHaveAttribute('aria-expanded', 'true', soon);
  await press('Next');
  await expect(setup.getByRole('checkbox', { name: 'This installation' })).toBeChecked();
  await press('Next');
  await press('Begin');

  // Agenity itself is there, begins the project, and opens the chat with its lead.
  await expect(page.getByRole('heading', { name: 'What shall we do?' })).toBeVisible(soon);
  const says = async (text: string) => { await page.getByTestId('chat-box').fill(text); await page.getByTestId('chat-box').press('Enter'); };
  await says('Start a new project: a website for my coffee shop');
  await expect.poll(() => page.getByTestId('message').last().textContent(), { ...soon }).toContain('I have begun the project coffee-shop.');
  await expect.poll(() => host.pushed('ada/coffee-shop'), { message: a.said.slice(-2000), ...soon }).toBe('the lead was here by ada');
  await page.screenshot({ path: info.outputPath('agenity-itself.png') });
  await says('I want to speak with its lead');
  await expect(page.getByRole('heading', { name: 'Tech Lead' })).toBeVisible(soon);
  await expect(page.getByTestId('message').first()).toContainText('website for my coffee shop', soon);

  // Work of another account on the same server, beside the first.
  await newWork(page);
  await expect(lead.locator('.project')).toContainText('Project ada/coffee-shop');
  await lead.getByRole('button', { name: 'Change the project' }).click();
  await lead.getByRole('button', { name: 'Git accounts' }).click();
  await lead.getByRole('button', { name: 'Add a Git account' }).click();
  await lead.getByRole('group', { name: 'Where is your Git account?' }).getByRole('button', { name: 'Gitea' }).click();
  await lead.getByLabel('Address of your server').fill(host.address);
  await lead.getByLabel('Token', { exact: true }).fill('token-of-bob');
  await lead.getByRole('button', { name: 'Save + Connect' }).click();
  await lead.getByRole('radio', { name: `bob/shop bob at ${server}` }).check(soon);
  await lead.getByRole('textbox').first().fill('Repair the menu');
  await lead.getByRole('button', { name: 'Send' }).click();
  await expect.poll(() => host.pushed('bob/shop'), { message: a.said.slice(-2000), ...soon }).toBe('the lead was here by bob');
  expect(host.made).toEqual(['bob/shop', 'ada/coffee-shop']);

  // Neither token is in a file that an agent could read, nor in what the program says.
  for (const token of ['token-of-ada', 'token-of-bob']) {
    expect(a.said).not.toContain(token);
    expect(execFileSync('bash', ['-c', 'grep -rslF -- "$1" "$2" || true', '-', token, a.home], { encoding: 'utf8' })).toBe('');
  }

  // After a restart there is no setup, as after an update.
  await a.restart('SIGTERM');
  expect(existsSync(join(a.home, 'state', 'setup.json'))).toBe(true);
  expect(JSON.parse(readFileSync(join(a.home, 'state', 'setup.json'), 'utf8')).finished).toBe(true);
  await page.goto(`http://127.0.0.1:${a.port}/app/`);
  await page.getByRole('button', { name: 'New work', exact: true }).click();
  await expect(lead.locator('.project')).toContainText('Project bob/shop on bob at', soon);
  await expect(setup).toHaveCount(0);

  // An installation that has all of it, without another agent, and nobody went through the steps:
  // Agenity itself is there all the same, and one can talk with it.
  const left = () => page.evaluate(async () => {
    const all = async () => { const got = await (await fetch('/api/v1/sessions')).json(); return (got.sessions ?? got).map((x: { name: string }) => x.name); };
    for (const name of await all()) await fetch('/api/v1/sessions/' + encodeURIComponent(name), { method: 'DELETE' });
    return all();
  });
  await expect.poll(left, soon).toEqual([]);
  const file = join(a.home, 'state', 'setup.json'), { finished, ...rest } = JSON.parse(readFileSync(file, 'utf8'));
  writeFileSync(file, JSON.stringify(rest));
  rmSync(join(a.home, 'state', 'workspaces', 'agenity-itself'), { recursive: true });
  await a.restart('SIGTERM');
  await page.goto(`http://127.0.0.1:${a.port}/app/`);
  await expect(page.getByTestId('talk-live')).toBeVisible(soon);
  await expect(setup).toHaveCount(0);
  await says('Good morning');
  await expect(page.getByTestId('message').last()).toContainText('I hear you.', soon);
  await page.screenshot({ path: info.outputPath('agenity-itself-alone.png') });

  // It is seen among the agents, with its own screen. A person looks at that, and what they type
  // there comes to it as their word. Another model answers from the next message on.
  await show(page, 'Terminals');
  await page.locator('[data-testid="agent-tile"][data-agent="Agenity"]').getByRole('link').click();
  const screen = page.getByTestId('itself-work'), rows = screen.locator('.xterm-rows');
  await expect(rows).toContainText('Good morning', soon);
  await expect(rows).toContainText('I run on claude-sonnet-5-6');
  await screen.locator('.xterm-screen').click();
  await page.keyboard.type('Good evening');
  await expect(rows).not.toContainText('Good evening');
  await page.keyboard.press('Enter');
  await expect(rows).toContainText(/\[the person,[^\]]*\] Good evening/, soon);
  await page.screenshot({ path: info.outputPath('itself-real-screen.png') });
  await screen.getByRole('button', { name: 'Change the model' }).click();
  await page.getByRole('radio', { name: /Opus 5.6/ }).check();
  await page.getByRole('button', { name: 'Use this model' }).click();
  await expect(rows).toContainText('I run on claude-opus-5-6', soon);
  await page.goto(`http://127.0.0.1:${a.port}/app/#/agents/list`); // alone it has no list beside it
  await expect(page.getByTestId('agent-itself')).toContainText('Opus 5.6');
  await page.goBack();
  await screen.getByRole('textbox', { name: 'Write to Agenity' }).fill('Good night');
  await page.keyboard.press('Enter');
  await expect(rows).toContainText(/\[the person,[^\]]*\] Good night/, soon);
  await a.restart('SIGTERM');
  await expect(rows, 'the choice is kept').toContainText('I run on claude-opus-5-6', soon);
});

// The installation brings models that cost per use, one of them marked for Agenity itself, and the person has
// connected nothing. Agenity is there at the first look, also while something is missing for a lead.
test('an installation with models of its own has Agenity itself from the beginning', async ({ page }, info) => {
  const asked: { model: string; messages: { content: string }[] }[] = [];
  const models = createServer(async (req, res) => {
    const parts: Buffer[] = [];
    for await (const part of req) parts.push(part as Buffer);
    asked.push(JSON.parse(Buffer.concat(parts).toString()));
    res.writeHead(req.headers.authorization === 'Bearer of-the-installation' ? 200 : 401, { 'content-type': 'application/json' });
    res.end(JSON.stringify({ choices: [{ message: { role: 'assistant', content: 'I hear you.' } }], usage: { prompt_tokens: 900, completion_tokens: 5 } }));
  });
  const at = await listening(models), register = join(dir, 'register');
  mkdirSync(register);
  writeFileSync(join(dir, 'key'), 'of-the-installation\n');
  writeFileSync(join(register, 'house.yaml'), `version: agenity.org/v1
kind: provider
id: house
name: Our models
account: house
key_file: ${join(dir, 'key')}
usd_per_day: 1
offers: {openai-chat: "http://127.0.0.1:${at}/v1"}
models:
  - {id: big, name: Big, price: {in: 1, out: 4}}
  - {id: quick, name: Quick, speaks: true, price: {in: 0.5, out: 1.2}}
`);
  const a = await program('none', { AGENITY_REGISTER_DIR: register });
  const chats = async () => (await (await fetch(`http://127.0.0.1:${a.port}/api/v1/chats`)).json()).chats.map((c: { name: string }) => c.name);
  await expect.poll(chats).toEqual(['Agenity']);
  await page.goto(`http://127.0.0.1:${a.port}/app/`);
  await expect(page.getByRole('heading', { name: 'What shall we do?' })).toBeVisible(soon);
  await tab(page, 'Record').click();
  await expect(content(page)).toContainText('Quick · on Our models');
  await tab(page, 'Chat').click();
  await page.getByTestId('chat-box').fill('Good morning');
  await page.getByTestId('chat-box').press('Enter');
  await expect(page.getByTestId('message').last()).toContainText('I hear you.', soon);
  expect(asked.at(-1)).toMatchObject({ model: 'quick' });
  expect(asked.at(-1)!.messages.at(-1)!.content).toContain('Good morning');
  const now = (await (await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`)).json()).itself;
  expect(now).toMatchObject({ model: 'Quick', account: 'Our models', paid: true, untried: true });
  await page.screenshot({ path: info.outputPath('itself-of-the-installation.png') });
});
