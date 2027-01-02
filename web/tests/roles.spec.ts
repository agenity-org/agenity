// The roles on the page Rules (docs/adr/0079): a person makes one, also as a copy, changes it, takes it away and brings it back. What that means for an
// agent is proven in the daemon. The answers of the daemon are made up.
import { expect, test, type Page } from '@playwright/test';
import { paleTexts } from './contrast';
import { bar, tab, tooSmall } from './page';
import { agent, standIn, type StandIn } from './stand-in';

let api: StandIn, wrong: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('ann', { team: 'shop', plan: { goal: 'A shop' } }), agent('ben', { team: 'shop' })];
  api.of.roles.who = { shop: { 'tech-lead': ['ann'], 'code-reviewer': ['ben'] } };
  wrong = [];
  page.on('pageerror', (e) => wrong.push(e.message));
});
test.afterEach(async () => {
  await api.close();
  expect(wrong, 'errors on the page').toEqual([]);
});
async function open(page: Page, to = '#/rules/roles', { width = 1440, height = 900, theme = 'light' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-token', 'x'); localStorage.setItem('chepherd-theme', t); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await bar(page).waitFor();
}
const row = (page: Page, name: string) => page.getByTestId('roles').getByRole('row', { name: new RegExp(`^${name}`) });
const opens = (page: Page, name: string) => row(page, name).getByRole('link', { name, exact: true }).click();
const one = (page: Page) => page.getByTestId('role');
const button = (page: Page, name: string) => one(page).getByRole('button', { name, exact: true });

test('a person makes a role, changes it and takes it away', async ({ page }) => {
  await open(page, '#/rules');
  await tab(page, 'Roles').click();
  await page.getByRole('button', { name: 'New role' }).click();
  const makes = page.getByRole('dialog', { name: 'New role' });
  await makes.getByLabel('Name').fill('Translator');
  await makes.getByLabel('Answers for').fill('Each word in Arabic and English');
  await makes.getByLabel('What its agents are told').fill('Read it aloud.');
  await makes.getByLabel('Use it as a user would').check();
  await makes.getByRole('button', { name: 'Make it' }).click();
  await expect(makes).toHaveCount(0);
  expect(api.of.roles.told[0]).toMatchObject({ from: '', name: 'Translator', what: 'Each word in Arabic and English', text: 'Read it aloud.', skills: ['ui-look'] });
  await expect(page).toHaveURL(/#\/rules\/roles\/user-1$/);
  await expect(row(page, 'Translator')).toContainText('Each word in Arabic and English');
  await expect(row(page, 'Translator')).toContainText('Use it as a user would');

  await one(page).getByLabel('Name').fill('Language keeper');
  await expect(button(page, 'Save')).toBeEnabled();
  await button(page, 'Save').click();
  await expect(row(page, 'Language keeper')).toBeVisible();
  await expect(button(page, 'Save')).toBeDisabled();
  await one(page).getByLabel('Count the points').check();
  await expect(row(page, 'Language keeper')).toContainText('Use it as a user would, Count the points');
  expect(api.of.roles.told.slice(1)).toEqual([{ project: '', role: 'user-1', name: 'Language keeper' }, { project: '', role: 'user-1', skills: ['ui-look', 'estimates'] }]);

  // Nobody has it, so nobody has to take over.
  await button(page, 'Remove').click();
  const asks = page.getByRole('dialog', { name: 'Who takes over?' });
  await asks.getByRole('button', { name: 'Remove', exact: true }).click();
  await expect(row(page, 'Language keeper')).toHaveCount(0);
  await expect(page).toHaveURL(/#\/rules\/roles$/);
  await page.getByRole('button', { name: 'Bring back Language keeper' }).click();
  await expect(row(page, 'Language keeper')).toBeVisible();
});

test('a copy begins as the other one is, and a name is there once', async ({ page }) => {
  await open(page);
  await opens(page, 'QA Engineer');
  await button(page, 'Copy').click();
  const makes = page.getByRole('dialog', { name: 'New role' });
  await expect(makes.getByLabel('What its agents are told')).toHaveValue('Write the failing test first, then try to break it.');
  await expect(makes.getByRole('checkbox', { name: 'Test first' })).toBeChecked();
  await makes.getByLabel('Name').fill('Architect');
  await makes.getByRole('button', { name: 'Make it' }).click();
  await expect(makes.getByRole('alert')).toHaveText('There is a role Architect already.');
  await makes.getByLabel('As a copy of').selectOption('Backend Developer');
  await expect(makes.getByLabel('Answers for'), 'nothing of it was written by hand').toHaveValue('What runs on the server');
  await makes.getByLabel('Answers for').fill('The app on the phone');
  await makes.getByLabel('As a copy of').selectOption('QA Engineer');
  await expect(makes.getByLabel('Answers for'), 'what is written stays').toHaveValue('The app on the phone');
  await makes.getByLabel('Name').fill('App Developer');
  await makes.getByRole('button', { name: 'Make it' }).click();
  await expect(row(page, 'App Developer')).toContainText('The app on the phone');
});

test('a role that came with Agenity is changed, and goes back to what it was', async ({ page }) => {
  await open(page, '#/rules/roles/qa-engineer');
  await one(page).getByLabel('What its agents are told').fill('Break it.');
  await one(page).getByRole('checkbox', { name: 'Test first' }).uncheck(); // what is being written stays
  await expect(row(page, 'QA Engineer')).not.toContainText('Test first');
  await button(page, 'Save').click();
  await expect(page.getByRole('button', { name: '2 changed' })).toBeVisible();
  await button(page, 'Back to what it was: What its agents are told').click();
  await expect(one(page).getByRole('textbox', { name: 'What its agents are told' })).toHaveValue('Write the failing test first, then try to break it.');
  await page.getByRole('button', { name: '1 changed' }).click();
  const list = page.getByRole('dialog', { name: 'What was changed here' });
  await expect(list.getByRole('listitem')).toHaveText([/QA Engineer: Test first.*Does not come with it.*Without the change: Comes with it.*Ada/s]);
  await list.getByRole('button', { name: 'All back to what it was' }).click();
  await expect(one(page).getByRole('checkbox', { name: 'Test first' })).toBeChecked();
  await expect(list).toHaveCount(0);

  api.of.roles.no = 'This could not be written down.';
  await one(page).getByRole('checkbox', { name: 'Look for holes' }).click();
  await expect(one(page).getByRole('alert')).toHaveText('This could not be written down.');
  await expect(one(page).getByRole('checkbox', { name: 'Look for holes' }), 'it is as it was').not.toBeChecked();
});

test('a person chooses what a role thinks with, and takes it back', async ({ page }) => {
  await open(page, '#/rules/roles/architect');
  const thinks = one(page).getByLabel('Thinks with');
  await expect(thinks.locator('option:checked')).toHaveText('By the size of the ticket');
  await thinks.selectOption('Opus 5.6 on Claude Code');
  await expect(row(page, 'Architect')).toContainText('Thinks with Opus 5.6 on Claude Code');
  expect(api.of.roles.told).toEqual([{ project: '', role: 'architect', model: 'claude-code claude-opus-5-6' }]);
  await page.getByRole('button', { name: '1 changed' }).click();
  await expect(page.getByRole('dialog', { name: 'What was changed here' }).getByRole('listitem')).toHaveText([/Architect: Thinks with.*Opus 5\.6 on Claude Code.*Without the change: By the size of the ticket.*Ada/s]);
  await page.keyboard.press('Escape');
  await button(page, 'Back to what it was: Thinks with').click();
  await expect(thinks.locator('option:checked')).toHaveText('By the size of the ticket');
  await expect(row(page, 'Architect')).not.toContainText('Thinks with');

  api.of.roles.no = 'No subscription here has this model.';
  await thinks.selectOption('DeepSeek V4.1 Flash on OpenCode');
  await expect(one(page).getByRole('alert')).toHaveText('No subscription here has this model.');
  await expect(thinks.locator('option:checked'), 'it is as it was').toHaveText('By the size of the ticket');
  api.of.roles.no = '';
  await opens(page, 'Tech Lead');
  await expect(thinks.locator('option:checked')).toHaveText('What leads best');
});

test('a role that an agent has is only taken away when somebody takes over', async ({ page }) => {
  await open(page, '#/rules/roles/code-reviewer');
  await button(page, 'Remove').click();
  const asks = page.getByRole('dialog', { name: 'Who takes over?' }), yes = asks.getByRole('button', { name: 'Remove', exact: true });
  await expect(asks).toContainText('Agents have this role, or it has the last word in a work.');
  await expect(yes).toBeDisabled();
  await asks.getByLabel('Takes over').selectOption('QA Engineer');
  await yes.click();
  await expect(row(page, 'Code Reviewer')).toHaveCount(0);
  await expect(page.getByRole('region', { name: 'Removed' })).toContainText('QA Engineer took over');
  expect(api.of.roles.told).toEqual([{ project: '', role: 'code-reviewer', heir: 'qa-engineer' }]);
  await opens(page, 'Tech Lead');
  await expect(button(page, 'Copy')).toBeVisible();
  await expect(button(page, 'Remove'), 'a project always has a lead').toHaveCount(0);
});

test('in a project the role says who has it, and a change holds there alone', async ({ page }) => {
  await open(page, '?project=shop#/rules/roles');
  await expect(row(page, 'Code Reviewer')).toContainText(/ben/);
  await expect(row(page, 'QA Engineer')).toContainText('nobody');
  await expect(page.getByRole('button', { name: 'New role' })).toHaveCount(0);
  await opens(page, 'QA Engineer');
  await expect(one(page).getByLabel('Name')).toHaveCount(0);
  await one(page).getByLabel('Answers for').fill('The till');
  await button(page, 'Save').click();
  await expect(row(page, 'QA Engineer')).toContainText('The till');
  expect(api.of.roles.told).toEqual([{ project: 'shop', role: 'qa-engineer', what: 'The till' }]);
  await expect(page.getByTestId('rules-file')).toHaveText('In a minute in the repository as .agenity/rules/roles.md');
  await page.goto(`${api.url}/app/#/rules/roles`);
  await expect(row(page, 'QA Engineer')).toContainText('Finds what is wrong');
});

test('who may not change a role reads it, and the keys alone open and close one', async ({ page }) => {
  api.of.roles.may = false;
  await open(page);
  await row(page, 'QA Engineer').getByRole('link').focus();
  await page.keyboard.press('Enter');
  await expect(one(page).getByLabel('What its agents are told')).not.toBeEditable();
  await expect(one(page).getByRole('checkbox', { name: 'Test first' })).toBeDisabled();
  await expect(one(page).getByRole('button')).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'New role' })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(one(page)).toHaveCount(0);
  await expect(row(page, 'QA Engineer').getByRole('link')).toBeFocused();
});

for (const [width, height] of [[1360, 900], [390, 844]] as const) test(`a long name stays one line and lies over nothing, ${width} wide`, async ({ page }) => {
  api.of.roles.own = [{ id: 'user-1', own: true, name: 'Somebody who tries each page as a user would do it', what: 'The pages', text: 'Try it.', model: 'size', skills: [] }];
  await open(page, '#/rules/roles', { width, height });
  const long = row(page, 'Somebody who tries');
  const words = (at: string) => long.locator(at).first().evaluate((el) => {
    const of = document.createRange();
    of.selectNodeContents(el);
    const b = of.getBoundingClientRect();
    return { top: b.top, bottom: b.bottom, lines: new Set([...of.getClientRects()].map((r) => Math.round(r.top))).size };
  });
  if (width > 720) await long.getByRole('link').click(); // the sheet takes a part of the width
  const name = await words('th a'), under = await words('th small'), link = (await long.getByRole('link').boundingBox())!;
  expect(name.lines).toBe(1);
  await expect(long.getByRole('link'), 'its title says the whole').toHaveAttribute('title', 'Somebody who tries each page as a user would do it');
  if (width > 720) expect(under.top).toBeGreaterThanOrEqual(name.bottom - 2); else expect((await long.locator('th small').boundingBox())!.x).toBeGreaterThanOrEqual(link.x + link.width);
  expect((await long.boundingBox())!.height).toBeLessThanOrEqual(width > 720 ? 56 : 64);
});

for (const [width, height] of [[1440, 900], [390, 844]] as const) for (const theme of ['light', 'dark']) test(`it fits and can be read, ${width} wide, ${theme}`, async ({ page }, info) => {
  api.of.roles.set = { '': { 'qa-engineer/what': { is: 'Tries each page as a user would', was: 'x' }, 'qa-engineer/skills/release': { is: 'yes', was: 'no' }, 'qa-engineer/model': { is: 'claude-code claude-opus-5-6', was: 'size' } } };
  api.of.roles.gone = { architect: 'tech-lead' };
  const check = async (name: string) => {
    expect(await page.evaluate(() => document.documentElement.scrollWidth), `${name}: the page itself does not slide`).toBeLessThanOrEqual(width);
    const over = await page.locator('dialog[open]').count();
    expect(await paleTexts(page, over ? 'dialog[open]' : '[data-testid="rules"]'), name).toEqual([]);
    if (width < 720) expect(await tooSmall(page.locator(over ? 'dialog[open]' : '[data-testid="rules"]').last()), name).toEqual([]);
    await page.screenshot({ path: info.outputPath(`${name}-${width}-${theme}.png`), animations: 'disabled' });
  };
  await open(page, '#/rules/roles', { width, height, theme });
  await expect(row(page, 'QA Engineer')).toContainText('Tries each page');
  await check('roles');
  await opens(page, 'QA Engineer');
  await expect(one(page)).toBeVisible();
  await check('role');
  await button(page, 'Remove').click();
  await check('role-heir');
  await page.keyboard.press('Escape');
  await button(page, 'Copy').click();
  await check('role-new');
  await page.goto(`${api.url}/app/?project=shop#/rules/roles`);
  await expect(row(page, 'Code Reviewer')).toContainText('ben');
  await check('roles-project');
});
