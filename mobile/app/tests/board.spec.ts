// Board as the page shows it (docs/adr/0067, 0082, 0089): the backlog, the sprint with its columns, the eight steps, and what has no points.
// Nothing is changed there on a phone (docs/adr/0038).
import type { Page } from '@playwright/test';
import { expect, test, type Agenity } from './agenity';
import { NOW } from './numbers';
import { choose, front } from './projects';
import { STEPS, tables } from './tables';

type Opens = (path?: string) => Promise<Page>;
async function board(app: Opens, page: Page, { state }: Agenity, part = '', more = {}) {
  tables(state, more);
  await page.clock.setFixedTime(NOW);
  await app(`/board${part && `?part=${part}`}`);
  await expect(front(page, part || 'backlog')).toBeVisible();
}
const row = (page: Page, n: number) => front(page, 'ticket-row').filter({ hasText: `#${n}` });
const tab = (page: Page, name: RegExp) => page.getByRole('radio', { name }).or(page.getByRole('tab', { name })).filter({ visible: true });

test('the backlog: how far the whole is, and what comes in which order', async ({ app, agenity, page }) => {
  await board(app, page, agenity);
  await expect(front(page, 'whole')).toContainText('8 of 40 points done');
  for (const says of ['This sprint 16', 'Ready, with points 10', 'Not estimated, a guess 6']) await expect(front(page, 'whole')).toContainText(says);
  const parts = front(page, 'backlog-part');
  await expect(parts).toHaveCount(3);
  await expect(parts.nth(0)).toContainText('3 tickets, 16 points');
  await expect(row(page, 7), 'what waits for the person says so').toContainText('Waits for you');
  await expect(row(page, 9)).toContainText('kim');
  await expect(row(page, 2), 'what is done stands there when one asks for it').toHaveCount(0);
  await expect(tab(page, /^Backlog/)).toContainText('7');
  await expect(tab(page, /^Estimate/)).toContainText('2');
});

test('the one filter has the kinds of the board, and the page has no choice of its own', async ({ app, agenity, page }) => {
  await board(app, page, agenity);
  await choose(page, 'Kind', 'Bug');
  await expect(front(page, 'ticket-row')).toHaveCount(1);
  await expect(row(page, 8)).toBeVisible();
  await expect(front(page, 'filter'), 'the filter says that there is more than the project').toContainText('+1');
  await choose(page, 'Kind', 'Every kind');
  await choose(page, 'Show', 'Done');
  await expect(row(page, 2)).toBeVisible();
  await expect(front(page, 'ticket-row')).toHaveCount(2);
  await choose(page, 'Show', 'Open');
  await front(page, 'filter').click();
  await page.getByTestId('filter-row').filter({ hasText: 'By epic' }).click();
  await expect(front(page, 'epic')).toHaveCount(3);
  await expect(front(page, 'epic').first()).toContainText('Orders with a time');
  await expect(front(page, 'epic').first()).toContainText('A guest orders and comes when it is ready.');
  await front(page, 'epic').nth(1).getByRole('button').first().click();
  await expect(row(page, 12), 'one epic at a time').toBeVisible();
  await expect(row(page, 11)).toHaveCount(0);
});

test('the sprint: what it promised, and the columns with what it has', async ({ app, agenity, page }) => {
  await board(app, page, agenity, 'sprint');
  await expect(front(page, 'sprint-now')).toContainText('This sprint, until');
  await expect(front(page, 'sprint-now')).toContainText('What it promises3 of 19 points proven');
  await expect(front(page, 'sprint-now')).toContainText('Order bread and choose a time');
  const lane = (name: string) => front(page, 'lane').filter({ has: page.getByRole('heading', { name, exact: true }) });
  await expect(lane('In work').getByTestId('ticket')).toHaveCount(2);
  await expect(lane('Ready').getByTestId('ticket'), 'what is not in the sprint stands in the backlog').toHaveCount(0);
  await choose(page, 'Tickets', 'Every ticket');
  await expect(lane('Ready').getByTestId('ticket')).toHaveCount(2);
  await front(page, 'sprints-past').getByRole('button').first().click();
  await expect(page.getByRole('heading', { name: /^The sprint from / })).toBeVisible();
  await expect(page.getByRole('dialog')).toContainText('What is done in another way since then?');
});

