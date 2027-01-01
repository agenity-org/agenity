// What an agent makes, in the real program (docs/adr/0068): it hands a page in with the tool, makes a second version of it, and leaves a price list
// in its folder without a word, which Agenity finds when its step is over. The person sees both, says where the page stays, and it is all there when the program
// has begun again.
import { execFileSync } from 'node:child_process';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { expect, test, type Page } from '@playwright/test';
import { endAll, notBuilt, program, soon, type Program } from './program';

test.skip(notBuilt, 'the program is not built');
let dir = ''; // not in this folder, whose package.json would make the script a module
test.beforeEach(() => { dir = mkdtempSync(join(tmpdir(), 'agenity-makes-')); });
test.afterEach(async () => { await endAll(); rmSync(dir, { recursive: true, force: true }); });

/** An agent that calls the tool which stands in the file "do", with its own credential. */
const CODER = (at: string) => `#!/usr/bin/env node
const fs = require('fs'), env = process.env, tools = env.CHEPHERD_MCP_URL.replace(/^ws/, 'http').replace(/\\/ws$/, ''), headers = { 'content-type': 'application/json', authorization: 'Bearer ' + env.CHEPHERD_TOKEN };
setInterval(async () => {
  if (!fs.existsSync('${at}/do')) return;
  const [name, args] = JSON.parse(fs.readFileSync('${at}/do', 'utf8'));
  fs.unlinkSync('${at}/do');
  const answer = await (await fetch(tools, { method: 'POST', headers, body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'agenity.' + name, arguments: args } }) })).json();
  fs.writeFileSync('${at}/did.new', JSON.stringify(answer));
  fs.renameSync('${at}/did.new', '${at}/did');
}, 50);
console.log('ready');
`;
const SHEET = (title: string, rows: [string, number][], colour: string) => `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>${title}</title><style>
body { margin: 0; padding: 32px; font: 16px/1.5 system-ui, sans-serif; color: #2b2320; background: #fffaf3 } h1 { font-size: 30px; margin: 0 0 4px } p { margin: 0 0 24px; color: #6b5c52 }
.row { display: grid; grid-template-columns: 7rem 1fr 4rem; gap: 12px; align-items: center; margin: 10px 0 } .bar { height: 22px; border-radius: 5px; background: ${colour} }
</style></head><body><h1>${title}</h1><p>What the three ovens baked in February, and what of it was sold on the same day.</p>${rows.map(([name, n]) => `<div class="row"><span>${name}</span><span class="bar" style="width:${n}%"></span><b>${n} %</b></div>`).join('')}</body></html>`;

/** The program with one agent in the project "shop", and a way to let that agent do something. */
async function bakery() {
  const register = join(dir, 'register');
  mkdirSync(register);
  writeFileSync(join(dir, 'coder'), CODER(dir));
  chmodSync(join(dir, 'coder'), 0o755);
  writeFileSync(join(register, 'coder.yaml'), `version: agenity.org/v1\nkind: program\nid: coder\nname: Coder\nspeaks: [openai-chat]\nany_source: true\ncommand: {binary: ${join(dir, 'coder')}}\n`);
  writeFileSync(join(dir, 'key'), 'made-up\n');
  writeFileSync(join(register, 'house.yaml'), `version: agenity.org/v1\nkind: provider\nid: house\nname: Our models\naccount: house\nkey_file: ${join(dir, 'key')}\noffers: {openai-chat: "http://127.0.0.1:9/v1"}\nmodels: [{id: big, name: Big, price: {in: 1, out: 2}}]\n`);
  const a = await program('none', { AGENITY_REGISTER_DIR: register }), cwd = join(a.work, 'shop');
  mkdirSync(join(cwd, 'reports'), { recursive: true });
  const git = (...args: string[]) => execFileSync('git', ['-c', 'user.name=Ada', '-c', 'user.email=ada@example.org', ...args], { cwd, stdio: 'pipe' });
  git('init', '-q');
  writeFileSync(join(cwd, 'README.md'), '# The shop\n');
  git('add', '.');
  git('commit', '-qm', 'The shop');
  const r = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ name: 'lead', team: 'shop', goal: 'A shop for our bread', agent: 'coder', cwd, stat_sheet: { model_tier: 'house/big' } }) });
  expect(r.status, await r.text()).toBe(201);
  const does = async (name: string, args: object) => {
    writeFileSync(join(dir, 'do.new'), JSON.stringify([name, args]));
    renameSync(join(dir, 'do.new'), join(dir, 'do'));
    await expect.poll(() => existsSync(join(dir, 'did')), { message: `the agent has called ${name}`, ...soon }).toBe(true);
    const answer = JSON.parse(readFileSync(join(dir, 'did'), 'utf8'));
    rmSync(join(dir, 'did'));
    return answer.result?.content?.[0]?.text ?? JSON.stringify(answer);
  };
  return { a, cwd, does, writes: (file: string, text: string | Buffer) => writeFileSync(join(cwd, file), text) };
}
async function sees(page: Page, a: Program, to: string) {
  await page.addInitScript(() => { if (self.origin !== 'null') localStorage.setItem('chepherd-token', 'x'); });
  await page.goto(`http://localhost:${a.port}/app/${to}`);
}
const tiles = (page: Page) => page.getByTestId('artifacts').getByRole('listitem');
const one = (page: Page) => page.getByTestId('artifact');

