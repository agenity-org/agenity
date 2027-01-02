// The skills on the page Rules (docs/adr/0079, 0080): which ones come with which role, and how much a model is told of each one: what was measured, what a
// person chooses, a measurement, and the skills that a person makes. The answers of the daemon are made up.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';
import { chooses, filter, tab, tells, tooSmall } from './page';

let api: StandIn;
let pageErrors: string[];
test.beforeEach(async ({ page }) => {
  api = await standIn();
  pageErrors = [];
  page.on('pageerror', (e) => pageErrors.push(e.message));
  api.sessions = [agent('lead')];
  const counts = { none: { found: 5, of: 9, wrong: 1, tried: 12 }, light: { found: 9, of: 9, wrong: 0, tried: 12 }, full: { found: 9, of: 9, wrong: 1, tried: 12 } };
  api.skillFit = {
    checks: true,
    skills: [
      { id: 'tdd', name: 'Test first', what: 'The failing test first.', asks: 'Each change of behaviour has a test that fails without it.', light: 'Write the failing test first.', full: 'For every change of behaviour: 1. Write the smallest test.', everybody: false, measurable: false },
      { id: 'code-review', name: 'Review of a change', what: 'Look at a change.', asks: 'Each finding names the file and the line.', light: 'Run the code in your head.', full: 'Read the ticket first.', everybody: false, measurable: true },
      { id: 'token-economy', name: 'Token economy', what: 'Reach the goal with little money.', full: 'Look with agenity.economy.', everybody: true, measurable: false },
    ],
    models: [
      { program: 'opencode', model: 'deepseek/deepseek-flash', fits: { tdd: { level: 'full', by: '' }, 'code-review': { level: 'light', by: 'here', on: '2026-03-09', counts } }, states: { tdd: 'tried', 'code-review': 'use' } },
      { program: 'claude-code', model: 'claude-opus-5-6', fits: { tdd: { level: 'none', by: 'agenity', on: '2026-01-01', why: 'Its maker advises it.' }, 'code-review': { level: 'none', by: 'agenity', on: '2026-01-01', why: 'Its maker advises it.' } }, states: { tdd: 'rests', 'code-review': 'rests' } },
    ],
  };
  for (const [id, name] of [['threat-modelling', 'Look for holes'], ['ui-look', 'Use it as a user would'], ['release', 'Put it live'], ['estimates', 'Count the points']]) {
    api.skillFit.skills.push({ id, name, what: name, full: name, everybody: false, measurable: true });
    api.skillFit.models[0].fits[id] = { level: 'none', by: 'here', on: '2026-03-09', counts: { ...counts, none: counts.full } };
    api.skillFit.models[0].states[id] = 'rests';
    api.skillFit.models[1].fits[id] = { level: 'none', by: 'agenity', on: '2026-01-01', why: 'Its maker advises it.' };
    api.skillFit.models[1].states[id] = 'rests';
  }
});
test.afterEach(async () => {
  await api.close();
  expect(pageErrors, 'errors on the page').toEqual([]);
});

async function open(page: Page, to = '#/rules/skills', { width = 1440, height = 900, theme = 'light' } = {}) {
  await page.setViewportSize({ width, height });
  await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
  await page.goto(`${api.url}/app/${to}`);
  await expect(page.getByTestId('skills')).toContainText('on OpenCode');
}
const row = (page: Page, name: string) => page.getByTestId('skills').getByRole('row', { name: new RegExp(`^${name}`) });
const cell = (page: Page, name: string) => page.getByTestId('skills').getByRole('checkbox', { name, exact: true });
const opens = (page: Page, name: string) => row(page, name).getByRole('link').click();
const one = (page: Page) => page.getByTestId('skill');

