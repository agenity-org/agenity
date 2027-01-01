// Places: one line for each part of the work, where it is now, and what else can be chosen (docs/adr/0082).
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { tooSmall } from './page';
import { agent, inCluster, standIn, type StandIn } from './stand-in';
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
async function open(page: Page, where = '#/places', { theme = 'light', width = 1440, asks = '' } = {}) {
  await page.setViewportSize({ width, height: width === 390 ? 844 : 900 });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${asks}${where}`);
}
const line = (page: Page, part: string) => page.getByTestId('where').locator(`li[data-part="${part}"]`);
/** What each line says: where its part is now. */
const now = (page: Page) => page.getByTestId('where').locator('li[data-part]').evaluateAll((all) => Object.fromEntries(all.map((e) => [(e as HTMLElement).dataset.part, e.querySelector('.now b')!.textContent])));
const choices = (page: Page, part: string) => line(page, part).locator('.else a').evaluateAll((all) => all.map((e) => [e.textContent!.trim(), e.getAttribute('href')!.replace(/^.*(?=\?)/, '')]));
const opener = (page: Page, part: string) => line(page, part).locator('h2 button');

for (const width of [1440, 390]) {
  for (const theme of ['light', 'dark']) {
    test(`each part says where it is and what else there is (${width}, ${theme})`, async ({ page }, info) => {
      company();
      await open(page, '#/places', { theme, width });
      await expect.poll(() => now(page)).toEqual({
        git: 'Our Git', agents: 'This installation and Our cluster', checks: 'The cluster in the hall', tests: 'The cluster in the hall', release: 'Each project has its own',
        models: 'Claude subscription (2)', voice: "Your browser's voice", clusters: 'The cluster in the hall and The cluster in the yard',
      });
      expect(await choices(page, 'git')).toEqual([['The built-in Git server', '#/connectors'], ['The Git of the press', '#/connectors'], ['Connect another one', '#/connectors']]);
      expect(await choices(page, 'agents')).toEqual([['Kubernetes', '#/places/all/agents']]);
      await expect(line(page, 'agents')).toContainText('not ready yet');
      expect(await choices(page, 'checks')).toEqual([['The computer of Agenity', '#/places/all/checks'], ['The cluster in the yard', '#/places/all/checks'], ['Connect a cluster', '#/places/all/clusters']]);
      expect(await choices(page, 'tests')).toEqual([['It goes with builds and checks', '#/places/all/checks']]);
      expect(await choices(page, 'release')).toEqual([['bakery', '?project=bakery#/board/pipeline'], ['zither', '?project=zither#/board/pipeline']]);
      expect(await choices(page, 'models')).toEqual([['Connect another one', '#/me/subscriptions']]);
      expect((await choices(page, 'voice')).map(([name]) => name)).toEqual(['Natural voice', 'This device', 'Natural voice on a rented card', '2 more']);
      expect(await paleTexts(page, '[data-testid=where]')).toEqual([]);
      expect(await page.evaluate(() => document.querySelector('.page')!.scrollWidth - document.querySelector('.page')!.clientWidth)).toBeLessThanOrEqual(0);
      expect(await tooSmall(page.getByTestId('where'))).toEqual([]);
      if (width === 1440) expect((await page.getByTestId('where').boundingBox())!.height, 'all of it stands on one screen').toBeLessThan(760);
      await page.screenshot({ path: info.outputPath(`places-${width}-${theme}.png`), fullPage: true });

      // What is set on this page opens in its line, and the line says at once what has changed.
      await opener(page, 'checks').click();
      const checks = page.getByRole('region', { name: 'Builds and checks', exact: true });
      await checks.getByRole('radio', { name: /The cluster in the yard/ }).check();
      await expect.poll(() => now(page)).toMatchObject({ checks: 'The cluster in the yard', tests: 'The cluster in the yard' });
      expect(await page.evaluate(() => document.querySelector('.page')!.scrollWidth - document.querySelector('.page')!.clientWidth)).toBeLessThanOrEqual(0);
      await page.screenshot({ path: info.outputPath(`places-open-${width}-${theme}.png`) });
      await line(page, 'checks').getByRole('link', { name: 'Connect a cluster' }).click();
      await expect(page).toHaveURL(/#\/places\/all\/clusters$/);
      await expect(checks).toBeHidden();
      await expect(page.getByRole('region', { name: 'Your clusters', exact: true }).getByRole('button', { name: 'Get the command' })).toBeVisible();
    });
  }
}

test('with a project chosen its code and its release stand there', async ({ page }) => {
  company();
  await open(page, '#/places', { asks: '?project=bakery' });
  await expect.poll(() => now(page)).toMatchObject({ git: 'Our Git', release: 'the shop' });
  await expect(page.getByTestId('where')).not.toContainText('zither');
  await line(page, 'release').getByRole('link', { name: 'Set it at the pipeline' }).click();
  await expect(page).toHaveURL(/project=bakery#\/board\/pipeline$/);
  await expect(page.getByTestId('pipeline')).toBeVisible();
});

test('what is not there says so', async ({ page }) => {
  api.sessions = [agent('lead', { team: 'bakery', repo_url: REPO })];
  api.board = { server: 'Our Git', steps: ['wishes', 'ready', 'work', 'merged', 'proven'], cards: [ticket(9, 'Choose a time to collect', 'work')] };
  Object.assign(api.rounds, { own: 'beside', where: { place: 'beside', words: 'The checks run beside Agenity.', at_once: 1, minutes: 10 } });
  await open(page);
  await expect.poll(() => now(page)).toMatchObject({ checks: 'Beside Agenity, without a box', tests: 'no test place yet', release: 'no release yet', models: 'no subscription yet', clusters: 'none yet' });
  expect(await choices(page, 'tests')).toEqual([['Connect a cluster', '#/places/all/clusters']]);
});

test('a part that cannot be read says so in its line, and the others stand', async ({ page }) => {
  company();
  api.instead = (res) => { if (!res.req.url!.endsWith('/api/v1/rounds')) return false; res.writeHead(500, { 'content-type': 'application/json' }); res.end('{"error":"The checks are being set up."}'); };
  await open(page);
  await expect(line(page, 'checks')).toContainText('Not known now');
  await expect(line(page, 'checks')).toContainText('The checks are being set up.');
  await expect(line(page, 'agents')).toContainText('This installation and Our cluster');
});

test('a link leads to its line, and the keyboard alone opens, leaves and closes one', async ({ page }) => {
  company();
  await open(page, '#/places/all/voice', { width: 390 });
  await expect(line(page, 'voice').locator('h2 a')).toHaveAttribute('aria-current', 'true');
  await expect(line(page, 'voice')).toBeInViewport();
  await page.goto(`${api.url}/app/#/places/all/clusters`);
  await expect(page.getByRole('region', { name: 'Your clusters', exact: true })).toBeVisible();

  await page.setViewportSize({ width: 1440, height: 900 });
  await opener(page, 'clusters').press('Enter');
  await expect(opener(page, 'clusters')).toHaveAttribute('aria-expanded', 'false');
  await expect(page).toHaveURL(/#\/places$/);
  await opener(page, 'agents').focus();
  await page.keyboard.press('Enter');
  await expect(opener(page, 'agents')).toHaveAttribute('aria-expanded', 'true');
  await expect(opener(page, 'agents')).toBeFocused();
  await expect(page.getByTestId('setup-places').getByRole('checkbox', { name: 'Our cluster' })).toBeVisible();
  await page.keyboard.press('Tab');
  await expect(line(page, 'agents').getByRole('link', { name: 'Kubernetes' })).toBeFocused();
  await page.keyboard.press('Tab');
  await page.keyboard.press('Tab');
  await expect(page.getByTestId('setup-places').getByRole('checkbox', { name: 'Our cluster' })).toBeFocused();
  await page.keyboard.press('Space');
  await expect.poll(() => now(page)).toMatchObject({ agents: 'This installation' });
});

test('the command for a cluster stays while one looks at another line', async ({ page }) => {
  company();
  await open(page, '#/places/all/clusters');
  const its = page.getByRole('region', { name: 'Your clusters', exact: true });
  await its.getByLabel('The name that you give it').fill('The mill');
  await its.getByRole('button', { name: 'Get the command' }).click();
  await expect(its.getByTestId('cluster-command')).toBeVisible();
  await opener(page, 'checks').click();
  await expect(its).toBeHidden();
  await opener(page, 'clusters').click();
  await expect(its.getByTestId('cluster-command')).toBeVisible();
});
