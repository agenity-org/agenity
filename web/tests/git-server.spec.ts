// The Git server that runs beside Agenity (docs/adr/0106): which one it is, that nobody has to be one, and what the first start says without one. Of a
// made-up server nobody knows more than its name.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { job, opensJob, tooSmall } from './page';
import { agent, standIn, type StandIn } from './stand-in';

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

async function open(page: Page, where = '#/connectors', { theme = 'light', width = 1440, asks = '' } = {}) {
  await page.setViewportSize({ width, height: width === 390 ? 844 : 900 });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${asks}${where}`);
}
const sheetOf = (page: Page) => page.getByRole('complementary', { name: 'Code' }).or(page.getByRole('dialog', { name: 'Code' }));
const choiceIn = (page: Page) => sheetOf(page).getByRole('group', { name: 'The built-in Git server', exact: true });
const sideways = (page: Page) => page.evaluate(() => { const p = document.querySelector('.page')!; return Math.max(p.scrollWidth - p.clientWidth, document.documentElement.scrollWidth - innerWidth); });

/** A shop that has projects at the built-in server and an account at one of its own. */
function shop() {
  api.git = 'http://127.0.0.1:23480';
  api.sessions = [agent('lead', { team: 'bakery', repo_url: `${api.git}/agenity/bakery` })];
  api.providers = [{ id: 'g1', kind: 'gitlab', repo_url: 'https://code.example.org', login: 'ada', display_name: 'The Git of the press' }];
}

for (const width of [1440, 390]) {
  for (const theme of ['light', 'dark']) {
    test(`a person takes the built-in Git server away, and back (${width}, ${theme})`, async ({ page }, info) => {
      shop();
      const is = api.of.connectors;
      await open(page, '#/connectors', { theme, width });
      await opensJob(page, 'code');
      const sheet = sheetOf(page), who = choiceIn(page);
      await expect(who.getByRole('radio')).toHaveCount(2); // with one alone there is no first among others
      await expect(who.getByRole('radio', { name: 'Gitea' })).toBeChecked();
      await expect(sheet).not.toContainText('From the next start');
      // With the keyboard alone.
      await who.getByRole('radio', { name: 'Gitea' }).focus();
      await page.keyboard.press('ArrowDown');
      await expect(who.getByRole('radio', { name: /^Nobody/ })).toBeChecked();
      await expect(sheet.getByRole('status').filter({ hasText: 'From the next start of Agenity on, no Git server runs beside it.' })).toContainText('Nothing of them is deleted');
      await who.scrollIntoViewIfNeeded();
      await page.evaluate(() => document.fonts.ready);
      await page.screenshot({ path: info.outputPath(`git-server-${width}-${theme}.png`), animations: 'disabled' });
      expect(await paleTexts(page, '[data-testid=connectors]')).toEqual([]);
      expect(await tooSmall(page.getByTestId('connectors'))).toEqual([]);
      expect(await sideways(page)).toBeLessThanOrEqual(0);
      await who.getByRole('radio', { name: 'Gitea' }).check();
      await expect(sheet.getByText('From the next start')).toHaveCount(0);
      expect(is.told).toEqual([{ job: 'git-server', by: 'nobody', project: '' }, { job: 'git-server', by: '', project: '' }]);
    });
  }
}

test('of several one is chosen, the same for every project', async ({ page }) => {
  shop();
  const is = api.of.connectors;
  is.gitServer.can.push({ id: 'orchard', name: 'Orchard' }, { id: 'dry-well', name: 'Dry Well', missing: 'it cannot run where this Agenity runs' });
  await open(page, '#/connectors/job/code', { asks: '?project=bakery' });
  const who = choiceIn(page);
  await expect(who.getByRole('radio')).toHaveCount(5);
  await expect(who.getByRole('radio', { name: 'The first that can Gitea' })).toBeChecked();
  await expect(who).toContainText('it cannot run where this Agenity runs');
  await who.getByRole('radio', { name: 'Orchard' }).check();
  await expect.poll(() => is.told).toEqual([{ job: 'git-server', by: 'orchard', project: '' }]);
  await expect(who.getByRole('radio', { name: 'Orchard' })).toBeChecked();
});

test('what was chosen and is gone is said, and without any the line says so', async ({ page }) => {
  shop();
  const is = api.of.connectors;
  is.gitServer = { by: '', chosen: 'gone', can: [{ id: 'gitea', name: 'Gitea' }], idle: [] };
  await open(page, '#/connectors/job/code');
  await expect(sheetOf(page)).toContainText('What was chosen for it is not there any more.');
  await expect(choiceIn(page).getByRole('radio', { checked: true })).toHaveCount(0);

  is.gitServer = { by: '', chosen: '', can: [], idle: [] };
  api.builtin = false;
  await page.reload();
  await expect(sheetOf(page)).toContainText('No Git server runs beside this Agenity. Every project is at one that you connect.');
  await expect(choiceIn(page)).toHaveCount(0);
  await expect(job(page, 'code')).toContainText('The Git of the press');
});

test('who may change nothing here sees which one it is', async ({ page }) => {
  shop();
  Object.assign(api.of.connectors, { change: false, keeps: false });
  await open(page, '#/connectors/job/code');
  for (const one of await choiceIn(page).getByRole('radio').all()) await expect(one).toBeDisabled();
});

for (const width of [1440, 390]) {
  test(`without a Git server the first start asks for the one of the person (${width})`, async ({ page }, info) => {
    Object.assign(api, { isNew: true, builtin: false, providers: [] });
    await open(page, '#/', { width });
    const steps = page.getByTestId('setup'), code = steps.getByRole('button', { name: /^Git accounts/ });
    await expect(steps).toBeVisible();
    if ((await code.getAttribute('aria-expanded')) !== 'true') await code.click();
    await expect(steps.getByText('No Git server runs beside this Agenity. Connect the one that you use.')).toBeVisible();
    await expect(steps.getByRole('group').getByRole('button', { name: 'GitLab' })).toBeVisible();
    await page.screenshot({ path: info.outputPath(`first-start-${width}.png`), animations: 'disabled' });
    expect(await paleTexts(page, '[data-testid=setup]')).toEqual([]);
  });
}

test('with one the first start says nothing of it', async ({ page }) => {
  Object.assign(api, { isNew: true, builtin: true, providers: [] });
  await open(page, '#/');
  await expect(page.getByTestId('setup')).toBeVisible();
  await expect(page.getByText('No Git server runs beside this Agenity')).toHaveCount(0);
});
