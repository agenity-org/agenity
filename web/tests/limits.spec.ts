// The tab Limits of the page Rules (docs/adr/0080): a person changes a number that steers the work, reads what it means to let one loose, and takes it back.
// That each limit holds where the work is done is proven in the daemon. The answers of the daemon are made up.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar } from './page';
import { agent, standIn, type StandIn } from './stand-in';

let api: StandIn, wrong: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('ann', { team: 'shop', plan: { goal: 'A shop' } }), agent('eve', { team: 'blog' })];
  wrong = [];
  page.on('pageerror', (e) => wrong.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(wrong, 'errors on the page').toEqual([]);
});
async function open(page: Page, to = '#/rules/limits', { width = 1440, height = 900, theme = 'light' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await bar(page).waitFor();
}
const row = (page: Page, name: string) => page.getByTestId('limits').getByRole('listitem').filter({ hasText: name });
const field = (page: Page, name: string) => row(page, name).getByRole('spinbutton');
const RED = 'Red checks in a row';

test('a limit that gets tighter holds at once, and goes back from its own row', async ({ page }) => {
  await open(page, '#/rules');
  await page.getByRole('link', { name: 'Limits', exact: true }).click();
  await expect(page.getByTestId('limits').getByRole('heading')).toHaveText(['You are asked', 'Quality', 'Tokens', 'Work', 'Time']);
  await expect(page.getByTestId('limits').getByRole('region', { name: 'You are asked', exact: true }).getByRole('listitem')).toHaveCount(7); // its group has a name for who listens
  await expect(field(page, RED)).toHaveValue('3');
  await expect(row(page, RED)).toContainText('as shipped');
  await row(page, RED).getByRole('button', { name: /^Less/ }).click();
  await expect(row(page, RED)).toContainText(/Ada, \d\d:\d\d/);
  await expect(field(page, RED)).toHaveValue('2');
  expect(api.of.limits.told).toEqual([{ project: '', limit: 'red-checks', value: 2, known: false }]);
  await page.reload();
  await expect(field(page, RED)).toHaveValue('2');
  // Back to three is looser than two, so it is asked as well.
  await row(page, RED).getByRole('button', { name: 'Back to 3' }).click();
  await expect(row(page, RED).getByRole('alert')).toHaveText('An agent tries longer before somebody looks at it, and that uses more tokens.');
  await expect(row(page, RED).getByRole('button', { name: 'Set it to 3 times' })).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(row(page, RED)).toContainText('as shipped');
  await expect(field(page, RED)).toHaveValue('3');
});

test('whoever lets a limit loose reads first what it means, and may leave it', async ({ page }) => {
  await open(page);
  const more = row(page, RED).getByRole('button', { name: /^More/ });
  await more.click();
  await more.click();
  const set = row(page, RED).getByRole('button', { name: 'Set it to 5 times' });
  await expect(set, 'several steps are one change').toBeVisible();
  await expect(row(page, RED).getByRole('alert')).toContainText('uses more tokens');
  expect(api.of.limits.set[''] ?? {}, 'nothing is changed yet').toEqual({});
  await row(page, RED).getByRole('button', { name: 'Leave it' }).click();
  await expect(field(page, RED)).toHaveValue('3');
  await expect(field(page, RED)).toBeFocused();
  await field(page, RED).fill('7');
  await page.keyboard.press('Enter');
  await row(page, RED).getByRole('button', { name: 'Set it to 7 times' }).click();
  await expect(row(page, RED)).toContainText('Ada');
  await expect(field(page, RED)).toHaveValue('7');
  // A choice asks the same, and a number that cannot be says why.
  const who = row(page, 'Who may allow').getByRole('combobox');
  await who.selectOption('Only you');
  await expect(row(page, 'Who may allow')).toContainText('Ada');
  await who.selectOption('Somebody who did not write it');
  await expect(row(page, 'Who may allow').getByRole('alert')).toContainText('An agent can then allow it');
  await row(page, 'Who may allow').getByRole('button', { name: 'Leave it' }).click();
  await expect(who).toHaveValue('1');
  await field(page, RED).fill('99');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('alert')).toHaveText(/is from 1 to 10/);
  await expect(field(page, RED)).toHaveValue('7');
  // All of them together go back in one, with everything that means.
  await page.getByRole('button', { name: '2 changed' }).click();
  const list = page.getByRole('dialog', { name: 'What was changed here' });
  await expect(list.getByRole('listitem')).toHaveText([/Red checks in a row.*7 times.*Without the change: 3 times.*Ada/s, /Who may allow.*Only you.*Without the change: Somebody who did not write it/s]);
  await list.getByRole('button', { name: 'All back to what it was' }).click();
  await expect(list.getByRole('alert')).toContainText('An agent can then allow it');
  await list.getByRole('alert').getByRole('button', { name: 'All back to what it was' }).click();
  await expect(field(page, RED)).toHaveValue('3');
  await expect(page.getByRole('button', { name: /^\d+ changed$/ })).toHaveCount(0);
});

