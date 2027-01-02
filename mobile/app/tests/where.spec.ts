// What goes along with what a person says to Agenity: where they came from (docs/adr/0019, docs/adr/0038 point 18).
import type { Page } from '@playwright/test';
import library from '../../../web/src/words/artifacts.js';
import { expect, test } from './agenity';
import { choose, front, openOf, toState } from './projects';

type Is = { state: { sent: { to: string; body: string; place?: object }[] } };
const place = (page: Page, name: string) => page.getByRole('tab', { name });
const back = (page: Page) => page.getByRole('button', { name: 'Back', exact: true }).last().click();
/** To the conversation with Agenity itself, from whatever place is in front. */
const talk = async (page: Page) => { await place(page, 'Agents').click(); await page.getByTestId('chat-row').first().click(); await expect(page.getByTestId('chat-box').last()).toBeVisible(); };
/** Says it in the field at the foot of a place. */
async function saysThere(page: Page, agenity: Is, words: string) {
  await front(page, 'field-box').fill(words);
  await front(page, 'field').getByRole('button', { name: 'Send' }).click();
  await expect.poll(() => agenity.state.sent.at(-1)?.body).toBe(words);
  return agenity.state.sent.at(-1)!.place;
}
/** Says it in the conversation that is open, and gives what went along. */
async function says(page: Page, agenity: Is, words: string) {
  await page.getByTestId('chat-box').last().fill(words);
  await page.getByRole('button', { name: 'Send' }).last().click();
  await expect.poll(() => agenity.state.sent.at(-1)?.body).toBe(words);
  return agenity.state.sent.at(-1)!.place;
}
const ticket = (page: Page) => page.getByTestId('ticket').filter({ hasText: 'Piece 2' });

test('who hears "that" knows the place where it is said, its project and the moment', async ({ app, agenity, page }) => {
  agenity.state.courses.bookshop = openOf('shop');
  await app('/board');
  await expect(ticket(page)).toBeVisible();
  expect(await saysThere(page, agenity, 'Stop that, please.')).toEqual({ place: 'board', project: 'bookshop' });
  expect(await says(page, agenity, 'And tell me why.'), 'the conversation has opened from there').toEqual({ place: 'board', project: 'bookshop', before: true });
  await back(page);
  await place(page, 'Home').click();
  await expect(page.getByTestId('project-row').first()).toBeVisible();
  expect(await saysThere(page, agenity, 'How is it going?'), 'Home shows all of them').toEqual({ place: 'home' });
  await back(page);
  await toState(page);
  await page.getByTestId('burn').last().click({ position: { x: 130, y: 90 } });
  await expect(page.getByTestId('past-bar').last()).toBeVisible();
  await back(page);
  await place(page, 'Library').click();
  await choose(page, library.levels, library.level.mine);
  await expect(page).toHaveURL(/part=memory/);
  const then = await saysThere(page, agenity, 'What was this?') as { at: string };
  expect(then, 'what is their own is of no project').toEqual({ place: 'mine', at: expect.stringMatching(/^\d{4}-\d\d-\d\dT.*Z$/) });
  expect(Date.parse(then.at)).toBeLessThan(Date.now() - 3_600_000);
});

test('a ticket has to be closed before one can speak about it, and is still meant for a minute', async ({ app, agenity, page }) => {
  agenity.state.courses.bookshop = openOf('shop');
  await page.clock.install();
  await app('/board');
  const looks = async () => { await ticket(page).click(); await page.getByRole('dialog', { name: 'Piece 2' }).getByRole('button', { name: 'Close' }).click(); await expect(page.getByRole('dialog')).toHaveCount(0); };
  await looks();
  expect(await saysThere(page, agenity, 'Stop that, please.')).toEqual({ place: 'ticket', project: 'bookshop', ticket: 2 });
  await back(page);
  await looks();
  await talk(page);
  expect(await says(page, agenity, 'Who is that?'), 'they went elsewhere').toEqual({ place: 'agents', before: true });
  await back(page);
  await place(page, 'Board').click();
  await looks();
  await page.clock.fastForward(61_000);
  expect(await saysThere(page, agenity, 'What do you think?'), 'that was a while ago').toEqual({ place: 'board', project: 'bookshop' });
});

test('"him" is the agent whose chat they have just read, and to that agent itself it is the place before', async ({ app, agenity, page }) => {
  await app('/agents');
  await page.getByTestId('chat-row').filter({ hasText: 'kim' }).click();
  expect(await says(page, agenity, 'Wait a moment.')).toEqual({ place: 'agents', before: true });
  await back(page);
  expect(await saysThere(page, agenity, 'Stop him.')).toEqual({ place: 'agent', agent: 'kim' });
  expect(agenity.state.sent.map((m: { to: string }) => m.to)).toEqual(['kim', 'Agenity']);
});

test('what waits for the line keeps the place where it was said, and who begins in a conversation came from nowhere', async ({ app, agenity, page }) => {
  await app('/library');
  await expect(front(page, 'field-box')).toBeVisible();
  agenity.away(true);
  await front(page, 'field-box').fill('Put this one off.');
  await front(page, 'field').getByRole('button', { name: 'Send' }).click();
  await expect(page.getByText('It waits for the line')).toBeVisible();
  await back(page);
  await place(page, 'Board').click();
  agenity.away(false);
  await expect.poll(() => agenity.state.sent.at(-1), { timeout: 20_000 }).toMatchObject({ body: 'Put this one off.', place: { place: 'library' } });
  await app('/chat/ada');
  expect(await says(page, agenity, 'Good morning.')).toBeUndefined();
});
