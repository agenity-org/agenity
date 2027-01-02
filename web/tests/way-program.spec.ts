// The same as in pipeline.spec.ts with the real program (docs/adr/0082): one ticket goes the whole way, and each step turns on the page when its event
// comes, without the page being loaded again. The Git server, the docker and the podman are the stand-ins of the tests of records 0052 and
// 0059 (internal/delivery/way_browser_linux_test.go). Who looks for what is not safe is a tool that the person brings as a file (docs/adr/0101).
import { execFileSync, spawn } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';
import { endAll, listening, notBuilt, program, soon } from './program';

test.skip(notBuilt || process.platform !== 'linux', 'the program is not built, or its boxes are not here');
test.describe.configure({ timeout: 480_000 });
let dir = '', outside: ReturnType<typeof spawn> | undefined;
test.beforeEach(() => { dir = mkdtempSync(join(tmpdir(), 'agenity-way-')); });
test.afterEach(async () => {
  await endAll();
  if (outside?.exitCode === null) { const over = new Promise((done) => outside!.on('exit', done)); outside.stdin!.end(); await over; }
  rmSync(dir, { recursive: true, force: true, maxRetries: 20, retryDelay: 100 });
});

/** What is outside of Agenity: see TestTheWayForABrowser. */
async function others() {
  const tests = join(dir, 'outside');
  execFileSync('go', ['test', '-c', '-o', tests, './internal/delivery'], { cwd: fileURLToPath(new URL('../..', import.meta.url)) });
  outside = spawn(tests, ['-test.run', '^TestTheWayForABrowser$', '-test.timeout', '10m'], { env: { ...process.env, AGENITY_TEST_WAY_AT: dir }, stdio: ['pipe', 'inherit', 'inherit'] });
  await expect.poll(() => existsSync(join(dir, 'ready')), { message: 'the Git server and the boxes are there', ...soon }).toBe(true);
  return JSON.parse(readFileSync(join(dir, 'ready'), 'utf8')) as { url: string; token: string };
}

