// The page Rules (docs/adr/0075): who does what, in all projects and in one of them. What a part means for an agent is proven in the daemon; here stands
// what a person does with it, by hand and by keyboard. The answers of the daemon are made up.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, place } from './page';
import { agent, standIn, type StandIn } from './stand-in';

let api: StandIn, wrong: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('ann', { team: 'shop', plan: { goal: 'A shop' } }), agent('ben', { team: 'shop' }), agent('eve', { team: 'blog' })];
  api.of.rules.agents.shop = [{ id: 'a1', name: 'ann', agent: true, leads: true, roles: ['Tech Lead', 'Architect', 'Product Owner'] }, { id: 'a2', name: 'ben', agent: true, roles: ['Code Reviewer'] }];
  wrong = [];
  page.on('pageerror', (e) => wrong.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(wrong, 'errors on the page').toEqual([]);
});
async function open(page: Page, to = '#/rules', { width = 1440, height = 900, theme = 'light' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await bar(page).waitFor();
}
const table = (page: Page) => page.getByTestId('who-does-what');
const cell = (page: Page, work: string, who: string) => table(page).getByRole('button', { name: new RegExp(`^${work}, ${who}: `) });
const choose = (page: Page, name: string) => page.getByRole('menu').getByRole('menuitemcheckbox', { name, exact: true }).click();

test('a person gives "Merge it" to the reviewer, and it holds', async ({ page }) => {
  await open(page, '#/');
  await place(page, 'Rules').click();
  await expect(table(page).getByRole('columnheader')).toHaveText([/Who does what.*In all projects/s, 'You', 'Product Owner', 'Architect', 'Tech Lead', 'Scrum Master', 'Finance', 'Frontend', 'Backend', 'DevOps', 'QA', 'Security', 'Reviewer']);
  await expect(table(page).getByRole('row')).toHaveCount(14);
  await expect(cell(page, 'Merge it', 'Reviewer')).toHaveAccessibleName('Merge it, Reviewer: Is asked before');
  await cell(page, 'Merge it', 'Reviewer').click();
  await choose(page, 'Does it and has the last word');
  await expect(cell(page, 'Merge it', 'Reviewer')).toHaveAccessibleName('Merge it, Reviewer: Does it and has the last word, changed');
  await expect(cell(page, 'Merge it', 'Tech Lead'), 'one has the last word').toHaveAccessibleName('Merge it, Tech Lead: Does it, changed');
  expect(api.of.rules.told).toEqual([{ project: '', work: 'merge', who: 'code-reviewer', part: 'AR', last: '' }]);
  await page.reload();
  await expect(cell(page, 'Merge it', 'Reviewer')).toHaveAccessibleName(/last word, changed$/);
  // What was changed stands together, with what it is without that.
  await page.getByRole('button', { name: '2 changed' }).click();
  const list = page.getByRole('dialog', { name: 'What was changed here' });
  await expect(list.getByRole('listitem')).toHaveText([/Merge it: Tech Lead.*Does it.*Without the change: Does it and has the last word.*Ada/s, /Merge it: Reviewer.*Without the change: Is asked before/s]);
  await list.getByRole('button', { name: 'Back to what it was: Merge it: Reviewer' }).click();
  await expect(cell(page, 'Merge it', 'Tech Lead')).toHaveAccessibleName('Merge it, Tech Lead: Does it and has the last word');
  await expect(page.getByRole('button', { name: /changed$/ }).filter({ hasText: 'changed' })).toHaveCount(0);
});

test('whoever gives the last word away says who has it then, and nothing goes live without a person', async ({ page }) => {
  await open(page);
  await cell(page, 'Read it a second time', 'Tech Lead').click();
  await choose(page, 'Is asked before');
  const asks = page.getByRole('dialog', { name: 'Who has the last word then?' });
  await expect(asks).toBeVisible();
  expect(api.of.rules.told, 'nothing is done yet').toEqual([]);
  await page.keyboard.press('Escape');
  await expect(asks).toHaveCount(0);
  await expect(cell(page, 'Read it a second time', 'Tech Lead')).toHaveAccessibleName(/Has the last word$/);
  await cell(page, 'Read it a second time', 'Tech Lead').click();
  await choose(page, 'Is asked before');
  await asks.getByRole('button', { name: 'Reviewer', exact: true }).click();
  await expect(cell(page, 'Read it a second time', 'Reviewer')).toHaveAccessibleName(/Does it and has the last word, changed$/);
  await expect(cell(page, 'Read it a second time', 'Tech Lead')).toHaveAccessibleName(/Is asked before, changed$/);

  await cell(page, 'Put it live', 'DevOps').click();
  await expect(page.getByRole('menuitemcheckbox', { name: /^Has the last word/ })).toBeDisabled();
  await expect(page.getByRole('menuitemcheckbox', { name: 'Is asked before' })).toBeEnabled();
  await page.keyboard.press('Escape');
  api.of.rules.no = 'This could not be written down.';
  await cell(page, 'Put it live', 'DevOps').click();
  await choose(page, 'Is asked before');
  await expect(page.getByTestId('rules').getByRole('alert')).toHaveText('This could not be written down.');
  await expect(cell(page, 'Put it live', 'DevOps'), 'it is as it was').toHaveAccessibleName(/Does it$/);
});

test('in a project the columns are its agents, and a change holds there alone', async ({ page }) => {
  await open(page, '?project=shop#/rules');
  await expect(table(page).getByRole('columnheader')).toHaveText([/Who does what.*Only in shop/s, 'You', /.+Leads, 3 roles/s, /ben.*Code Reviewer/s]);
  await cell(page, 'Merge it', 'ben').click();
  await choose(page, 'Does it and has the last word');
  await expect(cell(page, 'Merge it', 'ben')).toHaveAccessibleName(/last word, changed$/);
  expect(api.of.rules.told[0]).toMatchObject({ project: 'shop', who: 'a2' });
  await expect(page.getByTestId('rules-file')).toHaveText('In a minute in the repository as .agenity/rules/who-does-what.md');
  await page.goto(`${api.url}/app/?project=blog#/rules`); // nobody has a role there
  await expect(cell(page, 'Merge it', 'Reviewer')).toHaveAccessibleName(/Is asked before$/);
});

test('the keys alone go through the table and change a cell', async ({ page }) => {
  await open(page);
  await cell(page, 'Write the stories', 'You').focus();
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowRight');
  await expect(cell(page, 'Put them in order', 'Product Owner')).toBeFocused();
  await page.keyboard.press('End');
  await expect(cell(page, 'Put them in order', 'Reviewer')).toBeFocused();
  await page.keyboard.press('Enter');
  await page.keyboard.press('c'); // the letter of the part finds it
  await page.keyboard.press('Enter');
  await expect(cell(page, 'Put them in order', 'Reviewer')).toHaveAccessibleName(/Is asked before, changed$/);
  await expect(cell(page, 'Put them in order', 'Reviewer'), 'the keyboard is where it was').toBeFocused();
  await page.keyboard.press('Tab');
  await expect(table(page).locator(':focus'), 'the table is one stop').toHaveCount(0);
});

test('who may not change it reads it', async ({ page }) => {
  api.of.rules.may = false;
  await open(page);
  await expect(table(page).getByRole('row', { name: /^Merge it/ })).toContainText('Merge it, Tech Lead: Does it and has the last word');
  await expect(table(page).getByRole('button'), 'nothing but what is read a second time, to look at').toHaveText([/^Read it a second time/]);
});

for (const [width, height] of [[1440, 900], [390, 844]] as const) for (const theme of ['light', 'dark']) test(`it fits and can be read, ${width} wide, ${theme}`, async ({ page }, info) => {
  api.of.rules.set = { '': { 'merge/code-reviewer': { part: 'AR', was: 'C' }, 'merge/tech-lead': { part: 'R', was: 'AR' } } };
  await open(page, '#/rules', { width, height, theme });
  await expect(cell(page, 'Merge it', 'Reviewer')).toHaveAccessibleName(/changed$/);
  expect(await page.evaluate(() => document.documentElement.scrollWidth), 'the page itself does not slide').toBeLessThanOrEqual(width);
  if (width > 1400) expect(await table(page).evaluate((t) => t.scrollWidth - t.parentElement!.clientWidth), 'on a desk all roles are in sight').toBeLessThanOrEqual(0);
  const box = (await cell(page, 'Merge it', 'You').boundingBox())!;
  expect(Math.min(box.width, box.height), 'a finger finds it').toBeGreaterThanOrEqual(44);
  expect(await paleTexts(page, '[data-testid="rules"]')).toEqual([]);
  await page.screenshot({ path: info.outputPath(`rules-${width}-${theme}.png`), animations: 'disabled' });
  await page.goto(`${api.url}/app/?project=shop#/rules`);
  await expect(cell(page, 'Merge it', 'ben')).toBeVisible();
  await page.screenshot({ path: info.outputPath(`rules-project-${width}-${theme}.png`), animations: 'disabled' });
  await cell(page, 'Merge it', 'ben').click();
  await expect(page.getByRole('menu')).toBeVisible();
  await page.screenshot({ path: info.outputPath(`rules-menu-${width}-${theme}.png`), animations: 'disabled' });
});
