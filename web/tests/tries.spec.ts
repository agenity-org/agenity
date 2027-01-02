// What agents try in boxes, away from themselves (docs/adr/0052): at the agent, at the ticket and under Team. The answers of the daemon are made up.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar } from './page';
import { agent, standIn, type StandIn } from './stand-in';
import { ticket } from './tickets';

let api: StandIn;
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
const runs = (more = {}) => ({ agent: 'ben', state: 'runs', step: 'command', command: 'go test ./...', since: ago(4), ticket: 7, ...more });
const waits = (more = {}) => runs({ state: 'waits', step: '', command: 'npm run build', waits: 'Another try runs, and no more run at once.', since: ago(1), ...more });
const wide = 'npx playwright test --project=chromium --reporter=line tests/the-page-with-a-name-that-is-long.spec.ts tests/another.spec.ts';

test.beforeEach(async () => {
  api = await standIn();
  api.sessions = [agent('ann', { team: 'shop', repo_url: 'https://github.com/example/app' }), agent('ben', { team: 'shop', crew: { ticket: { number: 7, title: 'The order page' }, tries: [runs(), waits(), waits({ command: 'make' })] } })];
  api.boxes = { checks: 1, runs: 4, wait: 2, why: 'Another try runs, and no more run at once.' };
  api.board = { server: 'GitHub', cards: [ticket(7, 'The order page', 'work')] };
});
test.afterEach(() => api.close());

async function open(page: Page, to: string, { theme = 'light', width = 1360 } = {}) {
  await page.setViewportSize({ width, height: 900 });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await bar(page).waitFor();
}
const fits = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);

for (const theme of ['light', 'dark']) {
  for (const [name, width] of Object.entries({ phone: 390, tablet: 720, desk: 1360 })) {
    test(`Team says what an agent tries, and how full the boxes are (${name}, ${theme})`, async ({ page }, info) => {
      api.sessions[0].crew = { tries: [runs({ agent: 'ann', command: wide, since: ago(130) })] };
      await open(page, '#/team/agents', { theme, width });
      const ben = page.locator('[data-agent="ben"]').getByTestId('tries');
      await expect(ben).toHaveText('Runs go test ./... for 4 minutes · 2 commands wait for a box. Another try runs, and no more run at once.');
      const ann = page.locator('[data-agent="ann"]');
      await expect(ann.getByTestId('tries')).toContainText('Runs npx playwright test');
      await expect(ann.getByTestId('tries')).toHaveText(/…, for 130 minutes$|… for 130 minutes$/);
      expect(await ann.getByRole('link').getAttribute('title'), 'the whole command').toContain(wide);
      for (const one of [ann, page.locator('[data-agent="ben"]')]) expect((await one.boundingBox())!.height, 'two lines').toBeLessThanOrEqual(56);
      await expect(page.getByTestId('team-boxes')).toContainText('2 wait for a box. Now 1 check of a push and 4 commands of agents run in boxes. Another try runs, and no more run at once.');
      expect(await paleTexts(page, '.team')).toEqual([]);
      expect(await fits(page)).toBeLessThanOrEqual(0);
      await page.screenshot({ path: info.outputPath(`tries-team-${name}-${theme}.png`), fullPage: true });
      await page.getByTestId('team-boxes').scrollIntoViewIfNeeded();
      await page.screenshot({ path: info.outputPath(`tries-boxes-${name}-${theme}.png`) });
      await page.getByTestId('team-boxes').getByRole('link', { name: 'What a box may use' }).click();
      await expect(page).toHaveURL(/#\/connectors\/job\/checks$/);
    });

    test(`the agent and its ticket say it too (${name}, ${theme})`, async ({ page }, info) => {
      api.sheets[7] = { steps: ['wishes', 'ready', 'work', 'tried', 'proven'], hands: [{ agent: 'ben', id: 'ben', model: 'some-model', built: true, since: ago(90), until: ago(1), tokens: 1200, tries: 12, box_seconds: 2520 }], models: { 'some-model': 'Some Model' } };
      await open(page, '#/agent/ben', { theme, width });
      await expect(page.getByTestId('tries').getByRole('listitem').first()).toHaveText('Runs go test ./... for 4 minutes');
      expect(await fits(page)).toBeLessThanOrEqual(0);
      await page.screenshot({ path: info.outputPath(`tries-agent-${name}-${theme}.png`) });
      await page.goto(`${api.url}/app/?project=shop#/ticket/7`);
      const sheet = page.getByRole('dialog', { name: 'The order page' });
      await expect(sheet.getByTestId('tries').getByRole('listitem')).toHaveText(['ben: Runs go test ./... for 4 minutes', 'ben: 2 commands wait for a box. Another try runs, and no more run at once.']);
      await expect(sheet).toContainText('12 commands in boxes, together 42 minutes');
      await sheet.getByTestId('tries').scrollIntoViewIfNeeded();
      expect(await paleTexts(page, 'dialog')).toEqual([]);
      await page.screenshot({ path: info.outputPath(`tries-ticket-${name}-${theme}.png`) });
    });
  }
}

test('who tries nothing has no line, and nobody hears of boxes that have room', async ({ page }) => {
  api.boxes = null;
  api.sessions[1].crew = { ticket: { number: 7, title: 'The order page' } };
  await open(page, '#/team/agents');
  await expect(page.locator('[data-agent="ben"]')).toContainText('The order page');
  await expect(page.getByTestId('tries')).toHaveCount(0);
  await expect(page.getByTestId('team-boxes')).toHaveCount(0);
  // It comes and goes while somebody looks, without a reload.
  api.sessions[1].crew = { tries: [runs({ step: 'setup', since: ago(0) })] };
  await expect(page.getByTestId('tries')).toHaveText(/^Prepares a box for go test \.\/\.\.\., for \d+ seconds?$/, { timeout: 20_000 });
  api.sessions[1].crew = {};
  await expect(page.getByTestId('tries')).toHaveCount(0, { timeout: 20_000 });
});

test('another ticket does not say it, and Home stays as it was', async ({ page }) => {
  api.board.cards.push(ticket(8, 'The till', 'work'));
  await open(page, '?project=shop#/ticket/8');
  await expect(page.getByRole('dialog', { name: 'The till' })).toContainText('Work');
  await expect(page.getByRole('dialog').getByTestId('tries')).toHaveCount(0);
  await page.goto(`${api.url}/app/#/`);
  await page.reload();
  await expect(page.locator('#content')).toBeVisible();
  await expect(page.getByTestId('tries')).toHaveCount(0);
});
