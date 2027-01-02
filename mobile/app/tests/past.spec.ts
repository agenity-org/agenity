// What one agent did, made and used, and the agents that are gone (docs/adr/0069, 0078, 0089).
import { expect, test } from './agenity';
import { choose, front } from './projects';

const words = (list: { allInnerTexts(): Promise<string[]> }) => list.allInnerTexts();

test('an agent opens with its chat, and what it did is one tap away, the newest part first', async ({ app, page, agenity }) => {
  await app('/agents');
  await front(page, 'chat-row').filter({ hasText: 'kim' }).click();
  await expect(page.getByRole('tab')).toHaveText(['Chat', 'Steps', 'Results', 'Record']);
  await expect(page.getByRole('tab', { name: 'Chat' })).toHaveAttribute('aria-selected', 'true');
  await expect(page.getByTestId('message')).toContainText(['Please look at the search again']);
  expect(agenity.state.asked.filter((a) => a.includes('/history')), 'nothing is asked before somebody looks').toEqual([]);
  await page.getByRole('tab', { name: 'Steps' }).click();
  const parts = page.getByTestId('part-of-steps');
  await expect(parts).toHaveCount(2);
  await expect(parts.first()).toContainText('Please look at the search again');
  await expect(parts.first().getByTestId('step')).toHaveCount(2);
  await expect(parts.first().getByTestId('step').last()).toContainText('One test is red');
  await expect(parts.last().getByTestId('step')).toHaveCount(8);
  await parts.last().getByRole('button', { name: '3 steps before' }).click();
  await expect(parts.last().getByTestId('step')).toHaveCount(11);
  await expect(page.getByText('#9 Search finds a book by its title')).toBeVisible();
  await page.getByRole('link', { name: /#9/ }).click();
  await expect(page).toHaveURL(/\/ticket\?.*number=9/);
});

test('what it made and used, and what is known of it, each stand in a part of their own', async ({ app, page }) => {
  await app('/chat/kim?view=results');
  await expect(page.getByTestId('made')).toHaveCount(2);
  expect((await words(page.getByTestId('made')))[0]).toMatch(/search\/books\.go[\s\S]*File/);
  await expect(page.getByTestId('made').last()).toContainText('#12 · Letters with accents');
  await expect(page.getByText('9 times'), 'what it used most stands first').toBeVisible();
  await expect(page.getByText(/1 failed/)).toBeVisible();
  await page.getByRole('tab', { name: 'Record' }).click();
  const known = page.getByTestId('known');
  await expect(known.filter({ hasText: 'Ordered by' })).toContainText('ada');
  await expect(known.filter({ hasText: 'Program' })).toContainText('Claude Code · claude-opus-5-6');
  await expect(known.filter({ hasText: 'Subscription' })).toContainText('That of Grace');
  await expect(known.filter({ hasText: 'Runs in' })).toContainText('This computer');
  await expect(page.getByText('You read it, and load it as a file, in Agenity on your computer.')).toBeVisible();
  await page.getByRole('button', { name: /Took over from/ }).click();
  await expect(page).toHaveURL(/\/agent\/id-old/);
  await expect(page.getByTestId('known').filter({ hasText: 'Ended' })).toBeVisible();
});

test('who writes while the steps are open writes to this agent, and sees the chat', async ({ app, page, agenity }) => {
  await app('/chat/kim?view=steps');
  await expect(page.getByTestId('part-of-steps').first()).toBeVisible();
  await page.getByTestId('chat-box').fill('Take the accents too');
  await page.getByRole('button', { name: 'Send' }).click();
  await expect(page.getByRole('tab', { name: 'Chat' })).toHaveAttribute('aria-selected', 'true');
  await expect(page.getByTestId('message').filter({ hasText: 'Take the accents too' })).toBeVisible();
  expect(agenity.state.sent.at(-1)).toMatchObject({ to: 'kim', body: 'Take the accents too' });
});

test('new steps come while one looks', async ({ app, page, agenity }) => {
  await app('/chat/kim?view=steps');
  await expect(page.getByTestId('part-of-steps')).toHaveCount(2);
  agenity.state.past['id-kim'].steps.push({ n: 16, at: new Date().toISOString(), kind: 'told', by: 'ada', title: 'And the letters with a tail.' });
  agenity.news();
  await expect(page.getByTestId('part-of-steps')).toHaveCount(3, { timeout: 15_000 });
  await expect(page.getByTestId('part-of-steps').first()).toContainText('And the letters with a tail.');
});

test('a program that tells nothing, an agent of somebody else and one that is not there say so in one sentence', async ({ app, page }) => {
  await app('/chat/noor?view=steps');
  await expect(page.getByText('Its program tells nothing about its steps.', { exact: false })).toBeVisible();
  await app('/agent/id-mia');
  await expect(page.getByText('What it did is read by Grace alone.')).toBeVisible();
  await page.getByRole('tab', { name: 'Record' }).click();
  await expect(page.getByTestId('known').filter({ hasText: 'Ordered by' })).toContainText('Grace');
  await app('/agent/never');
  await expect(page.getByText('There is no such agent').last()).toBeVisible();
});

test('Agenity itself has its chat and on what it runs', async ({ app, page }) => {
  await app('/chat/Agenity');
  await expect(page.getByRole('tab')).toHaveText(['Chat', 'Record']);
  await page.getByRole('tab', { name: 'Record' }).click();
  await expect(page.getByTestId('known').first()).toContainText('claude-opus-5-6');
  await expect(page.getByTestId('known').last()).toContainText('Claude 1');
});

test('who is gone is found with the one filter', async ({ app, page, agenity }) => {
  await app('/agents');
  await choose(page, 'State', 'Finished');
  const gone = front(page, 'finished');
  await expect(gone).toHaveCount(3);
  await expect(gone.first(), 'the newest stands first').toContainText('Morning look');
  await expect(gone.first()).toContainText('It did not work');
  await expect(gone.nth(1)).toContainText('The search reads the titles.');
  agenity.state.chats.splice(1);
  await gone.nth(1).click();
  await expect(page.getByRole('tab')).toHaveText(['Steps', 'Results', 'Record']);
  await expect(page.getByTestId('part-of-steps')).toContainText('By itself');
});

test('an Agenity from before has the chat of an agent alone, and no finished ones', async ({ app, page, agenity }) => {
  agenity.state.before = true;
  await app('/chat/kim');
  await expect(page.getByTestId('message')).toContainText(['Please look at the search again']);
  await expect(page.getByRole('tab')).toHaveCount(0);
  await app('/agents');
  await expect(front(page, 'chat-row')).toHaveCount(4);
  await front(page, 'filter').click();
  await page.getByTestId('filter-list').getByRole('button', { name: /^State/ }).click();
  await expect(page.getByTestId('filter-row').filter({ hasText: 'Stopped' })).toBeVisible();
  await expect(page.getByTestId('filter-row').filter({ hasText: 'Finished' })).toHaveCount(0);
});
