// Connectors: one line for each job, who does it now, and what can be chosen for it beside the list (docs/adr/0095). What one does with a service is in
// connectors.spec.ts.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { job, opensJob, tooSmall } from './page';
import { agent, inCluster, standIn, type StandIn } from './stand-in';
import { brings } from './stand-in/connectors';
import { ticket } from './tickets';

let api: StandIn, pageErrors: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

const REPO = 'https://git.example.org/ada/bakery';
const HALL = { id: 'k1', name: 'The cluster in the hall' }, YARD = { id: 'k2', name: 'The cluster in the yard' };
/** Two projects, two Git accounts, two clusters, and one more place for agents that is not ready. */
function company() {
  api.sessions = [agent('lead', { team: 'bakery', repo_url: REPO }), agent('zoe', { team: 'zither', repo_url: 'https://git.example.org/zoe/zither' })];
  api.providers = [{ id: 'g1', kind: 'gitea', repo_url: 'https://git.example.org', login: 'ada', display_name: 'Our Git' }, { id: 'g2', kind: 'gitlab', repo_url: 'https://code.example.org', login: 'ada', display_name: 'The Git of the press' }];
  api.claude = [{ id: 'c1', label: 'ada@example.org' }, { id: 'c2', label: 'bea@example.org' }];
  api.ownPlaces = [{ id: 'cluster', name: 'Our cluster', about: 'The cluster of the company.', trust: 'own', ready: true }];
  api.chosen.places = ['here', 'cluster'];
  Object.assign(api.rounds, { clusters: [HALL, YARD], settings: { at: 'k1' }, where: inCluster(HALL) });
  api.board = { server: 'Our Git', cards: [ticket(9, 'Choose a time to collect', 'work')] };
  api.steps.steps = [{ name: 'deploy', place: 'the shop', accepted: 'x', at: '2026-12-28T05:00:00Z' }];
}
async function open(page: Page, where = '#/connectors', { theme = 'light', width = 1440, asks = '' } = {}) {
  await page.setViewportSize({ width, height: width === 390 ? 844 : 900 });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${asks}${where}`);
}
/** Who does each job now, as its line says it. */
const now = (page: Page) => page.getByTestId('jobs').locator('li').evaluateAll((all) => Object.fromEntries(all.map((e) => [(e as HTMLElement).dataset.job, e.querySelector('p b')!.textContent])));
const side = (page: Page, name: string) => page.getByRole('complementary', { name }).or(page.getByRole('dialog', { name }));
const notYet = (page: Page) => page.getByTestId('not-yet').getByRole('link');
const sideways = (page: Page) => page.evaluate(() => { const p = document.querySelector('.page')!; return Math.max(p.scrollWidth - p.clientWidth, document.documentElement.scrollWidth - innerWidth); });
const BUILT_IN = { scans: 'PP-OCRv6', meaning: 'Words alone: no store for the meaning is connected', safety: 'osv-scanner, betterleaks, opengrep', browser: 'Chromium' };
/** A service that a person has brought, with an account. */
function has(id: string, name: string, kind: string, extra: any = {}) {
  api.of.connectors.all.push(brings(id, name, kind, extra));
  api.vault.push({ id: `k-${id}`, label: `${name} account`, provider: `${id}.account` });
}

for (const width of [1440, 390]) {
  for (const theme of ['light', 'dark']) {
    test(`each job has one line that says who does it (${width}, ${theme})`, async ({ page }, info) => {
      company();
      await open(page, '#/connectors', { theme, width });
      await expect.poll(() => now(page)).toMatchObject({
        models: 'Anthropic', place: 'This installation, Our cluster', checks: 'The cluster in the hall', tests: 'The cluster in the hall', release: 'Each project has its own',
        voice: "Your browser's voice", documents: 'Files of a project', map: 'Graphify', ...BUILT_IN,
      });
      await expect(job(page, 'code')).toContainText('Our Git, The Git of the press');
      await expect(job(page, 'models')).toContainText('2 accounts');
      await expect(page.getByTestId('jobs').getByText('for all projects'), 'no project is chosen').toHaveCount(0);
      for (const id of Object.keys(BUILT_IN)) {
        await expect(job(page, id)).toContainText('built in');
        await expect(job(page, id).getByRole('link')).toHaveCount(0);
      }
      await page.evaluate(() => document.fonts.ready);
      await page.screenshot({ path: info.outputPath(`jobs-${width}-${theme}.png`), fullPage: true });
      expect(await paleTexts(page, '[data-testid=connectors]')).toEqual([]);
      expect(await tooSmall(page.getByTestId('connectors'))).toEqual([]);
      expect(await sideways(page)).toBeLessThanOrEqual(0);

      // One click takes another one, and the line says it at once.
      await opensJob(page, 'checks');
      const checks = page.getByRole('region', { name: 'Builds and checks', exact: true });
      await checks.getByRole('radio', { name: /The cluster in the yard/ }).check();
      await expect.poll(() => now(page)).toMatchObject({ checks: 'The cluster in the yard', tests: 'The cluster in the yard' });
      await page.screenshot({ path: info.outputPath(`jobs-open-${width}-${theme}.png`) });
      expect(await sideways(page)).toBeLessThanOrEqual(0);
      await checks.getByRole('button', { name: 'Your clusters' }).click();
      await expect(page.getByRole('region', { name: 'Your clusters', exact: true }).getByRole('button', { name: 'Get the command' })).toBeInViewport();
    });
  }
}

// A job that one tool at a time does (docs/adr/0096). Of a made-up tool nobody knows more than its file says.
for (const width of [1440, 390]) {
  for (const theme of ['light', 'dark']) {
    test(`who draws the code map is chosen like a voice, and nobody may do it (${width}, ${theme})`, async ({ page }, info) => {
      company();
      has('dale', 'Dale', 'map', { asks: [] });
      await open(page, '#/connectors', { theme, width });
      await expect.poll(() => now(page)).toMatchObject({ map: 'Graphify' });
      await opensJob(page, 'map');
      const sheet = side(page, 'Code map'), who = sheet.getByRole('group', { name: 'Who does it', exact: true });
      await expect(who.getByRole('radio')).toHaveCount(3);
      await expect(who.getByRole('radio', { name: 'Graphify' })).toBeChecked();
      await expect(sheet.getByRole('link', { name: 'Connect another' })).toHaveAttribute('href', /#\/connectors\/add\/map$/);
      await page.evaluate(() => document.fonts.ready);
      await page.screenshot({ path: info.outputPath(`map-${width}-${theme}.png`), animations: 'disabled' });
      expect(await paleTexts(page, '[data-testid=connectors]')).toEqual([]);
      expect(await tooSmall(page.getByTestId('connectors'))).toEqual([]);
      expect(await sideways(page)).toBeLessThanOrEqual(0);
      // With the keyboard alone.
      await who.getByRole('radio', { name: 'Graphify' }).focus();
      await page.keyboard.press('ArrowDown');
      await expect.poll(() => now(page)).toMatchObject({ map: 'Dale' });
      await expect(who.getByRole('radio', { name: 'Dale' })).toBeChecked();
      await who.getByRole('radio', { name: 'Nobody' }).check();
      await expect.poll(() => now(page)).toMatchObject({ map: 'Switched off' });
      expect(api.of.connectors.told).toEqual([{ job: 'map', by: 'dale', project: '' }, { job: 'map', by: 'nobody', project: '' }]);
    });
  }
}

test('a project has another tool for a job than all others, and goes with them again', async ({ page }, info) => {
  company();
  has('dale', 'Dale', 'map', { asks: [] });
  await open(page, '#/connectors/job/map', { asks: '?project=bakery' });
  const who = side(page, 'Code map').getByRole('group', { name: 'Who does it in bakery', exact: true });
  await expect(who.getByRole('radio', { name: 'As in all projects Graphify' })).toBeChecked();
  await expect(job(page, 'map')).toContainText('for all projects');
  await who.getByRole('radio', { name: 'Nobody' }).check();
  await expect.poll(() => now(page)).toMatchObject({ map: 'Switched off' });
  await expect(job(page, 'map')).not.toContainText('for all projects');
  await who.getByRole('radio', { name: 'Dale' }).check();
  await expect.poll(() => now(page)).toMatchObject({ map: 'Dale' });
  await page.screenshot({ path: info.outputPath('map-of-a-project.png') });
  await open(page, '#/connectors/job/map');
  await expect.poll(() => now(page)).toMatchObject({ map: 'Graphify' });
  await expect(side(page, 'Code map')).toContainText('Chosen apart for bakery.');
  await open(page, '#/connectors/job/map', { asks: '?project=bakery' });
  await who.getByRole('radio', { name: 'As in all projects' }).check();
  await expect.poll(() => now(page)).toMatchObject({ map: 'Graphify' });
  expect(api.of.connectors.told.map((one: any) => [one.by, one.project])).toEqual([['nobody', 'bakery'], ['dale', 'bakery'], ['', 'bakery']]);
});

test('a job says when its tool is switched off, taken away, or was never there', async ({ page }) => {
  company();
  const is = api.of.connectors;
  is.does.map = { '': 'gone' };
  await open(page, '#/connectors/job/map');
  await expect.poll(() => now(page)).toMatchObject({ map: 'Nobody' });
  await expect(side(page, 'Code map')).toContainText('What was chosen for it is not there any more.');
  await expect(side(page, 'Code map').getByRole('radio', { checked: true })).toHaveCount(0);

  is.does.map = {};
  const of = is.all.find((c: any) => c.gives.some((g: any) => g.kind === 'map'));
  of.gives[0].on = false;
  await page.reload();
  await expect.poll(() => now(page)).toMatchObject({ map: 'Switched off' });
  await expect(side(page, 'Code map').getByRole('radio', { name: of.name })).toBeDisabled();

  is.all = is.all.filter((c: any) => c !== of);
  is.does.map = { '': '' };
  await page.reload();
  await expect(notYet(page).filter({ hasText: 'Code map' })).toHaveCount(1);
  await expect(side(page, 'Code map').getByRole('link', { name: 'Connect one' })).toBeVisible();
  await expect(side(page, 'Code map').getByRole('radio')).toHaveCount(0);
});

test('everything stands on one screen, also with eight connected services', async ({ page }, info) => {
  company();
  has('dale', 'Dale', 'voice');
  has('fell', 'Fell', 'place');
  has('gill', 'Gill', 'documents');
  has('hill', 'Hill', 'documents');
  has('lake', 'Lake', 'tools');
  has('moor', 'Moor', 'events');
  has('pike', 'Pike', 'agents');
  api.vault.push({ id: 'k-open', label: 'OpenRouter', provider: 'openrouter' });
  await open(page);
  await expect.poll(() => now(page)).toMatchObject({ models: 'Anthropic, OpenRouter', documents: 'Gill, Hill', tools: 'Lake', events: 'Moor', agents: 'Pike', release: 'Each project has its own' });
  await expect(page.getByTestId('jobs').getByRole('listitem')).toHaveCount(17);
  await expect(page.getByTestId('not-yet'), 'each job is set up').toHaveCount(0);
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ path: info.outputPath('one-screen.png') });
  const rows = await page.getByTestId('jobs').getByRole('listitem').evaluateAll((all) => all.map((e) => e.getBoundingClientRect().height));
  expect(Math.max(...rows), 'one row each').toBeLessThanOrEqual(48);
  await expect(job(page, 'browser')).toBeInViewport({ ratio: 1 });
  expect(await page.evaluate(() => [...document.querySelectorAll('#content, #content *')].filter((e) => /auto|scroll/.test(getComputedStyle(e).overflowY) && e.scrollHeight > e.clientHeight + 1).map((e) => `${e.className} ${e.scrollHeight - e.clientHeight}`)), 'nothing scrolls').toEqual([]);
});

test('a line counts the accounts of what does it now, not those that are only connected', async ({ page }) => {
  company();
  has('dale', 'Dale', 'voice');
  has('fell', 'Fell', 'place');
  await open(page);
  for (const id of ['voice', 'place']) await expect(job(page, id)).not.toContainText('account');
  for (const half of ['listen', 'speak']) Object.assign(api.voice[half], { voice: 'dale', place: 'dale', name: 'Dale' });
  api.ownPlaces.push({ id: 'fell', name: 'Fell', about: 'It is made up for a test.', trust: 'own', ready: true });
  api.chosen.places = ['here', 'fell'];
  await page.reload();
  await expect(job(page, 'voice').locator('p')).toHaveText(/^Dale *1 account$/);
  await expect(job(page, 'place').locator('p')).toHaveText(/^This installation, Fell *1 account$/);
});

test('a project at the built-in Git server says its name, and no address of this computer', async ({ page }) => {
  company();
  api.git = 'http://127.0.0.1:23480';
  api.builtin = true;
  api.sessions = [agent('lead', { team: 'bakery', repo_url: 'http://127.0.0.1:23480/agenity/bakery' }), agent('zoe', { team: 'zither', repo_url: REPO })];
  api.board = { server: 'Gitea at 127.0.0.1:23480', cards: [ticket(9, 'Choose a time to collect', 'work')] };
  await open(page, '#/connectors', { asks: '?project=bakery' });
  await expect(job(page, 'code').locator('p b')).toHaveText('The built-in Git server');
  await opensJob(page, 'code');
  await expect(side(page, 'Code')).toContainText('bakery is on the built-in Git server and stays there.');
});

test('what nobody has set up is named in one line, and each name leads to it', async ({ page }) => {
  api.sessions = [agent('lead', { team: 'bakery', repo_url: REPO })];
  api.board = { server: 'Our Git', steps: ['wishes', 'ready', 'work', 'merged', 'proven'], cards: [ticket(9, 'Choose a time to collect', 'work')] };
  Object.assign(api.rounds, { own: 'beside', where: { place: 'beside', words: 'The checks run beside Agenity.', at_once: 1, minutes: 10 } });
  api.steps.steps = [];
  await open(page);
  await expect.poll(() => now(page)).toMatchObject({ checks: 'Beside Agenity, without a box' });
  for (const name of ['Test place', 'Released to', 'Events', 'Agents of others']) await expect(notYet(page).filter({ hasText: name })).toHaveCount(1);
  for (const id of ['tests', 'release', 'events', 'agents']) await expect(job(page, id)).toHaveCount(0);
  await notYet(page).filter({ hasText: 'Test place' }).click();
  await expect(page).toHaveURL(/#\/connectors\/job\/tests$/);
  await expect(side(page, 'Test place')).toContainText('there is none here yet');
  await side(page, 'Test place').getByRole('link', { name: 'Where the checks run' }).click();
  await expect(side(page, 'Checks run on')).toBeVisible();
  await notYet(page).filter({ hasText: 'Events' }).click();
  await side(page, 'Events').getByRole('link', { name: 'Connect one' }).click();
  await expect(page).toHaveURL(/#\/connectors\/add\/events$/);
  await expect(page.getByTestId('not-yet').getByRole('link', { name: 'Released to' })).toBeVisible();
});

test('with a project in the filter the lines say what this project uses, and it is changed for it', async ({ page }) => {
  company();
  has('dale', 'Dale', 'tools', { used: { in: ['bakery'] } });
  await open(page, '#/connectors', { asks: '?project=bakery' });
  await expect.poll(() => now(page)).toMatchObject({ code: 'Our Git', release: 'the shop', tools: 'Dale' });
  for (const id of ['models', 'place', 'checks', 'tests', 'voice', 'sign-in']) await expect(job(page, id)).toContainText('for all projects');
  for (const id of ['code', 'release', 'documents', 'tools']) await expect(job(page, id)).not.toContainText('for all projects');
  await opensJob(page, 'code');
  await expect(side(page, 'Code')).toContainText('bakery is on Our Git and stays there. What you choose here holds for new projects.');
  await opensJob(page, 'release');
  await side(page, 'Released to').getByRole('link', { name: 'Set it at the pipeline' }).click();
  await expect(page).toHaveURL(/project=bakery#\/board\/pipeline$/);

  await page.goto(`${api.url}/app/?project=zither#/connectors`);
  await expect(job(page, 'tools')).toContainText('Not used in this project');
  await opensJob(page, 'tools');
  await side(page, 'Tools').getByRole('group', { name: 'Used in zither' }).getByRole('checkbox', { name: 'Dale' }).check();
  await expect.poll(() => api.of.connectors.told.at(-1)).toEqual({ id: 'dale', project: 'zither', on: true });
  await expect(job(page, 'tools').locator('p b')).toHaveText('Dale');
  await expect(side(page, 'Tools').getByRole('checkbox', { name: 'Dale' })).toBeChecked();
});

