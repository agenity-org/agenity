// The skills on the page Rules (docs/adr/0079): which ones come with which role, and how much a model is told of each one: what was measured, what a
// person chooses, a measurement. The answers of the daemon are made up.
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
      { program: 'opencode', model: 'deepseek/deepseek-flash', fits: { tdd: { level: 'full', by: '' }, 'code-review': { level: 'light', by: 'here', on: '2026-03-09', counts } } },
      { program: 'claude-code', model: 'claude-opus-5-6', fits: { tdd: { level: 'none', by: 'agenity', on: '2026-01-01', why: 'Its maker advises it.' }, 'code-review': { level: 'none', by: 'agenity', on: '2026-01-01', why: 'Its maker advises it.' } } },
    ],
  };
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
  await tells(page, 'People');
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
  await open(page);
  await expect(row(page, 'Review of a change')).toContainText('Light. Faults found: 9 of 9 with it, 5 without');
  await expect(row(page, 'Token economy')).toContainText('The same for every model');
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
  await opens(page, 'Token economy');
  await expect(one(page)).toContainText('Look with agenity.economy.');
  await expect(one(page).getByRole('radio')).toHaveCount(0);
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

test('who may not change a rule reads the grid', async ({ page }) => {
  api.of.roles.may = api.of.roles.mayAll = false;
  await open(page, '#/rules/skills/code-review');
  await expect(cell(page, 'Test first: QA Engineer')).toBeDisabled();
  await expect(one(page).getByRole('radio', { name: 'Light' })).toBeDisabled();
  await expect(page.getByRole('checkbox', { name: /Measure a new model by itself/ })).toBeDisabled();
});

for (const [width, height] of [[1440, 900], [390, 844]] as const) for (const theme of ['light', 'dark']) test(`it fits and can be read, ${width} wide, ${theme}`, async ({ page }, info) => {
  api.of.roles.set = { '': { 'qa-engineer/skills/release': { is: 'yes', was: 'no' } } };
  const check = async (name: string) => {
    expect(await page.evaluate(() => document.documentElement.scrollWidth), `${name}: the page itself does not slide`).toBeLessThanOrEqual(width);
    const over = await page.locator('dialog[open]').count(), part = page.locator(over ? 'dialog[open]' : '[data-testid="rules"]').last();
    expect(await paleTexts(page, over ? 'dialog[open]' : '[data-testid="rules"]'), name).toEqual([]);
    if (width < 720) expect(await tooSmall(part, 'button, a, select, label'), name).toEqual([]);
    await page.screenshot({ path: info.outputPath(`${name}-${width}-${theme}.png`), animations: 'disabled' });
  };
  await open(page, '#/rules/skills', { width, height, theme });
  await expect(row(page, 'Review of a change')).toContainText('9 of 9');
  await check('skills');
  await opens(page, 'Review of a change');
  await expect(one(page)).toContainText('Measured here');
  await check('skill');
});