test('what an agent hands in and what it only leaves both lie in the Library, with their versions', async ({ page }) => {
  test.setTimeout(120_000);
  const { a, does, writes } = await bakery();
  await sees(page, a, '?project=shop#/library');
  await expect(page.getByTestId('artifacts')).toContainText('Nothing here yet', soon);

  await does('said', { turn: 'begins' });
  writes('month.html', SHEET('Our bread in February', [['Rye', 82], ['Wheat', 64], ['Rolls', 91]], '#c4703a'));
  const id = /art-[0-9a-f-]+/.exec(await does('artifact', { file: 'month.html', title: 'Our bread in February', asked: true, says: 'The month at one glance.' }))![0];
  await expect(tiles(page), 'the open page hears of it').toHaveCount(1, soon);
  await expect(tiles(page).first()).toContainText('Page by Coder');
  await expect(tiles(page).first()).toContainText('Where shall it stay?');
  await tiles(page).first().getByRole('link').click();
  await expect(one(page).frameLocator('iframe').getByRole('heading')).toHaveText('Our bread in February');

  writes('month.html', SHEET('Our bread in February, by oven', [['Rye', 82], ['Wheat', 64], ['Rolls', 91], ['Cakes', 47]], '#2f7d6b'));
  await does('artifact', { file: 'month.html', title: 'Our bread in February', replaces: id, says: 'Now with the cakes.' });
  await expect(one(page).getByRole('combobox', { name: 'Version', exact: true })).toHaveValue('2', soon);
  await one(page).getByRole('combobox', { name: 'Beside it' }).selectOption({ label: 'Version 1' });
  await expect(one(page).locator('iframe')).toHaveCount(2);

  // Whoever is asked where it stays sees the newest version of it there.
  await page.goto(`http://localhost:${a.port}/app/?project=shop#/inbox`);
  await expect(page.getByRole('main')).toContainText('Now with the cakes.', soon);
  await expect(page.getByRole('main')).not.toContainText('The month at one glance.');

  // It says nothing of this one, and writes beside it what nobody made for a person.
  writes('reports/flour.csv', 'Mill,Kind,Price\nStone mill,Rye,18.40\nRiver mill,Wheat,16.90\n');
  writes('build.js', 'console.log(1);\n');
  writes('notes.md', 'todo\n');
  await does('said', { text: 'The month is there.' });
  await page.goto(`http://localhost:${a.port}/app/?project=shop#/library`);
  await expect(tiles(page).locator('b')).toHaveText(['Flour', 'Our bread in February'], soon);
  await tiles(page).filter({ hasText: 'Flour' }).getByRole('link').click();
  await expect(one(page)).toContainText('There it was reports/flour.csv.');
  await expect(one(page).getByRole('columnheader')).toHaveText(['Mill', 'Kind', 'Price']);

  await page.goto(`http://localhost:${a.port}/app/?project=shop#/library/artifacts/${id}`);
  await one(page).getByRole('button', { name: 'With the project' }).click();
  await expect(one(page).getByRole('heading', { name: 'Where shall it stay?' })).toHaveCount(0, soon);
  await expect(one(page), 'this project has no Git server').toContainText('Only here, with Agenity.');
  await one(page).getByRole('button', { name: 'Keep it in the repository' }).click();
  await expect(one(page).getByRole('alert')).toContainText('no repository at a Git server yet. It stays here');
  await page.goto(`http://localhost:${a.port}/app/?project=shop#/library/code`);
  await expect(page.getByTestId('library-code').getByRole('heading')).toHaveText('This project has no repository yet', soon);
  await page.goto(`http://localhost:${a.port}/app/?project=shop#/library/artifacts/${id}`);
  await a.restart('SIGTERM');
  await page.reload();
  await expect(one(page).frameLocator('iframe').getByRole('heading')).toHaveText('Our bread in February, by oven', soon);
  await expect(one(page).getByRole('heading', { name: 'Where shall it stay?' })).toHaveCount(0);
  const comes = page.waitForEvent('download');
  await one(page).getByRole('button', { name: 'Load month.html' }).click();
  expect(readFileSync(await (await comes).path(), 'utf8')).toContain('by oven');
});