test('the Git account for new projects is chosen with one click, and the line has it first', async ({ page }) => {
  company();
  await open(page, '#/connectors/job/code');
  const choices = side(page, 'Code').getByRole('group', { name: 'For a new project' });
  await expect(choices.getByRole('radio', { name: 'Our Git' })).toBeChecked();
  await choices.getByRole('radio', { name: 'The Git of the press' }).check();
  await expect(job(page, 'code').locator('p b')).toHaveText(/^The Git of the press, /);
  expect(api.chosen.git_account).toBe('g2');
  await expect(choices.getByRole('radio', { name: 'The Git of the press' })).toBeChecked();
});

test('a line that cannot be read says so, and the others stand', async ({ page }) => {
  company();
  api.instead = (res) => { if (!res.req.url!.endsWith('/api/v1/rounds')) return false; res.writeHead(500, { 'content-type': 'application/json' }); res.end('{"error":"The checks are being set up."}'); };
  await open(page);
  await expect(job(page, 'checks')).toContainText('Not known now');
  await expect(job(page, 'checks')).toContainText('The checks are being set up.');
  await expect(job(page, 'place')).toContainText('This installation, Our cluster');
});

test('each address of Places leads to the line that took its place', async ({ page }) => {
  company();
  await open(page);
  for (const [old, name] of [['git', 'Code'], ['agents', 'Agents run on'], ['checks', 'Checks run on'], ['clusters', 'Checks run on'], ['tests', 'Test place'], ['release', 'Released to'], ['models', 'Models'], ['voice', 'Voice']]) {
    await page.evaluate((to) => { location.hash = to; }, `#/places/all/${old}`);
    await expect(side(page, name), old).toBeVisible();
    await expect(page.getByTestId('jobs').locator('[aria-current=true]'), old).toHaveAccessibleName(`Change ${name}`);
  }
  for (const old of ['#/places', '#/places/all']) {
    await page.evaluate((to) => { location.hash = to; }, old);
    await expect(page).toHaveURL(/#\/connectors$/);
    await expect(page.getByTestId('jobs').locator('[aria-current=true]')).toHaveCount(0);
    await page.evaluate(() => { location.hash = '#/connectors/job/voice'; });
    await expect(side(page, 'Voice')).toBeVisible();
  }
  await page.evaluate(() => { location.hash = '#/places/about'; });
  await expect(page.locator('#content').getByRole('heading', { level: 1 })).toHaveText('About Agenity');
  await page.evaluate(() => { location.hash = '#/connectors/job/scans'; }); // what is built in has nothing to open
  await expect(job(page, 'scans')).toBeVisible();
  await expect(side(page, 'Scanned documents')).toHaveCount(0);
});

test('the keyboard alone opens a job, sets it and goes back to its line', async ({ page }) => {
  company();
  await open(page);
  const change = job(page, 'place').getByRole('link', { name: 'Change Agents run on' }), ours = page.getByTestId('setup-places').getByRole('checkbox', { name: 'Our cluster' });
  await change.focus();
  await page.keyboard.press('Enter');
  await expect(side(page, 'Agents run on').getByRole('heading', { level: 2, name: 'Agents run on' })).toBeFocused();
  for (let i = 0; i < 12 && !(await ours.evaluate((e) => e === document.activeElement)); i++) await page.keyboard.press('Tab');
  await expect(ours).toBeFocused();
  await page.keyboard.press('Space');
  await expect.poll(() => now(page)).toMatchObject({ place: 'This installation' });
  await page.keyboard.press('Escape');
  await expect(change).toBeFocused();
});

test('who may change nothing here looks at it, and the command for a cluster stays meanwhile', async ({ page }) => {
  company();
  await open(page, '#/connectors/job/checks');
  const its = page.getByRole('region', { name: 'Your clusters', exact: true });
  await its.getByLabel('The name that you give it').fill('The mill');
  await its.getByRole('button', { name: 'Get the command' }).click();
  await expect(its.getByTestId('cluster-command')).toBeVisible();
  await opensJob(page, 'voice');
  await expect(its).toHaveCount(0);
  await opensJob(page, 'checks');
  await expect(its.getByTestId('cluster-command')).toBeVisible();

  Object.assign(api.of.connectors, { change: false, keeps: false });
  await page.goto(`${api.url}/app/#/connectors`);
  await page.reload();
  await expect(job(page, 'models').getByRole('link', { name: 'Look at Models' })).toHaveText('Look');
  await expect(page.getByRole('link', { name: 'Add a connector' })).toHaveCount(0);
  await opensJob(page, 'models');
  await expect(side(page, 'Models').getByRole('link', { name: /^Anthropic/ })).toBeVisible();
  await expect(side(page, 'Models').getByRole('link', { name: 'Connect another' })).toHaveCount(0);
});
