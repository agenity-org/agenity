// What goes along with what a person says to Agenity: where they came from (docs/adr/0019, docs/adr/0038 point 18).
import type { Page } from '@playwright/test';
import { expect, test } from './agenity';
import { openOf, toState } from './projects';

type Is = { state: { sent: { to: string; body: string; place?: object }[] } };
const place = (page: Page, name: string) => page.getByRole('tab', { name });
/** Says it in the conversation that is open, and gives what went along. */
async function says(page: Page, agenity: Is, words: string) {
  await page.getByTestId('chat-box').last().fill(words);
  await page.getByRole('button', { name: 'Send' }).last().click();
  await expect.poll(() => agenity.state.sent.at(-1)?.body).toBe(words);
  return agenity.state.sent.at(-1)!.place;
}
const ticket = (page: Page) => page.getByTestId('ticket').filter({ hasText: 'Piece 2' });

test('who hears "that" knows the place that they came from, its project and the moment', async ({ app, agenity, page }) => {
  agenity.state.courses.bookshop = openOf('shop');
  await app('/board');
  await expect(ticket(page)).toBeVisible();
  await place(page, 'Talk').click();
  expect(await says(page, agenity, 'Stop that, please.')).toEqual({ place: 'board', project: 'bookshop', before: true });
  await place(page, 'Home').click();
  await expect(page.getByTestId('project-row').first()).toBeVisible();
  await place(page, 'Talk').click();
  expect(await says(page, agenity, 'How is it going?'), 'Home shows all of them').toEqual({ place: 'home', before: true });
  await toState(page);
  await page.getByTestId('burn').last().click({ position: { x: 130, y: 90 } });
  await expect(page.getByTestId('past-bar').last()).toBeVisible();
  await page.getByRole('button', { name: 'Back', exact: true }).last().click();
  await place(page, 'Library').click();
  await page.getByRole('radio', { name: 'Mine' }).click();
  await place(page, 'Talk').click();
  const then = await says(page, agenity, 'What was this?') as { at: string };
  expect(then, 'what is their own is of no project').toEqual({ place: 'mine', before: true, at: expect.stringMatching(/^\d{4}-\d\d-\d\dT.*Z$/) });
  expect(Date.parse(then.at)).toBeLessThan(Date.now() - 3_600_000);
});

test('a ticket has to be closed before one can speak about it, and is still meant for a minute', async ({ app, agenity, page }) => {
  agenity.state.courses.bookshop = openOf('shop');
  await page.clock.install();
  await app('/board');
  const looks = async () => { await ticket(page).click(); await page.getByRole('dialog', { name: 'Piece 2' }).getByRole('button', { name: 'Close' }).click(); await expect(page.getByRole('dialog')).toHaveCount(0); };
  await looks();
  await place(page, 'Talk').click();
  expect(await says(page, agenity, 'Stop that, please.')).toEqual({ place: 'ticket', project: 'bookshop', ticket: 2, before: true });
  await place(page, 'Board').click();
  await looks();
  await place(page, 'Team').click();
  await place(page, 'Talk').click();
  expect(await says(page, agenity, 'Who is that?'), 'they went elsewhere').toEqual({ place: 'team', project: 'bookshop', before: true });
  await place(page, 'Board').click();
  await looks();
  await page.clock.fastForward(61_000);
  await place(page, 'Talk').click();
  expect(await says(page, agenity, 'What do you think?'), 'that was a while ago').toEqual({ place: 'board', project: 'bookshop', before: true });
});

test('"him" is the agent whose chat they have just read, and to that agent itself it is the place before', async ({ app, agenity, page }) => {
  await app('/team');
  await page.getByTestId('agent').filter({ hasText: 'kim' }).click();
  expect(await says(page, agenity, 'Wait a moment.')).toEqual({ place: 'team', project: 'bookshop', before: true });
  await page.getByRole('button', { name: 'Back', exact: true }).last().click();
  await place(page, 'Talk').click();
  expect(await says(page, agenity, 'Stop him.')).toEqual({ place: 'agent', agent: 'kim', before: true });
  expect(agenity.state.sent.map((m: { to: string }) => m.to)).toEqual(['kim', 'Agenity']);
});

test('what waits for the line keeps the place where it was said, and who begins in a conversation came from nowhere', async ({ app, agenity, page }) => {
  await app('/board');
  await place(page, 'Talk').click();
  await expect(page.getByTestId('chat-box').last()).toBeVisible();
  agenity.away(true);
  await page.getByTestId('chat-box').last().fill('Put this one off.');
  await page.getByRole('button', { name: 'Send' }).last().click();
  await expect(page.getByText('It waits for the line')).toBeVisible();
  await place(page, 'Library').click();
  agenity.away(false);
  await expect.poll(() => agenity.state.sent.at(-1), { timeout: 20_000 }).toMatchObject({ body: 'Put this one off.', place: { place: 'board', before: true } });
  await app('/chat/ada');
  expect(await says(page, agenity, 'Good morning.')).toBeUndefined();
});
