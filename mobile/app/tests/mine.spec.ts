// What is the person's own (docs/adr/0042), on the phone: their sentences, where each holds, what they kept, and "Forget it"
// that means it. The words are the page's.
import type { Page } from '@playwright/test';
import library from '../../../web/src/words/artifacts.js';
import t from '../../../web/src/words/mine.js';
import { expect, test } from './agenity';
import { choose, ownOf } from './projects';

const row = (page: Page, text: string) => page.getByTestId('mine-row').filter({ hasText: text });
const sheet = (page: Page) => page.getByRole('dialog');

test('Mine is one of the three that the filter of the Library has: what they said and where it holds, what they kept, and where it lies', async ({ app, agenity, page }) => {
  agenity.state.mine = ownOf();
  agenity.state.mineIs = { place: 'beside', off: false, shared: ['garden-sensors'], several: true };
  await app('/library');
  await choose(page, library.levels, library.level.mine);
  await expect(page.getByRole('heading', { name: t.title })).toBeVisible();
  await expect(page.getByRole('tablist', { name: 'Project' }), 'it is about no project').toHaveCount(0);
  await expect(page.getByRole('heading', { name: 'In all your projects' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Only in bookshop' })).toBeVisible();
  await expect(row(page, 'Write prices without cents.')).toContainText('Said to ada, 30 minutes ago');
  await expect(row(page, 'Ask me before')).toContainText(/Said to kim, .* · Changed by you/);
  await expect(row(page, 'The drawing of the order page.')).toContainText(/Shown by kim, .* · 1 file/);
  await expect(page.getByText(t.shared('garden-sensors', 1))).toBeVisible();
  await expect(page.getByText(t.lies.beside)).toBeVisible();
  await expect(page.getByText(t.others)).toBeVisible();
  // To destroy all of it, or to carry it away, is no matter of a phone that somebody can find open.
  await expect(page.getByText('open Agenity on your computer', { exact: false })).toBeVisible();
  for (const name of [t.along, t.all]) await expect(page.getByRole('button', { name })).toHaveCount(0);
  await page.reload();
  await expect(page.getByRole('heading', { name: t.title }), 'it has an address').toBeVisible();
  expect(await page.evaluate(() => JSON.stringify(localStorage)), 'nothing of it is written down on the phone').not.toContain('without cents');
});

test('a sentence is written down, gets other words, and holds somewhere else', async ({ app, agenity, page }) => {
  await app('/library?whose=mine&part=memory');
  await expect(page.getByRole('heading', { name: t.none })).toBeVisible();
  await page.getByRole('button', { name: t.add }).click();
  await expect(page.getByRole('button', { name: t.save })).toBeDisabled();
  await page.getByRole('textbox', { name: t.sentence }).fill('  No cents, please.  ');
  await page.getByRole('button', { name: t.holds }).click();
  await page.getByRole('radio', { name: 'Only in bookshop' }).click();
  agenity.state.refuses = 'This project has no repository at a Git server.';
  await page.getByRole('button', { name: t.save }).click();
  await expect(page.getByText('This project has no repository at a Git server.')).toBeVisible();
  await expect(page.getByRole('textbox', { name: t.sentence }), 'what was written stays').toHaveValue('  No cents, please.  ');
  agenity.state.refuses = '';
  await page.getByRole('button', { name: t.save }).click();
  await expect(page.getByText(t.saved)).toBeVisible();
  await expect(row(page, 'No cents, please.')).toContainText('Written here, just now');
  await expect(page.getByRole('heading', { name: 'Only in bookshop' })).toBeVisible();

  await row(page, 'No cents, please.').click();
  await expect(sheet(page).getByRole('heading', { name: t.one })).toBeVisible();
  await expect(sheet(page).getByRole('button', { name: 'Go to the message' }), 'it was said in none').toHaveCount(0);
  await sheet(page).getByRole('button', { name: t.holds }).click();
  await sheet(page).getByRole('radio', { name: t.everywhere }).click();
  await expect(sheet(page).getByText(t.saved)).toBeVisible();
  await expect(sheet(page).getByRole('button', { name: t.holds })).toContainText(t.everywhere);
  await sheet(page).getByRole('button', { name: t.change }).click();
  const field = page.getByRole('textbox', { name: t.sentence });
  await expect(field).toHaveValue('No cents, please.');
  await field.fill('Prices without cents.');
  await page.getByRole('button', { name: t.save }).click();
  await expect(row(page, 'Prices without cents.')).toContainText(t.changed);
  await expect(page.getByRole('heading', { name: t.everywhere })).toBeVisible();
  const id = agenity.state.mine[0].id, sent = agenity.state.mineSent;
  expect(sent).toEqual([['POST', '', { text: 'No cents, please.', team: 'bookshop' }], ['POST', '', { text: 'No cents, please.', team: 'bookshop' }], ['PATCH', id, { team: '' }], ['PATCH', id, { text: 'Prices without cents.' }]]);
});

test('"Forget it" takes a second tap, and then says what went and what Agenity could not reach', async ({ app, agenity, page }) => {
  agenity.state.mine = ownOf();
  await app('/library?whose=mine&part=memory');
  await row(page, 'Write prices without cents.').click();
  await sheet(page).getByRole('button', { name: t.forget, exact: true }).click();
  await expect(sheet(page).getByRole('heading', { name: t.forgetSure })).toBeVisible();
  expect(agenity.state.mineSent, 'one tap forgets nothing').toEqual([]);
  await sheet(page).getByRole('button', { name: t.keepIt }).click();
  await expect(sheet(page).getByRole('heading', { name: t.one })).toBeVisible();
  await sheet(page).getByRole('button', { name: t.forget, exact: true }).click();
  agenity.state.refuses = 'This did not work. The log says why.';
  await sheet(page).getByRole('button', { name: t.forgetYes }).click();
  await expect(sheet(page).getByText(t.notForgotten)).toBeVisible();
  agenity.state.refuses = '';
  await sheet(page).getByRole('button', { name: t.forgetYes }).click();
  await expect(page.getByTestId('receipt')).toContainText('1 thing is gone here');
  for (const what of ['conversation', 'maker', 'copies'] as const) await expect(page.getByTestId('receipt')).toContainText(t.stay[what]);
  await sheet(page).getByRole('button', { name: t.good }).click();
  await expect(sheet(page)).toHaveCount(0);
  await expect(row(page, 'Write prices without cents.')).toHaveCount(0);
  await expect(page.getByTestId('mine-row')).toHaveCount(2);

  // What they kept: its words, and that its file is looked at on the computer. Another device can have been faster.
  await row(page, 'The drawing').click();
  await expect(sheet(page).getByRole('heading', { name: t.kept })).toBeVisible();
  await expect(sheet(page)).toContainText('order.html. One file belongs to it. Open Agenity on your computer to look at it.');
  await expect(sheet(page).getByRole('button', { name: t.change })).toHaveCount(0);
  await app('/own?id=own-a');
  await expect(sheet(page).getByText(t.notThereWhy)).toBeVisible();
});

test('from a sentence one gets to the message in which it was said', async ({ app, agenity, page }) => {
  agenity.state.mine = ownOf();
  await app('/library?whose=mine&part=memory');
  await row(page, 'Write prices without cents.').click();
  await sheet(page).getByRole('button', { name: 'Go to the message' }).click();
  await expect(page).toHaveURL(/\/chat\/ada\?at=m4$/);
  await expect(page.getByText('Good. Keep the pages light, please.')).toBeInViewport();
  await expect(sheet(page)).toHaveCount(0);
});

test('with many of them one looks for one in one\'s own words', async ({ app, agenity, page }) => {
  agenity.state.mine = [...ownOf(), ...Array.from({ length: 5 }, (_, i) => ({ id: `own-x${i}`, kind: 'said', text: `A wish, number ${i + 1}.`, at: new Date().toISOString() }))];
  agenity.state.mineFinds = {
    prices: { results: [{ id: 'own:own-a@1#0', text: 'Write prices without cents.' }, { id: 'own:own-c@1#p_3', text: 'The total price', parts: [{ text: 'The total ' }, { text: 'price', hit: true }] }] },
    'the weather': { results: [], near: [{ id: 'own:own-b@1#0', text: 'Ask me before' }] },
  };
  await app('/library?whose=mine&part=memory');
  const ask = async (words: string) => { await page.getByRole('textbox', { name: t.ask }).fill(words); await page.getByRole('button', { name: 'Send' }).first().click(); };
  const found = (label: string) => page.getByRole('list', { name: label }).getByTestId('mine-row');
  await ask('prices');
  await expect(found(t.found)).toHaveCount(2);
  await expect(found(t.found).first()).toContainText(`${t.everywhere} · Said to ada`);
  await expect(page.getByRole('list', { name: t.found }), 'the passage of what they kept').toContainText('The total price');
  await ask('the weather');
  await expect(page.getByRole('heading', { name: t.nothing })).toBeVisible();
  await page.getByRole('button', { name: t.near }).click();
  await expect(found(t.near)).toHaveCount(1);
});

test('off the record is one tap, and stays to be read', async ({ app, agenity, page }) => {
  await app('/library?whose=mine&part=memory');
  const off = page.getByRole('button', { name: t.off });
  await expect(page.getByText(t.offHow)).toBeVisible();
  await off.click();
  await expect(page.getByText(t.isOff)).toBeVisible();
  await expect(off).toHaveAttribute('aria-pressed', 'true');
  expect(agenity.state.mineIs.off).toBe(true);
  await off.click();
  await expect(page.getByText(t.offHow)).toBeVisible();
});

test('Home says how much they have kept, and leads there', async ({ app, agenity, page }) => {
  agenity.state.mine = ownOf();
  await app('/');
  await expect(page.getByTestId('waits-for-you')).toBeVisible();
  await expect(page.getByRole('button', { name: /^Kept for you/ }), 'nothing yet').toHaveCount(0);
  for (const home of Object.values(agenity.state.homes)) home.kept = 1;
  agenity.news();
  await page.getByRole('button', { name: 'Kept for you: 1' }).click();
  await expect(page.getByRole('tab', { name: 'Library' })).toHaveAttribute('aria-selected', 'true');
  await expect(row(page, 'The drawing')).toBeVisible();
});

test('under a message stands what was noted of it, and one tap takes it back', async ({ app, agenity, page }) => {
  agenity.state.mine = ownOf();
  const m = agenity.state.said.ada.find((x) => x.id === 'm4');
  m.noted = [{ id: 'own-a', text: 'Keep the pages light, please.', project: 'https://git.example/ada/bookshop', team: 'bookshop' }];
  await app('/chat/ada');
  const noted = page.getByTestId('noted');
  await expect(noted).toContainText('Noted for bookshop: “Keep the pages light, please.”');
  // The chat is kept on the phone for the time without a line. What was noted of the person is not.
  const onPhone = () => page.evaluate(() => JSON.stringify(localStorage));
  await expect.poll(onPhone).toContain('Keep the pages light');
  expect(await onPhone()).not.toContain('own-a');
  await noted.getByRole('button', { name: t.widen }).click();
  await expect(noted).toContainText('Noted for all your projects: “Keep the pages light, please.”');
  await expect(noted.getByRole('button', { name: t.widen })).toHaveCount(0);
  await noted.getByRole('button', { name: t.takeBack }).click();
  await expect(noted).toHaveCount(0);
  await expect(page.getByText(t.tookBack)).toBeVisible();
  await expect(page.getByText('Good. Keep the pages light, please.'), 'the message stays').toBeVisible();
  expect(agenity.state.mineSent).toEqual([['PATCH', 'own-a', { team: '' }], ['DELETE', 'own-a', {}]]);
});

const SECRET = 'The password of the shop is sunflower.';
const LOOKS = 'This looks like a password, a key or the number of a card. Agenity never notes or keeps one. Passwords and keys belong in the settings of an agent, under “Keys of this installation”.';

test('a password is not noted: under that message stands why, and the phone does not write down which one it is', async ({ app, agenity, page }) => {
  const m = agenity.state.said.ada.findLast((x: any) => x.by_person)!;
  m.body = SECRET;
  await app('/chat/ada');
  await expect(page.getByText(SECRET)).toBeVisible();
  await expect(page.getByTestId('not-noted')).toHaveCount(0);
  m.not_noted = true;
  agenity.news();
  await expect(page.getByTestId('message').filter({ hasText: SECRET }).getByTestId('not-noted')).toHaveText(t.notNoted);
  await expect(page.getByTestId('not-noted')).toHaveCount(1);
  await expect.poll(() => page.evaluate(() => JSON.stringify(Object.values(localStorage))), 'the chat is kept for the time without a line').toContain('sunflower');
  expect(await page.evaluate(() => JSON.stringify(Object.values(localStorage)))).not.toContain('not_noted');
});

test('while they speak off the record each conversation says so where they write, and one tap ends it', async ({ app, agenity, page }) => {
  await app('/chat/ada');
  const line = page.getByTestId('off-the-record').filter({ visible: true });
  await expect(page.getByTestId('message').first()).toBeVisible();
  await expect(line).toHaveCount(0);
  agenity.state.mineIs.off = true; // on another device
  agenity.news();
  await expect(line).toContainText(t.offHere);
  agenity.state.refuses = 'What you have here is all still there, but its key cannot be opened now. The log says why.';
  await line.getByRole('button', { name: t.offEnds }).click();
  await expect(line.getByRole('alert')).toContainText('its key cannot be opened now');
  await expect(line).toContainText(t.offHere);
  agenity.state.refuses = '';
  await line.getByRole('button', { name: t.offEnds }).click();
  await expect(line).toHaveCount(0);
  expect(agenity.state.mineSent.at(-1)).toEqual(['PUT', 'off-the-record', { off: false }]);
  // The sign in the field begins it, and a second tap ends it.
  const sign = page.getByRole('button', { name: t.off, exact: true }).filter({ visible: true });
  await sign.click();
  await expect(line).toContainText(t.offHere);
  await expect(sign).toHaveAttribute('aria-pressed', 'true');
  await sign.click();
  await expect(line).toHaveCount(0);
  expect(agenity.state.mineSent.slice(-2)).toEqual([['PUT', 'off-the-record', { off: true }], ['PUT', 'off-the-record', { off: false }]]);
  // They begin it on this phone: the place where they speak with Agenity itself says it as well.
  await app('/library?whose=mine&part=memory');
  await page.getByRole('button', { name: t.off, exact: true }).click();
  await expect(page.getByText(t.isOff)).toBeVisible();
  await page.getByRole('tab', { name: 'Agents' }).click();
  await page.getByTestId('chat-row').first().click();
  await expect(line).toContainText(t.offHere);
});

test('a password that they write down, or that stands in what they want to keep, is refused in the words of Agenity', async ({ app, agenity, page }) => {
  agenity.state.refuses = LOOKS;
  await app('/sentence');
  await page.getByRole('textbox', { name: t.sentence }).fill(SECRET);
  await page.getByRole('button', { name: t.save }).click();
  await expect(page.getByText(LOOKS)).toBeVisible();
  await expect(page.getByRole('textbox', { name: t.sentence }), 'they can put it into other words').toHaveValue(SECRET);
  const why = 'This was not kept: something in order.html looks like a password, a key or the number of a card. Ask kim to take it out and to show it again.';
  agenity.state.refuses = why;
  await app('/inbox/l1');
  const look = page.getByTestId('look');
  await look.getByRole('button', { name: 'Keep for the project' }).click();
  await expect(look.getByRole('alert')).toHaveText(why);
  await expect(look.getByRole('button', { name: 'Keep for me' }), 'and it can still be let go').toBeEnabled();
});

test('an Agenity from before that, and one that does not answer, say so', async ({ app, agenity, page }) => {
  agenity.state.old = true;
  await app('/library?whose=mine&part=memory');
  await expect(page.getByText('This Agenity cannot show a phone what you have said and kept.')).toBeVisible();
  agenity.state.old = false; agenity.state.refuses = 'What you have here is all still there, but its key cannot be opened now.';
  await app('/library?whose=mine&part=memory');
  await expect(page.getByText(t.failed)).toBeVisible();
  await expect(page.getByText(/its key cannot be opened now/)).toBeVisible();
  agenity.state.refuses = ''; agenity.state.mine = ownOf();
  await page.getByRole('button', { name: 'Try again' }).click();
  await expect(page.getByTestId('mine-row')).toHaveCount(3);
});
