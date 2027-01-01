// The same as in rules.spec.ts with the real program (docs/adr/0075): a person gives "Merge it" to the reviewer on the page, the next call of each agent
// follows that, and it is still so when the program has begun again.
import { expect, test } from '@playwright/test';
import { chmodSync, existsSync, mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { endAll, notBuilt, program, soon } from './program';

test.skip(notBuilt, 'the program is not built');
let dir = ''; // not in this folder, whose package.json would make the script a module
test.beforeEach(() => { dir = mkdtempSync(join(tmpdir(), 'agenity-rules-')); });
test.afterEach(async () => { await endAll(); rmSync(dir, { recursive: true, force: true }); });

/** An agent that calls the tool which stands in its own file "do", with its own credential. */
const CODER = (at: string) => `#!/usr/bin/env node
const fs = require('fs'), env = process.env, mine = '${at}/' + env.CHEPHERD_AGENT_NAME, tools = env.CHEPHERD_MCP_URL.replace(/^ws/, 'http').replace(/\\/ws$/, ''), headers = { 'content-type': 'application/json', authorization: 'Bearer ' + env.CHEPHERD_TOKEN };
setInterval(async () => {
  if (!fs.existsSync(mine + '.do')) return;
  const [name, args] = JSON.parse(fs.readFileSync(mine + '.do', 'utf8'));
  fs.unlinkSync(mine + '.do');
  const answer = await (await fetch(tools, { method: 'POST', headers, body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'agenity.' + name, arguments: args } }) })).json();
  fs.writeFileSync(mine + '.new', JSON.stringify(answer));
  fs.renameSync(mine + '.new', mine + '.did');
}, 50);
console.log('ready');
`;

/** The real program with one kind of agent, the one above. */
function begins() {
  const register = join(dir, 'register');
  mkdirSync(register);
  writeFileSync(join(dir, 'coder'), CODER(dir));
  chmodSync(join(dir, 'coder'), 0o755);
  writeFileSync(join(dir, 'key'), 'made-up\n');
  writeFileSync(join(register, 'coder.yaml'), `version: agenity.org/v1\nkind: program\nid: coder\nname: Coder\nspeaks: [openai-chat]\nany_source: true\ncommand: {binary: ${join(dir, 'coder')}}\n`);
  writeFileSync(join(register, 'house.yaml'), `version: agenity.org/v1\nkind: provider\nid: house\nname: Our models\naccount: house\nkey_file: ${join(dir, 'key')}\noffers: {openai-chat: "http://127.0.0.1:9/v1"}\nmodels: [{id: big, name: Big, price: {in: 1, out: 2}}]\n`);
  return program('none', { AGENITY_REGISTER_DIR: register });
}

test('who merges is who the person says, for the real agents and after a new start', async ({ page }) => {
  test.setTimeout(150_000);
  const a = await begins();
  for (const more of [{ name: 'lead', goal: 'A shop for our bread' }, { name: 'eyes', roles: ['code-reviewer'] }]) {
    const r = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ team: 'shop', agent: 'coder', cwd: a.work, stat_sheet: { model_tier: 'house/big' }, ...more }) });
    expect(r.status, await r.text()).toBe(201);
  }
  const merges = async (name: string) => {
    writeFileSync(join(dir, name + '.put'), JSON.stringify(['merge', { branch: 'work' }]));
    renameSync(join(dir, name + '.put'), join(dir, name + '.do'));
    await expect.poll(() => existsSync(join(dir, name + '.did')), { message: `${name} has called merge`, ...soon }).toBe(true);
    const answer = readFileSync(join(dir, name + '.did'), 'utf8');
    rmSync(join(dir, name + '.did'));
    return answer;
  };
  const may = /has no repository at a Git server/; // it gets as far as the repository, and this project has none
  expect(await merges('lead')).toMatch(may);
  expect(await merges('eyes')).toMatch(/may not use agenity\.merge.*is the work of lead in this project/);

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.goto(`http://localhost:${a.port}/app/?project=shop#/rules`);
  const cell = (who: string) => page.getByTestId('who-does-what').getByRole('button', { name: new RegExp(`^Merge it, ${who}: `) });
  const choose = (part: string) => page.getByRole('menu').getByRole('menuitemcheckbox', { name: part, exact: true }).click();
  await expect(cell('Tech Lead')).toHaveAccessibleName('Merge it, Tech Lead: Does it and has the last word', soon);
  await cell('eyes').click();
  await choose('Does it and has the last word');
  await expect(cell('eyes')).toHaveAccessibleName('Merge it, eyes: Does it and has the last word, changed', soon);
  await cell('Tech Lead').click();
  await choose('Is asked before');
  await expect(cell('Tech Lead')).toHaveAccessibleName('Merge it, Tech Lead: Is asked before, changed', soon);

  expect(await merges('eyes')).toMatch(may);
  expect(await merges('lead')).toMatch(/may not use agenity\.merge.*is the work of eyes in this project/);

  await a.restart('SIGTERM');
  await page.reload();
  await expect(cell('eyes')).toHaveAccessibleName('Merge it, eyes: Does it and has the last word, changed', soon);
  await expect(cell('Tech Lead')).toHaveAccessibleName('Merge it, Tech Lead: Is asked before, changed');
});