test('the pipeline: each ticket that is on its way, with its eight steps', async ({ app, agenity, page }) => {
  await board(app, page, agenity, 'pipeline');
  await expect(front(page, 'where-runs')).toContainText('The cluster in the hall');
  await expect(front(page, 'where-runs')).toContainText('Gitea');
  const way = front(page, 'on-way');
  await expect(way).toHaveCount(4);
  await expect(way.first(), 'what waits for the person stands first').toHaveAccessibleName(/^Order bread and choose a time, #7\. Built: done, Checks: done, Security: done, Second reader: done, Merged: done, Test place: done, Proven: waits for you/);
  await expect(way.filter({ hasText: '#9' })).toHaveAccessibleName(/Checks: failed/);
  await expect(front(page, 'checks')).toContainText('the time of a closed day was offered');
  await expect(front(page, 'pipeline').getByRole('button', { name: /again/i }), 'a phone asks for no check').toHaveCount(0);
});

test('a project that has no checks and no release says so at each step', async ({ app, agenity, page }) => {
  await board(app, page, agenity, 'pipeline', { steps: STEPS.filter((s) => !['safe', 'tried', 'rolled_out'].includes(s)) });
  await expect(front(page, 'step-safe').first()).toContainText('no security yet');
  await expect(front(page, 'where-runs')).toContainText('no release yet');
});

test('what has no points, and what agents have sized alone', async ({ app, agenity, page }) => {
  await board(app, page, agenity, 'estimate');
  await expect(row(page, 12)).toBeVisible();
  await expect(row(page, 13)).toBeVisible();
  await expect(row(page, 10)).toBeVisible();
  await expect(front(page, 'ticket-row')).toHaveCount(3);
});

test('a ticket says all that the page says of it, and changes nothing', async ({ app, agenity, page }) => {
  await board(app, page, agenity);
  await row(page, 7).click();
  const sheet = page.getByRole('dialog');
  await expect(sheet).toContainText('Ticket 7 of bookshop, story, 8 points');
  await expect(sheet).toContainText('Epic: Orders with a time');
  await expect(sheet.getByTestId('way').getByRole('listitem').filter({ has: page.getByText('Proven', { exact: true }) })).toContainText('waits for you');
  await sheet.getByTestId('way-safe').getByRole('button').click();
  await expect(sheet.getByTestId('way-safe')).toContainText('None, in 31 libraries');
  await sheet.getByTestId('way-read').getByRole('button').click();
  await expect(sheet.getByTestId('way-read')).toContainText('ada');
  await expect(sheet.getByTestId('poker')).toContainText('The hours of the bakery were not in my count.');
  await expect(sheet.getByTestId('poker')).not.toContainText('One page and a list.');
  await sheet.getByRole('button', { name: 'The first cards and their reasons' }).click();
  await expect(sheet.getByTestId('poker')).toContainText('One page and a list.');
  for (const says of ['GPT 5.5', 'Orders with a time', 'The times come from the hours of the bakery.']) await expect(sheet).toContainText(says);
  for (const name of [/Move/, /It works/, /Say a size/, /Deal/]) await expect(sheet.getByRole('button', { name })).toHaveCount(0);
});

test('a step that failed is open, with the check that failed', async ({ app, agenity, page }) => {
  await board(app, page, agenity);
  await row(page, 9).click();
  await expect(page.getByTestId('way-checked')).toContainText('the time of a closed day was offered');
  await expect(page.getByRole('dialog')).toContainText('Second time.');
});

test('a project without a board, one without tickets, and a board that cannot be read', async ({ app, agenity, page }) => {
  tables(agenity.state, { cards: [], epics: [], sprint: undefined });
  await app('/board');
  await expect(page.getByText('No tickets yet').filter({ visible: true }).first()).toBeVisible();
  await expect(tab(page, /^Sprint/)).toHaveCount(0);
  agenity.state.boards = {};
  await page.reload();
  await expect(page.getByText('This project has no board').filter({ visible: true })).toBeVisible();
  agenity.state.boards = { bookshop: 'fails' };
  await page.reload();
  await expect(page.getByText('The daemon does not answer now.').filter({ visible: true })).toBeVisible();
  tables(agenity.state);
  await page.getByRole('button', { name: 'Try again' }).filter({ visible: true }).click();
  await expect(row(page, 7)).toBeVisible();
});

test('an Agenity that does not give its board to a phone has the columns of before', async ({ app, page }) => {
  await app('/board');
  await expect(front(page, 'ticket').first()).toBeVisible();
  await expect(tab(page, /^Pipeline/)).toHaveCount(0);
});