test('each step of a ticket turns when its event comes', async ({ page }, info) => {
  const errors: string[] = [], loads: string[] = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('load', () => loads.push(page.url()));
  const hub = await others(), repo = hub.url + '/ada/app', withToken = repo.replace('//', `//ada:${hub.token}@`) + '.git';
  const a = await program('local', { PATH: `${dir}:${process.env.PATH}`, CHEPHERD_FORCE_BAREEXEC: '', CHEPHERD_SAFE_PROGRAMS: join(dir, 'none'), CHEPHERD_SAFE_DATA: 'http://127.0.0.1:1' });

  /** What the person does on other pages, and what an agent does with its tools and with Git. */
  const person = async (path: string, body: object, method = 'POST') => {
    const r = await fetch(`http://127.0.0.1:${a.port}/api/v1${path}`, { method, headers: { Authorization: 'Bearer ' + a.token }, body: JSON.stringify(body) }), said = await r.text();
    expect(r.ok, `${path}: ${r.status} ${said}`).toBe(true);
    return JSON.parse(said);
  };
  const own = (agent: string) => readFileSync(join(dir, 'own-' + agent), 'utf8');
  const answers = async (agent: string, tool: string, args: object, does = true) => {
    const r = await fetch(`http://127.0.0.1:${a.tools}/mcp`, {
      method: 'POST', headers: { 'content-type': 'application/json', Authorization: 'Bearer ' + own(agent), 'X-Chepherd-Agent': agent },
      body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'agenity.' + tool, arguments: args } }),
    });
    const words = await r.text();
    expect(r.ok, `${agent} calls ${tool}: ${words}`).toBe(true);
    const said = JSON.parse(words);
    expect(!!said.result && !said.result.isError, `${agent} calls ${tool}: ${JSON.stringify(said)}`).toBe(does);
    return (said.result?.content[0].text ?? said.error.message) as string;
  };
  const calls = async (agent: string, tool: string, args: object) => JSON.parse(await answers(agent, tool, args));
  const git = (...args: string[]) => execFileSync('git', ['-c', 'user.name=ann', '-c', 'user.email=ann@example.org', ...args], { encoding: 'utf8', env: { ...process.env, GIT_TERMINAL_PROMPT: '0' } }).trim();
  const goesOn = (what: string) => writeFileSync(join(dir, what), '');
  const waitsFor = (what: string) => `until [ -e '${join(dir, what)}' ]; do sleep 0.1; done`;

  // The tools of the image cannot be fetched here. Somebody else's looks for all three parts, and no line of the program knows it.
  const looked: { looks_for: string; files: { name: string; text: string }[] }[] = [];
  const hills = await listening(createServer(async (req, res) => {
    let sent = '';
    for await (const some of req) sent += some;
    looked.push(JSON.parse(sent));
    res.writeHead(200, { 'content-type': 'application/json' }).end('{"found":[]}');
  })), PARTS = ['library', 'secret', 'code'];
  const { sum } = await person('/connectors/read', { files: { 'connector.yaml': Buffer.from(`version: agenity.org/v1
kind: connector
id: hills
name: Hills
about: It looks for what is not safe, and is made up for a test.
gives:
${PARTS.map((part) => `  - {kind: safety, id: hills-${part}, looks_for: ${part}, address: "http://127.0.0.1:${hills}"}`).join('\n')}
`).toString('base64') } });
  await person('/connectors', { sum });
  for (const part of PARTS) await person('/connectors/jobs/safety', { part, by: 'hills', project: '' }, 'PUT');

  await person('/git-providers', { kind: 'gitea', repo_url: hub.url, token: hub.token });
  for (const name of ['lead', 'ann', 'eyes', 'rita']) {
    git('clone', '-q', withToken, join(a.work, name));
    git('-C', join(a.work, name), 'remote', 'set-url', 'origin', repo + '.git');
    await person('/sessions', { name, agent: 'sovereign-shell', team: 'shop', role: name === 'lead' ? 'orchestrator' : 'worker', roles: name === 'rita' ? ['code-reviewer'] : [], cwd: join(a.work, name) });
    await expect.poll(() => existsSync(join(dir, 'own-' + name)), { message: `${name} has begun`, ...soon }).toBe(true);
  }
  const key = await person('/steps/keys', { repo, label: 'Releases', value: 'made-up-for-a-test' });
  await person('/steps', { repo, name: 'publish', does: 'Publishes a version.', place: 'the shop', minutes: 5, program: { text: waitsFor('release') + '\necho it is out' }, keys: [{ name: 'TOKEN', from: { kind: 'vault', id: key.id } }] });

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.addInitScript((t) => localStorage.setItem('chepherd-token', t), a.token);
  await page.goto(`http://127.0.0.1:${a.port}/app/?project=shop#/board/pipeline`);
  const pipeline = page.getByTestId('pipeline');
  await expect(pipeline).toBeVisible(soon);

  const { number } = await calls('lead', 'write_ticket', { title: 'Say hello to everybody', text: 'Needs: nothing', proven_when: 'Somebody opens the shop and reads hello.', type: 'task', points: 1, why: 'The person has said so.' });
  await calls('lead', 'write_ticket', { number, agent: 'ann' });
  await calls('ann', 'write_ticket', { number, column: 'in-progress' });
  const row = pipeline.locator(`li[data-ticket="${number}"]`);
  const stands = (how: Record<string, string>) => expect.poll(async () => {
    const now = await row.locator('ol li').evaluateAll((all) => all.map((e) => [(e as HTMLElement).dataset.step!, e.textContent!.replace(/\s+/g, ' ').trim().replace(/^.*: /, '')]));
    return Object.fromEntries(now.filter(([step]) => step in how));
  }, { message: `the page says ${JSON.stringify(how)}`, timeout: 90_000 }).toEqual(how);
  // Nothing was ever checked or merged in this project, and nothing at this ticket asks for a second reader.
  await stands({ work: 'now', checked: 'no checks yet', safe: 'not yet', read: 'not needed for this kind', merged: 'no merge yet', tried: 'not yet', proven: 'not yet', rolled_out: 'not yet' });

  await calls('ann', 'try', { command: waitsFor('try') + '; echo it works' });
  await stands({ tried: 'runs', checked: 'no checks yet' });
  goesOn('try');
  await stands({ tried: 'done', checked: 'no checks yet' });

  // The person wants this one read (docs/adr/0085), and says so at its step.
  const read = page.getByRole('dialog').getByTestId('way').locator('[data-step="read"]');
  await row.locator('[data-step="read"] a').click();
  await read.getByRole('button', { name: 'Have it read' }).click();
  await expect(read).toContainText('wants it read.', soon);
  await page.keyboard.press('Escape');
  await stands({ read: 'not yet' });

  const at = join(a.work, 'ann'), branch = `feat/${number}-hello`;
  git('-C', at, 'checkout', '-q', '-b', branch);
  const pushes = (text: string, why: string) => {
    writeFileSync(join(at, 'hello.txt'), text);
    git('-C', at, 'add', 'hello.txt');
    git('-C', at, 'commit', '-q', '-m', `${why} (#${number})`);
    git('-C', at, 'push', '-q', withToken, `HEAD:refs/heads/${branch}`);
  };
  pushes('Hello\n', 'feat: say hello');
  await stands({ safe: 'done', checked: 'runs', merged: 'no merge yet' });
  expect([...new Set(looked.filter((one) => one.files.some((f) => f.text === 'Hello\n')).map((one) => one.looks_for))], 'it has seen the change').toEqual(['secret']);
  goesOn('check');
  // Its checks are green, and it goes to the one whose work that is. She gets what has changed and no more, and who has built it cannot answer.
  await stands({ checked: 'done', read: 'runs', merged: 'no merge yet' });
  expect(await answers('ann', 'read_change', { number }, false)).toContain(`You have worked at ticket #${number} yourself, so somebody else reads it.`);
  const first = await answers('rita', 'read_change', { number });
  expect(first).toContain('+Hello\n');
  expect(first).toContain('Proven when: Somebody opens the shop and reads hello.');
  await answers('rita', 'read_change', { number, passed: false, wrong: [{ file: 'hello.txt', line: 1, what: 'It greets nobody.' }] });
  await stands({ checked: 'done', read: 'failed' });
  const before = own('rita');
  pushes('Hello\nto everybody\n', 'fix: greet everybody');
  await stands({ checked: 'done', read: 'runs' });
  await expect.poll(() => own('rita') !== before, { message: 'she begins a new conversation for it', timeout: 90_000 }).toBe(true);
  const again = await answers('rita', 'read_change', { number });
  expect(again, 'only what is new').toContain('+to everybody\n');
  expect(again).not.toContain('+Hello\n');
  expect(again, 'and what she has said').toContain('It greets nobody.');
  await answers('rita', 'read_change', { number, passed: true });
  await stands({ checked: 'done', read: 'done', merged: 'no merge yet' });

  const asks = async (path: string, body: object) => {
    const r = await fetch(`${hub.url}/api/v1/repos/ada/app${path}`, { method: 'POST', headers: { Authorization: 'token ' + hub.token, 'content-type': 'application/json' }, body: JSON.stringify(body) }), said = await r.text();
    expect(r.ok, `${path}: ${r.status} ${said}`).toBe(true);
    return said ? JSON.parse(said) : {};
  };
  const pull = await asks('/pulls', { head: branch, base: 'main', title: 'Say hello', body: `Refs #${number}` });
  await asks(`/pulls/${pull.number}/merge`, { Do: 'merge', head_commit_id: git('-C', at, 'rev-parse', 'HEAD') });
  await calls('ann', 'write_ticket', { number, column: 'uat', comment: 'It is in.' });
  await stands({ work: 'done', merged: 'done', proven: 'now', rolled_out: 'not yet' });

  await calls('eyes', 'prove', { number, passed: true, seen: 'I opened the front page of the shop and read the word Hello at its top.', link: repo });
  await stands({ proven: 'done', rolled_out: 'not yet' });

  await person('/steps/run', { repo, name: 'publish', ticket: number });
  await stands({ rolled_out: 'runs' });
  goesOn('release');
  await stands({ work: 'done', checked: 'done', safe: 'done', read: 'done', merged: 'done', tried: 'done', proven: 'done', rolled_out: 'done' });
  expect(loads, 'the page was loaded once').toHaveLength(1);
  await page.screenshot({ path: info.outputPath('way-program.png') });

  // What happened there stands behind the step.
  await row.locator('[data-step="rolled_out"] a').click();
  await expect(page.getByRole('dialog').getByTestId('way').locator('[data-step="rolled_out"]')).toContainText('By the step publish, into the shop, since', soon);
  expect(errors, 'errors on the page').toEqual([]);
});