test('a person ticks which skills come with a role, and takes it back', async ({ page }) => {
  await open(page);
  await tells(page, 'Users');
  await tells(page, 'Skills');
  await expect(cell(page, 'Test first: QA Engineer')).toBeChecked();
  await cell(page, 'Test first: QA Engineer').uncheck();
  await cell(page, 'Look for holes: QA Engineer').check();
  await expect(page.getByRole('button', { name: '2 changed' })).toBeVisible();
  expect(api.of.roles.told).toEqual([{ project: '', role: 'qa-engineer', skills: ['ui-look'] }, { project: '', role: 'qa-engineer', skills: ['ui-look', 'threat-modelling'] }]);

  // The same is there at the role, and what was changed in its words is not counted here.
  api.of.roles.set['']['architect/what'] = { is: 'The plan', was: 'x' };
  await tab(page, 'Roles').click();
  await expect(page.getByTestId('roles').getByRole('row', { name: /^QA Engineer/ })).toContainText('Look for holes, Use it as a user would');
  await expect(page.getByRole('button', { name: '3 changed' })).toBeVisible();
  await tab(page, 'Skills').click();
  await page.getByRole('button', { name: '2 changed' }).click();
  await page.getByRole('dialog', { name: 'What was changed here' }).getByRole('button', { name: 'All back to what it was' }).click();
  await expect(cell(page, 'Test first: QA Engineer')).toBeChecked();
  await expect(cell(page, 'Look for holes: QA Engineer')).not.toBeChecked();
  expect(Object.keys(api.of.roles.set['']), 'the words of a role stay').toEqual(['architect/what']);

  api.of.roles.no = 'This could not be written down.';
  await cell(page, 'Test first: QA Engineer').click();
  await expect(page.getByTestId('rules').getByRole('alert')).toHaveText('This could not be written down.');
  await expect(cell(page, 'Test first: QA Engineer'), 'it is as it was').toBeChecked();
});

test('in a project a tick holds there alone, and the keys alone go through the grid', async ({ page }) => {
  await open(page, '?project=shop#/rules/skills');
  await cell(page, 'Test first: Product Owner').focus();
  for (const key of ['ArrowDown', 'ArrowRight', 'Space']) await page.keyboard.press(key);
  await expect(cell(page, 'Review of a change: Architect')).toBeFocused();
  await expect(cell(page, 'Review of a change: Architect')).toBeChecked();
  expect(api.of.roles.told).toEqual([{ project: 'shop', role: 'architect', skills: ['threat-modelling', 'estimates', 'code-review'] }]);
  await expect(page.getByTestId('skills').locator('input[tabindex="0"]')).toHaveCount(1);
  await page.goto(`${api.url}/app/#/rules/skills`);
  await expect(cell(page, 'Review of a change: Architect')).not.toBeChecked();
});

