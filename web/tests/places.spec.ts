// Connectors: one line for each job, who does it now, and what can be chosen for it beside the list (docs/adr/0095). What one does with a service is in
// connectors.spec.ts.
import { expect, test, type Locator, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { job, opensJob, tooSmall } from './page';
import { agent, inCluster, standIn, type StandIn } from './stand-in';
import { brings, COMES } from './stand-in/connectors';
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
        voice: "Your browser's voice", documents: 'Files of a project', map: 'Graphify', pdf: 'PDFium', scans: 'PP-OCRv6', way: 'Cloudflare STUN, Google STUN', keys: 'This computer', safety: 'OSV-Scanner, Betterleaks, Opengrep', kit: 'mise, Go, just, Python, Rust, Task, TypeScript and JavaScript', browser: 'Playwright',
      });
      await expect(job(page, 'code')).toContainText('Our Git, The Git of the press');
      await expect(job(page, 'models')).toContainText('2 accounts');
      await expect(page.getByTestId('jobs').getByText('for all projects'), 'no project is chosen').toHaveCount(0);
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

// Who opens PDF files and who reads scans are two choices (docs/adr/0099), and one tool can do both.
for (const width of [1440, 390]) {
  test(`who reads PDF files and scans is chosen, and what is read stays (${width})`, async ({ page }, info) => {
    company();
    has('dale', 'Dale', 'pdf', { asks: [] });
    const dale = api.of.connectors.all.at(-1);
    dale.gives.push({ ...dale.gives[0], kind: 'scans' });
    for (const [id, name, by, stays] of [['pdf', 'PDF files', 'PDFium', 'reads what is new or has changed'], ['scans', 'Scanned documents', 'PP-OCRv6', 'reads the pages that still wait']]) {
      await open(page, '#/connectors', { width });
      await expect.poll(() => now(page)).toMatchObject({ [id]: by });
      await opensJob(page, id);
      const sheet = side(page, name), who = sheet.getByRole('group', { name: 'Who does it', exact: true });
      await expect(who.getByRole('radio')).toHaveCount(3);
      await expect(who.getByRole('radio', { name: by })).toBeChecked();
      await expect(sheet).toContainText(stays);
      await page.evaluate(() => document.fonts.ready);
      await page.mouse.move(0, 0); // no card is marked because the mouse rests on it
      await page.screenshot({ path: info.outputPath(`${id}-${width}.png`), animations: 'disabled' });
      expect(await paleTexts(page, '[data-testid=connectors]')).toEqual([]);
      expect(await tooSmall(page.getByTestId('connectors'))).toEqual([]);
      expect(await sideways(page)).toBeLessThanOrEqual(0);
      await who.getByRole('radio', { name: 'Dale' }).check();
      await expect.poll(() => now(page)).toMatchObject({ [id]: 'Dale' });
      await who.getByRole('radio', { name: 'Nobody' }).check();
      await expect.poll(() => now(page)).toMatchObject({ [id]: 'Switched off' });
    }
    expect(api.of.connectors.told.map((one: any) => [one.job, one.by])).toEqual([['pdf', 'dale'], ['pdf', 'nobody'], ['scans', 'dale'], ['scans', 'nobody']]);
  });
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

for (const width of [1440, 390]) {
  test(`the way between devices has as many servers as people like, and may have none (${width})`, async ({ page }, info) => {
    has('dale', 'Dale', 'way', { asks: [] });
    await open(page, '#/connectors/job/way', { width });
    await expect.poll(() => now(page)).toMatchObject({ way: 'Cloudflare STUN, Google STUN, Dale' });
    const sheet = side(page, 'Between devices');
    await expect(sheet).toContainText('all of them are asked at once');
    await expect(sheet.getByRole('radio'), 'there is nothing to choose between them').toHaveCount(0);
    for (const name of ['Cloudflare STUN', 'Google STUN', 'Dale']) await expect(sheet.getByRole('link', { name: new RegExp(`^${name}`) })).toBeVisible();
    await expect(sheet.getByRole('link', { name: 'Connect another' })).toHaveAttribute('href', /#\/connectors\/add\/way$/);
    expect(await sideways(page)).toBeLessThanOrEqual(0);
    await page.screenshot({ path: info.outputPath(`way-${width}.png`), animations: 'disabled' });

    for (const one of api.of.connectors.all) for (const g of one.gives) if (g.kind === 'way') g.on = false;
    await open(page, '#/connectors', { width });
    await page.reload();
    await expect.poll(() => now(page)).toMatchObject({ way: 'Switched off' });
  });
}

for (const width of [1440, 390]) {
  test(`this computer keeps the secrets until somebody chooses another safe, and that holds for all projects (${width})`, async ({ page }, info) => {
    company();
    await open(page, '#/connectors/job/keys', { width, asks: '?project=bakery' });
    const sheet = side(page, 'Safe for secrets'), who = sheet.getByRole('group', { name: 'Who does it', exact: true });
    await expect.poll(() => now(page)).toMatchObject({ keys: 'This computer' });
    await expect(sheet.getByRole('link', { name: 'Connect one' })).toBeVisible();
    await expect(who, 'nothing else is there to choose').toHaveCount(0);

    has('dale', 'Dale', 'keys');
    await page.reload();
    await expect(who.getByRole('radio', { name: 'This computer' })).toBeChecked();
    await expect(job(page, 'keys')).toContainText('for all projects');
    await who.getByRole('radio', { name: 'Dale' }).check();
    await expect.poll(() => now(page)).toMatchObject({ keys: 'Dale' });
    expect(api.of.connectors.told.at(-1)).toMatchObject({ by: 'dale', project: '' });
    expect(await sideways(page)).toBeLessThanOrEqual(0);
    await page.screenshot({ path: info.outputPath(`keys-${width}.png`), animations: 'disabled' });

    api.of.connectors.says.keys = { why: 'Dale is switched off. No new secret is kept until it works again or you choose another one.' };
    await page.reload();
    await expect(sheet).toContainText('Dale is switched off.');
    await who.getByRole('radio', { name: 'This computer' }).check();
    await expect.poll(() => now(page)).toMatchObject({ keys: 'This computer' });

    Object.assign(api.of.connectors, { says: { keys: { at_start: true } }, does: { keys: { '': 'dale' } } });
    await page.reload();
    await expect(sheet).toContainText('The start of this Agenity names Dale. It is changed there.');
    await expect(sheet.getByRole('radio')).toHaveCount(0);
  });
}

// A job that several tools do together has one choice for each part of it (docs/adr/0101).
for (const width of [1440, 390]) {
  for (const theme of ['light', 'dark']) {
    test(`who looks for what is not safe is chosen for each part (${width}, ${theme})`, async ({ page }, info) => {
      company();
      has('dale', 'Dale', 'safety', { asks: [] });
      api.of.connectors.all.at(-1).gives[0].part = 'secret';
      await open(page, '#/connectors', { theme, width });
      await opensJob(page, 'safety');
      const sheet = side(page, 'Security checks'), looks = (what: string) => sheet.getByRole('group', { name: `Who looks for ${what}`, exact: true });
      await expect(sheet.getByRole('group')).toHaveCount(3);
      for (const [what, name, n] of [['known vulnerabilities', 'OSV-Scanner', 2], ['secrets', 'Betterleaks', 3], ['insecure code', 'Opengrep', 2]] as const) {
        await expect(looks(what).getByRole('radio')).toHaveCount(n);
        await expect(looks(what).getByRole('radio', { name })).toBeChecked();
      }
      await page.evaluate(() => document.fonts.ready);
      await page.screenshot({ path: info.outputPath(`safety-${width}-${theme}.png`), animations: 'disabled' });
      expect(await paleTexts(page, '[data-testid=connectors]')).toEqual([]);
      expect(await tooSmall(page.getByTestId('connectors'))).toEqual([]);
      expect(await sideways(page)).toBeLessThanOrEqual(0);
      // With the keyboard alone, and the other parts stay as they are.
      await looks('secrets').getByRole('radio', { name: 'Betterleaks' }).focus();
      await page.keyboard.press('ArrowDown');
      await expect.poll(() => now(page)).toMatchObject({ safety: 'OSV-Scanner, Dale, Opengrep' });
      await looks('insecure code').getByRole('radio', { name: 'Nobody' }).check();
      await expect.poll(() => now(page)).toMatchObject({ safety: 'OSV-Scanner, Dale' });
      await expect(looks('known vulnerabilities').getByRole('radio', { name: 'OSV-Scanner' })).toBeChecked();
      expect(api.of.connectors.told).toEqual([{ job: 'safety', part: 'secret', by: 'dale', project: '' }, { job: 'safety', part: 'code', by: 'nobody', project: '' }]);
    });
  }
}

test('one part of a job is off for one project, and its tool for that part alone', async ({ page }) => {
  company();
  await open(page, '#/connectors/job/safety', { asks: '?project=bakery' });
  const sheet = side(page, 'Security checks'), code = sheet.getByRole('group', { name: 'Who looks for insecure code in bakery', exact: true });
  await expect(code.getByRole('radio', { name: 'As in all projects Opengrep' })).toBeChecked();
  await expect(job(page, 'safety')).toContainText('for all projects');
  await code.getByRole('radio', { name: 'Nobody' }).check();
  await expect.poll(() => now(page)).toMatchObject({ safety: 'OSV-Scanner, Betterleaks' });
  await expect(job(page, 'safety')).not.toContainText('for all projects');
  await open(page, '#/connectors/job/safety');
  await expect.poll(() => now(page)).toMatchObject({ safety: 'OSV-Scanner, Betterleaks, Opengrep' });
  await expect(sheet).toContainText('Chosen apart for bakery.');
  // Without any tool it is a job that nobody has set up, and no error.
  const is = api.of.connectors;
  is.all = is.all.filter((c: any) => !c.gives.some((g: any) => g.kind === 'safety'));
  is.does = Object.fromEntries(['library', 'secret', 'code'].map((part) => [`safety/${part}`, { '': '' }]));
  await page.reload();
  await expect(notYet(page).filter({ hasText: 'Security checks' })).toHaveCount(1);
  await expect(sheet.getByRole('link', { name: 'Connect one' })).toBeVisible();
  await expect(sheet.getByRole('radio')).toHaveCount(0);
});

// How a project is built and tested: what one connector alone knows is on or off, and nobody has to choose (docs/adr/0103).
for (const width of [1440, 390]) {
  for (const theme of ['light', 'dark']) {
    test(`each language is on until somebody switches it off (${width}, ${theme})`, async ({ page }, info) => {
      company();
      await open(page, '#/connectors', { theme, width });
      await opensJob(page, 'kit');
      const sheet = side(page, 'Build and test'), all = sheet.getByRole('group', { name: 'Used in all projects', exact: true });
      await expect(all.getByRole('checkbox')).toHaveCount(7);
      await expect(all.getByRole('checkbox', { checked: true })).toHaveCount(7);
      await expect(sheet.getByRole('radio')).toHaveCount(0);
      await expect(all.getByRole('checkbox', { name: 'mise' })).toHaveAccessibleName('mise Runs the commands of each project');
      await page.evaluate(() => document.fonts.ready);
      await page.screenshot({ path: info.outputPath(`languages-${width}-${theme}.png`), animations: 'disabled' });
      expect(await paleTexts(page, '[data-testid=connectors]')).toEqual([]);
      expect(await tooSmall(page.getByTestId('connectors'))).toEqual([]);
      expect(await sideways(page)).toBeLessThanOrEqual(0);
      // With the keyboard alone, there and back, and the others stay as they are.
      await all.getByRole('checkbox', { name: 'Rust' }).focus();
      await page.keyboard.press('Space');
      await expect.poll(() => now(page)).toMatchObject({ kit: 'mise, Go, just, Python, Task, TypeScript and JavaScript' });
      await expect(all.getByRole('checkbox', { name: 'Rust' })).not.toBeChecked();
      await page.keyboard.press('Space');
      await expect.poll(() => now(page)).toMatchObject({ kit: 'mise, Go, just, Python, Rust, Task, TypeScript and JavaScript' });
      expect(api.of.connectors.told).toEqual([{ job: 'kit', part: 'rust', by: 'nobody', project: '' }, { job: 'kit', part: 'rust', by: '', project: '' }]);
    });
  }
}

test('a language is off for one project, or on for that one alone', async ({ page }) => {
  company();
  await open(page, '#/connectors/job/kit', { asks: '?project=bakery' });
  const sheet = side(page, 'Build and test'), its = sheet.getByRole('group', { name: 'Used in bakery', exact: true }), python = its.getByRole('checkbox', { name: 'Python' });
  await expect(python).toHaveAccessibleName('Python As in all projects');
  await expect(job(page, 'kit')).toContainText('for all projects');
  await python.click();
  await expect(python).not.toBeChecked();
  await expect(python).toHaveAccessibleName('Python');
  await expect(job(page, 'kit')).not.toContainText('for all projects');
  expect(api.of.connectors.told.at(-1)).toEqual({ job: 'kit', part: 'python', by: 'nobody', project: 'bakery' });
  await open(page, '#/connectors/job/kit');
  const all = sheet.getByRole('group', { name: 'Used in all projects', exact: true });
  await expect(all.getByRole('checkbox', { name: 'Python' }), 'every other project goes on as before').toBeChecked();
  await expect(all.getByRole('checkbox', { name: 'Python' })).toHaveAccessibleName('Python Chosen apart for bakery.');
  // The other way round: off for all, and on for one.
  await all.getByRole('checkbox', { name: 'Go', exact: true }).click();
  await expect.poll(() => api.of.connectors.told.at(-1)).toEqual({ job: 'kit', part: 'go', by: 'nobody', project: '' });
  await open(page, '#/connectors/job/kit', { asks: '?project=bakery' });
  const go = its.getByRole('checkbox', { name: /^Go/ });
  await expect(go).not.toBeChecked();
  await go.click();
  await expect(go).toBeChecked();
  expect(api.of.connectors.told.at(-1)).toEqual({ job: 'kit', part: 'go', by: 'language-go', project: 'bakery' });
});

test('a language that somebody added is one more line, and two that know the same one are a choice', async ({ page }) => {
  company();
  for (const [id, name, part] of [['dale', 'Dale', 'dalish'], ['hills', 'Hills', 'go']]) {
    has(id, name, 'kit', { asks: [] });
    api.of.connectors.all.at(-1).gives[0].part = part;
  }
  api.of.connectors.more = { kit: [{ id: 'dalish', name: 'Dalish', now: { '': 'dale' } }] };
  await open(page, '#/connectors/job/kit');
  const sheet = side(page, 'Build and test'), go = sheet.getByRole('group', { name: 'Who knows Go', exact: true });
  await expect(sheet.getByRole('group', { name: 'Used in all projects', exact: true }).getByRole('checkbox', { name: 'Dalish' })).toBeChecked();
  await expect(go.getByRole('radio')).toHaveCount(3);
  await expect(go.getByRole('radio', { name: 'Go', exact: true }), 'the one of Agenity goes first until somebody chooses').toBeChecked();
  await go.getByRole('radio', { name: 'Hills' }).check();
  await expect.poll(() => api.of.connectors.told.at(-1)).toEqual({ job: 'kit', part: 'go', by: 'hills', project: '' });
  await expect(job(page, 'kit').locator('p b')).toContainText('Hills');
  // Without any it is a job that nobody has set up, and no error.
  const is = api.of.connectors;
  is.all = is.all.filter((c: any) => !c.gives.some((g: any) => g.kind === 'kit'));
  is.more = {};
  is.does = Object.fromEntries(['commands', 'go', 'python', 'rust', 'web', 'just', 'task'].map((part) => [`kit/${part}`, { '': '' }]));
  await page.reload();
  await expect(notYet(page).filter({ hasText: 'Build and test' })).toHaveCount(1);
  await expect(sheet.getByRole('link', { name: 'Connect one' })).toBeVisible();
  await expect(sheet.getByRole('checkbox')).toHaveCount(0);
});

test('the program for a step is chosen under Released to, for all projects and for one', async ({ page }) => {
  company();
  has('dale', 'Dale', 'release', { asks: [] });
  api.of.connectors.all.at(-1).gives[0].part = 'helm';
  await open(page, '#/connectors/job/release');
  const sheet = side(page, 'Released to'), helm = sheet.getByRole('group', { name: 'Who brings helm', exact: true });
  await expect(sheet.getByRole('group', { name: 'Who brings crane', exact: true }).getByRole('radio')).toHaveCount(2);
  await expect(helm.getByRole('radio', { name: 'Helm' })).toBeChecked();
  await helm.getByRole('radio', { name: 'Dale' }).check();
  await expect.poll(() => api.of.connectors.told.at(-1)).toMatchObject({ job: 'release', part: 'helm', by: 'dale', project: '' });
  await expect(job(page, 'release').locator('p b'), 'the line says where the work goes').toHaveText('Each project has its own');

  await open(page, '#/connectors/job/release', { asks: '?project=bakery' });
  const here = sheet.getByRole('group', { name: 'Who brings helm in bakery', exact: true });
  await expect(here.getByRole('radio', { name: 'As in all projects Dale' })).toBeChecked();
  await expect(sheet.getByRole('link', { name: 'Set it at the pipeline' })).toBeVisible();
  await here.getByRole('radio', { name: 'Nobody' }).check();
  await expect(here.getByRole('radio', { name: 'Nobody' })).toBeChecked();
  await expect(job(page, 'release').locator('p b')).toHaveText('the shop');
  await open(page, '#/connectors/job/release');
  await expect(sheet).toContainText('Chosen apart for bakery.');

  // Without any program the job is as it was: each project says where its work goes.
  const is = api.of.connectors;
  is.all = is.all.filter((c: any) => !c.gives.some((g: any) => g.kind === 'release'));
  await page.reload();
  await expect(sheet.getByRole('link', { name: 'bakery' })).toBeVisible();
  await expect(sheet.getByRole('radio')).toHaveCount(0);
});

// What starts the containers of agents on the computer of Agenity (docs/adr/0105). It is the same for every project, and holds from the next start on.
for (const width of [1440, 390]) {
  for (const theme of ['light', 'dark']) {
    test(`a person chooses what starts the agents on this computer (${width}, ${theme})`, async ({ page }, info) => {
      company();
      const is = api.of.connectors;
      is.starts.can[1].missing = undefined;
      is.starts.can.push({ id: 'dale', name: 'Dale', missing: 'Dale does not answer. Start it, and start Agenity again' });
      await open(page, '#/connectors', { theme, width });
      await opensJob(page, 'place');
      const sheet = side(page, 'Agents run on'), who = sheet.getByRole('group', { name: 'What starts them on this computer', exact: true });
      await expect(who.getByRole('radio')).toHaveCount(4);
      await expect(who.getByRole('radio', { name: 'The first that can podman' })).toBeChecked();
      await expect(who.getByRole('radio', { name: 'Dale Dale does not answer.' })).toBeEnabled();
      await expect(sheet.getByRole('link', { name: /podman/ })).toContainText('starts your agents on this computer');
      await expect(sheet.getByRole('link', { name: /Kubernetes/ })).toContainText('not for where this Agenity runs');
      await expect(sheet).not.toContainText('From the next start');
      await who.scrollIntoViewIfNeeded();
      await page.evaluate(() => document.fonts.ready);
      await page.screenshot({ path: info.outputPath(`starts-${width}-${theme}.png`), animations: 'disabled' });
      expect(await paleTexts(page, '[data-testid=connectors]')).toEqual([]);
      expect(await tooSmall(page.getByTestId('connectors'))).toEqual([]);
      expect(await sideways(page)).toBeLessThanOrEqual(0);
      // With the keyboard alone.
      await who.getByRole('radio', { name: 'podman', exact: true }).focus();
      await page.keyboard.press('ArrowDown');
      await expect(who.getByRole('radio', { name: 'Docker' })).toBeChecked();
      await expect(sheet.getByText('From the next start of Agenity on, Docker does it.')).toBeVisible();
      await who.getByRole('radio', { name: 'The first that can' }).check();
      await expect(sheet.getByText('From the next start')).toHaveCount(0);
      expect(is.told).toEqual([{ job: 'place', by: 'docker', project: '' }, { job: 'place', by: '', project: '' }]);
    });
  }
}

test('what starts the agents is the same for every project, and the sheet says when nothing does', async ({ page }) => {
  company();
  const is = api.of.connectors;
  is.starts = { by: '', chosen: 'gone', can: [{ id: 'podman', name: 'podman', off: true }], idle: [] };
  await open(page, '#/connectors/job/place', { asks: '?project=bakery' });
  const sheet = side(page, 'Agents run on'), who = sheet.getByRole('group', { name: 'What starts them on this computer', exact: true });
  await expect(sheet).toContainText('What was chosen for it is not there any more.');
  await expect(who.getByRole('radio', { checked: true })).toHaveCount(0);
  await expect(who.getByRole('radio', { name: 'podman' })).toBeDisabled();
  await who.getByRole('radio', { name: 'The first that can' }).check();
  await expect.poll(() => is.told).toEqual([{ job: 'place', by: '', project: '' }]);

  // In a cluster there is nothing to choose, and with one connector alone neither.
  is.starts = { by: '', chosen: '', can: [], idle: ['podman', 'docker'] };
  await page.reload();
  await expect(sheet.getByRole('link', { name: /Docker/ })).toContainText('not for where this Agenity runs');
  await expect(who).toHaveCount(0);
});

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

// Whose browser the tests drive (docs/adr/0104): one tool for all projects, and a project can go without it.
for (const width of [1440, 390]) {
  for (const theme of ['light', 'dark']) {
    test(`who has the browser for tests is chosen once for all projects (${width}, ${theme})`, async ({ page }, info) => {
      company();
      has('dale', 'Dale', 'browser', { asks: [] });
      await open(page, '#/connectors', { theme, width });
      await expect.poll(() => now(page)).toMatchObject({ browser: 'Playwright' });
      await opensJob(page, 'browser');
      const sheet = side(page, 'Browser for tests'), who = sheet.getByRole('group', { name: 'Who does it', exact: true });
      await expect(who.getByRole('radio')).toHaveCount(3);
      await expect(who.getByRole('radio', { name: 'Playwright' })).toBeChecked();
      await expect(sheet).toContainText('The browsers that are here stay.');
      await expect(sheet.getByRole('link', { name: 'Connect another' })).toHaveAttribute('href', /#\/connectors\/add\/browser$/);
      await page.evaluate(() => document.fonts.ready);
      await page.mouse.move(0, 0); // no card is marked because the mouse rests on it
      await page.screenshot({ path: info.outputPath(`browser-${width}-${theme}.png`), animations: 'disabled' });
      expect(await paleTexts(page, '[data-testid=connectors]')).toEqual([]);
      expect(await tooSmall(page.getByTestId('connectors'))).toEqual([]);
      expect(await sideways(page)).toBeLessThanOrEqual(0);
      await who.getByRole('radio', { name: 'Dale' }).check();
      await expect.poll(() => now(page)).toMatchObject({ browser: 'Dale' });

      await open(page, '#/connectors/job/browser', { theme, width, asks: '?project=bakery' });
      const here = side(page, 'Browser for tests').getByRole('group', { name: 'Who does it in bakery', exact: true });
      await expect(here.getByRole('radio')).toHaveCount(2);
      await expect(here.getByRole('radio', { name: 'As in all projects Dale' })).toBeChecked();
      await expect(side(page, 'Browser for tests')).toContainText('A project can only go without it.');
      // With the keyboard alone.
      await here.getByRole('radio', { name: 'As in all projects' }).focus();
      await page.keyboard.press('ArrowDown');
      await expect.poll(() => now(page)).toMatchObject({ browser: 'Switched off' });
      expect(api.of.connectors.told.map((one: any) => [one.by, one.project])).toEqual([['dale', ''], ['nobody', 'bakery']]);
    });
  }
}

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

// The search by meaning (docs/adr/0100): a store and a model in one sheet, and one store for all projects.
const meaning = (page: Page) => side(page, 'Search by meaning'), model = (page: Page) => meaning(page).getByRole('region', { name: 'The model for it' });
/** A store that somebody has connected. What it is called, and which there are, the file says. */
function keepsMeaning(by = 'pgvector') {
  api.vault.push({ id: `k-${by}`, label: 'The one of the hall', provider: by });
  api.of.connectors.does.meaning = { '': by };
}

test('nobody searches by meaning until a store is connected', async ({ page }) => {
  company();
  await open(page);
  await expect(notYet(page).filter({ hasText: 'Search by meaning' })).toHaveCount(1);
  await expect(notYet(page).filter({ hasText: 'Copy of the relations' })).toHaveCount(1);
  await opensJob(page, 'meaning');
  await expect(meaning(page)).toContainText('Without it the words alone are compared.');
  await expect(meaning(page).getByRole('radio')).toHaveCount(0);
  await expect(model(page), 'no store, so no model').toHaveCount(0);
  await meaning(page).getByRole('link', { name: 'Connect one' }).click();
  await expect(page.getByTestId('connectors').getByRole('link', { name: /PostgreSQL with pgvector/ })).toBeVisible();
  await expect(page.getByTestId('connectors').getByRole('link', { name: /Neo4j/ }), 'that is for another job').toHaveCount(0);
});

for (const width of [1440, 390]) {
  for (const theme of ['light', 'dark']) {
    test(`who searches by meaning is chosen, with the model for it (${width}, ${theme})`, async ({ page }, info) => {
      company();
      keepsMeaning();
      has('dale', 'Dale', 'meaning', { asks: [] });
      has('ear', 'Ear', 'meaning-model', { asks: [] });
      await open(page, '#/connectors', { theme, width });
      await expect.poll(() => now(page)).toMatchObject({ meaning: 'PostgreSQL with pgvector' });
      await expect(job(page, 'meaning-model'), 'it has no line of its own').toHaveCount(0);
      await opensJob(page, 'meaning');
      const who = meaning(page).getByRole('group', { name: 'Who does it', exact: true }), says = model(page).getByRole('group', { name: 'Who says what a text means' });
      await expect(who.getByRole('radio')).toHaveCount(3);
      await expect(who.getByRole('radio', { name: 'PostgreSQL with pgvector' })).toBeChecked();
      await expect(says.getByRole('radio', { name: 'Blink Multilingual' })).toBeChecked();
      await expect(says.getByRole('radio', { name: 'Nobody' }), 'a store needs one').toHaveCount(0);
      await expect(model(page).getByRole('link', { name: 'Connect another: The model for it' })).toHaveAttribute('href', /#\/connectors\/add\/meaning-model$/);
      await page.evaluate(() => document.fonts.ready);
      await page.screenshot({ path: info.outputPath(`meaning-${width}-${theme}.png`), animations: 'disabled' });
      expect(await paleTexts(page, '[data-testid=connectors]')).toEqual([]);
      expect(await tooSmall(page.getByTestId('connectors'), 'button, a, select, summary, input')).toEqual([]);
      expect(await sideways(page)).toBeLessThanOrEqual(0);
      // With the keyboard alone.
      await says.getByRole('radio', { name: 'Blink Multilingual' }).focus();
      await page.keyboard.press('ArrowDown');
      await expect(says.getByRole('radio', { name: 'Ear' })).toBeChecked();
      await who.getByRole('radio', { name: 'Dale' }).check();
      await expect.poll(() => now(page)).toMatchObject({ meaning: 'Dale' });
      await who.getByRole('radio', { name: 'Nobody' }).check();
      await expect.poll(() => now(page)).toMatchObject({ meaning: 'Switched off' });
      await expect(model(page)).toHaveCount(0);
      expect(api.of.connectors.told).toEqual([{ job: 'meaning-model', by: 'ear', project: '' }, { job: 'meaning', by: 'dale', project: '' }, { job: 'meaning', by: 'nobody', project: '' }]);
    });
  }
}

test('a project can only go without the search by meaning, and comes back to the one of all', async ({ page }, info) => {
  company();
  keepsMeaning();
  has('dale', 'Dale', 'meaning', { asks: [] });
  await open(page, '#/connectors/job/meaning', { asks: '?project=bakery' });
  const who = meaning(page).getByRole('group', { name: 'Who does it in bakery', exact: true });
  await expect(who.getByRole('radio')).toHaveCount(2);
  await expect(who.getByRole('radio', { name: 'As in all projects PostgreSQL with pgvector' })).toBeChecked();
  await expect(meaning(page)).toContainText('A project can only go without it.');
  await expect(model(page), 'it is the same for all').toHaveCount(0);
  await who.getByRole('radio', { name: 'Nobody' }).check();
  await expect.poll(() => now(page)).toMatchObject({ meaning: 'Switched off' });
  await page.screenshot({ path: info.outputPath('meaning-of-a-project.png') });
  await open(page, '#/connectors/job/meaning');
  await expect.poll(() => now(page)).toMatchObject({ meaning: 'PostgreSQL with pgvector' });
  await expect(meaning(page)).toContainText('Chosen apart for bakery.');
  await open(page, '#/connectors/job/meaning', { asks: '?project=bakery' });
  await who.getByRole('radio', { name: 'As in all projects' }).check();
  await expect.poll(() => now(page)).toMatchObject({ meaning: 'PostgreSQL with pgvector' });
  expect(api.of.connectors.told.map((one: any) => [one.by, one.project])).toEqual([['nobody', 'bakery'], ['', 'bakery']]);
});

test('a store that the installation has set cannot be typed over, and one that is silent says so', async ({ page }) => {
  company();
  const is = api.of.connectors, its = is.all.find((c: any) => c.id === 'pgvector');
  Object.assign(its, { ready: true, set: true, given: true });
  its.values = { address: 'postgres://agenity@db.hall.example:5432/memory' };
  is.does.meaning = { '': 'pgvector' };
  is.says.meaning = { why: 'PostgreSQL with pgvector does not answer.' };
  await open(page, '#/connectors/job/meaning');
  await expect(job(page, 'meaning')).toContainText('PostgreSQL with pgvector does not answer.');
  await meaning(page).getByRole('link', { name: /PostgreSQL with pgvector/ }).click();
  const sheet = side(page, 'PostgreSQL with pgvector');
  await expect(sheet).toContainText('Your installation has set it. It cannot be changed here.');
  await expect(sheet.getByText('address = postgres://agenity@db.hall.example:5432/memory')).toHaveCount(1);
  await expect(sheet.getByRole('textbox')).toHaveCount(0);
  await expect(sheet.getByRole('button', { name: 'Connect', exact: true })).toHaveCount(0);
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
  Object.assign(api.of.connectors.does, { meaning: { '': 'pgvector' }, relations: { '': 'neo4j' } });
  await open(page);
  await expect.poll(() => now(page)).toMatchObject({ meaning: 'PostgreSQL with pgvector', relations: 'Neo4j', models: 'Anthropic, OpenRouter', documents: 'Gill, Hill', tools: 'Lake', events: 'Moor', agents: 'Pike', release: 'Each project has its own' });
  await expect(page.getByTestId('jobs').getByRole('listitem')).toHaveCount(COMES.jobs.filter((one: any) => !one.of).length);
  await expect(page.getByTestId('not-yet'), 'each job is set up').toHaveCount(0);
  await page.evaluate(() => document.fonts.ready);
  // In each size nothing is scrolled, not even the empty edge below the last line.
  const oneScreen = async (last: Locator) => {
    for (const size of [{ width: 1440, height: 900 }, { width: 1410, height: 915 }]) {
      await page.setViewportSize(size);
      await expect(last).toBeInViewport({ ratio: 1 });
      expect(await page.evaluate(() => [...document.querySelectorAll('#content, #content *')].filter((e) => /auto|scroll/.test(getComputedStyle(e).overflowY) && e.scrollHeight > e.clientHeight + 1).map((e) => `${e.className} ${e.scrollHeight - e.clientHeight}`)), `nothing is scrolled at ${size.width}`).toEqual([]);
    }
  };
  await page.screenshot({ path: info.outputPath('one-screen.png') });
  const rows = await page.getByTestId('jobs').getByRole('listitem').evaluateAll((all) => all.map((e) => e.getBoundingClientRect().height));
  expect(Math.max(...rows), 'one row each').toBeLessThanOrEqual(48);
  await oneScreen(job(page, 'browser'));
  // And with one that nobody has set up yet, which stands in the line at the end.
  api.of.connectors.all.splice(api.of.connectors.all.findIndex((one: any) => one.id === 'pike'), 1);
  await page.reload();
  await expect(page.getByTestId('not-yet')).toHaveText(/Agents of others$/);
  await oneScreen(page.getByTestId('not-yet'));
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
