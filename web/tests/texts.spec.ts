// The tab Texts of the page Rules (docs/adr/0080): a person reads what the agents are told, writes it anew for all projects or for one, hears what cannot be
// before it is saved, and goes back. That each text reaches who reads it is proven in the daemon. The answers of the daemon are made up.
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
async function open(page: Page, to = '#/rules/texts', { width = 1440, height = 900, theme = 'light' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await bar(page).waitFor();
}
const row = (page: Page, name: string) => page.getByTestId('texts').getByRole('listitem').filter({ hasText: name });
const text = (page: Page) => page.getByTestId('text').getByRole('textbox', { name: 'Text' });
const button = (page: Page, name: string) => page.getByTestId('text').getByRole('button', { name, exact: true });

test('a text stands there whole, is written anew, and goes back', async ({ page }) => {
  await open(page, '#/rules');
  await page.getByRole('link', { name: 'Texts', exact: true }).click();
  await expect(page.getByTestId('texts').getByRole('link')).toHaveText(['For everybody', 'For a lead', 'For a builder', 'About the place', 'For Agenity itself']);
  await expect(row(page, 'For a builder')).toContainText('as shipped');
  await expect(row(page, 'About the place')).toContainText('nothing written');
  await row(page, 'For a builder').getByRole('link').click();
  await expect(page).toHaveURL(/#\/rules\/texts\/builder$/);
  await expect(text(page)).toHaveValue('Begin with it now.\n\nWhen it is done, hand it in with number {number}.');
  await expect(page.getByTestId('text')).toContainText('69 of 3,000 letters');
  await expect(page.getByTestId('text')).toContainText('Holds from the next ticket on.');
  await expect(page.getByTestId('text')).toContainText('{number}the number of the ticket. The text needs it.');
  await expect(button(page, 'Save')).toBeDisabled();

  await text(page).fill('Build {number}, and say what you left out.');
  await button(page, 'Save').click();
  await expect(row(page, 'For a builder')).toContainText(/Ada, \d\d:\d\d/);
  await expect(page.getByRole('status').filter({ hasText: 'Saved' })).toHaveCount(1);
  expect(api.of.texts.told).toEqual([{ project: '', text: 'builder', body: 'Build {number}, and say what you left out.' }]);
  // The one before is still to be read, and it comes back.
  await page.getByRole('button', { name: 'The text as shipped', exact: true }).click();
  await expect(page.getByRole('region', { name: 'The text as shipped' })).toContainText('Begin with it now.');
  await button(page, 'Back to the text as shipped').click();
  await expect(row(page, 'For a builder')).toContainText('as shipped');
  await expect(text(page)).toHaveValue(/^Begin with it now\./);
});

test('what cannot be is said while it is written, and what the daemon says too', async ({ page }) => {
  await open(page, '#/rules/texts/builder');
  await text(page).fill(`{number} ${'a'.repeat(3100)}`);
  await expect(page.getByTestId('text').getByRole('alert')).toHaveText('This text has 3,109 letters, and there is room for 3,000.');
  await expect(button(page, 'Save')).toBeDisabled();
  await text(page).fill('Build it.');
  await expect(page.getByTestId('text').getByRole('alert')).toHaveText('This text needs {number} somewhere: the number of the ticket.');
  await expect(button(page, 'Save')).toBeDisabled();
  await button(page, 'Undo').click();
  await expect(page.getByTestId('text').getByRole('alert')).toHaveCount(0);
  await expect(text(page)).toHaveValue(/^Begin/);
  // What is written stays while one looks at another text, and when it is not taken.
  await text(page).fill('Build {number} now.');
  await row(page, 'For a lead').getByRole('link').click();
  await expect(text(page)).toHaveValue(/^## You lead/);
  await row(page, 'For a builder').getByRole('link').click();
  await expect(text(page)).toHaveValue('Build {number} now.');
  api.of.texts.refuses = 'The disk is full.';
  await button(page, 'Save').click();
  await expect(page.getByTestId('text').getByRole('alert')).toHaveText('The disk is full.');
  await expect(text(page)).toHaveValue('Build {number} now.');
  await button(page, 'Save').click();
  await expect(row(page, 'For a builder')).toContainText('Ada');
});

test('a project has texts of its own, and one that only it has', async ({ page }) => {
  api.of.texts.set[''] = { everybody: { is: 'Say less.', was: '', by: 'Ada', at: new Date().toISOString() } };
  await open(page, '?project=shop#/rules/texts');
  await expect(row(page, 'For everybody')).toContainText(/as in all projects: Ada/);
  await expect(row(page, 'For Agenity itself')).toContainText('the same in all projects');
  await row(page, 'For Agenity itself').getByRole('link').click();
  await expect(text(page)).toHaveAttribute('readonly', '');
  await expect(page.getByTestId('text').getByRole('button')).toHaveCount(0);
  await row(page, 'For one project').getByRole('link').click();
  await expect(page.getByTestId('text')).toContainText('You work with ann and ben.');
  await expect(text(page)).toHaveValue('');
  await text(page).fill('Ask before you change a price.');
  await button(page, 'Save').click();
  await expect(row(page, 'For one project')).toContainText('Ada');
  expect(api.of.texts.told).toEqual([{ project: 'shop', text: 'project', body: 'Ask before you change a price.' }]);
  await expect(page.getByTestId('rules-file')).toContainText('.agenity/rules/texts.md');
  await button(page, 'Take it out').click();
  await expect(row(page, 'For one project')).toContainText('nothing written');
  // All of them go back in one, as on the other tabs.
  await row(page, 'For everybody').getByRole('link').click();
  await text(page).fill('Say more.');
  await button(page, 'Save').click();
  await expect(button(page, 'Back to the text of all projects')).toBeVisible();
  await page.getByRole('button', { name: '1 changed' }).click();
  await page.getByRole('dialog', { name: 'What was changed here' }).getByRole('button', { name: 'All back to what it was', exact: true }).click();
  await expect(row(page, 'For everybody')).toContainText(/as in all projects/);
});

test('what stood at other places leads here', async ({ page }) => {
  api.of.texts.beside = { installation: 'You work on a cloud platform.', tools: ['platform'] };
  for (const old of ['#/places/rules', '#/settings/rules']) {
    await open(page, `?project=shop${old}`);
    await expect(page, old).toHaveURL(/project=shop#\/rules\/texts\/project$/);
    await expect(page.getByRole('heading', { name: 'For one project' })).toBeVisible();
  }
  await expect(page.getByTestId('texts')).toBeVisible();
  await row(page, 'About the place').getByRole('link').click();
  await expect(page.getByTestId('text')).toContainText('You work on a cloud platform.');
  await expect(page.getByTestId('text')).toContainText('the tools of platform');
  // And from what can be set for one team.
  await open(page, '#/team/agents');
  await page.getByRole('button', { name: 'More for team shop' }).click();
  await page.getByRole('menuitem', { name: 'Team settings' }).click();
  await page.getByRole('dialog').getByRole('button', { name: /^Its rules/ }).click();
  await page.getByRole('dialog').getByRole('link', { name: 'Change it under Rules' }).click();
  await expect(page).toHaveURL(/project=shop#\/rules\/texts\/project$/);
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(page.getByTestId('text')).toBeVisible();
});

test('who may not change them reads them', async ({ page }) => {
  api.of.texts.may = false;
  await open(page, '#/rules/texts/lead');
  await expect(text(page)).toHaveValue(/^## You lead/);
  await expect(text(page)).toHaveAttribute('readonly', '');
  await expect(page.getByTestId('text').getByRole('button')).toHaveCount(0);
});

for (const theme of ['light', 'dark']) {
  for (const [width, height] of [[1440, 900], [390, 844]]) {
    test(`the texts are readable, and a finger finds them: ${theme}, ${width}`, async ({ page }, info) => {
      await open(page, '#/rules/texts', { width, height, theme });
      await expect(row(page, 'For a builder')).toBeVisible();
      expect(await paleTexts(page, '[data-testid="rules"]')).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'nothing stands out at the side').toBe(true);
      await row(page, 'For a builder').getByRole('link').click();
      await text(page).fill('Build it.');
      await expect(page.getByTestId('text').getByRole('alert')).toBeVisible();
      await page.screenshot({ path: info.outputPath('texts.png') });
      const in_ = width > 500 ? '[data-testid="rules"]' : 'dialog';
      await button(page, 'Undo').focus();
      await page.evaluate(() => document.querySelectorAll('button:disabled').forEach((b) => { (b as HTMLButtonElement).disabled = false; }));
      expect(await paleTexts(page, in_)).toEqual([]);
      if (width > 500) return;
      const small = await page.getByTestId('text').locator('button, textarea').evaluateAll((all) => all.map((e) => e.getBoundingClientRect()).filter((b) => b.width < 44 || b.height < 44).length);
      expect(small, 'places for a finger that are too small').toBe(0);
    });
  }
}