test('what a model is told, and why, for the model that the filter chooses', async ({ page }) => {
  api.skillFit.models[1].fits['threat-modelling'] = { level: 'none', by: 'maker', on: '2026-01-02' };
  await open(page);
  await expect(row(page, 'Review of a change')).toContainText('In use, light, 9 of 9 with it, 5 without');
  await expect(row(page, 'Test first')).toContainText('Tried, whole text');
  await expect(row(page, 'Put it live')).toContainText('Rests, 9 of 9 with it, 9 without');
  await opens(page, 'Review of a change');
  await expect(page).toHaveURL(/#\/rules\/skills\/code-review$/);
  await expect(one(page)).toContainText('Each finding names the file and the line.');
  await expect(one(page).getByRole('radio', { name: 'Light' })).toBeChecked();
  await expect(one(page)).toContainText('Measured here on March 9, 2026.');
  await expect(one(page).getByRole('row', { name: /^Nothing more/ })).toContainText('5 of 9');
  await expect(one(page)).toContainText('Read the ticket first.');
  await opens(page, 'Test first');
  await expect(one(page)).toContainText('Agenity has no exercise for this skill yet');
  await chooses(page, 'Model', 'Opus 5.6 on Claude Code');
  await expect(one(page).getByRole('radio', { name: 'Nothing more' })).toBeChecked();
  await expect(one(page)).toContainText('Its maker advises it.');
  await expect(filter(page)).toContainText('Opus 5.6 on Claude Code');
  await opens(page, 'Look for holes');
  await expect(one(page)).toContainText('The connector that brings this model says so on January 2, 2026.');
  await opens(page, 'Token economy');
  await expect(one(page)).toContainText('Look with agenity.economy.');
  await expect(one(page).getByRole('radio')).toHaveCount(0);
});

const life = (page: Page) => page.getByTestId('life');
const number = (page: Page, name: RegExp) => page.getByRole('spinbutton', { name });

test('the life of a skill: what is where, and the numbers that move it', async ({ page }) => {
  await open(page);
  await expect(life(page)).toHaveText(/1 Tried\s*helps in\s*more of 100\s*1 In use\s*as good without it\s*4 Rests\s*no role has it\s*1 Retired/, { useInnerText: true }); // what is seen
  await expect(row(page, 'Token economy')).toContainText('Retired');
  await cell(page, 'Token economy: Product Owner').check();
  await expect(row(page, 'Token economy')).toContainText('In use, the same for every model');
  await expect(life(page)).toContainText('0 Retired');
  api.skillFit.skills.find((x: any) => x.id === 'token-economy').always = true;
  await cell(page, 'Token economy: Product Owner').uncheck();
  await expect(row(page, 'Token economy'), 'it comes without a role too').toContainText('In use, every agent has it', { timeout: 10_000 });

  const more = number(page, /^In how many more of 100/);
  await expect(more).toHaveValue('5');
  api.skillFit.models[0].states['code-review'] = 'rests';
  await more.fill('20');
  await more.press('Enter');
  await expect(life(page), 'the skills move at once').toContainText('5 Rests', { timeout: 3_000 });
  expect(api.of.roles.told.at(-1)).toEqual({ project: '', number: 'more', value: 20 });
  await number(page, /^After how many days/).fill('0');
  await number(page, /^For how many cents/).focus();
  await expect(page.getByTestId('rules').getByRole('alert')).toHaveText('This is a number from 1 to 50.');
  await expect(number(page, /^After how many days/), 'it is as it was').toHaveValue('90');

  await page.getByRole('button', { name: '1 changed' }).click();
  const changed = page.getByRole('dialog', { name: 'What was changed here' });
  await expect(changed).toContainText('In how many more of 100 a skill has to help20');
  await changed.getByRole('button', { name: /^Back to what it was: In how many/ }).click();
  await expect(more).toHaveValue('5');

  // They hold in all projects: in one they are only read.
  await page.goto(`${api.url}/app/?project=shop#/rules/skills`);
  await expect(life(page)).toContainText('helps in 5 more of 100');
  await expect(page.getByRole('spinbutton')).toHaveCount(0);
});

test('a person chooses, takes it back, and lets Agenity measure', async ({ page }) => {
  await open(page, '#/rules/skills/code-review');
  await one(page).getByText('Whole text', { exact: true }).first().click();
  await expect(one(page)).toContainText('You chose this on March 10, 2026.');
  await one(page).getByRole('button', { name: 'Take it back' }).click();
  await expect(one(page).getByRole('button', { name: 'Take it back' })).toHaveCount(0);
  await page.getByRole('checkbox', { name: /Measure a new model by itself/ }).uncheck();
  expect(api.skillFit.checks).toBe(false);
  await page.getByRole('button', { name: 'Measure now' }).click();
  await expect(page.getByRole('status').filter({ hasText: /./ })).toContainText('DeepSeek V4.1 Flash is measured now, part 1 of 3.');
  await expect(page.getByRole('button', { name: 'Measuring…' })).toBeDisabled();
  api.skillFit.trial = { ...api.skillFit.trial, failed: 'the agent check-code-review-none ended before it had an answer' };
  await expect(page.getByRole('status').filter({ hasText: /./ })).toContainText('was not measured: the agent', { timeout: 10_000 });
});

test('a person writes a skill for some roles, changes it and takes it away', async ({ page }) => {
  await open(page);
  await page.getByRole('button', { name: 'New skill' }).click();
  const makes = page.getByRole('dialog', { name: 'New skill' }), make = makes.getByRole('button', { name: 'Make it' });
  await expect(make).toBeDisabled();
  await makes.getByLabel('Name').fill('Accounts');
  await makes.getByLabel('When it helps').fill('Money is counted');
  await makes.getByLabel('Its text').fill('Count twice.');
  await make.click();
  await expect(makes.getByRole('alert')).toContainText('Tick a role that it comes with.');
  await makes.getByRole('checkbox', { name: 'QA Engineer' }).check();
  await make.click();
  await expect(makes).toHaveCount(0);
  expect(api.of.roles.told.at(-1)).toEqual({ project: '', name: 'Accounts', what: 'Money is counted', text: 'Count twice.', to: ['qa-engineer'] });
  await expect(page).toHaveURL(/#\/rules\/skills\/user-1$/);
  await expect(row(page, 'Accounts')).toContainText('Tried, whole text');
  await expect(row(page, 'Accounts')).toContainText('Your own');
  await expect(cell(page, 'Accounts: QA Engineer')).toBeChecked();
  await expect(one(page)).toContainText('Agenity cannot measure a skill of your own');
  await expect(one(page).getByRole('radio')).toHaveCount(2); // nothing of it, or all

  const save = one(page).getByRole('button', { name: 'Save' });
  await expect(save).toBeDisabled();
  await one(page).getByLabel('Its text').fill('Count three times.');
  await opens(page, 'Test first');
  await expect(one(page).getByRole('textbox')).toHaveCount(0);
  await expect(one(page).getByRole('button', { name: 'Remove' }), 'it came with Agenity').toHaveCount(0);
  await opens(page, 'Accounts');
  await expect(one(page).getByLabel('Its text'), 'what is being written stays').toHaveValue('Count three times.');
  await save.click();
  await expect(save).toBeDisabled();
  expect(api.of.roles.told.at(-1)).toEqual({ project: '', skill: 'user-1', text: 'Count three times.' });

  await one(page).getByRole('button', { name: 'Remove' }).click();
  const asks = page.getByRole('dialog', { name: 'Remove Accounts?' });
  await expect(asks).toContainText('It came with QA Engineer.');
  await asks.getByRole('button', { name: 'Remove', exact: true }).click();
  await expect(row(page, 'Accounts')).toHaveCount(0);
  await expect(page).toHaveURL(/#\/rules\/skills$/);
  await page.getByRole('region', { name: 'Removed' }).getByRole('button', { name: 'Bring back Accounts' }).click();
  await expect(cell(page, 'Accounts: QA Engineer')).toBeChecked();
  await expect(page.getByRole('region', { name: 'Removed' })).toHaveCount(0);

  // It is the same in all projects: in one it is only read.
  await page.goto(`${api.url}/app/?project=shop#/rules/skills/user-1`);
  await expect(one(page).getByLabel('Its text')).toHaveValue('Count three times.');
  await expect(one(page).getByLabel('Its text')).toHaveJSProperty('readOnly', true);
  await expect(page.getByRole('button', { name: 'New skill' })).toHaveCount(0);
  await expect(one(page).getByRole('button', { name: 'Remove' })).toHaveCount(0);
});

test('who may not change a rule reads the grid', async ({ page }) => {
  api.of.roles.may = api.of.roles.mayAll = false;
  await open(page, '#/rules/skills/code-review');
  await expect(cell(page, 'Test first: QA Engineer')).toBeDisabled();
  await expect(page.getByRole('button', { name: 'New skill' })).toHaveCount(0);
  await expect(page.getByRole('spinbutton')).toHaveCount(0);
  await expect(one(page).getByRole('radio', { name: 'Light' })).toBeDisabled();
  await expect(page.getByRole('checkbox', { name: /Measure a new model by itself/ })).toBeDisabled();
});

for (const [width, height] of [[1440, 900], [390, 844]] as const) for (const theme of ['light', 'dark']) test(`it fits and can be read, ${width} wide, ${theme}`, async ({ page }, info) => {
  api.of.roles.set = { '': { 'qa-engineer/skills/release': { is: 'yes', was: 'no' } } };
  const check = async (name: string) => {
    expect(await page.evaluate(() => document.documentElement.scrollWidth), `${name}: the page itself does not slide`).toBeLessThanOrEqual(width);
    const over = await page.locator('dialog[open]').count(), part = page.locator(over ? 'dialog[open]' : '[data-testid="rules"]').last();
    expect(await paleTexts(page, over ? 'dialog[open]' : '[data-testid="rules"]'), name).toEqual([]);
    if (width < 720) expect(await tooSmall(part, 'button, a, select, label, input[type="number"]'), name).toEqual([]);
    await page.screenshot({ path: info.outputPath(`${name}-${width}-${theme}.png`), animations: 'disabled' });
  };
  await open(page, '#/rules/skills', { width, height, theme });
  await expect(row(page, 'Review of a change')).toContainText('9 of 9');
  await check('skills');
  await opens(page, 'Review of a change');
  await expect(one(page)).toContainText('Measured here');
  await check('skill');
  if (width < 720) { await page.keyboard.press('Escape'); await expect(page.locator('dialog[open]'), 'the skill lies over the page here').toHaveCount(0); }
  await page.getByRole('button', { name: 'New skill' }).click();
  const makes = page.getByRole('dialog', { name: 'New skill' });
  await check('skill-new');
  for (const [name, is] of [['Name', 'Accounts'], ['When it helps', 'Money is counted'], ['Its text', 'Count twice.']]) await makes.getByLabel(name).fill(is);
  await makes.getByRole('checkbox', { name: 'QA Engineer' }).check();
  await makes.getByRole('button', { name: 'Make it' }).click();
  await expect(one(page).getByLabel('Its text')).toBeVisible();
  await check('skill-own');
});
