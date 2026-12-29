// How much a model is told of a skill: what was measured, what a person chooses, a measurement.
import { test, expect, type Page } from '@playwright/test';
import { agent, standIn, type StandIn } from './stand-in';
import { paleTexts } from './contrast';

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

async function open(page: Page, theme = 'light') {
  await page.addInitScript((t) => { localStorage.setItem('chepherd-theme', t); localStorage.setItem('chepherd-token', 'x'); }, theme);
  await page.goto(api.url + '/app/#work');
  await page.getByLabel(/^(Account menu|More controls)$/).click();
  await page.getByRole('menuitem', { name: 'Settings' }).click();
  await page.getByRole('button', { name: 'Skills' }).click();
}
const skill = (page: Page, name: string) => page.getByRole('listitem', { name });

for (const theme of ['light', 'dark']) {
  test(`what a model is told, and why (${theme})`, async ({ page }, info) => {
    await open(page, theme);
    const review = skill(page, 'Review of a change');
    await expect(review).toContainText('Each finding names the file and the line.');
    await expect(review.getByRole('radio', { name: 'Light' })).toBeChecked();
    await expect(review).toContainText('Measured here on March 9, 2026.');
    await expect(skill(page, 'Test first')).toContainText('Agenity has no exercise for this skill yet');
    await expect(skill(page, 'Token economy').getByRole('radio')).toHaveCount(0);
    await review.getByText('The texts and what was measured').click();
    await expect(review.getByRole('row', { name: /^Nothing more/ })).toContainText('5 of 9');
    expect(await paleTexts(page, '.skills')).toEqual([]);
    await page.screenshot({ path: info.outputPath(`project-skills-${theme}.png`) });
    await page.getByLabel('Model', { exact: true }).selectOption({ label: 'claude-opus-5-6 on claude-code' });
    await expect(review.getByRole('radio', { name: 'Nothing more' })).toBeChecked();
    await expect(review).toContainText('Its maker advises it.');
  });
}

test('a person chooses, takes it back, and lets Agenity measure', async ({ page }) => {
  await open(page);
  const review = skill(page, 'Review of a change');
  await review.getByText('Whole text', { exact: true }).first().click();
  await expect(review).toContainText('You chose this on March 10, 2026.');
  await review.getByRole('button', { name: 'Take it back' }).click();
  await expect(review.getByRole('button', { name: 'Take it back' })).toHaveCount(0);
  await page.getByRole('checkbox', { name: /Measure a new model by itself/ }).uncheck();
  expect(api.skillFit.checks).toBe(false);
  await page.getByRole('button', { name: 'Measure now' }).click();
  await expect(page.getByRole('status')).toContainText('deepseek-flash is measured now, part 1 of 3.');
  await expect(page.getByRole('button', { name: 'Measuring…' })).toBeDisabled();
  api.skillFit.trial = { ...api.skillFit.trial, failed: 'the agent check-code-review-none ended before it had an answer' };
  await expect(page.getByRole('status')).toContainText('was not measured: the agent', { timeout: 10_000 });
});

test('the skills fit on a phone', async ({ page }, info) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await open(page);
  await expect(skill(page, 'Test first')).toBeVisible();
  await page.screenshot({ path: info.outputPath('project-skills-phone.png') });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
});
