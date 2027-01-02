// An installation where no agent runs beside Agenity (docs/adr/0094): the places and the programs say so where somebody chooses them.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { tooSmall } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { addAgent, sheet } from './start';

let api: StandIn, pageErrors: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.apart = true;
  api.claude = [{ id: 'a', label: 'A' }];
  api.sessions = [agent('lead', { team: 'shop', plan: { goal: 'The shop' }, where: 'cluster' })];
  api.ownPlaces = [{ id: 'cluster', name: 'Containers of their own', about: 'Each agent gets one, in the cluster of this installation.', trust: 'own', ready: true }];
  api.chosen.places = ['cluster'];
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const NOT_HERE = 'No agent runs in the container of Agenity itself: each has one of its own.';
const WAITS = 'Codex cannot run in a container of its own yet, and no agent runs in that of Agenity itself.';
async function open(page: Page, at: string, { theme = 'light', width = 1440 } = {}) {
  await page.setViewportSize({ width, height: width === 390 ? 844 : 900 });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${at}`);
}

for (const width of [1440, 390]) for (const theme of ['light', 'dark']) test(`the installation itself is no place for agents (${width}, ${theme})`, async ({ page }, info) => {
  await open(page, '#/connectors/job/place', { theme, width });
  const places = page.getByTestId('setup-places');
  await expect(page.locator('[data-job="place"] p b')).toHaveText('Containers of their own');
  const here = places.locator('.place', { has: page.getByRole('checkbox', { name: 'This installation' }) });
  await expect(here.getByRole('checkbox')).toBeDisabled();
  await expect(here.getByRole('checkbox')).not.toBeChecked();
  await expect(here).toContainText(NOT_HERE);
  await expect(here, 'one reason is enough').not.toContainText('No agent can start there now');
  await expect(places.locator('.place', { hasText: 'Kubernetes' }), 'another place is only not ready').toContainText('No agent can start there now');
  expect(await paleTexts(page, '[data-testid=setup-places]')).toEqual([]);
  expect(await tooSmall(places)).toEqual([]);
  expect(await page.evaluate(() => document.querySelector('.page')!.scrollWidth - document.querySelector('.page')!.clientWidth)).toBeLessThanOrEqual(0);
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ path: info.outputPath('agents.png'), animations: 'disabled' });
});

test('a program that gets no container of its own says so and cannot be chosen', async ({ page }) => {
  api.of.roles.set = { '': { 'qa-engineer/model': { is: 'codex gpt-5.5', was: 'size' } } }; // chosen before the installation said so
  await open(page, '#agents');
  await addAgent(page, 'shop');
  await sheet(page).getByRole('checkbox', { name: 'QA engineer' }).check();
  await expect(sheet(page)).toContainText('It is Claude Code with');
  await sheet(page).getByRole('button', { name: 'Change the program and the model' }).click();
  const program = sheet(page).getByLabel('Program for this agent');
  await expect(program.getByRole('option', { name: 'Codex' })).toHaveAttribute('disabled', '');
  await expect(program.getByRole('option', { name: 'Claude Code' })).toBeEnabled();
  await expect(program).toHaveAccessibleDescription(WAITS);
  await expect(sheet(page)).toContainText(WAITS);
});

test('who ran there reads what does not go along before it begins anew', async ({ page }) => {
  const without = 'It gets a container of its own. Its files do not go along: they stay in /work/shop.';
  api.sessions = [agent('ann', { team: 'shop', live: false, coming_back: { state: 'stopped', without } })];
  await open(page, '#agents');
  await page.locator('.srow', { has: page.getByText('ann', { exact: true }) }).click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Start fresh', exact: true }).click();
  await expect(page.getByRole('dialog')).toContainText(`begins a new one. ${without}`);
  await expect(page.getByRole('dialog')).not.toContainText('Its files stay');
});

test('an agent that an installation lets run beside Agenity says so, and one in a container does not', async ({ page }) => {
  api.apart = false;
  api.sessions = [agent('ann', { team: 'shop', container_runtime: 'bare' }), agent('ben', { team: 'shop', container_runtime: 'podman' })];
  await open(page, '#agents');
  const runsOn = page.locator('.inspector .fact', { has: page.getByText('Runs on', { exact: true }) }).locator('dd');
  for (const [name, says] of [['ann', 'This installation, beside Agenity, without a container of its own'], ['ben', 'This installation']]) {
    await page.locator('.srow', { has: page.getByText(name, { exact: true }) }).click();
    await expect(runsOn).toHaveText(says);
  }
});