test('a role that a person makes is there for the real agents, and after a new start', async ({ page }) => {
  test.setTimeout(150_000);
  const a = await begins();
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
  await page.goto(`http://localhost:${a.port}/app/#/rules/roles`);
  const row = (name: string) => page.getByTestId('roles').getByRole('row', { name: new RegExp(`^${name}`) }), role = page.getByTestId('role');
  await row('QA Engineer').getByRole('link').click({ timeout: 30_000 });
  await role.getByRole('button', { name: 'Copy', exact: true }).click();
  const makes = page.getByRole('dialog', { name: 'New role' });
  await makes.getByLabel('Name').fill('Tester of the till');
  await makes.getByRole('button', { name: 'Make it' }).click();
  await expect(row('Tester of the till')).toBeVisible(soon);
  await role.getByLabel('Answers for').fill('That the till counts right');
  await role.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(row('Tester of the till')).toContainText('That the till counts right', soon);
  const id = decodeURIComponent(new URL(page.url()).hash.split('/').pop()!);
  // Its skills from the other side: what is ticked there stands at the role.
  await page.goto(`http://localhost:${a.port}/app/#/rules/skills`);
  const skill = page.getByTestId('skills').getByRole('checkbox', { name: 'Token economy: Tester of the till' }), had = await skill.isChecked({ timeout: 30_000 });
  await skill.setChecked(!had);
  await expect(page.getByText('Saved', { exact: true })).toBeAttached(soon);
  await page.reload();
  await expect(skill).toBeChecked({ checked: !had, ...soon });
  const days = page.getByRole('spinbutton', { name: /^After how many days/ });
  await days.fill('30');
  await days.press('Enter');
  await expect(page.getByRole('button', { name: /^\d+ changed$/ })).toBeVisible(soon);
  await page.reload();
  await expect(days).toHaveValue('30', soon);

  const r = await fetch(`http://127.0.0.1:${a.port}/api/v1/sessions`, { method: 'POST', body: JSON.stringify({ team: 'shop', agent: 'coder', cwd: a.work, stat_sheet: { model_tier: 'house/big' }, name: 'eyes', roles: [id] }) });
  expect(r.status, await r.text()).toBe(201);
  await a.restart('SIGTERM');
  await page.goto(`http://localhost:${a.port}/app/?project=shop#/rules/roles`);
  await expect(row('Tester of the till')).toContainText('eyes', soon);

  // An agent has it, so somebody takes over.
  await page.goto(`http://localhost:${a.port}/app/#/rules/roles/${encodeURIComponent(id)}`);
  await role.getByRole('button', { name: 'Remove', exact: true }).click({ timeout: 30_000 });
  const asks = page.getByRole('dialog', { name: 'Who takes over?' });
  await asks.getByLabel('Takes over').selectOption('QA Engineer');
  await asks.getByRole('button', { name: 'Remove', exact: true }).click();
  await expect(row('Tester of the till')).toHaveCount(0, soon);
  await page.goto(`http://localhost:${a.port}/app/?project=shop#/rules/roles`);
  await expect(row('QA Engineer')).toContainText('eyes', soon);
});
