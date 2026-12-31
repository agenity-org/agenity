// The colours that a person chooses behind their picture, Appearance (docs/adr/0034, 21).
import { expect, test, type Page } from '@playwright/test';
import { SCHEME, SCHEMES } from '../src/lib/look.js';
import { paleTexts, rgb } from './contrast';
import { tells } from './page';
import { agent, standIn, type StandIn } from './stand-in';

let api: StandIn;
test.beforeEach(async ({ page }) => {
  api = await standIn();
  api.sessions = [agent('ann', { team: 'shop', plan: { goal: 'Sell bread' } })];
  api.tells('ann', 'question', 'Until when can people order for the next day?', { why: 'Your habit decides this.', choices: ['18:00', '20:00'], at: new Date().toISOString() });
  await page.addInitScript(() => localStorage.setItem('chepherd-token', 'x'));
});
test.afterEach(async () => { await api.close(); });

const ground = (page: Page) => page.evaluate(() => getComputedStyle(document.body).backgroundColor);

for (const [width, height] of [[1360, 860], [390, 844]] as const) test(`one tap changes the colours of the whole page, and they stay, ${width}`, async ({ page }, info) => {
  await page.setViewportSize({ width, height });
  await page.goto(api.url + '/app/');
  await tells(page, 'Appearance');
  const all = page.getByRole('radiogroup', { name: 'Colours' });
  await expect(all.getByRole('radio')).toHaveCount(Object.keys(SCHEMES).length);
  await expect(all.locator(`[data-scheme-of=${SCHEME}] input`)).toBeChecked();
  for (const look of ['Light', 'Dark'] as const) {
    await page.getByRole('radiogroup', { name: 'Light or dark' }).getByRole('radio', { name: look }).check({ force: true });
    for (const [id, scheme] of Object.entries(SCHEMES)) {
      const mine = scheme[look.toLowerCase() as 'light' | 'dark'];
      await all.locator(`[data-scheme-of=${id}]`).click();
      await expect.poll(() => ground(page)).toBe(rgb(mine.ground));
      await expect(page.locator('meta[name="theme-color"]').first()).toHaveAttribute('content', mine.ground);
      expect(await paleTexts(page, 'body'), `${id}, ${look}`).toEqual([]);
    }
    await page.screenshot({ path: info.outputPath(`schemes-${width}-${look}.png`) });
  }
  // What waits has the colours of its kind.
  for (const [id, scheme] of Object.entries(SCHEMES)) for (const look of ['light', 'dark'] as const) {
    await page.evaluate(([s, t]) => { localStorage.setItem('ws-scheme', s); localStorage.setItem('chepherd-theme', t); }, [id, look]);
    await page.goto(api.url + '/app/?project=shop#/inbox');
    await page.reload(); // the same address again draws nothing anew
    await expect(page.getByTestId('in-row').first()).toBeVisible();
    expect(await ground(page)).toBe(rgb(scheme[look].ground));
    expect(await paleTexts(page, 'body'), `Inbox, ${id}, ${look}`).toEqual([]);
  }
  await tells(page, 'Appearance');
  // The keyboard goes through them too, and the choice holds after the page was closed.
  await all.locator('[data-scheme-of=ocean]').click();
  await page.keyboard.press('ArrowRight');
  await expect(all.getByRole('radio', { name: 'Forest' })).toBeChecked();
  await page.reload();
  await expect(all.getByRole('radio', { name: 'Forest' })).toBeChecked();
  expect(await ground(page)).toBe(rgb(SCHEMES.forest.dark.ground));
});

test('a name that this version does not know shows the colours of who has chosen none', async ({ page }) => {
  await page.addInitScript(() => { localStorage.setItem('ws-scheme', 'constructor'); localStorage.setItem('chepherd-theme', 'light'); });
  await page.goto(api.url + '/app/');
  await tells(page, 'Appearance');
  await expect(page.locator(`[data-scheme-of=${SCHEME}] input`)).toBeChecked();
  expect(await ground(page)).toBe(rgb(SCHEMES[SCHEME].light.ground));
});