test('what a person is asked about stands together, and nobody is asked until they want it', async ({ page }) => {
  await open(page, '?area=You%20are%20asked#/rules/limits');
  const all = page.getByTestId('limits').getByRole('combobox');
  await expect(all).toHaveCount(7);
  for (const one of await all.all()) await expect(one).toHaveValue('0');
  const reads = row(page, 'nobody else can read or judge a change');
  await reads.getByRole('combobox').selectOption('yes');
  await expect(reads, 'to be asked holds at once').toContainText('Ada');
  await reads.getByRole('combobox').selectOption('no');
  await expect(reads.getByRole('alert')).toHaveText('Agenity starts a helper that reads, and without one the ticket waits.');
  await reads.getByRole('button', { name: 'Set it to no' }).click();
  await expect(reads).toContainText('as shipped');
  expect(api.of.limits.told.map(({ value, known }) => ({ value, known }))).toEqual([{ value: 1, known: false }, { value: 0, known: false }, { value: 0, known: true }]);
});

test('a project has its own limits, and what is one for all stands still there', async ({ page }) => {
  api.of.limits.set[''] = { together: { is: 8, was: 5, by: 'Ada', at: new Date().toISOString() } };
  await open(page, '?project=shop#/rules/limits');
  await expect(row(page, 'Agents at work')).toContainText(/as in all projects: Ada/);
  await row(page, 'Agents at work').getByRole('button', { name: /^Less/ }).click();
  await expect(row(page, 'Agents at work').getByRole('button', { name: 'Back to 8' })).toBeVisible();
  expect(api.of.limits.told).toEqual([{ project: 'shop', limit: 'together', value: 7, known: false }]);
  await expect(row(page, 'Shared models')).toContainText('the same in all projects');
  await expect(field(page, 'Shared models')).toHaveCount(0);
  await expect(page.getByTestId('rules-file')).toContainText('.agenity/rules/limits.md');
  // One part alone, over the filter of the page.
  await page.goto(`${api.url}/app/?project=shop&area=Time#/rules/limits`);
  await expect(page.getByTestId('limits').getByRole('heading')).toHaveText(['Time']);
});

test('the numbers of the program are folded, and only read', async ({ page }) => {
  await open(page);
  const head = page.getByRole('button', { name: /^Technical/ });
  await expect(head).toContainText('5 numbers');
  await head.click();
  const all = page.getByRole('region', { name: 'Technical' });
  await expect(all).toContainText('bytes of a packet');
  await expect(all).toContainText('20 * time.Second');
  await expect(all.getByText('time.Hour, 24 * time.Hour', { exact: true })).toBeVisible();
  await expect(all.getByText('several numbers')).toBeVisible();
  await expect(all).not.toContainText('{');
  await expect(all.getByRole('spinbutton')).toHaveCount(0);
});

test('who may not change them reads them, and nobody misses an answer', async ({ page }) => {
  api.of.limits.may = false;
  await open(page);
  await expect(row(page, RED)).toContainText('3 times');
  await expect(page.getByTestId('limits').getByRole('spinbutton')).toHaveCount(0);
  await expect(page.getByTestId('limits').getByRole('button')).toHaveCount(0);
  api.of.limits.no = 'The disk is full.';
  await page.reload();
  await expect(page.getByText('The disk is full.')).toBeVisible();
});

for (const theme of ['light', 'dark']) {
  for (const [width, height] of [[1440, 900], [390, 844]]) {
    test(`the limits are readable, and a finger finds them: ${theme}, ${width}`, async ({ page }, info) => {
      await open(page, '#/rules/limits', { width, height, theme });
      await expect(row(page, 'before bigger work begins')).toBeVisible();
      await page.screenshot({ path: info.outputPath(`asked-${width}-${theme}.png`) });
      await row(page, RED).getByRole('button', { name: /^More/ }).click();
      await expect(row(page, RED).getByRole('button', { name: 'Leave it' })).toBeVisible();
      expect(await paleTexts(page, '[data-testid="rules"]')).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'nothing stands out at the side').toBe(true);
      if (width > 500) return;
      const small = await page.getByTestId('limits').locator('button, input, select').evaluateAll((all) => all.map((e) => e.getBoundingClientRect()).filter((b) => b.width < 44 || b.height < 44).length);
      expect(small, 'places for a finger that are too small').toBe(0);
    });
  }
}
