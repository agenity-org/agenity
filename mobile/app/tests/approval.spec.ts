// What waits for a yes in the Inbox (docs/adr/0065), and the one before a step with a key (docs/adr/0059, 5): the phone says what the Inbox of the
// page says (web/tests/steps.spec.ts), and its yes counts for that.
import type { Page } from '@playwright/test';
import inbox from '../../../web/src/words/inbox.js';
import words from '../../../web/src/words/steps.js';
import { expect, test, type Agenity } from './agenity';

const at = new Date(Date.now() - 3 * 60_000).toISOString(), WHY = 'ada says: “All that was asked for is in.”', YES = 'Yes, run it once';
const FACTS = [
  { name: 'It goes back', text: 'Version 1.4.2 is older than 1.5.0, which is there now.', warns: true },
  { name: 'It changes', text: 'the shop' }, { name: 'It gets the key', text: 'Root of the live server (TOKEN)' }, { name: 'It reaches', text: 'shop.example:22' },
];
const asks = ({ state }: Agenity) => {
  state.asks = [{ id: 'a9', kind: 'approval', form: 'yes', project: 'bookshop', from: 'ada', title: 'Run the step publish with 1.4.2?', text: 'Lays a version onto the server.', why: WHY, facts: FACTS, choices: [YES, 'No'], shown: 'as-shown', acts: true, run: 'r9', at }];
  state.steps.r9 = { run: { id: 'r9', state: 'asked' }, step: { program: { text: 'set -eu\nssh "$SERVER" deploy "$APP_VERSION"\n' } }, same: true };
};
const card = (page: Page) => page.getByTestId('in-item');

for (const look of ['light', 'dark'] as const) {
  test(`all about a step stands before the yes, as on the page (${look})`, async ({ app, agenity, page }, info) => {
    asks(agenity);
    await page.emulateMedia({ colorScheme: look });
    await page.setViewportSize({ width: 412, height: 1500 });
    await app('/inbox/a9');
    for (const { name, text } of FACTS) { await expect(card(page)).toContainText(name); await expect(card(page)).toContainText(text); }
    await expect(card(page).getByTestId('warns')).toHaveCount(1);
    expect((await card(page).innerText()).split(WHY), 'what the agent writes stands there once').toHaveLength(2);
    await card(page).getByRole('button', { name: words.program }).click();
    await expect(card(page).getByTestId('program')).toContainText('ssh "$SERVER" deploy');
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
    await page.screenshot({ path: info.outputPath(`approval-phone-${look}.png`) });
  });
}

test('its yes counts for what stands there', async ({ app, agenity, page }) => {
  asks(agenity);
  await app('/inbox/a9');
  await expect(card(page).getByRole('button', { name: YES })).toBeVisible();
  await expect(card(page).getByRole('button', { name: 'You decide' })).toHaveCount(0);
  await expect(card(page)).toContainText(inbox.counts);
  agenity.state.refuses = 'This has changed since you saw it. Look at it once more: nothing was done.';
  await card(page).getByRole('button', { name: YES }).click();
  await expect(card(page).getByRole('alert')).toHaveText(agenity.state.refuses);
  agenity.state.refuses = '';
  await card(page).getByRole('button', { name: YES }).click();
  await expect(card(page).getByRole('status')).toContainText(inbox.youSaid(YES)); // and it stays, though it waits no more
  const yes = { id: 'a9', choices: [YES], shown: 'as-shown' };
  expect(agenity.state.gave).toEqual([yes, yes]);
  expect(agenity.state.answered).toEqual([]);
});

test('a no has a reason, and a step that has changed gets no yes', async ({ app, agenity, page }) => {
  asks(agenity);
  await app('/inbox/a9');
  await card(page).getByRole('button', { name: words.no }).click();
  await card(page).getByLabel(words.whyNot).fill('Not before Monday');
  await card(page).getByRole('button', { name: 'Send' }).click();
  await expect(card(page).getByRole('status')).toContainText(inbox.youSaid('No: Not before Monday'));
  expect(agenity.state.gave).toEqual([{ id: 'a9', choices: ['No'], text: 'Not before Monday', shown: 'as-shown' }]);
  asks(agenity);
  agenity.state.steps.r9.same = false;
  await page.reload();
  await expect(card(page)).toContainText(words.changed);
  await expect(card(page).getByRole('button', { name: YES })).toHaveCount(0);
});
